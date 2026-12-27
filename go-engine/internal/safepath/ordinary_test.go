// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package safepath

import (
	"os"
	"testing"
	"testing/fstest"
)

// A file that a cloud program keeps has an irregular mode on Windows, and holds settings like any other.
func TestWhatIsAnOrdinaryFile(t *testing.T) {
	for mode, want := range map[os.FileMode]bool{
		0o600: true, os.ModeIrregular | 0o600: true,
		os.ModeDir | 0o700: false, os.ModeNamedPipe: false, os.ModeSocket: false, os.ModeDevice: false,
		os.ModeDevice | os.ModeCharDevice: false,
	} {
		info, err := fstest.MapFS{"a": {Mode: mode}}.Stat("a")
		if err != nil {
			t.Fatal(err)
		}
		if IsOrdinary(info) != want {
			t.Errorf("%v: %v", mode, !want)
		}
	}
}
