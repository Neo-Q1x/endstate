// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/keep"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// The record of a Chocolatey package can name no uninstall entry. A name can then say that the package and
// a program may be one app. So the package or the program can go away again, and one installation never
// becomes two apps of a save without a warning.
func TestANameNeverMakesTwoAppsWithoutAWord(t *testing.T) {
	notes, shelf := "winget|Ex.Notes|Notes|1.0|notes", "ex-notes 1.0"
	for name, app := range map[string]struct{ title, ref, id string }{
		"spaces":           {"Flat Code Studio", "flatcodestudio", "flatcodestudio"},
		"points":           {"Flat.Notes", "flat-notes", "flat-notes"},
		"one word":         {"Tool", "tool", "tool"},
		"a version in it":  {"Flat Paint 4.1", "flat.paint", "flat-paint"},
		"an architecture":  {"Flat Paint (x64)", "flatpaint", "flatpaint"},
		"a number at last": {"Flat Paint 3", "flatpaint3", "flatpaint3"},
	} {
		program := func(version string) string { return "uninstall_list|own=" + app.title + "|x|" + version }
		pkg := func(version string) string {
			return "chocolatey|" + app.ref + "|" + app.ref + "|" + version
		}
		out := []string{"chocolatey:" + app.ref}
		with := func(id string) []string {
			has := []string{shelf, id}
			slices.Sort(has)
			return has
		}
		for walk, steps := range map[string][]choiceStep{
			"the package comes over the program and goes": {
				{here: []string{notes, program("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1")}, has: with("own 4.1"), warned: []string{"uncertain_match own"}},
				{here: []string{notes, program("4.2")}, has: with("own 4.1"), warned: []string{"uncertain_match own"}},
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with("own 4.1")},
			},
			"both are in the first capture, and the package goes": {
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with(app.id + " 4.1")},
				{here: []string{notes, program("4.1")}, has: with(app.id + " 4.1"), warned: []string{"uncertain_match own"}},
				{here: []string{notes, program("4.1")}, has: with(app.id + " 4.1"), warned: []string{"uncertain_match own"}},
			},
			"the package is left out, and goes": {
				{here: []string{notes, program("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1"), pkg("4.1")}, exclude: out[0], has: []string{shelf}, out: out},
				{here: []string{notes, program("4.1")}, has: []string{shelf}, out: out, warned: []string{"uncertain_match_left_out own"}},
			},
			"the person says that the program is the app": {
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with(app.id + " 4.1")},
				{here: []string{notes, program("4.1")}, only: "own", has: with(app.id + " 4.1")},
				{here: []string{notes, program("4.2")}, has: with(app.id + " 4.2")},
			},
			"Chocolatey gives no answer once": {
				{here: []string{notes, program("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with("own 4.1")},
				{here: []string{notes, program("4.1"), "chocolatey!"}, has: with("own 4.1"), warned: []string{"capture_source_unavailable"}},
				{here: []string{notes, program("4.1"), pkg("4.1")}, has: with("own 4.1")},
			},
		} {
			t.Run(name+": "+walk, func(t *testing.T) { runChoices(t, steps) })
		}
	}
	// The limit: nothing says that these two names are of one app.
	program, pkg := "uninstall_list|own=Example Code Studio|x|1.0", "chocolatey|codestudio|codestudio|1.0"
	t.Run("the name of the maker in front", func(t *testing.T) {
		runChoices(t, []choiceStep{
			{here: []string{notes, program}, has: []string{shelf, "own 1.0"}},
			{here: []string{notes, program, pkg}, has: []string{"codestudio 1.0", shelf, "own 1.0"}},
			{here: []string{notes, program}, has: []string{"codestudio 1.0", shelf, "own 1.0"}},
		})
	})
}

