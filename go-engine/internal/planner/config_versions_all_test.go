// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// subsets gives every choice of the values, also the empty one.
func subsets(values ...string) [][]string {
	all := [][]string{nil}
	for _, value := range values {
		for _, chosen := range all {
			all = append(all, append(slices.Clone(chosen), value))
		}
	}
	return all
}

// sameVersionModule is a module whose settings go into the same version only.
func sameVersionModule(versions ...string) *modules.Module {
	generations := []modules.GenerationDef{}
	for index, version := range versions {
		generation := compatibilityTestGeneration("g"+version, index+1, fmt.Sprintf(">=%s <%s.1", version, version), "fingerprint-g"+version)
		generation.Restore = anyVersionModule().Config.Sets[0].Generations[0].Restore
		generations = append(generations, generation)
	}
	return compatibilityTestModule(generations...)
}

// A person who opens the installed app finds the settings of the save there, or a row says
// that its folder got nothing, why, and how to fill it. This holds for every mix of saved
// versions, folders, installed version, damaged files and choice of the person.
func TestNoFolderIsForgottenAndNoAnswerIsUntrue(t *testing.T) {
	option := regexp.MustCompile(`--restore-target saved-(\d)=(\d)`)
	bound := sameVersionModule("1", "2", "3", "4")
	for _, sameOnly := range []bool{false, true} {
		module := anyVersionModule()
		if sameOnly {
			module = bound
		}
		works := map[string]bool{}
		for _, saved := range subsets("1", "2", "3")[1:] {
			for _, folders := range subsets("1", "2", "3", "4")[1:] {
				for _, damaged := range append([]string{""}, saved...) {
					change := func(source *SourceCapture) {
						source.PayloadIntegrityFailed = source.Instance.RawVersion == damaged
						if sameOnly {
							source.Generation = "g" + source.Instance.RawVersion
							source.GenerationFingerprint = "fingerprint-" + source.Generation
						}
					}
					choices := []map[string]string{nil}
					for _, version := range saved {
						for _, folder := range append([]string{"gone"}, folders...) {
							choices = append(choices, map[string]string{"saved-" + version: folder})
						}
					}
					for _, installed := range []string{"", "1", "2", "3", "4", "5"} {
						if installed != "" && installed < folders[0] {
							continue // the engine does not mark it, see markInstalledVersion
						}
						for _, choice := range choices {
							name := fmt.Sprintf("same version only %t, saved %v, damaged %q, folders %v, installed %q, choice %v", sameOnly, saved, damaged, folders, installed, choice)
							got, rows := planFolders(t, module, saved, folders, choice, change, installed)
							checkEveryFolder(t, name, sameOnly, saved, folders, damaged, installed, choice, got, rows)
							for version, row := range rows {
								for _, offered := range option.FindAllStringSubmatch(said(row), -1) {
									key := fmt.Sprint(saved, folders, damaged, offered)
									if _, tried := works[key]; !tried {
										again, _ := planFolders(t, module, saved, folders, map[string]string{"saved-" + offered[1]: offered[2]}, change, installed)
										works[key] = again[offered[1]] == "-> "+offered[2]
									}
									if !works[key] {
										t.Errorf("%s: the row of %s offers %s, and that does not work", name, version, offered[0])
									}
								}
							}
							if t.Failed() {
								return
							}
						}
					}
				}
			}
		}
	}
}

// checkTheRule checks where settings went that no person sent there: into the folder of the
// same version, or of the installed version, or into the newest folder when the installed
// version is not known.
func checkTheRule(t *testing.T, name string, folders []string, installed string, choice, got map[string]string) {
	t.Helper()
	newest := ""
	for _, folder := range folders {
		version, _ := folderVersion(folder)
		newest = max(newest, version)
	}
	for value, became := range got {
		folder, written := strings.CutPrefix(became, "-> ")
		if !written || choice["saved-"+value] != "" {
			continue
		}
		from, _ := folderVersion(value)
		into, _ := folderVersion(folder)
		if into != from && into != installed && (installed != "" || into != newest) {
			t.Errorf("%s: %s goes by itself into the folder %s", name, value, folder)
		}
	}
}

