// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// In a save of an earlier version, a module with a folder for each version of its app has one file name
// for several places: the name that the file has there. Every answer names each saved file once.
func TestASavedFileIsNamedOnce(t *testing.T) {
	catalog, _, err := modules.GetCatalogWithDiagnostics(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range []string{"renoise", "cubase", "kleopatra", "rhinoceros"} {
		for _, system := range []string{`,"captureOs":"windows"`, ""} {
			t.Run(app+system, func(t *testing.T) {
				linuxHost{catalog: catalog}.use(t)
				var entries, names []string
				saved := map[string]string{}
				for _, def := range catalog["apps."+app].Restore {
					if !strings.HasPrefix(def.Target, "%") { // a registry key is no file
						continue
					}
					name := "configs/" + app + "/" + path.Base(strings.ReplaceAll(def.Target, `\`, "/"))
					entry, _ := json.Marshal(manifest.RestoreEntry{Type: def.Type, Source: "./" + name, Target: def.Target, Optional: true, FromModule: "apps." + app})
					entries, names, saved[name] = append(entries, string(entry)), append(names, name), "one"
				}
				slices.Sort(names)
				want := slices.Compact(slices.Clone(names))
				if len(want) == len(names) {
					t.Fatalf("%v: no name has two places", names)
				}
				file := writeTempManifest(t, `{"version":1,"name":"saved"`+system+`,"apps":[],"restore":[`+strings.Join(entries, ",")+`]}`)
				putHome(t, filepath.Dir(file), saved)

				check := func(answer string, staying []manifest.Staying) {
					t.Helper()
					var got []string
					for _, item := range staying {
						got = append(got, item.Path)
					}
					if slices.Sort(got); !slices.Equal(got, want) {
						t.Errorf("%s names %v, want %v", answer, got, want)
					}
				}
				raw, e := RunPlan(PlanFlags{Manifest: file})
				if e != nil {
					t.Fatal(e)
				}
				check("plan", raw.(*PlanResult).Staying)
				if raw, e = RunPlan(PlanFlags{Manifest: file, Target: "linux"}); e != nil {
					t.Fatal(e)
				}
				planned := raw.(*PlanResult)
				check("plan --target", planned.Staying)
				if len(planned.Modules) != 1 {
					t.Fatalf("modules %+v", planned.Modules)
				}
				check("the module of plan --target", planned.Modules[0].Staying)
				if raw, e = RunApply(ApplyFlags{Manifest: file, EnableRestore: true}); e != nil {
					t.Fatal(e)
				}
				check("apply", raw.(*ApplyResult).Staying)
			})
		}
	}
}

// A file that comes to one place is not named for another place that it had on Windows.
func TestAFileThatComesDoesNotStay(t *testing.T) {
	catalog, folder := inventedCatalog(t), t.TempDir()
	putHome(t, folder, map[string]string{"configs/paint/keys.ini": "[View]\n"})
	comes := crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\keys.ini`)
	stays := crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint 2\keys.ini`)
	for _, entries := range [][]manifest.RestoreEntry{{comes, stays}, {stays, comes}} {
		mf := taken(t, catalog, folder, entries...)
		if came, stayed := cameAndStayed(mf); len(came) != 1 || len(stayed) != 0 {
			t.Errorf("came %v, stayed %v", came, stayed)
		}
	}
}

// Of two reasons for one file, the one that asks the person for something is named.
func TestAFileWithTwoReasonsHasTheOneThatAsks(t *testing.T) {
	item := func(id, reason string) manifest.Staying {
		return manifest.Staying{ModuleID: id, Path: "configs/paint/a", Reason: reason}
	}
	none, again := item("apps.paint", manifest.StaysNoPlace), item("apps.paint", manifest.StaysSaveAgain)
	other := item("apps.viewer", manifest.StaysNoPlace)
	for _, staying := range [][]manifest.Staying{{none, other, again}, {again, other, none, none}} {
		if got := chosenStaying(staying, "", nil); !slices.Equal(got, []manifest.Staying{again, other}) {
			t.Errorf("%+v gives %+v", staying, got)
		}
	}
}

// restore writes no entry from Windows, so a lane that has only such entries leaves with them. The
// lane of a module with an entry of Linux stays.
func TestRestoreLeavesNoEmptyLane(t *testing.T) {
	entry := func(id, lane, place string) manifest.RestoreEntry {
		e := crossingFile(id, "./configs/one", "~/one")
		e.LegacyCaptureID, e.Place = lane, place
		return e
	}
	lane := func(id string) manifest.LegacyConfigLane {
		return manifest.LegacyConfigLane{CaptureID: "lane-" + id, ModuleID: "apps." + id}
	}
	mf := &manifest.Manifest{
		Restore:           []manifest.RestoreEntry{entry("apps.paint", "lane-paint", "~/one"), entry("apps.viewer", "lane-viewer", "~/one"), entry("apps.viewer", "lane-viewer", "")},
		LegacyConfigLanes: []manifest.LegacyConfigLane{lane("paint"), lane("viewer"), lane("studio")},
	}
	leftToApply(mf, inventedCatalog(t), "", "linux", "apply")
	var lanes []string
	for _, left := range mf.LegacyConfigLanes {
		lanes = append(lanes, left.ModuleID)
	}
	if len(mf.Restore) != 1 || mf.Restore[0].Place != "" || !slices.Equal(lanes, []string{"apps.viewer", "apps.studio"}) {
		t.Errorf("restores %+v, lanes %v", mf.Restore, lanes)
	}
}

// restore counts the entries without a module only when its filter takes them.
func TestRestoreCountsOwnEntriesThatItsFilterTakes(t *testing.T) {
	linuxHost{catalog: inventedCatalog(t), flatpak: true}.use(t)
	own := `{"type":"copy","source":"./own.ini","target":"%APPDATA%\\Own\\own.ini"}`
	file := writeTempManifest(t, `{"version":1,"name":"s","captureOs":"windows","apps":[],"restore":[`+savedKeys+`,`+own+`]}`)
	putHome(t, filepath.Dir(file), map[string]string{"configs/paint/keys.ini": "k", "own.ini": "own"})
	for filter, counts := range map[string]bool{"": true, "paint": false, "_manifest": true, "paint,_manifest": true} {
		raw, e := RunRestore(RestoreFlags{Manifest: file, EnableRestore: true, RestoreFilter: filter})
		if e != nil {
			t.Fatalf("%q: %+v", filter, e)
		}
		said := raw.(*RestoreData).Warnings
		if got := slices.ContainsFunc(said, func(w CommandWarning) bool { return strings.HasSuffix(w.Message, "do not come to Linux: 1.") }); got != counts {
			t.Errorf("%q: warnings %+v", filter, said)
		}
	}
}

// The command that brings the files also installs apps, and rebuild asks for a yes.
func TestTheHintOfRestoreNamesWhatItsCommandDoes(t *testing.T) {
	for command, options := range map[string][]string{"apply": {"--enable-restore"}, "rebuild": {"--from", "--confirm"}} {
		entry := crossingFile("apps.paint", "./configs/paint/keys.ini", "~/one")
		entry.Place = "~/one"
		said := leftToApply(&manifest.Manifest{Restore: []manifest.RestoreEntry{entry}}, inventedCatalog(t), "", "linux", command)
		if len(said) != 1 {
			t.Fatalf("%s: %+v", command, said)
		}
		for _, text := range append(options, command, "installs the apps") {
			if !strings.Contains(said[0].TerminalHint, text) {
				t.Errorf("%s: the hint %q has no %q", command, said[0].TerminalHint, text)
			}
		}
	}
}

// What a person can still bring makes a run partial, and only when the run restores that app.
func TestWhatStaysAndTheOutcome(t *testing.T) {
	for reason, asks := range map[string]bool{
		manifest.StaysNoPlace: false, manifest.StaysNotSaved: false,
		manifest.StaysSaveAgain: true, manifest.StaysEarlierSave: true, manifest.StaysNotCompared: true, manifest.StaysForAnother: true,
	} {
		result := &ApplyResult{Staying: []manifest.Staying{{ModuleID: "apps.paint", Path: "configs/paint/a", Reason: reason}}}
		want := map[bool]string{true: "partial", false: "complete"}[asks]
		if got := applyOutcome(result, nil, nil, true, false, false); got != want {
			t.Errorf("%s gives %s, want %s", reason, got, want)
		}
		if got := applyOutcome(result, nil, nil, false, false, false); got != "complete" {
			t.Errorf("%s without restore gives %s", reason, got)
		}
		if got := applyOutcome(result, map[string]bool{"apps.paint": true}, nil, true, false, false); got != "complete" {
			t.Errorf("%s of an app that was left out gives %s", reason, got)
		}
	}
}
