// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// savedVersion is one captured version of a config set while the targets of its module
// are given out.
type savedVersion struct {
	source SourceCapture
	// plans has the result for each target. fits says which targets can take the version.
	// A damaged version has its place in the order, so it fits like an intact one.
	plans  []PlanSet
	fits   []bool
	mapped bool
	// wants lists the targets that it comes first for. Exactly one is its target.
	wants []int
}

func (v savedVersion) placed() bool { return len(v.wants) == 1 }

func (v savedVersion) notNewerThan(other savedVersion) bool {
	return compareVersions(v.source.Instance.NormalizedVersion, other.source.Instance.NormalizedVersion) <= 0
}

func (v savedVersion) shown() string { return shownVersion(v.source.Instance.RawVersion) }

// option is the finished choice of the target for this version.
func (v savedVersion) option(target TargetInstance) string {
	return "--restore-target " + v.choice(target).RestoreTarget
}

func (v savedVersion) choice(target TargetInstance) VersionFolder {
	return VersionFolder{TargetInstanceID: target.ID, Version: target.RawVersion, RestoreTarget: v.source.CaptureID + "=" + target.ID}
}

// resolveSavedVersions gives the targets of a module to the saved versions of one config
// set: first the mappings of the person, then each target to the version that it has
// itself, then what is left to the newest of all saved versions that it can take. The
// newest does not hand a target on when it has another one already.
//
// So settings go by themselves only into the folder of the same version, or into that of
// the installed version, or, when the installed version is not known, into the newest one
// if no other free folder could take them, else the person chooses.
// An installed version without a folder needs its first start.
//
// A person who opens the app finds the settings, or a row says why its folder got nothing
// and how to fill it.
func (r *CompatibilityResolver) resolveSavedVersions(sources []SourceCapture, targets []TargetInstance, mappings map[string]string) []PlanSet {
	versions := make([]savedVersion, len(sources))
	resolved := append([]TargetInstance(nil), targets...)
	taken := make([]bool, len(targets))
	// hasOwn says that a version has a target of its own, or that a person chose for it.
	hasOwn := make([]bool, len(sources))
	for i, source := range sources {
		v := &versions[i]
		v.source = source
		v.plans, v.fits = make([]PlanSet, len(targets)), make([]bool, len(targets))
		intact := source
		intact.PayloadIntegrityFailed = false
		for t, target := range targets {
			v.plans[t] = r.ResolveCandidate(source, target)
			possible := r.ResolveCandidate(intact, target)
			if found := possible.TargetInstances[0]; found.ModuleRevision != "" {
				resolved[t] = found
			}
			v.fits[t] = isViableCompatibility(possible.Resolution)
		}
		mapping, mapped := mappings[source.CaptureID]
		v.mapped, hasOwn[i] = mapped, mapped
		for t := range targets {
			if mapped && targets[t].ID == mapping {
				v.wants, taken[t] = []int{t}, true
			}
		}
	}

	// The very folder that was saved comes before another one of the same version.
	for _, own := range []func(SourceInstance, TargetInstance) bool{sameInstance, sameVersionAndDetector} {
		for i := range versions {
			for t := range targets {
				if v := &versions[i]; !hasOwn[i] && !taken[t] && v.fits[t] && own(v.source.Instance, targets[t]) {
					v.wants = append(v.wants, t)
				}
			}
		}
		for i, v := range versions {
			hasOwn[i] = hasOwn[i] || len(v.wants) > 0
			for _, t := range v.wants {
				taken[t] = true
			}
		}
	}
	installed := slices.ContainsFunc(targets, func(target TargetInstance) bool { return target.Installed })
	for t := range targets {
		if taken[t] || installed && !targets[t].Installed {
			continue
		}
		newest := newestSavedVersions(versions, t, targets[t].DetectorID, false)
		if slices.ContainsFunc(newest, func(i int) bool { return hasOwn[i] }) {
			continue
		}
		for _, i := range newest {
			if !isVersionFolder(targets[t]) || targets[t].InstalledWithoutFolder == "" || exactVersionMatch(versions[i].source.Instance, targets[t]) {
				versions[i].wants = append(versions[i].wants, t)
			}
		}
	}
	for i := range versions {
		v := &versions[i]
		// An older folder of another version is part of a question about the newest one, and no
		// answer without it.
		if !hasOwn[i] && !installed && !slices.ContainsFunc(v.wants, func(t int) bool {
			return !isOlderFolder(targets, t) || exactVersionMatch(v.source.Instance, targets[t])
		}) {
			v.wants = nil
		}
		if !v.mapped && len(v.wants) > 1 {
			v.wants = decideTarget(v.source.Instance, v.wants, targets)
		}
	}

	sets := make([]PlanSet, len(versions))
	for i, v := range versions {
		switch {
		case v.source.PayloadIntegrityFailed, r.platformMismatch(v.source) && !r.hasPlatformMapping(v.source), v.mapped, len(targets) == 0:
			sets[i] = r.resolveSourceTargets(v.source, v.plans, resolved, mappings)
			if v.placed() && isViableCompatibility(sets[i].Resolution) {
				sayOtherVersion(&sets[i], resolved[v.wants[0]])
			}
		case v.placed():
			sets[i] = v.plans[v.wants[0]]
			sets[i].TargetInstances = resolved
			sayOtherVersion(&sets[i], resolved[v.wants[0]])
		case !slices.Contains(v.fits, true):
			sets[i] = r.resolveSourceTargets(v.source, v.plans, resolved, mappings)
			sets[i].Resolution.Superseded = slices.ContainsFunc(versions, func(other savedVersion) bool { return other.placed() && v.notNewerThan(other) })
		default:
			sets[i] = notChosenVersion(versions, i, resolved)
			if awaitsFirstStart(versions, i, targets) {
				sayFirstStart(&sets[i], v, targets[0].InstalledWithoutFolder)
			}
		}
	}
	sayOneOfTwo(versions, sets, resolved)
	sayEmptyFolders(versions, sets, resolved)
	sayMissingFolder(versions, sets, resolved, hasOwn)
	sayVersionFacts(versions, sets, resolved)
	return sets
}

