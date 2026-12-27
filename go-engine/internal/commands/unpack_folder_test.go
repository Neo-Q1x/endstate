// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// unpackingCommands are the commands that unpack a save, each as a preview where it has one and as a run.
var unpackingCommands = map[string]func(path string) (any, *envelope.Error){
	"profile inspect": func(path string) (any, *envelope.Error) {
		return RunProfile(ProfileFlags{Subcommand: "inspect", Args: []string{path}})
	},
	"verify": func(path string) (any, *envelope.Error) {
		return RunVerify(VerifyFlags{Manifest: path, Events: "jsonl"})
	},
	"apply": func(path string) (any, *envelope.Error) {
		return RunApply(ApplyFlags{Manifest: path, EnableRestore: true, Events: "jsonl"})
	},
	"apply, a preview": func(path string) (any, *envelope.Error) {
		return RunApply(ApplyFlags{Manifest: path, EnableRestore: true, DryRun: true, Events: "jsonl"})
	},
	"restore": func(path string) (any, *envelope.Error) {
		return RunRestore(RestoreFlags{Manifest: path, EnableRestore: true, Events: "jsonl"})
	},
	"restore, a preview": func(path string) (any, *envelope.Error) {
		return RunRestore(RestoreFlags{Manifest: path, EnableRestore: true, DryRun: true, Events: "jsonl"})
	},
	"rebuild": func(path string) (any, *envelope.Error) {
		return RunRebuild(RebuildFlags{From: path, Confirm: true, Events: "jsonl"})
	},
	"rebuild, a preview": func(path string) (any, *envelope.Error) {
		return RunRebuild(RebuildFlags{From: path, DryRun: true, Events: "jsonl"})
	},
}

// saveOfEachPart writes an archive with a config set, the lane of an older module and an entry without a
// module, for a computer that has other settings.
func saveOfEachPart(t *testing.T) (path string) {
	t.Helper()
	save := earlierSaves()["v2 bundle"]
	folder, config := earlierSaveFolders(t)
	writeTree(t, folder, save.files)
	writeTree(t, config, save.existing)
	writeTree(t, folder, map[string]string{"manifest.jsonc": save.build(t, folder)})
	return zipFolder(t, folder)
}

// A save is unpacked below the state folder. The folder of the system for temporary files gets
// nothing of it, and need not be there.
func TestASaveIsUnpackedBelowTheStateFolder(t *testing.T) {
	run := maps.Clone(unpackingCommands)
	run["capture --update"] = nil // it needs a computer that the test invents
	for name, command := range run {
		for _, there := range []bool{true, false} {
			when := "a marked folder"
			if !there {
				when = "no folder"
			}
			t.Run(name+"/"+when, func(t *testing.T) {
				path := saveOfEachPart(t)
				command := command
				if command == nil {
					seenLinux(t, []string{"dnf"}, nil)
					command = func(path string) (answer any, failure *envelope.Error) {
						withMockCatalog(earlierSaveCatalog(""), nil, func() { _, answer, failure = capturing(t, CaptureFlags{Update: true, Manifest: path}) })
						return answer, failure
					}
				}
				temporary := filepath.Join(t.TempDir(), "temporary")
				if there {
					writeTree(t, temporary, map[string]string{"mark": ""})
				}
				unpacked := filepath.Join(t.TempDir(), "state")
				t.Setenv("ENDSTATE_STATE_ROOT", unpacked)
				watched, seen := extractRebuildBundleFn, ""
				t.Cleanup(func() { extractRebuildBundleFn = watched })
				extractRebuildBundleFn = func(path string) (string, error) {
					file, err := watched(path)
					seen = file
					return file, err
				}
				var failure *envelope.Error
				for _, variable := range []string{"TMPDIR", "TEMP", "TMP"} {
					t.Setenv(variable, temporary)
				}
				said := captureStderr(t, func() {
					withMockDriver(&mockDriver{installed: map[string]bool{}, versions: map[string]string{}}, func() { _, failure = command(path) })
				})
				if failure != nil {
					t.Fatalf("%+v\n%s", failure, said)
				}
				if real, err := filepath.EvalSymlinks(unpacked); name != "capture --update" && (err != nil || !strings.HasPrefix(seen, filepath.Join(real, "unpacked")+string(filepath.Separator))) {
					t.Errorf("unpacked at %q, want below %s: %v", seen, unpacked, err)
				}
				if left, _ := os.ReadDir(filepath.Join(unpacked, "unpacked")); len(left) > 0 {
					t.Errorf("left: %v", left)
				}
				entries, err := os.ReadDir(temporary)
				if there && (err != nil || len(entries) != 1) || !there && !os.IsNotExist(err) {
					t.Errorf("the folder for temporary files: %v, %v", entries, err)
				}
			})
		}
	}
}

