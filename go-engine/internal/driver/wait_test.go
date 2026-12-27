// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package driver

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestInstallerProcess is the program that the test below runs, and the app that this program starts.
func TestInstallerProcess(t *testing.T) {
	switch os.Getenv("INVENTED_INSTALLER") {
	case "app":
		// It writes after the installer ended, and then says in a file that it is still there.
		time.Sleep(time.Second)
		fmt.Println("the app is open")
		_ = os.WriteFile(os.Getenv("INVENTED_MARK"), nil, 0o600)
		time.Sleep(20 * time.Second)
		os.Exit(0)
	case "good", "bad":
		app := exec.Command(os.Args[0], "-test.run=^TestInstallerProcess$")
		app.Env = append(os.Environ(), "INVENTED_INSTALLER=app")
		app.Stdout, app.Stderr = os.Stdout, os.Stderr
		if err := app.Start(); err != nil {
			os.Exit(9)
		}
		fmt.Printf("app %d\n", app.Process.Pid)
		if os.Getenv("INVENTED_INSTALLER") == "bad" {
			os.Exit(7)
		}
		os.Exit(0)
	}
}

// A run of a package manager ends with the package manager, also when the installed app is open.
func TestRunToEndDoesNotWaitForTheInstalledApp(t *testing.T) {
	previous := drainTime
	drainTime = 200 * time.Millisecond
	t.Cleanup(func() { drainTime = previous })
	for how, want := range map[string]int{"good": 0, "bad": 7} {
		t.Run(how, func(t *testing.T) {
			var out bytes.Buffer
			cmd := exec.Command(os.Args[0], "-test.run=^TestInstallerProcess$")
			mark := filepath.Join(t.TempDir(), "mark")
			cmd.Env = append(os.Environ(), "INVENTED_INSTALLER="+how, "INVENTED_MARK="+mark)
			cmd.Stdout, cmd.Stderr = &out, &out
			start := time.Now()
			err := RunToEnd(cmd)
			took := time.Since(start)
			var app int
			if _, scanErr := fmt.Sscanf(out.String(), "app %d", &app); scanErr != nil {
				t.Fatalf("the output of the program is lost: %q", out.String())
			}
			goesOn := false
			for end := time.Now().Add(10 * time.Second); !goesOn && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				_, statErr := os.Stat(mark)
				goesOn = statErr == nil
			}
			if !goesOn {
				t.Error("the app did not survive its next line of output")
			}
			if process, findErr := os.FindProcess(app); findErr == nil {
				_ = process.Kill()
				_, _ = process.Wait()
			}
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != want {
				t.Errorf("exit code %d, want %d", code, want)
			}
			if took > 10*time.Second {
				t.Errorf("it waited %s for the app: %s", took, strings.TrimSpace(out.String()))
			}
		})
	}
}
