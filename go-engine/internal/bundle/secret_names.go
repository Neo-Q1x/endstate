// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"path"
	"slices"
	"strconv"
	"strings"
)

// nameReader compares names with the secrets of a module one folder after the other. Two names
// of one folder after which it stands alike withhold the same below it. So a search can stop at
// a folder that it reached like this before, also in a circle of links.
type nameReader []wildcardReader

// wildcardReader reads one pattern with a wildcard, as secretPatterns.match compares it.
type wildcardReader struct {
	names []string // with "**" at the end
	parts []literalPart
	split bool // the pattern has "**", so its literal texts count one after the other too
}

// literalPart is a literal text, and for each length of a match the next shorter one.
type literalPart struct {
	text    string
	shorter []int
}

// nameRead tells how far a name has come in each pattern.
type nameRead struct {
	withheld bool // so is all that lies below
	at       []wildcardRead
}

type wildcardRead struct {
	names         []int // places in the pattern that can take the next name
	part, matched int
}

func (patterns secretPatterns) reader() (r nameReader) {
	for _, one := range patterns {
		if one.names == nil {
			continue // it names one place, and needs no search
		}
		read := wildcardReader{names: one.names, split: one.parts != nil}
		for _, text := range one.parts {
			if text = strings.Trim(text, "/"); text != "" {
				read.parts = append(read.parts, readLiteralPart(text))
			}
		}
		r = append(r, read)
	}
	return r
}

func readLiteralPart(text string) literalPart {
	part := literalPart{text: text, shorter: make([]int, len(text)+1)}
	for length, matched := 1, 0; length < len(text); length++ {
		for matched > 0 && text[matched] != text[length] {
			matched = part.shorter[matched]
		}
		if text[matched] == text[length] {
			matched++
		}
		part.shorter[length+1] = matched
	}
	return part
}

// start reads the whole name of a folder.
func (r nameReader) start(folder string) nameRead {
	read := nameRead{at: make([]wildcardRead, len(r))}
	for i, one := range r {
		read.at[i].names = one.also(nil, 0)
		read.withheld = read.withheld || one.done(read.at[i])
	}
	return r.next(read, strings.TrimRight(catalogPath(folder), "/"))
}

// next reads one more name.
func (r nameReader) next(read nameRead, name string) nameRead {
	for _, name := range strings.Split(strings.ToLower(catalogPath(name)), "/") {
		if read.withheld {
			return nameRead{withheld: true}
		}
		after := nameRead{at: make([]wildcardRead, len(r))}
		for i, one := range r {
			after.at[i] = one.next(read.at[i], name)
			if one.done(after.at[i]) {
				return nameRead{withheld: true}
			}
		}
		read = after
	}
	return read
}

func (w wildcardReader) next(read wildcardRead, name string) wildcardRead {
	after := wildcardRead{part: read.part, matched: read.matched}
	for _, at := range read.names {
		if w.names[at] == "**" {
			after.names = w.also(after.names, at)
		} else if matched, err := path.Match(w.names[at], name); err == nil && matched {
			after.names = w.also(after.names, at+1)
		}
	}
	slices.Sort(after.names)
	for i := 0; i <= len(name) && after.part < len(w.parts); i++ {
		part, char := w.parts[after.part], byte('/')
		if i < len(name) {
			char = name[i]
		}
		for after.matched > 0 && part.text[after.matched] != char {
			after.matched = part.shorter[after.matched]
		}
		if part.text[after.matched] == char {
			after.matched++
		}
		if after.matched == len(part.text) {
			after.part, after.matched = after.part+1, 0
		}
	}
	return after
}

// also adds the place at, and the places after it that need no name.
func (w wildcardReader) also(names []int, at int) []int {
	for ; at < len(w.names); at++ {
		if !slices.Contains(names, at) {
			names = append(names, at)
		}
		if w.names[at] != "**" {
			break
		}
	}
	return names
}

func (w wildcardReader) done(read wildcardRead) bool {
	return w.split && read.part == len(w.parts) || slices.Contains(read.names, len(w.names)-1)
}

func (read nameRead) key() string {
	if read.withheld {
		return "withheld"
	}
	var key []byte
	for _, one := range read.at {
		for _, at := range append([]int{one.part, one.matched}, one.names...) {
			key = append(strconv.AppendInt(key, int64(at), 10), ' ')
		}
		key = append(key, ';')
	}
	return string(key)
}
