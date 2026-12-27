// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

const viewerOfNix = "github:NixOS/nixpkgs/0123456789abcdef0123456789abcdef01234567#viewer"

// namesOf gives each name of entry as "source:ref", the name of the entry first.
func namesOf(entry manifest.LeftOutApp) (names []string) {
	for _, name := range entry.Names() {
		names = append(names, name.Source+":"+name.Ref)
	}
	return names
}

// A row of a save has one name in a list of left-out apps. The row alone gives it: an update, a save by
// hand and the reading of the row agree, on every system, and no system is preferred.
func TestARowHasOneNameOnEachSystemAndPath(t *testing.T) {
	entry := &manifest.InstallFingerprint{Key: "Viewer_is1", Publisher: "Example"}
	both := map[string]string{"windows": "Example.Viewer", "linux": viewerOfNix}
	rows := map[string]struct {
		row  manifest.App
		want []string // its name, and each further package that the row declares
	}{
		"a package of Windows":                       {manifest.App{ID: "viewer", SeenSource: "winget", Refs: map[string]string{"windows": "Example.Viewer"}}, []string{"winget:Example.Viewer"}},
		"a package of Windows, in capitals":          {manifest.App{ID: "viewer", SeenSource: "Winget", Refs: map[string]string{"windows": "Example.Viewer"}}, []string{"winget:Example.Viewer"}},
		"a package of Windows, and no source":        {manifest.App{ID: "viewer", Refs: map[string]string{"windows": "Example.Viewer"}}, []string{"winget:Example.Viewer"}},
		"a package of Chocolatey":                    {manifest.App{ID: "viewer", SeenSource: "chocolatey", Driver: "chocolatey", Refs: map[string]string{"windows": "viewer"}}, []string{"chocolatey:viewer"}},
		"a package of Linux, and no source":          {manifest.App{ID: "viewer", Refs: map[string]string{"linux": viewerOfNix}}, []string{"nix:viewer"}},
		"a package of Nix":                           {manifest.App{ID: "viewer", SeenSource: "nix", Refs: map[string]string{"linux": viewerOfNix}}, []string{"nix:viewer"}},
		"the Nix profile of the user":                {manifest.App{ID: "viewer", SeenSource: "nix_user", Refs: map[string]string{"linux": viewerOfNix}}, []string{"nix_user:viewer"}},
		"a Flatpak":                                  {manifest.App{ID: "viewer", SeenSource: "flatpak", Driver: "flatpak", Refs: map[string]string{"linux": "org.example.Viewer"}}, []string{"flatpak:org.example.Viewer"}},
		"a package of the distribution":              {manifest.App{ID: "viewer", SeenSource: "dnf", Refs: map[string]string{"linux": viewerOfNix}, Equivalents: map[string][]string{"dnf": {"example-viewer"}}}, []string{"dnf:example-viewer"}},
		"packages of two systems, and no source":     {manifest.App{ID: "viewer", Refs: both}, []string{"winget:Example.Viewer", "nix:viewer"}},
		"packages of two systems, seen by Winget":    {manifest.App{ID: "viewer", SeenSource: "winget", Refs: both}, []string{"winget:Example.Viewer"}},
		"packages of two systems, seen by Nix":       {manifest.App{ID: "viewer", SeenSource: "nix", Refs: both}, []string{"nix:viewer"}},
		"an uninstall entry":                         {manifest.App{ID: "viewer", SeenSource: "uninstall_list", Fingerprint: entry}, []string{"uninstall_list:Viewer_is1"}},
		"an uninstall entry, and no source":          {manifest.App{ID: "viewer", Fingerprint: entry}, []string{"uninstall_list:Viewer_is1"}},
		"an entry and a package, and no source":      {manifest.App{ID: "viewer", Fingerprint: entry, Refs: map[string]string{"windows": "Example.Viewer"}}, []string{"winget:Example.Viewer"}},
		"an entry and a package of Linux, no source": {manifest.App{ID: "viewer", Fingerprint: entry, Refs: map[string]string{"linux": viewerOfNix}}, []string{"nix:viewer"}},
		"a program that no package manager knows":    {manifest.App{ID: "viewer", SeenSource: "other"}, []string{"other:viewer"}},
		"a source, and no package of it":             {manifest.App{ID: "viewer", SeenSource: "winget"}, []string{"by_hand:viewer"}},
		"the uninstall list, and no key":             {manifest.App{ID: "viewer", SeenSource: "uninstall_list", Fingerprint: &manifest.InstallFingerprint{Publisher: "Example"}}, []string{"by_hand:viewer"}},
		"nothing but its ID":                         {manifest.App{ID: "viewer"}, []string{"by_hand:viewer"}},
	}
	was := captureGOOSFn
	t.Cleanup(func() { captureGOOSFn = was })
	for name, test := range rows {
		for _, goos := range []string{"windows", "linux", "darwin"} {
			t.Run(name+", on "+goos, func(t *testing.T) {
				captureGOOSFn = func() string { return goos }
				saved := savedAppOf(test.row)
				if got := namesOf((&saveUpdate{}).leftOutOf(saved)); !slices.Equal(got, test.want) {
					t.Errorf("an update names it %q, want %q", got, test.want)
				}
				if got := namesOf(byLabel(leftOutOf(keepApp(test.row)))); !slices.Equal(got, test.want) {
					t.Errorf("a save by hand names it %q, want %q", got, test.want)
				}
				// The reading of a row has the source that the row names, and no other. It has a reference
				// only where the row has a name under that source: never the ID of the row under the name of a
				// package manager, and never the package of another source.
				read := leftOutEntry(saved.capturedApp)
				source, ref, _ := strings.Cut(test.want[0], ":")
				want := manifest.LeftOutApp{Source: saved.SeenSource}
				if source == saved.SeenSource || saved.SeenSource == "" && source != "by_hand" && source != "uninstall_list" {
					want.Ref = ref
				}
				if read.Source != want.Source || read.Ref != want.Ref {
					t.Errorf("the reading of the row is %q with %q, want %q with %q", read.Source, read.Ref, want.Source, want.Ref)
				}
			})
		}
	}
}

