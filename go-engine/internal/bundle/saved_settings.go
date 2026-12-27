// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// SavedSettings is what the new save has of a module that this run read.
type SavedSettings struct {
	Entries int             // its restore entries
	Files   map[string]bool // the dest of each capture file of the module that is there
}

// settingsInSave looks in stagingRoot, which is the new save, for what the modules of legacy and the config
// sets of plans declare. restores are the entries of the new save.
func settingsInSave(stagingRoot string, legacy *legacyCaptureCollection, plans []ConfigSetCapturePlan, restores []manifest.RestoreEntry) map[string]SavedSettings {
	all := map[string]SavedSettings{}
	add := func(id string, entries int, files []modules.CaptureFile, nameOf func(dest string) string) {
		saved, there := all[id]
		if !there {
			saved.Files = map[string]bool{}
		}
		saved.Entries += entries
		for _, file := range files {
			if holdsFile(stagingRoot, nameOf(file.Dest)) {
				saved.Files[filepath.ToSlash(file.Dest)] = true
			}
		}
		all[id] = saved
	}
	for _, stage := range legacy.stages {
		entries := 0
		for _, entry := range restores {
			if entry.FromModule == stage.mod.ID && (entry.Source == "" || isRelative(entry.Source) && holdsFile(stagingRoot, entry.Source)) {
				entries++
			}
		}
		var files []modules.CaptureFile
		if stage.mod.Capture != nil {
			files = stage.mod.Capture.Files
		}
		add(stage.mod.ID, entries, files, func(dest string) string {
			return rewriteSourcePath("./payload/"+PortableSource(dest), stage.layoutID)
		})
	}
	for _, plan := range plans {
		if plan.Module == nil || plan.Set == nil || plan.Generation == nil {
			continue
		}
		root := ConfigPayloadRoot(plan.Module.ID, CaptureID(plan.Module.ID, plan.Set.ID, plan.Instance.ID))
		nameOf := func(source string) string {
			expanded, err := modules.ExpandInstanceTemplate(source, plan.Instance)
			if err != nil {
				return ""
			}
			return path.Join(root, strings.TrimPrefix(PortableSource(expanded), "payload/"))
		}
		entries := 0
		for _, restore := range plan.Generation.Restore {
			if restore.Source == "" || holdsFile(stagingRoot, nameOf(restore.Source)) {
				entries++
			}
		}
		var files []modules.CaptureFile
		if plan.Generation.Capture != nil {
			files = plan.Generation.Capture.Files
		}
		add(plan.Module.ID, entries, files, nameOf)
	}
	return all
}

// holdsFile says that the save has the file name, or a file in the folder name.
func holdsFile(stagingRoot, name string) bool {
	if name == "" {
		return false
	}
	at, err := savedPath(stagingRoot, PortableSource(name))
	if err != nil {
		return false
	}
	found := errors.New("found")
	return errors.Is(filepath.WalkDir(at, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			return found
		}
		return nil
	}), found)
}
