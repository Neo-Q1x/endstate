// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package jsontext

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

type nested struct{ text string }

func (n nested) MarshalJSON() ([]byte, error) { return Marshal(map[string]string{"text": n.text}) }

func TestBothTextsHaveTheSameValue(t *testing.T) {
	odd := "a<b> & \"c\" \\ \x01\n\u2028 é"
	for name, value := range map[string]any{
		"a text":         odd,
		"a name":         map[string]any{odd: []any{odd, 1.5, nil, true}},
		"its own method": map[string]any{"row": nested{odd}},
		"nothing":        nil,
		"an empty list":  []string{},
	} {
		for _, indent := range []string{"", "  "} {
			want, err := json.MarshalIndent(value, "", indent)
			if err != nil {
				t.Fatal(err)
			}
			got, err := MarshalIndent(value, indent)
			if err != nil {
				t.Fatal(err)
			}
			var line strings.Builder
			if err := Write(&line, value); err != nil || indent == "" && line.String() != string(got)+"\n" {
				t.Errorf("%s: %q, %v", name, line.String(), err)
			}
			var a, b any
			if json.Unmarshal(want, &a) != nil || json.Unmarshal(got, &b) != nil || !reflect.DeepEqual(a, b) {
				t.Errorf("%s: %s and %s", name, got, want)
			}
			if strings.ContainsAny(string(want), "<>&") || strings.Contains(string(got), `\u003`) || strings.HasSuffix(string(got), "\n") {
				t.Errorf("%s: %q and %q", name, got, want)
			}
		}
	}
	if _, err := Marshal(func() {}); err == nil {
		t.Error("a function has no text")
	}
}

func TestSizeIsWhatMarshalWrites(t *testing.T) {
	for char := rune(0); char <= utf8.MaxRune; char++ {
		text := string(char)
		data, err := Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		if Size(text) != len(data)-2 {
			t.Fatalf("%U has %d bytes, and Size says %d", char, len(data)-2, Size(text))
		}
		if char == 0x3000 {
			char = 0xD7F0 // letters that need no escape
		} else if char == 0xFFFF {
			char = utf8.MaxRune - 16
		}
	}
	mixed := "\u2028x\u2029\"\\\x1f<\t"
	if data, _ := Marshal(mixed); Size(mixed) != len(data)-2 {
		t.Errorf("%s: %d", data, Size(mixed))
	}
}
