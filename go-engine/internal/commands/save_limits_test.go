// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
	"github.com/Artexis10/endstate/go-engine/internal/configrestore"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/migration"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
	"github.com/Artexis10/endstate/go-engine/internal/restore"
)

// A save over the limits gives the same sentence in each command.
func TestASaveOverTheLimitsIsRefusedInPlainWords(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "manifest.jsonc"), `{"version": 1, "apps": []}`)
	write(t, filepath.Join(folder, "metadata.json"), `{"os": "linux"}`)
	limited := zipFolder(t, folder)
	before := manifest.BundleLimits
	t.Cleanup(func() { manifest.BundleLimits = before })
	refusedInPlainWords(t, func() { manifest.BundleLimits.Entries = 1 }, limited)
	manifest.BundleLimits = before

	// A name that no extraction can use, and lists that need far more memory than their text.
	for name, content := range map[string]string{
		"configs/../../a":                  "",
		strings.Repeat("a/", 10_000) + "a": "",
		"metadata.json":                    `{"a":[` + strings.Repeat("{},", 100_000) + `{}]}`,
	} {
		refusedInPlainWords(t, func() {}, zipEntries(t, [2]string{"manifest.jsonc", `{"version": 1, "apps": []}`}, [2]string{name, content}))
	}
	refusedInPlainWords(t, func() {}, zipEntries(t, [2]string{"manifest.jsonc", `{"version": 1, "apps": [` + strings.Repeat("{},", 100_000) + `{}]}`}))
}

