// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// exportOf runs export-config for one entry for each source, all from the same file, and gives its
// answer, its events and the folder that holds the setup, the export and what is beside them.
func exportOf(t *testing.T, dry bool, prepare func(root, export string), sources ...string) (*ExportData, string, string) {
	t.Helper()
	root := t.TempDir()
	saved, export := filepath.Join(root, "own"), filepath.Join(root, "setup", "export")
	writeTree(t, root, map[string]string{"own": "content", "beside/keep": "keep"})
	if err := os.MkdirAll(export, 0o755); err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(root, export)
	}
	setup := manifest.Manifest{Version: 1, Name: "demo", Apps: []manifest.App{}}
	for _, source := range sources {
		source = strings.ReplaceAll(source, "ROOT", filepath.ToSlash(root))
		setup.Restore = append(setup.Restore, manifest.RestoreEntry{Type: "copy", Source: source, Target: saved})
	}
	encoded, err := json.Marshal(setup)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, map[string]string{"setup/manifest.jsonc": string(encoded)})
	var data *ExportData
	stderr := captureStderr(t, func() {
		result, failure := RunExport(ExportFlags{Manifest: filepath.Join(root, "setup", "manifest.jsonc"), DryRun: dry, Events: "jsonl"})
		if failure != nil {
			t.Fatalf("RunExport: %+v", failure)
		}
		data = result.(*ExportData)
	})
	return data, stderr, root
}

// An export writes in its folder only. An entry whose source is somewhere else is left out and named.
func TestRunExport_StaysInItsFolder(t *testing.T) {
	link := func(root, export string) {
		if err := os.Symlink(filepath.Join(root, "beside"), filepath.Join(export, "linked")); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	for name, test := range map[string]struct {
		source  string
		prepare func(root, export string)
	}{
		"parent":   {"../../beside/new", nil},
		"existing": {"./configs/../../../beside/keep", nil},
		"absolute": {"ROOT/beside/new", nil},
		"link":     {"./linked/new", link},
		"itself":   {"..", nil},
	} {
		for _, dry := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/run", true: "/preview"}[dry], func(t *testing.T) {
				data, events, root := exportOf(t, dry, test.prepare, test.source, "./configs/x")
				source := strings.ReplaceAll(test.source, "ROOT", filepath.ToSlash(root))
				want := "Source is outside the export folder: " + source
				if data.ExportCount != 1 || data.SkipCount != 1 || !slices.Equal(data.Warnings, []string{want}) {
					t.Errorf("data = %+v, want one entry exported, one left out and the warning %q", data, want)
				}
				if !strings.Contains(events, `"reason":"outside_export"`) {
					t.Errorf("events = %s, want one with outside_export", events)
				}
				beside := readTree(t, filepath.Join(root, "beside"))
				if !maps.Equal(beside, map[string]string{"keep": "keep"}) {
					t.Errorf("files beside the export = %q", beside)
				}
				if saved, err := os.ReadFile(filepath.Join(root, "setup", "export", "configs", "x")); !dry && string(saved) != "content" {
					t.Errorf("the other entry has %q, %v", saved, err)
				}
			})
		}
	}
}

// A target with ~ is the same file for an export as for a restore.
func TestRunExport_FindsATargetInTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	writeTree(t, home, map[string]string{".demo/x": "content"})
	manifest := writeTempManifest(t, `{ "version": 1, "name": "demo", "apps": [],
  "restore": [{ "type": "copy", "source": "./configs/x", "target": "~/.demo/x" }] }`)
	result, failure := RunExport(ExportFlags{Manifest: manifest})
	if failure != nil {
		t.Fatalf("RunExport: %+v", failure)
	}
	data := result.(*ExportData)
	if saved, err := os.ReadFile(filepath.Join(data.ExportPath, "configs", "x")); data.ExportCount != 1 || string(saved) != "content" {
		t.Errorf("%d exported, content %q, %v", data.ExportCount, saved, err)
	}
}

// Links that an export folder already has take no file of an export out of it.
func TestRunExport_FollowsNoLinkOutOfItsFolder(t *testing.T) {
	root := t.TempDir()
	export := filepath.Join(root, "setup", "export")
	writeTree(t, root, map[string]string{
		"own/part/x": "content", "own/y": "content", "beside/keep": "keep", "beside/manifest": "keep",
		"setup/manifest.jsonc": "", "setup/export/configs/old": "old",
	})
	for name, target := range map[string]string{"configs/part": "beside", "manifest.snapshot.jsonc": "beside/manifest"} {
		if err := os.Symlink(filepath.Join(root, filepath.FromSlash(target)), filepath.Join(export, filepath.FromSlash(name))); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	setup, err := json.Marshal(manifest.Manifest{Version: 1, Name: "demo", Apps: []manifest.App{}, Restore: []manifest.RestoreEntry{
		{Type: "copy", Source: "./configs", Target: filepath.Join(root, "own")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, map[string]string{"setup/manifest.jsonc": string(setup)})
	result, failure := RunExport(ExportFlags{Manifest: filepath.Join(root, "setup", "manifest.jsonc")})
	if failure != nil {
		t.Fatalf("RunExport: %+v", failure)
	}
	data := result.(*ExportData)
	want := []string{"Source is outside the export folder: ./configs", "Failed to copy manifest snapshot: manifest.snapshot.jsonc leads out of the export folder"}
	if data.ExportCount != 0 || data.SkipCount != 1 || !slices.Equal(data.Warnings, want) {
		t.Errorf("data = %+v, want the warnings %q", data, want)
	}
	if beside := readTree(t, filepath.Join(root, "beside")); !maps.Equal(beside, map[string]string{"keep": "keep", "manifest": "keep"}) {
		t.Errorf("files beside the export = %q", beside)
	}
}
