// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package commands

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bootstrap"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/portable"
	"github.com/Artexis10/endstate/go-engine/internal/realizer"
)

// listed gives the lines of text below each heading that fits heading.
func listed(text, heading string) string {
	var found []string
	for _, section := range strings.Split(text, "\n\n") {
		if title, rows, _ := strings.Cut(section, "\n"); regexp.MustCompile(heading).MatchString(title) {
			found = append(found, rows)
		}
	}
	return strings.Join(found, "\n")
}

const (
	comes = `^(Settings|Preferences) that would be (put back|set) |that wait `
	stays = `would not |stay as they are|without an answer|^Without|^Not installed`
)

// A preview says that something would not come back only when the run that it shows does not bring
// it back. The test types the command of each preview and looks at the computer.
func TestAPreviewSaysWhatItsRunBringsBack(t *testing.T) {
	const everything = "ABENenGO"
	for _, world := range []struct{ from, to, carries string }{
		{"linux", "linux", everything}, {"windows", "linux", "ABen"}, {"windows", "windows", everything},
	} {
		t.Run(world.from+" to "+world.to, func(t *testing.T) {
			fresh := newSavedBox(t, world.from, world.to, "archive", true)
			for _, state := range []string{"set up", "needs a setup", "needs a person"} {
				if state != "set up" && world.to != "linux" {
					continue
				}
				for _, c := range []struct{ command, brings string }{
					{"apply --enable-restore --manifest", everything},
					{"apply --enable-restore --restore-filter apps.example-editor --manifest", "ABEe"},
					{"apply --enable-restore --only example-editor --manifest", "AEe"},
					{"apply --enable-restore --no-bootstrap --manifest", map[bool]string{true: "GO", false: everything}[state == "needs a setup"]},
					{"rebuild --from", everything},
					{"rebuild --restore-filter apps.example-editor --from", "ABEe"},
					{"rebuild --no-bootstrap --from", map[bool]string{true: "GO", false: everything}[state == "needs a setup"]},
				} {
					name := state + ": " + c.command
					b := fresh()
					b.ready = state == "set up"
					b.connect(state == "needs a person")
					raw, envErr, err := typedRun(append(strings.Fields(c.command), b.setup, "--dry-run")...)
					if err != nil || envErr != nil {
						t.Fatalf("%s: %+v %v", name, envErr, err)
					}
					text := Text(raw, false)
					typed := false
					for _, printed := range printedCommands(text) {
						if strings.HasSuffix(strings.ToLower(printed.sentence), "do it") || strings.HasSuffix(printed.sentence, "do it with") {
							typed = true
							b.ready = b.ready || state == "needs a person"
							if _, envErr, err := typedRun(shellWords(t, printed.line)...); err != nil || envErr != nil {
								t.Fatalf("%s: %s: %+v %v", name, printed.line, envErr, err)
							}
						}
					}
					if got, want := b.has(t), b.finds(c.brings, world.carries); !typed || !slices.Equal(got, want) {
						t.Errorf("%s: the run leaves %q and not %q", name, got, want)
					}
					for letter, row := range map[string]string{"E": ".example-editor/settings.json|apps.example-editor (default)", "N": ".example-notes/settings.json|apps.example-notes (default)",
						"e": "apps.example-editor tabs", "n": "apps.example-notes tabs", "G": ".example-own/settings.json", "O": "/one"} {
						if !strings.Contains(world.carries, letter) {
							continue
						}
						names := func(heading string) bool {
							rows := strings.ReplaceAll(listed(text, heading), os.TempDir(), "") // that folder can have the name of a setting
							return slices.ContainsFunc(strings.Split(row, "|"), func(one string) bool { return strings.Contains(rows, one) })
						}
						brought := strings.Contains(c.brings, letter)
						if names(comes) != brought || names(stays) && brought {
							t.Errorf("%s: the run brings %s: %v, and the preview says it comes: %v, stays: %v\n%s", name, row, brought, names(comes), names(stays), text)
						}
					}
					for letter, app := range map[string]string{"A": "editor", "B": "notes"} {
						denied := strings.Contains(strings.ToLower(listed(text, `^Not installed`)), app)
						said := strings.Contains(strings.ToLower(listed(text, `^Would be installed|^Wait for the setup`)), app)
						brought := strings.Contains(c.brings, letter)
						if chosen := brought || !strings.Contains(c.command, "--only"); chosen && (said != brought || denied == brought) {
							t.Errorf("%s: the run installs %s: %v, and the preview says it comes: %v, stays: %v\n%s", name, app, brought, said, denied, text)
						}
					}
					if c.brings == "GO" && strings.Contains(text, "waiting for the setup") {
						t.Errorf("%s: the closing line counts apps that wait\n%s", name, text)
					}
					result, _ := raw.(*ApplyResult)
					if rebuilt, ok := raw.(*RebuildResult); ok {
						result = rebuilt.Apply.(*ApplyResult)
					}
					if state == "set up" && world.carries == everything && len(result.waitForApp) == 0 {
						t.Errorf("%s: no settings wait for an app that the run installs", name)
					}
					for id, why := range result.waitForApp {
						if (why == afterTheSetup) != (state != "set up") {
							t.Errorf("%s: %s waits %s", name, id, why)
						}
					}
					if result.ConfigResultFields == nil {
						continue
					}
					for _, set := range result.ConfigResolutions {
						if set.Reason == nil || *set.Reason != planner.ReasonTargetDetectionFailed {
							continue
						}
						if state == "set up" || !strings.Contains(set.Message, withoutNix) || set.Remediation == nil || !strings.Contains(*set.Remediation, "Set up Nix") {
							t.Errorf("%s: %s has the answer %q, %v", name, set.ModuleID, set.Message, set.Remediation)
						}
					}
				}
			}
		})
	}
}

