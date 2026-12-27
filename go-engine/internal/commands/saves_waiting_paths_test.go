// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/arp"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// waitingPath is one thing that can happen after an app began to wait.
type waitingPath struct {
	source string // what the source of the waiting app does: "silent" or "answers"
	entry  string // the entry that the person left out: "there", "gone" or "new key"
	app    string // the waiting app: "there", "gone" or "again", which is installed again after it was gone
	step   string // what runs next
}

func (p waitingPath) String() string {
	return fmt.Sprintf("the source %s, the entry %s, the app %s, then %s", p.source, p.entry, p.app, p.step)
}

// placeOfTool says in which lists save has the older version of the tool.
func placeOfTool(save *manifest.Manifest) (places []string) {
	if hasWord(appLines(save), "Example.Tool.3.11") {
		places = append(places, "saved")
	}
	if hasWord(leftOutLines(save), "Example.Tool.3.11") || hasWord(leftOutLines(save), "T311") {
		places = append(places, "left out")
	}
	if hasWord(waitingRecord(save), "Example.Tool.3.11 can be") {
		places = append(places, "waits")
	}
	return places
}

// newFileOutAgain is a new file in which the person leaves out the same program as before, under the name
// that the capture gives it now. A capture refuses a name that it does not find, so an entry that is
// gone is in no option.
const newFileOutAgain = "a new save by hand that leaves the entry out again"

// wantPlace is where the older version of the tool is after a path, by the rules of the contract.
func (p waitingPath) wantPlace() string {
	switch {
	case p.step == "an undo":
		return "saved" // the save from before the person left the entry out
	case p.step == newFileOutAgain && p.entry == "there" && p.app == "gone":
		return "waits" // the file has no word of the app, and the entry is still left out
	case p.step == "a new save by hand", p.step == newFileOutAgain:
		switch {
		case p.source == "answers" && p.app == "gone":
			return "" // its source says that it is not installed, and the new file has what is installed
		case p.source == "silent" && p.entry == "new key" && p.app == "gone":
			return "waits" // the only entry like the left-out one is in no list, so that one stays left out
		}
		return "saved" // the new file has no left-out entry that the app can be, or it has the app
	case p.source == "answers" && p.entry == "there" && p.app != "gone":
		return "saved" // its source names the package of the left-out entry, and it is another one
	}
	// Its source is silent, so nothing new is known. Or its source answers too late: the left-out entry is
	// gone or has another key, and nobody can say which package had it. Or the app is not installed, and
	// then it stays where it is, as an app of a save does.
	return "waits"
}

// wantOut says whether the program that the person left out is still left out after a path, with the key
// that it had then or with the one that it has now.
func (p waitingPath) wantOut() bool {
	switch p.step {
	case "an undo":
		return false // the save from before the choice
	case "a new save by hand", newFileOutAgain:
		if p.step == newFileOutAgain && p.entry != "gone" {
			return true // the person leaves it out again, with the key that it has now
		}
		// A new file leaves nothing out by itself, and no option leaves out an entry that is not there.
		// The entry stays out when it is gone and one entry is like it while a source is silent: that one
		// is in no list, and the answer names it.
		return p.source == "silent" && (p.entry == "gone" && p.app != "gone" || p.entry == "new key" && p.app == "gone")
	}
	return true
}

