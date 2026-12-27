//go:build !windows

package bundle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A file that names no app can lie in the folder that an app of this run gets. Both stay, each with its own
// text, and a second update changes nothing.
func TestAFileOfThePersonStaysApartFromTheAppOfThatFolder(t *testing.T) {
	for name, folder := range map[string]string{"the same name": "configs/b", "in other letters": "Configs/B", "beside an earlier one": "configs/b"} {
		t.Run(name, func(t *testing.T) {
			dir, save := t.TempDir(), ""
			b := &modules.Module{ID: "apps.b", Capture: &modules.CaptureDef{Files: []modules.CaptureFile{
				{Source: filepath.Join(dir, "App", "b.json"), Dest: "apps/b/b.json"}, {Source: filepath.Join(dir, "App", "Profiles"), Dest: "apps/b/Profiles"}}},
				Restore: []modules.RestoreDef{{Type: "copy", Source: "./payload/apps/b/b.json", Target: filepath.Join(dir, "App", "b.json")},
					{Type: "copy", Source: "./payload/apps/b/Profiles", Target: filepath.Join(dir, "App", "Profiles")}}}
			writeCaptureFile(t, filepath.Join(dir, "App", "b.json"), []byte("app"))
			writeCaptureFile(t, filepath.Join(dir, "App", "Profiles", "one.cfg"), []byte("app one"))

			save = filepath.Join(dir, "by-hand.jsonc")
			want := map[string]string{"b.json": "mine", "Profiles/one.cfg": "my one", "Profiles/two.cfg": "my two", "home.json": "my home"}
			for file, text := range want {
				writeCaptureFile(t, filepath.Join(dir, filepath.FromSlash(folder), filepath.FromSlash(file)), []byte(text))
			}
			more := ""
			if name == "beside an earlier one" {
				writeCaptureFile(t, filepath.Join(dir, "configs", "_own", "b", "b.json"), []byte("older"))
				more = fmt.Sprintf(`,{"type":"copy","source":"./configs/_own/b/b.json","target":%q}`, filepath.Join(dir, "elsewhere", "older.json"))
				want["older.json"] = "older"
			}
			text := fmt.Sprintf(`{"version":1,"name":"x","apps":[{"id":"x"}],"restore":[{"type":"copy","source":"./%[1]s/b.json","target":%[2]q},
				{"type":"copy","source":"./%[1]s/Profiles","target":%[3]q}%[4]s],"homeManager":{"settings":{"files":{"~/.home.json":"./%[1]s/home.json"}}}}`,
				folder, filepath.Join(dir, "elsewhere", "b.json"), filepath.Join(dir, "elsewhere", "Profiles"), more)
			writeCaptureFile(t, save, []byte(text))

			sources := map[string]string{}
			for round := 1; round <= 3; round++ {
				request := testCaptureBundleRequest(t, dir, []*modules.Module{b}, nil)
				request.OutputPath = filepath.Join(dir, fmt.Sprintf("round-%d.zip", round))
				writeCaptureFile(t, request.ManifestPath, []byte(text))
				request.Keep = &KeptSettings{Save: save, LeaveOut: true, Catalog: map[string]*modules.Module{"apps.b": b}, Read: map[string]bool{"apps.b": true}}
				if _, err := CreateCaptureBundle(request); err != nil {
					t.Fatal(err)
				}
				everyFileHasAnOwner(t, request.OutputPath)
				save = request.OutputPath
				got, now := textsByTarget(t, save, filepath.Join(dir, "elsewhere"))
				if app := got["App/b.json"] + ", " + got["App/Profiles/one.cfg"]; app != "app, app one" || got["App/Profiles/two.cfg"] != "" {
					t.Fatalf("round %d: the app has %q", round, got)
				}
				for file, mine := range want {
					if got[file] != mine {
						t.Fatalf("round %d: %s has %q, want %q", round, file, got[file], mine)
					}
				}
				if round > 1 && !sameTexts(now, sources) {
					t.Fatalf("round %d: the files of the person moved from %v to %v", round, sources, now)
				}
				sources = now
				saved := loadSaved(t, save)
				data, _ := json.Marshal(saved.HomeManager)
				text = `{"version":1,"name":"x","apps":[{"id":"x"}],"homeManager":` + string(data) + `}`
			}
		})
	}
}