func sameVersionAndDetector(source SourceInstance, target TargetInstance) bool {
	return source.DetectorID == target.DetectorID && exactVersionMatch(source, target)
}

func sameInstance(source SourceInstance, target TargetInstance) bool {
	return source.ID != "" && source.ID == target.ID && sameVersionAndDetector(source, target)
}

// newestSavedVersions gives the newest saved versions that a target can take, of all or of
// the intact ones. Of those with one number the one that the detector of the target found
// comes first.
func newestSavedVersions(versions []savedVersion, target int, detectorID string, intact bool) []int {
	var newest []int
	rank := func(i int) (string, bool) {
		instance := versions[i].source.Instance
		return instance.NormalizedVersion, instance.DetectorID == detectorID
	}
	for i := range versions {
		if !versions[i].fits[target] || intact && versions[i].source.PayloadIntegrityFailed {
			continue
		}
		if len(newest) == 0 {
			newest = []int{i}
			continue
		}
		version, detector := rank(i)
		bestVersion, bestDetector := rank(newest[0])
		order := compareVersions(version, bestVersion)
		if order == 0 && detector != bestDetector {
			order = -1
			if detector {
				order = 1
			}
		}
		switch {
		case order > 0:
			newest = []int{i}
		case order == 0:
			newest = append(newest, i)
		}
	}
	return newest
}

// decideTarget chooses between several targets of one saved version: the only one with
// the same version.
func decideTarget(source SourceInstance, wants []int, targets []TargetInstance) []int {
	var exact []int
	for _, t := range wants {
		if exactVersionMatch(source, targets[t]) {
			exact = append(exact, t)
		}
	}
	if len(exact) == 1 {
		return exact
	}
	return wants
}

// foldersInOrder lists the targets: the installed version first, then the newest.
func foldersInOrder(targets []TargetInstance) []int {
	order := make([]int, len(targets))
	for t := range targets {
		order[t] = t
	}
	slices.SortStableFunc(order, func(left, right int) int {
		if targets[left].Installed != targets[right].Installed {
			if targets[left].Installed {
				return -1
			}
			return 1
		}
		return compareVersions(targets[right].NormalizedVersion, targets[left].NormalizedVersion)
	})
	return order
}

