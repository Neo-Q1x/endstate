// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestForeignTarget(t *testing.T) {
	t.Setenv("ENDSTATE_TEST_SET", "set")
	t.Setenv("ENDSTATE_TEST_EMPTY", "")
	for _, c := range []struct {
		goos, kind, target string
		foreign            bool
	}{
		{"linux", "copy", `%APPDATA%\App\a.ini`, true},
		{"linux", "copy", `~/%APPDATA%/a.ini`, true},
		{"linux", "copy", `C:\App\a.ini`, true},
		{"linux", "delete-glob", `/home/a\AppData\App`, true},
		{"darwin", "append", `/Users/a/Library\App`, true},
		{"linux", "copy", "/home/a/.config/app/100%", false},
		{"linux", "copy", "/home/a/caf%C3%A9%20one", false},
		{"linux", "copy", "/home/a/caf%C3%A9 one%20two", false},
		{"linux", "copy", "/home/a/caf%C3%A9one%20two", false},
		{"linux", "copy", "~/$ENDSTATE_TEST_SET/own.ini", false},
		{"linux", "copy", "~/$ENDSTATE_TEST_NOT_SET/own.ini", true},
		{"linux", "copy", "~/${ENDSTATE_TEST_NOT_SET}/own.ini", true},
		{"linux", "copy", "~/$ENDSTATE_TEST_EMPTY/own.ini", true},
		{"windows", "copy", `C:\$ENDSTATE_TEST_NOT_SET\own.ini`, true},
		{"linux", "copy", "~/costs in $", false},
		{"linux", "copy", `/home/a/.config/systemd/user/a\x2db.service`, false},
		{"windows", "copy", `C:\Users\a\App\a.ini`, false},
		{"windows", "copy", `C:/Users/a/App/a.ini`, false},
		{"windows", "copy", `C:\Users\a\file%3A%2F%2F`, false},
		{"windows", "copy", `%NOT_SET%\App\a.ini`, true},
		{"windows", "copy", `C:\%ProgramFiles(x86)%\App`, true},
		{"linux", "registry-set", `HKCU\Software\App`, false},
	} {
		if err := foreignTargetOn(c.goos, c.kind, c.target, c.target); (err != nil) != c.foreign {
			t.Errorf("%s %s %s: %v, want an error: %v", c.goos, c.kind, c.target, err, c.foreign)
		}
	}
}

// An entry that no step before has adapted still writes nothing, whatever its type.
func TestRestoreWritesNothingToAForeignTarget(t *testing.T) {
	here, setup := t.TempDir(), t.TempDir()
	t.Chdir(here)
	if err := os.WriteFile(filepath.Join(setup, "a"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"", "copy", "merge-json", "merge-ini", "append", "delete-glob"} {
		for _, dryRun := range []bool{true, false} {
			for _, target := range []string{`%ENDSTATE_TEST_NOT_SET%\App/a`, "%MY-APP%/a", "%ONE TWO%/a", "%1ST%/a", "%DB%/a", "a", "./a", "../a", "~another/a", ""} {
				results, err := RunRestore([]RestoreAction{{Type: kind, Source: "./a", Target: target, Pattern: "*", Optional: true}},
					RestoreOptions{ManifestDir: setup, BackupDir: t.TempDir(), DryRun: dryRun}, nil)
				if err != nil || len(results) != 1 || results[0].Status != "failed" || results[0].Target != target || !strings.Contains(results[0].Error, " on this computer") {
					t.Errorf("%q to %q, preview %v: %+v, %v", kind, target, dryRun, results, err)
				}
			}
		}
	}
	if left, err := os.ReadDir(here); err != nil || len(left) != 0 {
		t.Errorf("the current folder has %v, %v", left, err)
	}
}

// The home folder and the value of a variable can hold each character that the setup itself may
// not have in a target.
func TestTheHomeIsNotJudged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder of Windows has no such name")
	}
	for _, name := range []string{`DOM\user`, "100%A_B%user", "caf%C3%A9 one%20two"} {
		home, setup := filepath.Join(t.TempDir(), name), t.TempDir()
		t.Chdir(t.TempDir())
		t.Setenv("HOME", home)
		t.Setenv("ENDSTATE_TEST_CONFIG", filepath.Join(home, ".config"))
		if err := errors.Join(os.MkdirAll(home, 0o700), os.WriteFile(filepath.Join(setup, "a"), []byte("saved"), 0o600)); err != nil {
			t.Fatal(err)
		}
		results, err := RunRestore([]RestoreAction{
			{Type: "copy", Source: "./a", Target: "~/one"},
			{Type: "copy", Source: "./a", Target: "$HOME/two"},
			{Type: "copy", Source: "./a", Target: "${ENDSTATE_TEST_CONFIG}/three"},
			{Type: "copy", Source: "./a", Target: "~/$ENDSTATE_TEST_NOT_SET/own.ini"},
			{Type: "copy", Source: "./a", Target: `~/App\own.ini`},
		}, RestoreOptions{ManifestDir: setup, BackupDir: t.TempDir()}, nil)
		if err != nil || len(results) != 5 {
			t.Fatalf("%s: %+v, %v", name, results, err)
		}
		for i, place := range []string{"one", "two", ".config/three"} {
			if data, err := os.ReadFile(filepath.Join(home, place)); err != nil || string(data) != "saved" || results[i].Status != "restored" {
				t.Errorf("%s: %s has %q, %v; %+v", name, place, data, err, results[i])
			}
		}
		for _, result := range results[3:] {
			if want := `because "` + result.Target + `" is no place`; result.Status != "failed" || !strings.Contains(result.Error, want) {
				t.Errorf("%s: %+v, want an error with %s", name, result, want)
			}
		}
		for _, place := range []string{"own.ini", `App\own.ini`} {
			if _, err := os.Lstat(filepath.Join(home, place)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s: %s is there: %v", name, place, err)
			}
		}
	}
}

// A record that names no full path changes nothing in the current folder.
func TestRevertChangesNothingInTheCurrentFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, target := range []string{"a.ini", "%MY-APP%/a.ini"} {
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("own"), 0o600); err != nil {
			t.Fatal(err)
		}
		journal := &Journal{Entries: []JournalEntry{{TargetPath: target, Action: "restored", RestoreType: "copy"}}}
		if results, err := RunRevertDurable(journal, "", t.TempDir()); err == nil || !strings.Contains(err.Error(), "no full path") {
			t.Errorf("%s: %+v, %v", target, results, err)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "own" {
			t.Errorf("%s: %q, %v", target, data, err)
		}
	}
}
