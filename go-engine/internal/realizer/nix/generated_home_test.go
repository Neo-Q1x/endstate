// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package nix

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAGeneratedHomeRemovesOnlyItsOwnFolder(t *testing.T) {
	base := t.TempDir()
	stateDir := filepath.Join(base, "C#")
	home, err := writeHomeFlake(stateDir, []byte("{ ... }: {}\n"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := (GeneratedHome{}).Remove(stateDir); err == nil {
		t.Error("an empty value was removed")
	}
	for _, other := range []string{base, filepath.Join(base, "C"), ""} {
		if err := home.Remove(other); err == nil {
			t.Errorf("a folder outside of %q was removed", other)
		}
	}
	if _, err := os.Stat(home.Module()); err != nil {
		t.Fatal(err)
	}
	if err := home.Remove(stateDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(home.dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(home.dir)); err != nil {
		t.Errorf("the folder above it: %v", err)
	}
}

func TestAnAddressKeepsTheNamesOfItsFolder(t *testing.T) {
	for dir, want := range map[string]string{
		"/state/home-manager/me/generated-1": "/state/home-manager/me/generated-1",
		"/a b/C#/50%/why?/é":                 "/a%20b/C%23/50%25/why%3F/%C3%A9",
	} {
		if got := filepath.ToSlash(escapeFlakePath(filepath.FromSlash(dir))); got != want {
			t.Errorf("%q: %q, want %q", dir, got, want)
		}
	}
}
