// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
)

// WarningBeforeFirstStart says that the setup's own part writes into a profile of LibreOffice
// whose first start can replace the files.
const WarningBeforeFirstStart = "restored_before_first_start"

// waitForLibreOffice leaves out the whole files of LibreOffice until its settings file has the
// sign of a first start, because that start writes presets over some of them. An entry of the
// module that brings exactly this file with the sign, as in an older save, needs no start:
// LibreOffice reads the sign there. The setup's own part does not wait, and gets a warning.
func waitForLibreOffice(inputs *configRestoreInputs, opts restore.RestoreOptions) []CommandWarning {
	for index := range inputs.legacyLanes {
		lane := &inputs.legacyLanes[index]
		if !lane.selected {
			continue
		}
		var asked []string
		for _, entry := range lane.restoreEntries {
			file, found := modules.LibreOfficeOptions(hostOSFn(), entry.Target)
			if !found || slices.Contains(asked, file) {
				continue
			}
			asked = append(asked, file)
			waits, err := beforeFirstStart(file, lane.restoreEntries, opts)
			if !waits {
				continue
			}
			lane.selected, lane.reason = false, planner.ReasonFirstStartNeeded
			lane.cause = "The first start of LibreOffice would replace some of these settings, and Endstate found no sign of that start."
			lane.remedy = planner.FirstStartRemedy(lane.moduleID)
			if err != nil {
				lane.cause = "Endstate cannot read the settings file of LibreOffice, so it does not know whether LibreOffice was started. Its first start would replace some of these settings."
				lane.remedy = strings.TrimSuffix(anewText("Start", "LibreOffice", "", "LibreOffice", "restore its settings alone: "+planner.RestoreAlone(lane.moduleID)), ".")
			}
			break
		}
	}

	written := slices.Clone(inputs.ordinaryRestores)
	for _, lane := range inputs.legacyLanes {
		if lane.selected {
			written = append(written, lane.restoreEntries...)
		}
	}
	waits, early := map[string]bool{}, []string{}
	for _, entry := range inputs.ordinaryRestores {
		file, found := modules.LibreOfficeOptions(hostOSFn(), entry.Target)
		if !found || entry.Type == "delete-glob" {
			continue
		}
		if _, asked := waits[file]; !asked {
			waits[file], _ = beforeFirstStart(file, written, opts)
		}
		if waits[file] && !slices.Contains(early, entry.Target) {
			early = append(early, entry.Target)
		}
	}
	if len(early) == 0 {
		return nil
	}
	places := strings.Join(early[:min(len(early), 3)], ", ")
	if more := len(early) - 3; more > 0 {
		places += fmt.Sprintf(" and %d more", more)
	}
	return []CommandWarning{{
		Code: WarningBeforeFirstStart,
		Message: "Endstate found no sign that LibreOffice was started on this computer. Its first start can replace what this setup writes into its profile: " +
			places + ". Start LibreOffice once and close it. Then restore again.",
		TerminalHint: "This command restores every entry that belongs to no app: " + planner.RestoreAlone(manifestEntriesWord),
	}}
}

// beforeFirstStart reports whether the settings file has no sign of a first start and written
// does not bring it. The error says that the file cannot be read, so nobody knows. A preview
// does not look on a network share, and its rows say so.
func beforeFirstStart(file string, written []manifest.RestoreEntry, opts restore.RestoreOptions) (bool, error) {
	started, err := startedLibreOffice(restore.ReadTarget(file, opts))
	if started || errors.Is(err, restore.ErrOnNetworkShare) || bringsStart(written, file, opts) {
		return false, nil
	}
	return true, err
}

// startedLibreOffice reports whether the settings file has the sign. A missing file has none.
func startedLibreOffice(data []byte, err error) (bool, error) {
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return modules.LibreOfficeStarted(data)
}

// bringsStart reports whether one of the entries restores exactly the settings file, with the sign.
func bringsStart(entries []manifest.RestoreEntry, file string, opts restore.RestoreOptions) bool {
	return slices.ContainsFunc(convertToActions(entries), func(action restore.RestoreAction) bool {
		if !modules.SameTargetText(hostOSFn(), modules.RestoreDef{Target: action.Target}, modules.RestoreDef{Target: file}) {
			return false
		}
		started, err := startedLibreOffice(restore.ReadLocalSource(action, opts))
		return started && err == nil
	})
}
