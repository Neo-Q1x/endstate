// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/configtarget"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// anyPlace gives a place of up to three names, which often is, holds or resembles another one.
func anyPlace(random *rand.Rand, root, separator string) string {
	for range random.IntN(4) {
		root += separator + []string{"a", "A", "ab", "b"}[random.IntN(4)]
	}
	return root
}

func anyEntry(random *rand.Rand) manifest.RestoreEntry {
	kind := []string{"copy", "merge-json", "delete-glob", "registry-import", "registry-set"}[random.IntN(5)]
	entry := manifest.RestoreEntry{Type: kind, FromModule: []string{"", "apps.a"}[random.IntN(2)]}
	key := anyPlace(random, []string{`HKCU\Software`, `HKEY_CURRENT_USER\software`}[random.IntN(2)], `\`)
	switch kind {
	case "registry-set":
		entry.Key, entry.ValueName = key, []string{"v", "V", "w"}[random.IntN(3)]
		return entry
	case "registry-import":
		entry.Target = key
	default:
		entry.Target = anyPlace(random, "~/.demo", "/")
	}
	entry.Source = []string{"./one", "./two", "./two/a", "./none"}[random.IntN(4)]
	return entry
}

func someEntries(random *rand.Rand) (entries []manifest.RestoreEntry) {
	for range random.IntN(5) {
		entries = append(entries, anyEntry(random))
	}
	return entries
}

func anyCheck(random *rand.Rand) manifest.VerifyEntry {
	switch kind := []string{"file-exists", "registry-key-exists", "registry-value-equals"}[random.IntN(3)]; kind {
	case "file-exists":
		return manifest.VerifyEntry{Type: kind, Path: anyPlace(random, "~/.demo", "/")}
	case "registry-key-exists":
		return manifest.VerifyEntry{Type: kind, Path: anyPlace(random, `HKCU\Software`, `\`)}
	default:
		return manifest.VerifyEntry{Type: kind, Path: anyPlace(random, `HKCU\Software`, `\`), ValueName: []string{"v", "w", "W"}[random.IntN(3)]}
	}
}

// Each lookup gives the answer that a comparison with one entry after the other gives.
func TestALookupInAListOfEntriesAnswersAsEachEntryDoes(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"one", "two/a/b", "two/ab"} {
		writeCaptureFile(t, filepath.Join(root, filepath.FromSlash(name)), []byte("saved"))
	}
	saved := func(source string) bool {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(PortableSource(source))))
		return err == nil
	}
	claims := func(entry, other manifest.RestoreEntry) bool {
		own, ok := claimOf(entry)
		its, does := claimOf(other)
		return ok && does && configtarget.ClaimsOverlap(own, its)
	}
	overlapsKey := func(entry, other manifest.RestoreEntry) bool {
		return entry.Type == "registry-import" && other.Type == "registry-import" && (keyHolds(entry.Target, other.Target) || keyHolds(other.Target, entry.Target))
	}
	bringsKey := func(entry manifest.RestoreEntry, check manifest.VerifyEntry) bool {
		all := check.ValueName == ""
		switch entry.Type {
		case "registry-import":
			return keyHolds(entry.Target, check.Path) || all && keyHolds(check.Path, entry.Target)
		case "registry-set":
			return all && keyHolds(check.Path, entry.Key) || keyPlace(entry.Key) == keyPlace(check.Path) && strings.EqualFold(entry.ValueName, check.ValueName)
		}
		return false
	}
	gives := func(entry manifest.RestoreEntry, check manifest.VerifyEntry) bool {
		switch {
		case entry.Type == "registry-set":
			return check.Type == "registry-value-equals" && keyPlace(entry.Key) == keyPlace(check.Path) && strings.EqualFold(entry.ValueName, check.ValueName)
		case entry.Type == "registry-import":
			return check.Type != "file-exists" && keyHolds(entry.Target, check.Path)
		case entry.Type == "delete-glob" || check.Type != "file-exists":
			return false
		}
		_, inside := rest(placeOf(entry.Target), placeOf(check.Path))
		return inside
	}
	random, yes := rand.New(rand.NewPCG(1, 2)), map[string]int{}
	for range 20_000 {
		entries, entry, check := someEntries(random), anyEntry(random), anyCheck(random)
		answer := func(name string, got bool, is func(manifest.RestoreEntry) bool) {
			if want := slices.ContainsFunc(entries, is); got != want {
				t.Fatalf("%s: %v, want %v\nentries %+v\nentry %+v\ncheck %+v", name, got, want, entries, entry, check)
			} else if want {
				yes[name]++
			}
		}
		list, written := claimsOf(entries), writtenBy(entries, root)
		answer("claims", list.claims(entry), func(e manifest.RestoreEntry) bool { return claims(entry, e) })
		answer("overlapsKey", list.overlapsKey(entry), func(e manifest.RestoreEntry) bool { return overlapsKey(entry, e) })
		answer("gaveWay", gaveWay(entries)(check), func(e manifest.RestoreEntry) bool { return gives(e, check) })
		if check.Type != "file-exists" {
			answer("bringsKey", written.bringsKey(check), func(e manifest.RestoreEntry) bool { return bringsKey(e, check) })
			continue
		}
		place := modules.VerifyDef{Type: check.Type, Path: check.Path}
		answer("brings", written.brings(place), func(e manifest.RestoreEntry) bool {
			one := modules.Module{Restore: []modules.RestoreDef{{Type: e.Type, Source: e.Source, Target: e.Target}}}
			return isRelative(e.Source) && one.Brings(place, saved)
		})
	}
	for _, name := range []string{"claims", "overlapsKey", "gaveWay", "bringsKey", "brings"} {
		if yes[name] < 100 {
			t.Errorf("%s was true %d times only", name, yes[name])
		}
	}
}

// The first entry that writes a registry key or value is found by one read of each exported file.
func TestTheFirstEntryThatWritesARegistryPlace(t *testing.T) {
	export := func(key string) []byte {
		return []byte("Windows Registry Editor Version 5.00\r\n\r\n[" + strings.Replace(key, "HKCU", "HKEY_CURRENT_USER", 1) + "]\r\n\"Word\"=\"x\"\r\n\"Gone\"=-\r\n\r\n")
	}
	const key = `HKCU\Software\Demo`
	var written savedRegistry
	written.addExport(1, key+`\App`, export(key+`\App\In`))
	written.addValue(2, key, "Single")
	written.addExport(3, key, export(key+`\App\In`))
	written.addValue(4, key+`\App\In`, "Word")
	written.addExport(5, key+`\Other`, export(key+`\App\Far`)) // it writes nothing in the key of its entry
	for place, want := range map[registryPlace]int{
		keyAt(key + `\App\In`): 1, keyAt(`HKEY_CURRENT_USER\software\demo\APP`): 1, keyAt(key): 3, keyAt(`HKCU\Software`): -1,
		keyAt(key + `\App\In\Deep`): -1, keyAt(key + `\App\Far`): -1, keyAt(key + `\Other`): -1,
		valueAt(key+`\App\In`, "WORD"): 1, valueAt(key+`\App\In`, "Gone"): -1, valueAt(key, "single"): 2, valueAt(key, "Word"): -1,
	} {
		if got := written.writer(place); got != want {
			t.Errorf("%+v is written by %d, want %d", place, got, want)
		}
	}
	if !written.hasImport(strings.ToUpper(key)) || written.hasImport(key+`\App\In`) {
		t.Error("the keys of the entries are wrong")
	}
}

// Two names of a payload are refused in the same way as by a comparison of each name with each earlier one.
func TestNamesOfAPayloadThatMeet(t *testing.T) {
	each := func(paths []string) string {
		for index, current := range paths {
			now := strings.ToLower(current)
			for _, existing := range paths[:index] {
				was := strings.ToLower(existing)
				if now == was || strings.HasPrefix(now, was+"/") || strings.HasPrefix(was, now+"/") {
					return fmt.Sprint(integrityError(IntegrityPayloadDuplicate, current, "duplicates or overlaps payload path %q", existing))
				}
			}
		}
		return ""
	}
	random, refused, taken := rand.New(rand.NewPCG(3, 4)), 0, 0
	for range 20_000 {
		var paths []string
		for range 1 + random.IntN(6) {
			paths = append(paths, anyPlace(random, []string{"x", "X", "É", "é", "y", "z", "xa"}[random.IntN(7)], "/"))
		}
		got := ""
		if err := validatePortablePayloadPathSet(paths); err != nil {
			got = err.Error()
			refused++
		} else {
			taken++
		}
		if want := each(paths); got != want {
			t.Fatalf("%q: %q, want %q", paths, got, want)
		}
	}
	if refused < 1000 || taken < 1000 {
		t.Errorf("%d lists refused and %d taken", refused, taken)
	}
}

// The names that a person's own entries still have leave the list one target after the other.
func TestNamesThatAnEntryOfThePersonStillHas(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	for range 5_000 {
		k := &keptSettings{ownFiles: map[string]int{}}
		var files []formerFile
		var names []string
		for range random.IntN(6) {
			file := formerFile{target: anyPlace(random, "/demo", "/"), inside: []string{"", "a", "ab"}[random.IntN(3)], of: 1 + random.IntN(3)}
			files = append(files, file)
			names = append(names, anyPlace(random, "/demo", "/"))
			if random.IntN(2) == 0 {
				k.ownFiles[targetKey(filepath.Join(file.target, file.inside))] = len(k.ownFiles)
			}
		}
		all, gone, of := map[string][]string{}, map[string][]string{}, map[string]int{}
		var targets []string
		for _, file := range files {
			if all[file.target] == nil {
				targets = append(targets, file.target)
			}
			all[file.target], of[file.target] = append(all[file.target], file.inside), max(of[file.target], file.of)
			if k.ownAt(file) < 0 {
				gone[file.target] = append(gone[file.target], file.inside)
			}
		}
		want := slices.Clone(names)
		slices.Sort(targets)
		for _, target := range targets {
			if len(gone[target]) != len(all[target]) {
				were := append(placeNames(target, all[target], of[target]), target)
				want = slices.DeleteFunc(want, func(name string) bool { return slices.Contains(were, name) })
				want = append(want, placeNames(target, gone[target], of[target])...)
			}
		}
		if got := k.withoutOwn(names, files, map[int]bool{}); !slices.Equal(got, want) {
			t.Fatalf("%+v of %q leave %q, want %q", files, names, got, want)
		}
	}
}

// What left of a registry key is still in the save when the person's own entries have each part of it.
func TestWhatLeftOfARegistryKeyIsInOwnEntries(t *testing.T) {
	file := func(keys string) []byte {
		return []byte("Windows Registry Editor Version 5.00\r\n\r\n" + keys + "\r\n")
	}
	const key, in = `HKEY_CURRENT_USER\Software\Example`, "[HKEY_CURRENT_USER\\Software\\Example\\In]\r\n"
	const one, two = "\"One\"=\"1\"\r\n", "\"Two\"=\"2\"\r\n"
	most := maxGone
	t.Cleanup(func() { maxGone = most })
	for name, test := range map[string]struct {
		own         []string
		whole, kept string
		most        int
		want        []int
	}{
		"both values, one with other data": {[]string{in + "\"one\"=\"9\"\r\n\"TWO\"=\"2\"\r\n"}, in + one + two, "", most, []int{0}},
		"one of two values":                {[]string{in + one}, in + one + two, "", most, nil},
		"one value in each entry":          {[]string{in + one, in + two}, in + one + two, "", most, []int{0, 1}},
		"the one that leaves":              {[]string{in + one}, in + one + two, in + two, most, []int{0}},
		"the one that stays":               {[]string{in + two}, in + one + two, in + two, most, nil},
		"only the key":                     {[]string{in}, in + one, "", most, nil},
		"a key without values":             {[]string{in + one}, in, "", most, []int{0}},
		"a key around it":                  {[]string{in + one}, "[" + key + "]\r\n", "", most, []int{0}},
		"a value that it removes":          {[]string{in + "\"One\"=-\r\n"}, in + one, "", most, nil},
		"nothing left":                     {[]string{in + one}, in + one, in + one, most, nil},
		"too much to ask for each":         {[]string{in + one + two}, in + one + two, "", 2, nil},
	} {
		maxGone = test.most
		k := &keptSettings{}
		for i, own := range test.own {
			k.ownRegistry.addExport(i, key, file(own))
		}
		left := formerFile{kind: "registry-import", target: key, gone: k.whatLeft(file(test.whole), file(test.kept))}
		if got := k.ownAll(left); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
	k := &keptSettings{}
	k.ownRegistry.addExport(0, key, file(in+one))
	if k.ownAt(formerFile{kind: "registry-import", target: key, gone: k.whatLeft([]byte("no registry file"), nil)}) >= 0 {
		t.Error("nobody can say what left")
	}
}
