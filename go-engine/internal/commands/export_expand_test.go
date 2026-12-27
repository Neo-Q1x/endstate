// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunExport_FindsATargetInAFolderNamedLikeAVariable(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a$ENDSTATE_TEST_BC")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "x"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("ENDSTATE_TEST_H", home)
	targets := []string{"$ENDSTATE_TEST_H/x", "${ENDSTATE_TEST_H}/x"}
	if runtime.GOOS == "windows" {
		targets = append(targets, "%ENDSTATE_TEST_H%/x")
	}
	for _, target := range targets {
		manifest := writeTempManifest(t, `{ "version": 1, "name": "demo", "apps": [],
  "restore": [{ "type": "copy", "source": "./configs/x", "target": "`+target+`" }] }`)
		result, envErr := RunExport(ExportFlags{Manifest: manifest})
		if envErr != nil {
			t.Fatalf("RunExport: %+v", envErr)
		}
		data := result.(*ExportData)
		if saved, err := os.ReadFile(filepath.Join(data.ExportPath, "configs", "x")); string(saved) != "content" {
			t.Errorf("%s: %d exported, content %q, %v", target, data.ExportCount, saved, err)
		}
	}
}
