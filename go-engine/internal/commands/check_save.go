// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/safepath"
)

func init() { bundle.CheckSave = checkSave }

// checkSave prepares the restore inputs of a finished save with the code of restore and apply, for the
// system of the save. That code reads the manifest and the folders alone, so nothing else is unpacked.
func checkSave(save string) error {
	if currentValidationMode != nil {
		return nil // a validation run restores its save next, and writes only inside its own folder
	}
	place, err := bundle.UnpackFolder()
	if err != nil {
		return err
	}
	folder, err := os.MkdirTemp(place, safepath.Mine(bundle.StagingPrefix))
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	system, err := unpackFolders(save, folder)
	if err != nil {
		return err
	}
	inside := folder + string(filepath.Separator) // no person knows this folder
	plain := strings.NewReplacer(inside, "", strings.ReplaceAll(inside, `\`, `\\`), "")
	file := filepath.Join(folder, manifest.BundleManifestEntry)
	mf, err := manifest.LoadExtractedCapture(file, system)
	if err != nil {
		return &bundle.SaveRefusedError{Reason: plain.Replace(err.Error())}
	}
	_, refused := buildConfigRestoreInputs(configRestoreBuildRequest{Manifest: mf, ManifestPath: file})
	if refused == nil {
		return nil
	}
	if detail, ok := refused.Detail.(configRestoreInputErrorDetail); ok {
		return &bundle.SaveRefusedError{Reason: fmt.Sprintf("%s %q: %s", detail.Field, detail.Value, plain.Replace(detail.Reason))}
	}
	return &bundle.SaveRefusedError{Reason: refused.Message}
}

// unpackFolders makes the folders of save in folder, with the manifest, and gives the system of the save.
func unpackFolders(save, folder string) (system string, err error) {
	archive, err := zip.OpenReader(save)
	if err != nil {
		return "", err
	}
	defer archive.Close()
	made := map[string]bool{}
	for _, entry := range archive.File {
		name, err := manifest.BundleEntryPath(entry.Name)
		if err != nil {
			return "", &bundle.SaveRefusedError{Reason: err.Error()}
		}
		if !filepath.IsLocal(name) {
			return "", &bundle.SaveRefusedError{Reason: fmt.Sprintf("the entry %q is outside the save", entry.Name)}
		}
		place := filepath.Join(folder, name)
		if !entry.FileInfo().IsDir() {
			place = filepath.Dir(place)
		}
		if !made[place] {
			if err := os.MkdirAll(place, 0o700); err != nil {
				return "", err
			}
			made[place] = true
		}
		if name != manifest.BundleManifestEntry && name != "metadata.json" {
			continue
		}
		in, err := entry.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(in)
		_ = in.Close()
		if err != nil {
			return "", err
		}
		if name == manifest.BundleManifestEntry {
			err = os.WriteFile(filepath.Join(folder, name), data, 0o600)
		} else {
			var metadata struct{ OS string }
			err = json.Unmarshal(data, &metadata)
			system = metadata.OS
		}
		if err != nil {
			return "", err
		}
	}
	return system, nil
}
