// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package manifest

import (
	"archive/zip"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A restore makes each folder on the way to a target, so their names count too.
func TestTheFoldersOfTargetsCount(t *testing.T) {
	before := BundleLimits
	t.Cleanup(func() { BundleLimits = before })
	BundleLimits.Entries, BundleLimits.Bytes = 500, 100

	deep := strings.Repeat("a/", 199) + "a"
	t.Setenv("ENDSTATE_TEST_DEEP", deep)
	t.Setenv("ENDSTATE_TEST_LONG", strings.Repeat("a", maxPathBytes+1))
	t.Setenv("ENDSTATE_TEST_FITS", strings.Repeat("a", maxPathBytes))
	bundle := &Bundle{Reader: &zip.Reader{File: []*zip.File{{FileHeader: zip.FileHeader{Name: "a", UncompressedSize64: 1}}}}}
	for name, test := range map[string]struct {
		entry   RestoreEntry
		rows    int
		refused bool
	}{
		"two":                       {RestoreEntry{Type: "copy", Source: "a", Target: deep}, 2, false},
		"three":                     {RestoreEntry{Type: "copy", Source: "a", Target: deep}, 3, true},
		"a source that is not here": {RestoreEntry{Type: "copy", Source: "b", Target: deep}, 3, true},
		"no source":                 {RestoreEntry{Type: "registry-set", Target: deep}, 3, true},
		"backslashes":               {RestoreEntry{Type: "copy", Source: "a", Target: strings.ReplaceAll(deep, "/", `\`)}, 3, true},
		"a variable":                {RestoreEntry{Type: "copy", Source: "a", Target: "${ENDSTATE_TEST_DEEP}"}, 3, true},
		"a deletion makes nothing":  {RestoreEntry{Type: "delete-glob", Target: deep}, 50, false},
		"a text that is no path":    {RestoreEntry{Type: "copy", Source: "a", Target: strings.Repeat("a", maxPathBytes+1)}, 1, true},
		"a long value":              {RestoreEntry{Type: "copy", Source: "a", Target: "$ENDSTATE_TEST_LONG"}, 1, true},
		"a long value to delete":    {RestoreEntry{Type: "delete-glob", Target: "$ENDSTATE_TEST_LONG"}, 1, true},
		"a long value, merged":      {RestoreEntry{Type: "merge-json", Source: "a", Target: "$ENDSTATE_TEST_LONG"}, 1, true},
		"a long value, no source":   {RestoreEntry{Type: "registry-set", Target: "$ENDSTATE_TEST_LONG"}, 1, true},
		"a value that just fits":    {RestoreEntry{Type: "copy", Source: "a", Target: "$ENDSTATE_TEST_FITS"}, 1, false},
	} {
		err := bundle.checkRestores(runtime.GOOS, &Manifest{Restore: slices.Repeat([]RestoreEntry{test.entry}, test.rows)})
		if errors.Is(err, ErrBundleDamaged) != test.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, long := range map[string]*Manifest{
		"the path of a check":     {Verify: []VerifyEntry{{Type: "file-exists", Path: "$ENDSTATE_TEST_LONG"}}},
		"the path of a program":   {Apps: []App{{ID: "a", Manual: &ManualApp{VerifyPath: "$ENDSTATE_TEST_LONG"}}}},
		"many of a check":         {Verify: []VerifyEntry{{Type: "file-exists", Path: strings.Repeat("$ENDSTATE_TEST_FITS", 100_000)}}},
		"many of a restore entry": {Restore: []RestoreEntry{{Type: "copy", Source: "a", Target: strings.Repeat("$ENDSTATE_TEST_FITS", 100_000)}}},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		err := bundle.checkRestores(runtime.GOOS, long)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrBundleDamaged) {
			t.Errorf("%s: %v", name, err)
		}
		if used := after.TotalAlloc - before.TotalAlloc; used > 64<<20 { // the whole text has more than 3 GiB
			t.Errorf("%s: %d MiB", name, used>>20)
		}
	}
	for rows, refused := range map[int]bool{2: false, 3: true} {
		files := map[string]string{}
		for i := range rows {
			files[fmt.Sprint("~/", i, "/", deep)] = "b"
		}
		home := &Manifest{HomeManager: &HomeManagerConfig{Settings: &HomeManagerSettings{Files: files}}}
		if err := bundle.checkRestores(runtime.GOOS, home); errors.Is(err, ErrBundleDamaged) != refused {
			t.Errorf("%d files for Home Manager: %v", rows, err)
		}
	}
}

// The folders of a long path are parts of one text, so many deep paths stay cheap.
func TestTheObjectsOfABundleShareTheirText(t *testing.T) {
	const entries, depth = 200, 250
	t.Setenv("ENDSTATE_TEST_LONG", strings.Repeat("a", maxPathBytes+1))
	t.Setenv("ENDSTATE_TEST_FITS", strings.Repeat("a", maxPathBytes))
	bundle := &Bundle{Reader: &zip.Reader{}}
	name := strings.Repeat(strings.Repeat("A", 11)+"/", depth)
	for i := range entries {
		bundle.File = append(bundle.File, &zip.File{FileHeader: zip.FileHeader{Name: fmt.Sprint(i, "/", name, "file")}})
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	objects := bundle.objects("linux")
	runtime.ReadMemStats(&after)
	if want := 1 + entries*(depth+2); len(objects) != want {
		t.Errorf("%d objects, want %d", len(objects), want)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 50<<20 { // a text for each path needs more than 70 MiB
		t.Errorf("the objects took %d MiB", used>>20)
	}
}
