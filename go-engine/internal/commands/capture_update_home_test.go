// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"github.com/Artexis10/endstate/go-engine/internal/discovery"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// An update keeps the files for Home Manager that the earlier save holds, whether or not the computer was
// set up from it, and it names no file as left out.
func TestAnUpdateKeepsTheHomeFilesOfTheSave(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		for _, form := range []string{"archive", "plain"} {
			for _, applied := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, applied %v", goos, form, applied), func(t *testing.T) {
					const content = "saved\r\n\x00\xff in any bytes"
					newHomeFilterSetup(t)
					folder := t.TempDir()
					writeTree(t, folder, map[string]string{
						"manifest.jsonc": `{"version":1,"name":"demo","captureOs":"` + goos + `","apps":[],"homeManager":{"settings":{"git":{"userName":"demo"},"files":{".explicitrc":"./own/rc"}}}}`,
						"own/rc":         content,
					})
					from := filepath.Join(folder, "manifest.jsonc")
					if form == "archive" {
						from = zipFolder(t, folder)
					}
					if applied {
						var err *envelope.Error
						if form == "archive" {
							_, err = RunRebuild(RebuildFlags{From: from, Confirm: true, NoBootstrap: true})
						} else {
							_, err = RunApply(ApplyFlags{Manifest: from, EnableRestore: true, NoBootstrap: true})
						}
						if err != nil {
							t.Fatalf("the setup: %+v", err)
						}
					}
					before, beforeBrew := captureGOOSFn, newBrewDriverFn
					captureGOOSFn = func() string { return goos }
					newBrewDriverFn = func() (driver.Driver, error) { return nil, ErrNoBrewDriver }
					defer func() { captureGOOSFn, newBrewDriverFn = before, beforeBrew }()

					save, saved, warnings := updatedSave(t, from)
					for _, warning := range warnings {
						if warning.Code == WarningConfigNotCarried {
							t.Errorf("%+v", warning)
						}
					}
					if save.HomeManager == nil || save.HomeManager.Settings == nil || save.HomeManager.Settings.Files[".explicitrc"] != "./own/rc" {
						t.Fatalf("the new save has %+v", save.HomeManager)
					}
					if got := saved["own/rc"]; got != content {
						t.Errorf("the file has %q", got)
					}
				})
			}
		}
	}
}

// updatedSave updates the save at path, and gives the setup and the files of the new one.
func updatedSave(t *testing.T, path string) (*manifest.Manifest, map[string]string, []CommandWarning) {
	t.Helper()
	raw, failed := RunCapture(CaptureFlags{Out: filepath.Join(t.TempDir(), "again.endstate"), Update: true, Manifest: path})
	if failed != nil {
		t.Fatalf("%+v", failed)
	}
	text, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		OutputPath string
		Warnings   []CommandWarning
	}
	if err := json.Unmarshal(text, &answer); err != nil {
		t.Fatal(err)
	}
	extracted, err := bundle.ExtractBundle(answer.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(extracted))
	save, err := manifest.LoadManifest(extracted)
	if err != nil {
		t.Fatal(err)
	}
	return save, readTree(t, filepath.Dir(extracted)), answer.Warnings
}

