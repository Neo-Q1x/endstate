// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

func TestKeepAfterAClockThatWasAhead(t *testing.T) {
	c := newSavesComputer(t, "windows")
	was, now := savesNowFn, savesDay
	t.Cleanup(func() { savesNowFn = was })
	savesNowFn = func() time.Time { return now }
	save := func(version string) saveContent {
		return saveContent{ReadSources: allOfWindows, Apps: []manifest.App{wingetApp("Tool", "tool", version)}}
	}
	const year = 24 * 365
	now = savesDay.Add(year * time.Hour)
	c.keep(c.file("ahead", year, save("1"), nil))
	for day, version := range []string{"2", "3", "4", "5", "6"} {
		now = savesDay.Add(time.Duration(24*day+1) * time.Hour)
		kept := c.keep(c.file("day"+version, 24*day, save(version), nil))
		if !kept.Newest || c.newest().Apps[0].SeenVersion != version {
			t.Fatalf("version %s: %+v, and the newest save has %s", version, kept, c.newest().Apps[0].SeenVersion)
		}
	}
}

func TestKeepBringsBackALostCopy(t *testing.T) {
	for name, damage := range map[string]func(string) error{
		"gone": os.Remove,
		"cut":  func(path string) error { return os.Truncate(path, 20) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newSavesComputer(t, "windows")
			path := c.file("mine", 0, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{wingetApp("Tool", "tool", "1")}}, map[string]string{"apps.tool": "one"})
			first := c.keep(path)
			before := c.tree()
			if err := damage(c.list().Newest.File); err != nil {
				t.Fatal(err)
			}
			again := c.keep(path)
			if !again.Newest || again.ID != first.ID || len(c.list().History) != 1 {
				t.Errorf("%+v, want %+v", again, first)
			}
			after := c.tree()
			delete(before, "index.json")
			delete(after, "index.json")
			if !reflect.DeepEqual(after, before) {
				t.Error("the copy is not the one that was there")
			}
		})
	}
}

// A save takes from the one before it what it could not read. When the copy of that one is lost, the engine
// still has the save before.
func TestASaveAfterALostCopyLosesNoApp(t *testing.T) {
	const day = 24
	for name, damage := range map[string]func(string) error{
		"whole": func(string) error { return nil },
		"gone":  os.Remove,
		"cut":   func(path string) error { return os.Truncate(path, 20) },
	} {
		for _, again := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, the same file again %v", name, again), func(t *testing.T) {
				c := newSavesComputer(t, "windows")
				tool := wingetApp("Tool", "tool", "1")
				tool.Driver, tool.SeenSource = "chocolatey", "chocolatey"
				first := c.keep(c.file("first", 0, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{wingetApp("Go", "go", "1"), tool}}, map[string]string{"apps.go": "one", "apps.tool": "one"}))
				silent := func(name string, hours int) string {
					return c.file(name, hours, saveContent{ReadSources: []string{"msstore", "uninstall_list", "winget"}, UnreadSettings: []string{"*"}, Apps: []manifest.App{wingetApp("Go", "go", "2")}}, nil)
				}
				path := silent("second", day)
				c.keep(path)
				if err := damage(c.list().Newest.File); err != nil {
					t.Fatal(err)
				}
				if !again {
					path = silent("third", 2*day)
				}
				kept := c.keep(path)
				if apps := c.newest().Apps; !kept.Newest || len(apps) != 2 {
					t.Errorf("%+v, apps %+v", kept, apps)
				}
				if missed := kept.NotChecked; missed == nil || len(missed.Apps) != 1 || len(missed.Settings) != 2 || missed.Settings[0].SavedIn != first.ID || missed.Settings[1].SavedIn != first.ID {
					t.Errorf("not checked %+v, want the tool, and the settings of both in %s", missed, first.ID)
				}
			})
		}
	}
}

// The person left an app out of the save that is lost. The save before still has it, and it stays out.
func TestALeftOutAppStaysOutAfterALostCopy(t *testing.T) {
	const day = 24
	for name, damage := range map[string]func(string) error{"whole": func(string) error { return nil }, "gone": os.Remove} {
		t.Run(name, func(t *testing.T) {
			c := newSavesComputer(t, "windows")
			golang, tool := wingetApp("Go", "go", "1"), wingetApp("Tool", "tool", "1")
			tool.Driver, tool.SeenSource = "chocolatey", "chocolatey"
			out := manifest.LeftOutApp{Source: "chocolatey", Ref: "Example.Tool", Name: "Example Tool", Key: "tool", Publisher: "Example"}
			c.keep(c.file("first", 0, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang, tool}}, nil))
			c.keep(c.file("second", day, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang}, LeftOut: []manifest.LeftOutApp{out}}, nil))
			if err := damage(c.list().Newest.File); err != nil {
				t.Fatal(err)
			}
			for n, file := range []string{"third", "fourth"} {
				c.keep(c.file(file, (n+2)*day, saveContent{ReadSources: []string{"msstore", "uninstall_list", "winget"}, Apps: []manifest.App{golang}}, nil))
				if save := c.newest(); len(save.Apps) != 1 || len(save.LeftOut) != 1 || save.LeftOut[0].Ref != out.Ref {
					t.Errorf("%s: apps %+v, left out %+v", file, save.Apps, save.LeftOut)
				}
			}
		})
	}
}