// A daily save and a scan have the rule of an update.
func TestANameNeverMakesTwoAppsInADailySave(t *testing.T) {
	notes := winApp("winget", "Notes", "1.0")
	program := &pcApp{source: "uninstall_list", ref: "own", name: "Flat Code Studio", key: "own", publisher: "Example", version: "1.0"}
	pkg := &pcApp{source: "chocolatey", ref: "flatcodestudio", name: "flatcodestudio", publisher: "Example", version: "1.0"}
	for name, first := range map[string][]*pcApp{"both at first": {notes, program, pkg}, "the program first": {notes, program}} {
		for _, local := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				c := newPC(t, first...)
				c.byHand(nil)
				c.switchOn(true)
				if c.apps = []*pcApp{notes, program, pkg}; len(first) < 3 {
					path, _ := seenCapture(t, CaptureFlags{Update: true, Manifest: c.list().CompareWith.File})
					c.keep(captureOutputPathForTest(path))
					c.later()
				}
				has := c.has()
				c.wantLines("scan with both", c.scanChanges())
				c.apps = []*pcApp{notes, program}
				for range 2 {
					result := c.refresh(SavesFlags{LocalOnly: local})
					c.wantLines("waiting", waitingLines(result), "uncertain_match: not_checked uninstall_list own > 1.0")
					c.wantApps("the save", c.has(), slices.Clone(has)...)
					c.wantLines("scan", c.scanChanges(), "not_checked chocolatey flatcodestudio", "not_checked uninstall_list own")
				}
			})
		}
	}
}

// The save knows the entry of a package whose record names none now. So a daily save and a scan show both
// as one app, also when the entry has a new version.
func TestTheEntryOfTheSaveInADailySave(t *testing.T) {
	notes := winApp("winget", "Notes", "1.0")
	pkg := &pcApp{source: "chocolatey", ref: "editor.install", name: "Flat Code Studio", key: "editor", publisher: "Example", version: "1.0"}
	empty := &pcApp{source: "chocolatey", ref: "editor.install", name: "editor.install", publisher: "Example", version: "1.1"}
	program := &pcApp{source: "uninstall_list", ref: "editor", name: "Flat Code Studio", key: "editor", publisher: "Example", version: "1.1"}
	for _, local := range []bool{true, false} {
		c := newPC(t, notes, pkg)
		c.byHand(nil)
		c.switchOn(true)
		c.apps = []*pcApp{notes, empty, program}
		c.wantLines("scan", c.scanChanges(), "moved chocolatey editor.install")
		c.wantLines("waiting", waitingLines(c.refresh(SavesFlags{LocalOnly: local})))
		if apps := c.newest().Apps; !slices.ContainsFunc(keptContent(c.newest()).Apps, func(app keep.App) bool {
			return app.Ref == "editor.install" && app.Key == "editor" && app.Version == "1.1"
		}) || len(apps) != 2 {
			t.Errorf("the save has %q", c.has())
		}
	}
}

