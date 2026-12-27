// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var plainHeader = regexp.MustCompile(`^\[[^\[\]]*\](\s*[;#].*)?$|^\[.*\]$`)

const plainLetters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// plainLine is a line of a file with its section, read without the code under test.
type plainLine struct {
	section, text string
	mayGo         bool // it is a line of the old value of a saved key
}

// plainNames is the sentence of the contract: a name stands before the first "=", and before the
// first ":" when no "=" with a name is before it, with or without a space. Only a drive letter as
// in C:\dir and the scheme of an address as in https:// are no names. It takes a note, an option,
// an address, a command and a quotation like any other line.
func plainNames(text string) (names []string) {
	colon := false
	for i, sign := range text {
		before, after := text[:i], text[min(i+1, len(text)):]
		switch {
		case i == 0 || sign == '=' && text[0] == '=': // the first sign has no name before it
		case sign == '=':
			return append(names, strings.TrimSpace(before))
		case sign == ':' && !colon:
			colon = true
			drive := i == 1 && strings.Contains(plainLetters, before) && strings.HasPrefix(after, `\`)
			scheme := strings.HasPrefix(after, "//") && strings.Trim(before, plainLetters+"0123456789+.-_") == "" && strings.Contains(plainLetters, before[:1])
			if !drive && !scheme {
				names = append(names, strings.TrimSpace(before))
			}
		}
	}
	return names
}

// plainApps are four apps that see different settings in one line. Each cuts a line at its own sign and
// gives the name before it, or "" when it sees no setting there.
var plainApps = []func(text string) string{
	func(text string) string { // "=" alone
		name, _, found := strings.Cut(text, "=")
		return plainName(name, found)
	},
	func(text string) string { // ":" alone, with or without a space
		at := slices.Index(plainColons(text), true)
		return plainName(text[:max(at, 0)], at > 0)
	},
	func(text string) string { // ": " alone
		for at, colon := range plainColons(text) {
			if colon && strings.TrimLeft(text[at+1:], " \t") != text[at+1:] || colon && at == len(text)-1 {
				return plainName(text[:at], true)
			}
		}
		return ""
	},
	func(text string) string { // the last ":", when none has a space
		colons := plainColons(text)
		slices.Reverse(colons)
		at := len(colons) - 1 - slices.Index(colons, true)
		return plainName(text[:min(at, len(text))], at < len(text) && !strings.Contains(text[:at]+":", ": "))
	},
}

func plainName(name string, found bool) string {
	if !found {
		return ""
	}
	return strings.TrimSpace(name)
}

// plainColons says for each byte of a line whether it is a ":" that can end a name. A ":" behind "="
// is a part of the value. A drive letter as in C:\dir, and the scheme and the port of an address as in
// https://host:80/dir, count only as what they are.
func plainColons(text string) []bool {
	colons := make([]bool, len(text))
	skip := 1 // the first sign has no name before it
	if len(text) > 2 && strings.Contains(plainLetters, text[:1]) && text[1:3] == `:\` {
		skip = 3
	}
	if scheme, rest, address := strings.Cut(text, "://"); address && scheme != "" && strings.Trim(scheme, plainLetters+"0123456789+.-_") == "" && strings.Contains(plainLetters, scheme[:1]) {
		skip = len(scheme) + 3
		place, _, _ := strings.Cut(rest, "/")
		if name, number, found := strings.Cut(place, ":"); found && !strings.ContainsAny(name, " \t") && number != "" && strings.Trim(number, "0123456789") == "" {
			skip += len(place)
		}
	}
	for at := skip; at < len(text) && text[at] != '='; at++ {
		colons[at] = text[at] == ':'
	}
	return colons
}

// plainKeys gives the names of a line that is no part of the value of another one. There ":"
// separates only with a space after it, and an address after it is the whole value.
func plainKeys(text string) []string {
	names := plainNames(text)
	name, value, colon := strings.Cut(text, ":")
	if !colon || len(names) == 0 || names[0] != strings.TrimSpace(name) {
		return names
	}
	if value != "" && !strings.ContainsAny(value[:1], " \t") {
		return names[1:]
	}
	if scheme, _, address := strings.Cut(value, "://"); address && !strings.ContainsAny(strings.TrimSpace(scheme), " =") {
		return names[:1]
	}
	return names
}

// plainEmpty reports that a line is a key without a value beside it, so the lines that are
// further in are its value.
func plainEmpty(text string) bool {
	name := strings.TrimSpace(strings.TrimRight(text, "=:"))
	return len(name) < len(text) && name != "" && (strings.HasSuffix(text, "=") || strings.Trim(name, plainLetters) == "")
}

// plainLines reads a file line by line and knows only sections, names and how far in a line is. A
// section never may go. A key may go when saved has it in the same section. A line further in
// below one that may go may go too, but each name in it, also in a note, must be in saved: as a
// key of the section, or below a key of the same name. saved is nil for the saved file.
func plainLines(file string, saved map[string]bool) (read []plainLine, settings map[string]bool) {
	type open struct {
		indent       int
		mayGo, empty bool
		names        []string
	}
	settings = map[string]bool{}
	var above []open // the lines that this one is further in than
	section, waiting := "", 0
	// knownKeys notes the names of a key of the section, and reports that saved has all of them.
	knownKeys := func(text string, names []string) bool {
		all := true
		for _, name := range names {
			all = all && saved[section+"\n"+name]
			settings[section+"\n"+name] = true
		}
		for app, sees := range plainApps {
			settings[fmt.Sprint(section, "\n\n", app, sees(text))] = true
		}
		return all
	}
	// knownPart notes what each app sees in a line of a value, and reports that each one sees the same
	// name in saved: in a key of the section, or below a key of the same name.
	knownPart := func(text string) bool {
		all := true
		for app, sees := range plainApps {
			name := sees(text)
			if name == "" {
				continue
			}
			found := saved[fmt.Sprint(section, "\n\n", app, name)]
			for _, line := range above {
				for _, over := range line.names {
					part := fmt.Sprint(section, "\n", over, "\n", app, name)
					found = found || line.mayGo && saved[part]
					settings[part] = true
				}
			}
			all = all && found
		}
		return all
	}
	for _, raw := range strings.SplitAfter(file, "\n") { // with an empty line after the last line end
		text := strings.TrimSpace(raw)
		if plainHeader.MatchString(text) {
			section, _, _ = strings.Cut(text, ";")
			section = strings.TrimSpace(section)
			if section == "[]" {
				section = ""
			}
			read, above, waiting = append(read, plainLine{section, raw, false}), nil, 0
			continue
		}
		if text == "" || text[0] == ';' || text[0] == '#' {
			read = append(read, plainLine{section, raw, false})
			if waiting++; len(above) > 0 && !knownPart(text) {
				waiting = 0 // a setting in a note stays, and so do the notes above it
			}
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		for len(above) > 0 && above[len(above)-1].indent >= indent {
			above = above[:len(above)-1]
		}
		below := len(above) > 0 && above[len(above)-1].mayGo
		keys, names := plainKeys(text), plainNames(text)
		// Below a key without a value beside it, each line is a part of the value and no key.
		inValue := slices.ContainsFunc(above, func(line open) bool { return line.empty })
		asKey := !inValue && len(keys) > 0 && knownKeys(text, keys)
		asPart := knownPart(text)
		mayGo := asKey || below && asPart
		if below && mayGo { // a note goes only from between the lines of a value
			for i := range waiting {
				read[len(read)-1-i].mayGo = true
			}
		}
		read, waiting = append(read, plainLine{section, raw, mayGo}), 0
		above = append(above, open{indent, mayGo, plainEmpty(text), names})
	}
	return read, settings
}

// plainLost gives the first line of own that is gone from its section or its place in the order of
// merged, and that may not go.
func plainLost(own, saved, merged string) (line string, lost bool) {
	_, settings := plainLines(saved, nil)
	before, _ := plainLines(own, settings)
	after, _ := plainLines(merged, nil)
	same := func(at int, line plainLine, last bool) bool {
		one, other := after[at].text, line.text
		if last || at == len(after)-1 { // the end of the last line is the one of the file
			one, other = strings.TrimRight(one, "\r\n"), strings.TrimRight(other, "\r\n")
		}
		return one == other && after[at].section == line.section
	}
	at := 0
	for i, line := range before {
		if line.mayGo || line.text == "" {
			continue
		}
		for at < len(after) && !same(at, line, i == len(before)-1) {
			at++
		}
		if at == len(after) {
			return line.text, true
		}
		at++
	}
	return "", false
}

// iniPair makes a random file of a person and a random saved one. marks says that half of the lines
// have quotation marks or stand between them.
func iniPair(random *rand.Rand, marks bool) (own, saved string) {
	pick := func(from ...string) string { return from[random.IntN(len(from))] }
	file := func(length int, colons bool) string {
		var text strings.Builder
		for range 1 + random.IntN(length) {
			text.WriteString(pick("", "", "", " ", "  ", "\t"))
			switch kind := random.IntN(16); {
			case marks && random.IntN(2) == 0:
				text.WriteString(pick(`"one`, `"`, `"two" "`, `a"1="x`, `k="`, `k="24`, `two"`, `size=27"`, `x=1`, "[b]", `"[b]"`, `k: "a`, `k="b`, `k="a" "`, `k=5"`))
			case kind < 2:
				text.WriteString(pick("[a]", "[b]", "[ a ]", "[ Colors ]", "[a] ; one", "[]", "[a][b]"))
			case kind < 4:
				text.WriteString(pick("[x]=1", "[x]=2", "[y] = 1", "[a", "a]", "a[1]=x", "[ x ]=1", "[[x]]=1", `["x=1"]`, "=1"))
			case kind < 5:
				text.WriteString(pick("[ -f a ]", `[ "$b" = c ]`, "[[ -f d ]]", `[ "a" = b ]`, "[ a = b ]", "[ -f a ] && x=1", "[ ! -d a ]"))
			case kind < 7:
				text.WriteString(pick(`k="`, `k="a`, `j="a`, `b"`, `"`, `j=2"`, `k="x=1"`, `k="a\"`, `# "`, `f("b")`))
			case kind < 8:
				text.WriteString(pick("red:1", "red:2", "x:1", `"red":1`, ";red:1", "#x:2", "red: 1", "k:1", "colors:", "red=3", "12:30", "a:/b", "https://one.example", `d:\two`, "x:1=2",
					`D:\one: 2`, "https://one.example: on", "https://one.example:80/b", "k:x: 1", "k:x: 2", "k:z: 1", "k:x:1", "k:z:1", "k:x:1=2", `; C:\one: 1`, `; D:\two: 2`, "k:x:z: 1"))
			case kind < 9:
				text.WriteString(pick("word", "two words", "--one=1", "-x", "https://one.example/?x=1", `C:\one`, `word \`))
			case kind < 10:
				text.WriteString(pick("k=<<<T\n [a]\nj=1\nT", "T", `k=a \`, `k=C:\one\`))
			case kind < 11:
				text.WriteString(pick("; one", "# two", "; j=1", "# x: 1", "", ""))
			case kind < 12 && colons:
				text.WriteString(pick("k: 3", "j:", "k: j=1", "one two: 3", "z: https://one.example/?x=1"))
			default:
				text.WriteString(pick("k", "j", "z") + pick("=", " = ") + pick("", "", "1", "2"))
			}
			text.WriteString(pick("\n", "\n", "\r\n"))
		}
		if random.IntN(4) == 0 {
			return strings.TrimRight(text.String(), "\r\n")
		}
		return text.String()
	}
	colons := random.IntN(6) == 0
	return file(9, colons), file(4, colons)
}

// iniPairs merges random pairs of files. Each line of the person stands in the result with its
// bytes, in its order and in its section, or it is a line of the old value of a saved key, or the
// file is refused.
func iniPairs(t *testing.T, seed uint64, pairs int, marks bool) (merged, lost int) {
	random := rand.New(rand.NewPCG(seed, seed+1))
	for range pairs {
		own, saved := iniPair(random, marks)
		data, err := MergeINI([]byte(own), true, []byte(saved))
		if err != nil {
			continue
		}
		merged++
		got := string(data)
		if line, gone := plainLost(own, saved, got); gone {
			if lost++; lost <= 4 {
				t.Errorf("merge of %q into %q lost or moved %q: %q", saved, own, line, got)
			}
		}
		if again, err := MergeINI(data, true, []byte(saved)); err != nil || string(again) != got {
			t.Fatalf("second merge of %q into %q: got %q, %v, want %q", saved, own, again, err, got)
		}
	}
	t.Logf("seed %d, marks %v: %d of %d pairs merged, %d of them lost or moved a line", seed, marks, merged, pairs, lost)
	return merged, lost
}

func TestMergeINILosesNoLine(t *testing.T) {
	const pairs = 30_000
	for _, seed := range []uint64{5, 7, 9} {
		for _, marks := range []bool{false, true} {
			merged, lost := iniPairs(t, seed, pairs, marks)
			if merged < pairs/8 {
				t.Errorf("only %d of %d pairs merged", merged, pairs)
			}
			if lost > 0 {
				t.Errorf("%d pairs lost or moved a line", lost)
			}
		}
	}
}
