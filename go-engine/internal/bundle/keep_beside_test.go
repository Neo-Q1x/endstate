// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// everyFileHasAnOwner fails for a file of a save that no part of its manifest names: nobody would
// restore it, and nobody would hear of it.
func everyFileHasAnOwner(t *testing.T, bundlePath string) {
	t.Helper()
	saved, _ := loadCaptureBundle(t, bundlePath)
	owned := map[string]bool{"manifest.jsonc": true, "metadata.json": true}
	var folders []string
	for _, entry := range saved.Restore {
		if isRelative(entry.Source) {
			folders = append(folders, PortableSource(entry.Source)+"/")
		}
	}
	for _, id := range saved.ConfigModules {
		folders = append(folders, path.Join("configs", strings.TrimPrefix(id, "apps."), registryValuesFile)+"/")
	}
	for _, capture := range saved.ConfigCaptures {
		owned[capture.CaptureModule.SnapshotPath] = true
		for _, file := range capture.PayloadManifest {
			owned[path.Join(capture.PayloadRoot, file.RelativePath)] = true
		}
	}
	if home := saved.HomeManager; home != nil {
		sources := []string{home.Flake, home.Config}
		if home.Settings != nil {
			sources = slices.AppendSeq(sources, maps.Values(home.Settings.Files))
		}
		for _, source := range sources {
			folders = append(folders, PortableSource(source)+"/")
		}
	}
	for name := range readBundleFiles(t, bundlePath) {
		has := owned[name] || strings.HasSuffix(name, "/")
		for _, folder := range folders {
			has = has || strings.HasPrefix(name+"/", folder)
		}
		if !has {
			t.Errorf("no part of the save names the file %s", name)
		}
	}
}

