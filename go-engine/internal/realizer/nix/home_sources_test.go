// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package nix

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/safepath"
)

func TestFilesForHomeManagerAreOrdinaryFilesWithinOneLimit(t *testing.T) {
	folder := t.TempDir()
	for name, content := range map[string]string{"small": "small", "big": strings.Repeat("a", 8<<20)} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(folder, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("small", filepath.Join(folder, "link")); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		count          int
		source, config string
		want           error
	}{
		"a link to a file":                {1, "link", "link", nil},
		"at the limit":                    {8, "big", "", nil},
		"over the limit":                  {60, "big", "", ErrHomeSourcesTooLarge},
		"over it with the configuration":  {8, "big", "small", ErrHomeSourcesTooLarge},
		"never ends":                      {1, "/dev/zero", "", safepath.ErrUnsafePath},
		"a configuration that never ends": {0, "", "/dev/zero", safepath.ErrUnsafePath},
		"a pipe without a writer":         {1, "pipe", "", safepath.ErrUnsafePath},
		"a folder":                        {1, ".", "", safepath.ErrUnsafePath},
	} {
		files := map[string]string{}
		for i := range test.count {
			files[fmt.Sprint("~/", i)] = test.source
		}
		_, err := GenerateHomeFlakeWithPlacements(t.TempDir(), &manifest.HomeManagerSettings{Files: files}, folder, nil, test.config, nil, nil)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
	if _, err := GenerateHomeFlake(t.TempDir(), "/dev/zero", nil); !errors.Is(err, safepath.ErrUnsafePath) {
		t.Errorf("only a configuration: %v", err)
	}
}
