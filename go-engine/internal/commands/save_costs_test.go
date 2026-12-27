// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/realizer"
	"github.com/Artexis10/endstate/go-engine/internal/realizer/nix"
	"github.com/Artexis10/endstate/go-engine/internal/state"
)

// A restore makes each folder on the way to a target, so these folders count to the limits of a save.
func TestRebuildRefusesASaveWithTooManyFoldersInItsTargets(t *testing.T) {
	_, config := earlierSaveFolders(t)
	before := manifest.BundleLimits
	t.Cleanup(func() { manifest.BundleLimits = before })
	manifest.BundleLimits.Entries = 500
	var rows []string
	for i := range 40 {
		rows = append(rows, fmt.Sprintf(`{"type":"copy","source":"configs/a","target":"$ENDSTATE_TEST_CONFIG/%d%s"}`, i, strings.Repeat("/a", 200)))
	}
	save := zipEntries(t, [2]string{"manifest.jsonc", `{"version":1,"name":"x","apps":[],"restore":[` + strings.Join(rows, ",") + `]}`}, [2]string{"configs/a", "a"})
	refusedInPlainWords(t, func() {}, save)
	if _, err := RunRebuild(RebuildFlags{From: save, Confirm: true}); err == nil || err.Message != "Endstate cannot read this save." {
		t.Errorf("%+v", err)
	}
	if got := readTree(t, config); len(got) != 0 {
		t.Errorf("it wrote %d files", len(got))
	}
}

// A preview reads the files for Home Manager as an apply does, so it has the same limit.
func TestAPreviewReadsTheFilesForHomeManagerWithinALimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Home Manager")
	}
	earlierSaveFolders(t)
	rows := make([]string, 60)
	for i := range rows {
		rows[i] = fmt.Sprintf(`"~/.config/%d":"configs/big"`, i)
	}
	big := [2]string{"configs/big", strings.Repeat("a", 8<<20)}
	for name, test := range map[string]struct{ home, message string }{
		"a file that never ends":          {`{"settings":{"files":{"~/.config/zz":"/dev/zero"}}}`, "Failed to generate the home-manager configuration from settings."},
		"a configuration that never ends": {`{"config":"/dev/zero"}`, "Failed to generate the home-manager configuration flake."},
		"one file many times":             {`{"settings":{"files":{` + strings.Join(rows, ",") + `}}}`, nix.ErrHomeSourcesTooLarge.Error()},
		"one file seven times":            {`{"settings":{"files":{` + strings.Join(rows[:7], ",") + `}}}`, ""},
	} {
		text := `{"version":1,"name":"x","apps":[],"homeManager":` + test.home + `}`
		save := zipEntries(t, [2]string{"manifest.jsonc", text}, big)
		if strings.Contains(text, "/dev/zero") { // only a setup by hand can name it
			save = write(t, filepath.Join(t.TempDir(), "mine.jsonc"), text)
		}
		withRealizerAndBrew(&fakeRealizer{}, panicBrewDriverFn(t), func() {
			_, err := RunRebuild(RebuildFlags{From: save, DryRun: true})
			if test.message == "" && err != nil || test.message != "" && (err == nil || err.Message != test.message) {
				t.Errorf("%s: %+v", name, err)
			}
		})
	}
	if left, _ := filepath.Glob(filepath.Join(state.StateDir(), "home-manager", "*", "*")); len(left) != 0 {
		t.Errorf("the previews left %v", left)
	}
}

// A preview removes the folder that it generated and no other, also when the names in its path are
// letters that an address writes in another way.
func TestAPreviewRemovesOnlyWhatItGenerated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Home Manager")
	}
	external := realizer.HomeObservation{Present: true, Generation: 9, ActivationOutput: "/nix/store/fake-home-output"}
	for name, test := range map[string]struct{ home, state string }{
		"plain":             {"home/me", "work/endstate"},
		"in the state":      {"home/me", "work/C#/endstate"},
		"in the home":       {"work/C#/me", "work/C#/me/.local/state/endstate"},
		"in both":           {"work/C#/me", "work/C#/state #2/endstate"},
		"the other letters": {"home/me", "work/C?a%20b [1]\u00e9/endstate"},
	} {
		for _, asked := range []bool{false, true} {
			base := t.TempDir()
			home, stateRoot := filepath.Join(base, test.home), filepath.Join(base, test.state)
			t.Setenv("HOME", home)
			t.Setenv("ENDSTATE_STATE_ROOT", stateRoot)
			t.Setenv("ENDSTATE_ROOT", t.TempDir())
			neighbours := []string{"work/C/mine", "work/C#/state /mine", "work/C#/state/mine", "work/C/default.nix", "work/default.nix"}
			for _, neighbour := range neighbours {
				putFile(t, filepath.Join(base, neighbour), "mine")
			}
			setup := filepath.Join(home, "setup.jsonc")
			putFile(t, filepath.Join(home, "rc"), "rc")
			putFile(t, setup, `{"version":1,"name":"x","apps":[],"homeManager":{"settings":{"files":{"~/.rc":"./rc"}}}}`)
			fake := &fakeRealizer{}
			if asked {
				fake.homeObservation = external
			}
			withRealizerAndBrew(fake, panicBrewDriverFn(t), func() {
				raw, err := RunApply(ApplyFlags{Manifest: setup, EnableRestore: true, DryRun: true, NoBootstrap: true})
				if err != nil {
					t.Fatalf("%s: %+v", name, err)
				}
				answer := raw.(*ApplyResult).HomeManager
				if !strings.Contains(answer.Flake, "#") || strings.Count(answer.Flake, "#") != 1 || strings.ContainsAny(answer.Flake, " ?[") {
					t.Errorf("%s: the address %q", name, answer.Flake)
				}
				if asked {
					if module := answer.OwnershipAction.ModulePath; !strings.HasPrefix(module, stateRoot+"/") || !present(module) {
						t.Errorf("%s: there is no module %q", name, module)
					}
				}
			})
			left, _ := filepath.Glob(filepath.Join(strings.NewReplacer("[", `\[`, "?", `\?`).Replace(stateRoot), "home-manager", "*", "*"))
			if (len(left) == 1) != asked || len(left) > 1 {
				t.Errorf("%s, asked %v: the preview left %q", name, asked, left)
			}
			for _, neighbour := range neighbours {
				if !present(filepath.Join(base, neighbour)) {
					t.Errorf("%s, asked %v: %s is gone", name, asked, neighbour)
				}
			}
		}
	}
}

