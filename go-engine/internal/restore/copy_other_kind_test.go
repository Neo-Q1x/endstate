package restore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The save can have a file where the computer has a folder, or the other way round. The preview and the run
// say so in the same words, and the run writes nothing.
func TestAFolderCopyStopsBeforeAFileAndAFolderWithOneName(t *testing.T) {
	for name, folderHere := range map[string]bool{"a folder here": true, "a file here": false} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			source, target := filepath.Join(dir, "configs", "app"), filepath.Join(dir, "target")
			write := func(path string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			saved, here := "z", filepath.Join("z", "mine")
			if !folderHere {
				saved, here = here, saved
			}
			write(filepath.Join(source, "a"))
			write(filepath.Join(source, saved))
			write(filepath.Join(target, here))
			var said []string
			for _, preview := range []bool{true, false} {
				result, err := RestoreCopy(RestoreAction{Type: "copy", Source: source, Target: target}, source, target, RestoreOptions{DryRun: preview, BackupDir: filepath.Join(dir, "backups")})
				if err != nil {
					t.Fatal(err)
				}
				if result.Status != "failed" || !strings.Contains(result.Error, filepath.Join(target, "z")) {
					t.Fatalf("preview %v: %s %q", preview, result.Status, result.Error)
				}
				said = append(said, result.Error)
			}
			if said[0] != said[1] {
				t.Errorf("the preview says %q, the run %q", said[0], said[1])
			}
			if _, err := os.Stat(filepath.Join(target, "a")); !os.IsNotExist(err) {
				t.Error("the run wrote a part")
			}
		})
	}
}
