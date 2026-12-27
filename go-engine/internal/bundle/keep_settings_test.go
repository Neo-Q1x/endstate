// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// keptText is what the save restores for each module, with the text of the files.
func keptText(t *testing.T, path string) (texts []string, saved *manifest.Manifest) {
	t.Helper()
	everyFileHasAnOwner(t, path)
	saved, _ = loadCaptureBundle(t, path)
	root := filepath.Dir(extractCaptureBundle(t, path))
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, entry := range saved.Restore {
		if !strings.HasPrefix(entry.Source, "./") {
			t.Errorf("a source that is no file of the save: %+v", entry)
			continue
		}
		texts = append(texts, entry.FromModule+": "+read(entry.Source)+" to "+filepath.Base(entry.Target))
	}
	for _, capture := range saved.ConfigCaptures {
		read(capture.CaptureModule.SnapshotPath)
		for _, file := range capture.PayloadManifest {
			texts = append(texts, capture.ModuleID+": "+read(filepath.Join(capture.PayloadRoot, file.RelativePath)))
		}
	}
	slices.Sort(texts)
	return texts, saved
}

// flatModule has one settings file, which is written with text, and a check.
func flatModule(t *testing.T, dir, id, target, text string) *modules.Module {
	t.Helper()
	short := strings.TrimPrefix(id, "apps.")
	file := filepath.Join(dir, short+".json")
	writeCaptureFile(t, file, []byte(text))
	return &modules.Module{ID: id, DisplayName: short, Matches: modules.MatchCriteria{Winget: []string{"Ex." + short}},
		Capture: &modules.CaptureDef{Files: []modules.CaptureFile{{Source: file, Dest: "apps/" + short + "/" + short + ".json"}}},
		Restore: []modules.RestoreDef{{Type: "copy", Source: "./payload/apps/" + short + "/" + short + ".json", Target: filepath.Join(dir, "to", target)}},
		Verify:  []modules.VerifyDef{{Type: "file-exists", Path: filepath.Join(dir, "to", target)}}}
}

// A new save takes over what an earlier one has of the modules that this run does not read. The bytes
// stay, whatever kind of module the run reads now.
func TestABundleKeepsTheSettingsOfAnEarlierSave(t *testing.T) {
	const a, b = "apps.a", "apps.b"
	type of struct {
		dir   string
		flat  map[string]*modules.Module
		plan  ConfigSetCapturePlan
		other *modules.Module // writes the same file as a
	}
	cases := map[string]struct {
		first func(of) ([]*modules.Module, []ConfigSetCapturePlan)
		now   func(of) ([]*modules.Module, []ConfigSetCapturePlan)
		drop  map[string]bool
		want  []string
		check []string // the base names of the checks
	}{
		"a flat module beside another": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) {
				return []*modules.Module{o.flat[a], o.flat[b]}, nil
			},
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) { return []*modules.Module{o.flat[b]}, nil }, nil,
			[]string{"apps.a: a first to a", "apps.b: b now to b"}, []string{"a", "b"}},
		"a flat module beside generations": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) { return []*modules.Module{o.flat[a]}, nil },
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) {
				return []*modules.Module{o.plan.Module}, []ConfigSetCapturePlan{o.plan}
			}, nil,
			[]string{"apps.a: a first to a", "apps.v2: v2 now"}, []string{"a"}},
		"generations beside a flat module": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) {
				return []*modules.Module{o.plan.Module, o.flat[a]}, []ConfigSetCapturePlan{o.plan}
			},
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) { return []*modules.Module{o.flat[b]}, nil }, nil,
			[]string{"apps.a: a first to a", "apps.b: b now to b", "apps.v2: v2 first"}, []string{"a", "b"}},
		"the last generation goes": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) {
				return []*modules.Module{o.plan.Module, o.flat[a]}, []ConfigSetCapturePlan{o.plan}
			},
			func(of) ([]*modules.Module, []ConfigSetCapturePlan) { return nil, nil }, map[string]bool{"apps.v2": true},
			[]string{"apps.a: a first to a"}, []string{"a"}},
		"a module goes": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) {
				return []*modules.Module{o.flat[a], o.flat[b]}, nil
			},
			func(of) ([]*modules.Module, []ConfigSetCapturePlan) { return nil, nil }, map[string]bool{a: true},
			[]string{"apps.b: b first to b"}, []string{"b"}},
		"one file of two apps": {
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) { return []*modules.Module{o.flat[a]}, nil },
			func(o of) ([]*modules.Module, []ConfigSetCapturePlan) { return []*modules.Module{o.other}, nil }, nil,
			[]string{"apps.a: a first to a"}, []string{"a"}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			at := func(when string) of {
				o := of{dir: dir, flat: map[string]*modules.Module{}}
				for _, id := range []string{a, b} {
					o.flat[id] = flatModule(t, dir, id, strings.TrimPrefix(id, "apps."), strings.TrimPrefix(id, "apps.")+" "+when)
				}
				o.other = flatModule(t, dir, "apps.other", "a", "other "+when)
				root := filepath.Join(dir, "v2")
				writeCaptureFile(t, filepath.Join(root, "prefs.json"), []byte("v2 "+when))
				o.plan = testGenerationCapturePlan(t, "apps.v2", "instance-a", root, false, false)
				return o
			}
			o := at("first")
			mods, plans := test.first(o)
			request := testCaptureBundleRequest(t, dir, mods, plans)
			if _, err := CreateCaptureBundle(request); err != nil {
				t.Fatal(err)
			}
			o = at("now")
			mods, plans = test.now(o)
			request.Modules, request.GenerationPlans = mods, plans
			catalog := map[string]*modules.Module{"apps.v2": o.plan.Module, "apps.other": o.other}
			for id, m := range o.flat {
				catalog[id] = m
			}
			request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: catalog, Excluded: test.drop}
			for range 2 { // the second time it reads its own save, and nothing is new
				if _, err := CreateCaptureBundle(request); err != nil {
					t.Fatal(err)
				}
				got, saved := keptText(t, request.OutputPath)
				if !slices.Equal(got, test.want) {
					t.Errorf("the save restores\n got %q\nwant %q", got, test.want)
				}
				var checks []string
				for _, check := range saved.Verify {
					checks = append(checks, filepath.Base(check.Path))
				}
				slices.Sort(checks)
				if !slices.Equal(checks, test.check) {
					t.Errorf("checks = %q, want %q", checks, test.check)
				}
			}
		})
	}
}