// notChosenVersion is the row of a version that a target could take and that got none.
func notChosenVersion(versions []savedVersion, index int, targets []TargetInstance) PlanSet {
	version := versions[index]
	// The row offers one target: that of the installed app, else the one that went to the
	// newest other version, else the newest one.
	target, chosen := -1, -1
	for _, t := range foldersInOrder(targets) {
		if !version.fits[t] {
			continue
		}
		owner := -1
		for i, other := range versions {
			if i == index || !slices.Contains(other.wants, t) {
				continue
			}
			if !other.placed() {
				return ambiguousVersion(version, targets)
			}
			owner = i
		}
		if len(version.wants) > 1 {
			return ambiguousVersion(version, targets)
		}
		if target < 0 || owner >= 0 && !targets[target].Installed && (chosen < 0 || !versions[owner].notNewerThan(versions[chosen])) {
			target, chosen = t, owner
		}
	}
	folder := targets[target]
	set := unresolvedSourcePlan(version.source, targets, ResolutionUnknown, ReasonOtherVersionChosen, StatusSkipped)
	set.Resolution.TargetInstanceID = folder.ID
	set.Resolution.Superseded = slices.ContainsFunc(versions, func(other savedVersion) bool {
		return other.mapped || other.placed() && version.notNewerThan(other)
	})
	set.CauseDetail = fmt.Sprintf("These settings are from version %s. ", version.shown())
	set.ExecutionRemediation = fmt.Sprintf("To restore version %s into %s instead, repeat the command with %s.", version.shown(), folderName(folder), version.option(folder))
	if chosen < 0 {
		if first := foldersInOrder(targets)[0]; !version.fits[first] {
			set.Resolution.Reason = reasonPointerValue(ReasonOnlyAnotherFolderFits)
			set.CauseDetail += fmt.Sprintf("They do not fit %s. ", folderName(targets[first]))
		}
		set.CauseDetail += fmt.Sprintf("Endstate writes nothing into %s by itself.", folderName(folder))
		return set
	}
	other := versions[chosen]
	if isViableCompatibility(other.plans[other.wants[0]].Resolution) {
		set.CauseDetail += fmt.Sprintf("Endstate restores one saved version to a folder, and it chose version %s.", other.shown())
	} else {
		set.CauseDetail += fmt.Sprintf("Version %s comes first for the folder, but Endstate cannot restore it there. So the folder gets nothing.", other.shown())
	}
	if other.mapped {
		set.ExecutionRemediation = fmt.Sprintf("To restore version %s into %s instead, repeat the command with %s, and without the option for version %s.",
			version.shown(), folderName(folder), version.option(folder), other.shown())
	}
	return set
}

// awaitsFirstStart says that a version without a target waits for the folder of the
// installed version. One waits no more when a version that is not older has a target or a
// choice: nothing would go into the new folder then.
func awaitsFirstStart(versions []savedVersion, index int, targets []TargetInstance) bool {
	version := versions[index]
	return targets[0].InstalledWithoutFolder != "" && len(version.wants) == 0 && !slices.ContainsFunc(versions, func(other savedVersion) bool {
		return (other.mapped || len(other.wants) > 0) && version.notNewerThan(other)
	})
}

// sayFirstStart turns the row of a version that was not chosen into a request to start the
// app. The option for the folder that is there stays, and so does the ID of that folder
// until sayVersionFacts.
func sayFirstStart(set *PlanSet, version savedVersion, installed string) {
	option := " " + set.ExecutionRemediation
	if *set.Resolution.Reason == ReasonAmbiguousTargetInstance {
		option = "" // a question between other folders, and not this one
	}
	set.Resolution.Reason = reasonPointerValue(ReasonFirstStartNeeded)
	set.Resolution.Superseded = false
	set.CauseDetail = fmt.Sprintf("These settings are from version %s. %s Then restore again.", version.shown(), noFolderOf(installed))
	set.ExecutionRemediation = FirstStartRemedy(version.source.ModuleID) + option
}

func noFolderOf(installed string) string {
	return fmt.Sprintf("Endstate found no folder of the installed version %s. Start the app once and close it.", installed)
}

// FirstStartRemedy asks for the first start of an app, with the command that then restores
// its settings alone.
func FirstStartRemedy(moduleID string) string {
	return "Start the application once and close it. Then restore its settings alone: " + RestoreAlone(moduleID)
}

// RestoreAlone is the command that restores the settings of one module.
func RestoreAlone(moduleID string) string {
	return "endstate restore --manifest <setup> --enable-restore --restore-filter " + moduleID
}

// ambiguousVersion offers each target that can take the version, and no other one.
func ambiguousVersion(version savedVersion, targets []TargetInstance) PlanSet {
	fitting, options := []TargetInstance{}, []string{}
	for _, t := range foldersInOrder(targets) {
		if version.fits[t] {
			options = append(options, fmt.Sprintf("%s with %s", shownVersion(targets[t].RawVersion), version.option(targets[t])))
		}
	}
	for t, target := range targets {
		if version.fits[t] {
			fitting = append(fitting, target)
		}
	}
	set := unresolvedSourcePlan(version.source, fitting, ResolutionUnknown, ReasonAmbiguousTargetInstance, StatusSkipped)
	set.ExecutionRemediation = fmt.Sprintf("Choose the version of the app that gets the settings, then retry: %s.", strings.Join(options, ", or "))
	return set
}