// What a person wrote stays beside a module that this run read, and only what is at the same place gives
// way. What cannot go into the save in parts gives way as a whole.
func TestWhatStaysBesideWhatThisRunRead(t *testing.T) {
	const key, export = `HKCU\Software\Example\App`, "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER\\Software\\Example\\App\\In]\r\n\"Word\"=\"now\"\r\n\r\n"
	home := t.TempDir()
	at := func(name string) string { return filepath.Join(home, filepath.FromSlash(name)) }
	staging, earlier := t.TempDir(), t.TempDir()
	writeCaptureFile(t, filepath.Join(staging, "configs", "x", "a", "a.ini"), []byte("now"))
	writeCaptureFile(t, filepath.Join(staging, "configs", "x", "app.reg"), []byte(export))
	for _, name := range []string{"a/a.ini", "a/own.ini", "b/own.ini", "b/skip.tmp"} {
		writeCaptureFile(t, filepath.Join(earlier, "mine", filepath.FromSlash(name)), []byte("own"))
	}
	now := placesOf([]manifest.RestoreEntry{
		{Type: "copy", Source: "./configs/x/a", Target: at("app/a")},
		{Type: "delete-glob", Target: at("app/cache"), Pattern: "*.tmp"},
		{Type: "registry-import", Source: "./configs/x/app.reg", Target: key},
		{Type: "registry-set", Key: key + "2", ValueName: "Word"},
		{Type: "copy", Source: "./configs/x/empty", Target: at("app/empty"), Optional: true},
		{Type: "registry-import", Source: "./configs/x/empty.reg", Target: key + "4", Optional: true},
	}, nil, staging)
	k := &keptSettings{root: earlier}
	copied := func(source, target string, exclude ...string) manifest.RestoreEntry {
		return manifest.RestoreEntry{Type: "copy", Source: source, Target: at(target), Exclude: exclude}
	}
	imported := func(key string) manifest.RestoreEntry {
		return manifest.RestoreEntry{Type: "registry-import", Source: "./mine/own.reg", Target: key}
	}
	value := func(key, name string) manifest.RestoreEntry {
		return manifest.RestoreEntry{Type: "registry-set", Key: key, ValueName: name}
	}
	for name, test := range map[string]struct {
		entry      manifest.RestoreEntry
		stay, gone []string
	}{
		"another folder":                       {copied("./mine", "other"), []string{at("other")}, nil},
		"the same folder":                      {copied("./mine/a", "app/a"), []string{at("app/a/own.ini")}, []string{at("app/a/a.ini")}},
		"a file where a module has a folder":   {copied("./mine/a/own.ini", "app/a"), nil, []string{at("app/a")}},
		"a folder where a module has a file":   {copied("./mine/a", "app/a/a.ini"), nil, []string{at("app/a/a.ini")}},
		"a place that the module left empty":   {copied("./mine/a", "app/empty"), []string{at("app/empty")}, nil},
		"a key that the module left empty":     {imported(key + "4"), []string{key + "4"}, nil},
		"a file of its own in the folder":      {copied("./mine/a/own.ini", "app/a/own.ini"), []string{at("app/a/own.ini")}, nil},
		"a file that the module has":           {copied("./mine/a/a.ini", "app/a/a.ini"), nil, []string{at("app/a/a.ini")}},
		"a folder around it":                   {copied("./mine", "app"), []string{at("app/a/own.ini"), at("app/b")}, []string{at("app/a/a.ini")}},
		"a folder that the save does not have": {copied("./gone", "app"), nil, []string{at("app")}},
		"a folder outside the save":            {copied(at("dots"), "app"), nil, []string{at("app")}},
		"a pattern that begins above":          {copied("./mine", "app", "b*/*.tmp"), []string{at("app/a/own.ini"), at("app/b/own.ini")}, []string{at("app/a/a.ini"), at("app/b/skip.tmp")}},
		"deletes in the folder":                {manifest.RestoreEntry{Type: "delete-glob", Target: at("app/a/x"), Pattern: "*"}, nil, []string{at("app/a/x")}},
		"deletes above it":                     {manifest.RestoreEntry{Type: "delete-glob", Target: at("app"), Pattern: "*"}, nil, []string{at("app")}},
		"deletes beside it":                    {manifest.RestoreEntry{Type: "delete-glob", Target: at("app/b"), Pattern: "*"}, []string{at("app/b")}, nil},
		"another key":                          {imported(key + "3"), []string{key + "3"}, nil},
		"the same key":                         {imported(key), nil, []string{key}},
		"a key above it":                       {imported(`HKCU\Software\Example`), nil, []string{`HKCU\Software\Example`}},
		"a key above a value":                  {imported(key + "2"), nil, []string{key + "2"}},
		"a key in it that the module has":      {imported(key + `\in`), nil, []string{key + `\in`}},
		"a key in it of its own":               {imported(key + `\Own`), []string{key + `\Own`}, nil},
		"the same value":                       {value(key+"2", "word"), nil, []string{key + `2\word`}},
		"another value of the key":             {value(key+"2", "Own"), []string{key + `2\Own`}, nil},
		"a value that the key of a module has": {value(key+`\In`, "Word"), nil, []string{key + `\In\Word`}},
		"a value of its own in that key":       {value(key+`\In`, "Own"), []string{key + `\In\Own`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			stay, gone := k.besideRead(test.entry, now)
			names := func(entries []manifest.RestoreEntry) (names []string) {
				for _, entry := range entries {
					names = append(names, filepath.FromSlash(writtenPlace(entry)))
				}
				slices.Sort(names)
				return names
			}
			if got := names(stay); !slices.Equal(got, test.stay) {
				t.Errorf("%q stays, want %q", got, test.stay)
			}
			if got := names(gone); !slices.Equal(got, test.gone) {
				t.Errorf("%q gives way, want %q", got, test.gone)
			}
		})
	}
}