// A manifest by hand has its files beside it and names no module. A save of an engine from before
// restore entries named their module says it with the folder.
func TestABundleKeepsRestoreEntriesWithoutAModule(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "by-hand.jsonc")
	writeCaptureFile(t, filepath.Join(dir, "mine", "notes.txt"), []byte("notes"))
	writeCaptureFile(t, filepath.Join(dir, "configs", "a", "a.json"), []byte("a first"))
	old, _ := json.Marshal(filepath.Join(dir, "to", "b")) // b reads this file now
	writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}], // by hand
  "configModules":["apps.a"],
  "verify":[{"type":"command-exists","command":"mine"},{"type":"command-exists","command":"gone","fromModule":"apps.gone"}],
  "restore":[{"type":"copy","source":"./mine/notes.txt","target":`+string(old)+`},{"type":"copy","source":"./mine/notes.txt","target":"~/notes.txt"},
    {"type":"copy","source":"./mine/missing.txt","target":"~/missing.txt","optional":true},
    {"type":"copy","source":"./configs/a/a.json","target":"~/a"}]}`))
	b := flatModule(t, dir, "apps.b", "b", "b now")
	request := testCaptureBundleRequest(t, dir, []*modules.Module{b}, nil)
	request.Keep = &KeptSettings{Save: save, Excluded: map[string]bool{"apps.gone": true}}
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	entries := zipEntryNames(t, request.OutputPath)
	for _, name := range []string{"mine/notes.txt", "configs/a/a.json", "configs/b/b.json"} {
		if !slices.Contains(entries, name) {
			t.Errorf("the save has no %s: %q", name, entries)
		}
	}
	saved, metadata := loadCaptureBundle(t, request.OutputPath)
	if len(saved.Restore) != 4 || !slices.Equal(saved.ConfigModules, []string{"apps.a", "apps.b"}) || !slices.Equal(metadata.ConfigModulesIncluded, []string{"a", "b"}) ||
		!slices.ContainsFunc(saved.Restore, func(e manifest.RestoreEntry) bool { return e.FromModule == "apps.a" && e.Target == "~/a" }) {
		t.Errorf("restore %+v, modules %q, metadata %q", saved.Restore, saved.ConfigModules, metadata.ConfigModulesIncluded)
	}
	if len(saved.Verify) != 2 || slices.ContainsFunc(saved.Verify, func(v manifest.VerifyEntry) bool { return v.Command == "gone" }) {
		t.Errorf("checks %+v", saved.Verify)
	}

	writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"restore":[{"type":"copy","source":"../elsewhere.txt","target":"~/x"}]}`))
	_ = os.WriteFile(filepath.Join(filepath.Dir(dir), "elsewhere.txt"), []byte("elsewhere"), 0o600)
	result, err := CreateCaptureBundle(request)
	if err != nil || len(result.Earlier) != 1 || len(result.Earlier[0].Outside) != 1 || result.Earlier[0].Outside[0].Target != "~/x" {
		t.Fatalf("a source outside the folder of the save: %+v, %v", result, err)
	}
	if saved, _ := loadCaptureBundle(t, request.OutputPath); len(saved.Restore) != 1 || saved.Restore[0].FromModule != "apps.b" {
		t.Errorf("it was taken over: %+v", saved.Restore)
	}

	// Its own Home Manager settings can name one there too, or a link that leads there.
	home := `{"version":1,"name":"x","apps":[{"id":"x"}],"homeManager":{"settings":{"files":{"~/.a":"/etc/a","~/.b":"mine/../../elsewhere.txt","~/.c":"linked/elsewhere.txt","~/.kept":"./mine/notes.txt"}}}}`
	outside := []string{"~/.a", "~/.b"}
	if err := os.Symlink(filepath.Dir(dir), filepath.Join(dir, "linked")); err == nil {
		outside = append(outside, "~/.c")
	}
	writeCaptureFile(t, save, []byte(home))
	writeCaptureFile(t, request.ManifestPath, []byte(home))
	if result, err = CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	saved, _ = loadCaptureBundle(t, request.OutputPath)
	var named []string
	for _, e := range result.Earlier {
		for _, entry := range e.Outside {
			named = append(named, entry.Target)
		}
	}
	if len(outside) == 3 && (!slices.Equal(named, outside) || len(saved.HomeManager.Settings.Files) != 1) || saved.HomeManager.Settings.Files["~/.kept"] == "" || !slices.Contains(zipEntryNames(t, request.OutputPath), "mine/notes.txt") {
		t.Errorf("left out %q, the save has %+v", named, saved.HomeManager.Settings)
	}
	writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"homeManager":{"config":"../home.nix"}}`))
	writeCaptureFile(t, request.ManifestPath, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"homeManager":{"config":"../home.nix"}}`))
	for _, keep := range []*KeptSettings{request.Keep, nil} {
		request.Keep = keep
		result, err := CreateCaptureBundle(request)
		if err != nil || len(result.Earlier) != 1 || len(result.Earlier[0].Outside) != 1 || result.Earlier[0].Outside[0].Source != "../home.nix" {
			t.Fatalf("a configuration outside the folder of the save: %+v, %v", result, err)
		}
		if saved, _ := loadCaptureBundle(t, request.OutputPath); saved.HomeManager != nil {
			t.Errorf("it was taken over: %+v", saved.HomeManager)
		}
	}
}

