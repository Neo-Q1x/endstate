// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

// Package terminal prepares text for people. A setup and a catalogue come from other
// computers, so their text must not control the terminal that shows it.
package terminal

import (
	"regexp"
	"strings"
	"unicode"
)

// Clean replaces each control character in text, apart from line feeds and tabs, and each
// character that changes the reading direction. JSON for a client is never cleaned.
func Clean(text string) string {
	return strings.Map(func(character rune) rune {
		if character == '\n' || character == '\t' {
			return character
		}
		if unicode.IsControl(character) || unicode.Is(unicode.Bidi_Control, character) {
			return unicode.ReplacementChar
		}
		return character
	}, text)
}

var manySpaces = regexp.MustCompile(`\p{Zs}{4,}`)

// Line is Clean for a text that shows inside a line. A value of a setup must not look like a
// line of Endstate, so each line break and tab becomes a space, and a row of spaces, which
// could push the rest to the next line of the terminal, becomes one.
func Line(text string) string {
	text = strings.Map(func(character rune) rune {
		if !unicode.Is(unicode.Zs, character) && (unicode.IsSpace(character) || unicode.In(character, unicode.Zl, unicode.Zp)) {
			return ' '
		}
		return character
	}, text)
	return manySpaces.ReplaceAllString(Clean(text), " ")
}