// The person took an app in again with the save that is lost. The save before still leaves it out, and that
// choice does not come back.
func TestAnAppTakenInAgainStaysInAfterALostCopy(t *testing.T) {
	const day = 24
	c := newSavesComputer(t, "windows")
	golang, tool := wingetApp("Go", "go", "1"), wingetApp("Tool", "tool", "1")
	tool.Driver, tool.SeenSource = "chocolatey", "chocolatey"
	out := manifest.LeftOutApp{Source: "chocolatey", Ref: "Example.Tool", Name: "Example Tool", Key: "tool", Publisher: "Example"}
	c.keep(c.file("first", 0, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang}, LeftOut: []manifest.LeftOutApp{out}}, nil))
	c.keep(c.file("second", day, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang, tool}}, nil))
	if err := os.Remove(c.list().Newest.File); err != nil {
		t.Fatal(err)
	}
	entry := listedApp("tool-entry", "Example Tool", "tool", "1") // Chocolatey does not say that it is its own
	c.keep(c.file("third", 2*day, saveContent{ReadSources: []string{"msstore", "uninstall_list", "winget"}, Apps: []manifest.App{golang, entry}}, nil))
	if save := c.newest(); len(save.Apps) != 2 || len(save.LeftOut) != 0 {
		t.Errorf("apps %+v, left out %+v", save.Apps, save.LeftOut)
	}
}

// One changed byte of a settings file costs no app: the list of the apps can still be read.
func TestASaveAfterACopyWithADamagedFileLosesNoApp(t *testing.T) {
	c := newSavesComputer(t, "windows")
	golang, tool := wingetApp("Go", "go", "1"), wingetApp("Tool", "tool", "1")
	tool.Driver, tool.SeenSource = "chocolatey", "chocolatey"
	c.keep(c.file("first", 0, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang}}, nil))
	c.keep(c.file("second", 24, saveContent{ReadSources: allOfWindows, Apps: []manifest.App{golang, tool}}, nil))
	copied, err := os.OpenFile(c.list().Newest.File, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = copied.Write([]byte{0})
	if err := errors.Join(err, copied.Close()); err != nil {
		t.Fatal(err)
	}
	kept := c.keep(c.file("third", 48, saveContent{ReadSources: []string{"msstore", "uninstall_list", "winget"}, Apps: []manifest.App{golang}}, nil))
	if len(c.newest().Apps) != 2 || kept.NotChecked == nil || len(kept.NotChecked.Apps) != 1 {
		t.Errorf("%+v, apps %+v", kept.NotChecked, c.newest().Apps)
	}
}

// A disk without room is no fault of the file.
func TestACopyThatCannotBeWrittenIsNoDamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mine")
	write(t, path, "text")
	var full *notWritten
	if _, err := copyAndHash(path, filepath.Join(t.TempDir(), "no-folder", "copy")); !errors.As(err, &full) {
		t.Errorf("%v", err)
	}
	closed, err := os.Create(filepath.Join(t.TempDir(), "closed"))
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	if _, err := (copyWriter{closed}).Write([]byte("text")); !errors.As(err, &full) {
		t.Errorf("%v", err)
	}
	if _, err := copyAndHash(path+"-none", path+"-copy"); err == nil || errors.As(err, &full) {
		t.Errorf("%v", err)
	}
}

// The setup that a caller goes on with keeps its list of what stays.
func TestWhatComesLeavesTheListOfTheSetupAlone(t *testing.T) {
	staying := []manifest.Staying{{ModuleID: "apps.tool", Path: "configs/tool/a.json"}, {ModuleID: "apps.tool", Path: "configs/tool/b.json"}}
	mf := manifest.Manifest{Staying: append([]manifest.Staying(nil), staying...), Restore: []manifest.RestoreEntry{{Type: "copy", Source: "./configs/tool/a.json", Target: "~/.config/tool/a.json"}}}
	host := mf
	leaveOutWhatComes(&host)
	if len(host.Staying) != 1 || !reflect.DeepEqual(mf.Staying, staying) {
		t.Errorf("host %+v, setup %+v", host.Staying, mf.Staying)
	}
}
