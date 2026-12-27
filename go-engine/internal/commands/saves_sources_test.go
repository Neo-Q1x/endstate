// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

const viewerInNix = "github:NixOS/nixpkgs/0123456789abcdef0123456789abcdef01234567#viewer"

// Each computer has its own sources. Another one of its kind can never answer, and that is no failure.
func TestSourcesHere(t *testing.T) {
	defer func(was func() string) { captureGOOSFn = was }(captureGOOSFn)
	for _, tt := range []struct {
		goos      string
		read      []string
		have, not []string
	}{
		{"windows", nil, []string{"winget", "msstore", "chocolatey", "uninstall_list", "other", "a later word"}, []string{"flatpak", "snap", "dnf", "nix", "nix_user", "brew", "by_hand"}},
		{"linux", []string{"flatpak", "dnf"}, []string{"flatpak", "snap", "dnf", "nix", "nix_user", "other", "a later word"}, []string{"apt", "zypper", "pacman", "winget", "msstore", "chocolatey", "uninstall_list", "brew", "by_hand"}},
		{"linux", []string{"apt", "dnf"}, []string{"apt", "dnf"}, []string{"zypper", "pacman"}},
		{"linux", []string{"flatpak"}, []string{"dnf", "apt", "zypper", "pacman"}, []string{"winget", "brew"}},
		{"darwin", []string{"brew"}, []string{"brew", "nix", "nix_user", "other"}, []string{"flatpak", "dnf", "winget", "by_hand"}},
	} {
		captureGOOSFn = func() string { return tt.goos }
		here := newSourcesHere(tt.read)
		for _, source := range tt.have {
			if !here.have(source) {
				t.Errorf("%s that read %q: %s is of another system", tt.goos, tt.read, source)
			}
		}
		for _, source := range tt.not {
			if here.have(source) {
				t.Errorf("%s that read %q: %s can have an app of it", tt.goos, tt.read, source)
			}
		}
	}
}

// The save of a Windows PC has, or leaves out, an app that no source of Windows can have. While every
// source of the PC answers, the daily save takes a new program of the uninstall list, and the next save
// by hand has every app of its file.
func TestAnAppOfAnotherSystemIsNoSourceThatFails(t *testing.T) {
	flatpak := manifest.App{ID: "viewer", DisplayName: "Example Viewer", Driver: "flatpak", Refs: map[string]string{"linux": "org.example.Viewer"}}
	for name, tt := range map[string]struct {
		row      manifest.App
		leaveOut bool
	}{
		"a Flatpak":               {flatpak, false},
		"a Flatpak, left out":     {flatpak, true},
		"a Nix package":           {manifest.App{ID: "viewer", DisplayName: "Example Viewer", Refs: map[string]string{"linux": viewerInNix}}, false},
		"no package, left out":    {manifest.App{ID: "viewer", DisplayName: "Example Viewer", Manual: &manifest.ManualApp{VerifyPath: `C:\Example\viewer.exe`}}, true},
		"an app of a Mac":         {manifest.App{ID: "viewer", DisplayName: "Example Viewer", Driver: "brew", Refs: map[string]string{"darwin": "example-viewer"}}, false},
		"no package":              {manifest.App{ID: "viewer", DisplayName: "Example Viewer", Manual: &manifest.ManualApp{VerifyPath: `C:\Example\viewer.exe`}}, false},
		"an app of a Debian save": {manifest.App{ID: "viewer", DisplayName: "Example Viewer", SeenSource: "apt", SeenVersion: "2"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			timer := winApp("uninstall_list", "Timer", "1.0")
			c := newPC(t, winApp("winget", "Notes", "2.5"), winApp("msstore", "Player", "5"), timer)
			out := []string{"uninstall_list:" + timer.key}
			if tt.leaveOut {
				out = append(out, "viewer")
			}
			first, _ := c.saveByHand("")
			mine, err := manifest.LoadManifestOrBundle(first)
			if err != nil {
				t.Fatal(err)
			}
			c.id = mine.ComputerID
			brought := c.file("brought", 3, saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), tt.row)}, nil)
			c.now = savesDay.Add(4 * time.Hour)
			if _, kept := c.saveByHand(brought, out...); kept.NotChecked != nil && len(kept.NotChecked.Sources) > 0 {
				t.Errorf("every source of this PC answered, and the save names %+v", kept.NotChecked.Sources)
			}

			c.switchOn(true)
			c.apps = append(c.apps, winApp("uninstall_list", "Chess", "7"))
			c.now = c.now.Add(24 * time.Hour)
			if look := c.refresh(SavesFlags{}); look.Status != refreshSaved || !slices.Contains(c.has(), "uninstall_list ExampleChess 7") {
				t.Errorf("the look says %s with %q waiting, and the save has %q", look.Status, waitingLines(look), c.has())
			}

			// The left-out program is only like this one, which has another key.
			timer.key, timer.ref, timer.version = "ExampleTimer2", "ExampleTimer2", "2.0"
			_, kept := c.saveByHand("")
			if kept.NotChecked != nil && (len(kept.NotChecked.Sources) > 0 || len(kept.NotChecked.NotKept) > 0) {
				t.Errorf("the next save by hand names %+v", kept.NotChecked)
			}
			for _, app := range []string{"uninstall_list ExampleChess 7", "uninstall_list ExampleTimer2 2.0"} {
				if !slices.Contains(c.has(), app) {
					t.Errorf("the next save by hand has %q, without %s", c.has(), app)
				}
			}
			viewer := slices.ContainsFunc(c.newest().Apps, func(app manifest.App) bool { return app.DisplayName == "Example Viewer" })
			leftOut := strings.Contains(strings.Join(leftOutLines(c.newest()), " "), "iewer")
			if viewer == tt.leaveOut || leftOut != tt.leaveOut {
				t.Errorf("the save has the app of the other system: %v, and leaves it out: %v", viewer, leftOut)
			}
		})
	}
}

