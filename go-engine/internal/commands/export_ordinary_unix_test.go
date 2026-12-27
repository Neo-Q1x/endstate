// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// exportTarget exports target to ./a in the folder export, and fails when that needs more than a moment.
func exportTarget(t *testing.T, target, export string, dry bool) *ExportData {
	t.Helper()
	encoded, err := json.Marshal(manifest.Manifest{Version: 1, Name: "demo", Apps: []manifest.App{},
		Restore: []manifest.RestoreEntry{{Type: "copy", Source: "./a", Target: target}}})
	if err != nil {
		t.Fatal(err)
	}
	setup := t.TempDir()
	writeTree(t, setup, map[string]string{"manifest.jsonc": string(encoded)})
	done := make(chan *ExportData, 1)
	go func() {
		result, failure := RunExport(ExportFlags{Manifest: filepath.Join(setup, "manifest.jsonc"), Export: export, DryRun: dry})
		if failure != nil {
			t.Errorf("RunExport: %+v", failure)
			result = &ExportData{}
		}
		done <- result.(*ExportData)
	}()
	select {
	case data := <-done:
		return data
	case <-time.After(20 * time.Second):
		t.Fatalf("the export of %s has no end", target)
		return nil
	}
}

func pipeAt(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A setup of somebody else can name a device without an end or a folder that holds the export. The
// preview says it too.
func TestAnExportCopiesNoDeviceAndNotItself(t *testing.T) {
	root := t.TempDir()
	pipeAt(t, filepath.Join(root, "pipe"))
	writeTree(t, root, map[string]string{"home/note": "note"})
	if err := os.Symlink(filepath.Join(root, "home"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	within := filepath.Join(root, "home", "export")
	for name, test := range map[string]struct{ target, export, why string }{
		"a device":                    {"/dev/zero", filepath.Join(root, "out"), "no ordinary file"},
		"a pipe":                      {filepath.Join(root, "pipe"), filepath.Join(root, "out"), "no ordinary file"},
		"the folder above the export": {filepath.Join(root, "home"), within, "would copy itself"},
		"the same through a link":     {filepath.Join(root, "home"), filepath.Join(root, "linked", "export"), "would copy itself"},
	} {
		for _, dry := range []bool{true, false} {
			data := exportTarget(t, test.target, test.export, dry)
			if data.ExportCount != 0 || data.SkipCount != 1 || len(data.Warnings) != 1 || !strings.Contains(data.Warnings[0], test.why) {
				t.Errorf("%s, dry %v: %+v", name, dry, data)
			}
			if _, err := os.Lstat(filepath.Join(test.export, "a")); !os.IsNotExist(err) {
				t.Errorf("%s, dry %v: something was copied: %v", name, dry, err)
			}
		}
	}
}

// One pipe in a folder does not cost the rest of it, and the answer names it. The copy of a closed file
// stays closed.
func TestAnExportNamesWhatItLeavesOut(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"app/a": "first", "app/z": "last", "else/file": "content"})
	pipeAt(t, filepath.Join(root, "app", "pipe"))
	for name, leads := range map[string]string{"folder": "else", "file": "else/file"} {
		if err := os.Symlink(filepath.Join(root, leads), filepath.Join(root, "app", name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(root, "app", "z"), 0o600); err != nil {
		t.Fatal(err)
	}
	export := filepath.Join(root, "out")
	data := exportTarget(t, filepath.Join(root, "app"), export, false)
	if data.ExportCount != 1 || len(data.Warnings) != 1 || !strings.HasSuffix(data.Warnings[0], "only ordinary files: folder, pipe") {
		t.Errorf("%+v", data)
	}
	for name, content := range map[string]string{"a": "first", "z": "last", "file": "content"} {
		if got, err := os.ReadFile(filepath.Join(export, "a", name)); err != nil || string(got) != content {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if info, err := os.Stat(filepath.Join(export, "a", "z")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the closed file: %v, %v", info, err)
	}
}

// Rows that name the folder of the export would copy what earlier rows wrote, and double it each time.
func TestAnExportCopiesNothingOfItself(t *testing.T) {
	setup, home := t.TempDir(), t.TempDir()
	export := filepath.Join(setup, "out")
	writeTree(t, home, map[string]string{"a/one": "1"})
	rows := []manifest.RestoreEntry{{Type: "copy", Source: "./d/0", Target: filepath.Join(home, "a")}}
	for i := range 4 {
		from, to := []string{"d", "f"}[i%2], []string{"f", "d"}[i%2]
		rows = append(rows, manifest.RestoreEntry{Type: "copy", Source: "./" + to + "/n" + string(rune('0'+i)), Target: filepath.Join(export, from)})
	}
	encoded, err := json.Marshal(manifest.Manifest{Version: 1, Name: "demo", Apps: []manifest.App{}, Restore: rows})
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, setup, map[string]string{"manifest.jsonc": string(encoded)})
	result, failure := RunExport(ExportFlags{Manifest: filepath.Join(setup, "manifest.jsonc"), Export: export})
	if failure != nil {
		t.Fatalf("%+v", failure)
	}
	files := 0
	if err := filepath.Walk(export, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			files++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if data := result.(*ExportData); data.ExportCount != 1 || files != 2 { // the file and the snapshot
		t.Errorf("%d rows exported, %d files, warnings %q", data.ExportCount, files, data.Warnings)
	}
}

// A setup and a profile can name a pipe, and to read it would wait without an end.
func TestAPipeThatASetupNamesIsNotRead(t *testing.T) {
	folder := t.TempDir()
	pipeAt(t, filepath.Join(folder, "pipe.jsonc"))
	pipeAt(t, filepath.Join(folder, "metadata.json"))
	writeTree(t, folder, map[string]string{"manifest.jsonc": `{"version": 1, "name": "demo", "apps": [], "includes": ["./pipe.jsonc"]}`})
	done := make(chan string, 2)
	go func() {
		_, err := manifest.LoadManifest(filepath.Join(folder, "manifest.jsonc"))
		if err == nil || !strings.Contains(err.Error(), "is no ordinary file") {
			done <- "the setup: " + func() string {
				if err == nil {
					return "read"
				}
				return err.Error()
			}()
			return
		}
		done <- ""
	}()
	go func() {
		if _, ok := readBundleMetadata(folder); ok {
			done <- "the metadata was read"
			return
		}
		if _, warnings := readProfileInspectMetadata(folder, readProfileFile); len(warnings) != 1 {
			done <- "no warning about the metadata"
			return
		}
		done <- ""
	}()
	for range 2 {
		select {
		case wrong := <-done:
			if wrong != "" {
				t.Error(wrong)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("a pipe was read")
		}
	}
}

// A person can still give a setup through a pipe.
func TestASetupComesThroughAPipe(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe.jsonc")
	pipeAt(t, pipe)
	go func() { _ = os.WriteFile(pipe, []byte(`{"version": 1, "name": "demo", "apps": []}`), 0) }()
	if mf, err := manifest.LoadManifest(pipe); err != nil || mf.Name != "demo" {
		t.Errorf("%+v, %v", mf, err)
	}
}
