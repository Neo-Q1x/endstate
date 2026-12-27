//go:build !windows

package commands

import (
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A path that the engine has expanded can have a dollar sign in it, as in the name of a home folder. It still
// belongs to its module, and the same text as a pattern is another place.
func TestAnExpandedPlaceKeepsItsModule(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a$HOME")
	t.Setenv("HOME", home)
	m := &modules.Module{ID: "apps.a", Restore: []modules.RestoreDef{{Type: "copy", Source: "./payload/apps/a/a.json", Target: "~/a.json"}}}
	owners := newRestoreEntryOwners(map[string]*modules.Module{m.ID: m}, filepath.Join(t.TempDir(), "setup.jsonc"), "")
	entry := manifest.RestoreEntry{Type: "copy", Source: "./configs/a/a.json", Target: filepath.Join(home, "a.json"), FromModule: m.ID}
	if got := owners.owner(entry); got != "" {
		t.Errorf("the pattern belongs to %q", got)
	}
	entry.TargetExpanded = true
	if got := owners.owner(entry); got != m.ID {
		t.Errorf("the path belongs to %q", got)
	}
}
