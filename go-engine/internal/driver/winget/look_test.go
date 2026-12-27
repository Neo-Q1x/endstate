// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package winget

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/snapshot"
)

// step is a call, "?ref" for the question about one app or "list", and what Winget gives to it.
type step struct {
	call string
	apps []snapshot.SnapshotApp
	err  error
}

// play expects these calls in this order.
func play(t *testing.T, name string, steps []step) (ask func(string) ([]snapshot.SnapshotApp, error), list func() ([]snapshot.SnapshotApp, error), done func()) {
	next := func(call string) ([]snapshot.SnapshotApp, error) {
		if len(steps) == 0 || steps[0].call != call {
			t.Fatalf("%s: call %q, left %+v", name, call, steps)
		}
		now := steps[0]
		steps = steps[1:]
		return now.apps, now.err
	}
	return func(ref string) ([]snapshot.SnapshotApp, error) { return next("?" + ref) },
		func() ([]snapshot.SnapshotApp, error) { return next("list") },
		func() {
			if len(steps) > 0 {
				t.Errorf("%s: not called: %+v", name, steps)
			}
		}
}

func TestLookFor(t *testing.T) {
	defer func(was time.Duration) { retryDelay = was }(retryDelay)
	retryDelay = 0
	one := func(refs ...string) (apps []snapshot.SnapshotApp) {
		for _, ref := range refs {
			apps = append(apps, snapshot.SnapshotApp{ID: ref, Version: "1"})
		}
		return apps
	}
	busy, silent := snapshot.ErrNoInstalledApp, driver.ErrUpdatesUnreachable
	cut := &snapshot.Unsure{IDs: []string{"Example.B…"}}
	for name, tc := range map[string]struct {
		refs  string
		steps []step
		want  string // for each app: + is installed, - is missing, ? has no answer
		err   error  // of each app without an answer
	}{
		"nothing to ask":       {"", nil, "", nil},
		"each is there":        {"A B", []step{{"?A", one("A"), nil}, {"?B", one("B"), nil}}, "++", nil},
		"missing without 0x14": {"A", []step{{"?A", nil, nil}}, "-", nil},
		"one list for all":     {"A B C", []step{{"?A", nil, errNoInstalledApp}, {"?B", one("B"), nil}, {"?C", nil, errNoInstalledApp}, {"list", one("X"), nil}}, "-+-", nil},
		"the list names one":   {"A B", []step{{"?A", nil, errNoInstalledApp}, {"?B", nil, errNoInstalledApp}, {"list", one("X", "a"), nil}}, "+-", nil},
		"asked again, there":   {"A B", []step{{"?A", nil, errNoInstalledApp}, {"?B", nil, errNoInstalledApp}, {"list", nil, busy}, {"?A", one("A"), nil}, {"?B", nil, errNoInstalledApp}, {"list", one("X"), nil}}, "+-", nil},
		"busy to the end":      {"A", []step{{"?A", nil, errNoInstalledApp}, {"list", nil, busy}, {"?A", nil, errNoInstalledApp}, {"list", nil, busy}, {"?A", nil, errNoInstalledApp}, {"list", nil, busy}}, "?", errNoAnswer},
		"the list fails":       {"A B", []step{{"?A", nil, errNoInstalledApp}, {"?B", one("B"), nil}, {"list", nil, silent}}, "?+", silent},
		"a cut row":            {"Example.Big Other", []step{{"?Example.Big", nil, errNoInstalledApp}, {"?Other", nil, errNoInstalledApp}, {"list", one("X"), cut}, {"?Example.Big", one("Example.Big"), nil}}, "+-", nil},
		"a cut row, missing":   {"Example.Big", []step{{"?Example.Big", nil, errNoInstalledApp}, {"list", one("X"), cut}, {"?Example.Big", nil, errNoInstalledApp}, {"list", one("X"), cut}}, "-", nil},
		"a cut row, then busy": {"Example.Big", []step{{"?Example.Big", nil, errNoInstalledApp}, {"list", one("X"), cut}, {"?Example.Big", nil, errNoInstalledApp}, {"list", nil, busy}, {"?Example.Big", nil, errNoInstalledApp}, {"list", nil, busy}}, "?", errNoAnswer},
		"one search fails":     {"A B C D", []step{{"?A", nil, silent}, {"?B", one("B"), nil}, {"?C", nil, silent}, {"?D", nil, nil}}, "?+?-", silent},
		"two fail in a row":    {"A B C D", []step{{"?A", one("A"), nil}, {"?B", nil, silent}, {"?C", nil, silent}}, "+???", silent},
		"found before silence": {"A B C D", []step{{"?A", nil, errNoInstalledApp}, {"?B", nil, silent}, {"?C", nil, silent}, {"list", one("X"), nil}}, "-???", silent},
	} {
		ask, list, done := play(t, name, tc.steps)
		refs := strings.Fields(tc.refs)
		looks := lookFor(context.Background(), refs, "winget", ask, list)
		done()
		got := ""
		for _, ref := range refs {
			switch look := looks[ref]; {
			case look.err != nil:
				if got += "?"; !errors.Is(look.err, tc.err) {
					t.Errorf("%s: %s: %v", name, ref, look.err)
				}
			case len(look.apps) > 0:
				got += "+"
			default:
				got += "-"
			}
		}
		if got != tc.want || len(looks) != len(refs) {
			t.Errorf("%s: %q, want %q: %+v", name, got, tc.want, looks)
		}
	}

	// One app that a setup has twice is asked about once in each round, so the second round can still find it.
	big := "Example.Big"
	ask, list, done := play(t, "twice", []step{{"?" + big, nil, errNoInstalledApp}, {"list", one("X"), cut}, {"?" + big, one(big), nil}})
	if looks := lookFor(context.Background(), []string{big, big}, "winget", ask, list); len(looks) != 1 || len(looks[big].apps) != 1 {
		t.Errorf("twice: %+v", looks)
	}
	done()

	ctx, stop := context.WithCancel(context.Background())
	ask, _, _ = play(t, "stopped", []step{{"?A", nil, errNoInstalledApp}})
	retryDelay = time.Hour
	got := lookFor(ctx, []string{"A"}, "winget", ask, func() ([]snapshot.SnapshotApp, error) { stop(); return nil, busy })["A"]
	if !errors.Is(got.err, context.Canceled) {
		t.Errorf("stopped: %+v", got)
	}
}

