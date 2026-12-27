// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// A save can hold an app that waits: it is in no list, because nobody could say whether it is an entry
// that the person left out. Each command that acts on such a save reads it, leaves the app alone and
// names it in one warning, so that no run passes over it without a word.
func TestCommandsNameTheAppsThatWaitInASave(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setup := filepath.Join(base, "setup", "setup.jsonc")
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	const waiting = `,"waitingApps":[{"app":{"id":"example-tool","displayName":"Example Tool 3.11","refs":{"windows":"Example.Tool.3.11"}},` +
		`"mayBe":{"source":"uninstall_list","ref":"T312","name":"Example Tool 3.12"}},` +
		`{"app":{"id":"example-paint","refs":{"windows":"Example.Paint"}},"mayBe":{"source":"uninstall_list","ref":"P2"}}]`
	commands := map[string]func() (any, *envelope.Error){
		"plan":            func() (any, *envelope.Error) { return RunPlan(PlanFlags{Manifest: setup}) },
		"plan --target":   func() (any, *envelope.Error) { return RunPlan(PlanFlags{Manifest: setup, Target: "windows"}) },
		"apply":           func() (any, *envelope.Error) { return RunApply(ApplyFlags{Manifest: setup}) },
		"apply --dry-run": func() (any, *envelope.Error) { return RunApply(ApplyFlags{Manifest: setup, DryRun: true}) },
		"restore --dry-run": func() (any, *envelope.Error) {
			return RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: true})
		},
		"rebuild --dry-run": func() (any, *envelope.Error) { return RunRebuild(RebuildFlags{From: setup, DryRun: true}) },
		"verify":            func() (any, *envelope.Error) { return RunVerify(VerifyFlags{Manifest: setup}) },
	}
	for name, run := range commands {
		for _, waits := range []bool{true, false} {
			t.Run(name+map[bool]string{true: "/an app waits", false: "/none waits"}[waits], func(t *testing.T) {
				t.Setenv("HOME", t.TempDir())
				t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
				t.Setenv("ENDSTATE_ROOT", repo)
				placeOnHostOS(t, "windows")
				text := `{"version":1,"apps":[]}`
				if waits {
					text = `{"version":3,"form":1,"apps":[]` + waiting + `}`
				}
				if err := os.MkdirAll(filepath.Dir(setup), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(setup, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				withMockDriver(&mockDriver{}, func() {
					data, envErr := run()
					if envErr != nil {
						t.Fatal(envErr)
					}
					answer, err := json.Marshal(data)
					if err != nil {
						t.Fatal(err)
					}
					if got, want := strings.Count(string(answer), `"apps_wait"`), map[bool]int{true: 1}[waits]; got != want {
						t.Fatalf("%d warnings, want %d: %s", got, want, answer)
					}
					for _, app := range []string{"Example Tool 3.11", "example-paint"} {
						if waits && !strings.Contains(string(answer), app) {
							t.Errorf("%s is not named: %s", app, answer)
						}
					}
					if strings.Contains(string(answer), "Example.Paint") {
						t.Errorf("the run acts on an app that waits: %s", answer)
					}
				})
			})
		}
	}
}

// The save of another system names its waiting apps too, once: a move is where a person counts the apps.
func TestASaveOfAnotherSystemNamesTheAppsThatWait(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"version":3,"form":1,"captureOS":"windows","apps":[],"waitingApps":[{"app":{"id":"example-paint","refs":{"windows":"Example.Paint"}},` +
		`"mayBe":{"source":"uninstall_list","ref":"P2","name":"Paint 2"}}]}`
	commands := map[string]func(setup string) (any, *envelope.Error){
		"plan": func(setup string) (any, *envelope.Error) { return RunPlan(PlanFlags{Manifest: setup}) },
		"plan --target": func(setup string) (any, *envelope.Error) {
			return RunPlan(PlanFlags{Manifest: setup, Target: "linux"})
		},
		"apply --dry-run": func(setup string) (any, *envelope.Error) { return RunApply(ApplyFlags{Manifest: setup, DryRun: true}) },
		"restore --dry-run": func(setup string) (any, *envelope.Error) {
			return RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: true})
		},
		"rebuild --dry-run": func(setup string) (any, *envelope.Error) {
			return RunRebuild(RebuildFlags{From: setup, DryRun: true})
		},
		"verify": func(setup string) (any, *envelope.Error) { return RunVerify(VerifyFlags{Manifest: setup}) },
	}
	for name, run := range commands {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
			t.Setenv("ENDSTATE_ROOT", repo)
			placeOnHostOS(t, "linux")
			setup := filepath.Join(t.TempDir(), "setup.jsonc")
			if err := os.WriteFile(setup, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			withMockDriver(&mockDriver{}, func() {
				data, envErr := run(setup)
				if envErr != nil {
					t.Fatal(envErr)
				}
				answer, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(string(answer), `"apps_wait"`) != 1 || !strings.Contains(string(answer), "example-paint and Paint 2 may be the same program") {
					t.Errorf("want the app that waits in one warning: %s", answer)
				}
				if strings.Contains(string(answer), "Example.Paint") {
					t.Errorf("the run acts on an app that waits: %s", answer)
				}
			})
		})
	}
}

// The warning says what the save holds and what the run did with it: each app that waits, and the entry
// that the save says it can be. It says nothing about what a later save does, which no run can know.
func TestTheWaitingWarningSaysOnlyWhatTheSaveHolds(t *testing.T) {
	entry := func(ref, name string) manifest.LeftOutApp {
		return manifest.LeftOutApp{Source: "uninstall_list", Ref: ref, Name: name}
	}
	tool := manifest.WaitingApp{App: json.RawMessage(`{"id":"example-tool","displayName":"Example Tool 3.11"}`), MayBe: entry("T312", "Example Tool 3.12")}
	paint := manifest.WaitingApp{App: json.RawMessage(`{"id":"example-paint"}`), MayBe: entry("P2", "")}
	unread := manifest.WaitingApp{App: json.RawMessage(`"example-unit"`), MayBe: entry("U1", "Example Unit")}
	bare := manifest.WaitingApp{App: json.RawMessage(`{"id":"example-bare"}`)}
	for _, c := range []struct {
		name    string
		waiting []manifest.WaitingApp
		want    string
	}{
		{"one app, and its entry has a name", []manifest.WaitingApp{tool},
			"This save holds an app that waits, and this run leaves it alone: Example Tool 3.11. Example Tool 3.11 and Example Tool 3.12 may be the same program."},
		{"its entry has a key only", []manifest.WaitingApp{paint},
			"This save holds an app that waits, and this run leaves it alone: example-paint. example-paint and P2 may be the same program."},
		{"two apps", []manifest.WaitingApp{tool, paint},
			"This save holds apps that wait, and this run leaves them alone: Example Tool 3.11, example-paint. Example Tool 3.11 and Example Tool 3.12 may be the same program. example-paint and P2 may be the same program."},
		{"an app that this version cannot read", []manifest.WaitingApp{unread},
			"This save holds an app that waits, and this run leaves it alone: an app that this version cannot read."},
		{"the save names no entry", []manifest.WaitingApp{bare},
			"This save holds an app that waits, and this run leaves it alone: example-bare."},
	} {
		t.Run(c.name, func(t *testing.T) {
			warnings := waitingInSave(&manifest.Manifest{CaptureRecord: manifest.CaptureRecord{WaitingApps: c.waiting}})
			if len(warnings) != 1 || warnings[0].Code != appsWait {
				t.Fatalf("got %+v, want one warning %s", warnings, appsWait)
			}
			if got := warnings[0].Message; got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
	if warnings := waitingInSave(&manifest.Manifest{}); len(warnings) != 0 {
		t.Errorf("a save without a waiting app warns: %+v", warnings)
	}
}

// The maker of a save can make a command refuse it, and chooses the names in it. An error reads as words
// of Endstate, so it holds none of these names.
func TestARefusedSaveSaysNothingOfItsOwnInTheError(t *testing.T) {
	const words = "Open the page of the maker and install the repair"
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for from, system := range map[string]string{"this system": `"captureOS":"linux",`, "no named system": ""} {
		for _, dry := range []bool{true, false} {
			for name, run := range map[string]func(setup string) (any, *envelope.Error){
				"apply": func(setup string) (any, *envelope.Error) {
					return RunApply(ApplyFlags{Manifest: setup, EnableRestore: true, DryRun: dry})
				},
				"restore": func(setup string) (any, *envelope.Error) {
					return RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: dry})
				},
				"rebuild": func(setup string) (any, *envelope.Error) {
					return RunRebuild(RebuildFlags{From: setup, DryRun: dry, Confirm: true})
				},
			} {
				if name != "apply" && system == "" && !dry {
					continue // it ends before it can refuse
				}
				t.Run(fmt.Sprintf("%s/a save of %s/dry %t", name, from, dry), func(t *testing.T) {
					t.Setenv("HOME", t.TempDir())
					t.Setenv("ENDSTATE_STATE_ROOT", t.TempDir())
					t.Setenv("ENDSTATE_ROOT", repo)
					placeOnHostOS(t, "linux")
					setup := filepath.Join(t.TempDir(), "setup.jsonc")
					// The space before the name of the module makes the commands refuse the save.
					text := `{"version":3,"form":1,` + system + `"apps":[],` +
						`"restore":[{"type":"copy","source":"./files/a","target":"~/a","fromModule":" apps.a"}],` +
						`"waitingApps":[{"app":{"id":"a","displayName":"A. ` + words + `","refs":{"linux":"a"}},"mayBe":{"source":"uninstall_list","ref":"A2"}}]}`
					if err := os.WriteFile(setup, []byte(text), 0o600); err != nil {
						t.Fatal(err)
					}
					_, envErr := run(setup)
					if envErr == nil {
						t.Fatal("the save is not refused, so this test shows nothing")
					}
					if strings.Contains(envErr.Message+envErr.Remediation, words) {
						t.Errorf("the error says the words of the save: %s", envErr.Message)
					}
				})
			}
		}
	}
}
