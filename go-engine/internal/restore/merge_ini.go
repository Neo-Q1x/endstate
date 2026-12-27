// Copyright 2025 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"bytes"
	"fmt"
	"os"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
)

// RestoreMergeIni implements the merge-ini restore strategy: MergeINI of the
// saved file into the file of this computer.
func RestoreMergeIni(entry RestoreAction, source, target string, opts RestoreOptions) (*RestoreResult, error) {
	result := &RestoreResult{
		Source: source,
		Target: target,
	}
	boundary := targetBoundary(opts)

	// Check source exists.
	if _, err := boundary.stat("source-stat", source); os.IsNotExist(err) {
		result.Status = "failed"
		result.Error = requiredSourceMissingMessage
		return result, nil
	}

	// Read source INI.
	sourceData, err := boundary.readSettings("source-read", source, configdoc.SavedLines)
	if err != nil {
		result.Status = "failed"
		result.Error = sourceFailure("cannot read source", err)
		return result, nil
	}
	// Read target INI.
	var targetData []byte
	_, statErr := boundary.stat("target-snapshot-stat", target)
	exists := statErr == nil
	if exists {
		var readErr error
		targetData, readErr = boundary.readSettings("target-snapshot-read", target, configdoc.OwnLines)
		if readErr != nil {
			result.Status = "failed"
			result.Error = readFailure("cannot read target", readErr, target)
			return result, nil
		}
	} else if opts.ValidationContext != nil && !os.IsNotExist(statErr) {
		result.Status = "failed"
		result.Error = fmt.Sprintf("cannot inspect target: %v", statErr)
		return result, nil
	}

	merged, err := MergeINI(targetData, exists, sourceData)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, nil
	}
	if exists && bytes.Equal(merged, targetData) {
		result.Status = "skipped_up_to_date"
		return result, nil
	}

	// Dry-run.
	if opts.DryRun {
		result.Status = "restored"
		return result, nil
	}
	finished, ok := beginFileWrite(entry, target, result, opts)
	if !ok {
		return result, nil
	}

	if err := boundary.atomicWrite("target-atomic-write", target, merged, boundary.mergeMode(target)); err != nil {
		result.Status = "failed"
		result.Error = writeFailure("write failed", err, target)
		return result, nil
	}
	finished()

	result.Status = "restored"
	return result, nil
}
