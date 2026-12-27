// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/registryfile"
)

// What a new save takes over follows the rules that the module has now.
func TestWhatIsTakenOverFollowsTheRulesOfNow(t *testing.T) {
	const flat, folder, set = "apps.file", "apps.folder", "apps.v2"
	earlier := func(t *testing.T) (dir string, request CaptureBundleRequest, now func() map[string]*modules.Module) {
		dir = t.TempDir()
		now = func() map[string]*modules.Module {
			file := flatModule(t, dir, flat, "file", "the file")
			writeCaptureFile(t, filepath.Join(dir, "folder", "keys.ini"), []byte("keys"))
			writeCaptureFile(t, filepath.Join(dir, "folder", "deep", "account.ini"), []byte("account"))
			root := filepath.Join(dir, "v2")
			writeCaptureFile(t, filepath.Join(root, "prefs.json"), []byte("prefs"))
			return map[string]*modules.Module{
				flat: file,
				folder: {ID: folder, DisplayName: "folder", Matches: modules.MatchCriteria{Winget: []string{"Ex.folder"}},
					Capture: &modules.CaptureDef{Files: []modules.CaptureFile{{Source: filepath.Join(dir, "folder"), Dest: "apps/folder/all"}}},
					Restore: []modules.RestoreDef{{Type: "copy", Source: "./payload/apps/folder/all", Target: filepath.Join(dir, "folder")}}},
				set: testGenerationCapturePlan(t, set, "instance-a", root, false, false).Module,
			}
		}
		first := now()
		plan := testGenerationCapturePlan(t, set, "instance-a", filepath.Join(dir, "v2"), false, false)
		request = testCaptureBundleRequest(t, dir, []*modules.Module{first[flat], first[folder], plan.Module}, []ConfigSetCapturePlan{plan})
		if _, err := CreateCaptureBundle(request); err != nil {
			t.Fatal(err)
		}
		request.Modules, request.GenerationPlans = nil, nil
		return dir, request, now
	}
	all := []string{"account.ini", "file.json", "keys.ini", "prefs.json"}
	secret := func(names ...string) *modules.SecretsDef { return &modules.SecretsDef{Files: names} }
	cases := map[string]struct {
		change func(dir string, now map[string]*modules.Module)
		stay   []string // the files after an update without --only
		kept   []string // what the report says with --only
		left   []string // and without it
	}{
		"nothing changed": {func(string, map[string]*modules.Module) {}, all, nil, nil},
		"a file": {func(dir string, now map[string]*modules.Module) {
			now[flat].Secrets = secret(filepath.Join(dir, "to", "file"))
		}, []string{"account.ini", "keys.ini", "prefs.json"}, []string{flat + " stays: file"}, []string{flat + " left: file"}},
		"the file has another place where it is read": {func(dir string, now map[string]*modules.Module) {
			now[flat].Capture.Files[0].Source = filepath.Join(dir, "elsewhere.json")
		}, all, nil, nil},
		"a file in a folder": {func(dir string, now map[string]*modules.Module) {
			now[folder].Secrets = secret(filepath.Join(dir, "folder", "*", "account.ini"))
		}, []string{"file.json", "keys.ini", "prefs.json"}, []string{folder + " stays: folder/deep/account.ini"}, []string{folder + " left: folder/deep/account.ini"}},
		"the include list": {func(dir string, now map[string]*modules.Module) {
			now[folder].Capture.Files[0].IncludeGlobs = []string{"keys.ini"}
		}, []string{"file.json", "keys.ini", "prefs.json"}, []string{folder + " stays: folder/deep/account.ini"}, []string{folder + " left: folder/deep/account.ini"}},
		"a folder that is left out": {func(dir string, now map[string]*modules.Module) {
			now[folder].Capture.ExcludeGlobs = []string{`**\deep\**`, "**/deep/**"}
		}, []string{"file.json", "keys.ini", "prefs.json"}, []string{folder + " stays: folder/deep/account.ini"}, []string{folder + " left: folder/deep/account.ini"}},
		"the whole folder": {func(dir string, now map[string]*modules.Module) {
			now[folder].Secrets = secret(filepath.Join(dir, "folder"))
		},
			[]string{"file.json", "prefs.json"}, []string{folder + " stays: folder"}, []string{folder + " left: folder"}},
		"the module reads nothing now": {func(_ string, now map[string]*modules.Module) { now[folder].Capture = nil },
			[]string{"file.json", "prefs.json"}, []string{folder + " stays: folder"}, []string{folder + " left: folder"}},
		"a set": {func(dir string, now map[string]*modules.Module) {
			now[set].Secrets = secret(filepath.Join(dir, "v2", "prefs.json"))
			now[set].Config.InstanceDetectors = []modules.InstanceDetectorDef{{ID: "path", Type: "path", Glob: filepath.Join(dir, "v*")}}
		},
			[]string{"account.ini", "file.json", "keys.ini"}, []string{set + " stays: prefs.json"}, []string{set + " left: prefs.json"}},
		"a set that can have been anywhere": {func(dir string, now map[string]*modules.Module) {
			now[set].Secrets = secret(filepath.Join(dir, "v2", "prefs.json"))
		}, all, []string{set + " unchecked"}, []string{set + " unchecked"}},
		"a set that the module does not have": {func(_ string, now map[string]*modules.Module) { now[set].Config.Sets[0].Generations[0].ID = "other" },
			all, []string{set + " unchecked"}, []string{set + " unchecked"}},
		"a module that this engine does not have": {func(_ string, now map[string]*modules.Module) { delete(now, flat); delete(now, set) },
			all, []string{flat + " unchecked", set + " unchecked"}, []string{flat + " unchecked", set + " unchecked"}},
	}
	for name, test := range cases {
		for _, leaveOut := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, leave out %v", name, leaveOut), func(t *testing.T) {
				dir, request, now := earlier(t)
				catalog := now()
				test.change(dir, catalog)
				request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: catalog, LeaveOut: leaveOut}
				result, err := CreateCaptureBundle(request)
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, e := range result.Earlier {
					text := e.ModuleID + map[bool]string{true: " stays: ", false: " left: "}[e.Stays]
					if e.Unchecked {
						text = e.ModuleID + " unchecked"
					}
					for i, name := range e.Names {
						e.Names[i] = strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(name), filepath.ToSlash(dir)+"/"), "to/")
						if e.ModuleID == set {
							e.Names[i] = path.Base(e.Names[i])
						}
					}
					got = append(got, text+strings.Join(e.Names, ", "))
				}
				want, files := test.kept, all
				if leaveOut {
					want, files = test.left, test.stay
				}
				if !slices.Equal(got, want) {
					t.Errorf("the report says\n got %q\nwant %q", got, want)
				}
				var there []string
				for _, name := range zipEntryNames(t, request.OutputPath) {
					if strings.HasPrefix(name, "configs/") && !strings.HasSuffix(name, "/") {
						there = append(there, path.Base(name))
					}
				}
				slices.Sort(there)
				if !slices.Equal(there, files) {
					t.Errorf("the save has %q, want %q", there, files)
				}
				saved, _ := loadCaptureBundle(t, request.OutputPath)
				root := filepath.Dir(extractCaptureBundle(t, request.OutputPath))
				for _, entry := range saved.Restore {
					if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(entry.Source))); err != nil {
						t.Errorf("an entry without its file: %+v", entry)
					}
				}
			})
		}
	}
}