// A save holds only its own files, so an entry of the person that reads the computer stays out of it.
// The rest comes, and the manifest of the person stays as it is.
func TestAnUpdateLeavesOutEntriesThatReadTheComputer(t *testing.T) {
	outside := []string{"~/a.conf", "$HOME/a.conf", `%APPDATA%\a.conf`, "/etc/a.conf", `C:\a.conf`, "../a.conf", "./configs/a/$UNSET"}
	for _, leaveOut := range []bool{true, false} {
		dir := t.TempDir()
		save := filepath.Join(dir, "by-hand.jsonc")
		person := manifest.Manifest{Version: 1, Name: "x", Apps: []manifest.App{{ID: "x"}}, ConfigModules: []string{"apps.a"}}
		for n, source := range outside {
			for _, module := range []string{"", "apps.a", "apps.own", "apps.out"} {
				person.Restore = append(person.Restore, manifest.RestoreEntry{Type: "copy", Source: source, Target: "~/" + module + strings.Repeat("a", n+1), FromModule: module})
			}
		}
		person.Restore = append(person.Restore, manifest.RestoreEntry{Type: "copy", Source: "./mine/a.conf", Target: "~/mine"},
			manifest.RestoreEntry{Type: "copy", Source: "./mine/a.conf", Target: "~/own", FromModule: "apps.own"})
		text, err := json.Marshal(person)
		if err != nil {
			t.Fatal(err)
		}
		writeCaptureFile(t, save, text)
		writeCaptureFile(t, filepath.Join(dir, "mine", "a.conf"), []byte("mine"))
		request := testCaptureBundleRequest(t, dir, []*modules.Module{flatModule(t, dir, "apps.b", "b", "b now")}, nil)
		request.Keep = &KeptSettings{Save: save, LeaveOut: leaveOut, Excluded: map[string]bool{"apps.out": true}}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		saved, _ := loadCaptureBundle(t, request.OutputPath) // the reader takes it
		var targets []string
		for _, entry := range saved.Restore {
			targets = append(targets, entry.FromModule+" "+filepath.Base(entry.Target))
		}
		slices.Sort(targets)
		if want := []string{" mine", "apps.b b", "apps.own own"}; !slices.Equal(targets, want) || !slices.Equal(saved.ConfigModules, []string{"apps.b", "apps.own"}) {
			t.Errorf("restore %q of %q, want %q", targets, saved.ConfigModules, want)
		}
		var named []manifest.RestoreEntry
		for _, earlier := range result.Earlier {
			named = append(named, earlier.Outside...)
		}
		if len(named) != 3*len(outside) { // the person left out apps.out
			t.Errorf("named %+v", named)
		}
		if after, _ := os.ReadFile(save); !bytes.Equal(after, text) {
			t.Error("the manifest of the person changed")
		}
	}
}

