// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// A restore reads a file that it merges as a whole, and refuses one over the limit. So a save does not
// hold such a file, and says which one it is. The other settings of the app are saved.
func TestASaveLeavesOutASettingsFileThatNoRestoreMerges(t *testing.T) {
	for kind, large := range map[string]string{
		"merge-json": `{"a":[` + strings.Repeat("1,", configdoc.SavedJSON.Values) + `1]}`,
		"merge-ini":  strings.Repeat("a=1\n", configdoc.SavedLines.Values+1),
		"append":     strings.Repeat("a", int(configdoc.SavedLines.Bytes)+1),
	} {
		for _, others := range []bool{false, true} {
			name := kind + map[bool]string{false: ", alone", true: ", beside another file"}[others]
			t.Run(name, func(t *testing.T) {
				put, capture := computerWith(t, "windows", []aProgram{{id: "other", name: "Other", named: map[string][]string{"windows winget": {"Ex.Other"}}}})
				put([]aCopy{{"winget", "Ex.Other", "Other"}})
				writeRepoFile(t, os.Getenv("ENDSTATE_ROOT"), "modules/apps/other/module.jsonc", `{"id":"apps.other","displayName":"Other","sensitivity":"low","matches":{"winget":["Ex.Other"]},
 "capture":{"files":[{"source":"~/.other/large.conf","dest":"apps/other/large.conf"},{"source":"~/.other/keys.json","dest":"apps/other/keys.json","optional":true}]},
 "restore":[{"type":"`+kind+`","source":"./payload/apps/other/large.conf","target":"~/.other/large.conf"},
  {"type":"copy","source":"./payload/apps/other/keys.json","target":"~/.other/keys.json","optional":true}]}`)
				home := os.Getenv("HOME")
				putHome(t, home, map[string]string{".other/large.conf": `{}`})
				if others {
					putHome(t, home, map[string]string{".other/keys.json": `{"file":"of keys"}`})
				}
				small, err := capture(CaptureFlags{})
				if err != nil {
					t.Fatalf("%+v", err)
				}
				if !slices.Contains(small.Entries, "configs/other/large.conf") {
					t.Fatalf("a small file is not saved: %q", small.Entries)
				}

				putHome(t, home, map[string]string{".other/large.conf": large})
				for what, flags := range map[string]CaptureFlags{"a new save": {}, "an update": {Update: true, Manifest: small.Path}} {
					saved, err := capture(flags)
					if err != nil {
						t.Fatalf("%s: %+v", what, err)
					}
					// An update keeps the earlier settings of an app of which it got none.
					if slices.Contains(saved.Entries, "configs/other/large.conf") != (flags.Update && !others) || slices.Contains(saved.Entries, "configs/other/keys.json") != others {
						t.Errorf("%s holds %q", what, saved.Entries)
					}
					row := saved.Answer.ConfigModules[slices.IndexFunc(saved.Answer.ConfigModules, func(row CaptureModuleResult) bool { return row.ID == "apps.other" })]
					if row.Reason != bundle.CaptureReasonTooLarge || row.Status != map[bool]string{false: "skipped", true: "captured"}[others] || len(row.ByHand) != 0 {
						t.Errorf("%s: %+v", what, row)
					}
					if want := "The save does not hold ~/.other/large.conf of Other, because it is too large to be set up."; !slices.Contains(row.Warnings, want) {
						t.Errorf("%s does not name the file: %+v", what, row)
					}
					if !slices.ContainsFunc(saved.Warnings, func(w CommandWarning) bool { return w.Code == "settings_not_saved" && w.ModuleID == "apps.other" }) {
						t.Errorf("%s does not say that it lacks settings: %+v", what, saved.Warnings)
					}
					extracted, extractErr := bundle.ExtractBundle(saved.Path)
					if extractErr != nil {
						t.Fatal(extractErr)
					}
					mf, loadErr := manifest.LoadManifest(extracted)
					if loadErr != nil {
						t.Fatal(loadErr)
					}
					if !slices.Contains(mf.UnreadSettings, "apps.other") {
						t.Errorf("%s does not say that it lacks settings: %q", what, mf.UnreadSettings)
					}
					for _, entry := range mf.Restore {
						if strings.HasSuffix(entry.Source, "large.conf") && !flags.Update {
							t.Errorf("%s has an entry without its file: %+v", what, entry)
						}
					}
				}
			})
		}
	}
}
