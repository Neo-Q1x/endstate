// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// savedRowOf gives the uninstall entry and the version that save has for the package ref.
func savedRowOf(save *manifest.Manifest, ref string) string {
	for _, app := range keptContent(save).Apps {
		if app.Ref == ref {
			return app.Source + " " + app.Key + " " + app.Version
		}
	}
	return "no row"
}

// The row of a package has the uninstall entry and the version that its package manager gave. While the
// manager gives no answer, the uninstall list can show the program with another entry and version. No
// step takes them from there: the row keeps what the manager said last, and gets the new ones with the
// next answer of the manager.
func TestAPackageKeepsTheEntryAndVersionThatItsManagerGave(t *testing.T) {
	const ref, first, next = "Example.Tool.3.11", "winget T311 3.11.0", "winget T311b 3.11.1"
	for _, step := range []string{"a save by hand", "the daily look", "an update of the save"} {
		t.Run(step, func(t *testing.T) {
			c, older, _, _ := toolWorld(t)
			if got := savedRowOf(c.newest(), ref); got != first {
				t.Fatalf("the first save has %q, want %q", got, first)
			}
			c.fails["winget"] = errors.New("no answer")
			older.key, older.name, older.version = "T311b", "Example Tool 3.11.1", "3.11.1"
			c.later()
			switch step {
			case "a save by hand":
				c.saveByHand("")
			case "the daily look":
				c.switchOn(true)
				c.refresh(SavesFlags{})
			case "an update of the save":
				_, save, _ := c.updateNow()
				if got := savedRowOf(save, ref); got != first {
					t.Errorf("the updated file has %q, want %q: Winget gave no answer", got, first)
				}
			}
			if got := savedRowOf(c.newest(), ref); got != first {
				t.Errorf("after %s the save has %q, want %q: Winget gave no answer", step, got, first)
			}
			t.Logf("CONFIRMED | %s | silent | %s", step, savedRowOf(c.newest(), ref))

			clear(c.fails)
			c.later()
			c.saveByHand("")
			if got := savedRowOf(c.newest(), ref); got != next {
				t.Errorf("after the answer of Winget the save has %q, want %q", got, next)
			}
			t.Logf("CONFIRMED | %s | answers | %s", step, savedRowOf(c.newest(), ref))
		})
	}
}