// An app waits because of a doubt. Whatever happens next, it is in one list at most, nobody finds it in
// leftOut, what the person left out stays out, and an answer names the app whenever its place changes.
func TestEveryPathOfAnAppThatWaits(t *testing.T) {
	steps := []string{"a save by hand", "a new save by hand", newFileOutAgain, "the daily look", "an update", "a look that the person accepts", "an undo"}
	var paths []waitingPath
	for _, source := range []string{"silent", "answers"} {
		for _, entry := range []string{"there", "gone", "new key"} {
			for _, app := range []string{"there", "gone", "again"} {
				for _, step := range steps {
					paths = append(paths, waitingPath{source, entry, app, step})
				}
			}
		}
	}
	for _, p := range paths {
		t.Run(p.String(), func(t *testing.T) {
			c, older, newer, rest := toolWorld(t)
			first, id := c.list().Newest.ID, idOf(c.newest(), "Example.Tool.3.11")
			c.switchOn(true)

			// The app begins to wait.
			c.fails["winget"] = errors.New("no answer")
			whole := readARPInventoryFn
			t.Cleanup(func() { readARPInventoryFn = whole })
			if p.app == "there" {
				c.apps = append(slices.Clone(rest), older, newer)
				c.fails["uninstall_list"] = errors.New("a part")
				readARPInventoryFn = func() []arp.Entry {
					return slices.DeleteFunc(whole(), func(e arp.Entry) bool { return e.Key == "T311" })
				}
			} else {
				c.apps = append(slices.Clone(rest), newer)
			}
			mine, kept := c.saveByHand("", "uninstall_list:T312")
			c.wantLines("notSaved", notSavedLines(kept), "may_be_left_out: may_be_left_out winget Example.Tool.3.11 3.11.0 >")
			c.wantLines("waiting", waitingRecord(c.newest()), toolWaits)

			// What happens then.
			readARPInventoryFn = whole
			delete(c.fails, "uninstall_list")
			if p.source == "answers" {
				clear(c.fails)
			}
			c.apps = slices.Clone(rest)
			if p.app != "gone" {
				c.apps = append(c.apps, older)
			}
			switch p.entry {
			case "there":
				c.apps = append(c.apps, newer)
			case "new key":
				newer.key, newer.name, newer.version = "T313", "Example Tool 3.12.1", "3.12.1"
				c.apps = append(c.apps, newer)
			}

			var named []string // each line of the answer that names an app
			var file string    // the file that the step keeps, when it keeps one
			switch p.step {
			case "a save by hand", "a new save by hand", newFileOutAgain:
				var leaveOut []string
				if p.step != "a save by hand" {
					mine = ""
				}
				if p.step == newFileOutAgain && p.entry != "gone" {
					leaveOut = []string{"winget:Example.Tool.3.12"}
					if p.source == "silent" {
						leaveOut = []string{"uninstall_list:" + newer.key}
					}
				}
				var kept KeptFile
				file, kept = c.saveByHand(mine, leaveOut...)
				named = notSavedLines(kept)
				if n := kept.NotChecked; n != nil {
					for _, app := range n.Apps {
						named = append(named, "notChecked "+app.Source+" "+app.Ref)
					}
					for _, app := range n.NotKept {
						named = append(named, "notKept "+app.Source+" "+app.Ref)
					}
				}
			case "an update":
				var warnings []string
				file, _, warnings = c.updateNow()
				named = append(warnings, notSavedLines(c.keep(file))...)
				c.later()
			case "the daily look", "a look that the person accepts":
				result := c.refresh(SavesFlags{ByHand: p.step == "a look that the person accepts"})
				named = waitingLines(result)
				if result.Save != nil {
					named = append(named, changeLines(result.Save.Changes)...)
				}
			case "an undo":
				answer, err := RunSaves(SavesFlags{Subcommand: "undo", ID: c.list().Newest.ID, To: first})
				if err != nil {
					t.Fatalf("undo: %+v", err)
				}
				named = changeLines(answer.(*SavesUndo).Changes)
				c.later()
			}

			save := c.newest()
			places, out := placeOfTool(save), leftOutLines(save)
			place := strings.Join(places, " and ")
			t.Logf("PATH | %s | %s | %s | %s | tool: %q | leftOut %q | apps %q | answer %q", p.source, p.entry, p.app, p.step, place, out, appLines(save), named)
			if len(places) > 1 {
				t.Errorf("the tool is in more than one list: %s", place)
			}
			if slices.Contains(places, "left out") {
				t.Errorf("leftOut = %q: nobody took the older version out", out)
			}
			if isOut := hasWord(out, "T312") || hasWord(out, "T313"); isOut != p.wantOut() {
				t.Errorf("leftOut = %q, and the program that the person left out is in it: want %v", out, p.wantOut())
			}
			if p.step == "an undo" && len(out) > 0 {
				t.Errorf("leftOut = %q after going back to a save that leaves nothing out", out)
			}
			// Each change of its place has a word: the answer names the app, or the file that the person
			// keeps has it among its apps. Without either, only a new file of a computer whose source says
			// that the app is not installed ends the wait.
			inFile := false
			if file != "" {
				kept, err := manifest.LoadManifestOrBundle(file)
				if err != nil {
					t.Fatal(err)
				}
				inFile = hasWord(appLines(kept), "Example.Tool.3.11")
			}
			gone := place == "" && mine == "" && p.source == "answers" && p.app == "gone"
			if place != "waits" && !hasWord(named, "Example.Tool.3.11") && !inFile && !gone {
				t.Errorf("the tool no longer waits, it is %q, and the answer names only %q", place, named)
			}
			if place == "waits" && file != "" && !hasWord(named, "may_be_left_out winget Example.Tool.3.11") {
				t.Errorf("the tool waits on after a save by hand, and the answer names only %q", named)
			}
			if place == "saved" && idOf(save, "Example.Tool.3.11") != id {
				t.Errorf("the tool is back as %q, and it was %q", idOf(save, "Example.Tool.3.11"), id)
			}
			if got, want := versionOf(t, c.list().Newest.File), map[bool]string{true: "3 1", false: "1 <nil>"}[place == "waits" || len(save.LeftOut) > 0]; got != want {
				t.Errorf("the save has version and form %s, want %s while the tool is %q and leftOut has %d apps", got, want, place, len(save.LeftOut))
			}
			if want := p.wantPlace(); place != want {
				t.Errorf("the tool is %q, want %q", place, want)
			}
		})
	}
}

