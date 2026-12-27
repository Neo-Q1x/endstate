// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package bundle

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/safepath"
)

// changeBeforeOpen runs change just before the capture opens the file called name.
func changeBeforeOpen(t *testing.T, name string, change func(path string)) {
	t.Helper()
	open := openSettingsFile
	t.Cleanup(func() { openSettingsFile = open })
	openSettingsFile = func(path string) (*os.File, error) {
		if filepath.Base(path) == name {
			change(path)
		}
		return open(path)
	}
}

func replaceBy(t *testing.T, make func(path string) error) func(string) {
	return func(path string) {
		if err := os.RemoveAll(path); err != nil {
			t.Error(err)
		}
		if err := make(path); err != nil {
			t.Error(err)
		}
	}
}

// Nothing that takes the place of a file between the look and the copy comes into the save.
func TestCaptureJudgesTheFileThatItCopies(t *testing.T) {
	setup := func(t *testing.T) (base string, mod *modules.Module) {
		base = t.TempDir()
		app := filepath.Join(base, "app")
		writeSettings(t, app, "settings.json", "sub/one.json", "login.json")
		writeSettings(t, base, "other/one.json", "plain.json")
		return base, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, nil,
			[]string{filepath.Join(app, "login.json"), filepath.Join(base, "other")})
	}
	for name, change := range map[string]func(base string) func(string) error{
		"a link to a withheld file": func(base string) func(string) error {
			return func(path string) error { return os.Symlink("../login.json", path) }
		},
		"a second name of a withheld file": func(base string) func(string) error {
			return func(path string) error { return os.Link(filepath.Join(base, "app", "login.json"), path) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			base, mod := setup(t)
			changeBeforeOpen(t, "one.json", replaceBy(t, change(base)))
			got, staging := legacyResult(t, mod)
			if saved := savedNames(staging); saved != "settings.json" {
				t.Errorf("the save has %q, result %+v", saved, got)
			}
		})
	}
	t.Run("a folder on the way", func(t *testing.T) {
		base, mod := setup(t)
		changeBeforeOpen(t, "one.json", func(path string) {
			replaceBy(t, func(sub string) error { return os.Symlink(filepath.Join(base, "other"), sub) })(filepath.Dir(path))
		})
		_, staging := legacyResult(t, mod)
		if saved := savedNames(staging); saved != "settings.json" {
			t.Errorf("the save has %q", saved)
		}
	})
	t.Run("a link that was judged, now to another file", func(t *testing.T) {
		base, mod := setup(t)
		link := filepath.Join(base, "app", "sub", "near")
		linkSettings(t, filepath.Join(base, "plain.json"), link)
		changeBeforeOpen(t, "plain.json", func(string) {
			replaceBy(t, func(path string) error { return os.Symlink("../login.json", path) })(link)
		})
		saved, _ := savedSettings(t, mod)
		wantSettings(t, saved, "app/settings.json", "app/sub/one.json", "app/sub/near")
		if saved["app/sub/near"] != "plain.json" {
			t.Errorf("the copy holds %q", saved["app/sub/near"])
		}
	})
	t.Run("a pipe", func(t *testing.T) {
		_, mod := setup(t)
		changeBeforeOpen(t, "one.json", replaceBy(t, func(path string) error { makePipe(t, path); return nil }))
		got, staging := legacyResult(t, mod)
		if saved := savedNames(staging); saved != "settings.json" || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "app/sub/one.json of Demo, because "+whyConnection) {
			t.Errorf("the save has %q, warnings %q", saved, got.Warnings)
		}
	})
	t.Run("a socket", func(t *testing.T) {
		base := shortTempDir(t)
		writeSettings(t, base, "app/settings.json", "app/one.json")
		var touched func() bool
		changeBeforeOpen(t, "one.json", replaceBy(t, func(path string) error { touched = makeSocket(t, path); return nil }))
		got, staging := legacyResult(t, demoModule([]modules.CaptureFile{{Source: filepath.Join(base, "app"), Dest: "app"}}, nil, nil))
		if saved := savedNames(staging); saved != "settings.json" || len(got.Warnings) != 1 || touched() {
			t.Errorf("the save has %q, warnings %q", saved, got.Warnings)
		}
	})
}

