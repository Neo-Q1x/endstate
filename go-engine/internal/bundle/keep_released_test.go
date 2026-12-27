// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/formertargets"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/registryfile"
)

// releasedCatalogues are the last nine releases whose modules differ from those of the release before.
var releasedCatalogues = []string{"2.33.0", "2.34.0", "2.35.0", "2.35.5", "2.35.7", "2.35.8", "2.36.0", "2.37.0", "2.39.0"}

const (
	exampleFile = "example.settings" // the file in each folder of a save here
	readToday   = "read today"
)

// releasedEntry is a restore entry of a save, and the text that only its file has.
type releasedEntry struct {
	manifest.RestoreEntry
	marker string
	inside string // the file below the target, when the entry brings a folder
}

func (e releasedEntry) module() string { return e.FromModule }

// place is how a warning names what the entry writes.
func (e releasedEntry) place() string {
	if e.Type == "registry-set" {
		return e.Key + `\` + e.ValueName
	}
	return e.Target
}

// An update of a save of an earlier release loses nothing without a word, and names nothing that it could
// have kept. What it leaves out, a restore of this engine would not bring back either, or it can hold a
// login, or a place of today has it inside.
func TestAnUpdateOfASaveOfAReleaseLosesNothingWithoutAWord(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := modules.GetCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := formertargets.ReadRecorded(repo)
	if err != nil {
		t.Fatal(err)
	}
	// This save has every target that any release had. It needs no tags, which a shallow clone lacks.
	everything := func(goos string) map[string][]modules.RestoreDef {
		saved := map[string][]modules.RestoreDef{}
		for id, targets := range recorded.Modules {
			for i, target := range targets {
				if !slices.Contains(target.On, goos) {
					continue
				}
				def := target.Restore()
				switch def.Type {
				case "delete-glob":
				case "registry-set":
					def.ValueType, def.Data = "dword", "1"
				default:
					name := path.Base(strings.ReplaceAll(strings.TrimRight(def.Target, `/\`), `\`, "/"))
					if def.Type == "registry-import" {
						name = "key.reg"
					}
					def.Source = fmt.Sprintf("./configs/%s/%d/%s", legacyModuleDirName(id), i, name) // two targets can end alike
				}
				saved[id] = append(saved[id], def)
			}
		}
		return saved
	}
	catalogues := map[string]func(goos string) map[string][]modules.RestoreDef{"every release": everything}
	seen := map[string]bool{}
	for _, release := range releasedCatalogues {
		if !slices.Contains(recorded.Releases, release) {
			t.Fatalf("%s is no release that the repository records", release)
		}
		archive, err := exec.Command("git", "-C", repo, "archive", "v"+release, "modules/apps").Output()
		if err != nil {
			t.Logf("this checkout does not have the tag v%s, so only its recorded targets are looked at", release)
			continue
		}
		released := releasedDefinitions(t, archive)
		if len(released) < 300 {
			t.Fatalf("v%s has %d modules", release, len(released))
		}
		news := map[string]map[string][]modules.RestoreDef{}
		for _, goos := range []string{modules.PlatformWindows, modules.PlatformLinux} {
			all := map[string][]modules.RestoreDef{}
			for _, m := range released {
				if m.EffectiveSchemaVersion() == 2 { // a config set is no flat setting
					continue
				}
				if restores, _ := m.PlatformEntries(goos); len(restores) > 0 {
					all[m.ID] = restores
				}
			}
			news[goos] = withoutSeen(t, seen, goos, all, catalog)
		}
		catalogues[release] = func(goos string) map[string][]modules.RestoreDef { return news[goos] }
	}

	for name, of := range catalogues {
		for _, goos := range []string{modules.PlatformWindows, modules.PlatformLinux} {
			saved := of(goos)
			today := modules.FilterCatalogForPlatform(catalog, goos)
			dir := t.TempDir()
			save, entries := releasedSave(t, filepath.Join(dir, "earlier"), saved)
			whole := name == "every release" || name == releasedCatalogues[0]
			if len(entries) == 0 {
				continue
			}
			if whole && goos == modules.PlatformWindows && len(entries) < 300 {
				t.Fatalf("%s: the save has %d entries", name, len(entries))
			}
			t.Run(strings.Join([]string{name, goos, "only what leaves"}, "/"), func(t *testing.T) { everyLaneHasItsFolder(t, goos, today, saved) })
			readers := todaysReaders(t, filepath.Join(dir, "computer"), today, saved, goos)
			if whole && goos == modules.PlatformWindows && len(readers) < 100 {
				t.Fatalf("%s: only %d modules of today are read", name, len(readers))
			}
			ids := slices.Sorted(maps.Keys(readers))
			part := func(remainder int) (read []*modules.Module) {
				for i, id := range ids {
					if i%2 == remainder {
						read = append(read, readers[id])
					}
				}
				return read
			}
			for _, run := range []struct {
				name     string
				read     []*modules.Module
				leaveOut bool
			}{
				{"an update that reads nothing", nil, true},
				{"an update that reads everything", slices.Concat(part(0), part(1)), true},
				{"an update that reads one half", part(0), true},
				{"an update that reads the other half", part(1), true},
				{"--only with one half", part(0), false},
				{"--only with the other half", part(1), false},
			} {
				t.Run(strings.Join([]string{name, goos, run.name}, "/"), func(t *testing.T) {
					request := testCaptureBundleRequest(t, t.TempDir(), run.read, nil)
					request.OS = goos
					request.Keep = &KeptSettings{Save: save, Catalog: today, LeaveOut: run.leaveOut}
					result, err := CreateCaptureBundle(request)
					if err != nil {
						t.Fatal(err)
					}
					checkUpdateOfRelease(t, goos, entries, today, run.read, run.leaveOut, result.Earlier, request.OutputPath)
					if !run.leaveOut {
						return
					}
					request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: today, LeaveOut: true}
					if result, err = CreateCaptureBundle(request); err != nil {
						t.Fatal(err)
					}
					for _, earlier := range result.Earlier {
						if len(earlier.Names)+len(earlier.Parts) > 0 && !earlier.Stays {
							t.Errorf("the second update still has something to say: %+v", earlier)
						}
					}
				})
			}
		}
	}
}

// withoutSeen gives the modules of a release that no release before it had in the same form, and with
// them each module that has a place of one of them today. The first release stays whole, so every form of
// a module goes through an update once.
func withoutSeen(t *testing.T, seen map[string]bool, goos string, all map[string][]modules.RestoreDef, today map[string]*modules.Module) map[string][]modules.RestoreDef {
	t.Helper()
	news := map[string][]modules.RestoreDef{}
	for id, restores := range all {
		form, err := json.Marshal(restores)
		if err != nil {
			t.Fatal(err)
		}
		if key := goos + "\n" + id + "\n" + string(form); !seen[key] {
			seen[key], news[id] = true, restores
		}
	}
	for _, id := range slices.Collect(maps.Keys(news)) {
		for owner, m := range today {
			if all[owner] != nil && slices.ContainsFunc(m.Former, func(one modules.FormerTarget) bool { return one.Module == id }) {
				news[owner] = all[owner]
			}
		}
	}
	return news
}

// placeTexts holds what placeText gave, because the test compares every entry with every other one.
var placeTexts = map[[6]string]string{}

// placeText is modules.TargetText of an entry.
func placeText(goos string, entry manifest.RestoreEntry) string {
	key := [6]string{goos, entry.Type, entry.Target, entry.Pattern, entry.Key, entry.ValueName}
	text, ok := placeTexts[key]
	if !ok {
		text = modules.TargetText(goos, definitionOf(entry))
		placeTexts[key] = text
	}
	return text
}

// checkUpdateOfRelease compares the entries of the earlier save with the new save and with the warnings.
func checkUpdateOfRelease(t *testing.T, goos string, entries []releasedEntry, today map[string]*modules.Module, readers []*modules.Module, leaveOut bool, warnings []EarlierSettings, output string) {
	t.Helper()
	setup, err := ExtractBundle(output)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(setup)
	defer os.RemoveAll(root)
	now, err := manifest.LoadManifest(setup)
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]bool{}
	for _, m := range readers {
		read[m.ID] = true
	}
	named, left := map[string]bool{}, map[string]bool{} // left without the word that it stays
	for _, warning := range warnings {
		for _, name := range slices.Concat(warning.Names, warning.Parts) {
			named[warning.ModuleID+"\n"+strings.ToLower(name)] = true
		}
		for _, name := range warning.Names {
			left[warning.ModuleID+"\n"+strings.ToLower(name)] = left[warning.ModuleID+"\n"+strings.ToLower(name)] || !warning.Stays
		}
	}
	bySource := map[string][]releasedEntry{} // two entries can bring one file, and the warning names one of them
	for _, entry := range entries {
		if entry.Source != "" {
			bySource[entry.module()+"\n"+entry.Source] = append(bySource[entry.module()+"\n"+entry.Source], entry)
		}
	}
	isIn := func(names map[string]bool, entry releasedEntry) bool {
		return slices.ContainsFunc(append(placeNames(entry.place(), []string{entry.inside}, 2), entry.place()), func(name string) bool {
			return names[entry.module()+"\n"+strings.ToLower(name)]
		})
	}
	isNamed := func(entry releasedEntry) bool {
		return isIn(named, entry) || slices.ContainsFunc(bySource[entry.module()+"\n"+entry.Source], func(other releasedEntry) bool { return isIn(named, other) })
	}

	for _, entry := range entries {
		if entry.Type == "delete-glob" {
			continue // it brings nothing
		}
		id := entry.module()
		owner, former := id, modules.FormerTarget{}
		for _, m := range today {
			for _, one := range m.Former {
				if one.Module == id && one.ConfigSet == "" && slices.Contains(one.On, goos) && modules.SameTargetText(goos, one.Restore(), definitionOf(entry.RestoreEntry)) {
					owner, former = m.ID, one
				}
			}
		}
		there, written := false, false // with its own content, and by whatever entry
		for _, other := range now.Restore {
			if holdsPlace(goos, other, entry.RestoreEntry) {
				written = true
			}
			if placeText(goos, other) == placeText(goos, entry.RestoreEntry) && (other.Type == "registry-set" && other.FromModule == id || hasMarker(t, root, other, entry.marker)) {
				there = true
			}
		}
		readAnew := read[owner] && slices.ContainsFunc(today[owner].Restore, func(def modules.RestoreDef) bool {
			return holdsPlace(goos, rewriteLegacyRestore(def, "x"), entry.RestoreEntry)
		})
		where := fmt.Sprintf("%s: %s %s", id, entry.Type, entry.place())
		switch {
		case there && isIn(left, entry):
			t.Errorf("%s is in the new save, and a warning says that it is not", where)
		case there:
		case !leaveOut && !read[id] && !read[owner]:
			t.Errorf("%s is gone, and --only did not name its module", where)
		case !written && !readAnew && !isNamed(entry):
			t.Errorf("%s is gone without a word", where)
		case !isIn(left, entry) || former.Module == "" || former.Reason != "":
		case !mayHoldLogin(today[owner], entry) && !slices.ContainsFunc(now.Restore, func(other manifest.RestoreEntry) bool {
			return holdsPlace(goos, other, entry.RestoreEntry) || holdsPlace(goos, entry.RestoreEntry, other) || claimsOf([]manifest.RestoreEntry{other}).claims(entry.RestoreEntry)
		}):
			t.Errorf("%s is gone, and a restore of this engine would bring it back", where)
		}
	}
}

func definitionOf(entry manifest.RestoreEntry) modules.RestoreDef {
	return modules.RestoreDef{Type: entry.Type, Target: entry.Target, Pattern: entry.Pattern, Key: entry.Key, ValueName: entry.ValueName}
}

// holdsPlace says that above writes the place of below, or a folder or a registry key with it inside.
func holdsPlace(goos string, above, below manifest.RestoreEntry) bool {
	if above.Type == "delete-glob" {
		return false
	}
	isRegistry := func(entry manifest.RestoreEntry) bool { return strings.HasPrefix(entry.Type, "registry-") }
	switch {
	case isRegistry(above) != isRegistry(below):
		return false
	case above.Type == "registry-import" && below.Type == "registry-set":
		return keyHolds(above.Target, below.Key)
	case above.Type == "registry-import":
		return keyHolds(above.Target, below.Target)
	case isRegistry(above):
		return placeText(goos, above) == placeText(goos, below)
	}
	text := func(entry manifest.RestoreEntry) string {
		_, rest, _ := strings.Cut(placeText(goos, entry), "\x00")
		place, _, _ := strings.Cut(rest, "\x00")
		return strings.TrimRight(place, "/") + "/"
	}
	return strings.HasPrefix(text(below), text(above))
}

// mayHoldLogin says that the module that has the place today holds it back.
func mayHoldLogin(owner *modules.Module, entry releasedEntry) bool {
	scope, _ := modules.ResolveRegistrySecretScope(owner)
	switch entry.Type {
	case "registry-set":
		return scope.ExcludesKey(entry.Key) || scope.ExcludesValue(entry.Key, entry.ValueName)
	case "registry-import":
		return scope.ExcludesKey(entry.Target)
	}
	return rulesOf(owner).withholds(inPlace(placeOf(entry.Target), entry.inside)) || InRepositoryDir(entry.inside)
}

// hasMarker says that entry of the new save brings a file with marker in it.
func hasMarker(t *testing.T, root string, entry manifest.RestoreEntry, marker string) (has bool) {
	t.Helper()
	if marker == "" || !isRelative(entry.Source) {
		return false
	}
	from := filepath.Join(root, filepath.FromSlash(PortableSource(entry.Source)))
	err := filepath.WalkDir(from, func(file string, item fs.DirEntry, err error) error {
		if err != nil || item.IsDir() {
			return err
		}
		data, err := os.ReadFile(file)
		has = has || bytes.Contains(data, []byte(marker))
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return has
}

// bringsFolder says that source stands for a folder: its name has no ending, or another source is in it.
func bringsFolder(source string, all []modules.RestoreDef) bool {
	return path.Ext(PortableSource(source)) == "" || slices.ContainsFunc(all, func(def modules.RestoreDef) bool {
		inside, ok := below(PortableSource(source), def.Source)
		return ok && inside != ""
	})
}

// releasedSave writes a save with invented settings for each of the modules.
func releasedSave(t *testing.T, dir string, saved map[string][]modules.RestoreDef) (file string, entries []releasedEntry) {
	t.Helper()
	save := manifest.Manifest{Version: 1, Name: "earlier", Apps: []manifest.App{}}
	for _, id := range slices.Sorted(maps.Keys(saved)) {
		save.ConfigModules = append(save.ConfigModules, id)
		markers := map[string]string{}
		defs := slices.Clone(saved[id])
		for i := range defs { // a save has the files of a module in one folder
			defs[i].Source = rewriteSourcePath(defs[i].Source, legacyModuleDirName(id))
		}
		for _, def := range defs {
			entry := releasedEntry{RestoreEntry: rewriteLegacyRestore(def, legacyModuleDirName(id))}
			entry.FromModule = id
			if entry.Source != "" && isRelative(entry.Source) {
				if def.Type != "registry-import" && bringsFolder(def.Source, defs) {
					entry.inside = exampleFile
				}
				if entry.marker = markers[entry.Source]; entry.marker == "" {
					entry.marker = fmt.Sprintf("%08x", 0x10000000+len(entries))
					markers[entry.Source] = entry.marker
					text := `{ "example": "` + entry.marker + `" }`
					if def.Type == "registry-import" {
						text = "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER" + strings.TrimPrefix(registryfile.CanonicalKey(def.Target), "HKCU") + "]\r\n\"Example of a setting\"=dword:" + entry.marker + "\r\n\r\n"
					}
					writeCaptureFile(t, filepath.Join(dir, filepath.FromSlash(PortableSource(entry.Source)), entry.inside), []byte(text))
				}
			}
			entries = append(entries, entry)
			save.Restore = append(save.Restore, entry.RestoreEntry)
		}
	}
	data, err := json.Marshal(save)
	if err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(dir, "save.jsonc")
	writeCaptureFile(t, file, data)
	return file, entries
}

// todaysReaders gives the modules of today that are in the save, each with a computer that has every file
// that a capture takes for it. Registry keys need Windows, so nothing is read of them here.
func todaysReaders(t *testing.T, dir string, today map[string]*modules.Module, saved map[string][]modules.RestoreDef, goos string) map[string]*modules.Module {
	t.Helper()
	folder := filepath.Join(dir, "folder")
	file := filepath.Join(folder, exampleFile)
	writeCaptureFile(t, file, []byte(readToday))
	readers := map[string]*modules.Module{}
	for id := range saved {
		m := today[id]
		if m == nil || m.EffectiveSchemaVersion() != 1 {
			continue
		}
		rules, reader := rulesOf(m), *m
		reader.Capture, reader.Verify = &modules.CaptureDef{}, nil
		for _, def := range m.Restore {
			if def.Source == "" || !isRelative(def.Source) || def.Type == "registry-import" {
				continue
			}
			from, dest, place := file, strings.TrimPrefix(PortableSource(def.Source), "payload/"), placeOf(def.Target)
			if bringsFolder(def.Source, m.Restore) {
				from, place = folder, inPlace(place, exampleFile)
			}
			if rules.takes(place) && !slices.ContainsFunc(reader.Capture.Files, func(one modules.CaptureFile) bool { return path.Base(one.Dest) == path.Base(dest) }) {
				reader.Capture.Files = append(reader.Capture.Files, modules.CaptureFile{Source: from, Dest: dest})
			}
		}
		if len(reader.Capture.Files) > 0 {
			readers[id] = &reader
		}
	}
	return readers
}

// releasedDefinitions reads the modules of a release. They need not pass the checks of today.
func releasedDefinitions(t *testing.T, archive []byte) (all []*modules.Module) {
	t.Helper()
	reader := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return all
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(header.Name, "/module.jsonc") {
			continue
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		var m modules.Module
		if err := json.Unmarshal(manifest.StripJsoncComments(data), &m); err != nil {
			t.Fatalf("%s: %v", header.Name, err)
		}
		all = append(all, &m)
	}
}
