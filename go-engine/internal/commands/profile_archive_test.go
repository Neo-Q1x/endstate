// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
)

// A client can look at a save without unpacking it: the archive gives what its unpacked files give.
func TestProfileCommandsReadASaveAsItsArchive(t *testing.T) {
	bundles, err := filepath.Abs(filepath.Join("..", "..", "testdata", "config-generations", "bundles"))
	if err != nil {
		t.Fatal(err)
	}
	saves := map[string]map[string]string{
		"legacy-v1":     readTree(t, filepath.Join(bundles, "legacy-v1")),
		"generation-v2": readTree(t, filepath.Join(bundles, "generation-v2")),
		"linux": {
			"manifest.jsonc": `{"version": 1, "name": "demo", "captured": "2026-07-30T12:00:00Z",
				"apps": [{"id": "demo", "displayName": "Demo", "refs": {"linux": "demo"}}],
				"restore": [{"type": "copy", "source": "./configs/demo/a.conf", "target": "~/.config/demo/a.conf"}],
				"verify": [{"type": "file-exists", "path": "~/.config/demo/a.conf"}],
				"sourceInventory": {"dnf": ["demo", "other"]}}`,
			"metadata.json":       `{"os": "linux", "configModulesIncluded": ["apps.demo"]}`,
			"configs/demo/a.conf": "a",
		},
	}
	for name, files := range saves {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			writeTree(t, folder, files)
			archive := zipFolder(t, folder)
			t.Setenv("ENDSTATE_ROOT", t.TempDir())
			emptyHome(t)

			look := func(path string) *ProfileInspectResult {
				t.Helper()
				data, err := RunProfile(ProfileFlags{Subcommand: "inspect", Args: []string{path}})
				if err != nil {
					t.Fatalf("inspect %s: %+v", path, err)
				}
				result := data.(*ProfileInspectResult)
				if result.Profile.ManifestPath != path {
					t.Errorf("manifestPath = %q, want %q", result.Profile.ManifestPath, path)
				}
				result.Profile.ManifestPath = ""
				return result
			}
			manifestPath := filepath.Join(folder, "manifest.jsonc")
			got, want := look(archive), look(manifestPath)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("inspect gives\n%+v\nfor the archive and\n%+v\nfor its files", got, want)
			}
			if inventory := got.SourceInventory["dnf"]; name == "linux" && !reflect.DeepEqual(inventory, []string{"demo", "other"}) {
				t.Errorf("sourceInventory = %v", got.SourceInventory)
			}

			check := func(path string) ProfileValidateResult {
				t.Helper()
				data, err := RunProfile(ProfileFlags{Subcommand: "validate", Args: []string{path}})
				if err != nil {
					t.Fatalf("validate %s: %+v", path, err)
				}
				return *data.(*ProfileValidateResult)
			}
			if got, want := check(archive), check(manifestPath); !got.Valid || got.Errors == nil || !reflect.DeepEqual(got.Summary, want.Summary) {
				t.Errorf("validate gives %+v for the archive and %+v for its files", got, want)
			}
			if left, err := os.ReadDir(bundle.UnpackPlace()); err != nil || len(left) > 0 {
				t.Errorf("the unpack folder holds %v, %v", left, err)
			}
		})
	}
}

// What plan refuses, the two commands refuse with its code and its message.
func TestProfileCommandsRefuseAnArchiveAsPlanDoes(t *testing.T) {
	const setup = `{"version": 1, "name": "demo", "apps": []}`
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	emptyHome(t)
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "no archive.endstate"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][][2]string{
		"no manifest":   {{"metadata.json", "{}"}},
		"no JSON":       {{"manifest.jsonc", "{"}},
		"no version":    {{"manifest.jsonc", `{"apps": []}`}},
		"other version": {{"manifest.jsonc", `{"version": 99, "apps": []}`}},
		"two manifests": {{"manifest.jsonc", setup}, {"/manifest.jsonc", setup}},
		"long text":     {{"manifest.jsonc", strings.Replace(setup, "demo", strings.Repeat("a", 9<<20), 1)}},
	} {
		writeSetupFile(t, filepath.Join(folder, name+".endstate"), entries)
	}
	for name, code := range map[string]envelope.ErrorCode{
		"missing":       envelope.ErrManifestNotFound,
		"no archive":    envelope.ErrManifestParseError,
		"no manifest":   envelope.ErrManifestParseError,
		"no JSON":       envelope.ErrManifestParseError,
		"no version":    envelope.ErrManifestParseError,
		"other version": envelope.ErrManifestParseError,
		"two manifests": envelope.ErrManifestValidationError,
		"long text":     envelope.ErrManifestParseError,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(folder, name+".endstate")
			_, want := RunPlan(PlanFlags{Manifest: path})
			if want == nil || want.Code != code {
				t.Fatalf("plan gives %+v, want %s", want, code)
			}
			_, got := RunProfile(ProfileFlags{Subcommand: "inspect", Args: []string{path}})
			if got == nil || got.Code != want.Code || got.Message != want.Message {
				t.Errorf("inspect gives %+v, want %+v", got, want)
			}
			data, failure := RunProfile(ProfileFlags{Subcommand: "validate", Args: []string{path}})
			if failure != nil {
				t.Fatal(failure)
			}
			result := data.(*ProfileValidateResult)
			if result.Valid || len(result.Errors) != 1 || result.Errors[0].Code != string(want.Code) || result.Errors[0].Message != want.Message {
				t.Errorf("validate gives %+v, want one error like %+v", result, want)
			}
		})
	}
}
