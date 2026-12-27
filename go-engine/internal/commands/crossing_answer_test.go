// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// The answers name each saved setting that stays, and only what a person can still bring makes
// a run partial.
func TestTheAnswersNameWhatStays(t *testing.T) {
	const (
		savedWindows  = `{"type":"copy","source":"./configs/paint/windows.ini","target":"%APPDATA%\\Paint\\windows.ini","optional":true,"fromModule":"apps.paint"}`
		savedFolder   = `{"type":"copy","source":"./configs/paint/Paint","target":"%APPDATA%\\Paint","optional":true,"fromModule":"apps.paint"}`
		savedRegistry = `{"type":"registry-set","key":"HKCU\\Software\\Own","valueName":"Colour","valueType":"REG_SZ","data":"red"}`
		ownCheck      = `,"verify":[{"type":"file-exists","path":"%APPDATA%\\Own\\notes.txt"}]`
		moduleCheck   = `,"verify":[{"type":"file-exists","path":"%APPDATA%\\Paint\\keys.ini"}]`
		windowsIni    = "configs/paint/windows.ini"
		folder        = "configs/paint/Paint"
		ownValue      = `HKCU\Software\Own\Colour`
		skip          = `{"version":1,"target":"linux","apps":{"winget:Example.Paint":{"skip":true}}}`
	)
	catalog := inventedCatalog(t, `"secrets": {`, `"verify": [ { "type": "file-exists", "path": "%APPDATA%\\Paint\\keys.ini" } ], "secrets": {`)
	for name, state := range map[string]struct {
		entries, settings, more string
		noApp, noCatalogue      bool
		choices, only, filter   string
		off                     bool
		stays                   map[string]string // the reason of each path
		partial                 bool
		notCarried              []string // what the warnings name: a module, or "checks"
		files                   string   // of Paint in plan --target
	}{
		"everything comes":              {entries: savedKeys + "," + savedBrushes, more: moduleCheck, files: "restored"},
		"a part stays":                  {entries: savedKeys + "," + savedWindows, stays: map[string]string{windowsIni: "no_place_on_this_system"}, files: "partly"},
		"nothing comes":                 {entries: savedWindows, stays: map[string]string{windowsIni: "no_place_on_this_system"}, notCarried: []string{"apps.paint"}, files: "stays"},
		"only a preference comes":       {entries: savedWindows, settings: savedSmooth, stays: map[string]string{windowsIni: "no_place_on_this_system"}, files: "stays"},
		"a new save brings it":          {entries: savedFolder, stays: map[string]string{folder: "save_again"}, partial: true, notCarried: []string{"apps.paint"}, files: "stays"},
		"a new save brings more":        {entries: savedFolder, settings: savedSmooth, stays: map[string]string{folder: "save_again"}, partial: true, files: "stays"},
		"restore is off":                {entries: savedFolder, off: true, stays: map[string]string{folder: "save_again"}, notCarried: []string{"apps.paint"}, files: "stays"},
		"the app is left out":           {entries: savedFolder, choices: skip, stays: map[string]string{folder: "save_again"}, notCarried: []string{"apps.paint"}, files: "stays"},
		"another app is chosen":         {entries: savedFolder + "," + savedViewer, only: "viewer"},
		"another module is chosen":      {entries: savedFolder + "," + savedViewer, filter: "viewer", notCarried: []string{"apps.paint"}, files: "stays"},
		"an entry of the old computer":  {entries: savedRegistry, stays: map[string]string{ownValue: "no_place_on_this_system"}},
		"a check of the old computer":   {entries: savedKeys, more: ownCheck, notCarried: []string{"checks"}, files: "restored"},
		"the catalogue cannot be read":  {entries: savedKeys, noApp: true, noCatalogue: true, stays: map[string]string{"configs/paint/keys.ini": "not_compared"}, partial: true, notCarried: []string{"apps.paint"}},
		"nothing of the setup is saved": {},
	} {
		t.Run(name, func(t *testing.T) {
			home := linuxHost{catalog: catalog, flatpak: true, nix: true}.use(t)
			if state.noCatalogue {
				loadPlacementCatalogFn = func(string) (map[string]*modules.Module, error) { return nil, errors.New("unreadable") }
			}
			putHome(t, home, map[string]string{paintKeys: "[View]\nsmooth=false\n"})
			apps := paintApp + "," + viewerApp
			if state.noApp {
				apps = ""
			}
			file := saveFromWindows(t, apps, state.entries, state.settings, state.more)
			choices := ""
			if state.choices != "" {
				choices = writeTempManifest(t, state.choices)
			}
			check := func(command string, staying []manifest.Staying, warnings []CommandWarning) {
				t.Helper()
				stays := map[string]string{}
				for _, item := range staying {
					stays[item.Path] = item.Reason
					if item.Message == "" || item.Reason == "save_again" && !strings.Contains(item.Message, "new save on the old computer") {
						t.Errorf("%s: %s says %q", command, item.Path, item.Message)
					}
				}
				if staying == nil || !maps.Equal(stays, state.stays) {
					t.Errorf("%s: stays %v, want %v", command, stays, state.stays)
				}
				var named []string
				for _, w := range warnings {
					if w.Code != WarningConfigNotCarried {
						continue
					}
					if strings.Contains(strings.ToLower(w.Message), "files of paint to") {
						named = append(named, "apps.paint")
					} else {
						named = append(named, "checks")
					}
					if strings.Contains(strings.ToLower(w.Message), "viewer") {
						t.Errorf("%s: %s", command, w.Message)
					}
				}
				if !slices.Equal(named, state.notCarried) {
					t.Errorf("%s: not carried %v, want %v", command, named, state.notCarried)
				}
			}
			raw, e := RunPlan(PlanFlags{Manifest: file, Choices: choices, Only: state.only, RestoreFilter: state.filter})
			if e != nil {
				t.Fatalf("plan: %+v", e)
			}
			check("plan", raw.(*PlanResult).Staying, raw.(*PlanResult).Warnings)
			if state.filter == "" && !state.noCatalogue {
				raw, e = RunPlan(PlanFlags{Manifest: file, Choices: choices, Only: state.only, Target: "linux"})
				if e != nil {
					t.Fatalf("plan --target: %+v", e)
				}
				there := raw.(*PlanResult)
				check("plan --target", there.Staying, there.Warnings)
				for _, module := range there.Modules {
					if module.ModuleID == "apps.paint" && (module.Files != state.files || len(module.Staying) != len(state.stays)) {
						t.Errorf("plan --target: %+v, want %s with %d that stay", module, state.files, len(state.stays))
					}
				}
			}
			for _, command := range []string{"preview", "apply", "rebuild"} {
				if command == "rebuild" {
					raw, e = RunRebuild(RebuildFlags{From: file, Confirm: true, NoRestore: state.off, Choices: choices, Only: state.only, RestoreFilter: state.filter})
					if rebuilt, ok := raw.(*RebuildResult); ok {
						raw = rebuilt.Apply
					}
				} else {
					raw, e = RunApply(ApplyFlags{Manifest: file, EnableRestore: !state.off, DryRun: command == "preview", Choices: choices, Only: state.only, RestoreFilter: state.filter})
				}
				if e != nil {
					t.Fatalf("%s: %+v", command, e)
				}
				applied := raw.(*ApplyResult)
				check(command, applied.Staying, applied.Warnings)
				want := "complete"
				if state.partial {
					want = "partial"
				} else if command == "preview" {
					want = "preview"
				}
				if applied.Outcome != want {
					t.Errorf("%s: outcome %s, want %s; %+v", command, applied.Outcome, want, applied.ConfigResolutions)
				}
			}
			if _, err := os.Stat(filepath.Join(home, ".var/app/org.example.Paint/config/paint/account.json")); err == nil {
				t.Error("the login of an older save was written")
			}
		})
	}
}

