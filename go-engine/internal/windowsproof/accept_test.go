// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build windows && windowsproof

package windowsproof

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// wingetAnswer is what one call of Winget gave.
type wingetAnswer struct {
	call, text string
	code       uint32
	err        error // it did not start, or did not end by itself
	took       time.Duration
}

func (a wingetAnswer) String() string {
	return fmt.Sprintf("winget %s: exit code %#x after %s, %v", a.call, a.code, a.took.Round(time.Millisecond), a.err)
}

// askWinget can run beside others, so it does not end the test.
func askWinget(ctx context.Context, args ...string) wingetAnswer {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	began := time.Now()
	cmd := exec.CommandContext(ctx, "winget", args...)
	out, err := cmd.Output()
	a := wingetAnswer{call: strings.Join(args, " "), text: string(out), took: time.Since(began), err: ctx.Err()}
	if cmd.ProcessState == nil {
		a.err = err
	} else {
		a.code = uint32(cmd.ProcessState.ExitCode())
	}
	return a
}

// logText writes a text of Winget into the log of the job, with the signs that nobody sees.
func logText(t *testing.T, text string) {
	t.Helper()
	for line := range strings.Lines(text) {
		t.Logf("%q", line)
	}
}

// TestWhatWingetSaysAtTheFirstCallForTheStore only reports. The engine reads the answer behind the agreements of
// the Store, and this is their real text. The test has to be the first one that asks the Store, so it is in the
// first file of the package: Go runs the files in the order of their names.
func TestWhatWingetSaysAtTheFirstCallForTheStore(t *testing.T) {
	const (
		noSuchApp    = "9ZZZZZZZZZZZ"
		appInstaller = "9NBLGGH4NNS1" // it brings Winget itself, and Winget did not install it
	)
	question := []string{"list", "--id", noSuchApp, "--source", "msstore", "-e", "--disable-interactivity"}
	accepting := append(question[:len(question):len(question)], "--accept-source-agreements")
	var answers []wingetAnswer
	for _, args := range [][]string{
		question, accepting, accepting,
		{"list", "--id", appInstaller, "--source", "msstore", "-e", "--accept-source-agreements", "--disable-interactivity"},
		{"list", "--source", "msstore", "--accept-source-agreements", "--disable-interactivity"},
	} {
		a := askWinget(t.Context(), args...)
		answers = append(answers, a)
		t.Log(a)
		logText(t, a.text)
	}
	asked, listed := answers[3], answers[4]
	say(t, fmt.Sprintf("Reported: an app of the Store that Winget did not install: the question about it ended with %#x and names it: %v. The list of the Store ended with %#x and names it: %v",
		asked.code, strings.Contains(asked.text, appInstaller), listed.code, strings.Contains(listed.text, appInstaller)))
	const notAccepted = 0x8A150046
	switch before, first, later := answers[0], answers[1], answers[2]; {
	case first.err != nil || later.err != nil:
		say(t, fmt.Sprintf("Reported: the Store gave no answer: %v, then %v", first.err, later.err))
	case before.code != notAccepted && first.text == later.text:
		say(t, "Reported: somebody accepted the agreements of the Store on this computer before the test, so their text did not come")
	default:
		say(t, fmt.Sprintf("Reported: before the agreements of the Store were accepted, Winget ended with %#x. The first call that accepts them has %d lines and ends with %#x, and the next one has %d lines and ends with %#x. The log has the texts",
			before.code, strings.Count(first.text, "\n"), first.code, strings.Count(later.text, "\n"), later.code))
	}
}
