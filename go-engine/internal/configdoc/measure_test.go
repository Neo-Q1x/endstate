// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package configdoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeasureJSON(t *testing.T) {
	for text, want := range map[string]JSONSize{
		``:                             {},
		`{}`:                           {Values: 1, Depth: 1},
		`{"a":[{},{},{}],"b":[1,2]}`:   {Values: 10, Rows: 3, Depth: 3},
		`{"a":"[,\",\\","b":"{{"}`:     {Values: 2, Depth: 1},
		`{"a":[{"b":[1,2,3],"c":[]}]}`: {Values: 8, Depth: 4},
	} {
		if got := MeasureJSON([]byte(text)); got != want {
			t.Errorf("%s: %+v, want %+v", text, got, want)
		}
	}
}

func TestALimitRefusesContentThatIsShortButCostly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for name, test := range map[string]struct {
		limit   Limit
		content string
		refused bool
	}{
		"ordinary":       {SavedJSON, `{"a":{"b":[1,2,3]}}`, false},
		"too many bytes": {Limit{Bytes: 3, Values: 9}, "abcd", true},
		"at the limit":   {Limit{Bytes: 4, Values: 9}, "abcd", false},
		"many values":    {SavedJSON, "[" + strings.Repeat("{},", SavedJSON.Values), true},
		"deep":           {SavedJSON, strings.Repeat("[", maxDepth+1), true},
		"many lines":     {SavedLines, strings.Repeat("\n", SavedLines.Values+1), true},
	} {
		if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := test.limit.Read(path)
		text := TooLargeText(err)
		if refused := text == "settings.json is too large to be set up, so nothing was changed."; refused != test.refused || !refused && err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
