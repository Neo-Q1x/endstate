// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
)

// A small save can hold one row a hundred thousand times. No step goes through all rows again for
// each of them.
func TestAPlanOfManyRowsTakesNoTimeForEachPairOfThem(t *testing.T) {
	const rows = 100_000
	ids, apps := make([]string, rows), make([]manifest.App, rows)
	plan := &PlanResult{Actions: make([]planner.PlanAction, rows)}
	for i := range rows {
		ids[i] = fmt.Sprintf("app-%d", i)
		apps[i] = manifest.App{ID: "app", Driver: "chocolatey", Version: "1", Refs: map[string]string{"windows": "Example.App"}}
		plan.Actions[i] = planner.PlanAction{ID: "app", Driver: "winget", Ref: "Example.App"}
	}
	for name, step := range map[string]func() bool{
		"the versions": func() bool {
			describePackages(plan, apps, "windows")
			return plan.Actions[rows-1].Version == "1"
		},
		"the order": func() bool {
			ordered := inFileOrder(ids, func(id string) string { return id }, append([]string{"made"}, ids...))
			return slices.Equal(ordered, append(slices.Clone(ids), "made"))
		},
		"the settings": func() bool {
			entries := slices.Repeat([]manifest.RestoreEntry{{Type: "copy", Source: "a", Target: "b"}}, rows)
			actions := convertToActions(entries)
			return actions[0].ID == "copy:a->b" && actions[1].ID == "copy:a->b#2" && actions[rows-1].ID == fmt.Sprintf("copy:a->b#%d", rows)
		},
		"the modules of the files": func() bool {
			mf := &manifest.Manifest{CaptureOS: "windows"}
			actions, runs, owners := make([]planner.PlanAction, rows), make([]manifest.RestoreEntry, rows), make([]string, rows)
			for i, id := range ids {
				actions[i], owners[rows-1-i] = planner.PlanAction{ID: id}, id
				runs[i] = manifest.RestoreEntry{FromModule: "apps." + id}
			}
			known := planRowsOf(actions, mf, runs)
			if big := planModule("apps.app-1", mf, nil, "windows", owners, known); !slices.Equal(big.AppIDs, ids) || big.Files != planFilesRestored {
				return false
			}
			for i, id := range ids {
				row := planModule("apps."+id, mf, nil, "windows", ids[i:i+1], known)
				if !slices.Equal(row.AppIDs, ids[i:i+1]) || row.Files != planFilesRestored {
					return false
				}
			}
			return planModule("apps.other", mf, nil, "windows", nil, known).Files == planFilesByHand
		},
		"the settings of a profile": func() bool {
			found, owned := make([]ProfileInspectApp, rows), map[string]*inspectedModule{}
			for i, id := range ids {
				found[i] = ProfileInspectApp{ID: "app:" + id, ManifestAppID: id, DisplayName: "Name of " + id, PackageRefs: []string{"Example." + id}}
				owned[id] = &inspectedModule{key: id, refs: []string{"example." + id}}
				if i%2 == 0 {
					owned[id] = &inspectedModule{key: id, settingAppIDs: []string{id}}
				}
			}
			settings := profileInspectSettings(owned, found)
			return len(settings) == rows && !slices.ContainsFunc(settings, func(row ProfileInspectSettingsApp) bool {
				return row.AppID == nil || row.DisplayName != "Name of "+strings.TrimPrefix(*row.AppID, "app:")
			})
		},
		"the settings of an update": func() bool {
			save, before := &manifest.Manifest{}, matched{here: make([]*computerApp, rows)}
			for _, id := range ids {
				before.saved = append(before.saved, savedAppOf(manifest.App{ID: id}))
				save.Settings = append(save.Settings, manifest.PortableSetting{AppID: id})
			}
			save.Settings[rows-1].AppID = "second"
			u := &saveUpdate{c: saveComparison{save: save}, matched: before, flags: &CaptureFlags{}, twice: map[string]string{"second": ids[0]}}
			return len(u.join(nil)) == rows && save.Settings[rows-2].AppID == ids[rows-2] && save.Settings[rows-1].AppID == ids[0]
		},
	} {
		t.Run(name, func(t *testing.T) {
			done := make(chan bool, 1)
			go func() { done <- step() }()
			select {
			case right := <-done:
				if !right {
					t.Error("the answer is wrong")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("it takes too long")
			}
		})
	}
}
