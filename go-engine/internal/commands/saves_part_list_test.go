package commands

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/arp"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/saves"
)

// Two versions of one tool are installed, and the save has the older one. A reading that can have missed
// the older one does not say that the newer one took its place: the older one stays in the save, is not
// left out with the newer one, and is still there when everything answers again.
func TestAReadingThatMissesAnAppGivesItsPlaceToNoOther(t *testing.T) {
	for _, world := range []struct {
		name    string
		source  string // of the older version
		noEntry bool   // it has no uninstall entry at all
		closed  bool   // Windows gives the whole list, and does not open the entry of the older version
		silent  []string
	}{
		{name: "a program, and a part of the uninstall list", source: "uninstall_list", silent: []string{"uninstall_list"}},
		{name: "a package, and a part of the uninstall list", source: "chocolatey", silent: []string{"uninstall_list", "chocolatey"}},
		{name: "a program with a closed entry", source: "uninstall_list", closed: true},
		{name: "a package of Chocolatey with a closed entry", source: "chocolatey", closed: true},
		{name: "a package of Chocolatey with a closed entry, and its manager is silent", source: "chocolatey", closed: true, silent: []string{"chocolatey"}},
		{name: "a package of Winget with a closed entry", source: "winget", closed: true},
		{name: "a package of Winget with a closed entry, and its manager is silent", source: "winget", closed: true, silent: []string{"winget"}},
		{name: "a package without an entry, and its manager is silent", source: "chocolatey", noEntry: true, silent: []string{"chocolatey"}},
	} {
		for _, how := range []string{"an update that leaves out the newer one", "an update", "a look", "a daily look"} {
			found := world.source != "uninstall_list" && !slices.Contains(world.silent, world.source) // by its manager
			if how == "an update that leaves out the newer one" && (slices.Contains(world.silent, "winget") || world.source == "chocolatey" && found) {
				continue // the update does not offer the entry, because a package can own it
			}
			t.Run(world.name+"/"+how, func(t *testing.T) {
				older, newer := winApp(world.source, "Tool", "3.11.0"), winApp("uninstall_list", "Tool", "3.12.0")
				older.key, older.name = "T311", "Example Tool 3.11.0"
				if world.noEntry {
					older.key = ""
				}
				if world.source == "uninstall_list" {
					older.ref = "T311"
				}
				newer.key, newer.ref, newer.name = "T312", "T312", "Example Tool 3.12.0"
				rest := []*pcApp{winApp("chocolatey", "Paint", "3.1"), winApp("winget", "Notes", "1"), storeApp()}
				c := newPC(t, append(slices.Clone(rest), older)...)
				c.saveByHand("")
				c.switchOn(true)
				c.apps = append(slices.Clone(rest), older, newer)

				whole := readUninstallListFn
				t.Cleanup(func() { readUninstallListFn = whole })
				readUninstallListFn = func() arp.List {
					list := whole()
					list.Entries = slices.DeleteFunc(list.Entries, func(e arp.Entry) bool { return e.Key == "T311" })
					if world.closed {
						list.Closed = append(list.Closed, "T311")
					}
					return list
				}
				for _, source := range world.silent {
					c.fails[source] = errors.New("no whole answer")
				}
				stays := func(when string) {
					t.Helper()
					save := c.newest()
					if apps, out := appLines(save), leftOutLines(save); !hasWord(apps, "3.11.0") || hasWord(out, older.ref) {
						t.Errorf("%s the save has %q and leaves out %q, want the older version in it", when, apps, out)
					}
				}
				switch how {
				case "a look":
					c.refresh(SavesFlags{})
				case "a daily look":
					c.local()
				default:
					var out []string
					if how != "an update" {
						out = []string{"uninstall_list:T312"}
					}
					file, next, warnings := c.updateNow(out...)
					if apps, left := appLines(next), leftOutLines(next); !hasWord(apps, "3.11.0") || hasWord(left, older.ref) {
						t.Errorf("the update has %q and leaves out %q, want the older version in it", apps, left)
					}
					if out != nil && !found && !hasWord(warnings, "uncertain_match") {
						t.Errorf("the warnings are %q, want one that names both versions", warnings)
					}
					c.keep(file)
					c.later()
				}
				stays("after " + how)
				readUninstallListFn = whole
				clear(c.fails)
				c.refresh(SavesFlags{})
				stays("when everything answers again")
			})
		}
	}
}