// The same for settings whose place Endstate finds only by the app, and for those that Home
// Manager places.
func TestAPreviewOfSettingsForHomeManagerSaysWhatItsRunBringsBack(t *testing.T) {
	const marker = ".ripgrep-installed"
	for _, state := range []string{"set up", "needs a setup", "needs a person"} {
		for _, c := range []struct {
			name, marker string
			app, other   bool
		}{
			{"its app comes with the run", marker, true, false},
			{"another app comes with the run", "", false, true},
			{"no app comes with the run", "", false, false},
		} {
			for _, command := range []string{"apply", "rebuild"} {
				t.Run(fmt.Sprint(state, " ", c.name, " ", command), func(t *testing.T) {
					path, _, home, _, backend := capturedStrategyFixture(t, capturedFixtureOptions{installMarker: c.marker, sibling: true})
					if c.app {
						declareRipgrepPackage(t, path, backend)
					}
					if c.other {
						declareRipgrepPackage(t, path, backend)
						other := realizer.Installable{ID: "other", Ref: "nixpkgs#other"}
						declareInManifest(t, path, map[string]any{"apps": []map[string]any{{"id": other.ID, "refs": map[string]string{"linux": other.Ref}}}})
						backend.planDiff.ToAdd = []realizer.Installable{other}
					}
					backend.onRealize = func() { _ = os.WriteFile(filepath.Join(home, marker), nil, 0o600) }
					ensure, setup := bootstrapBackendsFn, newBootstrapperFn
					t.Cleanup(func() { bootstrapBackendsFn, newBootstrapperFn = ensure, setup })
					ready := state == "set up"
					there := func(bootstrap.Backend) (bool, error) { return ready, nil }
					bootstrapBackendsFn = realEnsureBackends
					newBootstrapperFn = func() *bootstrap.Bootstrapper {
						return &bootstrap.Bootstrapper{Detect: there, Verify: there, Install: func(bootstrap.Backend) error { ready = true; return nil },
							NixSetup: func() bootstrap.Setup {
								return bootstrap.Setup{Command: "engine-setup", TerminalCommand: "sudo engine-setup", NeedsTerminal: state == "needs a person"}
							}}
					}
					words := []string{"apply", "--enable-restore", "--manifest", path, "--dry-run"}
					if command == "rebuild" {
						words = []string{"rebuild", "--from", path, "--dry-run"}
					}
					raw, envErr, err := typedRun(words...)
					if err != nil || envErr != nil {
						t.Fatalf("%+v %v", envErr, err)
					}
					text := Text(raw, false)
					if state == "set up" && c.app {
						// The fixture finds the app by its folder. An app makes that at its first start, so the preview says that.
						if !strings.Contains(listed(text, stays), "at the first start") {
							t.Error(text)
						}
						return
					}
					for _, printed := range printedCommands(text) {
						if strings.Contains(printed.sentence, "do it") {
							ready = ready || state == "needs a person" && strings.Contains(text, "engine-setup")
							if _, envErr, err := typedRun(shellWords(t, printed.line)...); err != nil || envErr != nil {
								t.Fatalf("%s: %+v %v", printed.line, envErr, err)
							}
						}
					}
					_, statErr := os.Stat(backend.targets[0])
					brought, says, denies := statErr == nil, strings.Contains(listed(text, comes+`|^Groups of settings that would come back|^Settings that would`), "ripgrep"), strings.Contains(listed(text, stays), "ripgrep")
					if state == "set up" && !brought {
						t.Error("the fixture brings nothing back")
					}
					if says != brought || denies == brought {
						t.Errorf("the run brings the settings: %v, and the preview says that they come: %v, stay: %v\n%s", brought, says, denies, text)
					}
				})
			}
		}
	}
}