// sayOneOfTwo gives two saved versions that no order can tell apart the option for each.
func sayOneOfTwo(versions []savedVersion, sets []PlanSet, targets []TargetInstance) {
	for i, v := range versions {
		for j, other := range versions {
			if i != j && v.placed() && other.placed() && v.wants[0] == other.wants[0] &&
				isViableCompatibility(sets[i].Resolution) && isViableCompatibility(sets[j].Resolution) {
				sets[i].ExecutionRemediation = fmt.Sprintf("Only one can go into the folder. To restore this one, repeat the command with %s, and without another option for this folder.",
					v.option(targets[v.wants[0]]))
			}
		}
	}
}

// sayEmptyFolders names each folder of the installed version, and each one of a newer
// version than the newest that got settings, that gets nothing. What is there can be newer
// than the save, so nothing goes into it unasked. The row of the newest intact version that
// fits has the option.
func sayEmptyFolders(versions []savedVersion, sets []PlanSet, targets []TargetInstance) {
	written, last := make([]bool, len(targets)), -1
	for i, v := range versions {
		if !v.placed() || !isViableCompatibility(sets[i].Resolution) {
			continue
		}
		t := v.wants[0]
		written[t] = true
		if last < 0 || compareVersions(targets[t].NormalizedVersion, targets[versions[last].wants[0]].NormalizedVersion) > 0 {
			last = i
		}
	}
	for _, t := range foldersInOrder(targets) {
		target := targets[t]
		if written[t] || !isVersionFolder(target) || !target.Installed &&
			(last < 0 || compareVersions(target.NormalizedVersion, targets[versions[last].wants[0]].NormalizedVersion) <= 0) {
			continue
		}
		intact := newestSavedVersions(versions, t, target.DetectorID, true)
		if len(intact) == 0 {
			if last < 0 {
				continue
			}
			facts := &sets[last].Resolution.VersionFacts
			facts.UnfilledFolders = append(facts.UnfilledFolders, VersionFolder{TargetInstanceID: target.ID, Version: target.RawVersion})
			if len(newestSavedVersions(versions, t, target.DetectorID, false)) == 0 {
				sayFolder(&sets[last], fmt.Sprintf("These settings do not fit %s, so it gets nothing.", folderName(target)),
					fmt.Sprintf("To have them in %s too, set them there by hand.", folderName(target)))
			}
			continue
		}
		version, set := versions[intact[0]], &sets[intact[0]]
		set.Resolution.UnfilledFolders = append(set.Resolution.UnfilledFolders, version.choice(target))
		if reason := set.Resolution.Reason; reason != nil {
			switch *reason {
			case ReasonAmbiguousTargetInstance:
				continue // the row offers every folder
			case ReasonOtherVersionChosen, ReasonOnlyAnotherFolderFits, ReasonFirstStartNeeded:
				if set.Resolution.TargetInstanceID == target.ID {
					continue // the row offers this folder already
				}
			}
		}
		instead := ""
		if version.mapped {
			instead = " instead of the earlier option for these settings"
		}
		sayFolder(set, fmt.Sprintf("Endstate writes nothing into %s by itself, because it can hold newer settings than this save.", folderName(target)),
			fmt.Sprintf("To write the settings of version %s into %s, run the restore with %s%s.", version.shown(), folderName(target), version.option(target), instead))
	}
}