// The person left the module out, or the run read it anew: neither is news about a file that stays.
func TestTheReportIsAboutWhatTheNewSaveHas(t *testing.T) {
	dir := t.TempDir()
	a, b := flatModule(t, dir, "apps.a", "a", "a"), flatModule(t, dir, "apps.b", "b", "b")
	request := testCaptureBundleRequest(t, dir, []*modules.Module{a, b}, nil)
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	for _, m := range []*modules.Module{a, b} {
		m.Secrets = &modules.SecretsDef{Files: []string{filepath.Join(dir, "to")}}
	}
	request.Modules = nil
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{"apps.a": a, "apps.b": b},
		Read: map[string]bool{"apps.b": true}, Excluded: map[string]bool{"apps.a": true}}
	result, err := CreateCaptureBundle(request)
	if err != nil || len(result.Earlier) != 1 || result.Earlier[0].ModuleID != "apps.b" || result.Earlier[0].Stays {
		t.Errorf("%+v, %v", result, err)
	}
}

// What names no module is from the person. It stays, and somebody has to know that nobody looked at it.
func TestTheReportNamesWhatIsOfNoModule(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "by-hand.jsonc")
	writeCaptureFile(t, filepath.Join(dir, "mine", "notes.txt"), []byte("notes"))
	writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"restore":[{"type":"copy","source":"./mine/notes.txt","target":"~/notes.txt"},
	  {"type":"registry-set","key":"HKCU\\Software\\Ex","valueName":"Size","valueType":"dword","data":"1"}],
	  "verify":[{"type":"file-exists","path":"~/notes.txt"},{"type":"file-exists","path":"~/other.txt"}]}`))
	writeCaptureFile(t, filepath.Join(dir, "home.nix"), []byte("{ }"))
	request := testCaptureBundleRequest(t, dir, nil, nil)
	writeCaptureFile(t, request.ManifestPath, []byte(`{"version":1,"name":"capture","apps":[],"homeManager":{"config":"./home.nix"}}`))
	for _, leaveOut := range []bool{false, true} {
		request.Keep = &KeptSettings{Save: save, LeaveOut: leaveOut}
		result, err := CreateCaptureBundle(request)
		if err != nil || len(result.Earlier) != 1 || !result.Earlier[0].Unchecked || !result.Earlier[0].Stays ||
			!slices.Equal(result.Earlier[0].Names, []string{"~/notes.txt", `HKCU\Software\Ex\Size`, "home.nix"}) {
			t.Fatalf("LeaveOut %v: %+v, %v", leaveOut, result, err)
		}
		saved, files := loadCaptureBundle(t, request.OutputPath)
		if len(saved.Restore) != 2 || len(saved.Verify) != 2 {
			t.Errorf("LeaveOut %v: %+v, %+v", leaveOut, saved.Restore, saved.Verify)
		}
		for _, name := range []string{"home.nix", "mine/notes.txt"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(extractCaptureBundle(t, request.OutputPath)), filepath.FromSlash(name))); err != nil {
				t.Errorf("LeaveOut %v: %v, the save has %v", leaveOut, err, files)
			}
		}
	}
}

// An update takes over the same files that a capture of the same folder takes, whichever rule decides.
func TestAnUpdateTakesOverWhatACaptureTakes(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{ // by the rule that they are here for
		"keys.ini": "no rule", "deep/keys.ini": "no rule", "login.ini": "secrets", "deep/login.ini": "secrets",
		"state.bin": "exclude", "old/keys.ini": "exclude", "state-1/deep/keys.ini": "exclude, by the name of a folder", "notes.md": "include",
		".git/config": "repository", "deep/.git/keys.ini": "repository", "deep/.hg/hgrc.ini": "repository", ".svn/keys.ini": "repository",
		"Cache/keys.ini": "bloat", "deep/logs/keys.ini": "bloat", "Updates/keys.ini": "bloat", "big.exe": "installer", "small.exe": "installer",
	}
	folder, save := filepath.Join(dir, "App"), filepath.Join(dir, "save", "save.jsonc")
	for name := range files {
		content := []byte(name)
		if name == "big.exe" {
			content = make([]byte, captureBloatBinaryMaxBytes+1)
		}
		writeCaptureFile(t, filepath.Join(folder, filepath.FromSlash(name)), content)
		writeCaptureFile(t, filepath.Join(dir, "save", "configs", "a", "App", filepath.FromSlash(name)), content)
	}
	checks := []string{}
	for _, name := range append(slices.Sorted(maps.Keys(files)), ".git") { // and one for a whole folder that leaves
		checks = append(checks, fmt.Sprintf(`{"type":"file-exists","path":%q}`, filepath.ToSlash(filepath.Join(folder, name))))
	}
	writeCaptureFile(t, save, []byte(fmt.Sprintf(`{"version":1,"name":"x","apps":[{"id":"x"}],"configModules":["apps.a"],
	  "restore":[{"type":"copy","source":"./configs/a/App","target":%q,"fromModule":"apps.a"}],"verify":[%s]}`, filepath.ToSlash(folder), strings.Join(checks, ","))))
	below := func(root string) (names []string) {
		_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				name, _ := filepath.Rel(root, file)
				names = append(names, filepath.ToSlash(name))
			}
			return nil
		})
		return names
	}
	for name, include := range map[string][]string{"all files": nil, "an include list": {"*.ini", "*.exe", "*.bin", "config"}} {
		m := &modules.Module{ID: "apps.a", Capture: &modules.CaptureDef{ExcludeGlobs: []string{"*.bin", "**/old/**", "state-?"},
			Files: []modules.CaptureFile{{Source: folder, Dest: "apps/a/App", IncludeGlobs: include}}},
			Restore: []modules.RestoreDef{{Type: "copy", Source: "./payload/apps/a/App", Target: folder}},
			Secrets: &modules.SecretsDef{Files: []string{"**/login.ini"}}}
		staging := t.TempDir()
		if _, _, err := CollectConfigFiles(m, staging); err != nil {
			t.Fatal(err)
		}
		want := below(filepath.Join(staging, "configs", "a", "App"))
		request := testCaptureBundleRequest(t, dir, nil, nil)
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.a": m}, LeaveOut: true}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		got := below(filepath.Join(filepath.Dir(extractCaptureBundle(t, request.OutputPath)), "configs", "a", "App"))
		if !slices.Equal(got, want) || len(want) < 3 {
			t.Errorf("%s: an update takes over\n%q, a capture takes\n%q", name, got, want)
		}
		if len(result.Earlier) != 1 || len(result.Earlier[0].Names) != len(files)-len(want) {
			t.Errorf("%s: the report %+v does not name each of the %d other files", name, result.Earlier, len(files)-len(want))
		}
		saved, _ := loadCaptureBundle(t, request.OutputPath)
		var checked []string
		for _, check := range saved.Verify {
			checked = append(checked, strings.TrimPrefix(check.Path, filepath.ToSlash(folder)+"/"))
		}
		slices.Sort(checked)
		if slices.Sort(want); !slices.Equal(checked, want) {
			t.Errorf("%s: the save checks\n%q, and has\n%q", name, checked, want)
		}
	}
}

// A check goes with its file, and not with its module: this run reads the app anew and saves the file.
func TestACheckOfThePersonStaysWithItsFile(t *testing.T) {
	dir := t.TempDir()
	m := flatModule(t, dir, "apps.a", "a.json", "now")
	target := filepath.ToSlash(filepath.Join(dir, "to", "a.json"))
	m.Verify = nil
	save := filepath.Join(dir, "save", "save.jsonc")
	writeCaptureFile(t, filepath.Join(dir, "save", "configs", "a", "a.json"), []byte("before"))
	writeCaptureFile(t, filepath.Join(dir, "save", "configs", "a", "b.json"), []byte("before"))
	writeCaptureFile(t, save, []byte(fmt.Sprintf(`{"version":1,"name":"x","apps":[{"id":"x"}],"configModules":["apps.a"],
	  "restore":[{"type":"copy","source":"./configs/a/a.json","target":%q,"fromModule":"apps.a"},{"type":"copy","source":"./configs/a/b.json","target":%q,"fromModule":"apps.a"}],
	  "verify":[{"type":"file-exists","path":%q},{"type":"file-exists","path":%q}]}`, target, target+"2", target, target+"2")))
	for _, leaveOut := range []bool{false, true} {
		request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.a": m}, LeaveOut: leaveOut}
		if _, err := CreateCaptureBundle(request); err != nil {
			t.Fatal(err)
		}
		if saved, _ := loadCaptureBundle(t, request.OutputPath); len(saved.Verify) != 1 || saved.Verify[0].Path != target {
			t.Errorf("LeaveOut %v: %+v", leaveOut, saved.Verify)
		}
	}
}

// A capture writes the values that it reads one by one into a file of its own.
func TestTheFileWithValuesFollowsTheRulesOfNow(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "save.jsonc")
	writeCaptureFile(t, filepath.Join(dir, "configs", "a", "registry-values.json"), []byte(`[{"key":"HKCU\\Software\\Example","valueName":"Size","valueType":"REG_DWORD","data":"1","existed":true},
	  {"key":"HKCU\\Software\\Example","valueName":"Word","valueType":"REG_SZ","data":"sample","existed":true}]`))
	writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"configModules":["apps.a"],
	  "restore":[{"type":"registry-set","key":"HKCU\\Software\\Example","valueName":"Size","valueType":"REG_DWORD","data":"1","fromModule":"apps.a"},
	  {"type":"registry-set","key":"HKCU\\Software\\Example","valueName":"Word","valueType":"REG_SZ","data":"sample","fromModule":"apps.a"}],
	  "verify":[{"type":"registry-value-equals","path":"HKCU\\Software\\Example","valueName":"Word","valueType":"REG_SZ","data":"sample","fromModule":"apps.a"},
	  {"type":"registry-value-equals","path":"HKCU\\Software\\Example","valueName":"Word","valueType":"REG_SZ","data":"sample"}]}`)) // an older save names no module
	value := func(name string) modules.CaptureRegistryValue {
		return modules.CaptureRegistryValue{Key: `HKCU\Software\Example`, ValueName: name}
	}
	for name, test := range map[string]struct {
		reads []modules.CaptureRegistryValue
		names []string
		has   string
		count int
	}{
		"nothing changed": {[]modules.CaptureRegistryValue{value("Size"), value("Word")}, nil, "sample", 2},
		"one value":       {[]modules.CaptureRegistryValue{value("Size")}, []string{`HKCU\Software\Example\Word`}, "Size", 1},
	} {
		request := testCaptureBundleRequest(t, dir, nil, nil)
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.a": {ID: "apps.a", Capture: &modules.CaptureDef{RegistryValues: test.reads}}}, LeaveOut: true}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range result.Earlier {
			names = append(names, e.Names...)
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(extractCaptureBundle(t, request.OutputPath)), "configs", "a", "registry-values.json"))
		saved, _ := loadCaptureBundle(t, request.OutputPath)
		if !slices.Equal(names, test.names) || err != nil || !strings.Contains(string(data), test.has) || strings.Contains(string(data), "Word") != (test.count == 2) ||
			len(saved.Restore) != test.count || len(saved.Verify) != 2*(test.count-1) {
			t.Errorf("%s: the report has %q, %v, %s, %+v, %+v", name, names, err, data, saved.Restore, saved.Verify)
		}
	}
}

