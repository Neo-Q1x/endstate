// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// The warning about settings of an older save names only what the setup has.
func TestAnExceptionIsNamedOnlyWhenTheSetupHasIt(t *testing.T) {
	config := t.TempDir()
	t.Setenv("ENDSTATE_TEST_CONFIG", config)
	const target = "$ENDSTATE_TEST_CONFIG/demo/old"
	catalog := ownerCatalog()
	catalog["apps.demo"].Former = []modules.FormerTarget{{On: modules.PlatformOSes(), Module: "apps.demo", Type: "copy", Target: target, Reason: "It holds a login."}}
	entries := []manifest.RestoreEntry{{Type: "copy", Source: "./configs/demo/old", Target: target, Optional: true, FromModule: "apps.demo"}}
	setup := filepath.Join(t.TempDir(), "setup.jsonc")
	all := func(string) bool { return true }
	for _, want := range []int{0, 1} {
		owners := newRestoreEntryOwners(catalog, setup, "")
		if owners.withheld(entries[0]) == nil {
			t.Fatal("the entry is no exception")
		}
		got := owners.withheldWarnings(WarningRestoreEntriesNotSelected, entries, nil, false, func(manifest.RestoreEntry) bool { return true }, all)
		if len(got) != want {
			t.Errorf("warnings = %+v, want %d", got, want)
		}
		writeTree(t, filepath.Dir(setup), map[string]string{"configs/demo/old": "old"})
	}
}