// A preview lets a preference wait only for what its run can bring: for the program that opens the
// files, when the run installs the app, and for the app, when the setup comes first.
func TestAPreviewLetsOnlySettingsOfAnArrivingAppWait(t *testing.T) {
	for _, status := range []string{"to_install", "to_install manual_required", "present", "skipped", "skipped backend_unavailable"} {
		status, why, _ := strings.Cut(status, " ")
		for _, comes := range []bool{true, false} {
			for _, reason := range []string{"setting_owner_unavailable", "handler_unavailable", "app_version_unsupported"} {
				setting := portable.Result{AppID: "example-app", ModuleID: "apps.example-app", ID: "tabs", Status: "skipped", Reason: reason}
				result := &ApplyResult{DryRun: true, restoreOn: true, Actions: []ApplyAction{{ID: "example-app", Driver: "nix", Status: status, Reason: why}},
					Settings: []portable.Result{setting}, afterSetup: map[string]bool{settingName(setting): comes}}
				want := ""
				switch {
				case comes && reason == "setting_owner_unavailable":
					want = "for the setup that the warning below names"
				case status == "to_install" && why == "" && reason == "handler_unavailable":
					want = "for their app, which is not installed yet"
				}
				text := Text(result, false)
				if got := listed(text, "that wait "); want == "" && got != "" || !strings.HasPrefix(strings.TrimSpace(got), want) || strings.Contains(listed(text, "stay as they are"), "tabs") == (want != "") {
					t.Errorf("%s %s, %s, comes after the setup: %v: it waits %q, want %q\n%s", status, why, reason, comes, got, want, text)
				}
			}
		}
	}
}

// The same for the groups of settings: a missing app is no reason when the run brings it.
func TestAPreviewLetsOnlyGroupsOfAnArrivingAppWait(t *testing.T) {
	for reason, waits := range map[planner.ResolutionReason]bool{
		planner.ReasonTargetNotDetected: true, planner.ReasonTargetDetectionFailed: true, planner.ReasonFirstStartNeeded: false,
		planner.ReasonAppNotInSetup: false, planner.ReasonSettingsStrategyUnavailable: false,
	} {
		for _, arrives := range []bool{true, false} {
			result := &ApplyResult{DryRun: true, restoreOn: true, waitForApp: map[string]string{"apps.example-other": afterItsApp},
				ConfigResultFields: &ConfigResultFields{ConfigResolutions: []planner.ConfigResolution{
					{ModuleID: "apps.example-app", ConfigSetID: "tabs", Status: planner.StatusSkipped, Reason: &reason}}}}
			if arrives {
				result.waitForApp["apps.example-app"] = afterItsApp
			}
			text, waits := Text(result, false), waits && arrives
			if strings.Contains(listed(text, "that wait"), "tabs") != waits || strings.Contains(listed(text, "would not come back"), "tabs") == waits {
				t.Errorf("%s, the app comes: %v: it waits: want %v\n%s", reason, arrives, waits, text)
			}
		}
	}
}

