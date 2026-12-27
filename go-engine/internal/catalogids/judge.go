// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package catalogids

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// State is what the lists say about one ID.
type State string

const (
	Exists     State = "exists"
	Look       State = "look at this" // it exists, and something about it does not fit
	Ended      State = "end of life"  // it exists, and the list says that it ends or has another name now
	Gone       State = "gone"
	Kept       State = "kept" // gone, and the catalog keeps it on purpose
	NotChecked State = "not checked"
)

// Found is what a list has for one ID.
type Found struct {
	ID         string    `json:"id"` // as the list writes it
	Names      []string  `json:"names,omitempty"`
	Programs   []string  `json:"programs,omitempty"` // the files that it starts
	Maker      string    `json:"maker,omitempty"`
	Pages      []string  `json:"pages,omitempty"` // of the program and its source
	Version    string    `json:"version,omitempty"`
	Newest     string    `json:"newest,omitempty"`     // the version at the source of the maker, for a package that anybody can have made
	Ended      string    `json:"ended,omitempty"`      // why the list ends it
	Packed     time.Time `json:"packed,omitzero"`      // when the package was made
	Installers []string  `json:"installers,omitempty"` // the addresses that the package loads from
	DeadLinks  []string  `json:"deadLinks,omitempty"`  // those of Installers that have nothing any more
	ByThird    bool      `json:"byThird,omitempty"`    // anybody can have made the package
}

// Row is the answer for one ID.
type Row struct {
	List  string   `json:"list"`
	ID    string   `json:"id"`
	Where []string `json:"where"`
	State State    `json:"state"`
	Notes []string `json:"notes,omitempty"`
	Found *Found   `json:"found,omitempty"`
}

// keptJSON has the IDs that are gone from their list and that the catalog keeps, each with the reason.
//
//go:embed kept.json
var keptJSON []byte

// KeptIDs reads the written list, by list and ID.
func KeptIDs() (map[string]map[string]string, error) {
	var kept map[string]map[string]string
	if err := json.Unmarshal(keptJSON, &kept); err != nil {
		return nil, fmt.Errorf("kept.json: %w", err)
	}
	return kept, nil
}

// Answer is one list as it was read. A list that could not be read has only Err.
type Answer struct {
	Found map[string]*Found // by the ID of the catalog, and an ID that the list does not have is not in it
	Err   error
	Errs  map[string]error // by the ID of the catalog: the list gave no answer for it
}

// Judge gives one row for each entry. A list without an answer makes its entries "not checked".
func Judge(entries []Entry, answers map[string]Answer, kept map[string]map[string]string, now time.Time) []Row {
	sameUse := map[string][]*Found{} // by place: what the lists have for the program
	for _, entry := range entries {
		if found := answers[entry.List].Found[entry.ID]; found != nil {
			for _, use := range entry.Uses {
				if use.Name != "" {
					sameUse[use.Where] = append(sameUse[use.Where], found)
				}
			}
		}
	}
	rows := make([]Row, 0, len(entries))
	for _, entry := range entries {
		row := Row{List: entry.List, ID: entry.ID, State: Exists}
		for _, use := range entry.Uses {
			row.Where = append(row.Where, use.Where)
		}
		reason, isKept := kept[entry.List][entry.ID]
		answer, read := answers[entry.List]
		switch {
		case !read:
			answer.Err = fmt.Errorf("the list was not read")
		case answer.Err == nil:
			answer.Err = answer.Errs[entry.ID]
		}
		found := answer.Found[entry.ID]
		look := func(format string, args ...any) {
			row.Notes = append(row.Notes, fmt.Sprintf(format, args...))
			if row.State == Exists {
				row.State = Look
			}
		}
		switch {
		case answer.Err != nil:
			row.State, row.Notes = NotChecked, []string{answer.Err.Error()}
		case found == nil && isKept:
			row.State, row.Notes = Kept, []string{reason}
		case found == nil:
			row.State = Gone
		default:
			row.Found = found
			if found.Ended != "" {
				row.State, row.Notes = Ended, []string{found.Ended}
			}
			if isKept {
				look("the list has it again, so it does not have to be in kept.json")
			}
			if entry.List != Chocolatey && found.ID != entry.ID { // the IDs of Chocolatey have no letter case
				look("the list writes it %s", found.ID)
			}
			for _, use := range entry.Uses {
				if use.Name != "" && !sameName(use, found) {
					look("%s has the name %q, and the list has %s", use.Where, use.Name, described(found))
				}
			}
			if found.ByThird {
				var others []*Found
				for _, use := range entry.Uses {
					for _, other := range sameUse[use.Where] {
						if other != found {
							others = append(others, other)
						}
					}
				}
				for _, note := range packageNotes(found, others, now) {
					if note.look {
						look("%s", note.text)
					} else {
						row.Notes = append(row.Notes, note.text)
					}
				}
			}
		}
		for i, note := range row.Notes { // a list can have a line break in any text
			row.Notes[i] = strings.Join(strings.Fields(note), " ")
		}
		rows = append(rows, row)
	}
	return rows
}

func described(found *Found) string {
	text := "no name"
	if len(found.Names) > 0 {
		text = strconv.Quote(found.Names[0])
	}
	if found.Maker != "" {
		text += " by " + strconv.Quote(found.Maker)
	}
	return text
}

type packageNote struct {
	text string
	look bool
}