// A registry key stays without the values that its module holds back now.
func TestARegistryKeyIsTakenOverWithoutTheValuesOfNow(t *testing.T) {
	const key = `HKCU\Software\Example`
	export := "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER\\Software\\Example]\r\n\"Size\"=dword:00000001\r\n\"Word\"=\"sample\"\r\n\r\n"
	for name, test := range map[string]struct {
		module    *modules.Module
		old       []string
		has, not  string
		withWhole bool
	}{
		"a value": {&modules.Module{Capture: &modules.CaptureDef{RegistryKeys: []modules.CaptureRegistryKey{{Key: key, Dest: "apps/a/a.reg"}}},
			Secrets: &modules.SecretsDef{RegistryValues: []modules.RegistrySecretValue{{Key: key, ValueName: "Word"}}}}, []string{"not all of " + key}, "Size", "Word", true},
		"nothing":     {&modules.Module{Capture: &modules.CaptureDef{RegistryKeys: []modules.CaptureRegistryKey{{Key: key, Dest: "apps/a/a.reg"}}}}, nil, "Word", "", true},
		"another key": {&modules.Module{Capture: &modules.CaptureDef{RegistryKeys: []modules.CaptureRegistryKey{{Key: key + "2", Dest: "apps/a/a.reg"}}}}, []string{key}, "", "", false},
	} {
		dir := t.TempDir()
		save := filepath.Join(dir, "save.jsonc")
		writeCaptureFile(t, filepath.Join(dir, "configs", "a", "a.reg"), []byte(export))
		writeCaptureFile(t, save, []byte(`{"version":1,"name":"x","apps":[{"id":"x"}],"configModules":["apps.a"],
		  "restore":[{"type":"registry-import","source":"./configs/a/a.reg","target":"HKCU\\Software\\Example","fromModule":"apps.a"}]}`))
		test.module.ID = "apps.a"
		request := testCaptureBundleRequest(t, dir, nil, nil)
		request.Keep = &KeptSettings{Save: save, Catalog: map[string]*modules.Module{"apps.a": test.module}, LeaveOut: true}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		var old []string
		for _, e := range result.Earlier {
			old = append(old, e.Names...)
			for _, key := range e.Parts {
				old = append(old, "not all of "+key)
			}
		}
		if !slices.Equal(old, test.old) {
			t.Errorf("%s: the report has %q, want %q", name, old, test.old)
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(extractCaptureBundle(t, request.OutputPath)), "configs", "a", "a.reg"))
		text := strings.ReplaceAll(string(data), "\x00", "")
		if (err == nil) != test.withWhole || !strings.Contains(text, test.has) || test.not != "" && strings.Contains(text, test.not) {
			t.Errorf("%s: %v, %q", name, err, text)
		}
	}
}

