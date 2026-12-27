// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/configrestore"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/migration"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
)

func besideModule(warnings []CommandWarning) (held int) {
	for _, warning := range warnings {
		if warning.Code == WarningRestoreEntryBesideModule {
			held++
		}
	}
	return held
}

// A file of a module that is refused writes nothing, so an entry of the person for its place does not wait
// for it. It waits as before for what the module does write.
func TestAnEntryDoesNotWaitForAModuleFileThatIsRefused(t *testing.T) {
	large := `{"a":[` + strings.Repeat("1,", configdoc.SavedJSON.Values) + `1]}`
	for name, test := range map[string]struct {
		source, target string // of the entry of the person
		held           int
		want           string // app/settings.json after the restore
	}{
		"the same file":              {"./mine/settings.json", "app/settings.json", 0, "own"},
		"around it and another file": {"./mine", "app", 1, `{"before":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			f := newStopFixture(t, map[string]string{"app/settings.json": `{"before":1}`},
				map[string]string{"configs/x/settings.json": large, "configs/x/keys.json": "module", "mine/settings.json": "own"},
				manifest.RestoreEntry{Type: "merge-json", Source: "./configs/x/settings.json", Target: "app/settings.json", FromModule: "apps.x"},
				manifest.RestoreEntry{Type: "copy", Source: "./configs/x/keys.json", Target: "app/keys.json", FromModule: "apps.x"},
				manifest.RestoreEntry{Type: "copy", Source: test.source, Target: test.target})
			load := loadConfigRestoreCatalogFn
			t.Cleanup(func() { loadConfigRestoreCatalogFn = load })
			loadConfigRestoreCatalogFn = func(string) (map[string]*modules.Module, []modules.CatalogDiagnostic, error) {
				return map[string]*modules.Module{"apps.x": {ID: "apps.x", DisplayName: "X", Restore: []modules.RestoreDef{
					{Type: "merge-json", Source: "./payload/apps/x/settings.json", Target: filepath.Join(f.home, "app", "settings.json")},
					{Type: "copy", Source: "./payload/apps/x/keys.json", Target: filepath.Join(f.home, "app", "keys.json")}}}}, nil, nil
			}
			check := func(what string, data *RestoreData, tree map[string]string, settings, keys string) {
				t.Helper()
				if tree["app/settings.json"] != settings || tree["app/keys.json"] != keys {
					t.Errorf("%s gives %q", what, tree)
				}
				if held := besideModule(data.Warnings); held != test.held {
					t.Errorf("%s holds back %d entries, want %d: %+v", what, held, test.held, data.Warnings)
				}
				if !slices.ContainsFunc(data.Results, func(r restore.RestoreResult) bool {
					return r.Status == "failed" && r.Error == "settings.json is too large to be set up, so nothing was changed."
				}) {
					t.Errorf("%s does not say that the file of the module is too large: %+v", what, data.Results)
				}
			}
			preview, err := RunRestore(RestoreFlags{Manifest: f.manifest, EnableRestore: true, DryRun: true})
			if err != nil {
				t.Fatalf("%+v", err)
			}
			check("a preview", preview.(*RestoreData), f.tree(), `{"before":1}`, "")
			check("a restore", f.restore(f.manifest), f.tree(), test.want, "module")
			f.revert()
			f.homeIs("the revert", f.before)
		})
	}
}

// The same for a config set, which is refused as a whole.
func TestAnEntryDoesNotWaitForAConfigSetThatIsRefused(t *testing.T) {
	for _, refused := range []bool{false, true} {
		t.Run(fmt.Sprint(refused), func(t *testing.T) {
			runtime, final := configRestoreExecutionFixture(t, "capture-a")
			target, setup := filepath.Join(t.TempDir(), "settings.json"), t.TempDir()
			write(t, filepath.Join(setup, "own.json"), "own")
			runtime.notes = &commandNotes{}
			runtime.inputs.ordinaryRestores = []manifest.RestoreEntry{{Type: "copy", Source: "./own.json", Target: target}}
			restoreExecutionSeams(t, beginLiveConfigRestoreFn,
				func(context.Context, migration.StageRequest) (*migration.StageResult, error) {
					return &migration.StageResult{Root: t.TempDir()}, nil
				},
				func(context.Context, configrestore.Request) (*configrestore.MaterializedSet, error) {
					if refused {
						return nil, fmt.Errorf("materialize: %w", configdoc.TooLarge(target))
					}
					return &configrestore.MaterializedSet{Actions: []configrestore.Action{{Kind: configrestore.ActionCopy, Target: target}}}, nil
				},
				executeLiveConfigRestoreSetFn,
			)
			session := &configRestoreExecutionSession{runtime: runtime, coordinator: &staticConfigRestoreCoordinator{preview: final, final: final}}
			result, err := session.Execute(context.Background(), configRestoreExecutionOptions{RestoreEnabled: true, DryRun: true, StateDir: t.TempDir(), ManifestDir: setup})
			if err != nil {
				t.Fatalf("%+v", err)
			}
			if set := result.Plan.Sets[0].Resolution; refused && set.Status != planner.StatusFailed {
				t.Errorf("the set: %+v", set)
			}
			at := slices.IndexFunc(result.Results, func(r restore.RestoreResult) bool { return r.Target == target && r.ConfigSetID == "" })
			if at < 0 || (result.Results[at].Status == "restored") != refused || besideModule(runtime.notes.warnings) != map[bool]int{false: 1, true: 0}[refused] {
				t.Errorf("results %+v, warnings %+v", result.Results, runtime.notes.warnings)
			}
		})
	}
}

// A person leaves out an app or its module, and has an entry of their own in its place. The module leaves,
// and the entry stays whole and is named, since nobody checked it.
func TestAnEntryOfThePersonStaysWhenTheModuleOfItsPlaceLeaves(t *testing.T) {
	for kind, text := range map[string]string{
		"without config sets": `{"id":"apps.other","displayName":"Other","sensitivity":"low","matches":{"winget":["Ex.Other"]},
 "capture":{"files":[{"source":"~/.other/user","dest":"apps/other/user"}]},
 "restore":[{"type":"copy","source":"./payload/apps/other/user","target":"~/.other/user"}]}`,
		"with config sets": `{"id":"apps.other","displayName":"Other","sensitivity":"low","moduleSchemaVersion":3,"platforms":{"windows":{
 "realization":"endstate-restore","matches":{"winget":["Ex.Other"],"pathExists":["${home}/.other"]},
 "capture":{"files":[{"source":"${home}/.other/user","dest":"apps/other/user"}]},
 "restore":[{"type":"copy","source":"./payload/apps/other/user","target":"${home}/.other/user"}]}}}`,
	} {
		for _, exclude := range []string{"ex-other", "apps.other"} {
			for _, saved := range []bool{false, true} { // the entry is in a setup by hand, or beside the module in a save
				t.Run(fmt.Sprintf("%s, %s, in a save %v", kind, exclude, saved), func(t *testing.T) {
					put, capture := computerWith(t, "windows", []aProgram{{id: "first", name: "First", named: map[string][]string{"windows winget": {"Ex.First"}}},
						{id: "other", name: "Other", named: map[string][]string{"windows winget": {"Ex.Other"}}}})
					put([]aCopy{{"winget", "Ex.First", "First"}, {"winget", "Ex.Other", "Other"}})
					writeRepoFile(t, os.Getenv("ENDSTATE_ROOT"), "modules/apps/other/module.jsonc", text)
					putHome(t, os.Getenv("HOME"), map[string]string{".other/user/a.json": "now"})
					dir := t.TempDir()
					putFile(t, filepath.Join(dir, "mine", "own.lua"), "own")
					setup := write(t, filepath.Join(dir, "setup.jsonc"), `{"version":1,"name":"mine","apps":[{"id":"ex-other","refs":{"windows":"Ex.Other"}}],
 "restore":[{"type":"copy","source":"./mine","target":"~/.other/user"}]}`)
					if saved {
						both, err := capture(CaptureFlags{Update: true, Manifest: setup})
						if err != nil {
							t.Fatalf("%+v", err)
						}
						setup = both.Path
					}
					now, err := capture(CaptureFlags{Update: true, Manifest: setup, Exclude: exclude})
					if err != nil {
						t.Fatalf("%+v", err)
					}
					if slices.Contains(now.Apps, "ex-other") != (exclude == "apps.other") {
						t.Errorf("the apps are %q", now.Apps)
					}
					extracted, extractErr := bundle.ExtractBundle(now.Path)
					if extractErr != nil {
						t.Fatal(extractErr)
					}
					defer os.RemoveAll(filepath.Dir(extracted))
					mf, loadErr := manifest.LoadManifest(extracted)
					if loadErr != nil {
						t.Fatal(loadErr)
					}
					if slices.Contains(mf.ConfigModules, "apps.other") || slices.ContainsFunc(mf.ConfigCaptures, func(c manifest.ConfigCapture) bool { return c.ModuleID == "apps.other" }) ||
						slices.ContainsFunc(mf.Restore, func(e manifest.RestoreEntry) bool { return e.FromModule == "apps.other" }) {
						t.Errorf("the module stays: %q, %+v, %+v", mf.ConfigModules, mf.ConfigCaptures, mf.Restore)
					}
					own := slices.DeleteFunc(slices.Clone(mf.Restore), func(e manifest.RestoreEntry) bool { return e.FromModule != "" })
					if len(own) != 1 || textsBelow(t, filepath.Dir(extracted))["mine/own.lua"] != "own" {
						t.Errorf("the entry of the person does not stay: %+v, %q", mf.Restore, now.Entries)
					}
					if !slices.ContainsFunc(now.Warnings, func(w CommandWarning) bool {
						return w.Code == "earlier_settings_unchecked" && strings.Contains(w.Message, "~/.other/user")
					}) {
						t.Errorf("the entry is not named: %+v", now.Warnings)
					}
				})
			}
		}
	}
}