// The save alone decides how deep a folder of the person is. Each file is compared with the patterns once,
// and a pattern that begins above does not make the work grow with the depth.
func TestAnUpdateComparesEachFileOnceAtAnyDepth(t *testing.T) {
	const depth, files = 200, 400
	target, staging, earlier := filepath.Join(t.TempDir(), "config"), t.TempDir(), t.TempDir()
	writeCaptureFile(t, filepath.Join(staging, "configs", "x", "own.ini"), []byte("now"))
	deep := strings.Repeat("a/", depth)
	for n := range files {
		writeCaptureFile(t, filepath.Join(earlier, "mine", filepath.FromSlash(deep), fmt.Sprint("f", n)), nil)
	}
	writeCaptureFile(t, filepath.Join(earlier, "mine", filepath.FromSlash(deep), "last"), nil)
	now := placesOf([]manifest.RestoreEntry{{Type: "copy", Source: "./configs/x/own.ini", Target: filepath.Join(target, "own.ini")}}, nil, staging)
	entry := manifest.RestoreEntry{Type: "copy", Source: "./mine", Target: target, Exclude: []string{strings.Repeat("a*/", depth) + "last"}}

	start := time.Now()
	for n := range files {
		excludedBelow(entry.Target, deep+fmt.Sprint("f", n), entry.Exclude)
	}
	once := time.Since(start)
	k := &keptSettings{root: earlier, KeptSettings: KeptSettings{LeaveOut: true}}
	start = time.Now()
	stay, gone := k.besideRead(entry, now)
	if took := time.Since(start); took > 20*once+time.Second {
		t.Errorf("the update took %v, and one look at each file %v", took, once)
	}
	if len(stay) != files || len(gone) != 1 || !strings.HasSuffix(gone[0].Source, "/last") {
		t.Errorf("%d stay and %d give way", len(stay), len(gone))
	}
}

// A folder of the person goes into the save in parts where a module writes in it. A part that no entry can
// name is told, and it does not stop the update.
func TestAPartThatNoEntryCanNameIsTold(t *testing.T) {
	names := []string{"Foo$Bar.ini", "50% wide 60%.ini", "plain.ini", "50% wide.ini"}
	if runtime.GOOS != "windows" {
		names = append(names, "end ", `back\slash.ini`)
	}
	target, staging, earlier := filepath.Join(t.TempDir(), "config"), t.TempDir(), t.TempDir()
	writeCaptureFile(t, filepath.Join(staging, "configs", "x", "own.ini"), []byte("now"))
	for _, name := range names {
		writeCaptureFile(t, filepath.Join(earlier, "mine", name), nil)
	}
	now := placesOf([]manifest.RestoreEntry{{Type: "copy", Source: "./configs/x/own.ini", Target: filepath.Join(target, "own.ini")}}, nil, staging)
	k := &keptSettings{root: earlier}
	stay, gone := k.besideRead(manifest.RestoreEntry{Type: "copy", Source: "./mine", Target: target}, now)
	if len(stay) != 2 || stay[0].Source != "./mine/50% wide.ini" || stay[1].Source != "./mine/plain.ini" || len(gone) != 0 {
		t.Errorf("%+v stay, and %+v give way", stay, gone)
	}
	if len(k.outside) != len(names)-2 {
		t.Errorf("told: %+v", k.outside)
	}
	for _, entry := range stay {
		if manifest.SourceLeavesBundle(entry.Source) {
			t.Errorf("no save can have %q", entry.Source)
		}
	}
}

// The same for a whole update: there is a new save without that file, and the report names it.
func TestAnUpdateGoesOnWithoutAPartThatNoEntryCanName(t *testing.T) {
	dir := t.TempDir()
	m := flatModule(t, dir, "apps.x", "User", "now")
	earlier := filepath.Join(dir, "mine")
	for _, name := range []string{"plain.ini", "Foo$Bar.ini"} {
		writeCaptureFile(t, filepath.Join(earlier, "own", name), []byte(name))
	}
	folder := filepath.Dir(m.Restore[0].Target)
	setup, err := json.Marshal(manifest.Manifest{Version: 1, Name: "mine", Restore: []manifest.RestoreEntry{{Type: "copy", Source: "./own", Target: folder}}})
	if err != nil {
		t.Fatal(err)
	}
	save := filepath.Join(earlier, "setup.jsonc")
	writeCaptureFile(t, save, setup)
	request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
	request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.x": m}, Read: map[string]bool{"apps.x": true}, LeaveOut: true}
	result, err := CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, []string{": plain.ini to plain.ini", "apps.x: now to User"}) {
		t.Errorf("the save restores %q", got)
	}
	var told []string
	for _, one := range result.Earlier {
		for _, entry := range one.Outside {
			told = append(told, entry.Source)
		}
	}
	if !slices.Equal(told, []string{"./own/Foo$Bar.ini"}) {
		t.Errorf("told: %q", told)
	}
}

