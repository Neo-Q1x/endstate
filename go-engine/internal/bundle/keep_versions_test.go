// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// A file that a save may not have any more also leaves the list of a version that stays. A restore
// would look for a listed file and not find it.
func TestAKeptVersionListsOnlyTheFilesThatStay(t *testing.T) {
	const id = "apps.v2"
	dir := t.TempDir()
	root := filepath.Join(dir, "v2")
	writeCaptureFile(t, filepath.Join(root, "prefs.json"), []byte("prefs"))
	writeCaptureFile(t, filepath.Join(root, "account.json"), []byte("account"))
	module := func(secrets string) *modules.Module {
		parsed, err := modules.ParseModuleJSON([]byte(`{"moduleSchemaVersion": 2, "id": "apps.v2", "displayName": "V2", "sensitivity": "low",
			"matches": {}, ` + secrets + `"config": {"sets": [{"id": "preferences", "generations": [{"id": "g1", "order": 1, "capture": {"files": [
				{"source": "${instance.root}/prefs.json", "dest": "prefs.json"},
				{"source": "${instance.root}/account.json", "dest": "account.json"}]}}]}]}}`))
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	plan := testGenerationCapturePlan(t, id, "instance-a", root, false, false)
	plan.Module = module("")
	plan.Set = &plan.Module.Config.Sets[0]
	plan.Generation = &plan.Set.Generations[0]
	request := testCaptureBundleRequest(t, dir, []*modules.Module{plan.Module}, []ConfigSetCapturePlan{plan})
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	now := module("")
	now.Secrets = &modules.SecretsDef{Files: []string{filepath.Join(root, "account.json")}}
	now.Config.InstanceDetectors = []modules.InstanceDetectorDef{{ID: "path", Type: "path", Glob: filepath.Join(dir, "v*")}}
	request.Modules, request.GenerationPlans = nil, nil
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{id: now}, LeaveOut: true}
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	saved, _ := loadCaptureBundle(t, request.OutputPath)
	if len(saved.ConfigCaptures) != 1 {
		t.Fatalf("the save has %d versions, want 1", len(saved.ConfigCaptures))
	}
	var listed []string
	for _, file := range saved.ConfigCaptures[0].PayloadManifest {
		listed = append(listed, file.RelativePath)
	}
	if want := []string{"prefs.json"}; !slices.Equal(listed, want) {
		t.Errorf("the save lists %q, want %q", listed, want)
	}
}

// The version that this run read again is not lost, also when its folder has another name now.
func TestTheSameVersionInAnotherFolderIsNotReplaced(t *testing.T) {
	const id = "apps.v2"
	dir := t.TempDir()
	old, now := filepath.Join(dir, "old"), filepath.Join(dir, "now")
	writeCaptureFile(t, filepath.Join(old, "prefs.json"), []byte("old"))
	writeCaptureFile(t, filepath.Join(now, "prefs.json"), []byte("now"))
	first := testGenerationCapturePlan(t, id, "instance-a", old, false, false)
	second := first
	second.Instance.ID, second.Instance.Root, second.Instance.Evidence.Path = "instance-b", now, now
	request := testCaptureBundleRequest(t, dir, []*modules.Module{first.Module}, []ConfigSetCapturePlan{first})
	if _, err := CreateCaptureBundle(request); err != nil {
		t.Fatal(err)
	}
	request.GenerationPlans = []ConfigSetCapturePlan{second}
	request.Keep = &KeptSettings{Save: request.OutputPath, Catalog: map[string]*modules.Module{id: first.Module},
		Read: map[string]bool{id: true}, LeaveOut: true}
	result, err := CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keptText(t, request.OutputPath); !slices.Equal(got, []string{id + ": now"}) {
		t.Errorf("the save has %q", got)
	}
	if len(result.Earlier) != 0 {
		t.Errorf("the report says that something is gone: %+v", result.Earlier)
	}
}
