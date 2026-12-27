// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
)

// Each kind of refusal of a save has a message and an advice that are true for it, in every command.
func TestEachRefusalOfASaveSaysWhatIsTrue(t *testing.T) {
	const (
		parse   = envelope.ErrManifestParseError
		invalid = envelope.ErrManifestValidationError
		setup   = `{"version": 1, "name": "demo", "apps": []}`
	)
	unreadable := [2]string{"Endstate cannot read this save.", "Use another copy of the save, or make a new one."}
	doubled := [2]string{"The setup file holds two entries for its manifest or for its metadata.",
		"Create the setup file again, so that it holds one of each."}
	manifestOf := func(text string) [][2]string {
		return [][2]string{{"manifest.jsonc", text}, {"metadata.json", `{"os": "linux"}`}}
	}
	kinds := map[string]struct {
		entries [][2]string // none for a file that is no archive
		code    envelope.ErrorCode
		words   [2]string
	}{
		"no archive":               {nil, parse, unreadable},
		"entry outside":            {append(manifestOf(setup), [2]string{"../demo", "a"}), parse, unreadable},
		"source outside":           {manifestOf(`{"version": 1, "apps": [], "restore": [{"type": "copy", "source": "../demo", "target": "~/demo"}]}`), parse, unreadable},
		"two manifests":            {append(manifestOf(setup), [2]string{"/manifest.jsonc", setup}), invalid, doubled},
		"two metadata":             {append(manifestOf(setup), [2]string{"/metadata.json", "{}"}), invalid, doubled},
		"no manifest":              {[][2]string{{"metadata.json", "{}"}}, parse, unreadable},
		"no JSON":                  {manifestOf("{"), parse, unreadable},
		"wrong form":               {manifestOf(`{"version": 1, "apps": {}}`), parse, unreadable},
		"no version":               {manifestOf(`{"apps": []}`), parse, unreadable},
		"other version":            {manifestOf(`{"version": 99, "apps": []}`), parse, unreadable},
		"include":                  {manifestOf(`{"version": 1, "apps": [], "includes": ["./other.jsonc"]}`), invalid, unreadable},
		"damaged metadata":         {[][2]string{{"manifest.jsonc", setup}, {"metadata.json", "{"}}, invalid, unreadable},
		"another system":           {manifestOf(`{"version": 1, "apps": [], "captureOs": "windows"}`), invalid, unreadable},
		"unknown system":           {[][2]string{{"manifest.jsonc", `{"version": 1, "apps": [], "captureOs": "other"}`}}, invalid, unreadable},
		"installer of a system":    {manifestOf(`{"version": 1, "apps": [{"id": "demo", "driver": "flatpak", "refs": {"windows": "demo"}}]}`), invalid, unreadable},
		"preference without an ID": {manifestOf(`{"version": 1, "apps": [], "settings": [{"appId": "demo", "moduleId": "apps.demo", "sourceOs": "linux", "value": true}]}`), invalid, unreadable},
		"captured set":             {manifestOf(`{"version": 2, "apps": [], "configCaptures": [{"captureId": "demo"}]}`), parse, unreadable},
	}
	for command, run := range archiveCommands(t) {
		for kind, want := range kinds {
			t.Run(command+"/"+kind, func(t *testing.T) {
				t.Setenv("ENDSTATE_ROOT", t.TempDir())
				placeOnHostOS(t, "linux")
				path := filepath.Join(t.TempDir(), "setup.endstate")
				if want.entries == nil {
					if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
						t.Fatal(err)
					}
				} else {
					writeSetupFile(t, path, want.entries)
				}
				withRealizerAndBrew(&fakeRealizer{}, func() (driver.Driver, error) { return &fakeBrewDriver{}, nil }, func() {
					err := run(path)
					if err == nil {
						t.Fatal("not refused")
					}
					if err.Code != want.code || err.Message != want.words[0] {
						t.Errorf("%s: %q, want %s: %q", err.Code, err.Message, want.code, want.words[0])
					}
					if command != "profile validate" && err.Remediation != want.words[1] { // its answer has no advice
						t.Errorf("advice %q, want %q", err.Remediation, want.words[1])
					}
				})
			})
		}
	}
}