// Before the one-time setup, a plan and a preview without restore name the command that brings the
// settings, also when the save has only preferences for this system.
func TestBeforeTheSetupTheTextNamesTheCommandForTheSettings(t *testing.T) {
	const everything = "ABENenGO"
	for from, carries := range map[string]string{"linux": everything, "windows": "ABen"} {
		t.Run(from, func(t *testing.T) {
			fresh := newSavedBox(t, from, "linux", "archive", true)
			for _, c := range []struct{ command, sentence string }{
				{"plan --manifest", toInstallAll}, {"apply --dry-run --manifest", toRestore}, {"rebuild --no-restore --dry-run --from", toRestore},
			} {
				b := fresh()
				b.ready = false
				b.connect(false)
				raw, envErr, err := typedRun(append(strings.Fields(c.command), b.setup)...)
				if err != nil || envErr != nil {
					t.Fatalf("%s: %+v %v", c.command, envErr, err)
				}
				text := Text(raw, false)
				if denied := listed(text, "stay as they are"); strings.Contains(denied, "missing") {
					t.Errorf("from %s, %s denies\n%s", from, c.command, denied)
				}
				typed := false
				for _, printed := range printedCommands(text) {
					if printed.sentence != c.sentence {
						continue
					}
					typed = true
					if _, envErr, err := typedRun(shellWords(t, printed.line)...); err != nil || envErr != nil {
						t.Fatalf("%s: %+v %v", printed.line, envErr, err)
					}
				}
				if got, want := b.has(t), b.finds(everything, carries); !typed || !slices.Equal(got, want) {
					t.Errorf("from %s, %s: %q leaves %q and not %q\n%s", from, c.command, c.sentence, got, want, text)
				}
			}
		})
	}
}

// What the options leave out counts once.
func TestAFilteredGroupCountsOnce(t *testing.T) {
	fresh := newSavedBox(t, "linux", "linux", "archive", true)
	for _, command := range []string{"apply --enable-restore --restore-filter apps.example-editor --manifest", "restore --enable-restore --restore-filter apps.example-editor --manifest"} {
		for _, preview := range []string{"", "--dry-run"} {
			b := fresh()
			raw, envErr, err := typedRun(append(append(strings.Fields(command), b.setup), strings.Fields(preview)...)...)
			if err != nil || envErr != nil {
				t.Fatalf("%s: %+v %v", command, envErr, err)
			}
			text := Text(raw, false)
			if strings.Contains(text, "as a group") || !strings.Contains(listed(text, "^Left out by your options"), "example-notes") || !strings.Contains(text, " 3 left out.") {
				t.Errorf("%s %s:\n%s", command, preview, text)
			}
		}
	}
}

// The check after an apply looks at the settings that the apply was about, and says what became of
// them, also in an archive.
func TestTheCheckAfterAnApplyLooksAtItsSettings(t *testing.T) {
	fresh := newSavedBox(t, "linux", "linux", "archive", true)
	about := func(result *VerifyResult) (all []string) {
		for _, item := range result.Results {
			if item.Type != "app" {
				encoded, _ := json.Marshal(item)
				name := regexp.MustCompile(`example.(editor|notes|own)`).FindString(strings.ToLower(string(encoded)))
				all = append(all, item.Type+" "+strings.ReplaceAll(name, " ", "-")+" "+item.Status)
			}
		}
		slices.Sort(all)
		return all
	}
	both := func(status string, names ...string) (all []string) {
		for _, kind := range []string{"config", "setting"} {
			for _, name := range names {
				all = append(all, kind+" "+name+" "+status)
			}
		}
		return all
	}
	for options, want := range map[string][]string{
		"--enable-restore": both("pass", "example-editor", "example-notes"),
		"--enable-restore --restore-filter apps.example-editor": both("pass", "example-editor"),
		"--restore-filter apps.example-editor":                  both("skipped", "example-editor"),
	} {
		b := fresh()
		raw, envErr, err := typedRun(append(strings.Fields("apply "+options), "--manifest", b.setup)...)
		if err != nil || envErr != nil {
			t.Fatalf("%s: %+v %v", options, envErr, err)
		}
		typed := false
		for _, printed := range printedCommands(Text(raw, false)) {
			if printed.sentence != toCheck {
				continue
			}
			typed = true
			check := func() []string {
				checked, envErr, err := typedRun(shellWords(t, printed.line)...)
				if err != nil || envErr != nil {
					t.Fatalf("%s: %+v %v", printed.line, envErr, err)
				}
				return about(checked.(*VerifyResult))
			}
			if got := check(); !slices.Equal(got, want) {
				t.Errorf("%s\nfinds %q\nand not %q", printed.line, got, want)
			}
			if strings.Contains(options, "--enable-restore") {
				writeTree(t, b.home, map[string]string{".example-editor/settings.json": `{"file":"changed"}`})
				if got := check(); !slices.Contains(got, "config example-editor fail") {
					t.Errorf("%s\nfinds %q after a change of the file", printed.line, got)
				}
			}
		}
		if !typed {
			t.Errorf("%s: no command for the check", options)
		}
	}
}

