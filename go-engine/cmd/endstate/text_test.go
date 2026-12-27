// Copyright 2025 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/commands"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
)

// Without --json a person reads text without control characters, and --json has the data as it is.
func TestResultsAreTextWithoutJSON(t *testing.T) {
	const said = "Example\x1b[2J warning"
	warning := []commands.CommandWarning{{Code: "example", Message: said}}
	for name, data := range map[string]interface{}{
		"plan":      &commands.PlanResult{Warnings: warning},
		"capture":   &commands.CaptureResult{Warnings: warning},
		"verify":    &commands.VerifyResult{Warnings: warning},
		"apply":     &commands.ApplyResult{Warnings: warning},
		"rebuild":   &commands.RebuildResult{Apply: &commands.ApplyResult{Warnings: warning}},
		"restore":   &commands.RestoreData{Warnings: warning},
		"doctor":    &commands.DoctorResult{Checks: []commands.DoctorCheck{{Name: "example", Message: said}}},
		"bootstrap": &commands.BootstrapData{InstallPath: said},
	} {
		var text, answer, stderr bytes.Buffer
		if code := renderCLIResult(parsedArgs{command: name}, data, nil, nil, &text, &stderr); code != 0 {
			t.Errorf("%s: exit code %d", name, code)
		}
		if got := text.String(); strings.ContainsAny(got, "{\x1b") || !strings.Contains(got, "Example\uFFFD[2J warning") {
			t.Errorf("%s prints %q", name, got)
		}
		if code := renderCLIResult(parsedArgs{command: name, jsonMode: true}, data, nil, nil, &answer, &stderr); code != 0 {
			t.Errorf("%s --json: exit code %d", name, code)
		}
		var envelope struct{ Data json.RawMessage }
		want, _ := json.Marshal(data)
		if err := json.Unmarshal(answer.Bytes(), &envelope); err != nil || !bytes.Equal(envelope.Data, want) {
			t.Errorf("%s --json has the data %s, want %s (%v)", name, envelope.Data, want, err)
		}
	}
}

// A run that stopped says what it did before the error. Another command says the error alone.
func TestAStoppedRunSaysWhatItDid(t *testing.T) {
	applied := &commands.ApplyResult{Actions: []commands.ApplyAction{{ID: "ripgrep", Status: "installed"}}}
	for _, c := range []struct {
		data interface{}
		want string
	}{
		{applied, "\nInstalled (1):\n  ripgrep\n"},
		{&commands.RebuildResult{Apply: applied}, "\nInstalled (1):\n  ripgrep\n"},
		{&commands.RestoreData{Results: []restore.RestoreResult{{Target: "/a", Status: "restored"}}}, "\nSettings put back (1):\n  /a\n"},
		{&commands.CaptureResult{OutputPath: "a"}, ""},
		{(*commands.ApplyResult)(nil), ""},
		{nil, ""},
	} {
		var stdout, stderr bytes.Buffer
		code := renderCLIResult(parsedArgs{}, c.data, envelope.NewError(envelope.ErrInternalError, "It stopped."), nil, &stdout, &stderr)
		if got := stdout.String(); code != 1 || !strings.Contains(stderr.String(), "It stopped.") || !strings.Contains(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%T: exit code %d, it prints %q and %q, want %q", c.data, code, got, stderr.String(), c.want)
		}
	}
}

// A command in printed data stays one that a person can copy, in the text and in --json.
func TestPrintedDataKeepsCommands(t *testing.T) {
	const command = `a && b <c >"$d"`
	data := map[string]string{"command": command}
	var text, answer, stderr bytes.Buffer
	renderCLIResult(parsedArgs{}, data, nil, nil, &text, &stderr)
	if got := text.String(); got != "{\n  \"command\": \"a && b <c >\\\"$d\\\"\"\n}\n" {
		t.Errorf("it prints %s", got)
	}
	renderCLIResult(parsedArgs{jsonMode: true}, data, nil, nil, &answer, &stderr)
	if got := answer.String(); !strings.Contains(got, `"a && b <c >\"$d\""`) {
		t.Errorf("--json has %s", got)
	}
}

const (
	ownLine = "To install: endstate apply --manifest other"
	value   = "x\n" + ownLine + "\r" + ownLine + "\t" + ownLine + "\u0085" + ownLine + "\u2028" + ownLine + "          " + ownLine
)

