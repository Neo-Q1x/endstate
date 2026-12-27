// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A save from before the engine wrote the system into it comes from Windows.
func TestASaveWithoutASystemBringsItsProvenFiles(t *testing.T) {
	catalog := inventedCatalog(t)
	home := linuxHost{catalog: catalog, flatpak: true, nix: true}.use(t)
	entries := strings.Join([]string{
		savedKeys, savedViewer,
		`{"type":"copy","source":"./configs/paint/windows.ini","target":"%APPDATA%\\Paint\\windows.ini","optional":true,"fromModule":"apps.paint"}`,
		`{"type":"copy","source":"./configs/paint/brushes","target":"%APPDATA%\\Elsewhere\\brushes","optional":true,"fromModule":"apps.paint"}`,
	}, ",")
	file := saveFromWindows(t, paintApp+","+viewerApp, entries, savedSmooth, "")
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, file, strings.Replace(string(text), `"captureOs":"windows",`, "", 1))
	putHome(t, home, map[string]string{paintKeys: "[View]\nsmooth=false\n"})
	raw, e := RunPlan(PlanFlags{Manifest: file})
	if e != nil {
		t.Fatal(e)
	}
	planned := raw.(*PlanResult)
	if raw, e = RunApply(ApplyFlags{Manifest: file, EnableRestore: true}); e != nil {
		t.Fatal(e)
	}
	applied := raw.(*ApplyResult)
	for command, staying := range map[string][]manifest.Staying{"plan": planned.Staying, "apply": applied.Staying} {
		var names []string
		for _, item := range staying {
			names = append(names, item.ModuleID+" "+item.Path+" "+item.Reason)
		}
		if want := []string{"apps.paint configs/paint/windows.ini no_place_on_this_system", "apps.paint configs/paint/brushes no_place_on_this_system"}; !slices.Equal(names, want) {
			t.Errorf("%s: stays %q", command, names)
		}
	}
	for place, want := range map[string]string{paintKeys: "[View]\nsmooth=true\nnew=1\n", "settings/viewer/config": "carried"} {
		if got, err := os.ReadFile(filepath.Join(home, place)); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", place, got, err)
		}
	}
	if applied.Outcome != "complete" || len(applied.Settings)+len(planned.Settings) != 0 {
		t.Errorf("outcome %s, preferences %+v %+v", applied.Outcome, planned.Settings, applied.Settings)
	}
}

