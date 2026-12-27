// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package bundle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"golang.org/x/sys/windows"
)

// Windows finds a folder by a short name that no list of the archive has. Entries with that name count
// as what the folder holds.
func TestEntriesWithTheShortNameOfAFolderCount(t *testing.T) {
	const folder = "a long folder name"
	archive := func(source string, count int) string {
		row := `{"type":"copy","source":"./configs/` + source + `","target":"~/a"},`
		return writeArchive(t,
			[2]string{"manifest.jsonc", `{"version":1,"apps":[],"restore":[` + strings.TrimSuffix(strings.Repeat(row, count), ",") + `]}`},
			[2]string{"configs/" + folder + "/file", strings.Repeat("a", 1<<10)})
	}

	// What Windows itself calls the folder of an unpacked save.
	extracted, err := ExtractBundle(archive(folder, 1))
	if err != nil {
		t.Fatal(err)
	}
	unpacked := filepath.Dir(extracted)
	t.Cleanup(func() { _ = os.RemoveAll(unpacked) })
	long, err := windows.UTF16PtrFromString(filepath.Join(unpacked, "configs", folder))
	if err != nil {
		t.Fatal(err)
	}
	name := make([]uint16, windows.MAX_LONG_PATH)
	size, err := windows.GetShortPathName(long, &name[0], uint32(len(name)))
	if err != nil {
		t.Fatal(err)
	}
	short := filepath.Base(windows.UTF16ToString(name[:size]))
	if strings.EqualFold(short, folder) {
		t.Fatal("the folder has no short name: turn short names on for this drive, or the test proves nothing")
	}
	if _, err := os.Stat(filepath.Join(unpacked, "configs", short, "file")); err != nil {
		t.Fatalf("the file by the short name %s: %v", short, err)
	}

	limitBundles(t, 1_000, 20<<10)
	for _, source := range []string{folder, short} {
		if _, err := manifest.LoadManifestOrBundle(archive(source, 10)); err != nil {
			t.Errorf("10 entries with the source %s: %v", source, err)
		}
		if _, err := manifest.LoadManifestOrBundle(archive(source, 40)); !errors.Is(err, manifest.ErrBundleDamaged) {
			t.Errorf("40 entries with the source %s: %v", source, err)
		}
		if left, err := extractInEmptyFolder(t, archive(source, 40)); !errors.Is(err, manifest.ErrBundleDamaged) || len(left) != 0 {
			t.Errorf("40 entries with the source %s, unpacked: %v, and %d left", source, err, len(left))
		}
	}
}
