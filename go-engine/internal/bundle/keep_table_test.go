// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// earlierPlace is one place of an earlier save, with a text that only its settings have.
type earlierPlace struct {
	place, kind string
	entry       manifest.RestoreEntry
	name        string // how a warning names it
	marker      string
}

const (
	placeToday       = "today"        // a capture of today reads it
	placeFormer      = "former"       // only an earlier release read it, and a restore brings it back
	placeGivenUp     = "given up"     // no module knows it
	placeLogin       = "login"        // a capture of today reads its surroundings and holds it back
	placeFormerLogin = "former login" // the same for a place of an earlier release
	placeRepository  = "repository"   // it is in the folder of a version control system

	isRead     = "read anew"
	isEmpty    = "looked for and not found"
	isNotRead  = "not read"
	isUnknown  = "unknown"
	isNone     = "none"
	isExcluded = "left out by the person"
)

// Nothing that an update takes over is silent. The rules of today say that it holds no login, or it leaves
// and a warning names it, or it stays and a warning says that nobody looked at it.
func TestNothingThatAnUpdateTakesOverIsSilent(t *testing.T) {
	const id = "apps.x"
	var kinds []earlierPlace
	for _, place := range []string{placeToday, placeFormer, placeGivenUp, placeLogin, placeFormerLogin, placeRepository} {
		for _, kind := range []string{"file", "folder", "key", "value"} {
			if place != placeRepository || kind == "file" || kind == "folder" {
				kinds = append(kinds, earlierPlace{place: place, kind: kind})
			}
		}
	}
	groups := map[string][]earlierPlace{"all together": kinds}
	for _, one := range kinds {
		groups[one.place+", "+one.kind] = []earlierPlace{one}
	}
	for name, group := range groups {
		for _, state := range []string{isRead, isEmpty, isNotRead, isUnknown, isNone, isExcluded} {
			for _, only := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/only %v", name, state, only), func(t *testing.T) {
					dir := t.TempDir()
					places := slices.Clone(group)
					today := &modules.Module{ID: id, Capture: &modules.CaptureDef{}, Secrets: &modules.SecretsDef{}}
					save := saveOfPlaces(t, dir, places, today, state == isNone)

					catalog := map[string]*modules.Module{id: today}
					if state == isUnknown {
						delete(catalog, id)
					}
					request := testCaptureBundleRequest(t, dir, nil, nil)
					keep := KeptSettings{Save: save, Catalog: catalog, LeaveOut: !only}
					switch state {
					case isRead, isEmpty:
						reader := flatModule(t, dir, id, "now", "now")
						reader.Capture.Files[0].Optional = true
						today.Capture.Files = append(today.Capture.Files, reader.Capture.Files...)
						today.Restore = append(today.Restore, reader.Restore...)
						if state == isEmpty {
							if err := os.Remove(reader.Capture.Files[0].Source); err != nil {
								t.Fatal(err)
							}
						}
						request.Modules, keep.Read = []*modules.Module{reader}, map[string]bool{id: true}
					case isExcluded:
						keep.Excluded = map[string]bool{id: true}
					}
					for run := range 2 {
						use := keep
						request.Keep = &use
						result, err := CreateCaptureBundle(request)
						if err != nil {
							t.Fatal(err)
						}
						everyFileHasAnOwner(t, request.OutputPath)
						checkPlaces(t, places, state, only, run, result.Earlier, readBundleFiles(t, request.OutputPath))
						keep.Save = request.OutputPath
					}
				})
			}
		}
	}
}

