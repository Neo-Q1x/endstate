// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
)

// A settings file over the limits fails its entry with a plain sentence, whether it is the one of
// the save or the one on the computer, and nothing is written.
func TestASettingsFileOverTheLimitsFailsItsEntry(t *testing.T) {
	json := func(limit configdoc.Limit) string {
		return `{"a":[` + strings.Repeat("1,", limit.Values) + `1]}`
	}
	lines := func(limit configdoc.Limit) string { return strings.Repeat("a=1\n", limit.Values+1) }
	for _, test := range []struct{ kind, source, target, large string }{
		{"merge-json", json(configdoc.SavedJSON), `{"own":1}`, "saved"},
		{"merge-json", `{"saved":1}`, json(configdoc.OwnJSON), "settings"},
		{"merge-ini", lines(configdoc.SavedLines), "own=1\n", "saved"},
		{"merge-ini", "saved=1\n", lines(configdoc.OwnLines), "settings"},
		{"append", lines(configdoc.SavedLines), "own=1\n", "saved"},
		{"append", "saved=1\n", lines(configdoc.OwnLines), "settings"},
	} {
		t.Run(test.kind+" "+test.large, func(t *testing.T) {
			setup, home := t.TempDir(), t.TempDir()
			writeAll(t, setup, map[string]string{"saved": test.source})
			writeAll(t, home, map[string]string{"settings": test.target})
			results, err := RunRestore([]RestoreAction{{Type: test.kind, Source: "saved", Target: filepath.Join(home, "settings"), Backup: true}},
				RestoreOptions{ManifestDir: setup, BackupDir: t.TempDir(), RunID: "run"}, nil)
			if err != nil || len(results) != 1 {
				t.Fatalf("results = %+v, %v", results, err)
			}
			if want := test.large + " is too large to be set up, so nothing was changed."; results[0].Status != "failed" || results[0].Error != want || results[0].BackupCreated {
				t.Errorf("result = %+v", results[0])
			}
			if got, _ := os.ReadFile(filepath.Join(home, "settings")); string(got) != test.target {
				t.Error("the target changed")
			}
		})
	}
}

func TestARegistryFileOverTheLimitFailsItsEntry(t *testing.T) {
	setup := t.TempDir()
	path := filepath.Join(setup, "saved.reg")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, configdoc.RegistryBytes+1); err != nil {
		t.Fatal(err)
	}
	results, err := RunRestore([]RestoreAction{{Type: "registry-import", Source: "saved.reg", Target: `HKCU\Software\Endstate\Test`}},
		RestoreOptions{ManifestDir: setup, BackupDir: t.TempDir(), RunID: "run"}, nil)
	if err != nil || len(results) != 1 || results[0].Status != "failed" || results[0].Error != "saved.reg is too large to be set up, so nothing was changed." {
		t.Errorf("results = %+v, %v", results, err)
	}
}

// A folder that already has the content is compared without its files in memory.
func TestAFolderIsComparedWithoutItsFilesInMemory(t *testing.T) {
	const size = 64 << 20
	setup, target := t.TempDir(), filepath.Join(t.TempDir(), "app")
	writeAll(t, filepath.Join(setup, "app"), map[string]string{"large": ""})
	writeAll(t, target, map[string]string{"large": ""})
	for _, folder := range []string{filepath.Join(setup, "app"), target} {
		if err := os.Truncate(filepath.Join(folder, "large"), size); err != nil {
			t.Fatal(err)
		}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	results, err := RunRestore([]RestoreAction{{Type: "copy", Source: "app", Target: target}},
		RestoreOptions{ManifestDir: setup, BackupDir: t.TempDir(), RunID: "run"}, nil)
	runtime.ReadMemStats(&after)
	if err != nil || len(results) != 1 || results[0].Status != "skipped_up_to_date" {
		t.Fatalf("results = %+v, %v", results, err)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > size/4 {
		t.Errorf("%d bytes allocated", used)
	}
}

func TestFailureTextNamesTheOpenFile(t *testing.T) {
	home := t.TempDir()
	app := filepath.Join(home, "app")
	writeAll(t, app, map[string]string{"busy/one": "own"})
	open := filepath.Join(app, "busy", "one")
	holdOpen(t, open)
	err := error(&os.PathError{Op: "replace", Path: open, Err: errOpenForTest})
	err = fmt.Errorf("commit action[0]: %w", err)
	const sentence = " is open in another program. Close it and set up again."
	for want, targets := range map[string][]string{
		"busy/one" + sentence: {filepath.Join(home, "other"), app},
		"one" + sentence:      {open},
	} {
		if got := FailureText(err, targets); got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
	}
	other := errors.New("another reason")
	if got := FailureText(other, []string{app}); got != other.Error() {
		t.Errorf("text = %q", got)
	}
}
