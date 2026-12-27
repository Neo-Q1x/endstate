// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"path/filepath"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// An earlier name may not be one of a module of today, and leads to one.
func TestEveryRenamedModuleIsInTheCatalogUnderItsNewNameOnly(t *testing.T) {
	catalog, err := LoadCatalog(filepath.Join(representativeRepoRoot(t), "modules", "apps"))
	if err != nil {
		t.Fatal(err)
	}
	for before, now := range renamed {
		if catalog[before] != nil || catalog[now] == nil {
			t.Errorf("%s is now %s, but the catalogue does not say so", before, now)
		}
	}
}

func TestASetupMayNameAModuleByItsEarlierName(t *testing.T) {
	catalog := map[string]*Module{"apps.intellij-idea": {ID: "apps.intellij-idea", Restore: []RestoreDef{{Type: "copy", Source: "a", Target: "b"}}}}
	for name, tc := range map[string]struct {
		modules, without []string
		want             int
	}{
		"the earlier name":             {modules: []string{"apps.intellij-idea-ultimate"}, want: 1},
		"both names":                   {modules: []string{"apps.intellij-idea", "apps.intellij-idea-ultimate"}, want: 1},
		"left out by the earlier name": {modules: []string{"apps.intellij-idea"}, without: []string{"intellij-idea-ultimate"}},
	} {
		mf := &manifest.Manifest{ConfigModules: tc.modules, ExcludeConfigs: tc.without}
		if err := ExpandConfigModulesFor(mf, catalog, PlatformWindows); err != nil {
			t.Fatal(err)
		}
		if len(mf.Restore) != tc.want || (tc.want > 0 && mf.Restore[0].FromModule != "apps.intellij-idea") {
			t.Errorf("%s: %+v", name, mf.Restore)
		}
	}
}
