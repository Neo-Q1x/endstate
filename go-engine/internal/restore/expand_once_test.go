// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A restore writes into the folder that a variable names, and reads from it, also when that
// name has a "$" in it.
func TestRestoreTakesAValueOnce(t *testing.T) {
	const name = "a$ENDSTATE_TEST_BC"
	root := t.TempDir()
	home, save := filepath.Join(root, name), filepath.Join(root, "save")
	for _, dir := range []string{home, filepath.Join(save, name)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(save, name, "f"), []byte("saved"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("ENDSTATE_TEST_H", home)
	t.Setenv("ENDSTATE_TEST_N", name)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	targets := []string{"$ENDSTATE_TEST_H/x", "${ENDSTATE_TEST_H}/x", "~/x"}
	if runtime.GOOS == "windows" {
		targets = append(targets, "%ENDSTATE_TEST_H%/x")
	}
	opts := RestoreOptions{ManifestDir: save, BackupDir: filepath.Join(root, "backups"), RunID: "run"}
	want := filepath.Join(home, "x")
	for _, target := range targets {
		action := RestoreAction{Type: "copy", Source: "$ENDSTATE_TEST_N/f", Target: target}
		if got := DescribeTarget(action); got != want {
			t.Errorf("DescribeTarget(%q) = %q, want %q", target, got, want)
		}
		results, err := RunRestore([]RestoreAction{action}, opts, nil)
		content, readErr := os.ReadFile(want)
		if err != nil || readErr != nil || string(content) != "saved" {
			t.Errorf("%s: %+v, %v: %q, %v", target, results, err, content, readErr)
		}
		_ = os.Remove(want)
	}
}

// An undo reads the recorded path as it is.
func TestAnUndoTakesTheRecordedPathAsItIs(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "a$ENDSTATE_TEST_BC")
	target, source := filepath.Join(home, "x"), filepath.Join(root, "f")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{target: "before", source: "saved"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	backups, logs := filepath.Join(root, "backups"), filepath.Join(root, "logs")
	results, err := RunRestore([]RestoreAction{{Type: "copy", Source: "f", Target: "~/x", Backup: true}},
		RestoreOptions{ManifestDir: root, BackupDir: backups, RunID: "run"}, nil)
	if err != nil || len(results) != 1 || results[0].Status != "restored" {
		t.Fatalf("%+v, %v", results, err)
	}
	if err := WriteJournal(logs, "run", filepath.Join(root, "manifest.jsonc"), root, "", results); err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(logs, "*.json"))
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
	journal, err := ReadJournal(found[0])
	if err != nil {
		t.Fatal(err)
	}
	undone, err := RunRevert(journal, backups)
	if content, readErr := os.ReadFile(target); err != nil || readErr != nil || string(content) != "before" {
		t.Errorf("%+v, %v: %q, %v", undone, err, content, readErr)
	}
}

// A preview looks for a share behind the source itself, not behind the text of its name.
func TestAPreviewReadsTheNameOfASourceOnce(t *testing.T) {
	root := t.TempDir()
	export := filepath.Join(root, "export")
	if err := os.MkdirAll(export, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("//server/share", filepath.Join(export, "a")); err != nil {
		t.Skip(err)
	}
	t.Setenv("ENDSTATE_TEST_BC", "")
	t.Setenv("ENDSTATE_TEST_N", "a$ENDSTATE_TEST_BC")
	opts := RestoreOptions{DryRun: true, ExportRoot: export, ManifestDir: filepath.Join(root, "setup")}
	want := filepath.Join(opts.ManifestDir, "a$ENDSTATE_TEST_BC", "f")
	if got := resolveSource("$ENDSTATE_TEST_N/f", opts); got != want {
		t.Errorf("resolveSource = %q, want %q", got, want)
	}
}