// The person left out a Chocolatey package. The package goes and its program stays, with the uninstall
// entry that it had or with a new one. No update and no look saves the program.
func TestTheProgramOfALeftOutPackageIsNotSavedWhenThePackageIsGone(t *testing.T) {
	for name, newKey := range map[string]bool{"with the entry that it had": false, "with a new entry": true} {
		t.Run(name, func(t *testing.T) {
			paint := winApp("chocolatey", "Paint", "3.1")
			c := newPC(t, paint, winApp("winget", "Notes", "2.5"))
			c.saveByHand("", "chocolatey:example-paint")
			c.wantApps("the first save", c.has(), "winget Example.Notes 2.5")
			c.switchOn(true)

			paint.source, paint.ref = "uninstall_list", paint.key
			if newKey {
				paint.key, paint.ref, paint.version = "ExamplePaint32", "ExamplePaint32", "3.2"
			}
			file, next, warnings := c.updateNow()
			t.Logf("PACKAGE GONE | %s | update: apps %q, leftOut %q, warnings %q", name, appLines(next), leftOutLines(next), warnings)
			if got := appLines(next); hasWord(got, "paint") {
				t.Errorf("an update of the save has %q; warnings %q", got, warnings)
			}
			if out := leftOutLines(next); !hasWord(out, "example-paint") {
				t.Errorf("an update of the save leaves out %q, want the package", out)
			}
			c.keep(file)
			c.later()
			result := c.refresh(SavesFlags{})
			t.Logf("PACKAGE GONE | %s | look: apps %q, leftOut %q, waiting %q", name, c.has(), leftOutLines(c.newest()), waitingLines(result))
			if got := c.has(); hasWord(got, "paint") {
				t.Errorf("the save has %q after a look; waiting: %q", got, waitingLines(result))
			}
		})
	}
}