func sameTexts(a, b map[string]string) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func loadSaved(t *testing.T, save string) *manifest.Manifest {
	t.Helper()
	file, err := ExtractBundle(save)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(file)) })
	saved, err := manifest.LoadManifest(file)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// textsByTarget gives the text that a save has for each place, and the source of each entry without a module.
// The names begin below person, or with App for the folder beside it.
func textsByTarget(t *testing.T, save, person string) (texts, sources map[string]string) {
	t.Helper()
	file, err := ExtractBundle(save)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(file))
	saved, err := manifest.LoadManifest(file)
	if err != nil {
		t.Fatal(err)
	}
	texts, sources = map[string]string{}, map[string]string{}
	add := func(target, source string) {
		root := filepath.Join(filepath.Dir(file), filepath.FromSlash(source))
		_ = filepath.WalkDir(root, func(at string, entry os.DirEntry, err error) error {
			if err != nil {
				t.Fatalf("%s is not in the save: %v", source, err)
			}
			if !entry.IsDir() {
				inside, _ := filepath.Rel(root, at)
				data, _ := os.ReadFile(at)
				texts[strings.TrimSuffix(filepath.ToSlash(filepath.Join(target, inside)), "/.")] += string(data)
			}
			return nil
		})
	}
	for _, entry := range saved.Restore {
		target, err := filepath.Rel(person, entry.Target)
		if err != nil {
			t.Fatal(err)
		}
		add(strings.TrimPrefix(filepath.ToSlash(target), "../"), entry.Source)
		if entry.FromModule == "" {
			sources[target] = entry.Source
		}
	}
	if saved.HomeManager != nil && saved.HomeManager.Settings != nil {
		for target, source := range saved.HomeManager.Settings.Files {
			add(strings.TrimPrefix(target, "~/."), source)
			sources[target] = source
		}
	}
	return texts, sources
}

// What only the earlier save has in a registry key that this run read anew leaves, and the report names it.
func TestTheReportNamesWhatARegistryKeyLost(t *testing.T) {
	host, export, most := registryHostOS, runRegistryExport, maxGone
	t.Cleanup(func() { registryHostOS, runRegistryExport, maxGone = host, export, most })
	registryHostOS = "windows"
	const key, long = `HKCU\Software\Example`, `HKEY_CURRENT_USER\Software\Example`
	file := func(sections ...string) []byte {
		return []byte("Windows Registry Editor Version 5.00\r\n\r\n" + strings.Join(sections, "\r\n"))
	}
	section := func(inside string, values ...string) string {
		text := "[" + long + inside + "]\r\n"
		for _, value := range values {
			text += value + "\r\n"
		}
		return text
	}
	theme, size, plain := `"Theme"="dark"`, `"Size"="2"`, `@="x"`
	for name, test := range map[string]struct {
		was, now []byte
		own      string // an entry of the person
		want     []string
	}{
		"the same":            {file(section("", theme, size)), file(section("", theme, size)), "", nil},
		"another value":       {file(section("", theme)), file(section("", `"theme"="light"`)), "", nil},
		"a value":             {file(section("", theme, size, plain)), file(section("", theme)), "", []string{key + `\Size`, key + `\(Default)`}},
		"a key and all of it": {file(section("", theme), section(`\Sessions\work`, size), section(`\Sessions\work\Deep`, size), section(`\Sessions\home`, size)), file(section("", theme), section(`\Sessions\home`, size)), "", []string{key + `\Sessions\work`}},
		"an empty key":        {file(section("", theme), section(`\Empty`)), file(section("", theme)), "", []string{key + `\Empty`}},
		"the person has it":   {file(section("", theme, size)), file(section("", theme)), `{"type":"registry-set","key":"HKCU\\Software\\Example","valueName":"Size","valueType":"REG_SZ","data":"2","target":"HKCU\\Software\\Example"}`, nil},
	} {
		for _, maxGone = range []int{most, 2, 1} {
			t.Run(fmt.Sprintf("%s, %d at once", name, maxGone), func(t *testing.T) {
				dir := t.TempDir()
				m := &modules.Module{ID: "apps.b", Capture: &modules.CaptureDef{RegistryKeys: []modules.CaptureRegistryKey{{Key: key, Dest: "apps/b/app.reg"}}},
					Restore: []modules.RestoreDef{{Type: "registry-import", Source: "./payload/apps/b/app.reg", Target: key}}}
				read := func(text []byte) {
					runRegistryExport = func(_, destination string) error { return os.WriteFile(destination, text, 0o600) }
				}
				read(test.was)
				request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, nil)
				if _, err := CreateCaptureBundle(request); err != nil {
					t.Fatal(err)
				}
				save := request.OutputPath
				if test.own != "" {
					extracted, err := ExtractBundle(save)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(extracted)) })
					data, err := os.ReadFile(extracted)
					if err != nil {
						t.Fatal(err)
					}
					var fields map[string]any
					if err := json.Unmarshal(manifest.StripJsoncComments(data), &fields); err != nil {
						t.Fatal(err)
					}
					var own any
					if err := json.Unmarshal([]byte(test.own), &own); err != nil {
						t.Fatal(err)
					}
					fields["restore"] = append(fields["restore"].([]any), own)
					data, _ = json.Marshal(fields)
					writeCaptureFile(t, extracted, data)
					save = extracted
				}
				read(test.now)
				request.OutputPath = filepath.Join(dir, "second.zip")
				request.Keep = &KeptSettings{Save: save, LeaveOut: true, Catalog: map[string]*modules.Module{"apps.b": m}, Read: map[string]bool{"apps.b": true}}
				result, err := CreateCaptureBundle(request)
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, one := range result.Earlier {
					if one.Missing {
						got = append(got, one.Names...)
					}
				}
				if !slices.Equal(got, test.want) {
					t.Errorf("the report names %q, want %q; all: %+v", got, test.want, result.Earlier)
				}
			})
		}
	}
}

