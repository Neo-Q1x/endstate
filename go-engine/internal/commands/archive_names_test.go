// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/discovery"
	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// Every command that opens a setup file finds the manifest and the metadata under each name
// that an extraction gives to them, and refuses a file that holds two of one.
func TestEveryCommandFindsTheManifestOfASetupFile(t *testing.T) {
	const setup = `{"version": 1, "name": "demo", "apps": []}`
	const metadata = `{"os": "linux"}`
	one := map[string][][2]string{
		"plain":              {{"manifest.jsonc", setup}, {"metadata.json", metadata}},
		"rooted manifest":    {{"/manifest.jsonc", setup}, {"metadata.json", metadata}},
		"rooted metadata":    {{"manifest.jsonc", setup}, {"/metadata.json", metadata}},
		"backslash metadata": {{"manifest.jsonc", setup}, {`.\metadata.json`, metadata}},
	}
	two := map[string][][2]string{
		"two manifests": {{"manifest.jsonc", setup}, {"/manifest.jsonc", setup}, {"metadata.json", metadata}},
		"two metadata":  {{"manifest.jsonc", setup}, {"metadata.json", metadata}, {`.\metadata.json`, metadata}},
	}
	commands := archiveCommands(t)
	for command, run := range commands {
		check := func(name string, entries [][2]string, want bool) {
			t.Run(command+"/"+name, func(t *testing.T) {
				t.Setenv("ENDSTATE_ROOT", t.TempDir())
				placeOnHostOS(t, "linux")
				path := filepath.Join(t.TempDir(), "setup.endstate")
				writeSetupFile(t, path, entries)
				withRealizerAndBrew(&fakeRealizer{}, func() (driver.Driver, error) { return &fakeBrewDriver{}, nil }, func() {
					err := run(path)
					if want && err != nil {
						t.Errorf("%s refuses it: %+v", command, err)
					}
					if !want && (err == nil || !strings.Contains(err.Message, "two entries")) {
						t.Errorf("%s gives %+v, want an error that names the two entries", command, err)
					}
				})
			})
		}
		for name, entries := range one {
			check(name, entries, true)
		}
		for name, entries := range two {
			check(name, entries, false)
		}
	}
}

// scalingCommands gives the commands that read a save, for a computer that the test invents.
func scalingCommands(t *testing.T) map[string]func(path string) (any, *envelope.Error) {
	t.Helper()
	known := map[string]*modules.Module{"apps.known": {ID: "apps.known", DisplayName: "Known", Capture: &modules.CaptureDef{
		Files: []modules.CaptureFile{{Source: "~/demo/kept", Dest: "apps/known/kept"}}}}}
	seenLinux(t, []string{"dnf"}, map[string][]discovery.Evidence{"hello": {{Source: "nix-user-profile", Kind: discovery.EvidencePackage, Ref: seenPin + "hello", Version: "2.12"}}})
	seenRealizer, seenDiscovery := newRealizerFn, discoverLinuxFn
	commands := setupCommands()
	asComputer := func(run func()) {
		old, oldDiscovery := newRealizerFn, discoverLinuxFn
		newRealizerFn, discoverLinuxFn = seenRealizer, seenDiscovery
		defer func() { newRealizerFn, discoverLinuxFn = old, oldDiscovery }()
		withMockCatalog(known, nil, run)
	}
	commands["update"] = func(path string) (answer any, refused *envelope.Error) {
		asComputer(func() { _, answer, refused = capturing(t, CaptureFlags{Update: true, Manifest: path}) })
		return answer, refused
	}
	commands["scan"] = func(path string) (answer any, refused *envelope.Error) {
		asComputer(func() { answer, refused = RunScan(ScanFlags{Manifest: path}) })
		return answer, refused
	}
	return commands
}