// The person has a place that a module reads too, and this computer has nothing there. The save then has only
// the entry of the person for it, also after the next update. On Linux a place in other letters is another one.
func TestAPlaceWithoutAFileOfTheModuleBelongsToThePerson(t *testing.T) {
	dir := t.TempDir()
	m, second := flatModule(t, dir, "apps.x", "User", "now"), flatModule(t, dir, "apps.second", "second", "earlier")
	m.Capture.Files, m.Restore = append(m.Capture.Files, second.Capture.Files...), append(m.Restore, second.Restore...)
	m.Capture.Files[1].Dest, m.Restore[1].Source = "apps/x/second.json", "./payload/apps/x/second.json"
	m.Capture.Files[1].Optional, m.Restore[1].Optional = true, true
	if err := os.Remove(m.Capture.Files[1].Source); err != nil {
		t.Fatal(err)
	}
	earlier := filepath.Join(dir, "mine")
	writeCaptureFile(t, filepath.Join(earlier, "own.json"), []byte("own"))
	other := filepath.Join(filepath.Dir(m.Restore[0].Target), strings.ToLower(filepath.Base(m.Restore[0].Target)))
	own := []manifest.RestoreEntry{{Type: "copy", Source: "./own.json", Target: m.Restore[1].Target}, {Type: "copy", Source: "./own.json", Target: other}}
	setup, err := json.Marshal(manifest.Manifest{Version: 1, Name: "mine", Restore: own})
	if err != nil {
		t.Fatal(err)
	}
	writeCaptureFile(t, filepath.Join(earlier, "setup.jsonc"), setup)
	want := []string{": own to second", "apps.x: now to User"}
	if runtime.GOOS == "linux" {
		want = []string{": own to second", ": own to user", "apps.x: now to User"}
	}
	request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
	save := filepath.Join(earlier, "setup.jsonc")
	for run := range 2 {
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.x": m}, Read: map[string]bool{"apps.x": true}, LeaveOut: true}
		if _, err := CreateCaptureBundle(request); err != nil {
			t.Fatal(err)
		}
		save = request.OutputPath
		if got, _ := keptText(t, save); !slices.Equal(got, want) {
			t.Errorf("update %d: the save restores %q, want %q", run+1, got, want)
		}
	}
}

// A folder of the person around the place of a module goes into the save in parts. When these are too many
// for one save, no app is the cause, and the message advises to leave out none.
func TestAFolderInTooManyPartsIsNamed(t *testing.T) {
	dir := t.TempDir()
	m := flatModule(t, dir, "apps.x", "User", "now")
	around, earlier := filepath.Dir(m.Restore[0].Target), filepath.Join(dir, "mine")
	for _, name := range []string{"a", "b", "c"} {
		writeCaptureFile(t, filepath.Join(earlier, "own", name), []byte("own"))
	}
	setup, err := json.Marshal(manifest.Manifest{Version: 1, Name: "mine", Restore: []manifest.RestoreEntry{{Type: "copy", Source: "./own", Target: around}}})
	if err != nil {
		t.Fatal(err)
	}
	save := filepath.Join(earlier, "setup.jsonc")
	writeCaptureFile(t, save, setup)
	limit := maxRestores
	t.Cleanup(func() { maxRestores = limit })
	for _, maxRestores = range []int{4, 3} {
		request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.x": m}, Read: map[string]bool{"apps.x": true}, LeaveOut: true}
		_ = os.Remove(request.OutputPath)
		_, err := CreateCaptureBundle(request)
		_, statErr := os.Stat(request.OutputPath)
		if saves := maxRestores == 4; saves != (err == nil) || saves != (statErr == nil) {
			t.Fatalf("at most %d entries: %v, %v", maxRestores, err, statErr)
		}
		if err != nil && (!strings.Contains(err.Error(), "too many files of your own for "+around) || strings.Contains(err.Error(), "--exclude")) {
			t.Errorf("error = %v", err)
		}
	}
}

