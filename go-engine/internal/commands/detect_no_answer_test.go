// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"
	"errors"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
)

// quietAppDriver is Winget that says nothing about the app Example.Quiet.
type quietAppDriver struct {
	*sourceApplyDriver
	installed []string
}

func (d *quietAppDriver) DetectSource(string, string) (bool, string, error) {
	panic("the batch has an answer for each app")
}

func (d *quietAppDriver) InstallSource(ref, source string) (*driver.InstallResult, error) {
	d.installed = append(d.installed, ref)
	return d.sourceApplyDriver.InstallSource(ref, source)
}

func (d *quietAppDriver) DetectBatchSource(refs []string, source string) (map[string]driver.DetectResult, error) {
	results, err := d.sourceApplyDriver.DetectBatchSource(refs, source)
	if _, asked := results["Example.Quiet"]; asked {
		results["Example.Quiet"] = driver.DetectResult{Err: errors.New("no answer")}
	}
	return results, err
}

// An app without an answer is failed, and it is neither missing nor installed. The other apps keep their rows.
func TestAnAppWithoutAnAnswerCostsOnlyItsRow(t *testing.T) {
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	winget := func() *quietAppDriver {
		return &quietAppDriver{sourceApplyDriver: &sourceApplyDriver{present: map[string]bool{"winget\x00Example.Notes": true}}}
	}
	refs := []string{"Example.Notes", "Example.Quiet", "Example.Paint"}
	path := writeLaneManifest(t, `
		{"id":"notes","refs":{"windows":"Example.Notes"}},
		{"id":"quiet","refs":{"windows":"Example.Quiet"}},
		{"id":"paint","refs":{"windows":"Example.Paint"}}`)
	mf := &manifest.Manifest{}
	for _, ref := range refs {
		mf.Apps = append(mf.Apps, manifest.App{ID: ref, Refs: map[string]string{"windows": ref}})
	}

	t.Run("plan", func(t *testing.T) {
		plan, err := planner.ComputePlanForHost(mf, winget(), "windows")
		if err != nil || len(plan.Actions) != 3 {
			t.Fatalf("%+v, %v", plan, err)
		}
		for i, want := range []string{"present", "failed", "missing"} {
			if got := plan.Actions[i]; got.CurrentStatus != want {
				t.Errorf("%s: %+v, want %s", refs[i], got, want)
			}
		}
	})
	t.Run("apply", func(t *testing.T) {
		d := winget()
		withNamedDriverLanes(t, map[string]driver.Driver{"winget": d}, nil, func() {
			raw, failed := RunApply(ApplyFlags{Manifest: path, Confirm: true})
			if failed != nil {
				t.Fatal(failed)
			}
			for i, want := range []string{driver.StatusPresent, driver.StatusFailed, driver.StatusInstalled} {
				if got := raw.(*ApplyResult).Actions[i]; got.Status != want {
					t.Errorf("%s: %+v, want %s", refs[i], got, want)
				}
			}
		})
		if len(d.installed) != 1 || d.installed[0] != "Example.Paint" {
			t.Errorf("installed %q", d.installed)
		}
	})
	t.Run("verify", func(t *testing.T) {
		withNamedDriverLanes(t, map[string]driver.Driver{"winget": winget()}, nil, func() {
			raw, failed := RunVerify(VerifyFlags{Manifest: path})
			if failed != nil {
				t.Fatal(failed)
			}
			for i, want := range []string{"", driver.ReasonInstallFailed, driver.ReasonMissing} {
				if got := raw.(*VerifyResult).Results[i]; got.Reason != want {
					t.Errorf("%s: %+v, want the reason %q", refs[i], got, want)
				}
			}
		})
	})
	t.Run("settings", func(t *testing.T) {
		catalog := map[string]*modules.Module{}
		for _, ref := range refs {
			catalog[ref] = &modules.Module{ID: ref, Matches: modules.MatchCriteria{Winget: []string{ref}}}
		}
		evidence, err := newDriverConfigRestoreEvidenceSource(winget(), mf.Apps, "winget").Snapshot(context.Background(), configRestoreDetectionRequest{Modules: catalog})
		if err != nil {
			t.Fatal(err)
		}
		if _, failed := evidence.FailedModules["Example.Quiet"]; !failed || len(evidence.FailedModules) != 1 {
			t.Errorf("failed modules: %v", evidence.FailedModules)
		}
	})
}