// A secret can name the folder of an instance, and an exclude pattern can begin with the captured folder.
// A variable that nobody knows holds back every file, as a capture takes none then.
func TestSecretsWithVariablesHoldForAnEarlierSave(t *testing.T) {
	for name, test := range map[string]struct {
		secret, glob, exclude string
		takes, not            []string
	}{
		"the folder of an instance":  {"${instance.root}/login.ini", "/apps/App *", "", []string{"/apps/App 1/keys.ini", "/apps/App 1/deep/login.ini"}, []string{"/apps/App 1/login.ini", "/apps/App 2/login.ini"}},
		"an instance found anywhere": {"${instance.root}/login.ini", "", "", []string{"/apps/App 1/keys.ini"}, []string{"/apps/App 1/login.ini"}},
		"an unknown variable":        {"${no.such.variable}/login.ini", "", "", nil, []string{"/apps/App 1/keys.ini"}},
		"the captured folder":        {"", "", "app 1/deep", []string{"/apps/App 1/keys.ini"}, []string{"/apps/App 1/deep/keys.ini"}},
	} {
		rules := rulesOf(&modules.Module{ID: "apps.a", Config: &modules.ConfigDef{InstanceDetectors: []modules.InstanceDetectorDef{{ID: "path", Type: "path", Glob: test.glob}}},
			Capture: &modules.CaptureDef{Files: []modules.CaptureFile{{Source: "/apps/App 1", Dest: "apps/a/App"}, {Source: "/apps/App 2", Dest: "apps/a/App2"}}, ExcludeGlobs: []string{test.exclude}},
			Secrets: &modules.SecretsDef{Files: []string{test.secret}}})
		for _, file := range test.takes {
			if !rules.takes(file) {
				t.Errorf("%s: does not take %q", name, file)
			}
		}
		for _, file := range test.not {
			if rules.takes(file) {
				t.Errorf("%s: takes %q", name, file)
			}
		}
	}
}

