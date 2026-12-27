// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package bundle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"golang.org/x/sys/windows"
)

// otherNames gives the names that Windows has for folder besides its own, as far as this
// computer has them.
func otherNames(t *testing.T, folder string) map[string]string {
	t.Helper()
	names := map[string]string{"other letter case": strings.ToUpper(folder)}
	written, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		t.Fatal(err)
	}

	short := make([]uint16, windows.MAX_LONG_PATH)
	if size, err := windows.GetShortPathName(written, &short[0], uint32(len(short))); err == nil {
		if name := windows.UTF16ToString(short[:size]); !strings.EqualFold(name, folder) {
			names["short name"] = name
		}
	}

	junction := filepath.Join(t.TempDir(), "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, folder).CombinedOutput(); err != nil {
		t.Fatalf("junction: %v: %s", err, out)
	}
	names["junction"] = junction

	for letter := 'Z'; letter > 'F'; letter-- {
		drive := string(letter) + ":"
		if _, err := os.Lstat(drive + `\`); err == nil {
			continue
		}
		device, _ := windows.UTF16PtrFromString(drive)
		if err := windows.DefineDosDevice(0, device, written); err != nil {
			continue
		}
		t.Cleanup(func() { _ = windows.DefineDosDevice(windows.DDD_REMOVE_DEFINITION, device, written) })
		names["substituted drive"] = drive + `\`
		break
	}

	if len(folder) > 3 && folder[1] == ':' {
		share := `\\localhost\` + folder[:1] + `$` + folder[2:]
		if _, err := os.Stat(share); err == nil {
			names["share of this computer"] = share
		}
	}
	if names["short name"] == "" {
		t.Fatalf("%s has no short name: turn short names on for this drive, or the test proves nothing about them", folder)
	}
	for _, name := range []string{"substituted drive", "share of this computer"} {
		if names[name] == "" {
			t.Run(name, func(t *testing.T) { t.Skipf("NOT TESTED: this computer gives no %s", name) })
		}
	}
	return names
}

// A withheld file stays out under each name that Windows has for the folder it lies in, and a
// wanted file comes along under each.
func TestCaptureKnowsAFileUnderEachNameOfWindows(t *testing.T) {
	base := t.TempDir()
	store := filepath.Join(base, "a long folder name")
	writeSettings(t, store, "login.json", "theme.json")
	for name, folder := range otherNames(t, store) {
		t.Run("a link over the "+name, func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "app")
			writeSettings(t, app, "settings.json")
			linkSettings(t, filepath.Join(folder, "login.json"), filepath.Join(app, "near.json"))
			linkSettings(t, filepath.Join(folder, "theme.json"), filepath.Join(app, "look.json"))
			for _, pattern := range []string{filepath.Join(store, "login.json"), filepath.Join(base, "a*", "login.json"), filepath.Join(base, "**", "login.json")} {
				saved, excluded := savedSettings(t, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, nil, []string{pattern}))
				wantSettings(t, saved, "app/settings.json", "app/look.json")
				if excluded != 1 {
					t.Errorf("%s: %d withheld, want 1", pattern, excluded)
				}
			}
		})
	}
}

// The same when the module names the withheld file over the other name.
func TestCaptureKnowsAWithheldNameOfWindows(t *testing.T) {
	store := filepath.Join(t.TempDir(), "a long folder name")
	writeSettings(t, store, "login.json", "theme.json")
	for name, folder := range otherNames(t, store) {
		if name == "share of this computer" {
			continue // a pattern does not lead to another computer
		}
		t.Run(name, func(t *testing.T) {
			saved, _ := savedSettings(t, demoModule([]modules.CaptureFile{{Source: store, Dest: "app"}}, nil, []string{filepath.Join(folder, "login.json")}))
			wantSettings(t, saved, "app/theme.json")
		})
	}
}