// saveOfPlaces writes a save with each of places, and gives today the rules for them.
func saveOfPlaces(t *testing.T, dir string, places []earlierPlace, today *modules.Module, none bool) string {
	t.Helper()
	save := manifest.Manifest{Version: 1, Name: "x", Apps: []manifest.App{}, ConfigModules: []string{today.ID}}
	folder, owner := "configs/x", today.ID
	if none {
		save.ConfigModules, folder, owner = nil, "mine", ""
	}
	for i := range places {
		p := &places[i]
		p.marker = fmt.Sprintf("marker-%04d", i)
		short := strings.ReplaceAll(p.place, " ", "-") + "-" + p.kind
		target, key := filepath.Join(dir, "to", short), `HKCU\Software\Example\`+short
		source := fmt.Sprintf("%s/%d/", folder, i)
		dest := "apps/x/" + short
		content, file := []byte(p.marker), source+"a.ini"
		restore := modules.RestoreDef{Type: "copy", Source: "./payload/" + dest, Target: target}
		p.name = target
		switch p.kind {
		case "file":
			if p.place == placeRepository {
				restore.Target = filepath.Join(target, ".git", "config")
				p.name = restore.Target
			}
			p.entry.Source = "./" + file
		case "folder":
			if p.place == placeRepository {
				file = source + "all/.git/config"
				p.name = filepath.Join(target, ".git")
			} else {
				file = source + "all/a.ini"
			}
			p.entry.Source = "./" + source + "all"
		case "key":
			restore.Type, restore.Target, p.name = "registry-import", key, key
			file = source + "a.reg"
			content = []byte("Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER" + strings.TrimPrefix(key, "HKCU") + "]\r\n\"Word\"=\"" + p.marker + "\"\r\n\r\n")
			p.entry.Source = "./" + file
		case "value":
			restore = modules.RestoreDef{Type: "registry-set", Key: key, ValueName: "Word"}
			p.name = key + `\Word`
			p.entry.Key, p.entry.ValueName, p.entry.ValueType, p.entry.Data = key, "Word", "REG_SZ", p.marker
			file = ""
		}
		p.entry.Type, p.entry.Target, p.entry.FromModule = restore.Type, restore.Target, owner
		if file != "" {
			writeCaptureFile(t, filepath.Join(dir, "save", filepath.FromSlash(file)), content)
		}
		save.Restore = append(save.Restore, p.entry)

		isRegistry := p.kind == "key" || p.kind == "value"
		switch p.place {
		case placeToday, placeLogin, placeRepository:
			if p.place == placeRepository && p.kind == "file" {
				break // no module names such a file
			}
			today.Restore = append(today.Restore, restore)
			switch p.kind {
			case "key":
				today.Capture.RegistryKeys = append(today.Capture.RegistryKeys, modules.CaptureRegistryKey{Key: key, Dest: dest})
			case "value":
				today.Capture.RegistryValues = append(today.Capture.RegistryValues, modules.CaptureRegistryValue{Key: key, ValueName: "Word"})
			default:
				today.Capture.Files = append(today.Capture.Files, modules.CaptureFile{Source: target, Dest: dest})
			}
		case placeFormer, placeFormerLogin:
			today.Former = append(today.Former, modules.FormerTarget{Module: today.ID, On: []string{runtime.GOOS},
				Type: restore.Type, Target: restore.Target, Key: restore.Key, ValueName: restore.ValueName})
		}
		switch {
		case p.place != placeLogin && p.place != placeFormerLogin:
		case isRegistry:
			today.Secrets.RegistryKeys = append(today.Secrets.RegistryKeys, key)
		case p.place == placeLogin:
			today.Secrets.Files = append(today.Secrets.Files, target)
		default:
			today.Secrets.UnnamedFilesIn = append(today.Secrets.UnnamedFilesIn, target)
		}
	}
	data, err := json.Marshal(save)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "save", "save.jsonc")
	writeCaptureFile(t, file, data)
	return file
}

func checkPlaces(t *testing.T, places []earlierPlace, state string, only bool, run int, warnings []EarlierSettings, files map[string][]byte) {
	t.Helper()
	plain := func(name string) string { return strings.ToLower(strings.ReplaceAll(name, `\`, "/")) + "/" }
	known := state == isRead || state == isEmpty || state == isNotRead
	strict := !only || state == isRead || state == isEmpty
	notHere, anyThere := 0, false
	for _, warning := range warnings {
		if warning.NotHere {
			notHere++
		}
		if run == 1 && !warning.Stays {
			t.Errorf("the second update still has something to say: %+v", warning)
		}
	}
	for _, p := range places {
		stays, leaves, emptied := false, false, false // what the warnings say
		for _, warning := range warnings {
			if warning.Unchecked && len(warning.Names) == 0 {
				stays = true // the whole module
			}
			for _, name := range slices.Concat(warning.Names, warning.Parts) {
				if strings.HasPrefix(plain(name), plain(p.name)) || strings.HasPrefix(plain(p.name), plain(name)) {
					stays, leaves = stays || warning.Stays, leaves || !warning.Stays
				}
			}
			emptied = emptied || slices.Contains(warning.Emptied, p.name)
		}
		there := false
		for _, content := range files {
			there = there || containsText(content, p.marker)
		}
		anyThere = anyThere || there

		want := true
		switch {
		case state == isExcluded:
			want = false
		case !strict:
		case p.place == placeRepository:
			want = false
		case !known:
		case p.place == placeLogin || p.place == placeFormerLogin || p.place == placeGivenUp || p.place == placeToday && state == isRead:
			want = false
		}
		where := fmt.Sprintf("update %d, %s %s", run+1, p.place, p.kind)
		if there != want {
			t.Errorf("%s: in the new save %v, want %v", where, there, want)
			continue
		}
		// The person knows what they left out, and a capture of now that finds nothing says so for all.
		silent := state == isExcluded || p.place == placeToday && known && state != isRead
		switch {
		case silent && (stays || leaves):
			t.Errorf("%s: a warning names it: %+v", where, warnings)
		case silent:
		case there && (!stays || leaves):
			t.Errorf("%s: it stays, and the warnings are %+v", where, warnings)
		case !there && run == 0 && !leaves:
			t.Errorf("%s: it leaves without a word: %+v", where, warnings)
		case !there && run == 0 && known && p.kind == "key" && (p.place == placeLogin || p.place == placeFormerLogin) && !emptied:
			t.Errorf("%s: no warning says that nothing of the key is left: %+v", where, warnings)
		}
	}
	want := 0
	if state == isEmpty && anyThere {
		want = 1
	}
	if notHere != want {
		t.Errorf("update %d: %d warnings that this computer has no settings, want %d: %+v", run+1, notHere, want, warnings)
	}
}

// What this run finds of an app replaces the versions of the earlier save, and what goes with that is
// named. When it finds none, all of them stay.
func TestAVersionThatThisComputerDoesNotHaveIsNamed(t *testing.T) {
	const id = "apps.v2"
	for _, only := range []bool{false, true} {
		for _, found := range []bool{false, true} {
			t.Run(fmt.Sprintf("found %v, only %v", found, only), func(t *testing.T) {
				dir := t.TempDir()
				old, now := filepath.Join(dir, "old"), filepath.Join(dir, "now")
				writeCaptureFile(t, filepath.Join(old, "prefs.json"), []byte("old"))
				writeCaptureFile(t, filepath.Join(now, "prefs.json"), []byte("now"))
				first := testGenerationCapturePlan(t, id, "instance-a", old, false, false)
				second := first
				second.Instance.ID, second.Instance.Root, second.Instance.Evidence.Path = "instance-b", now, now
				second.Instance.Version = modules.NewVersionEvidence("28.0")
				request := testCaptureBundleRequest(t, dir, []*modules.Module{first.Module}, []ConfigSetCapturePlan{first, second})
				if _, err := CreateCaptureBundle(request); err != nil {
					t.Fatal(err)
				}
				request.GenerationPlans = nil
				want := []string{id + ": now", id + ": old"}
				if found {
					request.GenerationPlans, want = []ConfigSetCapturePlan{second}, want[:1]
				}
				for run := range 2 {
					request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{id: first.Module},
						Read: map[string]bool{id: true}, LeaveOut: !only}
					result, err := CreateCaptureBundle(request)
					if err != nil {
						t.Fatal(err)
					}
					if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, want) {
						t.Errorf("update %d: the save has %q, want %q", run+1, got, want)
					}
					switch {
					case found && run == 1:
						if len(result.Earlier) != 0 {
							t.Errorf("the second update still has something to say: %+v", result.Earlier)
						}
					case len(result.Earlier) != 1:
						t.Errorf("update %d: %+v, want one warning", run+1, result.Earlier)
					case found:
						if e := result.Earlier[0]; !e.Replaced || e.Stays || len(e.Names) != 1 || !strings.Contains(e.Names[0], "27.4") {
							t.Errorf("the warning is %+v", e)
						}
					case !result.Earlier[0].NotHere || !result.Earlier[0].Stays:
						t.Errorf("update %d: the warning is %+v", run+1, result.Earlier[0])
					}
				}
			})
		}
	}
}

// The app has no settings here, and another one that was read has its place now. One target gets one value.
func TestAPlaceThatAnotherModuleReadReplacesTheEarlierOne(t *testing.T) {
	dir := t.TempDir()
	x, y := flatModule(t, dir, "apps.x", "shared", "earlier"), flatModule(t, dir, "apps.y", "shared", "now")
	request := testCaptureBundleRequest(t, dir, []*modules.Module{x}, nil)
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	request.Modules = []*modules.Module{y}
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{"apps.x": x, "apps.y": y},
		Read: map[string]bool{"apps.x": true, "apps.y": true}, LeaveOut: true}
	result, err := CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, []string{"apps.y: now to shared"}) {
		t.Errorf("the save restores %q", got)
	}
	if len(result.Earlier) != 1 || result.Earlier[0].ModuleID != "apps.x" || !result.Earlier[0].Replaced || !slices.Equal(result.Earlier[0].Names, []string{x.Restore[0].Target}) {
		t.Errorf("the warnings are %+v", result.Earlier)
	}
}