// A row with a package for each of two systems is left out by the same names on both: an update that
// leaves it out writes them, and the save by hand that keeps the file has them too.
func TestALeftOutRowHasTheSameNamesOnEachSystem(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			c := movedTo(t, goos)
			first, mine := c.made(CaptureFlags{})
			c.keep(first)
			row := manifest.App{ID: "viewer", DisplayName: "Example Viewer", SeenVersion: "2", Refs: map[string]string{"windows": "Example.Viewer", "linux": viewerOfNix}}
			c.keep(c.file("moved", 3, saveContent{ReadSources: mine.ReadSources, Apps: append(slices.Clone(mine.Apps), row)}, nil))
			if n := c.rows(c.newest()); n != 1 {
				t.Fatalf("the save that came along has the viewer %d times", n)
			}
			*c.now = savesDay.Add(4 * time.Hour)

			want := []string{"nix:viewer", "winget:Example.Viewer"}
			path, file := c.update("viewer")
			if got := outNames(file); !slices.Equal(got, want) {
				t.Errorf("the file leaves out %q, want %q", got, want)
			}
			c.stays("the file", file, "viewer", 1)
			c.keep(path)
			if got := outNames(c.newest()); !slices.Equal(got, want) {
				t.Errorf("the kept save leaves out %q, want %q", got, want)
			}
			c.stays("the kept save", c.newest(), "viewer", 1)
			path, _ = c.update("")
			c.keep(path)
			if got := outNames(c.newest()); !slices.Equal(got, want) {
				t.Errorf("the save after the next update leaves out %q, want %q", got, want)
			}
			c.stays("the save after the next update", c.newest(), "viewer", 1)
		})
	}
}
