// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/config"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

func TestSecretPatternWithFoldersBeforeAFileKind(t *testing.T) {
	for _, tt := range []struct {
		pattern, path string
		want          bool
	}{
		{`**\*.kdbx`, `C:\vault.kdbx`, true},
		{`**\*.kdbx`, `C:\Example\a\b\Vault.KDBX`, true},
		{`**\*.kdbx`, `vault.kdbx`, true},
		{`**\*.kdbx`, `C:\Example\vault.kdbx.txt`, false},
		{`C:\Example\**\*.rtsz`, `C:\Example\work.rtsz`, true},
		{`C:\Example\**\*.rtsz`, `C:\Example\a\b\work.rtsz`, true},
		{`C:\Example\**\*.rtsz`, `C:\Other\work.rtsz`, false},
		{`C:\Example\**\key?.db`, `C:\Example\a\key4.db`, true},
		{`C:\Example\**\key[34].db`, `C:\Example\key5.db`, false},
		{`C:\Example\**\profile-*\keys\**`, `C:\Example\a\profile-1\keys\b\c`, true},
		{`C:\Example\**\profile-*`, `C:\Example\a\profile-1\deep\file`, true},
		// What a pattern without another wildcard matches stays as it is.
		{`C:\Example\**\keys.xml`, `C:\Example\keys.xml`, true},
		{`C:\Example\App**\prefs\**`, `C:\Example\App 26\prefs\a\b`, true},
	} {
		if got := CapturePathMatchesSecrets(tt.path, []string{tt.pattern}); got != tt.want {
			t.Errorf("%s withholds %s = %v, want %v", tt.pattern, tt.path, got, tt.want)
		}
	}
}

func TestExcludeGlobOfAFileInANamedFolder(t *testing.T) {
	for _, tt := range []struct {
		glob, path string
		want       bool
	}{
		{`**\app\login.toml`, `app/login.toml`, true},
		{`**\app\login.toml`, `a/b/App/Login.toml`, true},
		{`**\app\login.toml`, `app/other/login.toml`, false},
		{`**\app\login.toml`, `app/login.toml.txt`, false},
		{`**\app\login.toml`, `my-app/login.toml`, false},
		{`**\app\*.log`, `a/app/today.log`, true},
		{`**\app\*.log`, `a/app/b/today.log`, false},
		{`**\app\**\*.log`, `app/today.log`, true},
		{`**\app\**\*.log`, `a/app/b/c/today.log`, true},
		{`**\app\**\cache\**`, `app/b/c/cache/file`, true},
		{`**\app\**\cache\**`, `app/b/c/file`, false},
	} {
		got, err := ConfigPathMatchesExcludeGlob("", tt.path, tt.glob)
		if err != nil || got != tt.want {
			t.Errorf("%s leaves out %s = %v (%v), want %v", tt.glob, tt.path, got, err, tt.want)
		}
	}
}

// A pattern can begin with the names of the captured folder itself. It then means only what
// that folder holds, not a folder of the same name elsewhere.
func TestExcludeGlobThatBeginsWithTheCapturedFolder(t *testing.T) {
	base := t.TempDir()
	app := filepath.Join(base, "Example", "App")
	writeSettings(t, app, "library/games.db", "library/Files/cover.jpg", "library/files.txt", "library/sub/files/note.txt",
		"themes/dark/files/look.xaml", "Settings/Index.DAT", "Settings/preset.xmp", "Settings/sub/keep.dat", "presets/one.dat",
		"all/one.json", "odd/one.json")
	files := func(name string) modules.CaptureFile {
		return modules.CaptureFile{Source: filepath.Join(app, name), Dest: name}
	}
	saved, _ := savedSettings(t, &modules.Module{ID: "apps.demo", Capture: &modules.CaptureDef{
		Files: []modules.CaptureFile{files("library"), files("themes"), files("Settings"), files("presets"), files("all"), files("odd")},
		ExcludeGlobs: []string{
			`**\app\library\files\**`, `**\settings\*.dat`,
			// This one leaves out what is in the folder, and not the folder.
			`**\all\*`,
			// These name only the captured folder, a folder beside it or no folder at all.
			`**\app\odd\**`, `**\app\other\one.json`, `**\app\odd\[`,
		},
	}})
	wantSettings(t, saved, "library/games.db", "library/files.txt", "library/sub/files/note.txt", "themes/dark/files/look.xaml",
		"Settings/preset.xmp", "Settings/sub/keep.dat", "presets/one.dat", "odd/one.json")
}