// The command that changes the versions after a rebuild keeps the filter of the rebuild: apps come
// with it, and the settings that it names are the ones that it speaks of.
func TestTheChangeOfVersionsAfterARebuildHasItsFilter(t *testing.T) {
	keepBoxSeams(t)
	b := newBox(t, boxLanes, "success")
	raw, envErr, err := typedRun("rebuild", "--from", b.path(boxSetup), "--restore-filter", "apps.tool", "--confirm")
	if err != nil || envErr != nil {
		t.Fatalf("%+v %v", envErr, err)
	}
	for _, printed := range printedCommands(Text(raw, false)) {
		if printed.sentence != "To change the versions that differ" {
			continue
		}
		raw, envErr, err := typedRun(shellWords(t, printed.line)...)
		if err != nil || envErr != nil {
			t.Fatalf("%s: %+v %v", printed.line, envErr, err)
		}
		chosen := map[string]bool{}
		for _, row := range raw.(*ApplyResult).RestoreEntries {
			chosen[row.Module] = row.Selected == nil || *row.Selected
		}
		if want := map[string]bool{"apps.tool": true, "apps.other": false, "apps.here": false}; !maps.Equal(chosen, want) || b.apps["here"] != "2" {
			t.Errorf("%s\nis about %v and not %v, and leaves %v", printed.line, chosen, want, b.apps)
		}
		return
	}
	t.Errorf("no command for the versions in\n%s", Text(raw, false))
}

// Offline, a person reads what to do, and a program reads the words of Nix.
func TestAnUnreadableSourceWithoutANetworkSaysSoPlainly(t *testing.T) {
	const raw = "nix flake metadata exited 1: error: unable to download"
	for _, offline := range []bool{true, false} {
		path := writeTempManifest(t, replaceGOOS(availabilityManifest))
		t.Setenv("ENDSTATE_ROOT", t.TempDir())
		answer := realizer.Unavailability{Reason: realizer.ReasonSourceUnreadable, Source: "example-source", Cause: raw, Offline: offline}
		var result any
		withRealizerOnly(&availabilityRealizer{fakeRealizer: availabilityFake(), answers: map[string]realizer.Unavailability{"nixpkgs#vscode": answer}}, func() {
			var err any
			if result, err = RunApply(ApplyFlags{Manifest: path}); result == nil {
				t.Fatal(err)
			}
		})
		text := Text(result, false)
		encoded, err := json.Marshal(result)
		if err != nil || !strings.Contains(string(encoded), raw) {
			t.Errorf("offline %v: the JSON is without the words of Nix: %v", offline, err)
		}
		if strings.Contains(text, checkNetwork) != offline || strings.Contains(text, raw) == offline || !strings.Contains(text, "example-source") {
			t.Errorf("offline %v:\n%s", offline, text)
		}
	}
}

// What Home Manager places has no answer in a preview without Nix. It waits only when the run of
// the preview has Nix.
func TestAPreviewLetsHomeManagerWaitForNix(t *testing.T) {
	for _, kind := range []string{rowHomeManager, rowHomeManagerFile, "copy"} {
		for name, c := range map[string]struct {
			code        string
			noBootstrap bool
			live        bool
			waits       bool
		}{
			"the run sets it up":    {WarningBackendSetupRequired, false, false, true},
			"the run does not":      {WarningBackendSetupRequired, true, false, false},
			"the person sets it up": {WarningBackendSetupManual, true, false, true},
			"it is there":           {"", false, false, false},
			"a live run":            {WarningBackendSetupManual, false, true, false},
		} {
			result := &ApplyResult{DryRun: !c.live, restoreOn: true, noBootstrap: c.noBootstrap,
				RestoreEntries: []RestoreEntryRow{{Type: kind, Target: "/example/home.nix"}}}
			if c.code != "" {
				result.Warnings = []CommandWarning{{Code: c.code, Message: "Nix is missing."}}
			}
			text, waits := Text(result, false), c.waits && kind != "copy"
			if strings.Contains(listed(text, "that wait"), "home.nix") != waits || strings.Contains(listed(text, "without an answer"), "home.nix") == waits {
				t.Errorf("%s, %s: it waits: want %v\n%s", kind, name, waits, text)
			}
			if waits && !strings.Contains(listed(text, "that wait"), afterTheSetup) {
				t.Errorf("%s, %s: it does not say that it waits for the setup\n%s", kind, name, text)
			}
		}
	}
}