// The check of an entry that gave way leaves with it, and the other checks of the person stay.
func TestTheCheckOfAnEntryThatGaveWayLeavesWithIt(t *testing.T) {
	const key = `HKCU\Software\Example`
	gone := gaveWay([]manifest.RestoreEntry{
		{Type: "copy", Target: "~/.app/a"}, {Type: "registry-import", Target: key + `\App`}, {Type: "registry-set", Key: key, ValueName: "Word"},
		{Type: "delete-glob", Target: "~/.app/cache"},
	})
	for check, want := range map[manifest.VerifyEntry]bool{
		{Type: "file-exists", Path: "~/.app/a/a.ini"}:                        true,
		{Type: "file-exists", Path: "~/.app/a"}:                              true,
		{Type: "file-exists", Path: "~/.app/ab"}:                             false,
		{Type: "file-exists", Path: "~/.app/cache"}:                          false,
		{Type: "command-exists", Command: "app"}:                             false,
		{Type: "registry-key-exists", Path: `HKCU:\Software\Example\App\In`}: true,
		{Type: "registry-key-exists", Path: key}:                             false,
		{Type: "registry-value-equals", Path: key, ValueName: "word"}:        true,
		{Type: "registry-value-equals", Path: key, ValueName: "Own"}:         false,
	} {
		if got := gone(check); got != want {
			t.Errorf("%+v leaves: %v, want %v", check, got, want)
		}
	}
}

// One of two places of a module gives way to the earlier settings of an app that nobody named. The module
// says so, and the save has nothing of that place.
func TestAModuleThatLosesOnePlaceSaysSo(t *testing.T) {
	dir := t.TempDir()
	x, y := flatModule(t, dir, "apps.x", "shared", "earlier"), flatModule(t, dir, "apps.y", "shared", "now")
	second := flatModule(t, dir, "apps.second", "own", "now")
	second.Capture.Files[0].Dest, second.Restore[0].Source = "apps/y/own/own.json", "./payload/apps/y/own/own.json"
	y.Capture.Files, y.Restore = append(y.Capture.Files, second.Capture.Files...), append(y.Restore, second.Restore...)
	request := testCaptureBundleRequest(t, dir, []*modules.Module{x}, nil)
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	request.Modules = []*modules.Module{y}
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{"apps.x": x, "apps.y": y}, Read: map[string]bool{"apps.y": true}}
	result, err := CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, []string{"apps.x: earlier to shared", "apps.y: now to own"}) {
		t.Errorf("the save restores %q", got)
	}
	if got := result.LegacyModules[0]; got.Reason != CaptureReasonDuplicateSettings || got.FilesCaptured != 1 || len(got.Paths) != 1 || got.Status != LegacyCaptureStatusCaptured {
		t.Errorf("the module says %+v", got)
	}
	if got := result.Saved["apps.y"]; got.Entries != 1 || len(got.Files) != 1 || !got.Files["apps/y/own/own.json"] {
		t.Errorf("the save has %+v of the module", got)
	}
}

