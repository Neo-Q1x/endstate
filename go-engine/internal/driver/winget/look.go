// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package winget

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/packagesource"
	"github.com/Artexis10/endstate/go-engine/internal/snapshot"
)

const (
	// mostRounds is how often lookFor asks about an app that Winget did not find.
	mostRounds = 3
	// mostSilent is the number of failed searches in a row after which lookFor stops asking. A source that
	// does not answer would otherwise cost one wait for each app.
	mostSilent = 2
)

// errNoAnswer means that Winget never said clearly whether an app is installed.
var errNoAnswer = unreadable("it does not say whether the app is installed")

// look is what lookFor knows about one app. Without an app and without an error, it is not installed.
type look struct {
	apps []snapshot.SnapshotApp
	err  error
}

// lookFor says for each of refs whether it is installed. Everything in this package that says "not installed"
// after a question about one app asks here.
//
// ask puts the question about one app. It gives errNoInstalledApp when Winget searched the source and ended
// with 0x8A150014. That code does not say which of two things happened: the app is missing, or another program
// used the data of Winget and it could not read the installed apps at that moment. A list of all apps tells
// them apart, because Windows always has some. It has to be read after the question, and work at its first try:
// after a second try, nobody knows what Winget could read at the time of the question. So lookFor then waits
// and asks again. One list is enough for all apps of a round. An app that the list names is installed.
//
// Some lists can lack an installed app: the one of the Store has only the apps that Winget itself installed, and
// a row that Winget cut can be the app or another one. Such an app is missing when Winget does not find it
// twice, each time with a good list behind it. So one busy moment at the question makes no app missing.
func lookFor(ctx context.Context, refs []string, source string, ask func(ref string) ([]snapshot.SnapshotApp, error), list func() ([]snapshot.SnapshotApp, error)) map[string]look {
	looks := make(map[string]look, len(refs))
	// A setup can have one app twice. Two questions in one round are no two proofs.
	var once []string
	for _, ref := range refs {
		if !slices.Contains(once, ref) {
			once = append(once, ref)
		}
	}
	refs = once
	notFoundOnce := map[string]bool{} // with a good list that can lack the app
	for round := range mostRounds {
		var open []string
		silent := 0
		for _, ref := range refs {
			if silent == mostSilent {
				looks[ref] = look{err: driver.ErrUpdatesUnreachable}
				continue
			}
			apps, err := ask(ref)
			if errors.Is(err, driver.ErrUpdatesUnreachable) {
				silent++
			} else {
				silent = 0
			}
			if errors.Is(err, errNoInstalledApp) {
				open, err = append(open, ref), errNoAnswer
			}
			looks[ref] = look{apps, err}
		}
		if refs = open; len(refs) == 0 {
			break
		}

		all, err := list()
		if readNoApp(err) {
			if round < mostRounds-1 {
				if err := pause(ctx); err != nil {
					return withError(looks, refs, err)
				}
			}
			continue
		}
		var unsure *snapshot.Unsure
		if err != nil && !errors.As(err, &unsure) {
			return withError(looks, refs, err)
		}
		refs = slices.DeleteFunc(refs, func(ref string) bool {
			named := slices.DeleteFunc(slices.Clone(all), func(app snapshot.SnapshotApp) bool { return !strings.EqualFold(app.ID, ref) })
			canLack := source == packagesource.MSStore || unsure != nil && unsure.MayLack(ref)
			if len(named) == 0 && canLack && !notFoundOnce[ref] {
				notFoundOnce[ref] = true
				return false
			}
			looks[ref] = look{apps: named}
			return true
		})
	}
	return looks
}

func withError(looks map[string]look, refs []string, err error) map[string]look {
	for _, ref := range refs {
		looks[ref] = look{err: err}
	}
	return looks
}

// readNoApp says that a list of all apps failed because Winget could not read them.
func readNoApp(err error) bool {
	return errors.Is(err, errNoInstalledApp) || errors.Is(err, snapshot.ErrNoInstalledApp)
}

// pause gives another program time to end what it does with the data of Winget.
func pause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(retryDelay):
		return nil
	}
}
