// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build windows && windowsproof

package windowsproof

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/wingettable"
)

// TestHowOftenABusyWingetFindsNoApp only reports. The engine takes 0x8A150014 about one app as "missing" only
// with a list of all apps behind it, because a Winget that another program disturbs is said to give the same
// code. This test disturbs it: several calls at once, and many in quick succession. It asks for all apps, and
// for one that is installed, so each 0x8A150014 is wrong.
func TestHowOftenABusyWingetFindsNoApp(t *testing.T) {
	const noAppFound = 0x8A150014
	all := []string{"list", "--source", "winget", "--accept-source-agreements", "--disable-interactivity"}
	quiet := askWinget(t.Context(), all...)
	t.Log("alone, ", quiet)
	logText(t, quiet.text)
	rows := wingettable.Read(quiet.text).Rows
	known := slices.IndexFunc(rows, func(row wingettable.Row) bool { return row.Source == "winget" && !row.Cut() })
	if known < 0 {
		say(t, fmt.Sprintf("Reported: Winget lists no app of its own source here, so nothing was asked: %v", quiet))
		return
	}
	one := []string{"list", "--id", rows[known].Ref, "--source", "winget", "-e", "--accept-source-agreements", "--disable-interactivity"}

	texts := []string{quiet.text} // each text is in the log once
	report := func(when string, answers []wingetAnswer) {
		wrong, others := 0, 0
		for i, a := range answers {
			at := slices.Index(texts, a.text)
			if at < 0 {
				at, texts = len(texts), append(texts, a.text)
				defer func() {
					t.Logf("text %d:", at)
					logText(t, a.text)
				}()
			}
			t.Logf("%s, call %d, text %d: %v", when, i+1, at, a)
			switch {
			case a.code == noAppFound:
				wrong++
			case a.code != 0 || a.err != nil:
				others++
			}
		}
		say(t, fmt.Sprintf("Reported: %s, %d of %d calls ended with %#x, and %d with another error", when, wrong, len(answers), noAppFound, others))
	}
	atOnce := func(calls ...[]string) []wingetAnswer {
		answers := make([]wingetAnswer, len(calls))
		var running sync.WaitGroup
		for i, args := range calls {
			running.Go(func() { answers[i] = askWinget(t.Context(), args...) })
		}
		running.Wait()
		return answers
	}

	var together, after, beside []wingetAnswer
	for range 4 {
		together = append(together, atOnce(all, one, all, one, all, one, all, one)...)
	}
	report("8 lists at once", together)
	for range 15 {
		after = append(after, askWinget(t.Context(), one...), askWinget(t.Context(), all...))
	}
	report("one list after the other", after)
	update := []string{"source", "update", "--disable-interactivity"}
	for range 4 {
		answers := atOnce(update, one, all, one, all)
		t.Log(answers[0])
		beside = append(beside, answers[1:]...)
	}
	report("4 lists beside an update of the sources", beside)
}
