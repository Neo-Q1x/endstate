// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package nix

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// The files for Home Manager are found as the source of a restore entry is: with variables and "~". A
// staged file is found already, so a "$" in its name is a part of the name.
func TestTheFilesForHomeManagerCanBeNamedWithAVariable(t *testing.T) {
	home, setup, staged := filepath.Join(t.TempDir(), "$DEMO"), t.TempDir(), filepath.Join(t.TempDir(), "$DEMO")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DEMO", "other")
	t.Setenv("FILES", home)
	before := homeIdentityFn
	homeIdentityFn = func() (HomeIdentity, error) {
		return HomeIdentity{Username: "demo", HomeDir: home, StateVersion: "24.05"}, nil
	}
	defer func() { homeIdentityFn = before }()
	for path, text := range map[string]string{
		filepath.Join(home, "a.conf"): "of home", filepath.Join(home, "home.nix"): "{ }",
		filepath.Join(setup, "a.conf"): "of setup", filepath.Join(staged, "a.conf"): "staged",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for source, want := range map[string]string{
		"~/a.conf": "of home", "$FILES/a.conf": "of home", "${FILES}/a.conf": "of home",
		"./a.conf": "of setup", "a.conf": "of setup",
	} {
		t.Run(source, func(t *testing.T) {
			settings := &manifest.HomeManagerSettings{Files: map[string]string{".demo": source}}
			generated, err := GenerateHomeFlakeFromSettings(t.TempDir(), settings, setup, nil)
			if err != nil {
				t.Fatal(err)
			}
			wantStaged(t, generated, ".demo", want)

			generated, err = GenerateHomeFlakeWithPlacements(t.TempDir(), settings, setup,
				[]HomeFilePlacement{{Source: filepath.Join(staged, "a.conf"), Target: filepath.Join(home, ".staged")}},
				"$FILES/home.nix", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			wantStaged(t, generated, ".demo", want)
			wantStaged(t, generated, ".staged", "staged")
			if settings.Files[".demo"] != source {
				t.Errorf("the setup now says %q", settings.Files[".demo"])
			}
		})
	}
	if _, err := GenerateHomeFlake(t.TempDir(), HomeSource(setup, "~/home.nix"), nil); err != nil {
		t.Error(err)
	}
}

func wantStaged(t *testing.T, home GeneratedHome, target, want string) {
	t.Helper()
	sum := sha256.Sum256([]byte(target))
	got, err := os.ReadFile(filepath.Join(filepath.Dir(home.Module()), "files", hex.EncodeToString(sum[:])))
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q, want %q: %v", target, got, want, err)
	}
}
