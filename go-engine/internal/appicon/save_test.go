// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package appicon

import (
	"bytes"
	"testing"
)

// A save of another person is the file of a stranger, as an icon on this computer is.
func TestFromSaveTakesOnlyWhatASaveHolds(t *testing.T) {
	marker := []byte("text of a stranger")
	good := pngBytes(t, drawn(128, 64))
	got, err := FromSave(append(withChunk(good, "tEXt", append([]byte("Comment\x00"), marker...)), marker...))
	if err != nil {
		t.Fatal(err)
	}
	wantDrawn(t, got, 128, 64)
	if bytes.Contains(got, marker) {
		t.Error("the answer holds text of the file")
	}
	for name, data := range map[string][]byte{
		"nothing":         nil,
		"text":            marker,
		"a cut file":      good[:len(good)/2],
		"another kind":    ico(picture{32, 32, bitmap(32, 32, true)}),
		"a longer side":   pngBytes(t, drawn(129, 8)),
		"a claimed size":  claimedPNG(t, 1<<30, 1<<30),
		"too many bytes":  append(bytes.Clone(good), make([]byte, MaxBytes)...),
		"a program":       programWith(true, []picture{{32, 32, bitmap(32, 32, true)}}),
		"a damaged chunk": withChunk(good, "tEXt", marker)[:60],
	} {
		if got, err := FromSave(data); err == nil || got != nil {
			t.Errorf("%s: got %d bytes, %v", name, len(got), err)
		}
	}
}