// A computer can be set up from another save than the one that it updates. The new save has each file for
// Home Manager of the earlier one, or a warning names it.
func TestAnUpdateNamesEachHomeFileThatItDrops(t *testing.T) {
	applied := map[string]string{
		"nothing":  ``,
		"settings": `,"homeManager":{"settings":{"git":{"userName":"other"},"files":{".shared":"./own/other",".other":"./own/other"}}}`,
		"config":   `,"homeManager":{"config":"./own/other"}`,
		"flake":    `,"homeManager":{"flake":"github:example/home#demo"}`,
	}
	saved := map[string]string{
		"files":  `"settings":{"files":{".shared":"./own/shared",".alone":"./own/alone"}}`,
		"config": `"config":"./own/shared"`,
	}
	for _, goos := range []string{"darwin", "linux"} {
		for from, other := range applied {
			for kind, home := range saved {
				t.Run(fmt.Sprintf("%s, %s after %s", goos, kind, from), func(t *testing.T) {
					newHomeFilterSetup(t)
					first, second := t.TempDir(), t.TempDir()
					writeTree(t, first, map[string]string{"own/other": "{ }", "manifest.jsonc": `{"version":1,"name":"first","apps":[]` + other + `}`})
					files := map[string]string{"own/shared": "shared of the save"}
					if kind == "files" {
						files["own/alone"] = "alone"
					}
					writeTree(t, second, files)
					writeTree(t, second, map[string]string{"manifest.jsonc": `{"version":1,"name":"second","apps":[],"homeManager":{` + home + `}}`})
					if other != "" {
						if _, err := RunApply(ApplyFlags{Manifest: filepath.Join(first, "manifest.jsonc"), EnableRestore: true, NoBootstrap: true}); err != nil {
							t.Fatalf("the setup: %+v", err)
						}
					}
					before, beforeBrew := captureGOOSFn, newBrewDriverFn
					captureGOOSFn = func() string { return goos }
					newBrewDriverFn = func() (driver.Driver, error) { return nil, ErrNoBrewDriver }
					defer func() { captureGOOSFn, newBrewDriverFn = before, beforeBrew }()

					save, got, warnings := updatedSave(t, zipFolder(t, second))
					named := ""
					for _, warning := range warnings {
						if warning.Code == WarningConfigNotCarried {
							named += warning.Message
						}
					}
					whole := kind == "files" && (from == "nothing" || from == "settings") || kind == "config" && from == "nothing"
					for file, content := range files {
						if kept := got[file] == content; kept != whole {
							t.Errorf("%s is in the new save: %v, want %v; it has %+v", file, kept, whole, save.HomeManager)
						}
						if !whole && !strings.Contains(named, "./"+file) {
							t.Errorf("no warning names %s: %+v", file, warnings)
						}
					}
					if home := save.HomeManager; whole && kind == "files" && (home == nil || home.Settings == nil ||
						home.Settings.Files[".shared"] != "./own/shared" || home.Settings.Files[".alone"] != "./own/alone") {
						t.Errorf("the new save has %+v", home)
					}
				})
			}
		}
	}
}

// An update of one app leaves the Home Manager part of the save as it is, also a file that this save names and
// does not hold. The answer names each such file.
func TestAnUpdateOfOneAppNamesTheHomeFilesThatTheSaveDoesNotHold(t *testing.T) {
	for name, c := range map[string]struct {
		held []string
		want string
	}{
		"both are there":   {held: []string{"a.conf", "b.conf"}},
		"one is missing":   {held: []string{"a.conf"}, want: "The new save names the file ./b.conf for .b and does not hold it. Endstate looks for it only in the save. Until the save has it, `apply --enable-restore` and `rebuild` can stop with an error before they install anything."},
		"both are missing": {want: "The new save names these files for Home Manager and does not hold them: .a (./a.conf), .b (./b.conf). Endstate looks for them only in the save. Until the save has them, `apply --enable-restore` and `rebuild` can stop with an error before they install anything."},
	} {
		t.Run(name, func(t *testing.T) {
			seenLinux(t, []string{"dnf"}, map[string][]discovery.Evidence{
				"jq": {{Source: "endstate-profile", Kind: discovery.EvidencePackage, Ref: seenPin + "jq", Version: "1.7"}},
			})
			folder := t.TempDir()
			files := map[string]string{"manifest.jsonc": `{"version":1,"captureOS":"linux","apps":[{"id":"other","refs":{"linux":"other"}}],"homeManager":{"settings":{"files":{".a":"./a.conf",".b":"./b.conf"}}}}`}
			for _, file := range c.held {
				files[file] = "text"
			}
			writeTree(t, folder, files)
			_, updated := linuxSeenCapture(t, CaptureFlags{Update: true, Only: "jq", Manifest: filepath.Join(folder, "manifest.jsonc")})
			var said []string
			for _, warning := range updated.Warnings {
				if warning.Code == WarningConfigNotCarried {
					said = append(said, warning.Message)
				}
			}
			if got := strings.Join(said, "|"); got != c.want {
				t.Errorf("warnings:\n got %q\nwant %q", got, c.want)
			}
			if home := savedFile(t, updated).HomeManager; home == nil || home.Settings == nil || len(home.Settings.Files) != 2 {
				t.Errorf("homeManager = %+v", home)
			}
		})
	}
}