// Settings that Home Manager places wait for Nix, not for their app.
func TestASetForHomeManagerWaitsForTheSetup(t *testing.T) {
	reason := planner.ReasonSettingsStrategyUnavailable
	for nix, want := range map[bool]string{true: afterTheSetup, false: ""} {
		first := comesFirst{apps: map[string]string{"apps.example": afterItsApp}, nix: nix}
		if got := first.why(planner.ConfigResolution{ModuleID: "apps.example", Reason: &reason}); got != want {
			t.Errorf("the run has Nix: %v: got %q, want %q", nix, got, want)
		}
	}
}

// withoutNix is what each command says of an app that it cannot look for without Nix.
const withoutNix = "Endstate cannot use Nix on this computer"

// Whatever a person types on a computer whose Nix is missing or does not answer, the reason is the
// same and true, in the text and for a program. No command says that an app or Nix is not there,
// because Endstate cannot know it.
func TestEveryCommandSaysThatItCannotUseNix(t *testing.T) {
	fresh := newSavedBox(t, "linux", "linux", "archive", true)
	for _, there := range []bool{false, true} { // Nix and the apps are there, and the store gives no answer
		for _, byHand := range []bool{false, true} {
			for _, c := range []struct {
				command string
				waits   bool // the run after this preview has Nix, so the text says that the settings wait
			}{
				{"apply --enable-restore --dry-run --manifest", true},
				{"apply --dry-run --manifest", true},
				{"apply --enable-restore --dry-run --no-bootstrap --manifest", byHand},
				{"apply --enable-restore --manifest", false},
				{"apply --enable-restore --no-bootstrap --manifest", false},
				{"rebuild --dry-run --from", true},
				{"rebuild --dry-run --no-bootstrap --from", byHand},
				{"rebuild --confirm --from", false},
				{"rebuild --confirm --no-bootstrap --from", false},
				{"restore --enable-restore --dry-run --manifest", false},
				{"restore --enable-restore --manifest", false},
				{"restore --enable-restore --restore-filter apps.example-editor --manifest", false},
				{"verify --manifest", false},
				{"plan --manifest", true},
			} {
				name := fmt.Sprintf("there %v, by hand %v: %s", there, byHand, c.command)
				b := fresh()
				b.ready = false
				if there {
					b.apps["example-editor"], b.apps["example-notes"] = "1", "1"
				}
				b.connect(byHand)
				raw, envErr, err := typedRun(append(strings.Fields(c.command), b.setup)...)
				if err != nil || envErr != nil {
					t.Fatalf("%s: %+v %v", name, envErr, err)
				}
				text := Text(raw, false)
				encoded, err := json.Marshal(raw)
				if err != nil {
					t.Fatal(err)
				}
				for _, untrue := range []string{"Nix is not set up", "backend is not set up", "not installed yet", "is missing"} {
					if strings.Contains(text, untrue) || strings.Contains(string(encoded), untrue) {
						t.Errorf("%s says %q\n%s\n%s", name, untrue, text, encoded)
					}
				}
				says := strings.Contains(text, withoutNix) && strings.Contains(text, "Set up Nix")
				waits := strings.Contains(listed(text, "that wait "), "for the setup that the warning below names")
				restoreOff := c.command == "apply --dry-run --manifest" // the text says only that restore is off
				if !restoreOff && (says == c.waits || waits != c.waits) {
					t.Errorf("%s: the text names the reason: %v, and says that the settings wait: %v\n%s", name, says, waits, text)
				}
				var tree any
				if err := json.Unmarshal(encoded, &tree); err != nil {
					t.Fatal(err)
				}
				sets := 0
				var walk func(any)
				walk = func(node any) {
					switch node := node.(type) {
					case []any:
						for _, one := range node {
							walk(one)
						}
					case map[string]any:
						for _, one := range node {
							walk(one)
						}
						if node["reason"] == string(planner.ReasonTargetDetectionFailed) {
							sets++
							told := fmt.Sprint(node["message"], node["remediation"])
							if !strings.Contains(fmt.Sprint(node["message"]), withoutNix) || !strings.Contains(told, "Set up Nix") {
								t.Errorf("%s: a set has %v", name, node)
							}
						}
					}
				}
				walk(tree)
				if none := restoreOff || strings.HasPrefix(c.command, "plan"); (sets == 0) != none { // these two give no answer for each set
					t.Errorf("%s: no set in\n%s", name, encoded)
				}
			}
		}
	}
}

