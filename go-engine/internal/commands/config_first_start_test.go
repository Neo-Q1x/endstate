// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
)

// A folder belongs to the installed version when all its numbers agree. Several installed versions
// count as not known, so they mark no folder and ask for no first start.
func TestWhichFolderBelongsToTheInstalledVersion(t *testing.T) {
	for name, test := range map[string]struct {
		installed []string
		folders   []string
		marked    []string // the folders of the installed version
		version   string   // the installed version that has a folder
		without   string   // the installed version that has none
	}{
		"one version":                    {[]string{"2025.1.4"}, []string{"2024.3", "2025.1"}, []string{"2025.1"}, "2025.1.4", ""},
		"the same version twice":         {[]string{"2025.1.4", "2025.1.4"}, []string{"2025.1"}, []string{"2025.1"}, "2025.1.4", ""},
		"two versions":                   {[]string{"2025.1.4", "2026.1.3"}, []string{"2024.3", "2025.1", "2026.1"}, nil, "", ""},
		"two versions without a folder":  {[]string{"2025.1.4", "2026.1.3"}, []string{"2024.3"}, nil, "", ""},
		"a version that is not known":    {[]string{"2025.1.4", ""}, []string{"2025.1"}, nil, "", ""},
		"a number that begins like it":   {[]string{"2025.10"}, []string{"2025.1"}, nil, "", "2025.10"},
		"both numbers have their folder": {[]string{"2025.10"}, []string{"2025.1", "2025.10"}, []string{"2025.10"}, "2025.10", ""},
	} {
		t.Run(name, func(t *testing.T) {
			var packages []modules.PackageEvidence
			for _, version := range test.installed {
				packages = append(packages, modules.PackageEvidence{RawVersion: version})
			}
			var targets []planner.TargetInstance
			for _, folder := range test.folders {
				targets = append(targets, planner.TargetInstance{ID: folder, NormalizedVersion: folder,
					Evidence: planner.InstanceEvidence{Type: "path"}})
			}
			markInstalledVersion(targets, packages)
			var marked []string
			for _, target := range targets {
				if target.Installed {
					marked = append(marked, target.ID)
				}
				if target.InstalledVersion != test.version || target.InstalledWithoutFolder != test.without {
					t.Errorf("folder %s: installed %q, without a folder %q; want %q and %q",
						target.ID, target.InstalledVersion, target.InstalledWithoutFolder, test.version, test.without)
				}
			}
			if !slices.Equal(marked, test.marked) {
				t.Errorf("marked %q, want %q", marked, test.marked)
			}
		})
	}
}