// What a rule of now takes out of the settings of a module can still be in the save, under an entry without
// a module. The report says so before all else, and it does not call it gone.
func TestTheReportBeginsWithALoginThatAnEntryOfThePersonStillHas(t *testing.T) {
	const key = `HKCU\Software\Example`
	export := func(text string) []byte {
		return []byte("Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER\\Software\\Example" + text + "]\r\n\"Size\"=\"1\"\r\n\r\n")
	}
	dir := t.TempDir()
	at := func(name string) string { return filepath.ToSlash(filepath.Join(dir, "to", name)) }
	saved := func(source, target, module string) manifest.RestoreEntry {
		kind := "copy"
		if strings.HasSuffix(source, ".reg") {
			kind = "registry-import"
		}
		return manifest.RestoreEntry{Type: kind, Source: source, Target: target, FromModule: module}
	}
	value := func(name, module string) manifest.RestoreEntry {
		return manifest.RestoreEntry{Type: "registry-set", Key: key + "2", ValueName: name, ValueType: "REG_SZ", Data: "x", FromModule: module}
	}
	for name, test := range map[string]struct {
		module, own []manifest.RestoreEntry
		login       []string // the sentence at the beginning
		loose       []string // what no module describes
		gone        []string // what the new save does not have
	}{
		"a file": {[]manifest.RestoreEntry{saved("./configs/x/login", at("login"), "apps.x")},
			[]manifest.RestoreEntry{saved("./mine/login", at("login"), "")}, []string{at("login")}, nil, nil},
		"a file, one of two in the folder": {[]manifest.RestoreEntry{saved("./configs/x/login", at("login"), "apps.x")},
			[]manifest.RestoreEntry{saved("./mine", at(""), "")}, []string{at("login")}, []string{at("")}, nil},
		"a file that only the module has": {[]manifest.RestoreEntry{saved("./configs/x/login", at("login"), "apps.x")},
			[]manifest.RestoreEntry{saved("./mine/note", at("note"), "")}, nil, []string{at("note")}, []string{at("login")}},
		"a file that only the entry has": {[]manifest.RestoreEntry{saved("./configs/x/x.json", at("x.json"), "apps.x")},
			[]manifest.RestoreEntry{saved("./mine/login", at("login"), "")}, []string{at("login")}, nil, nil},
		"a value": {[]manifest.RestoreEntry{value("Word", "apps.x")}, []manifest.RestoreEntry{value("Word", ""), value("Size", "")},
			[]string{key + `2\Word`}, []string{key + `2\Size`}, nil},
		"a key": {[]manifest.RestoreEntry{saved("./configs/x/x.reg", key, "apps.x")}, []manifest.RestoreEntry{saved("./mine/x.reg", key, "")},
			[]string{key}, nil, nil},
		"a key with another value": {[]manifest.RestoreEntry{saved("./configs/x/x.reg", key, "apps.x")}, []manifest.RestoreEntry{saved("./mine/other.reg", key, "")},
			[]string{key}, nil, []string{key}},
		"a key that only the module has": {[]manifest.RestoreEntry{saved("./configs/x/x.reg", key, "apps.x")}, []manifest.RestoreEntry{saved("./mine/note", at("note"), "")},
			nil, []string{at("note")}, []string{key}},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			for _, file := range []string{"configs/x/login", "configs/x/x.json", "mine/login", "mine/note"} {
				writeCaptureFile(t, filepath.Join(folder, filepath.FromSlash(file)), []byte("earlier"))
			}
			for _, file := range []string{"configs/x/x.reg", "mine/x.reg"} {
				writeCaptureFile(t, filepath.Join(folder, filepath.FromSlash(file)), export(`\Login`))
			}
			writeCaptureFile(t, filepath.Join(folder, "mine", "other.reg"), []byte(strings.ReplaceAll(string(export(`\Login`)), "Size", "Other")))
			save := filepath.Join(folder, "save.jsonc")
			text, err := json.Marshal(manifest.Manifest{Version: 1, Name: "x", Apps: []manifest.App{{ID: "x"}}, Restore: append(test.module, test.own...)})
			if err != nil {
				t.Fatal(err)
			}
			writeCaptureFile(t, save, text)
			m := flatModule(t, dir, "apps.x", "x.json", "now")
			m.Capture.RegistryKeys = []modules.CaptureRegistryKey{{Key: key, Dest: "apps/x/x.reg", Optional: true}}
			m.Secrets = &modules.SecretsDef{Files: []string{at("login"), key + `\Login`, key + `2\Word`}}
			request := testCaptureBundleRequest(t, dir, nil, nil)
			request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.x": m}, LeaveOut: true}
			result, err := CreateCaptureBundle(request)
			if err != nil {
				t.Fatal(err)
			}
			var login, loose, gone []string
			for i, e := range result.Earlier {
				switch {
				case e.Login:
					if login = e.Names; i != 0 || !e.Stays {
						t.Errorf("the login is not the beginning: %+v", result.Earlier)
					}
				case e.Unchecked:
					loose = append(loose, e.Names...)
				default:
					gone = append(append(gone, e.Names...), e.Parts...)
				}
			}
			if !slices.Equal(login, test.login) || !slices.Equal(loose, test.loose) || !slices.Equal(gone, test.gone) {
				t.Errorf("the report is %+v, want %q, %q and %q", result.Earlier, test.login, test.loose, test.gone)
			}
		})
	}
}