// The remedy helps: with Nix, the command that the restore prints writes the settings.
func TestTheRestoreAfterTheSetupOfNixWritesTheSettings(t *testing.T) {
	fresh := newSavedBox(t, "linux", "linux", "archive", true)
	for _, options := range []string{"--enable-restore --dry-run", "--enable-restore"} {
		b := fresh()
		b.ready = false
		b.apps["example-editor"], b.apps["example-notes"] = "1", "1"
		b.connect(false)
		raw, envErr, err := typedRun(append(strings.Fields("restore "+options), "--manifest", b.setup)...)
		if err != nil || envErr != nil {
			t.Fatalf("%s: %+v %v", options, envErr, err)
		}
		b.ready = true
		typed := false
		for _, printed := range printedCommands(Text(raw, false)) {
			if words := shellWords(t, printed.line); slices.Contains(words, "restore") {
				typed = true
				if _, envErr, err := typedRun(words...); err != nil || envErr != nil {
					t.Fatalf("%s: %+v %v", printed.line, envErr, err)
				}
			}
		}
		if got, want := b.has(t), b.finds("ABENGO", "ABENenGO"); options != "--enable-restore" && !typed || typed && !slices.Equal(got, want) {
			t.Errorf("%s leaves %q and not %q", options, got, want)
		}
	}
}

// An app from a package that its module does not know brings no preferences. The preview says so
// before the setup too, and the text after the run says the same.
func TestAPreviewDoesNotLetThePreferencesOfAnotherPackageWait(t *testing.T) {
	fresh := newSavedBox(t, "linux", "linux", "archive", false)
	for _, state := range []string{"set up", "needs a setup", "needs a person"} {
		for _, command := range []string{"plan --manifest", "apply --enable-restore --dry-run --manifest", "apply --dry-run --manifest", "rebuild --dry-run --from"} {
			name := state + ": " + command
			b := fresh()
			b.ready = state == "set up"
			b.connect(state == "needs a person")
			setup := filepath.Join(b.dir, "by hand.jsonc")
			writeTree(t, b.dir, map[string]string{"by hand.jsonc": `{"version":1,"name":"by hand","apps":[{"id":"example-editor","refs":{"linux":"example-another"}},{"id":"example-notes","refs":{"linux":"example-notes"}}],
  "settings":[{"appId":"example-editor","moduleId":"apps.example-editor","id":"tabs","sourceOs":"linux","value":true},{"appId":"example-notes","moduleId":"apps.example-notes","id":"tabs","sourceOs":"linux","value":true}]}`})
			raw, envErr, err := typedRun(append(strings.Fields(command), setup)...)
			if err != nil || envErr != nil {
				t.Fatalf("%s: %+v %v", name, envErr, err)
			}
			text := Text(raw, false)
			if strings.Contains(listed(text, "that wait "), "example-editor") || !strings.Contains(listed(text, "stay as they are"), "Endstate did not find the app: apps.example-editor tabs") {
				t.Errorf("%s: another package brings the preferences\n%s", name, text)
			}
			if waits := strings.Contains(listed(text, "that wait "), "apps.example-notes tabs"); waits != (state != "set up" && command != "apply --dry-run --manifest") {
				t.Errorf("%s: the preferences of the known package wait: %v\n%s", name, waits, text)
			}
			b.ready = b.ready || state == "needs a person"
			var last any
			for _, printed := range printedCommands(text) {
				words := shellWords(t, printed.line)
				if !slices.Contains(words, "--enable-restore") && !slices.Contains(words, "rebuild") {
					continue
				}
				if last, envErr, err = typedRun(words...); err != nil || envErr != nil {
					t.Fatalf("%s: %+v %v", printed.line, envErr, err)
				}
			}
			if state == "needs a person" && strings.HasPrefix(command, "plan") { // its command is to look again
				continue
			}
			files := strings.Join(b.has(t), "\n")
			if last == nil || strings.Contains(files, "example-editor/s.json") || !strings.Contains(files, "example-notes/s.json") || !strings.Contains(files, "app example-another") {
				t.Errorf("%s: the run leaves\n%s\nafter\n%s", name, files, text)
			}
		}
	}
}
