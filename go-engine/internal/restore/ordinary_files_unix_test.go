// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package restore

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fileEntry is an entry of each type that writes a file, with a source for it.
var fileEntries = map[string]string{
	"copy": "new = 1\n", "append": "new = 1\n", "merge-json": `{"new": 1}`, "merge-ini": "[a]\nnew = 1\n",
}

// restoreOne runs one entry with its source in the setup. It fails when that needs more than a moment,
// as it does when something reads a file without an end.
func restoreOne(t *testing.T, kind, target string, dry bool) RestoreResult {
	t.Helper()
	setup := t.TempDir()
	if err := os.WriteFile(filepath.Join(setup, "saved"), []byte(fileEntries[kind]), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan RestoreResult, 1)
	go func() {
		results, err := RunRestore([]RestoreAction{{Type: kind, Source: "saved", Target: target, Backup: true}},
			RestoreOptions{ManifestDir: setup, BackupDir: filepath.Join(setup, "backups"), DryRun: dry}, nil)
		if err != nil || len(results) != 1 {
			t.Errorf("RunRestore: %v, %+v", err, results)
			results = make([]RestoreResult, 1)
		}
		done <- results[0]
	}()
	select {
	case result := <-done:
		return result
	case <-time.After(20 * time.Second):
		t.Fatalf("%s to %s waits without an end", kind, target)
		return RestoreResult{}
	}
}

// A setup of somebody else can name any path of this computer. A pipe that nobody fills and a device
// without an end must not stop the run, and a preview says the same as the run.
func TestARestoreReadsNoPipeAndNoDevice(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	for kind := range fileEntries {
		for _, target := range []string{pipe, "/dev/zero", t.TempDir()} {
			for _, dry := range []bool{true, false} {
				result := restoreOne(t, kind, target, dry)
				if result.Status != "failed" || !strings.Contains(result.Error, "is no ordinary file") || result.BackupCreated {
					t.Errorf("%s to %s, dry %v: %+v", kind, target, dry, result)
				}
			}
		}
	}
	if info, err := os.Lstat(pipe); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe is gone: %v, %v", info, err)
	}
}

// The person closed a file to others, and a setup adds a line to it or replaces it. Others may still
// not read it. A new file is as before.
func TestARestoreOpensNoFileToOtherPeople(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o022))
	for kind := range fileEntries {
		for _, test := range []struct{ before, copied, merged os.FileMode }{
			{0, 0o644, 0o644}, // no file before
			{0o600, 0o600, 0o600},
			{0o640, 0o640, 0o640},
			{0o755, 0o744, 0o755},
			{0o664, 0o644, 0o664},
		} {
			target := filepath.Join(t.TempDir(), "own")
			if test.before != 0 {
				if err := os.WriteFile(target, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(target, test.before); err != nil {
					t.Fatal(err)
				}
			}
			want := test.merged
			if kind == "copy" {
				want = test.copied
			}
			result := restoreOne(t, kind, target, false)
			if info, err := os.Stat(target); err != nil || result.Status != "restored" || info.Mode().Perm() != want {
				t.Errorf("%s over %o: %v, %v, want %o (%+v)", kind, test.before, info.Mode(), err, want, result)
			}
		}
	}
}

// The same for a file in a folder that is copied, and for a saved file that is closed itself.
func TestACopyKeepsWhatIsClosed(t *testing.T) {
	setup, target := t.TempDir(), t.TempDir()
	for path, mode := range map[string]os.FileMode{
		filepath.Join(setup, "folder", "one"): 0o644, filepath.Join(target, "one"): 0o600,
		filepath.Join(setup, "folder", "two"): 0o600, filepath.Join(target, "two"): 0o644,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(path), mode); err != nil {
			t.Fatal(err)
		}
	}
	results, err := RunRestore([]RestoreAction{{Type: "copy", Source: "folder", Target: target, Backup: true}},
		RestoreOptions{ManifestDir: setup, BackupDir: filepath.Join(setup, "backups")}, nil)
	if err != nil || results[0].Status != "restored" {
		t.Fatalf("%v, %+v", err, results)
	}
	for _, name := range []string{"one", "two"} {
		if info, err := os.Stat(filepath.Join(target, name)); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", name, info.Mode(), err)
		}
	}
}

// A folder that is copied into itself has no end.
func TestARestoreCopiesNoFolderIntoItself(t *testing.T) {
	setup := t.TempDir()
	if err := os.MkdirAll(filepath.Join(setup, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(setup, "a", "one"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{filepath.Join(setup, "a", "b", "c"), filepath.Join(setup, "a")} {
		for _, dry := range []bool{true, false} {
			results, err := RunRestore([]RestoreAction{{Type: "copy", Source: "a", Target: target}},
				RestoreOptions{ManifestDir: setup, BackupDir: filepath.Join(setup, "backups"), DryRun: dry}, nil)
			if err != nil || len(results) != 1 {
				t.Fatalf("%v, %+v", err, results)
			}
			want := "failed"
			if target == filepath.Join(setup, "a") {
				want = "skipped_up_to_date" // it is itself, and nothing is written
			}
			if results[0].Status != want {
				t.Fatalf("to %s, preview %v: %+v", target, dry, results[0]) // a real copy would not end
			}
		}
	}
	if _, err := os.Stat(filepath.Join(setup, "a", "b", "c")); !os.IsNotExist(err) {
		t.Errorf("the copy is there: %v", err)
	}
}
