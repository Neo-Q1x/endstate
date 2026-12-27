// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"slices"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
)

// Refuses reports whether a restore writes nothing for an entry that has a file, because the file is
// missing, is too large or cannot be read, or because of the settings file on the computer. It asks a
// preview. Nobody knows about a place on a network that a preview leaves alone.
func Refuses(action RestoreAction, opts RestoreOptions) bool {
	switch action.Type {
	case "delete-glob", "registry-set":
		return false
	case "registry-import":
		if leaves, err := previewLeavesSource(action.Source, sourceDirs(opts), opts); leaves || err != nil {
			return false
		}
		source, err := resolveRestoreSource(action.Source, opts)
		if err != nil {
			return true
		}
		_, _, err = readRegistryImport(source, action.Target, action.LeaveOut)
		return err != nil
	}
	opts.DryRun = true
	results, err := RunRestore([]RestoreAction{action}, opts, nil)
	return err == nil && !slices.ContainsFunc(results, func(result RestoreResult) bool {
		return result.Status != "failed" && result.Status != "skipped_missing_source"
	})
}

// readSettings reads a file of an entry that changes a part of a settings file.
func (boundary legacyValidationBoundary) readSettings(operation, path string, limit configdoc.Limit) ([]byte, error) {
	content, err := boundary.readFile(operation, path, limit.Bytes)
	if err != nil {
		return nil, err
	}
	return content, limit.Check(path, content)
}

// sourceFailure is the error of an entry that could not read its file of the save.
func sourceFailure(doing string, err error) string {
	if text := configdoc.TooLargeText(err); text != "" {
		return text
	}
	return doing + ": " + err.Error()
}
