// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
	"github.com/Artexis10/endstate/go-engine/internal/state"
)

// unpackHere gives a function that fails the test for an unpacked save that is still there.
func unpackHere(t *testing.T) (noneLeft func(when string)) {
	t.Helper()
	return func(when string) {
		t.Helper()
		if left, _ := os.ReadDir(bundle.UnpackPlace()); len(left) != 0 {
			t.Errorf("%s: the unpacked save is still there: %v", when, left)
		}
	}
}

// besideArchive puts nothing, a file or a link with the name of a file of the save beside the archive.
var besideArchive = map[string]func(t *testing.T, folder, name string){
	"nothing": func(*testing.T, string, string) {},
	"a file": func(t *testing.T, folder, name string) {
		writeTree(t, folder, map[string]string{name: "another"})
	},
	"a link": func(t *testing.T, folder, name string) {
		away := t.TempDir()
		writeTree(t, away, map[string]string{"file": "another"})
		if err := os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(away, "file"), filepath.Join(folder, name)); err != nil {
			t.Skipf("symlinks unavailable on this host: %v", err)
		}
	},
}

// The archive is the setup. apply restores the files that it holds, whatever lies beside it, and
// plan, the preview and the run say the same of its entries.
func TestApplyRestoresTheFilesOfAnArchive(t *testing.T) {
	for beside, put := range besideArchive {
		t.Run(beside, func(t *testing.T) {
			withMockDriver(&mockDriver{}, func() {
				home := emptyHome(t)
				target, other := filepath.Join(home, "demo.json"), filepath.Join(home, "other.json")
				t.Setenv("ENDSTATE_TEST_CONFIG", home)
				root := t.TempDir()
				t.Setenv("ENDSTATE_ROOT", root)
				writeRepoFile(t, root, "modules/apps/demo/module.jsonc", `{ "id": "apps.demo", "displayName": "Demo", "matches": { "winget": ["Example.Demo"] },
  "restore": [{ "type": "copy", "source": "./payload/apps/demo/a.json", "target": "$ENDSTATE_TEST_CONFIG/demo.json" },
    { "type": "copy", "source": "./payload/apps/demo/gone.json", "target": "$ENDSTATE_TEST_CONFIG/other.json", "optional": true }] }`)
				folder := t.TempDir()
				writeTree(t, folder, map[string]string{"configs/demo/a.json": "saved", "manifest.jsonc": `{ "version": 1, "name": "demo", "apps": [], "restore": [
  { "type": "copy", "source": "./configs/demo/a.json", "target": "$ENDSTATE_TEST_CONFIG/demo.json", "fromModule": "apps.demo" },
  { "type": "copy", "source": "./configs/demo/gone.json", "target": "$ENDSTATE_TEST_CONFIG/other.json", "fromModule": "apps.demo", "optional": true }] }`})
				archive := zipFolder(t, folder)
				put(t, filepath.Dir(archive), "configs/demo/a.json")
				put(t, filepath.Dir(archive), "configs/demo/gone.json")
				noneLeft := unpackHere(t)
				for _, filter := range []string{"", "apps.demo", "_manifest"} {
					raw, err := RunPlan(PlanFlags{Manifest: archive, RestoreFilter: filter})
					if err != nil {
						t.Fatal(err)
					}
					planned := raw.(*PlanResult).RestoreEntries
					for _, dry := range []bool{true, false} {
						raw, err := RunApply(ApplyFlags{Manifest: archive, EnableRestore: true, RestoreFilter: filter, DryRun: dry, NoBootstrap: true})
						if err != nil {
							t.Fatalf("filter %q, dry run %t: %+v", filter, dry, err)
						}
						result := raw.(*ApplyResult)
						noneLeft("after apply")
						if result.Manifest.Path != archive || len(result.RestoreEntries) != 2 || result.RestoreEntries[0].Module != planned[0].Module || result.RestoreEntries[0].SourceLeadsTo != "" {
							t.Errorf("filter %q, dry run %t: apply has %+v, and plan %+v", filter, dry, result, planned)
						}
						var statuses []string
						if result.ConfigResultFields != nil {
							for _, item := range result.RestoreItems {
								statuses = append(statuses, item.Status)
							}
						}
						want := []string{"restored", "skipped_missing_source"}
						if filter == "_manifest" { // it selects no entry of a module
							want = nil
						}
						if !slices.Equal(statuses, want) {
							t.Errorf("filter %q, dry run %t: %v, want %v", filter, dry, statuses, want)
						}
						content, _ := os.ReadFile(target)
						if restored := !dry && want != nil; restored != (string(content) == "saved") || !restored && len(content) > 0 || fileExists(other) {
							t.Fatalf("filter %q, dry run %t: the target has %q", filter, dry, content)
						}
						if !dry && want != nil { // the undo needs no file of the copy
							if _, err := RunRevert(RevertFlags{}); err != nil || fileExists(target) {
								t.Fatalf("the undo: %+v, the target is there: %t", err, fileExists(target))
							}
						}
					}
				}
			})
		})
	}
}

