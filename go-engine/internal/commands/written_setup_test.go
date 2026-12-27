// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A setup that a person wrote for a player brings the options file too. When it names the module, both
// files are settings of the app, so one choice brings them. A file that the module does not know stays
// a file of the setup itself, whatever the setup says.
func TestAWrittenSetupBringsTheOptionsOfAPlayerAsItsSettings(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "modules", "apps", "mpv", "module.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	module, err := modules.ParseModuleJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	folder, home := t.TempDir(), t.TempDir()
	// The engine reads %NAME% only on Windows. With the folder in its place, the test is the same everywhere.
	at := func(place string) string {
		return filepath.FromSlash(strings.ReplaceAll(strings.ReplaceAll(place, "%APPDATA%", filepath.ToSlash(home)), `\`, "/"))
	}
	for i := range module.Restore {
		module.Restore[i].Target = at(module.Restore[i].Target)
	}
	placeOnHostOS(t, "windows")
	catalog := map[string]*modules.Module{module.ID: module}
	owners := newRestoreEntryOwners(catalog, filepath.Join(folder, "manifest.jsonc"), "")
	for _, player := range []string{"mpv", "mpv.net"} {
		for file, want := range map[string][]string{"mpv.conf": {module.ID}, "input.conf": {module.ID}, "settings.xml": nil} {
			got := owners.names(manifest.RestoreEntry{
				Type: "copy", Source: "./files/" + file, Target: at("%APPDATA%/" + player + "/" + file), FromModule: module.ID, Backup: true,
			})
			if !slices.Equal(got, want) {
				t.Errorf("%s of %s belongs to %v, want %v", file, player, got, want)
			}
		}
	}
	for _, player := range []string{"mpv", "mpv.net"} {
		if login := `%APPDATA%\` + player + `\mpv.conf`; !slices.Contains(module.Secrets.Files, login) {
			t.Errorf("a save takes %s, which can hold a login", login)
		}
	}
}
