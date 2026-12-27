// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
)

// A saved file without any setting leaves the file of the recipient as it is, and one with a
// setting changes only that line.
func TestAShareKeepsTheRecipientsINI(t *testing.T) {
	const own = "; mine\r\n[app]\r\nhotkey=ctrl+k\r\ntheme=light\r\n"
	for content, want := range map[string]string{
		"":                                    own,
		"\r\n":                                own,
		"; defaults\r\n# theme = light\r\n":   own,
		"\xff\xfe;\x00k\x00=\x00":             own,
		"[app]\r\n":                           own,
		"[app]\r\n; theme = dark\r\n[more]\n": own,
		"[app]\ntheme=dark\n":                 strings.Replace(own, "light", "dark", 1),
	} {
		root := t.TempDir()
		source, target := filepath.Join(root, "configs", "one.ini"), filepath.Join(t.TempDir(), "one.ini")
		if err := os.Mkdir(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		for path, text := range map[string]string{source: content, target: own} {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		entry := bundle.PreferMergeForShare([]manifest.RestoreEntry{{Type: "copy", Source: "./configs/one.ini", Target: target}}, root)[0]
		results, err := restore.RunRestore([]restore.RestoreAction{{Type: entry.Type, Source: entry.Source, Target: target, Backup: entry.Backup}},
			restore.RestoreOptions{ManifestDir: root, BackupDir: t.TempDir(), RunID: "run"}, nil)
		if err != nil || len(results) != 1 || results[0].Status == "failed" {
			t.Fatalf("%q: %+v, %v", content, results, err)
		}
		if got, _ := os.ReadFile(target); string(got) != want {
			t.Errorf("%q as %s: the file is %q, want %q", content, entry.Type, got, want)
		}
	}
}
