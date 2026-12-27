// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build windows && windowsproof

package windowsproof

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

// Each update run and each automatic save writes what a reading with Winget says into the save. When two
// readings of an unchanged computer differ, false versions get into it. So a save and two more readings of
// this computer have to name the same apps, sources and versions.
func TestTwoReadingsWithWingetAgree(t *testing.T) {
	proves(t, "a save and two more readings with Winget of an unchanged computer name the same apps, sources and versions")
	engine := installedEngine(t)
	fresh(t)
	save := filepath.Join(t.TempDir(), "unchanged.endstate")
	good[json.RawMessage](t, engine, "capture", "--out", save)

	type reading struct {
		Apps    []map[string]any `json:"apps"`
		Sources []struct {
			Source string `json:"source"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"sources"`
	}
	var readings [2]reading
	for i := range readings {
		readings[i] = good[reading](t, engine, "scan", "--manifest", save)
	}

	for i, r := range readings {
		answered := map[string]bool{}
		for _, source := range r.Sources {
			answered[source.Source] = source.Status == "succeeded"
			if source.Status == "failed" { // the Store can wait for an answer of the person
				say(t, fmt.Sprintf("Reading %d has no answer from %s: %s", i+1, source.Source, source.Reason))
			}
		}
		if !answered["winget"] || !answered["uninstall_list"] {
			t.Fatalf("reading %d has no answer to compare: %+v", i+1, r.Sources)
		}
		counts := map[string]int{}
		for _, row := range r.Apps {
			delete(row, "icon") // the engine reads icons only for some seconds, so one can be missing
			change := fmt.Sprint(row["change"])
			if counts[change]++; change == "new" || change == "gone" || change == "moved" {
				t.Errorf("reading %d differs from the save: %s", i+1, asText(t, row))
			}
			if row["source"] == "winget" && change == "same" {
				counts["same, from Winget"]++
			}
		}
		if counts["same, from Winget"] == 0 {
			t.Errorf("reading %d has no app of Winget with the version of the save, so it proves nothing: %v", i+1, counts)
		}
		say(t, fmt.Sprintf("Reading %d against the save: %v", i+1, counts))
	}

	first, second := readings[0].Apps, readings[1].Apps
	if len(first) != len(second) {
		t.Fatalf("the first reading has %d apps, and the second one %d", len(first), len(second))
	}
	for i := range first {
		if a, b := asText(t, first[i]), asText(t, second[i]); a != b {
			t.Errorf("the readings differ\nfirst:  %s\nsecond: %s", a, b)
		}
	}
}
