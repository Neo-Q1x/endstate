// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/registryfile"
)

// A former target can be wider than what its module reads today. So each place of shippedCredentialRows
// that lies in one goes through an update here. The rows name their sources, so this finds what a module
// forgot to declare, which no check by the declarations of the module itself can.
func TestAnUpdateTakesNoShippedCredentialOutOfAFormerPlace(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := modules.GetCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	list, err := modules.ReadFormerTargets(filepath.Join(repo, "catalog", modules.FormerTargetsFile))
	if err != nil {
		t.Fatal(err)
	}
	files, values := 0, 0
	for _, goos := range []string{modules.PlatformWindows, modules.PlatformLinux} {
		today := modules.FilterCatalogForPlatform(catalog, goos)
		for _, row := range shippedCredentialRows {
			owner := "apps." + row.module
			for id, targets := range list.Modules {
				isOf := func(target modules.FormerTarget) bool {
					return slices.Contains(target.On, goos) && (target.Now == owner || target.Now == "" && id == owner)
				}
				if !slices.ContainsFunc(targets, isOf) {
					continue
				}
				dir := t.TempDir()
				save := manifest.Manifest{Version: 1, Name: "x", Apps: []manifest.App{}, ConfigModules: []string{id}}
				paths := row.credentialPaths()
				var markers []string
				for i, target := range targets {
					if !isOf(target) {
						continue
					}
					source := path.Join("configs", legacyModuleDirName(id), fmt.Sprint(i), "settings")
					entry := manifest.RestoreEntry{Type: target.Type, Source: "./" + source, Target: target.Target, FromModule: id}
					brings := false
					switch target.Type {
					case "delete-glob":
						continue
					case "registry-set":
						for n, value := range row.credentialRegistryValues() {
							if registryfile.SameKey(value.key, target.Key) && registryfile.SameValueName(value.name, target.ValueName) {
								marker := valueMarkers(inventedCredential, row.credentialRegistryValues())[n]
								entry.Source, entry.Key, entry.ValueName, entry.ValueType, entry.Data = "", target.Key, target.ValueName, "REG_SZ", marker
								markers, brings = append(markers, marker), true
								values++
							}
						}
					case "registry-import":
						content, found := inventedRegistryExport(target.Target, row)
						if !found {
							continue
						}
						for n, value := range row.credentialRegistryValues() {
							if keyHolds(target.Target, value.key) {
								markers, brings = append(markers, valueMarkers(inventedCredential, row.credentialRegistryValues())[n]), true
								values++
							}
						}
						writeCaptureFile(t, filepath.Join(dir, "save", filepath.FromSlash(source)), content)
					default:
						for n, file := range paths {
							inside, ok := rest(placeOf(target.Target), placeOf(file))
							if !ok {
								continue
							}
							marker := fileMarkers(inventedCredential, paths)[n]
							writeCaptureFile(t, filepath.Join(dir, "save", filepath.FromSlash(source), filepath.FromSlash(inside)), []byte(marker))
							markers, brings = append(markers, marker), true
							files++
						}
					}
					if brings {
						save.Restore = append(save.Restore, entry)
					}
				}
				if len(markers) == 0 {
					continue
				}
				data, err := json.Marshal(save)
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(dir, "save", "save.jsonc")
				writeCaptureFile(t, file, data)
				reader := flatModule(t, dir, id, "elsewhere", "now")
				for name, read := range map[string][]*modules.Module{"nothing is read": nil, "its module is read": {reader}} {
					request := testCaptureBundleRequest(t, dir, read, nil)
					request.OS = goos
					request.Keep = &KeptSettings{Save: file, Catalog: today, LeaveOut: true}
					result, err := CreateCaptureBundle(request)
					if err != nil {
						t.Fatalf("%s from %s on %s, %s: %v", row.module, id, goos, name, err)
					}
					if today[id] == nil && slices.ContainsFunc(result.Earlier, func(e EarlierSettings) bool { return e.ModuleID == id && e.Unchecked && e.Stays }) {
						continue // this system has no such module, and a warning says that nobody looked for logins
					}
					for saved, content := range readBundleFiles(t, request.OutputPath) {
						for _, marker := range markers {
							if containsText(content, marker) {
								t.Errorf("%s from %s on %s, %s: %s holds %q", row.module, id, goos, name, saved, marker)
							}
						}
					}
				}
			}
		}
	}
	if files < 300 || values < 30 {
		t.Errorf("looked at %d files and %d values", files, values)
	}
}
