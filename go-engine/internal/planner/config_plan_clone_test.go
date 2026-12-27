// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"reflect"
	"testing"
)

// Who changes the version facts of a copy does not change those of the plan.
func TestAPlanCloneHasItsOwnVersionFacts(t *testing.T) {
	facts := func() VersionFacts {
		return VersionFacts{
			SavedVersions:   []string{"2025.2"},
			UnfilledFolders: []VersionFolder{{TargetInstanceID: "unfilled", Version: "2025.1"}},
			FolderChoices:   []VersionFolder{{TargetInstanceID: "choice", Version: "2024.3"}},
		}
	}
	plan := ConfigPlan{Sets: []PlanSet{{Resolution: ConfigResolution{VersionFacts: facts()}}}}
	cloned := CloneConfigPlan(plan).Sets[0].Resolution.VersionFacts
	if !reflect.DeepEqual(cloned, facts()) {
		t.Fatalf("the copy has %+v, want %+v", cloned, facts())
	}
	cloned.SavedVersions[0] = "changed"
	cloned.UnfilledFolders[0].Version = "changed"
	cloned.FolderChoices[0].Version = "changed"
	if got := plan.Sets[0].Resolution.VersionFacts; !reflect.DeepEqual(got, facts()) {
		t.Errorf("a change of the copy reached the plan: %+v", got)
	}
}
