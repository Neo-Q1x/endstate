// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/registryfile"
)

// A restore brings back every former target of the catalogue that is no exception. So an update takes each
// of them over, unless it can hold a login, and names what it does not take.
func TestAnUpdateTakesOverEveryFormerTargetThatARestoreBringsBack(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := modules.GetCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	list, err := modules.ReadFormerTargets(filepath.Join(repo, "catalog", modules.FormerTargetsFile))
	if err != nil {
		t.Fatal(err)
	}
	exception := map[string]bool{}
	for _, e := range list.Exceptions {
		exception[e.Module+"\n"+e.Target] = true
	}
	looked := 0
	for _, goos := range modules.PlatformOSes() {
		today := modules.FilterCatalogForPlatform(catalog, goos)
		for id, targets := range list.Modules {
			root := t.TempDir()
			save := manifest.Manifest{Version: 1, Name: "x", Apps: []manifest.App{}, ConfigModules: []string{id}}
			var want, places []string
			for i, target := range targets {
				owner := today[target.Now]
				if target.Now == "" {
					owner = today[id]
				}
				if !slices.Contains(target.On, goos) || target.Type == "delete-glob" || owner == nil {
					continue
				}
				looked++
				source := path.Join("configs", legacyModuleDirName(id), fmt.Sprint(i), "settings")
				entry := manifest.RestoreEntry{Type: target.Type, Source: "./" + source, Target: target.Target, FromModule: id}
				place, content, login := target.Target, "x", false
				switch target.Type {
				case "registry-set":
					entry.Source, entry.Key, entry.ValueName, entry.ValueType, entry.Data = "", target.Key, target.ValueName, "dword", "1"
					place = target.Key + `\` + target.ValueName
					scope, _ := modules.ResolveRegistrySecretScope(owner)
					login = scope.ExcludesValue(target.Key, target.ValueName) || scope.ExcludesKey(target.Key)
				case "registry-import":
					content = "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER" + registryfile.CanonicalKey(target.Target)[len("HKCU"):] + "]\r\n\"Example of a setting\"=dword:00000001\r\n\r\n"
					scope, _ := modules.ResolveRegistrySecretScope(owner)
					login = scope.ExcludesKey(target.Target)
				default:
					login = rulesOf(owner).withholds(placeOf(target.Target))
				}
				if entry.Source != "" {
					writeCaptureFile(t, filepath.Join(root, filepath.FromSlash(source)), []byte(content))
				}
				save.Restore = append(save.Restore, entry)
				places = append(places, place)
				if login || exception[id+"\n"+target.Target] {
					want = append(want, place)
				}
			}
			if len(save.Restore) == 0 {
				continue
			}
			data, err := json.Marshal(save)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(root, "save.jsonc")
			writeCaptureFile(t, file, data)
			k, err := openKept(CaptureBundleRequest{OS: goos, Keep: &KeptSettings{Save: file, Catalog: today, LeaveOut: true}})
			if err != nil {
				t.Fatalf("%s on %s: %v", id, goos, err)
			}
			got := slices.Concat(k.old[id], k.parts[id])
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || k.unchecked[id] {
				t.Errorf("%s on %s: the update leaves out %q (unchecked %v), want %q", id, goos, got, k.unchecked[id], want)
			}
			for i, entry := range save.Restore {
				if leaves := k.leaves(id, entry); leaves != slices.Contains(want, places[i]) {
					t.Errorf("%s on %s: %q leaves: %v", id, goos, places[i], leaves)
				}
			}
			k.close()
		}
	}
	if looked < 400 {
		t.Errorf("looked at %d former targets", looked)
	}
}

// The module saved two files once, and one of them it reads no more.
func TestWhatBecomesOfAPlaceThatNoCaptureReads(t *testing.T) {
	const id, other = "apps.a", "apps.other"
	target := func(dir string) string { return filepath.Join(dir, "to", "before") }
	cases := map[string]struct {
		change func(dir string, former *modules.FormerTarget, now map[string]*modules.Module)
		read   []string // the flat modules that this run reads
		set    bool     // the run reads the module with generations
		want   []string
		left   []string // what a warning names
	}{
		"nobody reads the module": {nil, nil, false, []string{"apps.a: before to before", "apps.a: first to a"}, nil},
		"the module is read anew": {nil, []string{id}, false, []string{"apps.a: before to before", "apps.a: now to a"}, nil},
		"another module has the place and is not read": {func(_ string, former *modules.FormerTarget, _ map[string]*modules.Module) { former.Now = other },
			[]string{id}, false, []string{"apps.a: before to before", "apps.a: now to a"}, nil},
		"another module has the place and is read": {func(_ string, former *modules.FormerTarget, _ map[string]*modules.Module) { former.Now = other },
			[]string{id, other}, false, []string{"apps.a: now to a", "apps.other: other to before"}, nil},
		"only the other module is read": {func(_ string, former *modules.FormerTarget, _ map[string]*modules.Module) { former.Now = other },
			[]string{other}, false, []string{"apps.a: first to a", "apps.other: other to before"}, nil},
		"a restore leaves it alone": {func(_ string, former *modules.FormerTarget, _ map[string]*modules.Module) {
			former.Reason = "It can hold a login."
		}, []string{id}, false, []string{"apps.a: now to a"}, []string{"before"}},
		"it can hold a login": {func(dir string, _ *modules.FormerTarget, now map[string]*modules.Module) {
			now[id].Secrets = &modules.SecretsDef{Files: []string{target(dir)}}
		}, []string{id}, false, []string{"apps.a: now to a"}, []string{"before"}},
		"the other module knows that it can hold a login": {func(dir string, former *modules.FormerTarget, now map[string]*modules.Module) {
			former.Now = other
			now[other].Secrets = &modules.SecretsDef{Files: []string{target(dir)}}
		}, nil, false, []string{"apps.a: first to a"}, []string{"before"}},
		"a target of now has it inside": {func(dir string, _ *modules.FormerTarget, now map[string]*modules.Module) {
			now[id].Restore[0].Target = filepath.Join(target(dir), "a")
		}, []string{id}, false, []string{"apps.a: now to a"}, []string{"a", "before"}},
		"the module has generations now": {nil, nil, true, []string{"apps.a: now"}, []string{"a", "before"}},
	}
	for name, test := range cases {
		for _, leaveOut := range []bool{false, true} {
			if !leaveOut && len(test.read) == 0 && !test.set {
				continue // nothing of a module that --only does not name leaves
			}
			t.Run(fmt.Sprintf("%s, leave out %v", name, leaveOut), func(t *testing.T) {
				dir := t.TempDir()
				first := flatModule(t, dir, id, "a", "first")
				before := filepath.Join(dir, "before.json")
				writeCaptureFile(t, before, []byte("before"))
				first.Capture.Files = append(first.Capture.Files, modules.CaptureFile{Source: before, Dest: "apps/a/before.json"})
				first.Restore = append(first.Restore, modules.RestoreDef{Type: "copy", Source: "./payload/apps/a/before.json", Target: target(dir)})
				request := testCaptureBundleRequest(t, dir, []*modules.Module{first}, nil)
				if _, err := CreateCaptureBundle(request); err != nil {
					t.Fatal(err)
				}

				catalog := map[string]*modules.Module{id: flatModule(t, dir, id, "a", "now"), other: flatModule(t, dir, other, "before", "other")}
				request.Modules = nil
				if test.set {
					root := filepath.Join(dir, "v2")
					writeCaptureFile(t, filepath.Join(root, "prefs.json"), []byte("now"))
					plan := testGenerationCapturePlan(t, id, "instance-a", root, false, false)
					catalog[id] = plan.Module
					request.Modules, request.GenerationPlans = []*modules.Module{plan.Module}, []ConfigSetCapturePlan{plan}
				}
				former := modules.FormerTarget{Module: id, On: []string{runtime.GOOS}, Type: "copy", Target: target(dir)}
				if test.change != nil {
					test.change(dir, &former, catalog)
				}
				formers := []modules.FormerTarget{former}
				if test.set {
					formers = append(formers, modules.FormerTarget{Module: id, On: []string{runtime.GOOS}, Type: "copy", Target: filepath.Join(dir, "to", "a")})
				}
				owner := id
				if former.Now != "" {
					owner = former.Now
				}
				catalog[owner].Former = formers
				for _, id := range test.read {
					request.Modules = append(request.Modules, catalog[id])
				}
				// No module says whether the place can hold a login, so every update says that it is there.
				unread := former.Now == "" && slices.Contains(test.want, "apps.a: before to before")
				for run, left := range [][]string{test.left, nil} { // the second update has nothing more to say
					request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: catalog, LeaveOut: leaveOut}
					result, err := CreateCaptureBundle(request)
					if err != nil {
						t.Fatal(err)
					}
					var names []string
					said := 0
					for _, earlier := range result.Earlier {
						if earlier.Stays || earlier.Unchecked {
							said++
							if !unread || !earlier.Stays || !earlier.Unchecked || !slices.Equal(earlier.Names, []string{target(dir)}) {
								t.Errorf("update %d: %+v", run+1, earlier)
							}
							continue
						}
						for _, name := range earlier.Names {
							names = append(names, filepath.Base(name))
						}
					}
					if (said == 1) != unread {
						t.Errorf("update %d: %d warnings about what stays unread, want one: %v", run+1, said, unread)
					}
					slices.Sort(names)
					if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, test.want) {
						t.Errorf("update %d: the save restores %q, want %q", run+1, got, test.want)
					}
					if !slices.Equal(names, left) {
						t.Errorf("update %d: the warnings name %q, want %q", run+1, names, left)
					}
				}
			})
		}
	}
}
