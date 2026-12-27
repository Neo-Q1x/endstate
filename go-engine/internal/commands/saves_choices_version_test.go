// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// betweenReleases gives the file path as a build between two releases wrote it: with its list of left-out
// apps, and with the version that every engine reads.
func betweenReleases(t *testing.T, path string) string {
	t.Helper()
	text, err := manifest.ReadBundleManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	var save map[string]any
	if err := json.Unmarshal(manifest.StripJsoncComments(text), &save); err != nil {
		t.Fatal(err)
	}
	if save["form"] != nil {
		save["version"] = save["form"]
		delete(save, "form")
	}
	if text, err = json.Marshal(save); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	write(t, filepath.Join(folder, "manifest.jsonc"), string(text))
	old := filepath.Join(t.TempDir(), "between.endstate")
	if err := os.Rename(zipFolder(t, folder), old); err != nil {
		t.Fatal(err)
	}
	return old
}

// An engine without a list of left-out apps drops the list, and its next update takes the apps in again.
// So each command that writes a save with such an app gives it the version that this engine refuses, and
// a save without one has the version that every engine reads.
func TestASaveWithALeftOutAppHasTheVersionOfItsChoices(t *testing.T) {
	for _, between := range []bool{false, true} {
		t.Run(map[bool]string{false: "a file of this engine", true: "a file of a build between two releases"}[between], func(t *testing.T) {
			notes := winApp("winget", "Notes", "1")
			c := newPC(t, winApp("winget", "Paint", "3.1"), notes)
			want := func(what, path, version string) {
				t.Helper()
				if got := versionOf(t, path); got != version {
					t.Errorf("%s has version and form %s, want %s", what, got, version)
				}
			}
			shared, _ := c.made(CaptureFlags{Share: true, Only: "example-notes"})
			want("a file to share, which names no left-out app", shared, "1 <nil>")
			file := c.madeNow("", "winget:Example.Paint")
			want("the capture that leaves an app out", file, "3 1")
			if between {
				file = betweenReleases(t, file)
				want("the file of the earlier build", file, "1 <nil>")
			}
			c.keep(file)
			c.later()
			want("the kept copy", c.list().Newest.File, "3 1")
			c.wantLines("leftOut of the kept copy", leftOutLines(c.newest()), "winget:Example.Paint/ExamplePaint")

			c.switchOn(true)
			notes.version = "2"
			if look := c.refresh(SavesFlags{}); look.Save == nil {
				t.Fatalf("the daily look saved nothing: %+v", look)
			}
			want("the save of the daily look", c.list().Newest.File, "3 1")
			c.wantApps("the save of the daily look", c.has(), "winget Example.Notes 2")

			updated := c.madeNow(file)
			want("an update of the file", updated, "3 1")
			c.keep(updated)
			c.later()
			c.wantApps("the kept update", c.has(), "winget Example.Notes 2")

			back, _ := c.made(CaptureFlags{Update: true, Manifest: updated, Only: "winget:Example.Paint"})
			want("the update that takes the last left-out app in", back, "1 <nil>")
			c.keep(back)
			c.later()
			want("its kept copy", c.list().Newest.File, "1 <nil>")
			c.wantApps("its kept copy", c.has(), "winget Example.Notes 2", "winget Example.Paint 3.1")
		})
	}
}

// Each command that takes a save reads one that leaves an app out: with the version of this engine, in
// both forms, and with the version that a build between two releases gave it.
func TestEachCommandReadsASaveWithALeftOutApp(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// A file of the second form holds at least one config set, here one of no shipped module.
	second := filepath.Join(repo, "go-engine", "testdata", "config-generations", "bundles", "generation-v2")
	if err := os.CopyFS(base, os.DirFS(second)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(second, "manifest.jsonc"))
	var sets struct{ ConfigCaptures json.RawMessage }
	if err == nil {
		err = json.Unmarshal(manifest.StripJsoncComments(raw), &sets)
	}
	if err != nil {
		t.Fatal(err)
	}
	captures := `,"configCaptures":` + string(sets.ConfigCaptures)
	setup, export := filepath.Join(base, "setup.jsonc"), filepath.Join(base, "export")
	type run func() (any, *envelope.Error)
	profile := func(subcommand string) run {
		return func() (any, *envelope.Error) {
			return RunProfile(ProfileFlags{Subcommand: subcommand, Args: []string{setup}})
		}
	}
	commands := map[string]run{
		"plan":              func() (any, *envelope.Error) { return RunPlan(PlanFlags{Manifest: setup}) },
		"plan --target":     func() (any, *envelope.Error) { return RunPlan(PlanFlags{Manifest: setup, Target: "windows"}) },
		"apply":             func() (any, *envelope.Error) { return RunApply(ApplyFlags{Manifest: setup}) },
		"rebuild --dry-run": func() (any, *envelope.Error) { return RunRebuild(RebuildFlags{From: setup, DryRun: true}) },
		"restore --dry-run": func() (any, *envelope.Error) {
			return RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: true})
		},
		"verify":           func() (any, *envelope.Error) { return RunVerify(VerifyFlags{Manifest: setup}) },
		"profile validate": profile("validate"),
		"profile inspect":  profile("inspect"),
		"export-config": func() (any, *envelope.Error) {
			return RunExport(ExportFlags{Manifest: setup, Export: export})
		},
		"validate-export": func() (any, *envelope.Error) {
			return RunValidateExport(ValidateExportFlags{Manifest: setup, Export: export})
		},
	}
	for name, command := range commands {
		for shape, head := range map[string]string{
			"version 3 in form 1": `"version":3,"form":1`, "version 3 in form 2": `"version":3,"form":2` + captures,
			"version 1 of a build between": `"version":1`, "version 2 of a build between": `"version":2` + captures,
		} {
			t.Run(name+"/"+shape, func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
				t.Setenv("ENDSTATE_ROOT", repo)
				placeOnHostOS(t, "windows")
				if err := os.MkdirAll(export, 0o700); err != nil {
					t.Fatal(err)
				}
				write(t, setup, `{`+head+`,"apps":[],"leftOut":[{"source":"winget","ref":"Example.Paint","by":"person"}]}`)
				withMockDriver(&mockDriver{}, func() {
					data, envErr := command()
					if envErr != nil {
						t.Fatal(envErr)
					}
					answer, err := json.Marshal(data)
					if err != nil {
						t.Fatal(err)
					}
					if name == "profile validate" && !strings.Contains(string(answer), `"valid":true`) {
						t.Errorf("the check of the save answers %s", answer)
					}
					if strings.Contains(string(answer), "Example.Paint") {
						t.Errorf("the run acts on an app that is left out: %s", answer)
					}
				})
			})
		}
	}
}
