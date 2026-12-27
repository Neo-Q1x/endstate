// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
	"github.com/Artexis10/endstate/go-engine/internal/validationmode"
	"github.com/Artexis10/endstate/go-engine/internal/verifier"
)

// TestScopeRestoredVerifiesKeepsKeyAndValueNameApart catches verify checking a
// captured setting that this run did not restore. A value name may contain a
// backslash, so value Child\Value on key Example and value Value on key
// Example\Child have the same joined text.
func TestScopeRestoredVerifiesKeepsKeyAndValueNameApart(t *testing.T) {
	const key = `HKCU\Software\Endstate\Example`
	// An unsupported type fails before any registry call; a failed write
	// still counts as acted on, so the identity must come from the action.
	results, err := restore.RunRestore([]restore.RestoreAction{{
		Type: "registry-set", Key: key + `\Child`, ValueName: "Value", ValueType: "REG_UNSUPPORTED",
	}}, restore.RestoreOptions{BackupDir: t.TempDir()}, nil)
	if err != nil || len(results) != 1 {
		t.Fatalf("results = %+v, err = %v", results, err)
	}
	entries := []manifest.VerifyEntry{
		{Type: "registry-value-equals", Path: key, ValueName: `Child\Value`, FromModule: "apps.example"},
		{Type: "registry-value-equals", Path: key + `\Child`, ValueName: "Value", FromModule: "apps.example"},
	}
	evaluate, skipped := scopeRestoredVerifies(entries, restoredRegistryValues(results))
	if len(evaluate) != 1 || evaluate[0].Path != key+`\Child` || len(skipped) != 1 {
		t.Fatalf("evaluate = %+v, skipped = %+v; want only the restored value evaluated", evaluate, skipped)
	}
}

