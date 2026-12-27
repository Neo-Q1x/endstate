// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// The invented apps of these tests. Paint is a Flatpak on Linux, with a preference in its
// shortcuts, a folder that it reads at two places on Windows, and a login among its brushes.
// Viewer is a Nix program.
const (
	paintModule = `{
  "id": "apps.paint", "displayName": "Paint",
  "matches": { "winget": ["Example.Paint"], "exe": ["paint.exe"] },
  "restore": [
    { "type": "copy", "source": "./payload/apps/paint/keys.ini", "target": "%APPDATA%\\Paint\\keys.ini", "backup": true, "optional": true },
    { "type": "copy", "source": "./payload/apps/paint/windows.ini", "target": "%APPDATA%\\Paint\\windows.ini", "backup": true, "optional": true },
    { "type": "copy", "source": "./payload/apps/paint/brushes", "target": "%APPDATA%\\Paint\\brushes", "backup": true, "optional": true },
    { "type": "copy", "source": "./payload/apps/paint/styles", "target": "%APPDATA%\\Paint\\styles", "backup": true, "optional": true },
    { "type": "copy", "source": "./payload/apps/paint/styles-old", "target": "%LOCALAPPDATA%\\Paint\\styles", "backup": true, "optional": true },
    { "type": "registry-import", "source": "./payload/apps/paint/options.reg", "target": "HKCU\\Software\\Paint", "backup": true, "optional": true }
  ],
  "capture": {
    "files": [
      { "source": "%APPDATA%\\Paint\\keys.ini", "dest": "apps/paint/keys.ini", "optional": true, "across": { "linux": "~/.var/app/org.example.Paint/config/paint/keys.ini" } },
      { "source": "%APPDATA%\\Paint\\windows.ini", "dest": "apps/paint/windows.ini", "optional": true },
      { "source": "%APPDATA%\\Paint\\brushes", "dest": "apps/paint/brushes", "optional": true, "across": { "linux": "~/.var/app/org.example.Paint/data/paint/brushes" } },
      { "source": "%APPDATA%\\Paint\\styles", "dest": "apps/paint/styles", "optional": true, "across": { "linux": "~/.var/app/org.example.Paint/data/paint/styles" } },
      { "source": "%LOCALAPPDATA%\\Paint\\styles", "dest": "apps/paint/styles-old", "optional": true, "across": { "linux": "~/.var/app/org.example.Paint/data/paint/styles" } }
    ],
    "registryKeys": [ { "key": "HKCU\\Software\\Paint", "dest": "apps/paint/options.reg", "optional": true } ],
    "excludeGlobs": ["**\\*.bak"]
  },
  "secrets": { "files": ["%APPDATA%\\Paint\\brushes\\account.json"] },
  "portableSettings": {
    "smooth": { "type": "boolean", "targets": {
      "windows": { "format": "ini", "file": "AppData/Roaming/Paint/keys.ini", "section": "View", "key": "smooth" },
      "linux": { "format": "ini", "file": ".var/app/org.example.Paint/config/paint/keys.ini", "section": "View", "key": "smooth" }
    } }
  },
  "platforms": { "linux": { "class": "exact", "install": { "ref": "org.example.Paint", "driver": "flatpak" }, "equivalents": { "dnf": ["paint"] } } }
}`
	viewerModule = `{
  "id": "apps.viewer", "displayName": "Viewer",
  "matches": { "winget": ["Example.Viewer"], "exe": ["viewer.exe"] },
  "restore": [ { "type": "copy", "source": "./payload/apps/viewer/config", "target": "%APPDATA%\\viewer\\config", "backup": true, "optional": true } ],
  "capture": { "files": [
    { "source": "%APPDATA%\\viewer\\config", "dest": "apps/viewer/config", "optional": true, "across": { "linux": "${xdg.config}/viewer/config" } }
  ] },
  "platforms": { "linux": { "class": "exact", "install": { "ref": "viewer" }, "equivalents": { "dnf": ["viewer"] } } }
}`
	paintKeys   = ".var/app/org.example.Paint/config/paint/keys.ini"
	paintData   = ".var/app/org.example.Paint/data/paint/"
	paintInHome = "~/" + paintKeys
)