// A file of the earlier save that is judged by what is in it has a limit, and one over it leaves.
func TestAFileOverTheLimitIsNotJudged(t *testing.T) {
	root := t.TempDir()
	k := &keptSettings{root: root}
	for size, tooLarge := range map[int64]bool{configdoc.RegistryBytes: false, configdoc.RegistryBytes + 1: true} {
		writeCaptureFile(t, filepath.Join(root, "x.reg"), nil)
		if err := os.Truncate(filepath.Join(root, "x.reg"), size); err != nil {
			t.Fatal(err)
		}
		data, err := k.read("x.reg")
		if tooLarge != (err != nil) || !tooLarge && int64(len(data)) != size || tooLarge && !strings.Contains(err.Error(), "too large") {
			t.Errorf("%d bytes: %d, %v", size, len(data), err)
		}
	}
}

// The module was read, and one of its two files is not on this computer. The earlier one of it leaves and
// is named, with and without config sets, and the answer lists only what is in the save.
func TestAFileThatThisComputerDoesNotHaveIsNamed(t *testing.T) {
	for _, only := range []bool{false, true} {
		dir := t.TempDir()
		m := flatModule(t, dir, "apps.x", "first", "earlier")
		other := flatModule(t, dir, "apps.second", "second", "earlier")
		m.Capture.Files, m.Restore = append(m.Capture.Files, other.Capture.Files...), append(m.Restore, other.Restore...)
		m.Capture.Files[1].Dest, m.Restore[1].Source = "apps/x/second.json", "./payload/apps/x/second.json"
		m.Capture.Files[1].Optional, m.Restore[1].Optional = true, true
		request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
		first, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		if got := first.Saved["apps.x"]; got.Entries != 2 || len(got.Files) != 2 {
			t.Errorf("the first save has %+v", got)
		}
		if err := os.Remove(m.Capture.Files[1].Source); err != nil {
			t.Fatal(err)
		}
		request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{"apps.x": m}, Read: map[string]bool{"apps.x": true}, LeaveOut: !only}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Earlier) != 1 || !result.Earlier[0].Missing || result.Earlier[0].Stays || !slices.Equal(result.Earlier[0].Names, []string{m.Restore[1].Target}) {
			t.Errorf("only %v: the warnings are %+v", only, result.Earlier)
		}
		if got := result.Saved["apps.x"]; got.Entries != 1 || len(got.Files) != 1 || !got.Files["apps/x/x.json"] {
			t.Errorf("only %v: the save has %+v", only, got)
		}
		everyFileHasAnOwner(t, request.OutputPath)
	}
}

