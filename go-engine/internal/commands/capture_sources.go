// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/packagesource"
	"github.com/Artexis10/endstate/go-engine/internal/snapshot"
)

// wingetSourceRetries is the number of additional attempts made for a single
// winget source whose enumeration fails transiently (e.g. WinGet returning
// exit status 0x8a150001 during a community-source outage) before it is
// declared unavailable. A transient failure must not silently cost the user
// their entire community app list.
var wingetSourceRetries = 2

// enumerateWingetSourceWithRetry enumerates a single winget source, retrying a
// transient failure up to wingetSourceRetries times with an increasing backoff
// (snapshotRetryDelay, then doubled) before giving up. Of failed attempts, the one
// with the most packages counts. Without retry it returns a Winget or a source that
// is not there, agreements that wait for the person, and the end of ctx.
func enumerateWingetSourceWithRetry(ctx context.Context, winget snapshot.Reader, source string) ([]driver.InstalledPackage, error) {
	packages, err := enumerateWingetSourceFn(winget, source)
	for attempt := 0; err != nil && attempt < wingetSourceRetries && ctx.Err() == nil; attempt++ {
		if notInstalled(err) || errors.Is(err, driver.ErrUpdatesNeedPersonalAnswer) {
			return packages, err
		}
		time.Sleep(snapshotRetryDelay << attempt)
		again, errAgain := enumerateWingetSourceFn(winget, source)
		if errAgain == nil || len(again) >= len(packages) {
			packages, err = again, errAgain
		}
	}
	return packages, err
}

type sourceWingetCaptureEnumerator struct {
	excludeStore     bool
	structuredEvents bool
	flags            CaptureFlags
}

type captureEnumeratorWithWarnings interface {
	EnumerateInstalledWithWarnings() ([]driver.InstalledPackage, []CommandWarning, error)
}

var enumerateWingetSourceFn = enumerateWingetSource
var wingetExportSourceFn = snapshot.Reader.Export
var wingetDetailsSourceFn = snapshot.Reader.Details
var takeSnapshotSourceFn = snapshot.Reader.List

// enumerateWingetSource lists the packages of one source, without their names and details. With an
// error, the list can have a part of them.
func enumerateWingetSource(winget snapshot.Reader, source string) ([]driver.InstalledPackage, error) {
	exported, incomplete := wingetExportSourceFn(winget, source)
	var packages []driver.InstalledPackage
	for _, app := range exported {
		if strings.TrimSpace(app.ID) != "" {
			packages = append(packages, driver.InstalledPackage{Ref: app.ID, DisplayName: app.Name, Version: app.Version, Source: source})
		}
	}
	return packages, incomplete
}

// addNames completes packages without a name with those of the list that Winget shows. Without that answer
// they count without a name. asked says that Winget was asked.
func addNames(ctx context.Context, winget snapshot.Reader, source string, packages []driver.InstalledPackage) (asked bool) {
	if !slices.ContainsFunc(packages, func(p driver.InstalledPackage) bool { return p.DisplayName == "" }) {
		return false
	}
	listed, _ := onceMore(ctx, func() ([]snapshot.SnapshotApp, error) { return takeSnapshotSourceFn(winget, source) })
	byRef := map[string]snapshot.SnapshotApp{}
	for _, app := range listed {
		if strings.HasSuffix(app.Name, "…") { // Winget cut it, so it is no name
			app.Name = ""
		}
		byRef[strings.ToLower(app.ID)] = app
	}
	for i := range packages {
		app := byRef[strings.ToLower(packages[i].Ref)]
		packages[i].DisplayName, packages[i].Version = cmp.Or(packages[i].DisplayName, app.Name), cmp.Or(packages[i].Version, app.Version)
	}
	return true
}

// addDetails completes packages with what Winget says about each one. A package that it says nothing
// about keeps what the list has.
func addDetails(ctx context.Context, winget snapshot.Reader, source string, packages []driver.InstalledPackage) {
	if !slices.ContainsFunc(packages, func(p driver.InstalledPackage) bool { return !p.InventoryRelationshipKnown }) {
		return
	}
	details, _ := onceMore(ctx, func() (map[string]snapshot.SnapshotApp, error) { return wingetDetailsSourceFn(winget, source) })
	for i := range packages {
		if detail, known := details[strings.ToLower(packages[i].Ref)]; known {
			packages[i].DisplayName = cmp.Or(detail.Name, packages[i].DisplayName)
			packages[i].InventoryLocalIdentifiers, packages[i].InventoryRelationshipKnown = detail.InventoryLocalIdentifiers, true
		}
	}
}

