// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const waitingText = `"waitingApps": [{"app": {"id": "tool", "refs": {"windows": "Example.Tool"}}, "mayBe": {"source": "uninstall_list", "ref": "Tool 2"}}]`

// versionAndForm gives the two members of a save's text that say how to read it.
func versionAndForm(t *testing.T, text []byte) string {
	t.Helper()
	var written map[string]any
	if err := json.Unmarshal(text, &written); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(written["version"], written["form"])
}

// A save that holds an app which is left out or waits has a version that an engine before this one
// refuses, so that nobody reads it as if the list were absent. Without such an app the save keeps its version.
func TestASaveWithChoicesHasItsOwnVersion(t *testing.T) {
	out := []LeftOutApp{{Source: "winget", Ref: "Example.Paint", By: ByPerson}}
	waits := []WaitingApp{{App: json.RawMessage(`{"id":"tool","refs":{"windows":"Example.Tool"}}`), MayBe: LeftOutApp{Source: "uninstall_list", Ref: "Tool 2"}}}
	for _, tc := range []struct {
		name    string
		version any
		record  CaptureRecord
		want    string
	}{
		{"no app is out or waits", 1, CaptureRecord{}, "1 <nil>"},
		{"no app is out or waits in the second form", 2, CaptureRecord{}, "2 <nil>"},
		{"an app waits", 1, CaptureRecord{WaitingApps: waits}, "3 1"},
		{"an app waits in the second form", 2, CaptureRecord{WaitingApps: waits}, "3 2"},
		{"an app is left out", 1, CaptureRecord{LeftOut: out}, "3 1"},
		{"an app is left out in the second form", 2, CaptureRecord{LeftOut: out}, "3 2"},
		{"an app is unread", 1, CaptureRecord{UnreadApps: out}, "1 <nil>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			save := Manifest{Version: tc.version, Apps: []App{}}
			save.CaptureRecord = tc.record
			for _, write := range []func() ([]byte, error){
				func() ([]byte, error) { return json.Marshal(save) },
				func() ([]byte, error) { return json.MarshalIndent(&save, "", "  ") },
			} {
				text, err := write()
				if err != nil {
					t.Fatal(err)
				}
				if got := versionAndForm(t, text); got != tc.want {
					t.Errorf("version and form are %s, want %s", got, tc.want)
				}
			}
		})
	}
}

func TestTheLoaderReadsASaveWithAWaitingApp(t *testing.T) {
	app := `{"id": "notes", "refs": {"windows": "Example.Notes"}}`
	write := func(t *testing.T, text string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "save.jsonc")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("it has the form that the save names", func(t *testing.T) {
		path := write(t, `{"version": 3, "form": 1, "apps": [`+app+`], `+waitingText+`}`)
		save, err := LoadManifest(path)
		if err != nil {
			t.Fatal(err)
		}
		if save.Version != 1 || len(save.WaitingApps) != 1 || len(save.Apps) != 1 {
			t.Fatalf("version %v, %d apps that wait, %d apps", save.Version, len(save.WaitingApps), len(save.Apps))
		}
		text, err := json.Marshal(save)
		if err != nil {
			t.Fatal(err)
		}
		if got := versionAndForm(t, text); got != "3 1" {
			t.Errorf("written again, version and form are %s", got)
		}
		save.WaitingApps = nil
		if text, err = json.Marshal(save); err != nil {
			t.Fatal(err)
		}
		if got := versionAndForm(t, text); got != "1 <nil>" {
			t.Errorf("without the app that waited, version and form are %s", got)
		}
		if result := ValidateProfile(path); !result.Valid {
			t.Errorf("the check of a save refuses it: %+v", result.Errors)
		}
	})

	const out = `"leftOut": [{"source": "winget", "ref": "Example.Paint"}]`
	set, err := json.Marshal(validConfigCaptureValue("example"))
	if err != nil {
		t.Fatal(err)
	}
	second := out + `, "configCaptures": [` + string(set) + `]` // a file of the second form has one
	for name, tc := range map[string]struct {
		text string
		form int
		want string
	}{
		"a left-out app in version 3":                                    {`{"version": 3, "form": 2, "apps": [` + app + `], ` + second + `}`, 2, "3 2"},
		"a left-out app in version 1, from a build between two releases": {`{"version": 1, "apps": [` + app + `], ` + out + `}`, 1, "3 1"},
		"a left-out app in version 2, from a build between two releases": {`{"version": 2, "apps": [` + app + `], ` + second + `}`, 2, "3 2"},
	} {
		t.Run(name, func(t *testing.T) {
			path := write(t, tc.text)
			save, err := LoadManifest(path)
			if err != nil {
				t.Fatal(err)
			}
			if save.Version != tc.form || len(save.LeftOut) != 1 {
				t.Fatalf("version %v, %d left-out apps", save.Version, len(save.LeftOut))
			}
			text, err := json.Marshal(save)
			if err != nil {
				t.Fatal(err)
			}
			if got := versionAndForm(t, text); got != tc.want {
				t.Errorf("written again, version and form are %s, want %s", got, tc.want)
			}
			if result := ValidateProfile(path); !result.Valid {
				t.Errorf("the check of a save refuses it: %+v", result.Errors)
			}
		})
	}

	for name, tc := range map[string]struct{ text, words string }{
		"without a form":       {`{"version": 3, "apps": [` + app + `]}`, `"form"`},
		"with an unknown form": {`{"version": 3, "form": 3, "apps": [` + app + `]}`, `"form"`},
		"of a later version":   {`{"version": 4, "form": 1, "apps": [` + app + `]}`, "A newer version of Endstate wrote this file"},
	} {
		t.Run(name+" it is refused", func(t *testing.T) {
			path := write(t, tc.text)
			_, err := LoadManifest(path)
			if err == nil || ManifestDiagnosticCode(err) != ManifestDiagnosticUnsupportedVersion || !strings.Contains(err.Error(), tc.words) {
				t.Errorf("the loader answers %v", err)
			}
			result := ValidateProfile(path)
			if result.Valid || len(result.Errors) == 0 || result.Errors[0].Code != "UNSUPPORTED_VERSION" || !strings.Contains(result.Errors[0].Message, tc.words) {
				t.Errorf("the check of a save answers %+v", result)
			}
		})
	}
}

// One name that two readings have keeps one word for who gave it, whichever reading comes first. The save
// has two words. Another one is a word that this version does not know: it stays when both readings have
// it, and it never stands for the person or for a source.
func TestJoinedBy(t *testing.T) {
	for _, row := range [][3]string{
		{ByPerson, BySource, ByPerson}, {ByPerson, "", ByPerson}, {ByPerson, "later_word", ByPerson},
		{BySource, BySource, BySource}, {BySource, "", ""}, {"", "", ""},
		{"later_word", BySource, ""}, {"later_word", "", ""}, {"later_word", "later_word", "later_word"},
	} {
		if got, back := JoinedBy(row[0], row[1]), JoinedBy(row[1], row[0]); got != row[2] || back != row[2] {
			t.Errorf("a name by %q and by %q is by %q, and by %q the other way: want %q", row[0], row[1], got, back, row[2])
		}
	}
}