// A save names the settings that it lacks, with the save that has them. The save that a look makes says
// nothing of settings, so the next save by hand asks the one before it, and the files stay.
func TestASaveOfALookForgetsNoMissingSettings(t *testing.T) {
	for _, looks := range []int{0, 1, 60} { // the history has fifty saves
		t.Run(fmt.Sprintf("%d looks between", looks), func(t *testing.T) {
			notes, tool := winApp("winget", "Notes", "1"), winApp("winget", "Tool", "1")
			c := newPC(t, notes, tool, storeApp())
			save, err := manifest.LoadManifestOrBundle(c.madeNow(""))
			if err != nil {
				t.Fatal(err)
			}
			content := saveContent{ReadSources: save.ReadSources, Apps: save.Apps}
			first := c.keep(c.file("first", 0, content, map[string]string{"apps.tool": "one"}))
			content.UnreadSettings = []string{manifest.AllSettings}
			c.keep(c.file("second", 1, content, nil))
			c.now = c.now.Add(2 * time.Hour)
			if looks > 0 {
				c.switchOn(true)
			}
			for n := range looks {
				c.now = c.now.Add(time.Minute)
				notes.version = fmt.Sprint(2 + n)
				if r := c.refresh(SavesFlags{}); r.Save == nil {
					t.Fatalf("look %d saved nothing, so this proves nothing", n)
				}
			}
			for n := range 6 {
				c.now = c.now.Add(time.Hour)
				kept := c.keep(c.file(fmt.Sprint("later", n), 3+n, content, nil))
				if kept.NotChecked == nil || !slices.ContainsFunc(kept.NotChecked.Settings, func(s NotCheckedSettings) bool { return s.Module == "apps.tool" && s.SavedIn == first.ID }) {
					t.Fatalf("save %d names %+v, want the settings of the tool in %s", n, kept.NotChecked, first.ID)
				}
			}
			list, err := keptSavesFn().Read()
			if err != nil || !slices.ContainsFunc(list.Saves, func(s saves.Save) bool { return s.ID == first.ID && s.File != nil }) {
				t.Errorf("the save with the settings has no files any more (%v)", err)
			}
		})
	}
}

// A look was made from a save that lacks settings, and that save lost its files since. The person keeps
// its file again and goes back to the look. The settings are still named, and the save that has them
// keeps its files. After an answer the entry gets its earlier ID, without one it gets another.
func TestAFileKeptAgainForgetsNoMissingSettings(t *testing.T) {
	for _, answered := range []bool{false, true} {
		t.Run(fmt.Sprintf("the earlier ID %v", answered), func(t *testing.T) {
			notes, tool := winApp("winget", "Notes", "1"), winApp("winget", "Tool", "1")
			c := newPC(t, notes, tool, storeApp())
			save, err := manifest.LoadManifestOrBundle(c.madeNow(""))
			if err != nil {
				t.Fatal(err)
			}
			content := saveContent{ReadSources: save.ReadSources, Apps: save.Apps}
			first := c.keep(c.file("first", 0, content, map[string]string{"apps.tool": "one"}))
			content.UnreadSettings = []string{manifest.AllSettings}
			file := c.file("second", 1, content, nil)
			second := c.keep(file)
			c.now = c.now.Add(2 * time.Hour)
			c.switchOn(true)
			version := 1
			look := func(byHand bool) string {
				t.Helper()
				version++
				notes.version = fmt.Sprint(version)
				r := c.refresh(SavesFlags{ByHand: byHand})
				if r.Save == nil {
					t.Fatal("nothing was saved, so this proves nothing")
				}
				c.later()
				return r.Save.ID
			}
			back := func(to string) {
				t.Helper()
				if _, err := RunSaves(SavesFlags{Subcommand: "undo", ID: c.list().Newest.ID, To: to}); err != nil {
					t.Fatal(err.Message)
				}
				c.later()
			}
			byHand := func(hour int) KeptFile {
				next := content
				next.Apps = slices.Clone(content.Apps)
				next.Apps[0].Version = fmt.Sprint("7.", hour)
				return c.keep(c.file(fmt.Sprint("later", hour), hour, next, nil))
			}
			named := func(when string, kept KeptFile) {
				t.Helper()
				if kept.NotChecked == nil || !slices.ContainsFunc(kept.NotChecked.Settings, func(s NotCheckedSettings) bool { return s.Module == "apps.tool" && s.SavedIn == first.ID }) {
					t.Errorf("%s: names %+v, want the settings of the tool in %s", when, kept.NotChecked, first.ID)
				}
				list, err := keptSavesFn().Read()
				if err != nil || !slices.ContainsFunc(list.Saves, func(s saves.Save) bool { return s.ID == first.ID && s.File != nil }) {
					t.Errorf("%s: the save with the settings has no files any more (%v)", when, err)
				}
			}

			if answered {
				look(true)
				look(true)
			}
			looked := look(false)
			back(first.ID)
			back(looked)
			c.now = c.now.Add(9 * time.Hour)
			for hour := range 3 {
				byHand(4 + hour)
			}
			if again := c.keep(file); (again.ID == second.ID) != answered {
				t.Fatalf("the file has the ID %s and had %s, so this is another case", again.ID, second.ID)
			}
			back(looked)
			next := byHand(8)
			named("the next save", next)
			c.now = c.now.Add(time.Hour)
			tool.version = "2"
			looked = look(false)
			back(next.ID)
			back(looked)
			for hour := range 4 {
				named(fmt.Sprint("later save ", hour), byHand(13+hour))
				c.now = c.now.Add(2 * time.Hour)
			}
		})
	}
}