// Somebody wrote this setup for the computer that opens it, so an entry that cannot run there
// is a mistake that they can correct.
func TestAnOwnEntryForAnotherSystemIsNamed(t *testing.T) {
	linuxHost{catalog: inventedCatalog(t), flatpak: true}.use(t)
	file := writeTempManifest(t, `{"version":1,"name":"own","apps":[`+paintApp+`],"restore":[
		{"type":"copy","source":"./own/notes.txt","target":"%APPDATA%\\Own\\notes.txt"},
		{"type":"copy","source":"./own/notes.txt","target":"~/notes.txt"}]}`)
	putHome(t, filepath.Dir(file), map[string]string{"own/notes.txt": "n"})
	raw, e := RunPlan(PlanFlags{Manifest: file})
	if e != nil {
		t.Fatal(e)
	}
	planned := raw.(*PlanResult).Staying
	for restores, want := range map[bool]string{true: "partial", false: "complete"} {
		if raw, e = RunApply(ApplyFlags{Manifest: file, EnableRestore: restores}); e != nil {
			t.Fatal(e)
		}
		applied := raw.(*ApplyResult)
		if len(applied.Staying) != 1 || applied.Staying[0].Path != "own/notes.txt" || applied.Staying[0].Reason != manifest.StaysForAnother || !slices.Equal(planned, applied.Staying) {
			t.Errorf("plan %+v, apply %+v", planned, applied.Staying)
		}
		if applied.Outcome != want {
			t.Errorf("restore %t: outcome %s, want %s", restores, applied.Outcome, want)
		}
	}
}

// restore looks at no app, so it cannot know the copy that a file is for.
func TestRestoreSaysWhyASaveOfAnotherSystemBringsNothing(t *testing.T) {
	home := linuxHost{catalog: inventedCatalog(t), flatpak: true}.use(t)
	file := saveFromWindows(t, paintApp, savedKeys, "", "")
	raw, e := RunRestore(RestoreFlags{Manifest: file, EnableRestore: true})
	if e != nil {
		t.Fatal(e)
	}
	said := raw.(*RestoreData).Warnings
	if len(said) != 1 || said[0].Code != WarningConfigNotCarried || !strings.Contains(said[0].Message, "apply") {
		t.Errorf("warnings %+v", said)
	}
	if _, err := os.Stat(filepath.Join(home, paintKeys)); err == nil {
		t.Error("restore wrote a file")
	}
}