// A row can have a package for each system. On this one, the source of its own package decides.
func TestARowForTwoSystemsAsksTheSourceOfThisOne(t *testing.T) {
	for _, silent := range []bool{false, true} {
		c := movedTo(t, "linux")
		first, mine := c.made(CaptureFlags{})
		c.keep(first)
		row := manifest.App{ID: "viewer", DisplayName: "Example Viewer", Refs: map[string]string{"windows": "Example.Viewer", "linux": viewerInNix}}
		c.keep(c.file("moved", 3, saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), row)}, nil))
		*c.now = savesDay.Add(4 * time.Hour)

		path, file := c.made(CaptureFlags{})
		read := slices.DeleteFunc(append(slices.Clone(file.ReadSources), "nix"), func(source string) bool { return silent && source == "nix" })
		text, _ := json.Marshal(read)
		if err := bundle.ReplaceApps(path, path, bundle.AppChanges{Record: map[string]json.RawMessage{"readSources": text}}); err != nil {
			t.Fatal(err)
		}
		kept := c.keep(path)
		named := kept.NotChecked != nil && slices.Contains(kept.NotChecked.Sources, NotCheckedSource{"nix"})
		if winget := kept.NotChecked != nil && slices.Contains(kept.NotChecked.Sources, NotCheckedSource{"winget"}); winget {
			t.Error("the save says that Winget did not answer, on Linux")
		}
		if got := c.rows(c.newest()) == 1; got != silent || named != silent {
			t.Errorf("Nix is silent: %v. The save has the app: %v, and names Nix: %v", silent, got, named)
		}
	}
}

// A person leaves out an entry while Chocolatey is silent, and then keeps their own older file, which has
// the package of that entry. The save has the package, and no longer leaves its entry out.
func TestAPackageOfTheFileWinsOverItsLeftOutEntryWhileItsSourceIsSilent(t *testing.T) {
	firefly := winApp("chocolatey", "Firefly", "120.0")
	c := newPC(t, firefly, winApp("winget", "Notes", "1"), winApp("msstore", "Player", "5"))
	mine, _ := c.saveByHand("")
	c.fails["chocolatey"] = errors.New("no answer")
	c.saveByHand("", "uninstall_list:"+firefly.key)
	if out := leftOutLines(c.newest()); len(out) != 1 {
		t.Fatalf("the save leaves out %q, want the entry", out)
	}
	c.fails["uninstall_list"] = errors.New("a part")
	c.saveByHand(mine)
	if out := leftOutLines(c.newest()); len(out) != 0 || !slices.Contains(c.has(), "chocolatey example-firefly 120.0") {
		t.Errorf("the save has %q and leaves out %q", c.has(), out)
	}
}

// A capture names every distribution manager that it tried, also those that this Linux does not have. An
// app that the person removed leaves with the next save by hand, whichever manager it was from.
func TestARemovedAppLeavesOnALinuxThatTriedEveryManager(t *testing.T) {
	managers := []string{"apt", "dnf", "pacman", "zypper"}
	for _, manager := range managers {
		c := movedTo(t, "linux")
		first, mine := c.made(CaptureFlags{})
		c.keep(first)
		read := slices.Compact(slices.Sorted(slices.Values(slices.Concat(mine.ReadSources, managers))))
		removed := manifest.App{ID: "viewer", DisplayName: "Example Viewer", SeenSource: manager, SeenVersion: "2", Equivalents: map[string][]string{manager: {"example-viewer"}}}
		c.keep(c.file("before", 3, saveContent{ReadSources: read, Apps: append(slices.Clone(mine.Apps), removed)}, nil))
		if n := c.rows(c.newest()); n != 1 {
			t.Fatalf("%s: the save before has the app %d times", manager, n)
		}
		*c.now = savesDay.Add(4 * time.Hour)

		path, _ := c.made(CaptureFlags{})
		text, _ := json.Marshal(read)
		if err := bundle.ReplaceApps(path, path, bundle.AppChanges{Record: map[string]json.RawMessage{"readSources": text}}); err != nil {
			t.Fatal(err)
		}
		if kept := c.keep(path); c.rows(c.newest()) != 0 {
			t.Errorf("%s: the next save by hand still has the app, and names %+v", manager, kept.NotChecked)
		}
	}
}