// What a save names from outside of it stays out, and the rest comes. A setup by hand can have it.
func TestASaveBringsNoFileForHomeManagerFromOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Home Manager")
	}
	earlierSaveFolders(t)
	outside := write(t, filepath.Join(t.TempDir(), "outside"), "outside")
	files := `{"settings":{"files":{"~/.a":"` + outside + `","~/.b":"files/../../b","~/.c":"$HOME/c","~/.kept":"files/kept"}}}`
	where := "These files for Home Manager are left out, because the save does not hold them: "
	how := ". To have them, put each file into the folder of the setup, name it with a path such as ./files/a.conf, and save the setup again."
	for name, test := range map[string]struct {
		home, want string
		stays      bool
	}{
		"files":         {files, where + "~/.a (" + outside + "), ~/.b (files/../../b), ~/.c ($HOME/c)" + how, true},
		"configuration": {`{"config":"` + outside + `"}`, where + "homeManager.config (" + outside + ")" + how, false},
		"its own files": {`{"settings":{"files":{"~/.kept":"./files/kept"}}}`, "", true},
	} {
		save := zipEntries(t, [2]string{"manifest.jsonc", `{"version":1,"name":"x","apps":[],"homeManager":` + test.home + `}`}, [2]string{"files/kept", "kept"})
		said := func(run string, warnings []CommandWarning) {
			t.Helper()
			var got []string
			for _, w := range warnings {
				if w.Code == WarningConfigNotCarried {
					got = append(got, w.Message)
				}
			}
			if strings.Join(got, "|") != test.want {
				t.Errorf("%s, %s:\n got %q\nwant %q", name, run, got, test.want)
			}
		}
		withRealizerAndBrew(&fakeRealizer{homeGenNum: 1}, panicBrewDriverFn(t), func() {
			for _, dryRun := range []bool{true, false} {
				raw, err := RunRebuild(RebuildFlags{From: save, DryRun: dryRun, Confirm: true})
				if err != nil {
					t.Fatalf("%s, dry run %v: %+v", name, dryRun, err)
				}
				result := raw.(*RebuildResult)
				if stays := result.Apply.(*ApplyResult).HomeManager != nil; stays != test.stays {
					t.Errorf("%s, dry run %v: Home Manager ran: %v", name, dryRun, stays)
				}
				said(fmt.Sprint("rebuild, dry run ", dryRun), result.Apply.(*ApplyResult).Warnings)
				if result.Verify != nil {
					for _, w := range result.Verify.(*VerifyResult).Warnings {
						if w.Code == WarningConfigNotCarried {
							t.Errorf("%s: the verification says it again: %q", name, w.Message)
						}
					}
				}
			}
			raw, err := RunPlan(PlanFlags{Manifest: save})
			if err != nil {
				t.Fatalf("%s: %+v", name, err)
			}
			said("plan", raw.(*PlanResult).Warnings)
			if raw, err = RunPlan(PlanFlags{Manifest: save, RestoreFilter: "apps.some"}); err == nil {
				for _, w := range raw.(*PlanResult).Warnings {
					if strings.HasPrefix(w.Message, where) {
						t.Errorf("%s: a filter without the word: %q", name, w.Message)
					}
				}
			}
			if raw, err = RunVerify(VerifyFlags{Manifest: save}); err != nil {
				t.Fatalf("%s: %+v", name, err)
			}
			said("verify", raw.(*VerifyResult).Warnings)
		})
	}
	setup := write(t, filepath.Join(t.TempDir(), "mine.jsonc"), `{"version":1,"name":"x","apps":[],"homeManager":{"settings":{"files":{"~/.a":"`+outside+`"}}}}`)
	withRealizerAndBrew(&fakeRealizer{}, panicBrewDriverFn(t), func() {
		raw, err := RunRebuild(RebuildFlags{From: setup, DryRun: true})
		if err != nil || raw.(*RebuildResult).Apply.(*ApplyResult).HomeManager == nil {
			t.Errorf("a setup by hand: %+v", err)
		}
	})
}