// onceMore repeats a reading that failed, except one that ran out of time and one that would fail again.
func onceMore[T any](ctx context.Context, read func() (T, error)) (T, error) {
	answer, err := read()
	if err == nil || ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || notInstalled(err) || errors.Is(err, snapshot.ErrNoDetails) || errors.Is(err, driver.ErrUpdatesNeedPersonalAnswer) {
		return answer, err
	}
	time.Sleep(snapshotRetryDelay)
	return read()
}

func (e sourceWingetCaptureEnumerator) EnumerateInstalled() ([]driver.InstalledPackage, error) {
	packages, _, err := e.EnumerateInstalledWithWarnings()
	return packages, err
}

func (e sourceWingetCaptureEnumerator) EnumerateInstalledWithWarnings() ([]driver.InstalledPackage, []CommandWarning, error) {
	sources := []string{packagesource.Winget}
	if !e.excludeStore {
		sources = append(sources, packagesource.MSStore)
	}
	var packages []driver.InstalledPackage
	failures := map[string]error{}
	for _, source := range sources {
		ctx, cancel := e.flags.sourceContext()
		sourcePackages, err := enumerateWingetSourceWithRetry(ctx, e.flags.winget(ctx), source)
		if err == nil && len(sourcePackages) == 0 {
			if !e.structuredEvents {
				fmt.Fprintf(os.Stderr, "Warning: the winget source %s returned 0 packages, retrying after %v...\n", source, snapshotRetryDelay)
			}
			time.Sleep(snapshotRetryDelay)
			if again, errAgain := enumerateWingetSourceWithRetry(ctx, e.flags.winget(ctx), source); errAgain == nil || len(again) > 0 {
				sourcePackages, err = again, errAgain
			}
		}
		end, _ := ctx.Deadline()
		left := time.Until(end)
		cancel()
		ctx, cancel = e.flags.detailsContext()
		addDetails(ctx, e.flags.winget(ctx), source, sourcePackages)
		cancel()
		ctx, cancel = context.WithTimeout(context.Background(), left) // the details have the names too, so this seldom asks
		if addNames(ctx, e.flags.winget(ctx), source, sourcePackages) && source == packagesource.MSStore && e.flags.storeNamesAsked != nil {
			*e.flags.storeNamesAsked = true
		}
		cancel()
		if source == packagesource.MSStore && err == nil && len(sourcePackages) == 0 && len(packages) > 0 && failures[packagesource.Winget] == nil {
			// Winget can list packages now, so this computer has no app from the Store.
			e.flags.answered(source, snapshot.ErrNoSource)
		} else {
			e.flags.listed(source, len(sourcePackages), err)
		}
		if err != nil {
			failures[source] = err
		}
		for i := range sourcePackages {
			sourcePackages[i].Source = packagesource.ResolveWinget(sourcePackages[i].Ref, source)
		}
		packages = append(packages, sourcePackages...)
	}
	if len(packages) == 0 && len(failures) == len(sources) {
		return nil, nil, fmt.Errorf("all selected winget sources failed: %w", failures[sources[0]])
	}
	var warnings []CommandWarning
	if len(packages) > 0 {
		if err := failures[packagesource.MSStore]; err != nil && !notInstalled(err) {
			warnings = append(warnings, CommandWarning{Code: "store_source_unavailable", Message: "Microsoft Store source is unavailable: " + err.Error(), Driver: "winget", Source: packagesource.MSStore})
		}
		if err := failures[packagesource.Winget]; err != nil { // every Winget has it, so its absence is no silence
			warnings = append(warnings, CommandWarning{Code: "winget_source_unavailable", Message: "WinGet community source is unavailable: " + err.Error(), Driver: "winget", Source: packagesource.Winget})
		}
	}
	return dedupeWingetSourcePackages(packages), warnings, nil
}

func dedupeWingetSourcePackages(packages []driver.InstalledPackage) []driver.InstalledPackage {
	byRef := map[string]driver.InstalledPackage{}
	order := []string{}
	for _, pkg := range packages {
		key := strings.ToLower(strings.TrimSpace(pkg.Ref))
		if key == "" {
			continue
		}
		current, exists := byRef[key]
		if !exists {
			byRef[key] = pkg
			order = append(order, key)
			continue
		}
		want := packagesource.Winget
		if packagesource.IsStoreID(pkg.Ref) {
			want = packagesource.MSStore
		}
		if pkg.Source == want && current.Source != want {
			byRef[key] = pkg
		}
	}
	sort.Strings(order)
	result := make([]driver.InstalledPackage, 0, len(order))
	for _, key := range order {
		result = append(result, byRef[key])
	}
	return result
}