const year = 365 * 24 * time.Hour

// packageNotes says how old a package is that anybody can have made, and where its files come from.
// others are the same program in other lists: they do not depend on who made the package.
func packageNotes(found *Found, others []*Found, now time.Time) []packageNote {
	var notes []packageNote
	newest, sites := found.Newest, map[string]bool{}
	for _, other := range others {
		if other.Version != "" && (newest == "" || compareVersions(other.Version, newest) > 0) {
			newest = other.Version
		}
		for _, page := range other.Pages {
			sites[site(page)] = true
		}
	}
	delete(sites, "")
	known := "the other lists"
	if len(sites) == 0 {
		known = "its own page"
		for _, page := range found.Pages {
			sites[site(page)] = true
		}
		delete(sites, "")
	}

	age := "on an unknown day"
	if !found.Packed.IsZero() {
		age = found.Packed.Format(time.DateOnly)
	}
	if newest == "" {
		notes = append(notes, packageNote{
			text: fmt.Sprintf("has %s, packed %s; no list here has the version of the maker", found.Version, age),
			look: found.Packed.IsZero() || now.Sub(found.Packed) > year,
		})
	} else {
		notes = append(notes, packageNote{
			text: fmt.Sprintf("has %s, packed %s; the newest known version is %s", found.Version, age, newest),
			look: compareVersions(firstTwo(found.Version), firstTwo(newest)) < 0 ||
				compareVersions(found.Version, newest) < 0 && (found.Packed.IsZero() || now.Sub(found.Packed) > year),
		})
	}
	outside := map[string]bool{}
	for _, address := range found.Installers {
		from := site(address)
		if from == "" {
			from = address
		}
		if !sites[from] && !outside[from] {
			outside[from] = true
			notes = append(notes, packageNote{text: fmt.Sprintf("loads from %s, which is not a site of the maker by %s", from, known), look: true})
		}
	}
	for _, address := range found.DeadLinks {
		notes = append(notes, packageNote{text: "cannot be installed: there is nothing at " + address, look: true})
	}
	return notes
}

var digits = regexp.MustCompile(`\d+`)

func versionNumbers(version string) []string { return digits.FindAllString(version, -1) }

func firstTwo(version string) string {
	numbers := versionNumbers(version)
	return strings.Join(numbers[:min(2, len(numbers))], ".")
}

// compareVersions compares the numbers of two versions. A number that one of them does not have is 0.
func compareVersions(a, b string) int {
	x, y := versionNumbers(a), versionNumbers(b)
	for i := range max(len(x), len(y)) {
		m, n := "", ""
		if i < len(x) {
			m = strings.TrimLeft(x[i], "0")
		}
		if i < len(y) {
			n = strings.TrimLeft(y[i], "0")
		}
		if len(m) != len(n) {
			return len(m) - len(n)
		}
		if c := strings.Compare(m, n); c != 0 {
			return c
		}
	}
	return 0
}

// sameName reports whether the name in the catalog and one name of the list are the same program:
// they are equal without the maker, or the list has a name that the module looks for on Windows.
func sameName(use Use, found *Found) bool {
	for _, program := range found.Programs {
		if slices.ContainsFunc(use.Programs, func(ours string) bool { return strings.EqualFold(ours, program) }) {
			return true
		}
	}
	ours := plainNames(use.Name, found)
	for _, name := range found.Names {
		before, _, _ := strings.Cut(name, " - ") // "Example - The example program"
		for _, theirs := range append(plainNames(name, found), plainName(before)) {
			if slices.Contains(ours, theirs) {
				return true
			}
		}
		for _, pattern := range use.Patterns {
			// A pattern can be as short as "^Example", which also fits "Example Player".
			if compiled, err := regexp.Compile("(?i)" + pattern); err == nil {
				if at := compiled.FindStringIndex(name); at != nil && plainName(name[at[1]:]) == "" {
					return true
				}
			}
		}
	}
	return false
}

var (
	inBrackets = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	version    = regexp.MustCompile(`\bv?\d+(\.\d+)+\S*`)
	noise      = regexp.MustCompile(`(?i)\b(x64|x86|64-?bit|32-?bit|for windows|for desktop|desktop|app|setup|installer|version|edition|client|the|inc|ltd|llc|gmbh|corporation|corp|software)\b`)
)

func plainName(name string) string {
	name = inBrackets.ReplaceAllString(name, " ")
	name = version.ReplaceAllString(name, " ")
	name = noise.ReplaceAllString(name, " ")
	return letters(name)
}

func letters(text string) string {
	text = strings.NewReplacer("+", "plus", "#", "sharp").Replace(strings.ToLower(text))
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, text)
}

// plainNames has the name with and without the maker in front of it. A list can have the maker only in the
// address of the program.
func plainNames(name string, found *Found) []string {
	plain := plainName(name)
	if plain == "" {
		plain = letters(name)
	}
	names := []string{plain}
	fronts := append(strings.Fields(found.Maker), found.Maker)
	for _, page := range found.Pages {
		fronts = append(fronts, strings.FieldsFunc(site(page), func(r rune) bool { return r == '.' || r == '/' })...)
	}
	for _, front := range fronts {
		if front = plainName(front); front == "" {
			continue
		}
		if rest, cut := strings.CutPrefix(plain, front); cut && len(rest) > 2 {
			names = append(names, rest)
		}
	}
	return names
}