func zipEntries(t *testing.T, entries ...[2]string) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "setup.endstate"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)
	for _, entry := range entries {
		out, err := archive.Create(entry[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write([]byte(entry[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return file.Name()
}

func refusedInPlainWords(t *testing.T, limit func(), path string) {
	t.Helper()
	limit()
	for name, run := range map[string]func() *envelope.Error{
		"plan":    func() *envelope.Error { _, err := RunPlan(PlanFlags{Manifest: path}); return err },
		"verify":  func() *envelope.Error { _, err := RunVerify(VerifyFlags{Manifest: path}); return err },
		"rebuild": func() *envelope.Error { _, err := RunRebuild(RebuildFlags{From: path, DryRun: true}); return err },
	} {
		err := run()
		if err == nil || err.Code != envelope.ErrManifestParseError || err.Message != "Endstate cannot read this save." {
			t.Errorf("%s: %+v", name, err)
		}
	}
}

func TestRebuildSaysThatTheDiskIsFull(t *testing.T) {
	before := extractRebuildBundleFn
	t.Cleanup(func() { extractRebuildBundleFn = before })
	extractRebuildBundleFn = func(string) (string, error) { return "", fmt.Errorf("extract: %w", bundle.ErrNoSpace) }
	path := zipEntries(t, [2]string{"manifest.jsonc", `{"version": 1, "apps": []}`})
	_, err := RunRebuild(RebuildFlags{From: path, DryRun: true})
	if err == nil || err.Code != envelope.ErrInternalError || err.Message != "There is not enough free space to unpack this save." ||
		err.Detail.(map[string]string)["reason"] != "not_enough_space" ||
		err.Remediation != "Free some space on the disk with the folder "+bundle.UnpackPlace()+", then try again." {
		t.Errorf("error = %+v", err)
	}
}

func TestKeepRefusesASaveOverTheLimits(t *testing.T) {
	c := newSavesComputer(t, "windows")
	save := manifest.Manifest{Version: 1, CaptureOS: "windows", Captured: savesDay.Format(time.RFC3339), Apps: []manifest.App{}}
	save.ComputerID, save.ReadSources = c.id, allOfWindows
	text, err := json.Marshal(save)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	write(t, filepath.Join(folder, "manifest.jsonc"), string(text))
	path := zipFolder(t, folder)
	before := manifest.BundleLimits
	t.Cleanup(func() { manifest.BundleLimits = before })
	manifest.BundleLimits.Bytes = 10
	c.refused(SavesFlags{Subcommand: "keep", From: path}, envelope.ErrManifestParseError)
	manifest.BundleLimits = before
	c.keep(path)
}

// A config set that cannot be prepared because of one file names it and says what to do.
func TestASetThatCannotBePreparedNamesTheFile(t *testing.T) {
	file := filepath.Join("folder", "settings.ini")
	_, refused := restore.MergeINI([]byte("[a]\nq=\"open\n"), true, []byte("[a]\nb=1\n"))
	if refused == nil {
		t.Fatal("this merge has to be refused")
	}
	for want, cause := range map[string]error{
		"settings.ini is too large to be set up, so nothing was changed.":                   configdoc.TooLarge(file),
		"settings.ini: The saved settings were not merged. This step left the file on this": &configrestore.Error{Code: configrestore.CodeMaterialization, Target: file, Err: refused},
	} {
		runtime, final := configRestoreExecutionFixture(t, "capture-a")
		restoreExecutionSeams(t, beginLiveConfigRestoreFn,
			func(context.Context, migration.StageRequest) (*migration.StageResult, error) {
				return &migration.StageResult{Root: t.TempDir()}, nil
			},
			func(context.Context, configrestore.Request) (*configrestore.MaterializedSet, error) {
				return nil, fmt.Errorf("materialize: %w", cause)
			},
			executeLiveConfigRestoreSetFn,
		)
		session := &configRestoreExecutionSession{runtime: runtime, coordinator: &staticConfigRestoreCoordinator{preview: final, final: final}}
		result, envErr := session.Execute(context.Background(), configRestoreExecutionOptions{RestoreEnabled: true, DryRun: true, StateDir: t.TempDir()})
		if envErr != nil || len(result.Plan.Sets) != 1 {
			t.Fatalf("result = %+v, %+v", result, envErr)
		}
		set := result.Plan.Sets[0].Resolution
		if set.Status != planner.StatusFailed || !strings.Contains(set.Message, want) {
			t.Errorf("resolution = %+v, want %q", set, want)
		}
	}
}

// The items of a set name the file that another program holds open, or that could not be written.
func TestTheItemsOfASetNameTheFile(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "app")
	err := fmt.Errorf("commit: %w", &os.PathError{Op: "replace", Path: filepath.Join(folder, "busy", "one"), Err: os.ErrPermission})
	items := configRestoreResultsForSet(planner.PlanSet{}, &configrestore.MaterializedSet{Actions: []configrestore.Action{{Kind: configrestore.ActionCopy, Target: folder}}},
		configRestoreSetOutcome{Status: planner.StatusRolledBack, Err: err}, false)
	if len(items) != 1 || !strings.Contains(items[0].Error, "one") {
		t.Errorf("items = %+v", items)
	}
}

// A restore expands a variable, a home folder and "..", so a save with such a source could write more than
// its limits count. It is refused before anything is written. In a manifest of a person it is free.
func TestRebuildRefusesASaveThatReadsTheComputer(t *testing.T) {
	folder, config := earlierSaveFolders(t)
	writeTree(t, filepath.Dir(folder), map[string]string{"big": "big"})
	writeTree(t, os.Getenv("HOME"), map[string]string{"big": "big"})
	for _, source := range []string{"~/big", "$HOME/big", "${UNSET}configs/a", "configs/a/$UNSET", "%UNSET%/configs/a", filepath.ToSlash(filepath.Join(os.Getenv("HOME"), "big")), "../big"} {
		text := fmt.Sprintf(`{"version":1,"name":"x","apps":[],"restore":[{"type":"copy","source":%q,"target":"$ENDSTATE_TEST_CONFIG/new"}]}`, source)
		save := zipEntries(t, [2]string{"manifest.jsonc", text}, [2]string{"configs/a", "a"})
		refusedInPlainWords(t, func() {}, save)
		_, err := RunRebuild(RebuildFlags{From: save, Confirm: true})
		if err == nil || err.Message != "Endstate cannot read this save." {
			t.Errorf("%s: %+v", source, err)
		}
		if got := readTree(t, config); len(got) != 0 {
			t.Errorf("%s wrote %q", source, got)
		}
	}
	setup := write(t, filepath.Join(folder, "manifest.jsonc"), `{"version":1,"name":"x","apps":[],"restore":[{"type":"copy","source":"~/big","target":"$ENDSTATE_TEST_CONFIG/new"}]}`)
	withMockDriver(&mockDriver{installed: map[string]bool{}, versions: map[string]string{}}, func() {
		if _, err := RunRebuild(RebuildFlags{From: setup, Confirm: true}); err != nil {
			t.Errorf("a manifest of a person: %+v", err)
		}
	})
	if got := readTree(t, config); got["new"] != "big" {
		t.Errorf("a manifest of a person wrote %q", got)
	}
}

// Another computer can have stored a name that this one cannot. The lists still show the save, and the
// preview of a rebuild already says what the rebuild says.
func TestASaveWithALongName(t *testing.T) {
	_, config := earlierSaveFolders(t)
	for _, name := range []string{strings.Repeat("\u4e2d", 95), strings.Repeat("a", 254)} {
		fits := os.WriteFile(filepath.Join(t.TempDir(), name), nil, 0o600) == nil
		text := fmt.Sprintf(`{"version":1,"name":"x","apps":[],"restore":[{"type":"copy","source":"configs/a/%[1]s","target":"$ENDSTATE_TEST_CONFIG/%[1]s"}]}`, name)
		save := zipEntries(t, [2]string{"manifest.jsonc", text}, [2]string{"configs/a/" + name, "a"})
		withMockDriver(&mockDriver{installed: map[string]bool{}, versions: map[string]string{}}, func() {
			plan, err := RunPlan(PlanFlags{Manifest: save})
			if err != nil || len(plan.(*PlanResult).RestoreEntries) != 1 {
				t.Errorf("%d bytes: plan %+v, %+v", len(name), plan, err)
			}
			for _, preview := range []bool{true, false} {
				_, err := RunRebuild(RebuildFlags{From: save, Confirm: true, DryRun: preview})
				if fits {
					if err != nil {
						t.Errorf("%d bytes, preview %v: %+v", len(name), preview, err)
					}
					continue
				}
				if err == nil || err.Code != envelope.ErrInternalError || err.Detail.(map[string]string)["reason"] != "name_too_long" ||
					err.Message != `This computer cannot store a file of this save, because its name is too long: "`+name+`".` {
					t.Errorf("%d bytes, preview %v: %+v", len(name), preview, err)
				}
			}
		})
		if got := readTree(t, config); (got[name] == "a") != fits {
			t.Errorf("%d bytes, fits %v: wrote %q", len(name), fits, got)
		}
	}
}

func TestTheMetadataOfAFolderHasTheLimitOfASave(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "manifest.jsonc"), `{"version":1,"name":"x","apps":[]}`)
	metadata := `{"capturedAt":"2026-01-01T00:00:00Z","machineName":"` + strings.Repeat("a", manifest.MaxMetadataBytes) + `"}`
	write(t, filepath.Join(folder, "metadata.json"), metadata)
	if _, err := readProfileFile(filepath.Join(folder, "metadata.json")); err == nil {
		t.Error("the metadata is over the limit and was read")
	}
	if _, warnings := readProfileInspectMetadata(folder, readProfileFile); len(warnings) != 1 || warnings[0].Message != "Profile metadata could not be read." {
		t.Errorf("warnings %+v", warnings)
	}
}

// An update names in one warning the entries that no save can have, and saves the rest.
func TestAnUpdateNamesTheEntriesThatReadTheComputer(t *testing.T) {
	put, capture := computerWith(t, "linux", []aProgram{{id: "other", name: "Other", named: map[string][]string{"linux nix": {"other"}}}})
	put([]aCopy{{"nix", "other", "Other"}})
	folder := t.TempDir()
	setup := func(entries string) string {
		return write(t, filepath.Join(folder, "mine.jsonc"), `{"version":1,"name":"x","captureOs":"linux","apps":[],"restore":[`+entries+`{"type":"copy","source":"./kept","target":"~/kept"}]}`)
	}
	write(t, filepath.Join(folder, "kept"), "kept")
	update := func(path, only string) string {
		t.Helper()
		answer, err := capture(CaptureFlags{Update: true, Manifest: path, Only: only})
		if err != nil {
			t.Fatalf("%+v", err)
		}
		if mf, err := manifest.LoadManifestOrBundle(answer.Path); err != nil || len(mf.Restore) == 0 || slices.ContainsFunc(mf.Restore, func(e manifest.RestoreEntry) bool { return manifest.SourceLeavesBundle(e.Source) }) {
			t.Errorf("the save: %+v, %v", mf, err)
		}
		var said []string
		for _, w := range answer.Warnings {
			if w.Code == "config_not_carried" {
				said = append(said, w.Message)
			}
		}
		return strings.Join(said, "|")
	}
	one := `{"type":"copy","source":"~/a.conf","target":"~/a"},`
	if got, want := update(setup(one), ""), "The new save does not have the entry for ~/a, because its source ~/a.conf is not a plain path in the folder of your setup. Write it as one, such as ./a.conf, to save it too."; got != want {
		t.Errorf("one entry:\n got %q\nwant %q", got, want)
	}
	if got, want := update(setup(one+`{"type":"copy","source":"/b.conf","target":"~/b"},`), ""), "The new save does not have the entries for these targets, because their sources are not plain paths in the folder of your setup: ~/a (~/a.conf), ~/b (/b.conf). Write them as such, for example ./a.conf, to save them too."; got != want {
		t.Errorf("two entries:\n got %q\nwant %q", got, want)
	}
	if got := update(setup(""), ""); got != "" {
		t.Errorf("no such entry: %q", got)
	}
	home := `{"type":"copy","source":"./kept","target":"~/other"}],"homeManager":{"settings":{"files":{"~/.a":"/a.conf","~/.b":"../b.conf"}}},"verify":[],"restore":[`
	if got, want := update(setup(home), "other"), "The new save does not have the entries for these targets, because their sources are not plain paths in the folder of your setup: ~/.a (/a.conf), ~/.b (../b.conf). Write them as such, for example ./a.conf, to save them too."; got != want {
		t.Errorf("files for Home Manager:\n got %q\nwant %q", got, want)
	}
}
