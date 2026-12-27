// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// everyLaneHasItsFolder updates a save that has, of each module, only the files that an update drops. A
// config set makes the lanes. A restore refuses the whole save when a lane has no folder or no entry.
func everyLaneHasItsFolder(t *testing.T, goos string, today map[string]*modules.Module, saved map[string][]modules.RestoreDef) {
	t.Helper()
	dir := t.TempDir()
	writeCaptureFile(t, filepath.Join(dir, "set", "prefs.json"), []byte("now"))
	plan := testGenerationCapturePlan(t, "apps.example-set", "one", filepath.Join(dir, "set"), false, false)
	update := func(save string) (path string, text []byte) {
		request := testCaptureBundleRequest(t, t.TempDir(), nil, []ConfigSetCapturePlan{plan})
		request.OS = goos
		request.Keep = &KeptSettings{Save: save, Catalog: today, LeaveOut: true}
		if _, err := CreateCaptureBundle(request); err != nil {
			t.Fatal(err)
		}
		for _, data := range readBundleFiles(t, request.OutputPath) {
			text = append(text, data...)
		}
		return request.OutputPath, text
	}
	save, entries := releasedSave(t, filepath.Join(dir, "earlier"), saved)
	first, text := update(save)
	dropped := 0
	for _, entry := range entries {
		switch {
		case entry.marker == "": // no file
		case bytes.Contains(text, []byte(entry.marker)):
			_ = os.Remove(filepath.Join(filepath.Dir(save), filepath.FromSlash(PortableSource(entry.Source)), entry.inside))
		default:
			dropped++
		}
	}
	if dropped == 0 {
		return
	}
	next, _ := update(save)
	last, _ := update(next)
	for _, path := range []string{first, next, last} {
		got, _ := loadCaptureBundle(t, path)
		root := filepath.Dir(extractCaptureBundle(t, path))
		if len(got.ConfigCaptures) != 1 {
			t.Fatalf("the save has %d config sets", len(got.ConfigCaptures))
		}
		for _, lane := range got.LegacyConfigLanes {
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(lane.PayloadRoot))); err != nil || !info.IsDir() {
				t.Errorf("%s has a lane without its folder: %v", lane.ModuleID, err)
			}
			if !slices.ContainsFunc(got.Restore, func(entry manifest.RestoreEntry) bool { return entry.LegacyCaptureID == lane.CaptureID }) {
				t.Errorf("%s has a lane without an entry", lane.ModuleID)
			}
		}
	}
}

// A module stays in the new save when a file or a registry value of it does, and is gone otherwise.
func TestAModuleWithoutAnythingLeftIsGone(t *testing.T) {
	const key = `HKCU\Software\Example`
	dir := t.TempDir()
	m := flatModule(t, dir, "apps.x", "x.json", "now")
	login := filepath.Join(dir, "to", "login.json")
	m.Restore = append(m.Restore, modules.RestoreDef{Type: "registry-set", Key: key, ValueName: "Size", ValueType: "dword", Data: "1"})
	m.Secrets = &modules.SecretsDef{Files: []string{login}}
	writeCaptureFile(t, filepath.Join(dir, "set", "prefs.json"), []byte("now"))
	plan := testGenerationCapturePlan(t, "apps.example-set", "one", filepath.Join(dir, "set"), false, false)
	saved := manifest.RestoreEntry{Type: "copy", Source: "./configs/x/login.json", Target: login, FromModule: "apps.x", Optional: true}
	never := manifest.RestoreEntry{Type: "copy", Source: "./configs/x/x.json", Target: m.Restore[0].Target, FromModule: "apps.x", Optional: true}
	value := manifest.RestoreEntry{Type: "registry-set", Key: key, ValueName: "Size", ValueType: "dword", Data: "1", FromModule: "apps.x"}
	for name, test := range map[string]struct {
		entries []manifest.RestoreEntry
		stays   bool
	}{
		"a place that was never there": {[]manifest.RestoreEntry{saved, never}, false},
		"a registry value":             {[]manifest.RestoreEntry{saved, value}, true},
	} {
		for _, plans := range [][]ConfigSetCapturePlan{nil, {plan}} {
			t.Run(fmt.Sprintf("%s, %d config sets", name, len(plans)), func(t *testing.T) {
				folder := t.TempDir()
				writeCaptureFile(t, filepath.Join(folder, "configs", "x", "login.json"), []byte("earlier"))
				text, err := json.Marshal(manifest.Manifest{Version: 1, Name: "x", ConfigModules: []string{"apps.x"}, Restore: test.entries})
				if err != nil {
					t.Fatal(err)
				}
				save := filepath.Join(folder, "save.jsonc")
				writeCaptureFile(t, save, text)
				request := testCaptureBundleRequest(t, t.TempDir(), nil, plans)
				request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.x": m}, LeaveOut: true}
				result, err := CreateCaptureBundle(request)
				if err != nil {
					t.Fatal(err)
				}
				if e := result.Earlier; len(e) != 1 || e[0].Gone == test.stays || !slices.Equal(e[0].Names, []string{login}) {
					t.Errorf("the report is %+v", e)
				}
				got, _ := loadCaptureBundle(t, request.OutputPath)
				root := filepath.Dir(extractCaptureBundle(t, request.OutputPath))
				lanes := 0
				if test.stays {
					lanes = len(plans)
				}
				if len(got.LegacyConfigLanes) != lanes || len(got.Restore) > 0 != test.stays {
					t.Errorf("the save has the lanes %+v and the entries %+v", got.LegacyConfigLanes, got.Restore)
				}
				for _, lane := range got.LegacyConfigLanes {
					if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(lane.PayloadRoot))); err != nil {
						t.Error(err)
					}
				}
			})
		}
	}
}