// The rule holds for folders of two detectors, several folders of the installed version, an
// installed version without a folder, and one or two choices of a person. The fields of the
// rows say what happened.
func TestSettingsGoByThemselvesOnlyWhereTheRuleSays(t *testing.T) {
	module := anyVersionModule()
	for _, saved := range subsets("1/a", "2/a", "2/b", "3/a")[1:] {
		for _, folders := range subsets("1/a", "2/b", "3/a", "3/b")[1:] {
			choices := []map[string]string{nil}
			for i, one := range saved {
				for _, first := range folders {
					choices = append(choices, map[string]string{"saved-" + one: first})
					for _, two := range saved[i+1:] {
						for _, second := range folders {
							choices = append(choices, map[string]string{"saved-" + one: first, "saved-" + two: second})
						}
					}
				}
			}
			for _, installed := range []string{"", "1", "2", "3", "4"} {
				if lowest, _ := folderVersion(folders[0]); installed != "" && installed < lowest {
					continue // the engine does not mark it, see markInstalledVersion
				}
				for _, choice := range choices {
					name := fmt.Sprintf("saved %v, folders %v, installed %q, choice %v", saved, folders, installed, choice)
					got, rows := planFolders(t, module, saved, folders, choice, nil, installed)
					checkTheRule(t, name, folders, installed, choice, got)
					checkTheFields(t, name, saved, folders, installed, choice, got, rows)
					if t.Failed() {
						return
					}
				}
			}
		}
	}
}

func checkTheFields(t *testing.T, name string, saved, folders []string, installed string, choice, got map[string]string, rows map[string]ConfigResolution) {
	t.Helper()
	there := slices.ContainsFunc(folders, func(folder string) bool { version, _ := folderVersion(folder); return version == installed })
	newest, _ := folderVersion(saved[len(saved)-1])
	chosen := map[string]int{}
	for _, folder := range choice {
		chosen[folder]++
	}
	written, last := map[string]bool{}, ""
	for _, value := range saved {
		if folder, ok := strings.CutPrefix(got[value], "-> "); ok {
			into, _ := folderVersion(folder)
			written[folder], last = true, max(last, into)
		}
	}
	unfilled := map[string]bool{}
	for _, value := range saved {
		row := rows[value]
		from, _ := folderVersion(value)
		folder, goes := strings.CutPrefix(got[value], "-> ")
		into, _ := folderVersion(folder)
		if goes && into == from || !goes {
			into = ""
		}
		if row.FolderVersion != into {
			t.Errorf("%s: the row of %s has folderVersion %q, want %q", name, value, row.FolderVersion, into)
		}
		older := goes && into != "" && into < from && installed == "" && choice["saved-"+value] == ""
		if strings.Contains(said(row), "If you use a newer version, start it once") != older {
			t.Errorf("%s: the row of %s says %q", name, value, said(row))
		}
		if row.InstalledVersion != installed || row.InstalledWithoutFolder != (installed != "" && !there) {
			t.Errorf("%s: the row of %s has installedVersion %q, without a folder %t", name, value, row.InstalledVersion, row.InstalledWithoutFolder)
		}
		if several := len(saved) > 1; several != (len(row.SavedVersions) == len(saved)) || !several && row.SavedVersions != nil {
			t.Errorf("%s: the row of %s has savedVersions %v", name, value, row.SavedVersions)
		}
		if !goes && row.Remediation == nil {
			t.Errorf("%s: the row of %s does not say what to do", name, value)
		}
		for _, choice := range row.FolderChoices {
			if goes && choice.TargetInstanceID == folder || choice.RestoreTarget != "saved-"+value+"="+choice.TargetInstanceID {
				t.Errorf("%s: the row of %s has the choice %+v", name, value, choice)
			}
		}
		// Every version fits every folder here.
		if want := len(folders); goes && len(row.FolderChoices) != want-1 || !goes && got[value] != string(ReasonTargetCollision) && len(row.FolderChoices) != want {
			t.Errorf("%s: the row of %s has the choices %v", name, value, row.FolderChoices)
		}
		for _, folder := range row.UnfilledFolders {
			if unfilled[folder.TargetInstanceID] || written[folder.TargetInstanceID] {
				t.Errorf("%s: the folder %s is named twice, or got settings", name, folder.TargetInstanceID)
			}
			unfilled[folder.TargetInstanceID] = true
		}
		if target := choice["saved-"+value]; target != "" && chosen[target] == 1 && got[value] != "-> "+target {
			t.Errorf("%s: the choice of %s for %s gives %s", name, target, value, got[value])
		}
		if len(choice) == 0 && slices.Contains(folders, value) && got[value] != "-> "+value {
			t.Errorf("%s: %s did not come back into its own folder: %s", name, value, got[value])
		}
		waits := installed != "" && !there && len(choice) == 0 && from == newest &&
			!slices.ContainsFunc(folders, func(folder string) bool { version, _ := folderVersion(folder); return version == from })
		if waits && (got[value] != string(ReasonFirstStartNeeded) || row.TargetInstanceID != "" ||
			!strings.Contains(said(row), "installed version "+installed) || !strings.Contains(*row.Remediation, "--restore-filter ")) {
			t.Errorf("%s: %s does not wait for the first start: %s", name, value, said(row))
		}
		if len(saved) == 1 && got[value] == string(ReasonOtherVersionChosen) {
			t.Errorf("%s: there is no other version than %s", name, value)
		}
	}
	if slices.ContainsFunc(saved, func(value string) bool { return got[value] == string(ReasonTargetCollision) }) {
		return // the engine names the folders before it finds the collision
	}
	for _, folder := range folders {
		version, _ := folderVersion(folder)
		if want := !written[folder] && (version == installed || last != "" && version > last); unfilled[folder] != want {
			t.Errorf("%s: the empty folder %s is named %t, want %t", name, folder, unfilled[folder], want)
		}
	}
}