// inventedCatalog loads the modules as the engine loads its own. Each change is a text of
// a module and what stands there in its place.
func inventedCatalog(t *testing.T, changes ...string) map[string]*modules.Module {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{"paint": paintModule, "viewer": viewerModule} {
		body = strings.NewReplacer(changes...).Replace(body)
		putFile(t, filepath.Join(root, "modules", "apps", name, "module.jsonc"), body)
	}
	catalog, problems, err := modules.GetCatalogWithDiagnostics(root)
	if err != nil || len(problems) != 0 || len(catalog) != 2 {
		t.Fatalf("%d modules, %v, %v", len(catalog), problems, err)
	}
	return catalog
}

func crossingFile(id, source, target string) manifest.RestoreEntry {
	return manifest.RestoreEntry{Type: "copy", Source: source, Target: target, Backup: true, Optional: true, FromModule: id}
}

// taken gives what a run on Linux makes of a save from Windows with entries and files.
func taken(t *testing.T, catalog map[string]*modules.Module, folder string, entries ...manifest.RestoreEntry) *manifest.Manifest {
	t.Helper()
	mf := &manifest.Manifest{Version: 1, CaptureOS: "windows", Restore: entries}
	projectTransfer(mf, "linux")
	takeSaved(mf, catalog, "linux", newRestoreEntryOwners(catalog, filepath.Join(folder, "manifest.jsonc"), ""))
	return mf
}

// cameAndStayed gives the places of the entries that run, and the reasons of the rest.
func cameAndStayed(mf *manifest.Manifest) (came []string, stayed map[string]string) {
	stayed = map[string]string{}
	for _, entry := range mf.Restore {
		came = append(came, entry.Source+" > "+entry.Place)
	}
	for _, item := range mf.Staying {
		stayed[item.Path] = item.Reason
	}
	slices.Sort(came)
	return came, stayed
}

// aboutEntries gives the items of staying that name one of entries. The others are files of the save
// that no entry reads.
func aboutEntries(staying []manifest.Staying, entries ...manifest.RestoreEntry) []manifest.Staying {
	return slices.DeleteFunc(slices.Clone(staying), func(item manifest.Staying) bool {
		return !slices.ContainsFunc(entries, func(entry manifest.RestoreEntry) bool { return entryInSave(entry) == item.Path })
	})
}

