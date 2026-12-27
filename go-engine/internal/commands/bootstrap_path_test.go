// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/realizer/nix"
)

func TestBootstrapGivesTheLineThatPutsEndstateOnThePath(t *testing.T) {
	add := func(files string) string {
		return `(l='export PATH="$HOME/.local/bin:$PATH"'; for f in ` + files + `; do grep -qsxF "$l" "$f" || printf '\n%s\n' "$l" >> "$f"; done)`
	}
	const own = `export PATH="$HOME/.local/bin:$PATH"` + "\n"
	const zsh = `"${ZDOTDIR:-$HOME}"/.zshrc "${ZDOTDIR:-$HOME}"/.zprofile`
	const fish = `fish_add_path "$HOME/.local/bin"`
	const variables = ".config/fish/fish_variables"
	for name, tc := range map[string]struct {
		goos, shell string
		there       map[string]string
		want        string
		typed       bool
	}{
		"zsh on a Mac":                {"darwin", "/bin/zsh", nil, add(zsh), false},
		"a Mac that names no shell":   {"darwin", "", nil, add(zsh), false},
		"zsh, typed":                  {"darwin", "/bin/zsh", map[string]string{".zshrc": own, ".zprofile": own}, add(zsh), true},
		"bash on a Mac":               {"darwin", "/bin/bash", nil, add("~/.bashrc ~/.bash_profile"), false},
		"bash on a Mac with a file":   {"darwin", "/bin/bash", map[string]string{".profile": ""}, add("~/.bashrc ~/.profile"), false},
		"bash on Linux":               {"linux", "/usr/bin/bash", nil, add("~/.bashrc ~/.profile"), false},
		"bash on Linux with a file":   {"linux", "/usr/bin/bash", map[string]string{".bash_profile": "", ".profile": ""}, add("~/.bashrc ~/.bash_profile"), false},
		"bash, in one file only":      {"linux", "/usr/bin/bash", map[string]string{".bashrc": own}, add("~/.bashrc ~/.profile"), false},
		"bash, typed":                 {"linux", "/usr/bin/bash", map[string]string{".bashrc": "a\n" + own, ".profile": own}, add("~/.bashrc ~/.profile"), true},
		"bash, a comment is no line":  {"linux", "/usr/bin/bash", map[string]string{".bashrc": "# " + own, ".profile": own}, add("~/.bashrc ~/.profile"), false},
		"fish":                        {"linux", "/usr/bin/fish", nil, fish, false},
		"fish, typed":                 {"linux", "/usr/bin/fish", map[string]string{variables: "SETUVAR fish_user_paths:/home/person/\\x2elocal/bin\n"}, fish, true},
		"fish, another folder":        {"linux", "/usr/bin/fish", map[string]string{variables: "SETUVAR fish_user_paths:/home/person/bin\n"}, fish, false},
		"another shell":               {"darwin", "/bin/tcsh", nil, "", false},
		"a Linux that names no shell": {"linux", "", nil, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("ZDOTDIR", "")
			t.Setenv("XDG_CONFIG_HOME", "")
			for file, text := range tc.there {
				file = filepath.Join(home, file)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got, typed := pathLine(tc.goos, tc.shell, home); got != tc.want || typed != tc.typed {
				t.Errorf("the line is %s, typed %v\nwant %s, %v", got, typed, tc.want, tc.typed)
			}
		})
	}
}

// The programs from Nix are links in the same folder, so the note of an apply has the same line.
func TestAnApplyGivesThePathLineForItsPrograms(t *testing.T) {
	home, _ := setupUnixHome(t)
	bin := filepath.Join(home, ".local", "bin")
	note := func() string {
		for _, w := range profileWarnings(&nix.Backend{Profile: filepath.Join(home, "profile")}, true) {
			if w.Code == "user_bin_not_on_path" {
				return w.Message
			}
		}
		return ""
	}
	for shell, want := range map[string]string{"/usr/bin/fish": "`fish_add_path \"$HOME/.local/bin\"`", "/bin/ash": "Add ~/.local/bin to the PATH of your shell"} {
		t.Setenv("SHELL", shell)
		if got := note(); !strings.Contains(got, want) {
			t.Errorf("with %s the note is %q, want %q in it", shell, got, want)
		}
	}
	t.Setenv("SHELL", "/usr/bin/bash")
	for _, file := range []string{".bashrc", ".profile"} {
		if err := os.WriteFile(filepath.Join(home, file), []byte("\n"+pathExport+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := note(); got != "" {
		t.Errorf("the line is in the files, and the note is %q", got)
	}
	t.Setenv("SHELL", "/bin/ash")
	t.Setenv("PATH", bin+"/:/usr/bin")
	if got := note(); got != "" {
		t.Errorf("the folder is on the PATH, and the note is %q", got)
	}
}