// computer plays a Winget that cannot read the installed apps at some of its calls.
type computer struct {
	installed []string // the apps of the Store that the list does not name
	busyAt    []int    // the calls of Winget, from 0
	calls     []string
}

func (c *computer) isBusy(call string) bool {
	c.calls = append(c.calls, call)
	return slices.Contains(c.busyAt, len(c.calls)-1)
}

func (c *computer) driver(t *testing.T) *WingetDriver {
	list, run, delay := takeSnapshotSourceFn, runWinget, retryDelay
	t.Cleanup(func() { takeSnapshotSourceFn, runWinget, retryDelay = list, run, delay })
	retryDelay = 0
	takeSnapshotSourceFn = func(string) ([]snapshot.SnapshotApp, error) {
		if c.isBusy("list") {
			return nil, snapshot.ErrNoInstalledApp
		}
		return []snapshot.SnapshotApp{{Name: "Example Paint", ID: "9NBLGGH4NNS0", Version: "3.1"}}, nil
	}
	runWinget = func(_ context.Context, cmd *exec.Cmd, _ ...string) (string, int, error) {
		ref := cmd.Args[slices.Index(cmd.Args, "--id")+1]
		if c.isBusy(ref) || !slices.Contains(c.installed, ref) {
			return nothingFound, -1978335212, nil // 0x8A150014
		}
		return wingetTable(english, []string{"Example Notes", ref, "2.5", "", ""}), 0, nil
	}
	return New()
}

// Winget can be busy at each single call of a command, and at two of them one after the other. No installed app
// may count as missing then, and no missing app as installed.
func TestABusyWingetMakesNoAppMissing(t *testing.T) {
	const first, second, gone = "9NBLGGH4NNS1", "9NBLGGH4NNS2", "9NBLGGH4NNS3"
	for at := range 9 {
		for _, busyAt := range [][]int{{at}, {at, at + 1}} {
			t.Run(fmt.Sprint(busyAt), func(t *testing.T) {
				c := &computer{installed: []string{first, second}, busyAt: busyAt}
				got, err := c.driver(t).DetectBatchSource([]string{first, gone, second}, "msstore")
				if errors.Is(err, snapshot.ErrNoInstalledApp) && slices.Equal(busyAt, []int{0, 1}) {
					return // the first list failed twice, and no app has an answer
				}
				if err != nil {
					t.Fatal(err, c.calls)
				}
				for ref, app := range got {
					if app.Err != nil || app.Installed != (ref != gone) {
						t.Errorf("%s: %+v after %q", ref, app, c.calls)
					}
				}
			})
		}
	}
}

// A rollback writes a missing package into its history as removed, so a busy Winget may not make one.
func TestIsMissing(t *testing.T) {
	const ref = "9NBLGGH4NNS1"
	for name, tc := range map[string]struct {
		c     computer
		want  error
		calls []string
	}{
		"missing":                 {computer{}, nil, []string{"list", ref, "list"}},
		"missing, asked again":    {computer{busyAt: []int{0}}, nil, []string{"list", ref, "list", ref, "list"}},
		"still there, not listed": {computer{installed: []string{ref}}, errStillThere, []string{"list", ref}},
		"still there":             {computer{installed: []string{ref}, busyAt: []int{0}}, errStillThere, []string{"list", ref}},
		"Winget is busy all day":  {computer{busyAt: []int{0, 1, 2, 3, 4}}, errNoAnswer, []string{"list", ref, "list", ref, "list"}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := tc.c.driver(t).isMissing(ref, "msstore"); !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) || !slices.Equal(tc.c.calls, tc.calls) {
				t.Errorf("%v after %q", err, tc.c.calls)
			}
		})
	}
	if err := (&computer{}).driver(t).isMissing("9NBLGGH4NNS0", "msstore"); !errors.Is(err, errStillThere) {
		t.Errorf("an app that the list names: %v", err)
	}
}

// One question that hangs ends by itself, and after two of them the other apps are not asked about.
func TestAQuestionWithoutAnAnswerEnds(t *testing.T) {
	c := &computer{}
	winget := c.driver(t)
	limit := questionLimit
	t.Cleanup(func() { questionLimit = limit })
	questionLimit = 20 * time.Millisecond
	asked := 0
	runWinget = func(ctx context.Context, _ *exec.Cmd, _ ...string) (string, int, error) {
		asked++
		<-ctx.Done()
		return "", 0, ctx.Err()
	}
	refs := []string{"9NBLGGH4NNS1", "9NBLGGH4NNS2", "9NBLGGH4NNS3", "9NBLGGH4NNS4"}
	got, err := winget.DetectBatchSource(refs, "msstore")
	if err != nil || asked != mostSilent {
		t.Fatalf("%v after %d questions", err, asked)
	}
	for _, ref := range refs {
		if !errors.Is(got[ref].Err, driver.ErrUpdatesUnreachable) {
			t.Errorf("%s: %+v", ref, got[ref])
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, _, err := winget.run(ctx)("list"); !errors.Is(err, context.Canceled) {
		t.Errorf("a question that its caller ended: %v", err)
	}
}