func TestASaveOfTodayBringsItsProvenFiles(t *testing.T) {
	catalog := inventedCatalog(t)
	home := computerOf(t, "linux")
	folder := t.TempDir()
	putHome(t, folder, map[string]string{
		"configs/paint/keys.ini": "[View]\n", "configs/paint/windows.ini": "x", "configs/paint/brushes/round.brush": "r",
		"configs/paint/styles-old/a.style": "a", "configs/paint/options.reg": "x", "configs/viewer/config": "c", "own/notes.txt": "n",
	})
	registry := manifest.RestoreEntry{Type: "registry-import", Source: "./configs/paint/options.reg", Target: `HKCU\Software\Paint`, FromModule: "apps.paint"}
	value := manifest.RestoreEntry{Type: "registry-set", Key: `HKCU\Software\Paint`, ValueName: "Colour", ValueType: "REG_SZ", Data: "red", FromModule: "apps.paint"}
	mf := taken(t, catalog, folder,
		crossingFile("apps.paint", "./configs/paint/brushes", `%APPDATA%\Paint\brushes`),
		crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\keys.ini`),
		crossingFile("apps.paint", "./configs/paint/windows.ini", `%APPDATA%\Paint\windows.ini`),
		crossingFile("apps.paint", "./configs/paint/styles", `%APPDATA%\Paint\styles`), // the old computer had none
		crossingFile("apps.paint", "./configs/paint/styles-old", `%LOCALAPPDATA%\Paint\styles`),
		registry, value,
		crossingFile("apps.viewer", "./configs/viewer/config", `%APPDATA%\viewer\config`),
		crossingFile("", "./own/notes.txt", `~/notes.txt`),
		crossingFile("apps.unknown", "./own/notes.txt", `~/notes.txt`),
	)
	came, stayed := cameAndStayed(mf)
	if want := []string{
		"./configs/paint/brushes > ~/" + paintData + "brushes",
		"./configs/paint/keys.ini > " + paintInHome,
		"./configs/paint/styles-old > ~/" + paintData + "styles",
		"./configs/viewer/config > ${xdg.config}/viewer/config",
	}; !slices.Equal(came, want) {
		t.Errorf("came\n%s\nwant\n%s", strings.Join(came, "\n"), strings.Join(want, "\n"))
	}
	want := map[string]string{
		"configs/paint/windows.ini": manifest.StaysNoPlace, "configs/paint/options.reg": manifest.StaysNoPlace,
		`HKCU\Software\Paint\Colour`: manifest.StaysNoPlace, "own/notes.txt": manifest.StaysNoPlace,
	}
	if got, _ := json.Marshal(stayed); len(stayed) != len(want) || !slices.Equal(got, mustJSON(t, want)) {
		t.Errorf("stayed %s", got)
	}
	if len(mf.Staying) != 5 {
		t.Errorf("%d items, want one for each entry with a file: %+v", len(mf.Staying), mf.Staying)
	}
	if !slices.Equal(mf.DroppedModules, []string{"apps.unknown"}) {
		t.Errorf("modules without anything: %v", mf.DroppedModules)
	}
	if last := mf.Restore[len(mf.Restore)-1]; filepath.Separator == '/' && last.Target != filepath.Join(home, ".config/viewer/config") {
		t.Errorf("target %s, want it below the configuration folder of this computer", last.Target)
	}
	if mf.Elsewhere != nil || mf.Restore[0].FromModule != "apps.paint" || !mf.Restore[0].Backup || !mf.Restore[0].Optional {
		t.Errorf("the entry does not have the options of the module: %+v", mf.Restore[0])
	}
}

// An app can read one folder at two places on Windows. The one that it reads first wins.
func TestOneOfTwoSavedFoldersComesToOnePlace(t *testing.T) {
	catalog, folder := inventedCatalog(t), t.TempDir()
	putHome(t, folder, map[string]string{"configs/paint/styles/a.style": "a", "configs/paint/styles-old/a.style": "old"})
	came, stayed := cameAndStayed(taken(t, catalog, folder,
		crossingFile("apps.paint", "./configs/paint/styles-old", `%LOCALAPPDATA%\Paint\styles`),
		crossingFile("apps.paint", "./configs/paint/styles", `%APPDATA%\Paint\styles`)))
	if !slices.Equal(came, []string{"./configs/paint/styles > ~/" + paintData + "styles"}) || len(stayed) != 1 || stayed["configs/paint/styles-old"] != manifest.StaysNoPlace {
		t.Errorf("came %v, stayed %v", came, stayed)
	}
}

// The save names a module and has a file. Whatever else it says, no path comes from it, and
// nothing outside of the save is read.
func TestASaveNeverDecidesAPath(t *testing.T) {
	catalog := inventedCatalog(t)
	home := computerOf(t, "linux")
	putHome(t, home, map[string]string{"private/keys.ini": "[View]\n", "AppData/Roaming/keys.ini": "[View]\n"})
	const target = `%APPDATA%\Paint\keys.ini`
	for name, entry := range map[string]manifest.RestoreEntry{
		"another target":               crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Other\keys.ini`),
		"a target on Linux":            crossingFile("apps.paint", "./configs/paint/keys.ini", paintInHome),
		"a target with ..":             crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\..\Paint\keys.ini`),
		"another type":                 {Type: "append", Source: "./configs/paint/keys.ini", Target: target, FromModule: "apps.paint"},
		"an absolute source":           crossingFile("apps.paint", filepath.Join(home, "private/keys.ini"), target),
		"a source in the home folder":  crossingFile("apps.paint", "~/private/keys.ini", target),
		"a source by a variable":       crossingFile("apps.paint", `%APPDATA%\keys.ini`, target),
		"a source by HOME":             crossingFile("apps.paint", "$HOME/private/keys.ini", target),
		"a source with ..":             crossingFile("apps.paint", "./configs/paint/../../../private/keys.ini", target),
		"the folder of another module": crossingFile("apps.paint", "./configs/viewer/keys.ini", target),
		"another folder of the save":   crossingFile("apps.paint", "./other/keys.ini", target),
		"a link out of the save":       crossingFile("apps.paint", "./configs/paint/link.ini", target),
		"below a link":                 crossingFile("apps.paint", "./configs/paint/linked/keys.ini", target),
		"the whole folder":             crossingFile("apps.paint", "./configs/paint", target),
		"another module":               crossingFile("apps.viewer", "./configs/paint/keys.ini", target),
	} {
		t.Run(name, func(t *testing.T) {
			folder := filepath.Join(home, "save")
			putHome(t, folder, map[string]string{"configs/paint/keys.ini": "[View]\n", "configs/viewer/keys.ini": "v", "other/keys.ini": "o"})
			for link, to := range map[string]string{"link.ini": "private/keys.ini", "linked": "private"} {
				link = filepath.Join(folder, "configs/paint", link)
				_ = os.Remove(link)
				if err := os.Symlink(filepath.Join(home, to), link); err != nil {
					t.Skip("no symbolic links here:", err)
				}
			}
			mf := taken(t, catalog, folder, entry)
			staying := aboutEntries(mf.Staying, entry)
			if len(mf.Restore) == 0 && len(staying) == 0 && name == "a source by a variable" {
				return // only Windows knows the variable, so here it is the name of a file that the save lacks
			}
			if len(mf.Restore) != 0 || len(staying) != 1 {
				t.Fatalf("restores %+v, stays %+v", mf.Restore, mf.Staying)
			}
			want := manifest.StaysNoPlace
			if name == "another type" { // today's module saves this file in its own way
				want = manifest.StaysSaveAgain
			}
			if staying[0].Reason != want {
				t.Errorf("reason %s, want %s", staying[0].Reason, want)
			}
		})
	}
}

// Saves of an earlier release have the whole folder of some apps, also with a login. Nothing
// of it comes, and only a file that a save of today would bring asks for a new one.
func TestAWholeFolderOfAnOlderSaveStays(t *testing.T) {
	catalog := inventedCatalog(t)
	computerOf(t, "linux")
	const whole = `%APPDATA%\Paint`
	for name, state := range map[string]struct {
		files  map[string]string
		source string
		want   string
	}{
		"a file at a declared place":     {files: map[string]string{"Paint/keys.ini": "k", "Paint/account.json": "invented"}, want: manifest.StaysSaveAgain},
		"in other letter case":           {files: map[string]string{"Paint/Brushes/round.brush": "r"}, want: manifest.StaysSaveAgain},
		"no declared file":               {files: map[string]string{"Paint/windows.ini": "w"}, want: manifest.StaysNoPlace},
		"only empty declared folders":    {files: map[string]string{"Paint/brushes/": "", "Paint/windows.ini": "w"}, want: manifest.StaysNoPlace},
		"a login, which stays out today": {files: map[string]string{"Paint/brushes/account.json": "invented"}, want: manifest.StaysNoPlace},
		"a file that is left out today":  {files: map[string]string{"Paint/brushes/old.bak": "b"}, want: manifest.StaysNoPlace},
		"a name that begins alike":       {files: map[string]string{"Paint/brushes2/round.brush": "r"}, want: manifest.StaysNoPlace},
		"a source outside of the save":   {files: map[string]string{"x": ""}, source: "../outside", want: manifest.StaysNoPlace},
		"a source of another module":     {files: map[string]string{"x": ""}, source: "./configs/viewer", want: manifest.StaysNoPlace},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			folder := filepath.Join(parent, "save")
			putHome(t, parent, map[string]string{"outside/keys.ini": "k", "save/configs/viewer/keys.ini": "k"})
			for file, content := range state.files {
				place := filepath.Join(folder, "configs/paint", file)
				if strings.HasSuffix(file, "/") {
					if err := os.MkdirAll(place, 0o700); err != nil {
						t.Fatal(err)
					}
					continue
				}
				putFile(t, place, content)
			}
			source := state.source
			if source == "" {
				source = "./configs/paint/Paint"
			}
			entry := crossingFile("apps.paint", source, whole)
			mf := taken(t, catalog, folder, entry)
			if staying := aboutEntries(mf.Staying, entry); len(mf.Restore) != 0 || len(staying) != 1 || staying[0].Reason != state.want {
				t.Errorf("restores %+v, stays %+v, want %s", mf.Restore, mf.Staying, state.want)
			}
		})
	}
}

// plan reads a save in its archive, so both have to give one answer.
func TestASaveInAnArchiveGivesTheSameAnswer(t *testing.T) {
	catalog := inventedCatalog(t)
	computerOf(t, "linux")
	folder := t.TempDir()
	putHome(t, folder, map[string]string{"configs/paint/keys.ini": "[View]\n", "configs/paint/Paint/brushes/round.brush": "r"})
	archive := zipFolder(t, folder)
	entries := []manifest.RestoreEntry{
		crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\keys.ini`),
		crossingFile("apps.paint", "./configs/paint/styles", `%APPDATA%\Paint\styles`),
		crossingFile("apps.paint", "./configs/paint/Paint", `%APPDATA%\Paint`),
	}
	mf := &manifest.Manifest{Version: 1, CaptureOS: "windows", Restore: entries}
	projectTransfer(mf, "linux")
	takeSaved(mf, catalog, "linux", newRestoreEntryOwners(catalog, archive, ""))
	unpacked := taken(t, catalog, folder, entries...)
	came, stayed := cameAndStayed(mf)
	wantCame, wantStayed := cameAndStayed(unpacked)
	if len(came) != 1 || !slices.Equal(came, wantCame) || len(stayed) != 1 || stayed["configs/paint/Paint"] != manifest.StaysSaveAgain || wantStayed["configs/paint/Paint"] != manifest.StaysSaveAgain {
		t.Errorf("archive: came %v, stayed %v; folder: came %v, stayed %v", came, stayed, wantCame, wantStayed)
	}
}

