// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"archive/zip"
	"bytes"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

const smallManifest = `{"version":1,"name":"one","apps":[]}`

func limitBundles(t *testing.T, entries int, bytes uint64) {
	t.Helper()
	before := manifest.BundleLimits
	t.Cleanup(func() { manifest.BundleLimits = before })
	manifest.BundleLimits.Entries, manifest.BundleLimits.Bytes = entries, bytes
}

// extractInEmptyFolder extracts the save and gives what is left in the unpack folder.
func extractInEmptyFolder(t *testing.T, path string) (left []os.DirEntry, err error) {
	t.Helper()
	t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
	_, err = ExtractBundle(path)
	left, readErr := os.ReadDir(UnpackPlace())
	if readErr != nil {
		t.Fatal(readErr)
	}
	return left, err
}

// Every reader of a save refuses one that a capture cannot have written, and nothing stays behind.
func TestASaveIsUnpackedWithinLimits(t *testing.T) {
	const kilobyte = 1 << 10
	large := strings.Repeat("a", 3*kilobyte)
	for name, entries := range map[string][][2]string{
		"too many folders":        {{"manifest.jsonc", smallManifest}, {"a/b/c/d/e", ""}},
		"too many entries":        {{"manifest.jsonc", smallManifest}, {"configs/a", ""}, {"configs/b", ""}, {"configs/c", ""}, {"configs/d", ""}},
		"too large as a whole":    {{"manifest.jsonc", smallManifest}, {"configs/a", large}, {"configs/b", large}},
		"one name twice":          {{"manifest.jsonc", smallManifest}, {"configs/a", "1"}, {"configs/a", "2"}},
		"one path twice":          {{"manifest.jsonc", smallManifest}, {"configs/a", "1"}, {"configs/b/../a", "2"}},
		"a file, then a folder":   {{"manifest.jsonc", smallManifest}, {"configs/a", "1"}, {"configs/a/b", "2"}},
		"a folder, then a file":   {{"manifest.jsonc", smallManifest}, {"configs/a/b", "2"}, {"configs/a", "1"}},
		"a file for its own name": {{"manifest.jsonc", smallManifest}, {"configs/a/", ""}, {"configs/a", "1"}},
	} {
		t.Run(name, func(t *testing.T) {
			limitBundles(t, 5, 5*kilobyte)
			path := writeArchive(t, entries...)
			readers := map[string]func() error{
				"LoadManifestOrBundle": func() error { _, err := manifest.LoadManifestOrBundle(path); return err },
				"ReadBundleManifest":   func() error { _, err := manifest.ReadBundleManifest(path); return err },
				"BundleHasFolder":      func() error { _, err := manifest.BundleHasFolder(path); return err },
				"IndexBundle":          func() error { _, err := manifest.IndexBundle(path); return err },
				"openLooks":            func() error { _, _, err := openLooks(path); return err },
				"ReplaceApps":          func() error { return ReplaceApps(path, path, AppChanges{}) },
				"openKept": func() error {
					_, err := openKept(CaptureBundleRequest{Keep: &KeptSettings{Save: path}})
					return err
				},
			}
			for reader, read := range readers {
				if err := read(); !errors.Is(err, manifest.ErrBundleDamaged) {
					t.Errorf("%s: %v, want ErrBundleDamaged", reader, err)
				}
			}
			if left, err := extractInEmptyFolder(t, path); !errors.Is(err, manifest.ErrBundleDamaged) || len(left) > 0 {
				t.Errorf("extraction: %v, left %v", err, left)
			}
		})
	}
}

// A folder can have more than one entry, and a look that is there twice costs only itself.
func TestASaveWithHarmlessRepetitionsIsUnpacked(t *testing.T) {
	path := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{"configs/", ""}, [2]string{"configs/", ""},
		[2]string{"configs/a", "1"}, [2]string{"app-looks/1.png", "1"}, [2]string{"app-looks/1.png", "2"})
	if left, err := extractInEmptyFolder(t, path); err != nil || len(left) != 1 {
		t.Fatalf("extraction: %v, left %v", err, left)
	}
}