// What a new save takes over from an earlier one is a file of that save, also when something takes its
// place at the last moment.
func TestAKeptFileIsAFileOfTheEarlierSave(t *testing.T) {
	for name, change := range map[string]func(base, path string) error{
		"nothing changes":     nil,
		"a link":              func(base, path string) error { return os.Symlink(filepath.Join(base, "else", "one.json"), path) },
		"a pipe":              func(_, path string) error { makePipe(t, path); return nil },
		"a folder on the way": func(base, path string) error { return os.Symlink(filepath.Join(base, "else"), filepath.Dir(path)) },
	} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			writeSettings(t, base, "save/configs/a/one.json", "else/one.json")
			if change != nil {
				changeBeforeOpen(t, "one.json", func(path string) {
					gone := path
					if name == "a folder on the way" {
						gone = filepath.Dir(path)
					}
					if err := errors.Join(os.RemoveAll(gone), change(base, path)); err != nil {
						t.Error(err)
					}
				})
			}
			staging := filepath.Join(base, "new")
			err := (&keptSettings{root: filepath.Join(base, "save")}).copy("configs", staging, "configs")
			want := ""
			if change == nil {
				want = "one.json"
			}
			if saved := savedNames(staging); saved != want || (err == nil) != (change == nil) {
				t.Errorf("the save has %q, error %v", saved, err)
			}
		})
	}
}

func savedNames(staging string) string {
	var saved []string
	_ = filepath.Walk(staging, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			saved = append(saved, filepath.Base(path))
		}
		return nil
	})
	return strings.Join(saved, " ")
}

// A file that the system cannot tell from others is never copied on trust.
func TestCaptureLeavesOutAFileWithoutAnIdentity(t *testing.T) {
	app := filepath.Join(t.TempDir(), "app")
	writeSettings(t, app, "settings.json", "gone.json")
	for optional, want := range map[bool]string{true: LegacyCaptureStatusSkipped, false: LegacyCaptureStatusFailed} {
		open := openSettingsFile
		openSettingsFile = func(path string) (*os.File, error) {
			file, err := safepath.OpenToRead(path)
			if filepath.Base(path) == "gone.json" && err == nil { // open, but at no place any more
				_ = os.Remove(path)
				writeSettings(t, app, "gone.json")
			}
			return file, err
		}
		got, _ := legacyResult(t, demoModule([]modules.CaptureFile{{Source: filepath.Join(app, "gone.json"), Dest: "gone.json", Optional: optional}}, nil, nil))
		whole, staging := legacyResult(t, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, nil, nil))
		openSettingsFile = open
		if got.Status != want || got.Reason != CaptureReasonUnsafeLocation || optional != (len(got.Warnings) == 1) {
			t.Errorf("optional %v: %+v", optional, got)
		}
		if saved := savedNames(staging); saved != "settings.json" || len(whole.Warnings) != 1 || !strings.Contains(whole.Warnings[0], "app/gone.json of Demo, because "+whyUnknownFile) {
			t.Errorf("the save has %q, %+v", saved, whole)
		}
	}
}

// One file that this account cannot read does not cost the rest of the settings.
func TestCaptureIsSilentAboutWhatASaveNeverHolds(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	app := filepath.Join(t.TempDir(), "app")
	writeSettings(t, app, "settings.json", "draft.tmp", "Cache/a", "history/a", "keys/a")
	for _, name := range []string{"Cache", "history", "keys"} {
		path := filepath.Join(app, name)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
	}
	changeBeforeOpen(t, "draft.tmp", func(path string) { _ = os.Remove(path) })
	got, staging := legacyResult(t, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, []string{"**/history/**"}, []string{"**/keys/**"}))
	if saved := savedNames(staging); saved != "settings.json" || len(got.Warnings) != 0 || got.Reason != "" || got.SecretsExcluded != 1 {
		t.Errorf("the save has %q, result %+v", saved, got)
	}
}