// ofItsOwnSave gives what an update would not take over from a save that a capture of m writes today, with
// each file that it writes.
func ofItsOwnSave(t *testing.T, m *modules.Module, heldBack func(source string) bool) []string {
	t.Helper()
	k := &keptSettings{root: t.TempDir(), roots: map[string]string{m.ID: "configs/x"}, today: map[string][]formerFile{}, entries: map[string][]manifest.RestoreEntry{},
		old: map[string][]string{}, parts: map[string][]string{}, leave: map[string]bool{}, leaveValue: map[string]bool{}, instead: map[string][]byte{}}
	for _, entry := range m.Restore {
		k.entries[m.ID] = append(k.entries[m.ID], rewriteLegacyRestore(entry, "x"))
	}
	write := func(dest string, content []byte) {
		writeCaptureFile(t, filepath.Join(k.root, "configs", "x", path.Base(catalogPath(dest))), content)
	}
	for _, file := range m.Capture.Files {
		name := path.Base(strings.TrimRight(catalogPath(expandPath(file.Source)), "/"))
		if len(file.IncludeGlobs) == 0 && !heldBack(file.Dest) && !matchesExcludeGlobs(name, m.Capture.ExcludeGlobs) {
			write(file.Dest, []byte("x"))
		}
	}
	_, conflicts := modules.ResolveRegistrySecretScope(m)
	isSkipped := func(coordinate string) bool {
		return slices.ContainsFunc(conflicts, func(c modules.RegistryCaptureConflict) bool { return strings.HasPrefix(c.Coordinate, coordinate) })
	}
	for i, key := range m.Capture.RegistryKeys {
		if full, isUser := strings.CutPrefix(registryfile.CanonicalKey(key.Key), "HKCU"); isUser && !isSkipped(fmt.Sprintf("capture.registryKeys[%d]", i)) {
			write(key.Dest, []byte("Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER"+full+"]\r\n\"Example of a setting\"=dword:00000001\r\n\r\n"))
		}
	}
	var values []CapturedRegistryValue
	for i, value := range m.Capture.RegistryValues {
		if !isSkipped(fmt.Sprintf("capture.registryValues[%d]", i)) {
			values = append(values, CapturedRegistryValue{Key: value.Key, ValueName: value.ValueName, ValueType: "REG_SZ", Existed: true})
		}
	}
	if len(values) > 0 {
		content, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		write(registryValuesFile, content)
	}
	k.judgeFlat(m.ID, rulesOf(m))
	return append(k.old[m.ID], k.parts[m.ID]...)
}

