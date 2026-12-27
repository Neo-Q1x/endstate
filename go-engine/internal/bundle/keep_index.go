// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"

	"github.com/Artexis10/endstate/go-engine/internal/configtarget"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/registryfile"
)

// The lists of an earlier save are compared here by lookups, so that the work grows with their size.

// FoldCase gives one text for all texts that strings.EqualFold takes for the same.
func FoldCase(text string) string {
	return strings.Map(func(char rune) rune {
		least := char
		for other := unicode.SimpleFold(char); other != char; other = unicode.SimpleFold(other) {
			least = min(least, other)
		}
		return least
	}, text)
}

// placeSet is a set of files and folders, or of registry keys, as a tree of their names. Nodes count from 1.
type placeSet struct {
	next  map[placeStep]int
	nodes []struct{ is, above bool } // is a place of the set, is above one
}

type placeStep struct {
	folder int
	name   string
}

// add gives the node of place.
func (s *placeSet) add(place, separator string) int {
	if s.next == nil {
		s.next, s.nodes = map[placeStep]int{}, make([]struct{ is, above bool }, 1)
	}
	at := 0
	for name := range strings.SplitSeq(place, separator) {
		s.nodes[at].above = true
		step := placeStep{at, name}
		if s.next[step] == 0 {
			s.nodes = append(s.nodes, struct{ is, above bool }{})
			s.next[step] = len(s.nodes) - 1
		}
		at = s.next[step]
	}
	s.nodes[at].is = true
	return at
}

// walk calls each for the nodes on the way to place, with the part of place that is left there. It gives
// the node of place, or 0.
func (s *placeSet) walk(place, separator string, each func(node int, left string)) int {
	at := 0
	for more := true; more; {
		var name string
		name, place, more = strings.Cut(place, separator)
		if at = s.next[placeStep{at, name}]; at == 0 {
			return 0
		}
		if each != nil {
			each(at, place)
		}
	}
	return at
}

// meets says whether a place of the set is place or above it, and whether one is place or below it.
func (s *placeSet) meets(place, separator string) (above, below bool) {
	end := s.walk(place, separator, func(node int, _ string) { above = above || s.nodes[node].is })
	return above, end > 0 && (s.nodes[end].is || s.nodes[end].above)
}

func (s *placeSet) meetsAny(place, separator string) bool {
	above, below := s.meets(place, separator)
	return above || below
}

// keyPlace is a registry key in the form in which places compare it.
func keyPlace(key string) string { return FoldCase(registryfile.CanonicalKey(key)) }

// claimedPlaces has what claimsTargetOf and overlapsKeyOf ask of a list of entries.
type claimedPlaces struct {
	files, keys placeSet
	values      map[string]bool
}

func claimsOf(entries ...[]manifest.RestoreEntry) *claimedPlaces {
	c := &claimedPlaces{values: map[string]bool{}}
	for _, list := range entries {
		for _, entry := range list {
			c.add(entry)
		}
	}
	return c
}

func claimOf(entry manifest.RestoreEntry) (configtarget.Claim, bool) {
	return legacyRestoreClaim(modules.RestoreDef{Type: entry.Type, Target: entry.Target, Key: entry.Key, ValueName: entry.ValueName})
}

