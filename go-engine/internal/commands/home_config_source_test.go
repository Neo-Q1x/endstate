// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/state"
)

func TestTheHomeConfigurationCanBeNamedWithAVariable(t *testing.T) {
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DEMO", home)
	if err := os.WriteFile(filepath.Join(home, "home.nix"), []byte("{ }"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"~/home.nix", "$DEMO/home.nix"} {
		setup := &manifest.Manifest{HomeManager: &manifest.HomeManagerConfig{Config: path}}
		_, generated, err := resolveHomeFlake(ApplyFlags{Manifest: filepath.Join(t.TempDir(), "manifest.jsonc"), EnableRestore: true}, setup)
		if err != nil {
			t.Errorf("%s: %+v", path, err)
			continue
		}
		if err := generated.Remove(state.StateDir()); err != nil {
			t.Error(err)
		}
	}
}
