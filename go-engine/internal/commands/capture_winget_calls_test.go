// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/events"
	"github.com/Artexis10/endstate/go-engine/internal/snapshot"
	"github.com/Artexis10/endstate/go-engine/internal/wingettable/tabletest"
)

type wingetEnded int

func (e wingetEnded) Error() string { return "winget ended" }
func (e wingetEnded) ExitCode() int { return int(int32(uint32(e))) }

// withWingetAnswers answers each call of a capture by its kind, "export", "details" or "names", and by its source.
func withWingetAnswers(t *testing.T, answer func(kind, source string, attempt int) (out string, err error)) *[]string {
	t.Helper()
	list, file, delay := snapshot.ExecCommand, snapshot.ExecCommandWithFile, snapshotRetryDelay
	export, names, details := wingetExportSourceFn, takeSnapshotSourceFn, wingetDetailsSourceFn
	t.Cleanup(func() {
		snapshot.ExecCommand, snapshot.ExecCommandWithFile, snapshotRetryDelay = list, file, delay
		wingetExportSourceFn, takeSnapshotSourceFn, wingetDetailsSourceFn = export, names, details
	})
	snapshotRetryDelay = 0
	wingetExportSourceFn, takeSnapshotSourceFn, wingetDetailsSourceFn = snapshot.Reader.Export, snapshot.Reader.List, snapshot.Reader.Details
	calls, count := &[]string{}, map[string]int{}
	ask := func(kind string, args []string) (string, error) {
		source := args[slices.Index(args, "--source")+1]
		*calls = append(*calls, kind+" "+source)
		count[kind+source]++
		return answer(kind, source, count[kind+source])
	}
	snapshot.ExecCommandWithFile = func(_ context.Context, path, _ string, args ...string) (string, error) {
		out, err := ask("export", args)
		if err != nil {
			return "", err
		}
		return "", os.WriteFile(path, []byte(out), 0o600)
	}
	snapshot.ExecCommand = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		kind := "names"
		if slices.Contains(args, "--details") {
			kind = "details"
		}
		out, err := ask(kind, args)
		return []byte(out), err
	}
	return calls
}

// Winget writes its errors to stdout, so only the exit code tells an error from an answer. The details have
// the names, so a capture asks for names only without them.
func TestHowOftenACaptureAsksWinget(t *testing.T) {
	exported := map[string]string{
		"winget":  `{"Sources":[{"Packages":[{"PackageIdentifier":"Example.Notes","Version":"2.5"}]}]}`,
		"msstore": `{"Sources":[{"Packages":[{"PackageIdentifier":"9NBLGGH4NNS1","Version":"3.1"}]}]}`,
	}
	refs := map[string][]string{"winget": {"Example Notes", "Example.Notes", "2.5", "", ""}, "msstore": {"Example Paint", "9NBLGGH4NNS1", "3.1", "", ""}}
	good := func(kind, source string) string {
		switch kind {
		case "export":
			return exported[source]
		case "details":
			return refs[source][0] + " [" + refs[source][1] + "]\nVersion: " + refs[source][2] + "\n"
		}
		return tabletest.Table(tabletest.English, refs[source])
	}
	for name, tc := range map[string]struct {
		answer func(kind, source string, attempt int) (string, error)
		calls  string
		names  string
	}{
		"all is well": {func(kind, source string, _ int) (string, error) { return good(kind, source), nil },
			"export winget, details winget, export msstore, details msstore", "Example Notes, Example Paint"},
		"an older Winget": {func(kind, source string, _ int) (string, error) {
			if kind == "details" {
				return "Argument name was not recognized for the current command: '--details'\n", wingetEnded(0x8A150002)
			}
			return good(kind, source), nil
		}, "export winget, details winget, names winget, export msstore, details msstore, names msstore", "Example Notes, Example Paint"},
		"the first details fail": {func(kind, source string, attempt int) (string, error) {
			if kind == "details" && attempt == 1 {
				return "An unexpected error occurred while executing the command:\n", wingetEnded(15)
			}
			return good(kind, source), nil
		}, "export winget, details winget, details winget, export msstore, details msstore, details msstore", "Example Notes, Example Paint"},
		"the first names fail": {func(kind, source string, attempt int) (string, error) {
			if kind == "details" || attempt == 1 && kind == "names" {
				return "An unexpected error occurred while executing the command:\n", wingetEnded(15)
			}
			return good(kind, source), nil
		}, "export winget, details winget, details winget, names winget, names winget, export msstore, details msstore, details msstore, names msstore, names msstore", "Example Notes, Example Paint"},
		"names and details run out of time": {func(kind, source string, _ int) (string, error) {
			if kind != "export" {
				return "", context.DeadlineExceeded
			}
			return good(kind, source), nil
		}, "export winget, details winget, names winget, export msstore, details msstore, names msstore", ", "},
	} {
		t.Run(name, func(t *testing.T) {
			calls := withWingetAnswers(t, tc.answer)
			flags := CaptureFlags{sources: captureSources{}, failures: map[string]string{}, storeNamesAsked: new(bool)}
			packages, _, err := sourceWingetCaptureEnumerator{flags: flags}.EnumerateInstalledWithWarnings()
			if err != nil {
				t.Fatal(err)
			}
			apps, names := []capturedApp{}, []string{}
			for _, ref := range []string{"Example.Notes", "9NBLGGH4NNS1"} {
				at := slices.IndexFunc(packages, func(p driver.InstalledPackage) bool { return p.Ref == ref })
				names = append(names, packages[at].DisplayName)
				apps = append(apps, capturedApp{Driver: "winget", Source: packages[at].Source, Name: packages[at].DisplayName, Refs: map[string]string{"windows": ref}})
			}
			resolver := resolveStoreDisplayNamesFn
			defer func() { resolveStoreDisplayNamesFn = resolver }()
			resolveStoreDisplayNamesFn = defaultResolveStoreDisplayNames
			enrichStoreDisplayNames(apps, flags)
			if got := strings.Join(*calls, ", "); got != tc.calls {
				t.Errorf("asked\n%s, want\n%s", got, tc.calls)
			}
			if got := strings.Join(names, ", "); got != tc.names {
				t.Errorf("names %q, want %q", got, tc.names)
			}
		})
	}
}

// Without the community source no other command is in the way, and waiting does not help.
func TestACaptureWithoutTheCommunitySourceSaysSo(t *testing.T) {
	withWingetAnswers(t, func(_, source string, _ int) (string, error) {
		if source == "winget" {
			return "", wingetEnded(0x8A150012)
		}
		return `{"Sources":[]}`, nil
	})
	enumerate, realizer, goos := enumerateCapturePackagesFn, newRealizerFn, captureGOOSFn
	defer func() { enumerateCapturePackagesFn, newRealizerFn, captureGOOSFn = enumerate, realizer, goos }()
	captureGOOSFn = func() string { return "windows" }
	enumerateCapturePackagesFn = func(flags CaptureFlags) ([]enumeratedCapturePackage, []CommandWarning, *envelope.Error) {
		_, warnings, err := sourceWingetCaptureEnumerator{flags: flags}.EnumerateInstalledWithWarnings()
		if err != nil {
			t.Error(err)
		}
		return nil, warnings, nil
	}
	flags := CaptureFlags{Drivers: []string{"winget"}, sources: captureSources{}, failures: map[string]string{}, storeNamesAsked: new(bool)}
	_, err := readWindowsApps(&flags, events.NewEmitter("run", false))
	if err == nil || !strings.Contains(err.Message, "community source") {
		t.Errorf("error %+v", err)
	}
}