// A module can give its detector another id. Then nothing says where the files of an earlier config set were, so
// they stay and are named, whether the module holds something back or not.
func TestSettingsOfARenamedDetectorStay(t *testing.T) {
	const id = "apps.v2"
	for _, secret := range []string{"", `"secrets": {"files": ["${instance.root}/login.json"]},`} {
		dir := t.TempDir()
		root := filepath.Join(dir, "App 7")
		writeCaptureFile(t, filepath.Join(root, "prefs.json"), []byte("prefs"))
		glob, _ := json.Marshal(filepath.Join(dir, "App *"))
		module := func(detector string) *modules.Module {
			m, err := modules.ParseModuleJSON([]byte(`{"moduleSchemaVersion": 2, "id": "apps.v2", "displayName": "V2", "sensitivity": "low", "matches": {}, ` + secret + `
			"config": {"instanceDetectors":[{"id":"` + detector + `","type":"path","glob":` + string(glob) + `}],"sets": [{"id": "preferences", "generations": [{"id": "g1", "order": 1, "capture": {"files": [
			{"source": "${instance.root}/prefs.json", "dest": "prefs.json"}]}}]}]}}`))
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		m := module("path")
		plan := testGenerationCapturePlan(t, id, "one", root, false, false)
		plan.Module, plan.Set, plan.Generation = m, &m.Config.Sets[0], &m.Config.Sets[0].Generations[0]
		request := testCaptureBundleRequest(t, dir, []*modules.Module{m}, []ConfigSetCapturePlan{plan})
		if _, err := CreateCaptureBundle(request); err != nil {
			t.Fatal(err)
		}
		request.Modules, request.GenerationPlans = nil, nil
		request.Keep = &KeptSettings{Save: request.OutputPath, LeaveOut: true, Catalog: map[string]*modules.Module{id: module("folder")}}
		result, err := CreateCaptureBundle(request)
		if err != nil {
			t.Fatal(err)
		}
		if saved := loadSaved(t, request.OutputPath); len(saved.ConfigCaptures) != 1 {
			t.Errorf("secrets %q: the save has %d config sets", secret, len(saved.ConfigCaptures))
		}
		if len(result.Earlier) != 1 || !result.Earlier[0].Unchecked || !result.Earlier[0].Stays {
			t.Errorf("secrets %q: the report says %+v", secret, result.Earlier)
		}
	}
}
