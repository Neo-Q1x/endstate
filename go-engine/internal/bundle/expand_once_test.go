// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A capture reads the folder that a variable names, also when that name has a "$" in it.
func TestCaptureTakesAValueOnce(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a$ENDSTATE_TEST_BC")
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("ENDSTATE_TEST_H", home)
	t.Setenv("ENDSTATE_TEST_NAME", "b$ENDSTATE_TEST_BC")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := filepath.Join(home, "x")
	texts := []string{"$ENDSTATE_TEST_H/x", "${ENDSTATE_TEST_H}/x", "~/x"}
	named := []string{"~/$ENDSTATE_TEST_NAME/x"}
	if runtime.GOOS == "windows" {
		texts = append(texts, "%ENDSTATE_TEST_H%/x")
		named = append(named, "~/%ENDSTATE_TEST_NAME%/x")
	}
	for _, text := range texts {
		if got := filepath.Clean(expandPath(text)); got != want {
			t.Errorf("expandPath(%q) = %q, want %q", text, got, want)
		}
	}
	for _, text := range named {
		if got, err := hostTarget(text, modules.ConfigInstance{}); err != nil || got != filepath.Join(home, "b$ENDSTATE_TEST_BC", "x") {
			t.Errorf("hostTarget(%q) = %q, %v", text, got, err)
		}
	}
	// What an app instance brings is text too.
	instance := modules.ConfigInstance{ID: "c$ENDSTATE_TEST_BC"}
	if got, err := hostTarget("~/${instance.id}/x", instance); err != nil || got != filepath.Join(home, "c$ENDSTATE_TEST_BC", "x") {
		t.Errorf("hostTarget with an instance = %q, %v", got, err)
	}
}
