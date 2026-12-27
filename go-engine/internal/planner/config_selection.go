// Copyright 2025 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package planner

import "sort"

// ResolveSources deterministically selects at most one viable target for each
// captured config set, and one saved version for each target. Explicit mappings are
// assumed to be syntactically validated by the command layer; this method validates
// them against the final detected target snapshot.
func (r *CompatibilityResolver) ResolveSources(
	sources []SourceCapture,
	targetsByModule map[string][]TargetInstance,
	explicitMappings map[string]string,
) ConfigPlan {
	orderedSources := append([]SourceCapture(nil), sources...)
	sort.Slice(orderedSources, func(left, right int) bool {
		return sourceCaptureLess(orderedSources[left], orderedSources[right])
	})

	type configSet struct{ moduleID, setID string }
	versions := map[configSet][]int{}
	for index, source := range orderedSources {
		key := configSet{source.ModuleID, source.ConfigSetID}
		versions[key] = append(versions[key], index)
	}
	plan := ConfigPlan{Sets: make([]PlanSet, len(orderedSources))}
	for key, indices := range versions {
		saved := make([]SourceCapture, len(indices))
		for position, index := range indices {
			saved[position] = orderedSources[index]
		}
		targets := sortedTargetInstances(targetsByModule[key.moduleID])
		for position, selected := range r.resolveSavedVersions(saved, targets, explicitMappings) {
			if current, ok := r.modules[key.moduleID]; ok {
				selected.Resolution.TargetPlatform = current.platform
			}
			plan.Sets[indices[position]] = selected
		}
	}
	resolvePlanCollisions(&plan)
	resolutions := make([]ConfigResolution, len(plan.Sets))
	for index := range plan.Sets {
		plan.Sets[index].Resolution = ProjectConfigResolution(plan.Sets[index])
		resolutions[index] = plan.Sets[index].Resolution
	}
	plan.Summary = SummarizeConfigResolutions(resolutions)
	return plan
}

// resolveSourceTargets is the result of a saved version that takes part in no choice: it is
// damaged, a person mapped it, or no target can take it.
func (r *CompatibilityResolver) resolveSourceTargets(
	source SourceCapture,
	candidates []PlanSet,
	resolvedTargets []TargetInstance,
	explicitMappings map[string]string,
) PlanSet {
	if source.PayloadIntegrityFailed {
		return unresolvedSourcePlan(source, resolvedTargets, ResolutionUnknown, ReasonPayloadIntegrityFailed, StatusFailed)
	}
	if r.platformMismatch(source) && !r.hasPlatformMapping(source) {
		return unresolvedSourcePlan(source, resolvedTargets, ResolutionIncompatible, ReasonPlatformMappingMissing, StatusSkipped)
	}
	if mappedTargetID, mapped := explicitMappings[source.CaptureID]; mapped {
		for targetIndex, target := range resolvedTargets {
			if target.ID != mappedTargetID {
				continue
			}
			candidate := candidates[targetIndex]
			candidate.TargetInstances = resolvedTargets
			if isViableCompatibility(candidate.Resolution) {
				return candidate
			}
			if isTargetCompatibilityReason(candidate.Resolution.Reason) {
				candidate.Resolution.Reason = reasonPointerValue(ReasonMappedTargetIncompatible)
				candidate.Resolution.Status = StatusSkipped
			}
			return candidate
		}
		plan := unresolvedSourcePlan(source, resolvedTargets, ResolutionUnknown, ReasonMappedTargetNotDetected, StatusSkipped)
		plan.Resolution.TargetInstanceID = mappedTargetID
		return plan
	}

	if len(resolvedTargets) == 0 {
		return unresolvedSourcePlan(source, resolvedTargets, ResolutionUnknown, ReasonTargetNotDetected, StatusSkipped)
	}

	// No target can take the version, so there is nothing to choose. The reason is that of
	// the target that matters most.
	nearest := foldersInOrder(resolvedTargets)[0]
	plan := candidates[nearest]
	plan.TargetInstances = resolvedTargets
	clearSelectedTarget(&plan)
	if version := source.Instance.RawVersion; version != "" && isVersionFolder(resolvedTargets[nearest]) && isTargetCompatibilityReason(plan.Resolution.Reason) {
		plan.ExecutionRemediation = "No folder on this computer can take these settings. If you can, install version " + version + " of the app, start it once and close it. Then restore again."
	}
	return plan
}