// A file of the earlier save stays or leaves, whatever its name and the names of its folders are. What
// stays is in the new save, or the report names it. What leaves is not in the new save. Each file here says
// which of the two it does.
func TestAnUpdateJudgesAFileWithAnyName(t *testing.T) {
	odd := []string{"plain", "a$b", "file%3A%2F%2Fhome", " lead", "~own"}
	if runtime.GOOS != "windows" {
		odd = append(odd, "a:b", "end ", `back\slash`)
	}
	shapes := []struct{ stay, leave []string }{
		{[]string{"*/keep.ini"}, []string{".git/config"}},
		{[]string{"keep.ini"}, []string{"*/.git/config"}},
		{[]string{"keep.ini"}, []string{".git/refs/heads/*"}},
		{[]string{"*/keep.ini"}, []string{"*/.git/config"}},
		{[]string{"*"}, []string{".git/config"}},
		{nil, []string{"*/.git/config"}},
		{[]string{"*/*/keep.ini"}, []string{"*/*/.git/config", "*/.git/config"}},
		{[]string{"*/keep.ini"}, nil},
	}
	dir := t.TempDir()
	now := flatModule(t, dir, "apps.x", "User", "now")
	earlier := filepath.Join(dir, "earlier")
	app := &modules.Module{ID: "apps.app", DisplayName: "app", Capture: &modules.CaptureDef{ExcludeGlobs: []string{"**/login.json"}}}
	setup := manifest.Manifest{Version: 1, Name: "mine", ConfigModules: []string{app.ID}, HomeManager: &manifest.HomeManagerConfig{Settings: &manifest.HomeManagerSettings{Files: map[string]string{}}}}
	files := map[string]string{} // each text with the name of its file
	write := func(folder, inside, name, does string) {
		file := folder + "/" + strings.ReplaceAll(inside, "*", name)
		text := does + " " + file
		files[text] = file
		writeCaptureFile(t, filepath.Join(earlier, filepath.FromSlash(file)), []byte(text))
	}
	setup.Restore = append(setup.Restore, manifest.RestoreEntry{Type: "copy", Source: "./parts", Target: filepath.Dir(now.Restore[0].Target)})
	for i, name := range odd {
		for j, shape := range shapes {
			at := fmt.Sprintf("%d-%d", i, j)
			own, home, apps := "own/"+at, "home/"+at, "configs/app/"+at
			target := filepath.Join(dir, "to", at)
			setup.Restore = append(setup.Restore, manifest.RestoreEntry{Type: "copy", Source: "./" + own, Target: filepath.Join(dir, "own", at)},
				manifest.RestoreEntry{Type: "copy", Source: "./" + apps, Target: target, FromModule: app.ID})
			app.Capture.Files = append(app.Capture.Files, modules.CaptureFile{Source: target, Dest: "apps/app/" + at})
			app.Restore = append(app.Restore, modules.RestoreDef{Type: "copy", Source: "./payload/apps/app/" + at, Target: target})
			setup.HomeManager.Settings.Files["."+at] = "./" + home
			for _, folder := range []string{own, home, apps, "parts/" + at, "parts/" + name + at} {
				for _, inside := range shape.stay {
					write(folder, inside, name, "stay")
				}
				for _, inside := range shape.leave {
					write(folder, inside, name, "leave")
					if folder == apps {
						write(folder, strings.Replace(inside, ".git/", "", 1)+"/login.json", name+"-", "leave")
					}
				}
			}
		}
	}
	data, err := json.Marshal(setup)
	if err != nil {
		t.Fatal(err)
	}
	save := filepath.Join(earlier, "setup.jsonc")
	writeCaptureFile(t, save, data)
	base, err := json.Marshal(manifest.Manifest{Version: 1, Name: "capture", HomeManager: setup.HomeManager})
	if err != nil {
		t.Fatal(err)
	}
	writeCaptureFile(t, filepath.Join(dir, "input.jsonc"), base)
	request := testCaptureBundleRequest(t, dir, []*modules.Module{now}, nil)
	request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{now.ID: now, app.ID: app}, Read: map[string]bool{now.ID: true}, LeaveOut: true}
	result, err := CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	everyFileHasAnOwner(t, request.OutputPath)
	has := map[string]bool{}
	for _, text := range readBundleFiles(t, request.OutputPath) {
		has[string(text)] = true
	}
	told := func(file string) bool {
		return slices.ContainsFunc(result.Earlier, func(one EarlierSettings) bool {
			return slices.ContainsFunc(one.Outside, func(entry manifest.RestoreEntry) bool {
				return strings.HasPrefix("./"+file+"/", entry.Source+"/")
			})
		})
	}
	stays, reported := 0, 0
	for text, file := range files {
		switch leaves := strings.HasPrefix(text, "leave "); {
		case leaves && has[text]:
			t.Errorf("the new save has %q", file)
		case !leaves && has[text]:
			stays++
		case !leaves && told(file):
			reported++
		case !leaves:
			t.Errorf("%q is lost, and nothing says so", file)
		}
	}
	if stays == 0 || reported == 0 {
		t.Errorf("%d stay, and %d are told", stays, reported)
	}
	t.Logf("%d files: %d stay, %d are told", len(files), stays, reported)
}

// A folder that nobody can read is not empty.
func TestAFolderThatCannotBeReadStays(t *testing.T) {
	k := &keptSettings{root: t.TempDir(), leave: map[string]bool{"own/.git/config": true}}
	writeCaptureFile(t, filepath.Join(k.root, "own", ".git", "config"), nil)
	closed := filepath.Join(k.root, "own", "closed")
	writeCaptureFile(t, filepath.Join(closed, "keep.ini"), nil)
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	if _, err := os.ReadDir(closed); err == nil {
		t.Skip("this account reads every folder")
	}
	if k.emptied("own") {
		t.Error("the folder leaves with a file that nobody looked at")
	}
}