func (c *claimedPlaces) add(entry manifest.RestoreEntry) {
	if entry.Type == "registry-import" {
		c.keys.add(keyPlace(entry.Target), `\`)
	} else if claim, ok := claimOf(entry); ok && claim.Kind == configtarget.Filesystem {
		c.files.add(strings.TrimSuffix(claim.Canonical, "/"), "/")
	} else if ok {
		c.values[claim.Canonical] = true
	}
}

// claims says that entry writes a target of one of the entries, or one above or below it.
func (c *claimedPlaces) claims(entry manifest.RestoreEntry) bool {
	claim, ok := claimOf(entry)
	if ok && claim.Kind == configtarget.Filesystem {
		return c.files.meetsAny(strings.TrimSuffix(claim.Canonical, "/"), "/")
	}
	return ok && c.values[claim.Canonical]
}

// overlapsKey says that entry and one of the entries import the same registry key, or one above the other.
func (c *claimedPlaces) overlapsKey(entry manifest.RestoreEntry) bool {
	return entry.Type == "registry-import" && c.keys.meetsAny(keyPlace(entry.Target), `\`)
}

func (c *claimedPlaces) overlaps(entry manifest.RestoreEntry) bool {
	return c.claims(entry) || c.overlapsKey(entry)
}

// writtenPlaces has what the checks of a save ask of a list of entries. The files are those in root.
type writtenPlaces struct {
	files        func() *broughtFiles
	imports, set placeSet
	values       map[registryPlace]bool
}

// broughtFiles has the targets with a source in the save, and what the save has inside of each.
type broughtFiles struct {
	targets placeSet
	inside  map[placeStep]bool
}

func writtenBy(entries []manifest.RestoreEntry, root string) *writtenPlaces {
	w := &writtenPlaces{values: map[registryPlace]bool{}, files: sync.OnceValue(func() *broughtFiles { return filesBroughtBy(entries, root) })}
	for _, entry := range entries {
		switch entry.Type {
		case "registry-import":
			w.imports.add(keyPlace(entry.Target), `\`)
		case "registry-set":
			w.set.add(keyPlace(entry.Key), `\`)
			w.values[valueAt(entry.Key, entry.ValueName)] = true
		}
	}
	return w
}

// nameInSave is a name of a file in a save as the file systems of this computer compare it.
func nameInSave(name string) string {
	if runtime.GOOS != "linux" {
		return strings.ToLower(name)
	}
	return name
}

func filesBroughtBy(entries []manifest.RestoreEntry, root string) *broughtFiles {
	b := &broughtFiles{inside: map[placeStep]bool{}}
	for _, entry := range entries {
		if !isRelative(entry.Source) || entry.Target == "" || entry.Type == "registry-import" || entry.Type == "delete-glob" {
			continue
		}
		source, err := savedPath(root, PortableSource(entry.Source))
		if err != nil {
			continue
		}
		if _, err := os.Lstat(source); err != nil {
			continue
		}
		target := b.targets.add(FoldCase(modules.TargetPlace(entry.Target)), "/")
		_ = filepath.WalkDir(source, func(file string, _ fs.DirEntry, err error) error {
			if err == nil && file != source {
				if inside, err := filepath.Rel(source, file); err == nil {
					b.inside[placeStep{target, nameInSave(filepath.ToSlash(inside))}] = true
				}
			}
			return nil
		})
	}
	return b
}

// brings says that one of the entries writes the place of a check from a file of the save.
func (w *writtenPlaces) brings(check modules.VerifyDef) bool {
	files, place := w.files(), modules.TargetPlace(check.Path)
	found, names := false, strings.Split(place, "/")
	depth := 0
	end := files.targets.walk(FoldCase(place), "/", func(node int, left string) {
		depth++
		if !found && left != "" && files.targets.nodes[node].is {
			inside := path.Clean(strings.Join(names[depth:], "/"))
			found = files.inside[placeStep{node, nameInSave(inside)}]
		}
	})
	return found || end > 0 && (files.targets.nodes[end].is || files.targets.nodes[end].above)
}

// bringsKey says that one of the entries writes the registry key or the value of check.
func (w *writtenPlaces) bringsKey(check manifest.VerifyEntry) bool {
	if !strings.HasPrefix(check.Type, "registry-") {
		return false
	}
	key := keyPlace(check.Path)
	if above, below := w.imports.meets(key, `\`); above || check.ValueName == "" && below {
		return true
	}
	_, below := w.set.meets(key, `\`)
	return check.ValueName == "" && below || w.values[valueAt(check.Path, check.ValueName)]
}

// registryPlace is a registry key, or a value of one, in the form in which keyPlace has it.
type registryPlace struct {
	key, name string
	value     bool
}

func valueAt(key, name string) registryPlace {
	return registryPlace{keyPlace(key), FoldCase(name), true}
}

func keyAt(key string) registryPlace { return registryPlace{key: keyPlace(key)} }

// savedRegistry is what entries write in the registry: single values, and keys with an exported file.
// Each entry has a number, and they come in the order of these.
type savedRegistry struct {
	values  map[registryPlace]int
	sets    placeSet // the keys of values
	imports placeSet
	exports []savedExport
	first   map[registryPlace]int // the answers so far
}

type savedExport struct {
	number int
	key    string // as keyPlace has it
	file   []byte
}

func (r *savedRegistry) addValue(number int, key, name string) {
	if r.values == nil {
		r.values = map[registryPlace]int{}
	}
	if _, there := r.values[valueAt(key, name)]; !there {
		r.values[valueAt(key, name)] = number
	}
	r.sets.add(keyPlace(key), `\`)
}

func (r *savedRegistry) addExport(number int, key string, file []byte) {
	r.imports.add(keyPlace(key), `\`)
	r.exports = append(r.exports, savedExport{number, keyPlace(key), file})
}

// hasImport says that an entry has an exported file for the registry key.
func (r *savedRegistry) hasImport(key string) bool {
	end := r.imports.walk(keyPlace(key), `\`, nil)
	return end > 0 && r.imports.nodes[end].is
}

// writer gives the number of the first entry that writes a place, or -1. A caller that has many places
// calls answer with all of them first, because each call of answer reads the exported files.
func (r *savedRegistry) writer(place registryPlace) int {
	if _, known := r.first[place]; !known {
		r.answer([]registryPlace{place})
	}
	return r.first[place]
}

// answer finds the first entry that writes each of places. An exported file writes a place when the place is
// the key of the entry or in it, and the file has the value, or the key or something below it.
func (r *savedRegistry) answer(places []registryPlace) {
	if r.first == nil {
		r.first = map[registryPlace]int{}
	}
	var asked placeSet
	node, names := make([]int, len(places)), map[placeStep]int{}
	for i, place := range places {
		node[i] = asked.add(place.key, `\`)
		if place.value {
			names[placeStep{node[i], place.name}] = -1
		}
	}
	keys := make([]int, len(asked.nodes))
	for i := range keys {
		keys[i] = -1
	}
	for _, export := range r.exports {
		if len(places) == 0 || !asked.meetsAny(export.key, `\`) {
			continue
		}
		depth, last, at, seen := strings.Count(export.key, `\`)+1, "", 0, false
		registryfile.EachWritten(export.file, func(key, name string, value bool) {
			if key != last || !seen {
				last, at, seen = key, 0, true
				written := keyPlace(key)
				if !strings.HasPrefix(written+`\`, export.key+`\`) {
					return
				}
				passed := 0
				at = asked.walk(written, `\`, func(node int, _ string) {
					if passed++; passed >= depth && keys[node] < 0 {
						keys[node] = export.number
					}
				})
			}
			if at > 0 && value {
				step := placeStep{at, FoldCase(name)}
				if first, asks := names[step]; asks && first < 0 {
					names[step] = export.number
				}
			}
		})
	}
	for i, place := range places {
		first := keys[node[i]]
		if place.value {
			first = names[placeStep{node[i], place.name}]
			if set, there := r.values[place]; there && (first < 0 || set < first) {
				first = set
			}
		}
		r.first[place] = first
	}
}

// nameList is a list of names in which each name comes once.
type nameList struct {
	read int // the names of the list that has knows
	has  map[string]bool
}

// holds says that names, which only grows between two calls, has name.
func (l *nameList) holds(names []string, name string) bool {
	if l.has == nil {
		l.has = map[string]bool{}
	}
	for ; l.read < len(names); l.read++ {
		l.has[names[l.read]] = true
	}
	return l.has[name]
}