// A file of the person in the folder of another version is not the file that left.
func TestAnOwnFileOfAnotherVersionIsAnotherFile(t *testing.T) {
	const id, pattern = "apps.v2", `^App (?P<version>[0-9]+)$`
	dir := t.TempDir()
	at := func(version string) string { return filepath.Join(dir, "App "+version) }
	for _, name := range []string{"prefs.json", "account.json"} {
		writeCaptureFile(t, filepath.Join(at("7"), name), []byte("earlier"))
	}
	module, err := modules.ParseModuleJSON([]byte(`{"moduleSchemaVersion": 2, "id": "apps.v2", "displayName": "V2", "sensitivity": "low", "matches": {},
		"config": {"sets": [{"id": "preferences", "generations": [{"id": "g1", "order": 1, "capture": {"files": [
			{"source": "${instance.root}/prefs.json", "dest": "prefs.json"},
			{"source": "${instance.root}/account.json", "dest": "account.json"}]}}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	plan := testGenerationCapturePlan(t, id, "one", at("7"), false, false)
	plan.Module, plan.Set, plan.Generation = module, &module.Config.Sets[0], &module.Config.Sets[0].Generations[0]
	plan.Instance.Version = modules.NewVersionEvidence("7")
	for name, test := range map[string]struct {
		own, pattern string
		same         bool
	}{
		"the same version":            {"7", pattern, true},
		"another version":             {"4", pattern, false},
		"a folder that is no version": {"old", pattern, false},
		"nothing says the version":    {"7", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			request := testCaptureBundleRequest(t, t.TempDir(), []*modules.Module{module}, []ConfigSetCapturePlan{plan})
			if _, err := CreateCaptureBundle(request); err != nil {
				t.Fatal(err)
			}
			setup := extractCaptureBundle(t, request.OutputPath)
			saved, err := manifest.LoadManifest(setup)
			if err != nil {
				t.Fatal(err)
			}
			saved.Restore = append(saved.Restore, manifest.RestoreEntry{Type: "copy", Source: "./mine/account.json", Target: filepath.Join(at(test.own), "account.json")})
			text, err := json.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			writeCaptureFile(t, setup, text)
			writeCaptureFile(t, filepath.Join(filepath.Dir(setup), "mine", "account.json"), []byte("own"))
			now, config := *module, *module.Config
			now.Secrets = &modules.SecretsDef{Files: []string{filepath.Join(dir, "App *", "account.json")}}
			config.InstanceDetectors = []modules.InstanceDetectorDef{{ID: "path", Type: "path", Glob: filepath.Join(dir, "App *"), VersionPattern: test.pattern}}
			now.Config = &config
			next := testCaptureBundleRequest(t, t.TempDir(), nil, nil)
			next.Keep = &KeptSettings{Save: setup, Catalog: map[string]*modules.Module{id: &now}, LeaveOut: true}
			result, err := CreateCaptureBundle(next)
			if err != nil {
				t.Fatal(err)
			}
			if named := slices.ContainsFunc(result.Earlier, func(e EarlierSettings) bool { return e.ModuleID == id && !e.Stays && len(e.Names) == 1 }); named == test.same {
				t.Errorf("the report is %+v", result.Earlier)
			}
		})
	}
}

// Both writers of a save ask for its check before it replaces the earlier one.
func TestASaveThatFailsItsCheckReplacesNothing(t *testing.T) {
	check := CheckSave
	t.Cleanup(func() { CheckSave = check })
	request := testCaptureBundleRequest(t, t.TempDir(), nil, nil)
	apps := writeTestSave(t, appsManifest(notesApp))
	for name, write := range map[string]func(output string) error{
		"a capture": func(output string) error {
			request.OutputPath = output
			_, err := CreateCaptureBundle(request)
			return err
		},
		"new app lines": func(output string) error { return ReplaceApps(apps, output, AppChanges{}) },
	} {
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "save.endstate")
			writeCaptureFile(t, output, []byte("the earlier save"))
			for says, reason := range map[string]error{
				"a restore would refuse the new save": &SaveRefusedError{Reason: "an example reason"},
				"the new save could not be checked":   errors.New("no space"),
			} {
				CheckSave = func(save string) error {
					if files := readBundleFiles(t, save); save == output || files["manifest.jsonc"] == nil {
						t.Errorf("the check got %s with %d files", save, len(files))
					}
					return reason
				}
				if err := write(output); !errors.Is(err, reason) || !strings.Contains(err.Error(), says) || !strings.Contains(err.Error(), "was not written") {
					t.Errorf("error = %v, want %q", err, says)
				}
			}
			if data, err := os.ReadFile(output); err != nil || string(data) != "the earlier save" {
				t.Errorf("the earlier save is %q, %v", data, err)
			}
			if rest, _ := os.ReadDir(filepath.Dir(output)); len(rest) != 1 {
				t.Errorf("the folder has %d files", len(rest))
			}
			CheckSave = func(string) error { return nil }
			if err := write(output); err != nil {
				t.Error(err)
			}
		})
	}
}