func TestCaptureKeepsTheRestBesideAnUnreadableFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	base := t.TempDir()
	app := filepath.Join(base, "app")
	writeSettings(t, app, "settings.json", "shut.json", "shut/in.json")
	writeSettings(t, base, "far/one.json")
	linkSettings(t, filepath.Join(base, "far", "one.json"), filepath.Join(app, "to-far"))
	for _, name := range []string{"app/shut.json", "app/shut", "far"} {
		path := filepath.Join(base, name)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
	}
	got, staging := legacyResult(t, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, nil, nil))
	if saved := savedNames(staging); saved != "settings.json" || got.Status != LegacyCaptureStatusCaptured || got.Reason != CaptureReasonNotReadable {
		t.Errorf("the save has %q, result %+v", saved, got)
	}
	if len(got.Warnings) != 3 {
		t.Fatalf("warnings = %q, want three", got.Warnings)
	}
	for i, name := range []string{"app/shut", "app/shut.json", "app/to-far"} {
		if want := "The save does not hold " + name + " of Demo, because " + whyUnreadable; got.Warnings[i] != want {
			t.Errorf("warning %q, want %q", got.Warnings[i], want)
		}
	}
	// Settings that the module needs, and settings of which nothing is left, still fail.
	for _, file := range []modules.CaptureFile{
		{Source: filepath.Join(app, "shut.json"), Dest: "shut.json"},
		{Source: filepath.Join(app, "shut.json"), Dest: "shut.json", Optional: true},
		{Source: filepath.Join(app, "shut"), Dest: "shut"},
		{Source: filepath.Join(app, "shut"), Dest: "shut", Optional: true},
	} {
		got, _ := legacyResult(t, demoModule([]modules.CaptureFile{file}, nil, nil))
		if got.Status != LegacyCaptureStatusFailed || got.Reason != CaptureReasonNotReadable {
			t.Errorf("%+v: %+v, want failed", file, got)
		}
	}
}

// On Linux and macOS two slashes at the start of a link are one, and no other computer.
func TestCaptureFollowsALinkThatBeginsWithTwoSlashes(t *testing.T) {
	base := t.TempDir()
	app := filepath.Join(base, "app")
	writeSettings(t, app, "settings.json", "login.json")
	writeSettings(t, base, "theme.json")
	linkSettings(t, "/"+filepath.Join(base, "theme.json"), filepath.Join(app, "look.json"))
	linkSettings(t, "/"+filepath.Join(app, "login.json"), filepath.Join(app, "same.json"))
	saved, _ := savedSettings(t, demoModule([]modules.CaptureFile{{Source: app, Dest: "app"}}, nil, []string{filepath.Join(app, "login.json")}))
	wantSettings(t, saved, "app/settings.json", "app/look.json")
}

// The same rule holds for settings that a module saves as a set.
func TestConfigSetWithholdsByIdentity(t *testing.T) {
	root := t.TempDir()
	writeSettings(t, root, "keep/prefs.json", "keep/real.json")
	linkSettings(t, filepath.Join("keep", "real.json"), filepath.Join(root, "login.json"))
	plan := testConfigSetCapturePlan(root, &modules.CaptureDef{Files: []modules.CaptureFile{{Source: `${instance.root}/keep`, Dest: "keep"}}})
	plan.Module.Secrets = &modules.SecretsDef{Files: []string{filepath.Join(root, "login.json")}}
	preflight, err := preflightConfigCopies(plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(preflight.items) != 1 || preflight.items[0].dest != "keep/prefs.json" || preflight.secretsExcluded != 1 {
		t.Errorf("items = %+v, withheld %d", preflight.items, preflight.secretsExcluded)
	}
	makePipe(t, filepath.Join(root, "keep", "a-pipe"))
	if _, err := preflightConfigCopies(plan, nil); err == nil || strings.Contains(err.Error(), root) || !strings.Contains(err.Error(), "${instance.root}/keep") {
		t.Errorf("error = %v, want the place in the module", err)
	}
	if runtime.GOOS == "linux" {
		if _, _, err := fingerprintConfigCaptureSource(newLinkedSettings(nil, nil, false, nil), filepath.Join(root, "keep", "a-pipe")); err == nil {
			t.Error("a pipe has no fingerprint")
		}
	}
}