func checkEveryFolder(t *testing.T, name string, sameOnly bool, saved, folders []string, damaged, installed string, choice, got map[string]string, rows map[string]ConfigResolution) {
	t.Helper()
	if len(rows) != len(saved) {
		t.Errorf("%s: %d rows", name, len(rows))
	}
	checkTheRule(t, name, folders, installed, choice, got)
	words, writer, last := "", map[string]string{}, ""
	for _, version := range saved {
		words += said(rows[version]) + "\n"
		if reason := rows[version].Reason; reason != nil && *reason == ReasonAmbiguousTargetInstance {
			// A client shows the candidates as choices, so each one must be an option that works.
			for _, candidate := range rows[version].TargetCandidates {
				if !strings.Contains(said(rows[version]), "--restore-target saved-"+version+"="+candidate.ID) {
					t.Errorf("%s: the row of %s has the candidate %s without its option", name, version, candidate.ID)
				}
			}
		}
		folder, written := strings.CutPrefix(got[version], "-> ")
		if !written {
			if rows[version].Remediation == nil {
				t.Errorf("%s: the row of %s does not say what to do: %s", name, version, got[version])
			}
			continue
		}
		if writer[folder] != "" {
			t.Errorf("%s: two versions go into %s", name, folder)
		}
		writer[folder], last = version, max(last, folder)
		if folder == version || choice["saved-"+version] != "" {
			continue
		}
		if version != saved[len(saved)-1] {
			t.Errorf("%s: the older settings %s go into the folder of %s", name, version, folder)
		}
		if !strings.Contains(rows[version].Message, "from version "+version+", and the folder on this computer is from "+folder) {
			t.Errorf("%s: the row of %s hides that the folder is from %s: %s", name, version, folder, rows[version].Message)
		}
	}
	mapped := ""
	for _, folder := range choice {
		mapped = folder
	}
	for _, version := range saved {
		if version != damaged && slices.Contains(folders, version) && mapped != version && choice["saved-"+version] == "" && got[version] != "-> "+version {
			t.Errorf("%s: %s did not come back into its own folder: %s", name, version, got[version])
		}
		if _, chosen, said := strings.Cut(rows[version].Message, "it chose version "); said && writer[rows[version].TargetInstanceID] != chosen[:1] {
			t.Errorf("%s: the row of %s says that version %s is there, and %q is", name, version, chosen[:1], writer[rows[version].TargetInstanceID])
		}
	}
	intact := len(saved) > 1 || damaged == ""
	for _, folder := range folders {
		if writer[folder] != "" || folder != installed && (last == "" || folder < last) {
			continue
		}
		named := strings.Contains(words, "="+folder)
		if sameOnly && !slices.Contains(saved, folder) {
			named = last == "" || strings.Contains(words, "do not fit the folder of")
		}
		if !named && folder == damaged && sameOnly {
			named = got[folder] == string(ReasonPayloadIntegrityFailed)
		}
		if intact && !named {
			t.Errorf("%s: no row names the empty folder of %s:\n%s", name, folder, words)
		}
	}
	if installed != "" && !slices.Contains(folders, installed) && intact && !strings.Contains(words, "no folder of the installed version "+installed) {
		t.Errorf("%s: no row says that the installed version has no folder:\n%s", name, words)
	}
}