// The unpack folder is gone when a command answers. So the answer and the events name a file of an archive
// as the setup does, and the archive by the path that the command was given.
func TestAnAnswerNamesTheFilesOfAnArchiveAsTheSetupDoes(t *testing.T) {
	lane := "./configs/" + bundle.LegacyCaptureID("apps.demo") + "/a"
	saves := map[string]struct {
		write   func(t *testing.T) string
		sources []string
	}{
		"each part": {saveOfEachPart, []string{"./own/d", lane, "configs/capture-a/settings.json"}},
		"entries that fail or have nothing to do": {func(t *testing.T) string {
			folder, config := earlierSaveFolders(t)
			writeTree(t, config, map[string]string{"list.json": "{", "same": "same\n"})
			writeTree(t, folder, map[string]string{"own/same": "same\n", "own/list.json": "[", "manifest.jsonc": `{ "version": 1, "name": "earlier", "apps": [], "restore": [
				{ "type": "copy", "source": "./own/required", "target": "$ENDSTATE_TEST_CONFIG/required" },
				{ "type": "copy", "source": "own/absent", "target": "$ENDSTATE_TEST_CONFIG/absent", "optional": true },
				{ "type": "merge-json", "source": "./own/list.json", "target": "$ENDSTATE_TEST_CONFIG/list.json" },
				{ "type": "copy", "source": "./own/same", "target": "$ENDSTATE_TEST_CONFIG/same" } ] }`})
			return zipFolder(t, folder)
		}, []string{"./own/required", "own/absent", "./own/list.json", "./own/same"}},
	}
	for kind, save := range saves {
		for name, command := range unpackingCommands {
			t.Run(kind+"/"+name, func(t *testing.T) {
				path := save.write(t)
				t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
				var answer any
				said := captureStderr(t, func() {
					withMockDriver(&mockDriver{installed: map[string]bool{}, versions: map[string]string{}}, func() { answer, _ = command(path) })
				})
				raw, err := json.Marshal(answer)
				if err != nil || string(raw) == "null" {
					t.Fatalf("%s, %v", raw, err)
				}
				place, sources := filepath.Base(bundle.UnpackPlace()), []string{}
				var walk func(at string, value any)
				walk = func(at string, value any) {
					switch value := value.(type) {
					case map[string]any:
						for name, inner := range value {
							walk(at+"."+name, inner)
						}
						if source, _ := value["source"].(string); source != "" && value["target"] != nil && value["status"] != nil {
							sources = append(sources, source)
						}
					case []any:
						for _, inner := range value {
							walk(at+"[]", inner)
						}
					case string:
						if strings.Contains(filepath.ToSlash(value), "/"+place+"/") {
							t.Errorf("%s = %s", at, value)
						}
						if strings.HasSuffix(at, ".manifest.path") && value != path {
							t.Errorf("%s = %s, want %s", at, value, path)
						}
					}
				}
				for index, text := range append([]string{string(raw)}, strings.Split(strings.TrimSpace(said), "\n")...) {
					var value any
					if json.Unmarshal([]byte(text), &value) == nil {
						walk([]string{"answer", "event"}[min(index, 1)], value)
					}
				}
				slices.Sort(sources)
				want := slices.Sorted(slices.Values(save.sources))
				if name == "profile inspect" || name == "verify" {
					want = nil // they restore nothing
				}
				if got := slices.Compact(sources); !slices.Equal(got, want) {
					t.Errorf("sources = %q, want %q", got, want)
				}
			})
		}
	}
}

// A save that cannot be unpacked for a reason that is not its content has a message of its own, and the
// reason is in the detail.
func TestASaveThatCannotBeUnpackedSaysSo(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "manifest.jsonc")
	for kind, want := range map[string]struct {
		unpack                func(string) (string, error)
		code                  envelope.ErrorCode
		message, advice, says string
	}{
		"no write": {func(string) (string, error) { return "", errors.New("demo: input/output error") },
			envelope.ErrManifestParseError, "Endstate could not unpack this save.", "Try again.", "demo: input/output error"},
		"no folder": {func(string) (string, error) { return "", fmt.Errorf("%w: demo", bundle.ErrNoUnpackFolder) },
			envelope.ErrManifestParseError, "Endstate could not unpack this save.",
			"Make sure that Endstate can write in the folder PLACE, then try again.", "demo"},
		"no manifest after it": {func(string) (string, error) { return missing, nil },
			envelope.ErrManifestParseError, "Endstate could not unpack this save.", "Try again.", missing},
		"another manifest": {func(string) (string, error) { return "", fmt.Errorf("%w: demo", manifest.ErrBundleEntries) },
			envelope.ErrManifestValidationError, "The setup file holds two entries for its manifest or for its metadata.",
			"Create the setup file again, so that it holds one of each.", "demo"},
	} {
		for name, command := range unpackingCommands {
			t.Run(kind+"/"+name, func(t *testing.T) {
				path := saveOfEachPart(t)
				unpack := extractRebuildBundleFn
				t.Cleanup(func() { extractRebuildBundleFn = unpack })
				extractRebuildBundleFn = want.unpack
				var failure *envelope.Error
				captureStderr(t, func() {
					withMockDriver(&mockDriver{installed: map[string]bool{}, versions: map[string]string{}}, func() { _, failure = command(path) })
				})
				if failure == nil {
					t.Fatal("not refused")
				}
				advice := strings.Replace(want.advice, "PLACE", bundle.UnpackPlace(), 1)
				if failure.Code != want.code || failure.Message != want.message || failure.Remediation != advice {
					t.Errorf("%s %q %q", failure.Code, failure.Message, failure.Remediation)
				}
				if detail, _ := failure.Detail.(map[string]string); detail["path"] != path || !strings.Contains(detail["error"], want.says) {
					t.Errorf("detail %v", failure.Detail)
				}
			})
		}
	}
}
