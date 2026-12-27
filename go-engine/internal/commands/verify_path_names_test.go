// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// A check names a folder in the same ways as a restore entry names its target, and `verify` and the end
// of a rebuild find it.
func TestAChecksFolderIsFoundByItsName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("EXAMPLE_FOLDER", home)
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	for _, folder := range []string{"there", "Example Studio 2024 [x64]"} {
		if err := os.Mkdir(filepath.Join(home, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The name of a folder can have a version, as in the path of a manual app.
	wantPass := []string{"~/there", "$EXAMPLE_FOLDER/there", "~/Example Studio *", "~/Example Studio 202? [x64]"}
	wantFail := []string{"~/missing", "$EXAMPLE_FOLDER/missing", "~/Another Studio *", "~/Example Studio 202? [x86]"}
	if runtime.GOOS == "windows" {
		wantPass = append(wantPass, `%EXAMPLE_FOLDER%\there`)
		wantFail = append(wantFail, `%EXAMPLE_FOLDER%\missing`)
	}
	setup := manifest.Manifest{Version: 1, Name: "folders", Apps: []manifest.App{}}
	for _, path := range append(wantPass, wantFail...) {
		setup.Verify = append(setup.Verify, manifest.VerifyEntry{Type: "file-exists", Path: path})
	}
	content, err := json.Marshal(setup)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "folders.jsonc")
	if err := os.WriteFile(file, content, 0o644); err != nil {
		t.Fatal(err)
	}

	check := func(command string, result interface{}) {
		t.Helper()
		if got := result.(*VerifyResult); got.Summary.Pass != len(wantPass) || got.Summary.Fail != len(wantFail) {
			t.Errorf("%s: %+v, %+v", command, got.Summary, got.Results)
		}
	}
	withMockDriver(&mockDriver{}, func() {
		result, err := RunVerify(VerifyFlags{Manifest: file})
		if err != nil {
			t.Fatal(err)
		}
		check("verify", result)
		if result, err = RunRebuild(RebuildFlags{From: file, Confirm: true}); err != nil {
			t.Fatal(err)
		}
		check("rebuild", result.(*RebuildResult).Verify)
	})
}
