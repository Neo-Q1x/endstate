// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// outBy gives each entry of leftOut with the word of the save for who gave each of its names.
func outBy(save *manifest.Manifest) (lines []string) {
	for _, entry := range save.LeftOut {
		lines = append(lines, byText(entry))
	}
	slices.Sort(lines)
	return lines
}

// A save by hand writes leftOut itself when a source gave no answer. It keeps the word for who gave each
// name, the update after it adds the name that a source gives the same entry, and the entry that a waiting
// app can be has no such word: it is no name of leftOut.
func TestASaveByHandKeepsWhoGaveEachLeftOutName(t *testing.T) {
	c, _, newer, rest := toolWorld(t)
	c.apps, c.fails["winget"] = append(slices.Clone(rest), newer), errors.New("no answer")
	mine, _ := c.saveByHand("", "uninstall_list:T312")
	file, err := manifest.LoadManifestOrBundle(mine)
	if err != nil {
		t.Fatal(err)
	}
	c.wantLines("who gave the names of the file", outBy(file), "uninstall_list:T312=person")
	c.wantLines("who gave the names of the kept save", outBy(c.newest()), "uninstall_list:T312=person")
	c.wantLines("the waiting record", waitingRecord(c.newest()), toolWaits)
	for _, w := range c.newest().WaitingApps {
		if w.MayBe.By != "" {
			t.Errorf("the entry that a waiting app can be says %q for who gave it, want no word", w.MayBe.By)
		}
	}

	// Winget answers: its package has the entry that the person left out.
	clear(c.fails)
	path, next, _ := c.updateNow()
	c.wantLines("who gave the names after an update", outBy(next), "winget:Example.Tool.3.12=source + uninstall_list:T312=person")
	c.keep(path)
	c.later()
	c.wantLines("who gave the names of the save that keeps the update", outBy(c.newest()), "winget:Example.Tool.3.12=source + uninstall_list:T312=person")

	// The person names the package itself.
	path, next, _ = c.updateNow("winget:Example.Tool.3.12")
	c.wantLines("who gave the names after the person named the package", outBy(next), "winget:Example.Tool.3.12=person + uninstall_list:T312=person")
	c.keep(path)
	c.wantLines("who gave the names of the last save", outBy(c.newest()), "winget:Example.Tool.3.12=person + uninstall_list:T312=person")
}

// The save before has an entry of the uninstall list which a setup installs from Winget. The person leaves
// out the package while that list is not read: the row of the save gives the name of the entry, and not they.
func TestARowOfTheSaveGivesANameToTheLeftOutApp(t *testing.T) {
	c := newSavesComputer(t, "windows")
	notes := manifest.App{ID: "notes", DisplayName: "Example Notes", SeenSource: "winget", SeenVersion: "1", Refs: map[string]string{"windows": "Example.Notes"}}
	paint := manifest.App{
		ID: "paint", DisplayName: "Example Paint", SeenSource: "uninstall_list", SeenVersion: "1", Refs: map[string]string{"windows": "Example.Paint"},
		Fingerprint: &manifest.InstallFingerprint{Key: "Paint_is1", Publisher: "Example"},
	}
	c.keep(c.file("before", 1, saveContent{ReadSources: []string{"winget", "uninstall_list"}, Apps: []manifest.App{notes, paint}}, nil))
	c.keep(c.file("mine", 2, saveContent{
		ReadSources: []string{"winget"}, Apps: []manifest.App{notes},
		LeftOut: []manifest.LeftOutApp{{Source: "winget", Ref: "Example.Paint", Name: "Example Paint", By: manifest.ByPerson}},
	}, nil))
	want := []string{"uninstall_list:Paint_is1=source", "winget:Example.Paint=person"}
	if got := outBy(c.newest()); !slices.Equal(got, want) {
		t.Errorf("who gave the names of the kept save: %q, want %q", got, want)
	}
	if got := appLines(c.newest()); len(got) != 1 {
		t.Errorf("the kept save has %q, want the notes alone", got)
	}
}

// Two readings of one left-out app are joined name by name. The choice of the person stays one, and a name
// that one reading has without a word, or with a word that this version does not know, gets none: the save
// does not say, and nobody makes it up.
func TestJoiningTwoReadingsKeepsWhoGaveEachName(t *testing.T) {
	name := func(ref, by string) manifest.LeftOutApp {
		return manifest.LeftOutApp{Source: "uninstall_list", Ref: ref, Publisher: "Example", Name: "Example Tool", By: by}
	}
	with := func(entry manifest.LeftOutApp, also ...manifest.LeftOutApp) manifest.LeftOutApp {
		entry.Also = also
		return entry
	}
	for _, row := range []struct {
		what     string
		was, now manifest.LeftOutApp
		want     string
	}{
		{"a source reads the name that the person chose", name("tool_1", manifest.ByPerson), name("tool_1", manifest.BySource), "uninstall_list:tool_1=person"},
		{"the person names what a source gave", with(name("tool_2", manifest.BySource), name("tool_1", manifest.ByPerson)), name("tool_2", manifest.ByPerson),
			"uninstall_list:tool_2=person + uninstall_list:tool_1=person"},
		{"a source reads the name that a source gave", with(name("tool_2", manifest.BySource), name("tool_1", manifest.ByPerson)), name("tool_2", manifest.BySource),
			"uninstall_list:tool_2=source + uninstall_list:tool_1=person"},
		{"a source gives a new name", name("tool_1", manifest.ByPerson), name("tool_2", manifest.BySource), "uninstall_list:tool_2=source + uninstall_list:tool_1=person"},
		{"a source reads a name with a word that this version does not know", name("tool_1", "likeness"), name("tool_1", manifest.BySource), "uninstall_list:tool_1="},
		{"the person names what has a word that this version does not know", name("tool_1", "likeness"), name("tool_1", manifest.ByPerson), "uninstall_list:tool_1=person"},
		{"a source reads a name without a word", name("tool_1", ""), name("tool_1", manifest.BySource), "uninstall_list:tool_1="},
		{"a source gives a new name beside one without a word", name("tool_1", ""), with(name("tool_1", manifest.BySource), name("tool_help", manifest.BySource)),
			"uninstall_list:tool_1= + uninstall_list:tool_help=source"},
	} {
		if got := byText(joinLeftOut(row.was, row.now)); got != row.want {
			t.Errorf("%s: %q, want %q", row.what, got, row.want)
		}
	}
}
