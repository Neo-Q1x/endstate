// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"context"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/driver/winget"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/snapshot"
	"github.com/Artexis10/endstate/go-engine/internal/wingettable/tabletest"
)

// A version that looks like an ID, and an ID that starts with digits: a plan installs none of these again.
func TestThePlanFindsEachAppInTheTableOfWinget(t *testing.T) {
	was := snapshot.ExecCommand
	t.Cleanup(func() { snapshot.ExecCommand = was })
	for _, heading := range tabletest.Headings {
		table := tabletest.Table(heading,
			[]string{"Example Runtime build313_25.1.1-2 (64-bit)", "Example.Runtime3", "build313_25.1.1-2", "build314_26.10.0-0", ""},
			[]string{"360 Example", "360.360Example", "1.0.0.1041", "", ""},
			[]string{"Example Notes", "Example.Notes", "2.5", "2.6", ""})
		snapshot.ExecCommand = func(context.Context, string, ...string) ([]byte, error) { return []byte(table), nil }
		mf := &manifest.Manifest{}
		for _, ref := range []string{"Example.Runtime3", "360.360Example", "Example.Notes", "Example.Other"} {
			mf.Apps = append(mf.Apps, manifest.App{ID: ref, Refs: map[string]string{"windows": ref}})
		}
		plan, err := ComputePlanForHost(mf, winget.New(), "windows")
		if err != nil || len(plan.Actions) != 4 {
			t.Fatalf("%+v, %v", plan, err)
		}
		for i, action := range plan.Actions {
			if want := map[bool]string{true: "missing", false: "present"}[i == 3]; action.CurrentStatus != want {
				t.Errorf("%s: %s, want %s in\n%s", action.ID, action.CurrentStatus, want, table)
			}
		}
	}
}