// A manifest v2 keeps a folder of its own for each lane, and a lane without an entry is an
// error, so only the lane of a module that brings a file goes on.
func TestALaneOfAnotherSystemComesWithItsFiles(t *testing.T) {
	catalog := inventedCatalog(t)
	computerOf(t, "linux")
	const lane = "legacy-0000000000000000000000000000000000000000000000000000000000000001"
	folder := t.TempDir()
	putHome(t, folder, map[string]string{"configs/paint-1/keys.ini": "[View]\n", "configs/paint/keys.ini": "[View]\n"})
	for name, state := range map[string]struct {
		root, source string
		shared       bool
		comes        bool
	}{
		"its folder":                {root: "configs/paint-1", source: "./configs/paint-1/keys.ini", comes: true},
		"beside its folder":         {root: "configs/paint-1", source: "./configs/paint/keys.ini"},
		"all folders of the save":   {root: "configs", source: "./configs/paint-1/keys.ini"},
		"a folder of another setup": {root: "configs/paint-1", source: "./configs/paint-1/keys.ini", shared: true},
	} {
		t.Run(name, func(t *testing.T) {
			entry := crossingFile("apps.paint", state.source, `%APPDATA%\Paint\keys.ini`)
			entry.LegacyCaptureID = lane
			mf := &manifest.Manifest{Version: 2, CaptureOS: "windows", Restore: []manifest.RestoreEntry{entry},
				LegacyConfigLanes: []manifest.LegacyConfigLane{{CaptureID: lane, ModuleID: "apps.paint", ModuleSchemaVersion: 1, PayloadRoot: state.root}},
				ConfigCaptures:    []manifest.ConfigCapture{{CaptureID: "cap-1", ModuleID: "apps.studio", PayloadRoot: "configs/studio"}}}
			if state.shared {
				mf.ConfigCaptures[0].PayloadRoot = state.root
			}
			projectTransfer(mf, "linux")
			takeSaved(mf, catalog, "linux", newRestoreEntryOwners(catalog, filepath.Join(folder, "manifest.jsonc"), ""))
			if state.comes != (len(mf.Restore) == 1) || len(mf.LegacyConfigLanes) != len(mf.Restore) {
				t.Fatalf("restores %+v, lanes %+v", mf.Restore, mf.LegacyConfigLanes)
			}
			if set := mf.Staying[len(mf.Staying)-1]; set.ModuleID != "apps.studio" || set.Reason != manifest.StaysNoPlace {
				t.Errorf("the config set: %+v", set)
			}
			if state.comes {
				if _, err := buildConfigRestoreInputs(configRestoreBuildRequest{Manifest: mf, ManifestPath: filepath.Join(folder, "manifest.jsonc")}); err != nil {
					t.Errorf("the run refuses the entry: %+v", err)
				}
			}
		})
	}
}

// Without the catalogue nothing was compared, which is no decision that a file has no place.
func TestWithoutACatalogueNothingIsCompared(t *testing.T) {
	computerOf(t, "linux")
	folder := t.TempDir()
	putHome(t, folder, map[string]string{"configs/paint/keys.ini": "[View]\n"})
	mf := taken(t, nil, folder, crossingFile("apps.paint", "./configs/paint/keys.ini", `%APPDATA%\Paint\keys.ini`))
	if len(mf.Restore) != 0 || len(mf.Staying) != 1 || mf.Staying[0].Reason != manifest.StaysNotCompared {
		t.Errorf("restores %+v, stays %+v", mf.Restore, mf.Staying)
	}
}
