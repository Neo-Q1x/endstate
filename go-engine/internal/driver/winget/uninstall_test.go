// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package winget

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
)

// fakeUninstallCmd is fakeCommand plus argv capture, so tests can assert the
// spawned winget command line. It re-uses TestHelperProcess (winget_test.go).
func fakeUninstallCmd(exitCode int, stdout, stderr string, gotArgs *[]string) func(string, ...string) *exec.Cmd {
	return func(name string, args ...string) *exec.Cmd {
		if gotArgs != nil {
			*gotArgs = append([]string(nil), args...)
		}
		cs := append([]string{"-test.run=TestHelperProcess", "--"}, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
			fmt.Sprintf("FAKE_EXIT_CODE=%d", exitCode),
			fmt.Sprintf("FAKE_STDOUT=%s", stdout),
			fmt.Sprintf("FAKE_STDERR=%s", stderr),
		)
		return cmd
	}
}

func TestUninstall_Success(t *testing.T) {
	var args []string
	d := &WingetDriver{ExecCommand: fakeUninstallCmd(0, "Successfully uninstalled", "", &args)}
	res, err := d.Uninstall("Git.Git")
	if err != nil {
		t.Fatalf("Uninstall returned unexpected error: %v", err)
	}
	if res.Status != driver.StatusUninstalled {
		t.Errorf("Status = %q, want %q", res.Status, driver.StatusUninstalled)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "uninstall --id Git.Git --source winget -e --silent --accept-source-agreements") {
		t.Errorf("unexpected winget argv: %q", joined)
	}
}

// A rollback writes a package that is not there into its history as removed, so silence is no answer. Winget
// v1.28.240 ends with 0x8A150014 for a package that it does not know. A process on Linux cannot end with this
// code, so the test asks the function. Go can give it with a sign.
func TestUninstallOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		code      uint32
		apps      error // from isMissing
		status    string
		listed    bool
	}{
		{"uninstalled", "Successfully uninstalled\n", 0, nil, driver.StatusUninstalled, false},
		{"not there", nothingFound, 0x8A150014, nil, driver.StatusAbsent, true},
		{"not there, without a text", "", 0x8A150014, nil, driver.StatusAbsent, true},
		{"not searched", sourceFailed + nothingFound, 0x8A150014, nil, driver.StatusFailed, false},
		{"the apps cannot be read", nothingFound, 0x8A150014, errNoAnswer, driver.StatusFailed, true},
		{"still there", nothingFound, 0x8A150014, errStillThere, driver.StatusFailed, true},
		{"another error", nothingFound, 1, nil, driver.StatusFailed, false},
	} {
		for _, code := range []int{int(tc.code), int(int32(tc.code))} {
			listed := false
			got := uninstallOutcome(code, tc.out, "winget", func() error { listed = true; return tc.apps })
			if got.Status != tc.status || listed != tc.listed {
				t.Errorf("%s: %+v, listed %v", tc.name, got, listed)
			}
		}
	}
}

func TestUninstall_Failed(t *testing.T) {
	d := &WingetDriver{ExecCommand: fakeUninstallCmd(1, "", "0x80070005 : Access is denied; package is in use", nil)}
	res, err := d.Uninstall("In.Use.App")
	if err != nil {
		t.Fatalf("Uninstall returned unexpected error: %v", err)
	}
	if res.Status != driver.StatusFailed {
		t.Errorf("Status = %q, want %q", res.Status, driver.StatusFailed)
	}
}

func TestUninstall_MissingBinary(t *testing.T) {
	// ExecCommand returns a command for a binary that does not exist → Run yields
	// exec.ErrNotFound → Uninstall surfaces ErrWingetNotAvailable.
	d := &WingetDriver{ExecCommand: func(name string, args ...string) *exec.Cmd {
		return exec.Command("endstate-no-such-winget-binary-xyz")
	}}
	_, err := d.Uninstall("Any.App")
	if err != ErrWingetNotAvailable {
		t.Fatalf("expected ErrWingetNotAvailable, got %v", err)
	}
}