// A save of an older release can have an entry twice: for its package, and by itself without a source. The
// person who names the entry means both.
func TestAnEntryThatTheSaveHasTwiceLeavesTwice(t *testing.T) {
	recordWindows(t, nil)
	windowsHas("winget|Ex.Notes|Notes|1.0|notes", "uninstall_list|editor@Example|Editor|1.0", "chocolatey|codestudio|codestudio|1.0")
	path := filepath.Join(t.TempDir(), "saved.jsonc")
	same := `"fingerprint":{"key":"editor","publisher":"Example"}`
	text := `{"version":1,"name":"saved","captureOs":"windows","computerId":"` + computerID() + `","readSources":["chocolatey","uninstall_list","winget"],"apps":[
		{"id":"ex-notes","refs":{"windows":"Ex.Notes"},"seenVersion":"1.0","seenSource":"winget"},
		{"id":"editor","refs":{},"displayName":"Editor",` + same + `},
		{"id":"codestudio","driver":"chocolatey","refs":{"windows":"codestudio"},` + same + `,"seenVersion":"1.0","seenSource":"chocolatey"}]}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	emptyCatalog(func() {
		path, _, err := capturing(t, CaptureFlags{Update: true, Manifest: path, Exclude: "uninstall_list:editor"})
		if err != nil {
			t.Fatalf("%+v", err)
		}
		if got := savedLines(t, path); !slices.Equal(got, []string{"ex-notes winget:Ex.Notes notes 1.0"}) {
			t.Errorf("apps = %q", got)
		}
	})
}

// The ID of the package is not the name of its program, and each version has its own uninstall key. The
// program updates itself, so only the name that its entry had when it was left out still finds it.
func TestALeftOutAppThatUpdatesItselfStaysOut(t *testing.T) {
	notes := winApp("winget", "Notes", "1.0")
	program := func(name, version string) *pcApp {
		key := name + " " + version
		return &pcApp{source: "uninstall_list", ref: key, name: key, key: key, publisher: "Example", version: version}
	}
	const title = "Example Firefly"
	recorded := func(version string) *pcApp {
		key := title + " " + version
		return &pcApp{source: "chocolatey", ref: "firefly", name: "firefly", title: key, key: key, publisher: "Example", version: version}
	}
	empty := &pcApp{source: "chocolatey", ref: "firefly", name: "firefly", publisher: "Example", version: "120.0"}
	reader := program(title+" Reader", "3.0") // a program of its own
	for _, way := range []string{"update", "full", "local"} {
		reason := "may_be_left_out"
		if way == "local" { // nobody asks which app the entry is
			reason = "needs_full_look"
		}
		for name, between := range map[string][]*pcApp{"at once": nil, "its record is empty first": {notes, empty, program(title, "120.0")}} {
			t.Run(way+", "+name, func(t *testing.T) {
				c := newPC(t, notes, recorded("120.0"))
				c.byHand(nil, "chocolatey:firefly")
				c.switchOn(true)
				look := func(waits ...string) {
					t.Helper()
					if way != "update" {
						c.wantLines("waiting", waitingLines(c.refresh(SavesFlags{LocalOnly: way == "local"})), waits...)
						return
					}
					path, answer := seenCapture(t, CaptureFlags{Update: true, Manifest: c.list().CompareWith.File})
					var named []string
					for _, w := range answer.Warnings {
						if w.Code == "uncertain_match_left_out" {
							named = append(named, "may_be_left_out: new "+w.Source+" "+w.Ref+" > "+strings.TrimPrefix(w.Ref, title+" "))
						}
					}
					c.wantLines("named", named, waits...)
					c.keep(captureOutputPathForTest(path))
					c.later()
				}
				if between != nil {
					c.apps = between
					look()
				}
				for _, version := range []string{"121.0", "122.0"} {
					c.apps = []*pcApp{notes, empty, program(title, version)}
					for range 2 {
						look(reason + ": new uninstall_list " + title + " " + version + " > " + version)
						c.wantApps(version, c.has(), "winget Example.Notes 1.0")
					}
				}
				c.apps = append(c.apps, reader)
				newest := reason + ": new uninstall_list " + title + " 122.0 > 122.0"
				if way == "local" {
					look(newest, reason+": new uninstall_list "+title+" Reader 3.0 > 3.0")
					return
				}
				both := []string{"winget Example.Notes 1.0", "uninstall_list " + title + " Reader 3.0 3.0"}
				look(newest)
				c.wantApps("another program", c.has(), both...)

				c.apps = []*pcApp{notes, recorded("123.0"), reader}
				look()
				c.wantApps("with a record again", c.has(), both...)

				path, _ := seenCapture(t, CaptureFlags{Update: true, Manifest: c.list().CompareWith.File, Only: "chocolatey:firefly"})
				if save := readChoices(t, path); len(save.LeftOut) != 0 || !slices.ContainsFunc(save.Apps, func(app manifest.App) bool { return app.Refs["windows"] == "firefly" }) {
					t.Errorf("after --only the save has %q, and leftOut = %+v", savedLines(t, path), save.LeftOut)
				}
			})
		}
	}
}