func unresolvedSourcePlan(
	source SourceCapture,
	targets []TargetInstance,
	resolution Resolution,
	reason ResolutionReason,
	status TerminalStatus,
) PlanSet {
	return PlanSet{
		Source:          source,
		TargetInstances: append([]TargetInstance(nil), targets...),
		Resolution: ConfigResolution{
			CaptureID:                   source.CaptureID,
			ModuleID:                    source.ModuleID,
			ConfigSetID:                 source.ConfigSetID,
			SourceInstanceID:            source.Instance.ID,
			SourceGeneration:            source.Generation,
			SourceGenerationFingerprint: source.GenerationFingerprint,
			Resolution:                  resolution,
			Reason:                      reasonPointerValue(reason),
			MigrationPath:               []string{},
			CaptureModuleRevision:       source.ModuleRevision,
			ResolvedTargets:             []string{},
			Status:                      status,
		},
	}
}

func clearSelectedTarget(plan *PlanSet) {
	plan.Resolution.TargetInstanceID = ""
	plan.Resolution.TargetGeneration = ""
	plan.Resolution.MigrationPath = []string{}
	plan.Resolution.ResolvedTargets = []string{}
	plan.TargetGenerationDef = nil
	plan.MigrationEdges = nil
	plan.Mapping = nil
	plan.TargetSecrets = nil
	plan.Resolution.MappingID = ""
	plan.Resolution.TargetConfigSetID = ""
}

func isViableCompatibility(resolution ConfigResolution) bool {
	return resolution.Reason == nil &&
		(resolution.Resolution == ResolutionDirect || resolution.Resolution == ResolutionMigrate)
}

func isTargetCompatibilityReason(reason *ResolutionReason) bool {
	if reason == nil {
		return false
	}
	switch *reason {
	case ReasonUnknownGeneration, ReasonAmbiguousGeneration,
		ReasonDowngradeUnsupported, ReasonMigrationPathMissing:
		return true
	default:
		return false
	}
}

func exactVersionMatch(source SourceInstance, target TargetInstance) bool {
	rawExact := source.RawVersion != "" && target.RawVersion != "" && source.RawVersion == target.RawVersion
	normalizedExact := source.NormalizedVersion != "" && target.NormalizedVersion != "" &&
		source.NormalizedVersion == target.NormalizedVersion
	return rawExact || normalizedExact
}

func sortedTargetInstances(targets []TargetInstance) []TargetInstance {
	ordered := append([]TargetInstance(nil), targets...)
	sort.Slice(ordered, func(left, right int) bool {
		leftTarget := ordered[left]
		rightTarget := ordered[right]
		if leftTarget.ID != rightTarget.ID {
			return leftTarget.ID < rightTarget.ID
		}
		if leftTarget.DetectorID != rightTarget.DetectorID {
			return leftTarget.DetectorID < rightTarget.DetectorID
		}
		if leftTarget.RawVersion != rightTarget.RawVersion {
			return leftTarget.RawVersion < rightTarget.RawVersion
		}
		if leftTarget.NormalizedVersion != rightTarget.NormalizedVersion {
			return leftTarget.NormalizedVersion < rightTarget.NormalizedVersion
		}
		return leftTarget.Root < rightTarget.Root
	})
	return ordered
}

func sourceCaptureLess(left, right SourceCapture) bool {
	if left.CaptureID != right.CaptureID {
		return left.CaptureID < right.CaptureID
	}
	if left.ModuleID != right.ModuleID {
		return left.ModuleID < right.ModuleID
	}
	if left.ConfigSetID != right.ConfigSetID {
		return left.ConfigSetID < right.ConfigSetID
	}
	return left.Instance.ID < right.Instance.ID
}
