package bundle

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// TestShippedModulesGiveEachPlaceItsOwnName catches two places of a module that a save would write to one
// name. A save keeps only the last part of dest, so the second place would replace the first, and a restore
// would write one file to both places.
func TestShippedModulesGiveEachPlaceItsOwnName(t *testing.T) {
	for id, shipped := range loadShippedCatalogue(t) {
		if shipped.Capture == nil {
			continue
		}
		places := map[string]string{}
		for _, file := range shipped.Capture.Files {
			name := path.Base(catalogPath(file.Dest))
			if other, taken := places[name]; taken && other != file.Source {
				t.Errorf("%s: %s and %s have the name %s in a save", id, other, file.Source, name)
			}
			places[name] = file.Source
		}
	}
}

// TestASaveKeepsMpvAndMpvNetApart catches a save that mixes the files of the two players, with both of
// them on the computer and with one alone.
func TestASaveKeepsMpvAndMpvNetApart(t *testing.T) {
	files := []string{"input.conf", "scripts/example.lua", "script-opts/osc.conf", "shaders/example.glsl"}
	for name, players := range map[string][]string{"both": {"mpv", "mpv.net"}, "mpv": {"mpv"}, "mpv.net": {"mpv.net"}} {
		t.Run(name, func(t *testing.T) {
			machine, staging := t.TempDir(), t.TempDir()
			for _, player := range players {
				for _, file := range files {
					place := pathOnMachine(`%APPDATA%/`+player+"/"+file, machine)
					if err := os.MkdirAll(filepath.Dir(place), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(place, []byte(player+" "+file), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			shipped := loadShippedApp(t, "mpv")
			if _, _, err := CollectConfigFiles(moduleOnMachine(shipped, machine), staging); err != nil {
				t.Fatal(err)
			}
			for _, player := range []string{"mpv", "mpv.net"} {
				for _, file := range files {
					want := ""
					if slices.Contains(players, player) {
						want = player + " " + file
					}
					if got := whatComesTo(t, shipped.Restore, staging, player, file); got != want {
						t.Errorf("%s of %s would come back as %q, want %q", file, player, got, want)
					}
				}
			}
		})
	}
}

// whatComesTo returns what the restore entries of a save hold for a file of a player.
func whatComesTo(t *testing.T, entries []modules.RestoreDef, staging, player, file string) string {
	t.Helper()
	place := "%APPDATA%/" + player + "/" + file
	for _, entry := range entries {
		rest, inside := strings.CutPrefix(place, catalogPath(entry.Target))
		if !inside || rest != "" && rest[0] != '/' {
			continue
		}
		data, err := os.ReadFile(filepath.Join(staging, filepath.FromSlash(rewriteSourcePath(entry.Source, "mpv")+rest)))
		if err == nil {
			return string(data)
		}
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return ""
}