// A release can stop to save a file. The check that an earlier save has for it must not stay when the
// module is read anew, because no restore of the new save writes the file.
func TestAKeptCheckGoesWithTheFileThatItLooksFor(t *testing.T) {
	entry := func(id string) manifest.RestoreEntry {
		return manifest.RestoreEntry{Type: "copy", Source: "./configs/" + id + "/options.conf", Target: `%APPDATA%\` + id + `\options.conf`}
	}
	check := func(id string) manifest.VerifyEntry {
		return manifest.VerifyEntry{Type: "file-exists", Path: `%APPDATA%\` + id + `\options.conf`}
	}
	own := manifest.VerifyEntry{Type: "file-exists", Path: `%APPDATA%\mine.conf`}
	root := t.TempDir()
	for _, id := range []string{"read", "stays"} {
		writeCaptureFile(t, filepath.Join(root, "configs", id, "options.conf"), []byte("x"))
	}
	k := &keptSettings{root: root, stays: map[string]bool{"apps.stays": true}, ids: map[string]bool{"apps.read": true, "apps.stays": true},
		save: &manifest.Manifest{Restore: []manifest.RestoreEntry{entry("read"), entry("stays")}, Verify: []manifest.VerifyEntry{check("read"), check("stays"), own}}}
	k.Catalog = map[string]*modules.Module{
		"apps.read": {ID: "apps.read", Verify: []modules.VerifyDef{{Type: "file-exists", Path: `%ProgramFiles%\read\read.exe`}}},
	}
	if got, want := k.verifies(nil, []manifest.RestoreEntry{entry("stays")}, root), []manifest.VerifyEntry{check("stays"), own}; !slices.Equal(got, want) {
		t.Errorf("the checks are %+v, want %+v", got, want)
	}
	if got, want := k.verifies([]manifest.VerifyEntry{check("read")}, []manifest.RestoreEntry{entry("read"), entry("stays")}, root), []manifest.VerifyEntry{check("read"), check("stays"), own}; !slices.Equal(got, want) {
		t.Errorf("with the file saved again the checks are %+v, want %+v", got, want)
	}
}

// A place can belong to another module than at the time of the earlier save. The module that has it now
// is read anew, so its file is the one of the new save, and the old module leaves when it has no other place.
func TestAPlaceThatMovedToAModuleThatIsReadIsNotKept(t *testing.T) {
	dir := t.TempDir()
	request := testCaptureBundleRequest(t, dir, []*modules.Module{flatModule(t, dir, "apps.old", "shared", "first")}, nil)
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	now := flatModule(t, dir, "apps.now", "shared", "now")
	now.Former = []modules.FormerTarget{{Module: "apps.old", On: []string{runtime.GOOS}, Type: "copy", Target: now.Restore[0].Target, Now: "apps.now"}}
	request.Modules = []*modules.Module{now}
	// The old module does not have the place any more, and yet nothing of it is lost: no warning is due.
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{"apps.now": now, "apps.old": {ID: "apps.old"}}}
	if result, err := CreateCaptureBundle(request); err != nil || len(result.Earlier) != 0 {
		t.Fatalf("%+v, %v", result, err)
	}
	got, saved := keptText(t, request.OutputPath)
	if want := []string{"apps.now: now to shared"}; !slices.Equal(got, want) || !slices.Equal(saved.ConfigModules, []string{"apps.now"}) {
		t.Errorf("the save restores %q of %q, want %q", got, saved.ConfigModules, want)
	}
}
