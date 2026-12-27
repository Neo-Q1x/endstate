// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package saves

import (
	"fmt"
	"os"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/keep"
)

// A save from a clock that was a year ahead does not stand before the ones that come after it.
func TestAClockThatWasAheadOrdersNothing(t *testing.T) {
	s := newStore(t)
	const year = 60 * 24 * 365
	first := add(t, s, ByHand, 0, "first").Current
	ahead := add(t, s, ByHand, year, "ahead").Current
	var made []string
	for day := 1; day <= 5; day++ {
		list, err := s.Read()
		ok(t, err)
		at, now := minute(60*24*day), minute(60*24*day+3)
		equal(t, "Older", list.Older(at, now), false)
		current, _ := list.CurrentAt(at, now)
		equal(t, "CurrentAt", current.ID, append([]string{first, ahead}, made...)[day])
		notes := Notes{Blocked: []Block{{Source: "winget", Ref: "Example.Paint", Since: minute(year)}}}
		list, err = s.Add(list, NewSave{Kind: ByHand, At: at, Now: now, File: source(t, fmt.Sprint(day))}, notes)
		ok(t, err)
		made = append(made, list.Current)
		equal(t, "newest", list.Saves[0].ID, list.Current)
		equal(t, "blocks", len(list.Notes.Blocked), 0)
		whole(t, s, list)
	}
	list := read(t, s)
	for _, id := range made[2:] {
		save, _ := list.find(id)
		equal(t, "files of "+id, save.hasFiles(), true)
	}
	// Among the ones that the clock can have made, the time still counts.
	equal(t, "Older", list.Older(minute(60*24*4), minute(60*24*6)), true)
}

// The person still has the file of a save whose copy is gone. Keeping it again brings the copy back.
func TestTheSameFileBringsBackALostCopy(t *testing.T) {
	hand := func(t *testing.T, m int) NewSave {
		return NewSave{Kind: ByHand, At: minute(m), Now: minute(100), File: source(t, "mine"), PersonFile: "one", PersonHash: "hash", Content: keep.Content{}}
	}
	lose := func(t *testing.T, s *Store, save Save) {
		ok(t, os.Remove(s.Path(*save.File)))
		sound, err := s.Whole(save)
		ok(t, err)
		equal(t, "Whole", sound, false)
	}
	check := func(t *testing.T, s *Store, list List, history bool, wantCurrent string) List {
		older, err := s.ForHistory(list, "hash", minute(1), minute(100))
		ok(t, err)
		equal(t, "ForHistory", older, history)
		list, err = s.Add(list, hand(t, 1), list.Notes)
		ok(t, err)
		again, _ := list.OfFile("hash")
		sound, err := s.Whole(again)
		ok(t, err)
		equal(t, "Whole", sound, true)
		if wantCurrent == "" {
			wantCurrent = again.ID
		}
		equal(t, "current", list.Current, wantCurrent)
		whole(t, s, list)
		return list
	}

	t.Run("the current one", func(t *testing.T) {
		s := newStore(t)
		first := add(t, s, ByHand, 0, "first").Current
		list, err := s.Add(read(t, s), hand(t, 1), Notes{})
		ok(t, err)
		mine, _ := list.CurrentSave()
		lose(t, s, mine)
		list = check(t, s, list, false, mine.ID)
		equal(t, "saves", len(list.Saves), 2)
		again, _ := list.CurrentSave()
		equal(t, "built on", again.Before, first)
	})
	t.Run("one before the current one", func(t *testing.T) {
		s := newStore(t)
		list, err := s.Add(read(t, s), hand(t, 1), Notes{})
		ok(t, err)
		mine, _ := list.CurrentSave()
		list = add(t, s, Update, 5, "update")
		current, _ := list.CurrentSave()
		lose(t, s, mine)
		check(t, s, list, true, current.ID)
	})
	t.Run("one that the current save needs", func(t *testing.T) {
		s := newStore(t)
		list, err := s.Add(read(t, s), hand(t, 1), Notes{})
		ok(t, err)
		mine, _ := list.CurrentSave()
		list = add(t, s, Automatic, 5, "auto") // its answered file is the one of the save by hand
		lose(t, s, mine)
		list = check(t, s, list, false, "")
		for _, id := range list.Chosen {
			_, there := list.find(id)
			equal(t, "chosen "+id, there, true)
		}
		add(t, s, Automatic, 7, "the next one works")
	})
}
