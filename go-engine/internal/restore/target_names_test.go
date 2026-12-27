// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// slowName compares the file with every entry of its folder, one after the other.
func slowName(entries []os.DirEntry, requested string, info os.FileInfo) (string, error) {
	for _, entry := range entries {
		if entry.Name() == requested {
			return requested, nil
		}
		other, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if os.SameFile(other, info) {
			return entry.Name(), nil
		}
	}
	return "", nil
}

// brokenEntry is an entry that cannot be looked at.
type brokenEntry struct {
	os.DirEntry
	err error
}

func (e brokenEntry) Info() (os.FileInfo, error) { return nil, e.err }

// Many questions about one folder have the answers that each has alone: with several names
// of one file, with names that the folder does not list, with entries that vanish and with
// entries that cannot be looked at.
func TestNamesOfAFolderAgainstASlowLook(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	refused := errors.New("refused")
	other := 0 // questions with another answer than their own name
	for round := range 200 {
		folder := t.TempDir()
		var names []string
		for index := range 2 + random.Intn(7) {
			name, path := fmt.Sprintf("f%d", index), ""
			path = filepath.Join(folder, name)
			switch kind := random.Intn(5); {
			case kind == 0:
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			case kind < 3 && len(names) > 0 && os.Link(filepath.Join(folder, names[random.Intn(len(names))]), path) == nil:
			default:
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			names = append(names, name)
		}
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		infos := map[string]os.FileInfo{}
		for _, name := range names {
			if infos[name], err = os.Lstat(filepath.Join(folder, name)); err != nil {
				t.Fatal(err)
			}
		}
		listed := entries[:0:0]
		for _, entry := range entries {
			switch random.Intn(12) {
			case 0: // made after the folder was read
			case 1:
				listed = append(listed, brokenEntry{entry, fs.ErrNotExist})
			case 2:
				listed = append(listed, brokenEntry{entry, refused})
			default:
				listed = append(listed, entry)
			}
		}
		quick := &folderNames{path: folder, entries: listed, at: map[string]int{}, first: map[fileKey]int{}}
		for index, entry := range listed {
			quick.at[entry.Name()] = index
		}
		for range 12 {
			name := names[random.Intn(len(names))]
			want, wantErr := slowName(listed, name, infos[name])
			got, gotErr := quick.nameOf(name, infos[name])
			if got != want || !errors.Is(gotErr, wantErr) {
				t.Fatalf("round %d: %s is %q, %v, want %q, %v", round, name, got, gotErr, want, wantErr)
			}
			if want != name {
				other++
			}
		}
	}
	if other < 100 {
		t.Errorf("only %d questions have another answer than the name itself", other)
	}
}

// countedEntry counts how often it is looked at.
type countedEntry struct {
	os.DirEntry
	looks *int
}

func (e countedEntry) Info() (os.FileInfo, error) { *e.looks++; return e.DirEntry.Info() }

// Asking for every file of a folder looks at each entry at most once.
func TestAFolderIsLookedAtOnce(t *testing.T) {
	folder, looks := t.TempDir(), 0
	for index := range 50 {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("f%02d", index)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := NewTargetNames()
	ask := func() {
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				t.Fatal(err)
			}
			if got, err := names.actualName(folder, entry.Name(), info); err != nil || got != entry.Name() {
				t.Fatalf("%s is %q, %v", entry.Name(), got, err)
			}
		}
	}
	first, err := os.Lstat(filepath.Join(folder, "f00"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := names.actualName(folder, "f00", first); err != nil {
		t.Fatal(err)
	}
	read := names.folders[folder]
	for index, entry := range read.entries {
		read.entries[index] = countedEntry{entry, &looks}
	}
	ask()
	ask()
	if looks > len(read.entries) || names.folders[folder] != read {
		t.Errorf("%d looks at %d entries, and the folder was read again: %v", looks, len(read.entries), names.folders[folder] != read)
	}
}

// A file with the identity that a file had which is gone keeps its own name.
func TestTargetNamesSeeAFileThatTookAnother(t *testing.T) {
	folder := t.TempDir()
	names := NewTargetNames()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := names.Concrete(filepath.Join(folder, "b")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(folder, "a"), filepath.Join(folder, "b")); err != nil {
		t.Fatal(err)
	}
	got, err := names.Concrete(filepath.Join(folder, "b"))
	if err != nil || filepath.Base(got) != "b" {
		t.Errorf("b is %q, %v", got, err)
	}
}

// A file that another program makes after the folder was read is found.
func TestTargetNamesSeeANewFile(t *testing.T) {
	folder := t.TempDir()
	names := NewTargetNames()
	for _, name := range []string{"first", "second"} {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := names.Concrete(path)
		if want, wantErr := ConcreteFilesystemTarget(path); err != nil || wantErr != nil || got != want || !strings.HasSuffix(got, name) {
			t.Errorf("%s is %q, %v, want %q, %v", name, got, err, want, wantErr)
		}
	}
}

// On a drive that gives every file the same number, each file keeps its own name.
func TestFilesWithoutNumbersAreNotOneFile(t *testing.T) {
	original := keyOfFile
	t.Cleanup(func() { keyOfFile = original })
	folder := t.TempDir()
	for _, name := range []string{"first", "Second", "third"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []uint64{0, ^uint64(0)} {
		keyOfFile = func(string, os.FileInfo) (fileKey, bool) { return fileKey{7, index}, true }
		read := &folderNames{path: folder, entries: entries, at: map[string]int{}, first: map[fileKey]int{}}
		for position, entry := range entries {
			read.at[entry.Name()] = position
		}
		for requested, want := range map[string]string{"first": "first", "Second": "Second", "third": "third", "SECOND": "Second", "other": ""} {
			if got, err := read.nameOf(requested, nil); err != nil || got != want {
				t.Errorf("number %d: %s is %q, %v, want %q", index, requested, got, err, want)
			}
		}
		for requested, says := range map[string]string{"FIRST~1": "Write the long name", "other": "changed during validation"} {
			if got, err := NewTargetNames().actualName(folder, requested, nil); err == nil || !strings.Contains(err.Error(), says) {
				t.Errorf("number %d: %s is %q, %v, want an error with %q", index, requested, got, err, says)
			}
		}
	}
}
