// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package validationharness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/validationmatrix"
	"github.com/Artexis10/endstate/go-engine/internal/validationmode"
)

// The plan of a fixture and the collector have to agree on what an exclude pattern leaves out,
// also where the pattern begins with the captured folder. This takes the capture step of each
// shipped row that leaves out something at the restore.
func TestCaptureStepOfTheRowsWithARestoreExclude(t *testing.T) {
	engineRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(engineRoot)
	catalog, err := validationmatrix.LoadCatalog(repoRoot, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	var known struct {
		KnownFailures []struct {
			Identity struct{ ModuleID, ScenarioID string }
		}
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, ".github", "validation", "synthetic-known-failures.json"))
	if err != nil || json.Unmarshal(data, &known) != nil {
		t.Fatalf("known failures: %v", err)
	}
	skip := map[string]bool{}
	for _, row := range known.KnownFailures {
		skip[row.Identity.ModuleID+" "+row.Identity.ScenarioID] = true
	}
	var checked []string
	for id, mod := range catalog.Modules {
		if mod.Capture == nil || !slices.ContainsFunc(mod.Restore, func(restore modules.RestoreDef) bool { return len(restore.Exclude) > 0 }) {
			continue
		}
		for _, scenario := range catalog.Records[id].Synthetic.Scenarios {
			if scenario.ID != "default-v1" || skip[id+" "+scenario.ID] {
				continue
			}
			root := filepath.Join(t.TempDir(), "endstate-validation-rows")
			context, restore := reusableFixtureValidationContext(t, root, id, scenario.ID)
			ok := captureStep(t, repoRoot, root, context, mod, scenario)
			restore()
			if ok {
				checked = append(checked, id)
			}
		}
	}
	if !slices.Contains(checked, "apps.playnite") || len(checked) < 7 {
		t.Errorf("checked only %q", checked)
	}
}

// captureStep reports whether the row could be planned here.
func captureStep(t *testing.T, repoRoot, root string, context *validationmode.Context, mod *modules.Module, scenario validationmatrix.Scenario) bool {
	t.Helper()
	plan, failure := compileCompositeFixturePlanAt(repoRoot, context, mod, scenario, &recordingRegistryFixture{})
	if failure != nil {
		return false // it needs a registry
	}
	if failure := plan.MaterializeCaptured(); failure != nil {
		t.Errorf("%s: %+v", mod.ID, failure)
		return false
	}
	files, capture := *mod, *mod.Capture
	capture.RegistryKeys, capture.RegistryValues = nil, nil
	files.Capture = &capture
	manifests := filepath.Join(root, "manifests")
	if err := os.MkdirAll(manifests, 0o700); err != nil {
		t.Fatal(err)
	}
	source, output := filepath.Join(manifests, "source.jsonc"), filepath.Join(manifests, "captured.zip")
	inventory := validationmode.Inventory{AppID: "vendor-fixture", DisplayName: "Fixture", Driver: "winget", Source: "winget", Ref: "Vendor.Fixture"}
	if err := os.WriteFile(source, mustV2JSON(t, manifest.Manifest{
		Version: 1, Name: "captured", CaptureOS: "windows", AdditiveOnly: true, Captured: time.Now().UTC().Format(time.RFC3339),
		Apps: []manifest.App{{ID: inventory.AppID, DisplayName: inventory.DisplayName, Refs: map[string]string{"windows": inventory.Ref}}},
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := bundle.CreateCaptureBundle(bundle.CaptureBundleRequest{
		ManifestPath: source, OutputPath: output, EndstateVersion: "test", OS: "windows",
		Modules: []*modules.Module{&files}, ValidationContext: context,
	}); err != nil {
		t.Errorf("%s: %v", mod.ID, err)
		return true
	}
	runtime := &scenarioRuntime{Module: mod, Scenario: scenario, Plan: plan, Root: root, Nonce: "no-such-text-in-a-save", Inventory: inventory}
	if _, failure := inspectCaptureArtifact(runtime, output); failure != nil {
		t.Errorf("%s: %+v", mod.ID, *failure)
	}
	return true
}
