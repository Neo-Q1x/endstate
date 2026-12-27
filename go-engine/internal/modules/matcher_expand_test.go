// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A folder with a "$" in its name is found through a variable, by its name and by a wildcard.
func TestAPathOfAModuleIsFoundInAFolderNamedLikeAVariable(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a$ENDSTATE_TEST_BC")
	if err := os.MkdirAll(filepath.Join(home, "app 1"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("ENDSTATE_TEST_H", home)
	for _, start := range hostVariable("ENDSTATE_TEST_H") {
		for name, want := range map[string]bool{"/app 1": true, "/app*": true, "/other": false} {
			if got := pathExistsOnHost(start + name); got != want {
				t.Errorf("pathExistsOnHost(%q) = %v, want %v", start+name, got, want)
			}
		}
	}
}

// hostVariable gives each form of a variable that a path has on this system.
func hostVariable(name string) []string {
	forms := []string{"$" + name, "${" + name + "}"}
	if runtime.GOOS == PlatformWindows {
		forms = append(forms, "%"+name+"%")
	}
	return forms
}
