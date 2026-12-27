// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package configrestore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/migration"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A set reads its files into memory. One over the limits stops the set before anything is written.
func TestMaterializeRefusesASettingsFileOverTheLimits(t *testing.T) {
	before := maxCopiedFile
	t.Cleanup(func() { maxCopiedFile = before })
	maxCopiedFile = 10
	lines := strings.Repeat("a=1\n", configdoc.SavedLines.Values+1)
	for _, test := range []struct{ kind, source, saved, own, large string }{
		{"merge-json", "saved", `{"a":[` + strings.Repeat("1,", configdoc.SavedJSON.Values) + `1]}`, `{}`, "saved"},
		{"merge-json", "saved", `{}`, `{"a":[` + strings.Repeat("1,", configdoc.OwnJSON.Values) + `1]}`, "own"},
		{"merge-ini", "saved", lines, "", "saved"},
		{"append", "saved", lines, "", "saved"},
		{"copy", "saved", "12345678901", "", "saved"},
		{"copy", "folder", "12345678901", "", "saved"},
	} {
		stage, host := t.TempDir(), t.TempDir()
		saved, target := filepath.Join(stage, "saved"), "own"
		if test.source == "folder" {
			saved, target = filepath.Join(stage, "folder", "saved"), "folder"
		}
		writeTestFile(t, saved, test.saved)
		writeTestFile(t, filepath.Join(host, "own"), test.own)
		_, err := Materialize(context.Background(), Request{
			Stage: &migration.StageResult{Root: stage, TargetGeneration: "g2"},
			Plan: testPlan(host, modules.GenerationDef{ID: "g2", Restore: []modules.RestoreDef{
				{Type: test.kind, Source: test.source, Target: instancePath(target)},
			}}),
		})
		if got, want := configdoc.TooLargeText(err), test.large+" is too large to be set up, so nothing was changed."; got != want {
			t.Errorf("%s of %s: %q, %v", test.kind, test.source, got, err)
		}
		if got, _ := os.ReadFile(filepath.Join(host, "own")); string(got) != test.own {
			t.Errorf("%s: the target changed", test.kind)
		}
	}
}

// A merge that is refused stops the set before anything is written.
func TestMaterializeRefusesAnINIFileThatCannotBeToldApart(t *testing.T) {
	const own = "[a]\nk=1\n  red:1\n"
	stage, host := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(stage, "saved"), "[a]\nk=2\n")
	writeTestFile(t, filepath.Join(host, "own"), own)
	got, err := Materialize(context.Background(), Request{
		Stage: &migration.StageResult{Root: stage, TargetGeneration: "g2"},
		Plan: testPlan(host, modules.GenerationDef{ID: "g2", Restore: []modules.RestoreDef{
			{Type: "merge-ini", Source: "saved", Target: instancePath("own")},
		}}),
	})
	if err == nil || got != nil || CodeOf(err) != CodeMaterialization {
		t.Errorf("got %+v, %v", got, err)
	}
	files, _ := os.ReadDir(host)
	if left, _ := os.ReadFile(filepath.Join(host, "own")); string(left) != own || len(files) != 1 {
		t.Errorf("the target changed: %q, %v", left, files)
	}
}
