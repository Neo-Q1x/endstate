// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/saves"
)

// movedHere is a computer whose save has apps of another system: the person moved to it and brought their
// save along. Each file that they make is a minute later than the one before.
type movedHere struct {
	savesComputer
	now   *time.Time
	other string // the system that the apps are from
}

func movedTo(t *testing.T, goos string) *movedHere {
	t.Helper()
	if goos == "windows" {
		c := newPC(t, winApp("winget", "Notes", "2.5"), winApp("msstore", "Player", "5"))
		c.now = savesDay.Add(time.Hour)
		return &movedHere{c.savesComputer, &c.now, "linux"}
	}
	c := &movedHere{savesComputer: newSavesComputer(t, goos), now: new(time.Time), other: "windows"}
	*c.now = savesDay.Add(time.Hour)
	withPackageManagerLock(t, filepath.Join(t.TempDir(), "package-managers.lock"))
	recordLinux(t)
	was := savesNowFn
	t.Cleanup(func() { savesNowFn = was })
	savesNowFn = func() time.Time { return *c.now }
	return c
}

// app is an app that only the other system can install, as source saw it there.
func (c *movedHere) app(id, source string) manifest.App {
	app := manifest.App{ID: id, DisplayName: "Example Viewer", SeenSource: source, SeenVersion: "2"}
	switch {
	case strings.EqualFold(source, "uninstall_list"):
		app.Fingerprint = &manifest.InstallFingerprint{Publisher: "Example"} // no key: an edited save
	case strings.HasPrefix(source, "nix"):
		app.Refs = map[string]string{"linux": "github:NixOS/nixpkgs/0123456789abcdef0123456789abcdef01234567#viewer"}
	case c.other == "windows":
		app.Driver, app.Refs = "winget", map[string]string{"windows": "Example.Viewer"}
	default:
		app.Driver, app.Refs = "flatpak", map[string]string{"linux": "org.example.Viewer"}
	}
	return app
}

// managerOf is the package manager of the other system for the apps of these tests.
var managerOf = map[string]string{"linux": "winget", "windows": "flatpak"}

// seenBy are the ways in which a save on goos can name the source of such an app.
func seenBy(goos string) map[string]string {
	manager := managerOf[goos]
	ways := map[string]string{
		"its package manager":             manager,
		"no source":                       "",
		"a source in capitals":            strings.ToUpper(manager[:1]) + manager[1:],
		"the uninstall list, without key": "uninstall_list",
	}
	if goos == "windows" { // the other system is Linux
		ways["Nix"], ways["the Nix profile of the user"] = "nix", "nix_user"
	}
	return ways
}

// made is a file that the person makes now.
func (c *movedHere) made(flags CaptureFlags) (string, *manifest.Manifest) {
	c.Helper()
	path, _ := seenCapture(c.T, flags)
	path = captureOutputPathForTest(path)
	at := bundle.AppChanges{Record: map[string]json.RawMessage{"captured": json.RawMessage(fmt.Sprintf("%q", c.now.Format(time.RFC3339)))}}
	if err := bundle.ReplaceApps(path, path, at); err != nil {
		c.Fatal(err)
	}
	*c.now = c.now.Add(time.Minute)
	save, err := manifest.LoadManifestOrBundle(path)
	if err != nil {
		c.Fatal(err)
	}
	if save.ComputerID != "" {
		c.id = save.ComputerID // the files that the test writes are of the computer of this capture
	}
	return path, save
}

// update brings the save that counts up to date, and leaves out what leaveOut names.
func (c *movedHere) update(leaveOut string) (string, *manifest.Manifest) {
	c.Helper()
	return c.made(CaptureFlags{Update: true, Manifest: c.list().CompareWith.File, Exclude: leaveOut})
}

