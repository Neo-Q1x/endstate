// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// changingFolderPlans returns the plans of an invented app that keeps the settings of each
// version in its own folder.
func changingFolderPlans(t *testing.T, root string) []ConfigSetCapturePlan {
	t.Helper()
	module, err := modules.ParseModuleJSON([]byte(`{
  "moduleSchemaVersion": 2, "id": "apps.example", "displayName": "Example", "sensitivity": "low", "matches": {},
  "config": {
    "instanceDetectors": [{ "id": "versions", "type": "path", "glob": "unused", "versionPattern": "^Example(?P<version>[0-9.]+)$" }],
    "sets": [{ "id": "preferences", "generations": [{ "id": "g1", "order": 1,
      "capture": { "files": [{ "source": "${instance.root}/colors.xml", "dest": "colors.xml", "optional": true }] }
    }] }]
  }
}`))
	if err != nil {
		t.Fatal(err)
	}
	module.Config.InstanceDetectors[0].Glob = filepath.Join(root, "Example*")
	instances, err := modules.DiscoverInstances(module, nil, modules.DiscoveryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	module.Config.InstanceDetectors[0].Glob = "unused"
	var plans []ConfigSetCapturePlan
	for _, instance := range instances {
		plans = append(plans, ConfigSetCapturePlan{Module: module, Set: &module.Config.Sets[0], Generation: &module.Config.Sets[0].Generations[0], Instance: instance})
	}
	return plans
}

// A save holds each version that has settings, so that a restore can still choose when the
// old computer is gone.
func TestCreateCaptureBundleSavesTheFolderOfEachVersion(t *testing.T) {
	for name, test := range map[string]struct {
		folders map[string]bool // the folder, and whether it has the settings
		link    string          // a folder that is a link to a folder outside
		parent  bool            // the folder above them is a link
		saved   []string
		others  map[string]string
	}{
		"several versions":           {map[string]bool{"Example9.3": true, "Example10.1": true, "Example2.0": true}, "", false, []string{"10.1", "2.0", "9.3"}, nil},
		"the newest has no settings": {map[string]bool{"Example3.1": false, "Example3.0": true}, "", false, []string{"3.0"}, map[string]string{"3.1": CaptureBundleDiagnosticEmpty}},
		"one folder is a link":       {map[string]bool{"Example2.0": true}, "Example3.0", false, []string{"2.0"}, map[string]string{"3.0": ConfigCaptureLinkUnsupported}},
		"the folder above is a link": {map[string]bool{"Example3.0": true, "Example2.0": true}, "", true, []string{"2.0", "3.0"}, nil},
		"a link above and one below": {map[string]bool{"Example2.0": true}, "Example3.0", true, []string{"2.0"}, map[string]string{"3.0": ConfigCaptureLinkUnsupported}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			apps := filepath.Join(dir, "apps")
			if test.parent {
				if err := os.Mkdir(filepath.Join(dir, "other drive"), 0o700); err != nil {
					t.Fatal(err)
				}
				requireCaptureSymlink(t, filepath.Join(dir, "other drive"), apps)
			}
			for folder, has := range test.folders {
				if err := os.MkdirAll(filepath.Join(apps, folder), 0o700); err != nil {
					t.Fatal(err)
				}
				if has {
					writeCaptureFile(t, filepath.Join(apps, folder, "colors.xml"), []byte("colors of "+folder))
				}
			}
			if test.link != "" {
				writeCaptureFile(t, filepath.Join(dir, "outside", "colors.xml"), []byte("outside"))
				requireCaptureSymlink(t, filepath.Join(dir, "outside"), filepath.Join(apps, test.link))
			}
			plans := changingFolderPlans(t, apps)
			result, err := CreateCaptureBundle(testCaptureBundleRequest(t, dir, []*modules.Module{plans[0].Module}, plans))
			if err != nil {
				t.Fatal(err)
			}
			var saved []string
			for _, capture := range result.ConfigCaptures {
				saved = append(saved, capture.SourceInstance.RawVersion)
			}
			slices.Sort(saved)
			if !slices.Equal(saved, test.saved) {
				t.Errorf("saved %v, want %v", saved, test.saved)
			}
			versions, others := map[string]string{}, map[string]string{}
			for _, plan := range plans {
				versions[plan.Instance.ID] = plan.Instance.Version.Raw
			}
			for _, diagnostic := range result.Diagnostics {
				others[versions[diagnostic.InstanceID]] = diagnostic.Code
			}
			if !maps.Equal(others, test.others) {
				t.Errorf("left out %v, want %v", others, test.others)
			}
		})
	}
}