// TestRunVerifyChecksCapturedSettingsOnlyWhenThisRunRestoredThem catches
// verify reporting an OS setting captured on the old PC as a failure when the
// user did not restore it, for example rebuild with restore off or filtered
// to other modules. The new PC keeps its own value there, so the captured
// value is not expected.
func TestRunVerifyChecksCapturedSettingsOnlyWhenThisRunRestoredThem(t *testing.T) {
	const advanced = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	manifestPath := filepath.Join(t.TempDir(), "manifest.jsonc")
	if err := os.WriteFile(manifestPath, []byte(`{
  "version": 1,
  "name": "captured",
  "apps": [],
  "verify": [
    {"type": "registry-value-equals", "path": "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Explorer\\Advanced",
     "valueName": "HideFileExt", "valueType": "REG_DWORD", "data": "0", "fromModule": "windows-settings.explorer"},
    {"type": "file-exists", "path": "C:\\Example\\settings.json"}
  ]
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var evaluated []manifest.VerifyEntry
	original := runVerifierFn
	runVerifierFn = func(entries []manifest.VerifyEntry, _ *validationmode.Context) ([]verifier.VerifyResult, error) {
		evaluated = append([]manifest.VerifyEntry(nil), entries...)
		results := make([]verifier.VerifyResult, len(entries))
		for index, entry := range entries {
			results[index] = verifier.VerifyResult{Type: entry.Type, Pass: false, Message: "differs on this PC"}
		}
		return results, nil
	}
	t.Cleanup(func() { runVerifierFn = original })

	for _, test := range []struct {
		name         string
		restored     []registryValueIdentity
		wantFail     int
		wantSkipped  int
		wantCaptured bool
	}{
		{name: "restore not selected", restored: nil, wantFail: 1, wantSkipped: 1, wantCaptured: false},
		{name: "restored in this run", restored: []registryValueIdentity{{key: advanced, valueName: "HideFileExt"}}, wantFail: 2, wantSkipped: 0, wantCaptured: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			evaluated = nil
			var raw interface{}
			withMockDriver(&mockDriver{}, func() {
				out, eerr := RunVerify(VerifyFlags{Manifest: manifestPath, restoredRegistryValues: test.restored})
				if eerr != nil {
					t.Fatalf("RunVerify: %v", eerr)
				}
				raw = out
			})
			result := raw.(*VerifyResult)
			if result.Summary.Fail != test.wantFail || result.Summary.Skipped != test.wantSkipped {
				t.Fatalf("summary = %+v, want fail=%d skipped=%d; results=%+v", result.Summary, test.wantFail, test.wantSkipped, result.Results)
			}
			capturedEvaluated := false
			for _, entry := range evaluated {
				if entry.FromModule != "" {
					capturedEvaluated = true
				}
			}
			if capturedEvaluated != test.wantCaptured {
				t.Fatalf("captured setting evaluated = %v, want %v", capturedEvaluated, test.wantCaptured)
			}
			if test.wantSkipped == 1 {
				var skipped *VerifyItem
				for index := range result.Results {
					if result.Results[index].Status == "skipped" {
						skipped = &result.Results[index]
					}
				}
				if skipped == nil || skipped.Type != "registry-value-equals" || skipped.Reason != verifyReasonNotRestored {
					t.Fatalf("results = %+v, want one visible skipped captured setting", result.Results)
				}
			}
		})
	}
}

// Only the folder of the waiting settings is not checked. Another path that the module checks,
// such as its program, is a failure when it is missing, and so is the folder of an app that
// does not wait.
func TestOnlyTheFolderOfTheFirstStartWaits(t *testing.T) {
	here := t.TempDir()
	folder, program := filepath.Join(here, "profile"), filepath.Join(here, "program")
	placeOnHostOS(t, "linux")
	original := loadPlacementCatalogFn
	t.Cleanup(func() { loadPlacementCatalogFn = original })
	module := func(id, folder string) *modules.Module {
		checks := []modules.VerifyDef{{Type: "file-exists", Path: folder}, {Type: "file-exists", Path: program}}
		return &modules.Module{ID: id, Platforms: map[string]modules.PlatformVariant{"linux": {
			Restore: []modules.RestoreDef{{Type: "copy", Target: folder + "/a"}, {Type: "copy", Target: program + "s/a"}}, Verify: checks}}}
	}
	loadPlacementCatalogFn = func(string) (map[string]*modules.Module, error) {
		return map[string]*modules.Module{"apps.demo": module("apps.demo", folder), "apps.other": module("apps.other", here+"/other")}, nil
	}
	waits, off := planner.ReasonFirstStartNeeded, planner.ReasonRestoreFiltered
	flags := VerifyFlags{waitingFolders: waitingFolders([]planner.ConfigResolution{{ModuleID: "apps.demo", Reason: &waits}, {ModuleID: "apps.other", Reason: &off}}, here)}
	entries := []manifest.VerifyEntry{{Type: "file-exists", Path: folder}, {Type: "file-exists", Path: program}, {Type: "file-exists", Path: here + "/other"}}
	for _, want := range [][]string{{"skipped", "fail", "fail"}, {"pass", "fail", "fail"}} {
		items, err := manifestVerifies(entries, flags)
		if err != nil || len(items) != 3 {
			t.Fatalf("%+v, %+v", items, err)
		}
		for i := range items {
			if items[i].Status != want[i] {
				t.Errorf("%s: %+v, want %s", entries[i].Path, items[i], want[i])
			}
		}
		writeTree(t, folder, map[string]string{"a": "there"})
	}
}

// Only a path where nothing is waits. What is there and does not open is a failure.
func TestWhatDoesNotOpenIsNoFolderThatWaits(t *testing.T) {
	here := t.TempDir()
	writeTree(t, here, map[string]string{"file": "", "closed/a/b": ""})
	for link, target := range map[string]string{"dead": "gone", "folder": "closed"} {
		if err := os.Symlink(filepath.Join(here, target), filepath.Join(here, link)); err != nil {
			t.Skip(err)
		}
	}
	wants := map[string]bool{"new": true, "new/user": true, "folder/new/user": true, "dead": false, "dead/user": false, "file/user": false, "file/4/user": false, "new*/user": false}
	if os.Geteuid() > 0 {
		if err := os.Chmod(filepath.Join(here, "closed", "a"), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(here, "closed", "a"), 0o700) })
		wants["closed/a/user"] = false
	}
	for name, waits := range wants {
		path := filepath.Join(here, filepath.FromSlash(name))
		items, err := manifestVerifies([]manifest.VerifyEntry{{Type: "file-exists", Path: path}}, VerifyFlags{waitingFolders: []waitingFolder{{path, "demo"}}})
		if err != nil || len(items) != 1 || items[0].Status != map[bool]string{true: "skipped", false: "fail"}[waits] {
			t.Errorf("%s: %+v, %+v; it waits: %v", name, items, err, waits)
		}
	}
}
