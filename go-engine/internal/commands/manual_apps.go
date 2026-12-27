// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/arp"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// manualModule is a module that saves the settings of an app which Winget does not have.
// The person updates that app by hand, unless Chocolatey installed it.
type manualModule struct {
	*modules.Module
	listed []*regexp.Regexp // its names in the uninstall list
}

// manualModules finds them in catalog. Only Windows has any.
func manualModules(catalog map[string]*modules.Module) (manual []manualModule) {
	if captureGOOSFn() != "windows" {
		return nil
	}
	catalog = modules.FilterCatalogForPlatform(catalog, modules.PlatformWindows)
	for _, id := range slices.Sorted(maps.Keys(catalog)) {
		m := catalog[id]
		if m.Tier != modules.AppsTier || !m.SavesSettings() || m.InWinget() {
			continue
		}
		entry := manualModule{Module: m}
		for _, pattern := range m.Matches.UninstallDisplayName {
			if name, err := regexp.Compile(pattern); err == nil {
				entry.listed = append(entry.listed, name)
			}
		}
		manual = append(manual, entry)
	}
	return manual
}

func (m manualModule) named(name string) bool {
	return slices.ContainsFunc(m.listed, func(own *regexp.Regexp) bool { return own.MatchString(name) })
}

// isPackage says whether an app that a package manager found is the app of the module.
// A package can come without a name and without its uninstall entry.
func (m manualModule) isPackage(app capturedApp) bool {
	return m.named(app.Name) || app.Driver == "chocolatey" && slices.ContainsFunc(m.Matches.Chocolatey, func(own string) bool {
		return strings.EqualFold(own, app.Refs[modules.PlatformWindows])
	})
}

// app gives the index of the app among names, or -1. An app can have entries for its
// parts too, and theirs are longer.
func (m manualModule) app(names []string) int {
	app := -1
	for i, name := range names {
		if m.named(name) && (app < 0 || len(name) < len(names[app])) {
			app = i
		}
	}
	return app
}

// canBePackage says that Chocolatey has the app of the module among apps, or that it did not answer and
// can have it. Then nobody can say that the person updates the app by hand.
func (m manualModule) canBePackage(apps []capturedApp, unanswered bool) bool {
	return unanswered && len(m.Matches.Chocolatey) > 0 || slices.ContainsFunc(apps, func(app capturedApp) bool {
		return app.Driver == "chocolatey" && m.isPackage(app)
	})
}

func entryNames(entries []arp.Entry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.DisplayName
	}
	return names
}

// withManualApps gives the apps of a reading, and says which of them only a module
// knows. It adds those that are there only as a program, which no save has as an app.
func (r *installedReading) withManualApps(known []manualModule) []foundApp {
	found := make([]foundApp, 0, len(r.apps))
	byEntry := map[string]int{}
	for i, app := range r.apps {
		found = append(found, foundApp{capturedApp: app})
		if app.SeenSource == "uninstall_list" {
			byEntry[captureFingerprintIdentity(app.Fingerprint)] = i
		}
	}
	unowned := map[string]bool{}
	for _, app := range r.unowned {
		unowned[captureFingerprintIdentity(app.Fingerprint)] = true
	}
	names := entryNames(r.listed)
	for _, module := range known {
		entry := module.app(names)
		if entry >= 0 && r.ofPackages[entry] && !unowned[entryIdentity(r.listed[entry])] {
			continue // a package manager knows it
		}
		if entry >= 0 {
			if i, inList := byEntry[entryIdentity(r.listed[entry])]; inList {
				if found[i].module == "" {
					found[i].module, found[i].canBePackage = module.ID, module.canBePackage(r.apps, r.noChocolatey)
				}
				continue
			}
		}
		if !slices.ContainsFunc(r.apps, module.isPackage) && module.ProgramOnHost() {
			app := foundApp{capturedApp: capturedApp{ID: module.ID, Name: module.DisplayName, Installed: true}, module: module.ID}
			app.saw("", "other")
			app.canBePackage = module.canBePackage(nil, r.noChocolatey)
			found = append(found, app)
		}
	}
	return found
}

// nameManualApps says which saved app each module is of, so that a new version with
// another uninstall key is the same app.
func nameManualApps(saved []savedApp, known []manualModule) {
	names := make([]string, len(saved))
	for i, app := range saved {
		if app.Fingerprint != nil && len(app.Refs) == 0 {
			names[i] = app.Name
		}
	}
	for _, module := range known {
		if i := module.app(names); i >= 0 && saved[i].module == "" {
			saved[i].module = module.ID
		}
	}
}