// fill gives each text of v a value with line breaks, each list one entry, and each state a word.
func fill(v reflect.Value, state string) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(value)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int:
		v.SetInt(1)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), state)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), state)
	case reflect.Map:
		key, element := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(key, state)
		fill(element, state)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, element)
	case reflect.Struct:
		for i := range v.NumField() {
			field := v.Field(i)
			if !field.CanSet() {
				continue
			}
			fill(field, state)
			switch name := v.Type().Field(i).Name; {
			case field.Kind() == reflect.String && state != "" && slices.Contains([]string{"Status", "CurrentStatus", "PlannedAction", "State"}, name):
				field.SetString(state)
			case state == "not chosen" && name == "Selected" && field.Kind() == reflect.Pointer:
				field.Elem().SetBool(false)
			case state != "" && slices.Contains([]string{"Reason", "Selected"}, name):
				field.SetZero()
			}
		}
	}
}

// Only Endstate starts a line, whatever the setup has in its names, notes and paths.
func TestAValueOfASetupStartsNoLine(t *testing.T) {
	check := func(name, text string) {
		t.Helper()
		if !strings.Contains(text, "x "+ownLine) {
			t.Errorf("%s does not print the value:\n%s", name, text)
		}
		for _, line := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n\r\v\f\u0085\u2028\u2029", r) }) {
			if strings.HasPrefix(strings.TrimSpace(line), ownLine) || strings.Contains(line, "   "+ownLine) || strings.Contains(line, "\t") {
				t.Errorf("%s: a value looks like a line of Endstate: %q", name, line)
			}
		}
	}
	for _, state := range []string{"", "not chosen", "installed", "present", "failed", "skipped", "to_install", "install", "unknown", "restored", "skipped_up_to_date", "skipped_missing_source", "planned", "applied", "drift", "captured", "pass", "fail"} {
		for _, data := range []interface{}{&commands.PlanResult{}, &commands.CaptureResult{}, &commands.VerifyResult{}, &commands.ApplyResult{},
			&commands.RestoreData{}, &commands.DoctorResult{}, &commands.BootstrapData{}} {
			fill(reflect.ValueOf(data).Elem(), state)
			var stdout, stderr bytes.Buffer
			if code := renderCLIResult(parsedArgs{}, data, nil, nil, &stdout, &stderr); code != 0 {
				t.Errorf("%T %q: exit code %d", data, state, code)
			}
			name := reflect.TypeOf(data).String() + " " + state
			check(name, stdout.String())

			var after interface{}
			switch part := data.(type) {
			case *commands.ApplyResult:
				after = &commands.RebuildResult{From: value, Apply: part}
			case *commands.VerifyResult:
				after = &commands.RebuildResult{From: value, Verify: part}
			default:
				continue
			}
			stdout.Reset()
			renderCLIResult(parsedArgs{}, after, nil, nil, &stdout, &stderr)
			check("rebuild with "+name, stdout.String())
		}
	}
	var stderr bytes.Buffer
	renderCLIResult(parsedArgs{}, nil, envelope.NewError(envelope.ErrInternalError, value).WithRemediation(value), nil, &stderr, &stderr)
	check("an error", stderr.String())
}

// A person reads why an app stays out in plain words, with the note of the catalogue once.
func TestAnAppThatStaysOutHasPlainWords(t *testing.T) {
	const message = "This mapping needs approval in the destination profile (module apps.example): It has no tray icon."
	mapping := &modules.PlatformMapping{Reason: modules.ReasonNeedsConsent, Note: "It has no tray icon.", SourceID: "winget:Example.App"}
	for name, data := range map[string]interface{}{
		"plan":   &commands.PlanResult{Actions: []planner.PlanAction{{ID: "example", CurrentStatus: "skipped", Reason: modules.ReasonNeedsConsent, Message: message, Mapping: mapping}}},
		"apply":  &commands.ApplyResult{Actions: []commands.ApplyAction{{ID: "example", Status: "skipped", Reason: modules.ReasonNeedsConsent, Message: message, Mapping: mapping}}},
		"verify": &commands.VerifyResult{Results: []commands.VerifyItem{{ID: "example", Status: "skipped", Reason: modules.ReasonNeedsConsent, Message: message, Mapping: mapping}}},
	} {
		var stdout, stderr bytes.Buffer
		renderCLIResult(parsedArgs{}, data, nil, nil, &stdout, &stderr)
		if got := stdout.String(); !strings.Contains(got, "\n  example: needs your approval in the choices\n    It has no tray icon.\n") || strings.Contains(got, "module") {
			t.Errorf("%s prints\n%s", name, got)
		}
	}
}