// sayVersionFacts gives the rows in fields of their own what an app shows about versions and
// folders, so that no client has to read a sentence.
func sayVersionFacts(versions []savedVersion, sets []PlanSet, targets []TargetInstance) {
	saved, takers := []string{}, make([]int, len(targets))
	for i, v := range versions {
		if v.source.Instance.RawVersion != "" {
			saved = append(saved, v.source.Instance.RawVersion)
		}
		if v.placed() && isViableCompatibility(sets[i].Resolution) {
			takers[v.wants[0]]++
		}
	}
	slices.SortStableFunc(saved, func(left, right string) int {
		return compareVersions(modules.NewVersionEvidence(right).Normalized, modules.NewVersionEvidence(left).Normalized)
	})
	for i, v := range versions {
		set := &sets[i]
		if len(saved) > 1 {
			set.Resolution.SavedVersions = slices.Clone(saved)
		}
		if len(targets) > 0 {
			set.Resolution.InstalledVersion = cmp.Or(targets[0].InstalledVersion, targets[0].InstalledWithoutFolder)
			set.Resolution.InstalledWithoutFolder = targets[0].InstalledWithoutFolder != ""
		}
		if reason := set.Resolution.Reason; reason != nil && *reason == ReasonFirstStartNeeded {
			set.Resolution.TargetInstanceID = ""
		}
		if v.source.PayloadIntegrityFailed {
			continue
		}
		// Settings that are newer than their folder come from a person who used a newer app.
		if set.Resolution.FolderVersion != "" && set.Resolution.InstalledVersion == "" && !v.mapped && takers[v.wants[0]] == 1 &&
			compareVersions(targets[v.wants[0]].NormalizedVersion, v.source.Instance.NormalizedVersion) < 0 {
			sayFolder(set, "", "If you use a newer version, start it once and close it. Then restore again.")
		}
		for _, t := range foldersInOrder(targets) {
			// Two versions that want one folder both wait for a choice.
			goesThere := v.placed() && v.wants[0] == t && isViableCompatibility(set.Resolution) && takers[t] == 1
			if v.fits[t] && !goesThere {
				set.Resolution.FolderChoices = append(set.Resolution.FolderChoices, v.choice(targets[t]))
			}
		}
	}
}

// sayMissingFolder asks for the first start of the installed app when none of the folders
// belongs to it and no row asks for it as its reason. The row of the newest intact version
// says it. The next restore finds the folder then, and gives it that version or the option.
func sayMissingFolder(versions []savedVersion, sets []PlanSet, targets []TargetInstance, hasOwn []bool) {
	if len(targets) == 0 || targets[0].InstalledWithoutFolder == "" {
		return
	}
	newest := -1
	for i, v := range versions {
		if reason := sets[i].Resolution.Reason; reason != nil && *reason == ReasonFirstStartNeeded {
			return
		}
		if !v.source.PayloadIntegrityFailed && (newest < 0 || !v.notNewerThan(versions[newest])) {
			newest = i
		}
	}
	if newest < 0 {
		return
	}
	sayFolder(&sets[newest], noFolderOf(targets[0].InstalledWithoutFolder)+" Then restore again.", FirstStartRemedy(versions[newest].source.ModuleID))
	if hasOwn[newest] {
		sets[newest].Resolution.TerminalHint = "After the first start, the answer gives the option for the new folder."
	}
}

func sayFolder(set *PlanSet, message, remediation string) {
	set.Resolution.OtherFolders = strings.TrimSpace(set.Resolution.OtherFolders + " " + message)
	set.Resolution.OtherFoldersRemedy = strings.TrimSpace(set.Resolution.OtherFoldersRemedy + " " + remediation)
}

func isVersionFolder(target TargetInstance) bool {
	return target.Evidence.Type == "path" && target.NormalizedVersion != ""
}

func isOlderFolder(targets []TargetInstance, index int) bool {
	return isVersionFolder(targets[index]) && slices.ContainsFunc(targets, func(other TargetInstance) bool {
		return isVersionFolder(other) && compareVersions(other.NormalizedVersion, targets[index].NormalizedVersion) > 0
	})
}

func folderName(target TargetInstance) string {
	if target.Installed {
		return "the folder of the installed version " + shownVersion(target.RawVersion)
	}
	return "the folder of version " + shownVersion(target.RawVersion)
}

// sayOtherVersion names both versions when settings go into a folder of another version.
func sayOtherVersion(set *PlanSet, target TargetInstance) {
	source := set.Source.Instance
	if source.Evidence.Type != "path" || target.Evidence.Type != "path" || source.RawVersion == "" || target.RawVersion == "" ||
		exactVersionMatch(source, target) {
		return
	}
	set.Resolution.FolderVersion = target.RawVersion
	set.Resolution.OtherVersion = fmt.Sprintf("These settings are from version %s, and the folder on this computer is from %s. The app may ignore a part of them.",
		source.RawVersion, target.RawVersion)
}

func shownVersion(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "unknown"
	}
	return raw
}

// compareVersions orders normalized versions. One without a number comes first.
func compareVersions(left, right string) int {
	if left == "" || right == "" {
		return len(left) - len(right)
	}
	order, err := modules.CompareNumericVersions(left, right)
	if err != nil {
		return 0
	}
	return order
}