// A save names a file for an app that this version does not know for the app, and another
// file of the same app comes back. The run names the file that stays behind.
func TestARestoreNamesAFileThatTheModuleDoesNotKnow(t *testing.T) {
	config := t.TempDir()
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	t.Setenv("ENDSTATE_TEST_CONFIG", config)
	setHome(t, t.TempDir())
	original := loadPlacementCatalogFn
	t.Cleanup(func() { loadPlacementCatalogFn = original })
	loadPlacementCatalogFn = func(string) (map[string]*modules.Module, error) {
		catalog := ownerCatalog()
		for _, module := range catalog {
			here := modules.PlatformVariant{Restore: module.Restore}
			module.Platforms = map[string]modules.PlatformVariant{"linux": here, "darwin": here}
		}
		return catalog, nil
	}
	const text = "This run does not restore these settings of demo: $ENDSTATE_TEST_CONFIG/demo/gone. " +
		"This version of Endstate does not know them as settings of this app on this system. " +
		"They stay in the setup, and you can copy them from there yourself."
	entries := `[
    { "type": "copy", "source": "./configs/demo/a", "target": "$ENDSTATE_TEST_CONFIG/demo/a", "fromModule": "apps.demo" },
    { "type": "copy", "source": "./configs/demo/gone", "target": "$ENDSTATE_TEST_CONFIG/demo/gone", "fromModule": "apps.demo" },
    { "type": "copy", "source": "./configs/demo/absent", "target": "$ENDSTATE_TEST_CONFIG/demo/absent", "optional": true, "fromModule": "apps.demo" },
    { "type": "copy", "source": "./configs/other/b", "target": "$ENDSTATE_TEST_CONFIG/other/b", "fromModule": "apps.other" }
  ]`
	named := func(warnings []CommandWarning) (got []CommandWarning) {
		for _, warning := range warnings {
			if warning.Code == WarningRestoreEntriesNotSelected {
				got = append(got, warning)
			}
		}
		return got
	}
	for _, goos := range []string{"linux", "darwin"} {
		for name, test := range map[string]struct {
			filter, only string
			restore      bool
			want         bool
		}{
			"no filter":      {"", "", true, true},
			"the app":        {"demo", "", true, true},
			"another app":    {"apps.other", "", true, false},
			"own part":       {"apps.other,_manifest", "", true, true},
			"only the app":   {"", "apps.demo", true, true},
			"only another":   {"", "apps.other", true, false},
			"restore is off": {"", "", false, false},
		} {
			t.Run(goos+"/"+name, func(t *testing.T) {
				onFreshLinux(t, func() {
					placeOnHostOS(t, goos)
					path := writeTempManifest(t, `{"version":1,"name":"demo","captureOs":"`+goos+`","apps":[],"restore":`+entries+`}`)
					writeTree(t, filepath.Dir(path), map[string]string{"configs/demo/a": "a", "configs/demo/gone": "gone", "configs/other/b": "b"})
					var want []CommandWarning
					if test.want {
						want = []CommandWarning{{Code: WarningRestoreEntriesNotSelected, ModuleID: "apps.demo", Message: text}}
					}
					applied, envErr := RunApply(ApplyFlags{Manifest: path, DryRun: true, EnableRestore: test.restore, RestoreFilter: test.filter, Only: test.only})
					if envErr != nil {
						t.Fatalf("RunApply: %+v", envErr)
					}
					if got := named(applied.(*ApplyResult).Warnings); !slices.EqualFunc(got, want, sameWarning) {
						t.Errorf("dry run: %+v, want %+v", got, want)
					}
					if !test.restore {
						return // a plan has no such option
					}
					planned, envErr := RunPlan(PlanFlags{Manifest: path, RestoreFilter: test.filter, Only: test.only})
					if envErr != nil {
						t.Fatalf("RunPlan: %+v", envErr)
					}
					if got := named(planned.(*PlanResult).Warnings); !slices.EqualFunc(got, want, sameWarning) {
						t.Errorf("plan: %+v, want %+v", got, want)
					}
				})
			})
		}
	}
	t.Run("live", func(t *testing.T) {
		onFreshLinux(t, func() {
			path := writeTempManifest(t, `{"version":1,"name":"demo","captureOs":"linux","apps":[],"restore":`+entries+`}`)
			writeTree(t, filepath.Dir(path), map[string]string{"configs/demo/a": "a", "configs/demo/gone": "gone", "configs/other/b": "b"})
			applied, envErr := RunApply(ApplyFlags{Manifest: path, EnableRestore: true})
			if envErr != nil {
				t.Fatalf("RunApply: %+v", envErr)
			}
			got := named(applied.(*ApplyResult).Warnings)
			if len(got) != 1 || got[0].ModuleID != "apps.demo" || !strings.Contains(got[0].Message, "demo/gone") {
				t.Errorf("warnings = %+v", got)
			}
			if tree := readTree(t, config); tree["demo/a"] != "a" || tree["demo/gone"] != "" {
				t.Errorf("restored %v", tree)
			}
		})
	})
	// A save also lists the optional files that the old computer did not have. Each command
	// names only what the setup has.
	for name, files := range map[string]map[string]string{
		"nothing stays behind": {"configs/demo/a": "a", "configs/other/b": "b"},
		"a file stays behind":  {"configs/demo/a": "a", "configs/other/b": "b", "configs/demo/gone": "gone"},
		"a folder does":        {"configs/demo/a": "a", "configs/other/b": "b", "configs/demo/gone/inside": "gone"},
	} {
		t.Run(name, func(t *testing.T) {
			onFreshLinux(t, func() {
				path := writeTempManifest(t, `{"version":1,"name":"demo","captureOs":"linux","apps":[],"restore":`+entries+`}`)
				writeTree(t, filepath.Dir(path), files)
				var want []CommandWarning
				if len(files) > 2 {
					want = []CommandWarning{{Code: WarningRestoreEntriesNotSelected, ModuleID: "apps.demo", Message: text}}
				}
				check := func(command string, warnings []CommandWarning) {
					if got := named(warnings); !slices.EqualFunc(got, want, sameWarning) {
						t.Errorf("%s: %+v, want %+v", command, got, want)
					}
				}
				for _, setup := range []string{path, archiveOf(t, path)} {
					planned, envErr := RunPlan(PlanFlags{Manifest: setup})
					if envErr != nil {
						t.Fatalf("RunPlan %s: %+v", setup, envErr)
					}
					check("plan "+filepath.Ext(setup), planned.(*PlanResult).Warnings)
				}
				for _, dryRun := range []bool{true, false} {
					applied, envErr := RunApply(ApplyFlags{Manifest: path, EnableRestore: true, DryRun: dryRun})
					if envErr != nil {
						t.Fatalf("RunApply: %+v", envErr)
					}
					check("apply", applied.(*ApplyResult).Warnings)
					rebuilt, envErr := RunRebuild(RebuildFlags{From: archiveOf(t, path), DryRun: dryRun, Confirm: !dryRun})
					if envErr != nil {
						t.Fatalf("RunRebuild: %+v", envErr)
					}
					check("rebuild", rebuilt.(*RebuildResult).Apply.(*ApplyResult).Warnings)
					for _, setup := range []string{path, archiveOf(t, path)} {
						restored, envErr := RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: dryRun})
						if envErr != nil {
							t.Fatalf("RunRestore %s: %+v", setup, envErr)
						}
						check("restore "+filepath.Ext(setup), restored.(*RestoreData).Warnings)
					}
				}
			})
		})
	}
}
