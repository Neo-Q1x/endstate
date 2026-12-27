// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package terminal

import "testing"

func TestClean(t *testing.T) {
	for text, want := range map[string]string{
		"Demo ÄÖ 日本 😀\n\tnext":            "Demo ÄÖ 日本 😀\n\tnext",
		"a\x1b[31mb\x07\x7f\rc":           "a\uFFFD[31mb\uFFFD\uFFFD\uFFFDc",
		"a\u009bb\u202ec\u2066d\x00":      "a\uFFFDb\uFFFDc\uFFFDd\uFFFD",
		"a raw byte \x9b is no character": "a raw byte \uFFFD is no character",
	} {
		if got := Clean(text); got != want {
			t.Errorf("Clean(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestLineStaysOneLine(t *testing.T) {
	for text, want := range map[string]string{
		"Demo ÄÖ 日本 😀, a  b":                      "Demo ÄÖ 日本 😀, a  b",
		"a\nb\r\nc\td\ve\ff\u0085g\u2028h\u2029i": "a b  c d e f g h i",
		"a\u00a0b\u3000c":                         "a\u00a0b\u3000c",
		"a\u00a0 \u3000\u2003 b":                  "a b",
		"a          b\x1b[2J":                     "a b\uFFFD[2J",
	} {
		if got := Line(text); got != want {
			t.Errorf("Line(%q) = %q, want %q", text, got, want)
		}
	}
}