// Without a restore the files of the archive are not needed, so nothing is unpacked.
func TestApplyUnpacksOnlyForSettings(t *testing.T) {
	withMockDriver(&mockDriver{}, func() {
		t.Setenv("ENDSTATE_ROOT", t.TempDir())
		folder := t.TempDir()
		writeTree(t, folder, map[string]string{"a": "saved", "manifest.jsonc": `{"version":1,"name":"demo","apps":[],"restore":[{"type":"copy","source":"./a","target":"~/a"}]}`})
		archive, unpack := zipFolder(t, folder), extractRebuildBundleFn
		t.Cleanup(func() { extractRebuildBundleFn = unpack })
		unpacked := 0
		extractRebuildBundleFn = func(path string) (string, error) { unpacked++; return unpack(path) }
		for _, settings := range []bool{false, true} {
			emptyHome(t)
			if _, err := RunApply(ApplyFlags{Manifest: archive, EnableRestore: settings, DryRun: true, NoBootstrap: true}); err != nil {
				t.Fatal(err)
			}
			if (unpacked > 0) != settings {
				t.Errorf("with settings %t: unpacked %d times", settings, unpacked)
			}
		}
	})
}

// Home Manager gets the files of the archive, and a file that the archive lacks is no file of the setup.
func TestHomeManagerGetsTheFilesOfAnArchive(t *testing.T) {
	for beside, put := range besideArchive {
		for _, command := range []string{"apply", "rebuild"} {
			for _, declared := range []string{`"settings": {"files": {".explicitrc": "./own/rc"}}`, `"config": "./own/rc"`} {
				t.Run(beside+", "+command+", "+declared, func(t *testing.T) {
					setup := newHomeFilterSetup(t)
					folder := filepath.Dir(setup.path)
					manifest := `{"version": 1, "name": "demo", "apps": [], "homeManager": {` + declared + `}}`
					writeTree(t, folder, map[string]string{"manifest.jsonc": manifest})
					without := zipFolder(t, folder)
					writeTree(t, folder, map[string]string{"own/rc": "saved"})
					archive := zipFolder(t, folder)
					for _, path := range []string{without, archive} {
						put(t, filepath.Dir(path), "own/rc")
					}
					noneLeft := unpackHere(t)
					run := func(path string) (*ApplyResult, *envelope.Error) {
						if command == "rebuild" {
							raw, err := RunRebuild(RebuildFlags{From: path, Confirm: true, NoBootstrap: true})
							applied, _ := raw.(*RebuildResult).Apply.(*ApplyResult)
							return applied, err
						}
						raw, err := RunApply(ApplyFlags{Manifest: path, EnableRestore: true, NoBootstrap: true})
						result, _ := raw.(*ApplyResult)
						return result, err
					}
					if _, err := run(without); err == nil || err.Code != envelope.ErrInstallFailed || setup.backend.activated != 0 {
						t.Fatalf("a file that the archive lacks: %+v, activated %d times", err, setup.backend.activated)
					}
					noneLeft("after an error")
					if result, err := run(archive); err != nil || setup.backend.activated != 1 {
						t.Fatalf("%+v, %+v, activated %d times", result, err, setup.backend.activated)
					}
					noneLeft("after the run")
					saved, record := false, false
					for name, content := range readTree(t, state.StateDir()) {
						saved = saved || content == "saved"
						record = record || strings.Contains(content, strings.ReplaceAll(archive, `\`, `\\`))
						if content == "another" || strings.Contains(content, "endstate-apply-") {
							t.Errorf("%s has %q", name, content)
						}
					}
					// A later capture finds the configuration in the save, not in the copy.
					if !saved || record != strings.Contains(declared, "settings") {
						t.Errorf("the file of the archive was used: %t, the record names the archive: %t", saved, record)
					}
				})
			}
		}
	}
}

// A setting that the save has as a set is read from the archive too.
func TestApplyRestoresTheSetsOfAnArchive(t *testing.T) {
	setup := newHomeFilterSetup(t)
	archive := zipFolder(t, filepath.Dir(setup.path))
	noneLeft := unpackHere(t)
	raw, err := RunApply(ApplyFlags{Manifest: archive, EnableRestore: true, NoBootstrap: true})
	if err != nil {
		t.Fatal(err)
	}
	noneLeft("after apply")
	result := raw.(*ApplyResult)
	if len(result.ConfigResolutions) == 0 {
		t.Fatal("the save has no set")
	}
	for _, resolution := range result.ConfigResolutions {
		if resolution.Status != "restored" {
			t.Errorf("%s: %s %v", resolution.ModuleID, resolution.Status, resolution.Reason)
		}
	}
	if slices.ContainsFunc(result.RestoreItems, func(item restore.RestoreResult) bool { return item.Status != "restored" }) {
		t.Errorf("items = %+v", result.RestoreItems)
	}
}

// A save can be another file when it is unpacked than it was when the command read it.
func TestASaveThatChangesBeforeItIsUnpackedIsRefused(t *testing.T) {
	withMockDriver(&mockDriver{}, func() {
		t.Setenv("ENDSTATE_ROOT", t.TempDir())
		archiveOf := func(target string) string {
			folder := t.TempDir()
			writeTree(t, folder, map[string]string{"a": "saved", "manifest.jsonc": `{"version":1,"name":"demo","apps":[],"restore":[{"type":"copy","source":"./a","target":"` + target + `"}]}`})
			return zipFolder(t, folder)
		}
		archive, other, unpack := archiveOf("~/a"), archiveOf("~/b"), extractRebuildBundleFn
		t.Cleanup(func() { extractRebuildBundleFn = unpack })
		var copied string
		extractRebuildBundleFn = func(string) (string, error) {
			path, err := unpack(other)
			copied = path
			return path, err
		}
		for name, run := range map[string]func() (any, *envelope.Error){
			"apply": func() (any, *envelope.Error) {
				return RunApply(ApplyFlags{Manifest: archive, EnableRestore: true, NoBootstrap: true})
			},
			"restore": func() (any, *envelope.Error) {
				return RunRestore(RestoreFlags{Manifest: archive, EnableRestore: true})
			},
		} {
			home := emptyHome(t)
			if _, err := run(); err == nil || err.Code != envelope.ErrManifestChanged || err.Message != "The setup file changed while Endstate read it." || err.Remediation != "Run the same command again." {
				t.Errorf("%s: %+v", name, err)
			}
			if fileExists(filepath.Join(home, "a")) || fileExists(filepath.Join(home, "b")) || fileExists(copied) {
				t.Errorf("%s left a file", name)
			}
		}
	})
}

// A capture after a setup does not copy the files that Home Manager got from it, so the new save does not
// name them, and it can set up a computer.
func TestACaptureNamesNoFileOfTheAppliedSetup(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		setup := newHomeFilterSetup(t)
		folder := t.TempDir()
		writeTree(t, folder, map[string]string{"own/rc": "saved", "manifest.jsonc": `{"version":1,"name":"demo","apps":[],"homeManager":{"settings":{"git":{"userName":"demo"},"files":{".explicitrc":"./own/rc"}}}}`})
		if _, err := RunRebuild(RebuildFlags{From: zipFolder(t, folder), Confirm: true, NoBootstrap: true}); err != nil {
			t.Fatalf("%+v", err)
		}
		before := captureGOOSFn
		captureGOOSFn = func() string { return goos }
		home, warnings := captureHomeManager(&CaptureFlags{}, setup.backend, false, nil, captureSelection{})
		captureGOOSFn = before
		if home == nil || home.Settings == nil || home.Settings.Git == nil || len(home.Settings.Files) > 0 {
			t.Errorf("%s: %+v", goos, home)
		}
		if len(warnings) != 1 || warnings[0].Code != WarningConfigNotCarried || !strings.Contains(warnings[0].Message, ".explicitrc (./own/rc)") {
			t.Errorf("%s: %+v", goos, warnings)
		}
		again := t.TempDir()
		text, err := json.Marshal(manifest.Manifest{Version: 1, Name: "again", Apps: []manifest.App{}, HomeManager: home})
		if err != nil {
			t.Fatal(err)
		}
		writeTree(t, again, map[string]string{"manifest.jsonc": string(text)})
		if _, err := RunRebuild(RebuildFlags{From: zipFolder(t, again), Confirm: true, NoBootstrap: true}); err != nil {
			t.Errorf("%s: the setup from the new save: %+v", goos, err)
		}
	}
}