// look is the daily save.
func (c *movedHere) look() string {
	c.Helper()
	on := true
	if err := keptSavesFn().SetSwitches(saves.Switches{SaveChanges: &on}); err != nil {
		c.Fatal(err)
	}
	answer, err := RunSaves(SavesFlags{Subcommand: "refresh"})
	if err != nil {
		c.Fatalf("refresh: %+v", err)
	}
	*c.now = c.now.Add(time.Minute)
	return answer.(*SavesRefresh).Status
}

// rows counts the apps of save that the other system installs as the viewer.
func (c *movedHere) rows(save *manifest.Manifest) (n int) {
	for _, app := range save.Apps {
		if app.DisplayName == "Example Viewer" {
			n++
		}
	}
	return n
}

// outNames gives each name that save leaves an app out by, as "source:ref".
func outNames(save *manifest.Manifest) (names []string) {
	for _, entry := range save.LeftOut {
		for _, name := range entry.Names() {
			names = append(names, name.Source+":"+name.Ref)
		}
	}
	slices.Sort(names)
	return names
}

// stays says that save leaves the viewer out and does not have it, and that no entry names an app by
// nothing, or by the ID that a file gave its row.
func (c *movedHere) stays(what string, save *manifest.Manifest, id string, entries int) {
	c.Helper()
	if c.rows(save) != 0 || len(save.LeftOut) != entries {
		c.Errorf("%s has the viewer %d times and leaves out %q, want it left out and not saved", what, c.rows(save), outNames(save))
	}
	// The source of an entry says what its reference is. Only these four name an app by an ID: the one
	// that a capture detected it under, or with by_hand the ID of its row, when the save has nothing else.
	// Each name says who gave it, and the person took the viewer out.
	for _, entry := range save.LeftOut {
		for i, name := range entry.Names() {
			if name.By != manifest.ByPerson && (i == 0 || name.By != manifest.BySource) {
				c.Errorf("%s has %s:%s with %q for who gave it, want the person for the first name of an entry and a source for the others", what, name.Source, name.Ref, name.By)
			}
		}
	}
	byID := []string{"by_hand", "nix", "nix_user", "other"}
	for _, name := range outNames(save) {
		source, ref, _ := strings.Cut(name, ":")
		if ref == "" || source == "" || source != strings.ToLower(source) || strings.EqualFold(ref, id) && !slices.Contains(byID, source) {
			c.Errorf("%s leaves out %q: an entry without a reference, with a source in capitals, or with the ID of a row under the name of a package manager", what, outNames(save))
		}
	}
}

// The person leaves an app of the other system out of an update and keeps the file. The app stays out of
// the kept save, of the save after the next look and of the one after the next update, and its entry names
// it by the reference that it has.
func TestAnAppOfAnotherSystemThatThePersonLeavesOutStaysOut(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		for how, source := range seenBy(goos) {
			t.Run(goos+", seen by "+how, func(t *testing.T) {
				c := movedTo(t, goos)
				first, mine := c.made(CaptureFlags{})
				c.keep(first)
				c.keep(c.file("moved", 3, saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), c.app("viewer", source))}, nil))
				if n := c.rows(c.newest()); n != 1 {
					t.Fatalf("the save that came along has the viewer %d times", n)
				}
				*c.now = savesDay.Add(4 * time.Hour)

				path, file := c.update("viewer")
				t.Logf("the file leaves out %q", outNames(file))
				c.stays("the file", file, "viewer", 1)
				kept := c.keep(path)
				t.Logf("the kept save leaves out %q; notChecked %+v", outNames(c.newest()), kept.NotChecked)
				c.stays("the kept save", c.newest(), "viewer", 1)
				t.Logf("the look says %s and the save leaves out %q", c.look(), outNames(c.newest()))
				c.stays("the save after a look", c.newest(), "viewer", 1)
				path, _ = c.update("")
				c.keep(path)
				c.stays("the save after the next update", c.newest(), "viewer", 1)
				path, _ = c.made(CaptureFlags{})
				c.keep(path)
				t.Logf("the save after a new capture has the viewer %d times and leaves out %q", c.rows(c.newest()), outNames(c.newest()))
				c.stays("the save after a new capture", c.newest(), "viewer", 1)
			})
		}
	}
}

