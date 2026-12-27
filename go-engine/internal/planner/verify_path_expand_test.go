// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestExpandVerifyPath_TakesAValueOnce(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a$ENDSTATE_TEST_BC")
	t.Setenv("ENDSTATE_TEST_BC", "wrong")
	t.Setenv("ENDSTATE_TEST_H", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	texts := []string{"$ENDSTATE_TEST_H/x", "${ENDSTATE_TEST_H}/x", "${home}/x"}
	if runtime.GOOS == "windows" {
		texts = append(texts, "%ENDSTATE_TEST_H%/x")
	}
	for _, text := range texts {
		if got, want := filepath.Clean(ExpandVerifyPath(text)), filepath.Join(home, "x"); got != want {
			t.Errorf("ExpandVerifyPath(%q) = %q, want %q", text, got, want)
		}
	}
}