// The same holds for a link to such a file.
func TestExcludeGlobThatBeginsWithTheCapturedFolderKnowsALink(t *testing.T) {
	library := filepath.Join(t.TempDir(), "App", "library")
	writeSettings(t, library, "games.db", "files/cover.jpg")
	linkSettings(t, filepath.Join("files", "cover.jpg"), filepath.Join(library, "front.jpg"))
	saved, _ := savedSettings(t, &modules.Module{ID: "apps.demo", Capture: &modules.CaptureDef{
		Files:        []modules.CaptureFile{{Source: library, Dest: "library"}},
		ExcludeGlobs: []string{`**\app\library\files\**`},
	}})
	wantSettings(t, saved, "library/games.db")
}

// A pattern that begins with the names of a folder that the module captures has to reach what
// it names there.
func TestShippedExcludeGlobsReachIntoTheirCapturedFolder(t *testing.T) {
	catalog, err := modules.GetCatalog(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	reached := 0
	check := func(id string, sources []modules.CaptureFile, globs []string) {
		for _, source := range sources {
			folder := strings.Split(strings.Trim(catalogPath(source.Source), "/"), "/")
			for _, glob := range globs {
				names := strings.Split(strings.TrimPrefix(catalogPath(glob), "**/"), "/")
				for count := 1; count < len(names) && count <= len(folder); count++ {
					begins := true
					for i, name := range names[:count] {
						same, _ := path.Match(strings.ToLower(name), strings.ToLower(folder[len(folder)-count+i]))
						begins = begins && same && name != "**"
					}
					if rest := strings.Join(names[count:], "/"); begins && rest != "**" {
						for _, witness := range patternWitnesses(rest) {
							reached++
							root := t.TempDir()
							app := filepath.Join(append([]string{root}, folder...)...)
							writeSettings(t, app, witness)
							saved := filepath.Join(root, "saved")
							if _, err := copyDir(app, saved, globs, nil); err != nil {
								t.Fatal(err)
							}
							if _, err := os.Stat(filepath.Join(saved, filepath.FromSlash(witness))); err == nil {
								t.Errorf("%s: %s does not keep %s out of %s", id, glob, witness, source.Source)
							}
						}
					}
				}
			}
		}
	}
	for _, module := range catalog {
		if module.Capture != nil {
			check(module.ID, module.Capture.Files, module.Capture.ExcludeGlobs)
		}
	}
	for _, goos := range modules.PlatformOSes() {
		for _, module := range modules.FilterCatalogForPlatform(catalog, goos) {
			if module.Config == nil {
				continue
			}
			for _, set := range module.Config.Sets {
				for _, generation := range set.Generations {
					check(module.ID, generation.Capture.Files, generation.Capture.ExcludeGlobs)
				}
			}
		}
	}
	if reached == 0 {
		t.Error("no pattern begins with a captured folder: the test does not see the catalogue")
	}
}

// catalogRoot is a start of a path that Endstate can find on a computer.
var catalogRoot = regexp.MustCompile(`(?i)^(%(APPDATA|LOCALAPPDATA|USERPROFILE|PROGRAMDATA|PROGRAMFILES|PROGRAMFILES\(X86\))%|~|\$\{(home|xdg\.config|windows\.appdata|instance\.root)\}|\*\*)/`)

// patternWitnesses gives paths that a pattern has to match: with folders in the place of **
// and with none.
func patternWitnesses(pattern string) []string {
	one := func(p string) string {
		p = regexp.MustCompile(`\[(.)[^\]]*\]`).ReplaceAllString(p, "$1")
		return strings.NewReplacer("*", "x", "?", "x").Replace(p)
	}
	pattern = catalogPath(pattern)
	deep := strings.ReplaceAll(pattern, "**/", "one/two/")
	flat := strings.ReplaceAll(pattern, "**/", "")
	return []string{one(strings.ReplaceAll(deep, "**", "x/y")), one(strings.ReplaceAll(flat, "**", "x"))}
}

// usableSecretVariables refuses a secret with a variable of an instance where no instance is known:
// only a set of settings has one, and the other settings of a module do not.
func usableSecretVariables(module *modules.Module, pattern string) error {
	if strings.Contains(strings.ToLower(pattern), "${instance.") && (module.Config == nil || module.Capture != nil && len(module.Capture.Files) > 0) {
		return fmt.Errorf("the secret %s has a variable that not all settings of the module know", pattern)
	}
	return nil
}

func TestSecretVariablesNeedAnInstance(t *testing.T) {
	set, both := &modules.ConfigDef{}, &modules.CaptureDef{Files: []modules.CaptureFile{{Source: "~/a"}}}
	for name, test := range map[string]struct {
		module modules.Module
		secret string
		want   bool
	}{
		"a set":               {modules.Module{Config: set}, "${instance.root}/key", true},
		"no set":              {modules.Module{Capture: both}, "${instance.root}/key", false},
		"a set and more":      {modules.Module{Config: set, Capture: both}, "${Instance.root}/key", false},
		"a place of a person": {modules.Module{Capture: both}, "${home}/key", true},
	} {
		if err := usableSecretVariables(&test.module, test.secret); (err == nil) != test.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A misspelt variable of Windows stays as text when a save runs, so only the test of the catalogue
// finds it.
func TestTheCatalogueKnowsItsVariables(t *testing.T) {
	for place, known := range map[string]bool{
		"%AppData%/a": true, "%ProgramFiles(x86)%/a": true, "~/a": true, "${home}/a": true, "**/a": true,
		"%APPDTA%/a": false, "%USERNAME%/a": false, "$APPDATA/a": false, "${xdg.confg}/a": false,
	} {
		if catalogRoot.MatchString(place) != known {
			t.Errorf("%s: want known %v", place, known)
		}
	}
}

// A pattern that no path can match withholds nothing, and nobody sees it.
func TestEveryShippedWithholdingPatternMatchesSomething(t *testing.T) {
	catalog, err := modules.GetCatalog(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	secrets, globs := 0, 0
	checkSecrets := func(module *modules.Module) {
		if module.Secrets == nil {
			return
		}
		id := module.ID
		for _, pattern := range module.Secrets.Files {
			secrets++
			kind, _ := modules.ClassifySecretCoordinate(pattern)
			if kind == modules.SecretCoordinateRegistry {
				continue
			}
			place := catalogPath(pattern)
			if kind != modules.SecretCoordinateFilesystem || !catalogRoot.MatchString(place) ||
				strings.ContainsAny(strings.TrimPrefix(place, catalogRoot.FindString(place)), `<>|":%$`) || strings.HasSuffix(place, "/") {
				t.Errorf("%s: no path on a computer is like the secret %s", id, pattern)
				continue
			}
			if err := usableSecretVariables(module, pattern); err != nil {
				t.Errorf("%s: %v", id, err)
				continue
			}
			expanded, err := expandSecretPatterns([]string{pattern}, modules.ConfigInstance{Root: t.TempDir(), ID: "one", Version: modules.VersionEvidence{Raw: "1"}})
			if err != nil {
				t.Errorf("%s: %v", id, err)
				continue
			}
			if config.IsEngineCoordinatePath(pattern) && expanded[0] == "" {
				continue // a place of another system
			}
			for _, witness := range patternWitnesses(expanded[0]) {
				if !readSecretPatterns(expanded).match(witness) {
					t.Errorf("%s: the secret %s does not match %s", id, pattern, witness)
				}
			}
		}
	}
	checkGlobs := func(id string, patterns []string) {
		for _, pattern := range patterns {
			globs++
			if strings.ContainsAny(pattern, `<>|":%`) {
				t.Errorf("%s: no name on a computer is like %s", id, pattern)
			}
			for _, witness := range patternWitnesses(pattern) {
				if matched, err := ConfigPathMatchesExcludeGlob("", witness, pattern); err != nil || !matched {
					t.Errorf("%s: %s does not match %s (%v)", id, pattern, witness, err)
				}
			}
		}
	}
	seen := map[*modules.Module]bool{}
	check := func(module *modules.Module) {
		if seen[module] {
			return
		}
		seen[module] = true
		checkSecrets(module)
		if module.Capture != nil {
			checkGlobs(module.ID, module.Capture.ExcludeGlobs)
		}
		for _, restore := range module.Restore {
			checkGlobs(module.ID, restore.Exclude)
		}
		if module.Config == nil {
			return
		}
		for _, set := range module.Config.Sets {
			for _, generation := range set.Generations {
				checkGlobs(module.ID, generation.Capture.ExcludeGlobs)
			}
		}
	}
	for _, module := range catalog {
		check(module)
	}
	for _, goos := range modules.PlatformOSes() {
		for _, module := range modules.FilterCatalogForPlatform(catalog, goos) {
			check(module)
		}
	}
	if secrets < 500 || globs < 1000 {
		t.Errorf("%d secrets and %d exclude patterns read: the test does not see the catalogue", secrets, globs)
	}
}

// A pattern with a wildcard withholds all that lies below its match. No such pattern of a shipped
// module may reach a file or folder that the module saves by its own name. A module can still
// name one whole path in both lists, which keeps the settings out on purpose.
func TestNoShippedWildcardWithholdsWhatItsModuleSaves(t *testing.T) {
	catalog, err := modules.GetCatalog(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, module := range catalog {
		if module.Capture == nil || module.Secrets == nil {
			continue
		}
		for _, file := range module.Capture.Files {
			for _, pattern := range module.Secrets.Files {
				if !strings.ContainsAny(strings.TrimSuffix(catalogPath(pattern), "/**"), "*?[") {
					continue
				}
				checked++
				if matchesSecrets(config.ExpandPattern(file.Source), []string{pattern}) {
					t.Errorf("%s: the secret %s withholds %s", module.ID, pattern, file.Source)
				}
			}
		}
	}
	if checked < 100 {
		t.Errorf("%d pairs checked: the test does not see the catalogue", checked)
	}
}