// A file that has the app again takes it in again: the kept save has it once, and no longer leaves it out.
func TestAnAppOfAnotherSystemThatThePersonTakesBackIsNotLeftOutToo(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		for how, source := range seenBy(goos) {
			t.Run(goos+", seen by "+how, func(t *testing.T) {
				c := movedTo(t, goos)
				first, mine := c.made(CaptureFlags{})
				c.keep(first)
				with := saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), c.app("viewer", source))}
				c.keep(c.file("moved", 3, with, nil))
				*c.now = savesDay.Add(4 * time.Hour)
				path, _ := c.update("viewer")
				c.keep(path)

				c.keep(c.file("again", 6, with, nil))
				save := c.newest()
				t.Logf("the save has the viewer %d times and leaves out %q", c.rows(save), outNames(save))
				if c.rows(save) != 1 || len(save.LeftOut) != 0 {
					t.Errorf("the save has the viewer %d times and leaves out %q, want it saved once and not left out", c.rows(save), outNames(save))
				}
			})
		}
	}
}

// The ID of such an app can be the one that this computer gives an app of its own. Saves by hand, in turn
// a new capture and an update that both leave out that ID, never have the app of the other system twice,
// and not at all once an update left it out.
func TestAnAppOfAnotherSystemWithAnIDOfThisComputerIsSavedOnce(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		for how, source := range seenBy(goos) {
			t.Run(goos+", seen by "+how, func(t *testing.T) {
				c := movedTo(t, goos)
				first, mine := c.made(CaptureFlags{})
				c.keep(first)
				id := mine.Apps[0].ID
				c.keep(c.file("moved", 3, saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps[1:]), c.app(id, source))}, nil))
				*c.now = savesDay.Add(4 * time.Hour)

				var counts []int
				out := false
				for n := range 5 {
					var path string
					if n%2 == 0 {
						path, _ = c.made(CaptureFlags{Exclude: id})
					} else {
						path, _ = c.update(id)
					}
					c.keep(path)
					save := c.newest()
					counts = append(counts, c.rows(save))
					if c.rows(save) > 1 || out && c.rows(save) > 0 {
						t.Errorf("save %d has the app of the other system %d times and leaves out %q", n+1, c.rows(save), outNames(save))
					}
					out = out || n%2 == 1
				}
				t.Logf("the five saves have it %v times; the last one leaves out %q", counts, outNames(c.newest()))
			})
		}
	}
}

// Two rows of a save can name one package. A left-out package is in no row of the kept save, so both
// leave when the person leaves it out, also in a file that never had the second row.
func TestALeftOutPackageOfAnotherSystemIsInNoRowOfTheKeptSave(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			c := movedTo(t, goos)
			source := managerOf[goos]
			first, mine := c.made(CaptureFlags{})
			c.keep(first)
			one := saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), c.app("viewer", source))}
			both := one
			both.Apps = append(slices.Clone(one.Apps), c.app("viewer-again", source))
			older := c.file("one", 2, one, nil)
			c.keep(older)
			c.keep(c.file("both", 3, both, nil))
			if n := c.rows(c.newest()); n != 2 {
				t.Fatalf("the save has the viewer %d times, want both rows", n)
			}
			*c.now = savesDay.Add(4 * time.Hour)

			path, file := c.made(CaptureFlags{Update: true, Manifest: older, Exclude: "viewer"})
			kept := c.keep(path)
			save := c.newest()
			t.Logf("the file leaves out %q; the kept save has the viewer %d times and leaves out %q; notChecked %+v", outNames(file), c.rows(save), outNames(save), kept.NotChecked)
			c.stays("the kept save", save, "viewer", 1)
		})
	}
}