// archiveCommands gives the commands that open the setup file of a person, for a computer that the test
// invents.
func archiveCommands(t *testing.T) map[string]func(path string) *envelope.Error {
	t.Helper()
	scan := scalingCommands(t)["scan"]
	return map[string]func(path string) *envelope.Error{
		"plan": func(path string) *envelope.Error { _, err := RunPlan(PlanFlags{Manifest: path}); return err },
		"preview": func(path string) *envelope.Error {
			_, err := RunApply(ApplyFlags{Manifest: path, DryRun: true})
			return err
		},
		"apply":   func(path string) *envelope.Error { _, err := RunApply(ApplyFlags{Manifest: path}); return err },
		"verify":  func(path string) *envelope.Error { _, err := RunVerify(VerifyFlags{Manifest: path}); return err },
		"restore": func(path string) *envelope.Error { _, err := RunRestore(RestoreFlags{Manifest: path}); return err },
		"rebuild": func(path string) *envelope.Error {
			_, err := RunRebuild(RebuildFlags{From: path, Confirm: true})
			return err
		},
		"scan": func(path string) *envelope.Error { _, err := scan(path); return err },
		"export-config": func(path string) *envelope.Error {
			_, err := RunExport(ExportFlags{Manifest: path, Export: filepath.Join(filepath.Dir(path), "export")})
			return err
		},
		"validate-export": func(path string) *envelope.Error {
			_, err := RunValidateExport(ValidateExportFlags{Manifest: path, Export: filepath.Dir(path)})
			return err
		},
		"profile inspect": func(path string) *envelope.Error {
			_, err := RunProfile(ProfileFlags{Subcommand: "inspect", Args: []string{path}})
			return err
		},
		"capture --update": func(path string) (failure *envelope.Error) {
			seenLinux(t, []string{"dnf"}, nil)
			withMockCatalog(earlierSaveCatalog(""), nil, func() { _, _, failure = capturing(t, CaptureFlags{Update: true, Manifest: path}) })
			return failure
		},
		"profile validate": func(path string) *envelope.Error { // it says in its answer why a file is not valid
			data, err := RunProfile(ProfileFlags{Subcommand: "validate", Args: []string{path}})
			if result, answered := data.(*ProfileValidateResult); answered && !result.Valid {
				return envelope.NewError(envelope.ErrorCode(result.Errors[0].Code), result.Errors[0].Message)
			}
			return err
		},
	}
}

// Every command that opens a setup file refuses a save whose restore entry has a source outside it.
func TestEveryCommandRefusesASaveWithASourceOutsideIt(t *testing.T) {
	for command, run := range archiveCommands(t) {
		for name, source := range map[string]string{"inside": "./files/a", "outside": "../files/a"} {
			t.Run(command+"/"+name, func(t *testing.T) {
				t.Setenv("ENDSTATE_ROOT", t.TempDir())
				placeOnHostOS(t, "linux")
				path := filepath.Join(t.TempDir(), "setup.endstate")
				writeSetupFile(t, path, [][2]string{
					{"manifest.jsonc", `{"version": 1, "name": "demo", "apps": [], "restore": [{"type": "copy", "source": "` + source + `", "target": "~/demo/a", "optional": true}]}`},
					{"metadata.json", `{"os": "linux"}`},
					{"files/a", "saved"},
				})
				withRealizerAndBrew(&fakeRealizer{}, func() (driver.Driver, error) { return &fakeBrewDriver{}, nil }, func() {
					err := run(path)
					if name == "outside" && (err == nil || err.Code != envelope.ErrManifestParseError || err.Message != "Endstate cannot read this save.") {
						t.Errorf("%s gives %+v for a source outside the save", command, err)
					}
					if name == "inside" && err != nil && err.Code != envelope.ErrRestoreFailed { // restore needs --enable-restore
						t.Errorf("%s refuses a source in the save: %+v", command, err)
					}
				})
			})
		}
	}
}

func writeSetupFile(t *testing.T, path string, entries [][2]string) {
	t.Helper()
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for _, entry := range entries {
		member, err := archive.Create(entry[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write([]byte(entry[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