// Windows has no Home Manager, so the new save has none of its files, and the answer names them.
func TestAnUpdateOnWindowsNamesTheHomeFiles(t *testing.T) {
	folder := t.TempDir()
	writeTree(t, folder, map[string]string{"own/rc": "text", "manifest.jsonc": `{"version":1,"name":"own","apps":[],"homeManager":{"settings":{"files":{".ownrc":"./own/rc"}}}}`})
	var answer *CaptureResult
	var err *envelope.Error
	withMockSnapshot(sampleApps(), nil, func() {
		noopDisplayNames(func() {
			emptyCatalog(func() {
				_, answer, err = capturing(t, CaptureFlags{Update: true, Manifest: filepath.Join(folder, "manifest.jsonc")})
			})
		})
	})
	if err != nil {
		t.Fatalf("%+v", err)
	}
	if !slices.ContainsFunc(answer.Warnings, func(w CommandWarning) bool {
		return w.Code == WarningConfigNotCarried && strings.Contains(w.Message, ".ownrc (./own/rc)")
	}) {
		t.Errorf("no warning names the file: %+v", answer.Warnings)
	}
}

// A setup can be too large for a save only when it is written, because a save has each value on a line of
// its own. The answer then says what a person can do, and names no file that the run made for itself.
func TestAnUpdateThatIsTooLargeForASaveSaysWhatToDo(t *testing.T) {
	newHomeFilterSetup(t)
	const depth, values = 60, 330_000
	folder := t.TempDir()
	writeTree(t, folder, map[string]string{"manifest.jsonc": `{"version":1,"name":"own","apps":[],"homeManager":{"settings":{"programs":{"demo":{"deep":` +
		strings.Repeat("[", depth) + strings.Repeat("1,", values) + "1" + strings.Repeat("]", depth) + `}}}}}`})
	before := captureGOOSFn
	captureGOOSFn = func() string { return "linux" }
	defer func() { captureGOOSFn = before }()
	out := filepath.Join(t.TempDir(), "again.endstate")
	_, failed := RunCapture(CaptureFlags{Out: out, Update: true, Manifest: filepath.Join(folder, "manifest.jsonc")})
	if failed == nil || failed.Code != envelope.ErrCaptureFailed {
		t.Fatalf("%+v", failed)
	}
	for _, want := range []string{"too long for one save", "nothing was saved", "--exclude", "without --update"} {
		if !strings.Contains(failed.Message, want) {
			t.Errorf("the message does not say %q: %s", want, failed.Message)
		}
	}
	if strings.Contains(failed.Message, "manifest.jsonc") || strings.Contains(failed.Message, os.TempDir()) {
		t.Errorf("the message names a file of the run: %s", failed.Message)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("there is a save")
	}
}

// A name can have a percent sign or a colon and be one of the save. An update keeps such a file.
func TestAnUpdateKeepsAFileWithAnUnusualName(t *testing.T) {
	names := []string{"own/50% wide.conf", " lead.conf", "own/ab:c.conf", "a:b.conf", "~own.conf"}
	if runtime.GOOS == "windows" {
		names = names[:2] // no file there has a colon in its name
	}
	for _, name := range names {
		for _, archive := range []bool{true, false} {
			newHomeFilterSetup(t)
			folder := t.TempDir()
			writeTree(t, folder, map[string]string{
				"manifest.jsonc": `{"version":1,"name":"demo","captureOs":"linux","apps":[],"restore":[{"type":"copy","source":"./` + name + `","target":"~/other"}],"homeManager":{"settings":{"files":{".explicitrc":"./` + name + `"}}}}`,
				name:             "text",
			})
			from := filepath.Join(folder, "manifest.jsonc")
			if archive {
				from = zipFolder(t, folder)
			}
			save, saved, warnings := updatedSave(t, from)
			for _, warning := range warnings {
				if warning.Code == WarningConfigNotCarried {
					t.Errorf("%s, archive %v: %+v", name, archive, warning)
				}
			}
			if saved[name] != "text" || len(save.Restore) != 1 || save.HomeManager == nil || save.HomeManager.Settings == nil || save.HomeManager.Settings.Files[".explicitrc"] != "./"+name {
				t.Errorf("%s, archive %v: the new save has %q, %+v, %+v", name, archive, saved, save.Restore, save.HomeManager)
			}
		}
	}
}
