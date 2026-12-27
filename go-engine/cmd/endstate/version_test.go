// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/config"
)

func TestVersionIsPrinted(t *testing.T) {
	want := config.ReadVersion(config.ResolveRepoRoot())
	for _, line := range []string{"version", "--version", "Version", "--debug-cli --version"} {
		var stdout, stderr bytes.Buffer
		if code := runCLI(strings.Fields(line), &stdout, &stderr); code != 0 || stdout.String() != "endstate "+want+"\n" {
			t.Errorf("%s: code = %d, stdout = %q, stderr = %q", line, code, stdout.String(), stderr.String())
		}
	}
	for _, line := range []string{"version --json", "--version --json", "--json --version"} {
		var stdout, stderr bytes.Buffer
		code := runCLI(strings.Fields(line), &stdout, &stderr)
		var got struct {
			Command    string
			CLIVersion string
			Success    bool
			Data       struct{ Version string }
		}
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Errorf("%s: %v in %q", line, err, stdout.String())
			continue
		}
		if code != 0 || !got.Success || got.Command != "version" || got.CLIVersion != want || got.Data.Version != want {
			t.Errorf("%s: code = %d, envelope %+v, want version %s", line, code, got, want)
		}
	}
}

// --version asks a question of its own. With a command it is a stray option, and with --help
// the person asks for the help.
func TestVersionIsNoOptionOfACommand(t *testing.T) {
	if flag := unusableFlag(parseArgs([]string{"apply", "--manifest", "example.jsonc", "--version"})); flag != "--version" {
		t.Errorf("apply --version: refused %q", flag)
	}
	for line, want := range map[string]string{"": usageText, "--help": usageText, "--help --version": commandUsage("version"), "version --help": commandUsage("version")} {
		var stdout, stderr bytes.Buffer
		if code := runCLI(strings.Fields(line), &stdout, &stderr); code != 0 || stdout.String() != want {
			t.Errorf("%q: code = %d, stdout = %q", line, code, stdout.String())
		}
	}
	if !strings.Contains(usageText, "\n  version ") || !strings.Contains(usageText, "--version ") || commandUsage("version") == usageText {
		t.Error("the usage text misses the version")
	}
}