// A profile can lie on a network share, and a folder can be written with a separator behind it.
func TestAPlaceOnANetworkShareIsKnownAgain(t *testing.T) {
	rules := rulesOf(&modules.Module{ID: "apps.a", Capture: &modules.CaptureDef{Files: []modules.CaptureFile{{Source: `\\server\profiles\App\`, Dest: "apps/a/App"}}},
		Secrets: &modules.SecretsDef{Files: []string{`\\server\profiles\App\login.ini`}}})
	for file, takes := range map[string]bool{"keys.ini": true, "login.ini": false} {
		if got := rules.takes(inPlace(placeOf(`\\server\profiles\App\`), file)); got != takes {
			t.Errorf("takes(%q) = %v", file, got)
		}
	}
}

// Each module of the catalogue takes over what it saves itself: no file of a save of today is named.
func TestEveryModuleTakesOverItsOwnSettings(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := modules.GetCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	looked := 0
	for _, platform := range []string{"windows", "linux", "darwin"} {
		for id, m := range modules.FilterCatalogForPlatform(catalog, platform) {
			rules := rulesOf(m)
			if m.Capture == nil {
				continue
			}
			heldBack := func(source string) bool { // a file that the module names and holds back
				return m.Secrets != nil && slices.ContainsFunc(m.Capture.Files, func(file modules.CaptureFile) bool {
					_, is := below(path.Base(catalogPath(file.Dest)), path.Base(catalogPath(source)))
					return is && matchesSecrets(expandPath(file.Source), filesystemSecretPatterns(m.Secrets.Files))
				})
			}
			for _, name := range ofItsOwnSave(t, m, heldBack) {
				t.Errorf("%s on %s: a save of today has %q, and an update does not take it", id, platform, name)
			}
			for _, entry := range m.Restore {
				looked++
				rewritten := rewriteLegacyRestore(entry, "x")
				switch entry.Type {
				case "copy", "merge-json", "merge-ini", "append":
					file := placeOf(entry.Target)
					if places := slices.DeleteFunc(slices.Clone(rules.places), func(p savedPlace) bool { return p.path != file }); len(places) == 0 {
						t.Errorf("%s on %s: a save has %q for %q, and no place of the module is that", id, platform, rewritten.Source, entry.Target)
					} else if len(places[0].file.IncludeGlobs) == 0 && rules.takes(file) == heldBack(entry.Source) {
						t.Errorf("%s on %s: takes(%q) = %v", id, platform, entry.Target, rules.takes(file))
					}
				case "registry-set":
					if !rules.takesValue(entry.Key, entry.ValueName) {
						t.Errorf("%s on %s does not take %q %q", id, platform, entry.Key, entry.ValueName)
					}
				case "registry-import":
					if !slices.ContainsFunc(m.Capture.RegistryKeys, func(k modules.CaptureRegistryKey) bool { return strings.EqualFold(k.Key, entry.Target) }) {
						t.Errorf("%s on %s imports %q and does not read it", id, platform, entry.Target)
					}
				}
			}
		}
	}
	if looked < 100 {
		t.Errorf("looked at %d restore entries", looked)
	}
}