// The archive says that the file has one byte.
func TestTheSizeThatAnArchiveSaysIsNotTrusted(t *testing.T) {
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	first, err := archive.Create("manifest.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Write([]byte(smallManifest)); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("a"), 100)
	second, err := archive.CreateRaw(&zip.FileHeader{Name: "configs/a", Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: uint64(len(data)), UncompressedSize64: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "setup.endstate")
	if err := os.WriteFile(path, content.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if left, err := extractInEmptyFolder(t, path); !errors.Is(err, manifest.ErrBundleDamaged) || len(left) > 0 {
		t.Errorf("extraction: %v, left %v", err, left)
	}
}

func TestAnExtractionLeavesFreeSpace(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	path := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{"configs/a", "1"})

	freeSpaceFn = func(string) (uint64, uint64, error) { return spaceReserve, 1 << 40, nil }
	if left, err := extractInEmptyFolder(t, path); !errors.Is(err, ErrNoSpace) || len(left) > 0 {
		t.Errorf("with only the reserve: %v, left %v", err, left)
	}
	current := filepath.Join(t.TempDir(), "manifest.jsonc")
	if err := os.WriteFile(current, []byte(smallManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := CreateCaptureBundle(CaptureBundleRequest{ManifestPath: current, OutputPath: filepath.Join(t.TempDir(), "setup.endstate"), Keep: &KeptSettings{Save: path}})
	if !errors.Is(err, ErrNoSpace) || !strings.HasSuffix(err.Error(), "Free some space on the disk with the folder "+UnpackPlace()+", then try again") {
		t.Errorf("a capture that updates the save: %v", err)
	}
	freeSpaceFn = func(string) (uint64, uint64, error) { return 0, 0, errors.New("no answer") }
	if left, err := extractInEmptyFolder(t, path); err != nil || len(left) != 1 {
		t.Errorf("without an answer: %v, left %v", err, left)
	}

	// Another program fills the disk while the files are written.
	free := uint64(spaceReserve + spaceStep)
	freeSpaceFn = func(string) (uint64, uint64, error) { return free, 1 << 40, nil }
	var out bytes.Buffer
	space := &spaceWriter{out: &out}
	chunk := make([]byte, spaceStep/2)
	if _, err := space.Write(chunk); err != nil {
		t.Fatal(err)
	}
	free = spaceReserve
	var full error
	for full == nil && out.Len() <= 2*spaceStep {
		_, full = space.Write(chunk)
	}
	if !errors.Is(full, ErrNoSpace) || out.Len() > len(chunk)+spaceStep {
		t.Errorf("on a disk that fills: %v, %d bytes written", full, out.Len())
	}
}

// Files and folders without content need space too, and each full disk is the same error.
func TestSmallFilesAndFoldersNeedSpace(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	const objects = 1 + 4 + 2 // the manifest, the folders and the files
	path := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{"configs/a/b/one", ""}, [2]string{"configs/a/c/two", ""})
	for free, fits := range map[uint64]bool{
		spaceReserve + objects*objectSize:                                  false, // the manifest has content
		spaceReserve + objects*objectSize + uint64(len(smallManifest)):     true,
		spaceReserve + objects*objectSize + uint64(len(smallManifest)) - 1: false,
	} {
		freeSpaceFn = func(string) (uint64, uint64, error) { return free, 1 << 40, nil }
		if _, err := extractInEmptyFolder(t, path); fits != (err == nil) || !fits && !errors.Is(err, ErrNoSpace) {
			t.Errorf("%d bytes free: %v", free, err)
		}
	}

	free := uint64(spaceReserve + 1<<30)
	looks := 0
	freeSpaceFn = func(string) (uint64, uint64, error) { looks++; return free, 1 << 40, nil }
	space := &spaceWriter{}
	for range spaceStep / objectSize * 3 {
		if err := space.use(objectSize); err != nil {
			t.Fatal(err)
		}
	}
	if looks != 3 {
		t.Errorf("%d looks at the disk", looks)
	}
}

// A small disk keeps a tenth free.
func TestTheReserveOfASmallDisk(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	const total = 160 << 20
	freeSpaceFn = func(string) (uint64, uint64, error) { return total/10 + 1000, total, nil }
	space := &spaceWriter{}
	if err := space.check(1000); err != nil {
		t.Error(err)
	}
	if err := space.check(1001); !errors.Is(err, ErrNoSpace) {
		t.Errorf("error = %v", err)
	}
}

// The restore of a save to share must take the files that the capture chose a merge for.
func TestASaveToShareMergesOnlyFilesThatARestoreMerges(t *testing.T) {
	staging := t.TempDir()
	folder := filepath.Join(staging, "configs", "a")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"small.ini": "a=1", "large.ini": strings.Repeat("\n", configdoc.SavedLines.Values+1),
		"small.json": "{}", "large.json": `{"a":[` + strings.Repeat("1,", configdoc.SavedJSON.Values) + `1]}`,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"small.ini": "merge-ini", "large.ini": "copy", "small.json": "merge-json", "large.json": "copy"} {
		if got := shareRestoreTypeFor(manifest.RestoreEntry{Source: "./configs/a/" + name, Target: "~/" + name}, staging); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

// The work for a pattern does not double with each "**".
func TestAPatternWithManyWildcardsIsCheap(t *testing.T) {
	pattern := strings.Repeat("**/a/", 100) + "b"
	if ConfigPathIncluded(strings.Repeat("a/", 250)+"c", []string{pattern}) {
		t.Error("the pattern matches another name")
	}
	if !ConfigPathIncluded(strings.Repeat("a/", 250)+"b", []string{pattern}) {
		t.Error("the pattern does not match")
	}
}

func TestMatchesSegments(t *testing.T) {
	// slow says the same in the plainest way.
	var slow func(pattern, segments []string) bool
	slow = func(pattern, segments []string) bool {
		switch {
		case len(pattern) == 0:
			return len(segments) == 0
		case pattern[0] == "**":
			return slow(pattern[1:], segments) || len(segments) > 0 && slow(pattern, segments[1:])
		case len(segments) == 0:
			return false
		}
		matched, _ := path.Match(pattern[0], segments[0])
		return matched && slow(pattern[1:], segments[1:])
	}
	var lists func(names []string, length int) [][]string
	lists = func(names []string, length int) [][]string {
		all := [][]string{nil}
		if length > 0 {
			for _, rest := range lists(names, length-1) {
				for _, name := range names {
					all = append(all, append([]string{name}, rest...))
				}
			}
		}
		return all
	}
	for _, pattern := range lists([]string{"**", "a", "b", "?*"}, 4) {
		for _, segments := range lists([]string{"a", "b"}, 5) {
			if got, want := matchesSegments(pattern, segments), slow(pattern, segments); got != want {
				t.Fatalf("matchesSegments(%v, %v) = %v", pattern, segments, got)
			}
		}
	}
}

func TestFreeSpaceOfAFolder(t *testing.T) {
	if free, total, err := freeSpace(t.TempDir()); err != nil || free == 0 || total < free {
		t.Errorf("free = %d of %d, %v", free, total, err)
	}
}

// A capture does not write a save that no reader takes, and the earlier file stays.
func TestACaptureRefusesASaveOverTheLimits(t *testing.T) {
	limitBundles(t, 2, 1<<20)
	staging, output := t.TempDir(), filepath.Join(t.TempDir(), "setup.endstate")
	for _, name := range []string{"manifest.jsonc", "a"} {
		if err := os.WriteFile(filepath.Join(staging, name), []byte(smallManifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeCaptureZipAtomically(staging, output); err != nil {
		t.Fatal(err)
	}
	earlier, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err = writeCaptureZipAtomically(staging, output)
	if err == nil || !strings.Contains(err.Error(), "too many or too large for one save") {
		t.Errorf("error = %v", err)
	}
	if now, _ := os.ReadFile(output); !bytes.Equal(now, earlier) {
		t.Error("the earlier save changed")
	}
	if files, _ := os.ReadDir(filepath.Dir(output)); len(files) != 1 {
		t.Errorf("files beside the save: %v", files)
	}
}

// A name that one computer can store is too long for another one. The file system says it before
// anything is written.
func TestANameThatThisComputerCannotStoreIsNamed(t *testing.T) {
	for _, name := range []string{strings.Repeat("\u4e2d", 95), strings.Repeat("a", 254), strings.Repeat("a", 255)} {
		fits := os.WriteFile(filepath.Join(t.TempDir(), name), nil, 0o600) == nil
		if len(name) <= 255 && !fits {
			t.Skipf("this file system has no room for %d bytes", len(name))
		}
		for _, path := range []string{"configs/new/" + name, name + "/a"} {
			archive := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{"configs/a", "1"}, [2]string{path, "2"})
			left, err := extractInEmptyFolder(t, archive)
			tooLong := (*NameError)(nil)
			if fits != (err == nil) || !fits && (!errors.As(err, &tooLong) || tooLong.Name != name || len(left) > 0) {
				t.Fatalf("%d bytes, fits %v: %v, left %v", len(name), fits, err, left)
			}
			if fits {
				continue
			}
			current := filepath.Join(t.TempDir(), "manifest.jsonc")
			writeCaptureFile(t, current, []byte(smallManifest))
			_, err = CreateCaptureBundle(CaptureBundleRequest{ManifestPath: current, OutputPath: filepath.Join(t.TempDir(), "setup.endstate"), Keep: &KeptSettings{Save: archive}})
			if err == nil || err.Error() != tooLong.Error() {
				t.Errorf("an update: %v", err)
			}
		}
	}
	look := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{manifest.BundleLookFolder + "/" + strings.Repeat("\u4e2d", 95), "2"})
	if _, err := extractInEmptyFolder(t, look); err != nil {
		t.Errorf("a look is not unpacked: %v", err)
	}
}

// Windows has no file with some names of Linux. A program that writes one there writes something else.
func TestANameThatWindowsHasNotIsNamed(t *testing.T) {
	for name, want := range map[string]string{
		"configs/x/a?b.txt": "a?b.txt", "a|b/c": "a|b", "a*b": "a*b", `a"b`: `a"b`, "a<b": "a<b", "a>b": "a>b", "configs/a:b": "a:b", "C:/a": "C:",
		"a\x1fb": "a\x1fb", "configs/a b (1)/%50 $x ~1.txt": "", "configs/\u4e2d.txt": "", manifest.BundleLookFolder + "/a?b": "",
	} {
		archive := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{name, "1"})
		opened, err := manifest.OpenBundle(archive)
		if err != nil {
			t.Fatalf("%q: every system can list the save: %v", name, err)
		}
		folder := t.TempDir()
		refused := (*NameError)(nil)
		err = checkNames("windows", opened.File, folder)
		if want == "" && err != nil || want != "" && (!errors.As(err, &refused) || refused.Name != want || refused.Reason != NameNotOnWindows) {
			t.Errorf("%q: %v", name, err)
		}
		if err := checkNames("linux", opened.File, folder); err != nil && runtime.GOOS != "windows" {
			t.Errorf("%q on Linux: %v", name, err)
		}
		_ = opened.Close()
	}
}

// A capture leaves the earlier file when no reader takes the new save, whatever the reason.
func TestACaptureWritesNoSaveThatNoReaderTakes(t *testing.T) {
	staging, output := t.TempDir(), filepath.Join(t.TempDir(), "setup.endstate")
	for _, setup := range []string{`{"version":99,"name":"x","apps":[]}`, `{`, `{"version":1,"name":"x","apps":[],"includes":["./a.jsonc"]}`} {
		writeCaptureFile(t, filepath.Join(staging, "manifest.jsonc"), []byte(setup))
		writeCaptureFile(t, output, []byte("earlier"))
		if err := writeCaptureZipAtomically(staging, output); err == nil {
			t.Errorf("%s: no error", setup)
		}
		if now, _ := os.ReadFile(output); string(now) != "earlier" {
			t.Errorf("%s: the earlier save changed", setup)
		}
	}
}

// The metadata says nothing about the size, so a save is not unpacked past the limits because its
// metadata cannot be read or names another system.
func TestASaveWithWrongMetadataHasTheSameLimits(t *testing.T) {
	limitBundles(t, 1_000, 20<<10)
	row := `{"type":"copy","source":"./configs/a","target":"~/a"},`
	for name, metadata := range map[string]string{"no system": `{"os":1}`, "another system": `{"os":"linux","schemaVersion":1}`} {
		for count, refused := range map[int]bool{2: false, 40: true} {
			text := `{"version":1,"captureOs":"windows","apps":[],"restore":[` + strings.TrimSuffix(strings.Repeat(row, count), ",") + `]}`
			left, err := extractInEmptyFolder(t, writeArchive(t, [2]string{"manifest.jsonc", text}, [2]string{"metadata.json", metadata}, [2]string{"configs/a", strings.Repeat("a", 1<<10)}))
			if errors.Is(err, manifest.ErrBundleDamaged) != refused || (len(left) == 0) != refused {
				t.Errorf("%s, %d entries: %v, and %d left", name, count, err, len(left))
			}
		}
	}
}

// All files of a copy share one count, and a full disk stops each later file too.
func TestACopyKeepsSpaceOnTheDisk(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	free := uint64(spaceReserve + 1<<30)
	freeSpaceFn = func(string) (uint64, uint64, error) { return free, 1 << 40, nil }
	keep := KeepSpace(t.TempDir())
	content := make([]byte, 1<<20)
	copied := 0
	for ; copied < 100; copied++ {
		if copied == 1 {
			free = spaceReserve
		}
		if err := copyTo(keep, filepath.Join(t.TempDir(), "a"), bytes.NewReader(content), nil); err != nil {
			break
		}
	}
	if copied < 2 || copied > spaceStep>>20 {
		t.Errorf("the copy stopped after %d files of 1 MiB", copied)
	}
	if err := copyTo(keep, filepath.Join(t.TempDir(), "a"), strings.NewReader("x"), nil); !errors.Is(err, ErrNoSpace) {
		t.Errorf("the next file: %v", err)
	}
}

// copyTo copies content through space to path, where it writes nothing, and then gives result.
func copyTo(space *Space, path string, content io.Reader, result error) error {
	return space.Replace(path, content, func(content io.Reader) error {
		if _, err := io.Copy(io.Discard, content); err != nil {
			return err
		}
		return result
	})
}

// The reserve stays free on a disk of every size, also when the copy looks only now and then, and when
// the disk does not tell of the writes, as btrfs does for a while.
func TestACopyNeverUsesTheReserve(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	content := make([]byte, 32<<10)
	folder := t.TempDir()
	for _, late := range []bool{false, true} {
		for _, total := range []uint64{40 << 20, 380 << 20, 1 << 30, 1 << 40} {
			free := min(total, 400<<20)
			start := free
			freeSpaceFn = func(string) (uint64, uint64, error) {
				if late {
					return start, total, nil
				}
				return free, total, nil
			}
			space := KeepSpace(folder)
			var err error
			for err == nil && free <= total { // it is above total after it went below zero
				if err = copyTo(space, filepath.Join(folder, "new"), bytes.NewReader(content), nil); err == nil {
					free -= objectSize + uint64(len(content))
				}
			}
			if reserve := min(total/10, spaceReserve); !errors.Is(err, ErrNoSpace) || free < reserve || free > reserve+1<<20 {
				t.Errorf("a disk of %d MiB, late %v: %v, %d KiB stay free of %d", total>>20, late, err, free>>10, reserve>>10)
			}
		}
	}
}

// A file that takes the place of an earlier one needs no more space at the end, and a copy that failed
// needs none. So an export can be repeated on a disk that has no space for a second one.
func TestACopyCountsWhatStays(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	freeSpaceFn = func(string) (uint64, uint64, error) { return spaceReserve + 5<<20, 1 << 40, nil }
	folder := t.TempDir()
	place, content := filepath.Join(folder, "a"), make([]byte, 3<<20)
	if err := os.WriteFile(place, content, 0o600); err != nil {
		t.Fatal(err)
	}
	space := KeepSpace(folder)
	for i := range 5 {
		if err := copyTo(space, place, bytes.NewReader(content), nil); err != nil {
			t.Fatalf("copy %d: %v", i, err)
		}
		failed := errors.New("an example")
		if err := copyTo(space, filepath.Join(folder, "b"), bytes.NewReader(content), failed); err != failed {
			t.Fatalf("copy %d: %v", i, err)
		}
	}
}

// The folder of a copy can be new, and then the first look is at the disk where it will be.
func TestTheFirstLookOfANewFolder(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	freeSpaceFn = func(folder string) (uint64, uint64, error) {
		if _, err := os.Stat(folder); err != nil {
			return 0, 0, err // as the system answers
		}
		return spaceReserve, 1 << 40, nil
	}
	folder := filepath.Join(t.TempDir(), "new", "export")
	if err := KeepSpace(folder).MakeFolders(folder, 0o755); !errors.Is(err, ErrNoSpace) {
		t.Errorf("on a disk with only the reserve: %v", err)
	}
}

// A small file in the place of a large one makes space for the next file.
func TestASmallerCopyMakesSpace(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	free := uint64(spaceReserve + 1<<20)
	freeSpaceFn = func(string) (uint64, uint64, error) { return free, 1 << 40, nil }
	folder := t.TempDir()
	place := filepath.Join(folder, "a")
	if err := os.WriteFile(place, make([]byte, 4<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	space := KeepSpace(folder)
	if err := copyTo(space, place, strings.NewReader("small"), nil); err != nil {
		t.Fatal(err)
	}
	free += 4 << 20
	if err := copyTo(space, filepath.Join(folder, "b"), bytes.NewReader(make([]byte, 3<<20)), nil); err != nil {
		t.Errorf("the next file: %v", err)
	}
}

// Each folder that is made counts, and one that is there does not.
func TestFoldersNeedSpace(t *testing.T) {
	before := freeSpaceFn
	t.Cleanup(func() { freeSpaceFn = before })
	freeSpaceFn = func(string) (uint64, uint64, error) { return spaceReserve + 5*objectSize, 1 << 40, nil }
	folder := t.TempDir()
	space := KeepSpace(folder)
	for range 3 {
		if err := space.MakeFolders(filepath.Join(folder, "a", "b", "c"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := space.MakeFolders(filepath.Join(folder, "d", "e", "f"), 0o755); !errors.Is(err, ErrNoSpace) {
		t.Errorf("three more folders: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, "d")); !os.IsNotExist(err) {
		t.Errorf("a folder was made: %v", err)
	}
	if err := space.MakeFolders(filepath.Join(folder, "d", "e"), 0o755); err != nil {
		t.Errorf("two more folders: %v", err)
	}
	freeSpaceFn = func(string) (uint64, uint64, error) { return 0, 0, nil }
	if err := KeepSpace(folder).MakeFolders(filepath.Join(folder, "g"), 0o755); err != nil {
		t.Errorf("a disk that does not say its size: %v", err)
	}
}