// A module that names its Linux places in across brings the same files of such a save as one
// that has them in a list of its own.
func TestAcrossBringsWhatTheListForLinuxBrought(t *testing.T) {
	linuxHost{}.use(t)
	entry := func(name string) string {
		return `{ "type": "copy", "source": "./payload/apps/paint/` + name + `", "target": "~/.var/app/org.example.Paint/` + map[string]string{"keys.ini": "config", "brushes": "data"}[name] + `/paint/` + name + `", "backup": true, "optional": true, "exclude": ["**\\*.bak"] }`
	}
	withList := inventedCatalog(t,
		`, "across": { "linux": "~/.var/app/org.example.Paint/config/paint/keys.ini" }`, "",
		`, "across": { "linux": "~/.var/app/org.example.Paint/data/paint/brushes" }`, "",
		`, "across": { "linux": "~/.var/app/org.example.Paint/data/paint/styles" }`, "",
		`"dnf": ["paint"] }`, `"dnf": ["paint"] }, "restore": [`+entry("keys.ini")+`,`+entry("brushes")+`]`)
	dir := t.TempDir()
	putHome(t, dir, map[string]string{"configs/paint/keys.ini": "k", "configs/paint/brushes/b": "b"})
	brought := map[string][]manifest.RestoreEntry{}
	for name, catalog := range map[string]map[string]*modules.Module{"list": withList, "across": inventedCatalog(t)} {
		mf := &manifest.Manifest{Version: 1, Restore: []manifest.RestoreEntry{
			crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\keys.ini`), crossingFile("apps.paint", "./configs/paint/brushes", `%APPDATA%\Paint\brushes`),
		}}
		takeSaved(mf, catalog, "linux", newRestoreEntryOwners(catalog, filepath.Join(dir, "manifest.jsonc"), ""))
		if warnings := projectConfig(mf, catalog, "linux"); len(warnings) != 0 || len(mf.Staying) != 0 {
			t.Errorf("%s: %+v, %+v", name, warnings, mf.Staying)
		}
		for _, entry := range mf.Restore {
			entry.Place, entry.Exclude = "", nil
			brought[name] = append(brought[name], entry)
		}
	}
	if len(brought["list"]) != 2 || !slices.EqualFunc(brought["list"], brought["across"], func(a, b manifest.RestoreEntry) bool {
		return a.Type == b.Type && a.Source == b.Source && a.Target == b.Target && a.Backup == b.Backup && a.Optional == b.Optional && a.FromModule == b.FromModule
	}) {
		t.Errorf("list %+v\nacross %+v", brought["list"], brought["across"])
	}
}

// Every list of the engine knows the app that a file from another system belongs to, also with
// the file in the folder of another copy.
func TestAFileFromAnotherSystemHasItsModuleEverywhere(t *testing.T) {
	for name, host := range map[string]linuxHost{"a Flatpak": {flatpak: true}, "a distribution package": {installed: map[string]bool{"paint": true}}} {
		t.Run(name, func(t *testing.T) {
			host.catalog = inventedCatalog(t)
			host.use(t)
			file := saveFromWindows(t, paintApp+","+viewerApp, savedKeys+","+savedBrushes, "", "")
			owned := func(command string, rows []RestoreEntryRow, warnings []CommandWarning) {
				t.Helper()
				if len(rows) != 2 {
					t.Errorf("%s: %d rows", command, len(rows))
				}
				for _, row := range rows {
					if row.Module != "apps.paint" || row.DisplayName != "Paint" || row.ClaimedModule != "" || row.Selected != nil && !*row.Selected {
						t.Errorf("%s: %+v", command, row)
					}
				}
				for _, w := range warnings {
					if strings.HasPrefix(w.Code, "restore_entr") {
						t.Errorf("%s: %+v", command, w)
					}
				}
			}
			for _, flags := range []ApplyFlags{{}, {RestoreFilter: "paint"}, {Only: "paint"}} {
				raw, e := RunPlan(PlanFlags{Manifest: file, RestoreFilter: flags.RestoreFilter, Only: flags.Only})
				if e != nil {
					t.Fatal(e)
				}
				owned("plan", raw.(*PlanResult).RestoreEntries, raw.(*PlanResult).Warnings)
				for _, dryRun := range []bool{true, false} {
					flags.Manifest, flags.EnableRestore, flags.DryRun = file, true, dryRun
					raw, e := RunApply(flags)
					if e != nil {
						t.Fatal(e)
					}
					applied := raw.(*ApplyResult)
					owned("apply", applied.RestoreEntries, applied.Warnings)
					if offered := applied.RestoreModulesAvailable; len(offered) != 1 || offered[0].ID != "apps.paint" || offered[0].EntryCount != 2 {
						t.Errorf("offered %+v", offered)
					}
				}
			}
		})
	}
}

// The other computer decides which files come, whatever system makes the plan.
func TestAPlanForLinuxNamesTheFilesOnWindows(t *testing.T) {
	linuxHost{catalog: inventedCatalog(t)}.use(t)
	placeOnHostOS(t, "windows")
	file := saveFromWindows(t, paintApp, savedKeys+","+savedBrushes, "", "")
	raw, e := RunPlan(PlanFlags{Manifest: file, Target: "linux"})
	if e != nil {
		t.Fatal(e)
	}
	planned := raw.(*PlanResult)
	if len(planned.Modules) != 1 || planned.Modules[0].Files != planFilesRestored || len(planned.Staying) != 0 {
		t.Errorf("modules %+v, stays %+v", planned.Modules, planned.Staying)
	}
	for _, w := range planned.Warnings {
		if strings.HasPrefix(w.Code, "restore_entr") || w.Code == WarningConfigNotCarried {
			t.Errorf("%+v", w)
		}
	}
}
