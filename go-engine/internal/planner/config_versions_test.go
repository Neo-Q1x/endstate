// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package planner

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// folderVersion is a saved version or a folder: the version, and the detector after "/".
// "~" and a letter tell two folders of one version and one detector apart.
func folderVersion(value string) (version, detector string) {
	value, _, _ = strings.Cut(value, "~")
	version, detector, found := strings.Cut(value, "/")
	if !found {
		detector = "folder"
	}
	return version, detector
}

// planFolders plans the saved versions of one set for the folders of a computer, and
// gives the folder or the reason of each saved version.
func planFolders(t *testing.T, module *modules.Module, saved, folders []string, mappings map[string]string, change func(*SourceCapture), installed string) (map[string]string, map[string]ConfigResolution) {
	t.Helper()
	sources := []SourceCapture{}
	for _, value := range saved {
		version, detector := folderVersion(value)
		source := compatibilityTestSource("g1", "fingerprint-g1")
		source.CaptureID = "saved-" + value
		source.Instance = SourceInstance{ID: value, DetectorID: detector, RawVersion: version, NormalizedVersion: version, Evidence: InstanceEvidence{Type: "path"}}
		if change != nil {
			change(&source)
		}
		sources = append(sources, source)
	}
	targets, root := []TargetInstance{}, os.TempDir() // the planner writes nothing
	withFolder, withoutFolder := "", installed
	if slices.ContainsFunc(folders, func(folder string) bool { version, _ := folderVersion(folder); return version == installed }) {
		withFolder, withoutFolder = installed, ""
	}
	for _, value := range folders {
		version, detector := folderVersion(value)
		targets = append(targets, TargetInstance{
			ID: value, ModuleID: module.ID, DetectorID: detector, RawVersion: version, NormalizedVersion: version,
			Evidence: InstanceEvidence{Type: "path"}, Root: filepath.Join(root, strings.ReplaceAll(value, "/", "-")),
			Installed: version == installed, InstalledVersion: withFolder, InstalledWithoutFolder: withoutFolder,
		})
	}
	resolver := NewCompatibilityResolver(map[string]*modules.Module{module.ID: module}, nil)
	forward := resolver.ResolveSources(sources, map[string][]TargetInstance{module.ID: targets}, mappings)
	slices.Reverse(sources)
	slices.Reverse(targets)
	backward := resolver.ResolveSources(sources, map[string][]TargetInstance{module.ID: targets}, mappings)

	results, rows := map[string]string{}, map[string]ConfigResolution{}
	for index, set := range forward.Sets {
		value := strings.TrimPrefix(set.Source.CaptureID, "saved-")
		results[value], rows[value] = "-> "+set.Resolution.TargetInstanceID, set.Resolution
		if set.Resolution.Reason != nil {
			results[value] = string(*set.Resolution.Reason)
		}
		other := backward.Sets[index].Resolution
		if one, two := said(set.Resolution), said(other); one != two {
			t.Errorf("the order of the input changes the result of %s: %s, %s", value, one, two)
		}
	}
	return results, rows
}

// said is what a person can read in a row.
func said(row ConfigResolution) string {
	words := row.TargetInstanceID + " " + row.Message
	if row.Reason != nil {
		words = string(*row.Reason) + " " + words
	}
	if row.Remediation != nil {
		words += " " + *row.Remediation
	}
	return words
}

func anyVersionModule() *modules.Module {
	module := compatibilityTestModule(compatibilityTestGeneration("g1", 1, ">=1", "fingerprint-g1"))
	module.Config.Sets[0].Generations[0].Restore = []modules.RestoreDef{{Type: "copy", Source: "options.xml", Target: filepath.Join("${instance.root}", "options.xml")}}
	return module
}

func TestOneSavedVersionGetsAFolder(t *testing.T) {
	const other = string(ReasonOtherVersionChosen)
	const ambiguous = string(ReasonAmbiguousTargetInstance)
	const collision = string(ReasonTargetCollision)
	const firstStart = string(ReasonFirstStartNeeded)
	for name, c := range map[string]struct {
		saved, folders []string
		mappings       map[string]string
		installed      string
		want           map[string]string
	}{
		"the newest goes into the one newer folder": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2026.1"},
			want: map[string]string{"2024.3": other, "2025.2": "-> 2026.1"}},
		"the same version comes before a newer one": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2024.3"},
			want: map[string]string{"2024.3": "-> 2024.3", "2025.2": other}},
		"each version has a folder": {
			saved: []string{"2025.2", "2026.1"}, folders: []string{"2025.2", "2026.2"},
			want: map[string]string{"2025.2": "-> 2025.2", "2026.1": "-> 2026.2"}},
		"the newest has its folder already, so an older one gets nothing": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2023.1", "2025.2"},
			want: map[string]string{"2024.3": other, "2025.2": "-> 2025.2"}},
		"two other folders are a question": {
			saved: []string{"2025.2"}, folders: []string{"2024.3", "2026.1"},
			want: map[string]string{"2025.2": ambiguous}},
		"a question is a question for every saved version": {
			saved: []string{"2023.1", "2025.2"}, folders: []string{"2024.3", "2026.1"},
			want: map[string]string{"2023.1": ambiguous, "2025.2": ambiguous}},
		"the installed version answers the question": {
			saved: []string{"2023.1", "2025.2"}, folders: []string{"2024.3", "2026.1"}, installed: "2026.1",
			want: map[string]string{"2023.1": other, "2025.2": "-> 2026.1"}},
		"the installed version has no folder, and a leftover one gets nothing": {
			saved: []string{"2025.2"}, folders: []string{"2023.1"}, installed: "2026.1.3",
			want: map[string]string{"2025.2": firstStart}},
		"the installed version has no folder, and the newest saved version waits for it": {
			saved: []string{"2025.2", "2026.1"}, folders: []string{"2024.1", "2025.2"}, installed: "2026.1.3",
			want: map[string]string{"2025.2": "-> 2025.2", "2026.1": firstStart}},
		"an older saved version does not wait when the newest has its folder": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2025.2"}, installed: "2026.1.3",
			want: map[string]string{"2024.3": other, "2025.2": "-> 2025.2"}},
		"a person chooses the leftover folder": {
			saved: []string{"2025.2"}, folders: []string{"2023.1"}, installed: "2026.1.3", mappings: map[string]string{"saved-2025.2": "2023.1"},
			want: map[string]string{"2025.2": "-> 2023.1"}},
		"no newer version goes into a folder that is not the newest": {
			saved: []string{"2025.2", "2026.1"}, folders: []string{"2024.1", "2025.2"},
			want: map[string]string{"2025.2": "-> 2025.2", "2026.1": other}},
		"two folders of the installed version are a question": {
			saved: []string{"2025.2/a"}, folders: []string{"2026.1/a", "2026.1/b", "2023.1/a"}, installed: "2026.1",
			want: map[string]string{"2025.2/a": ambiguous}},
		"numbers are compared as numbers": {
			saved: []string{"9", "10"}, folders: []string{"11"},
			want: map[string]string{"9": other, "10": "-> 11"}},
		"a person chooses the older version": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2026.1"}, mappings: map[string]string{"saved-2024.3": "2026.1"},
			want: map[string]string{"2024.3": "-> 2026.1", "2025.2": other}},
		"the mapped newest version leaves the other folder alone": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2023.1", "2026.1"}, mappings: map[string]string{"saved-2025.2": "2026.1"},
			want: map[string]string{"2024.3": other, "2025.2": "-> 2026.1"}},
		"a mapping takes the folder of the same version": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2024.3"}, mappings: map[string]string{"saved-2025.2": "2024.3"},
			want: map[string]string{"2024.3": other, "2025.2": "-> 2024.3"}},
		"a mapping to a folder that is gone": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2026.1"}, mappings: map[string]string{"saved-2025.2": "2022.1"},
			want: map[string]string{"2024.3": other, "2025.2": string(ReasonMappedTargetNotDetected)}},
		"two mappings to one folder": {
			saved: []string{"2024.3", "2025.2"}, folders: []string{"2026.1"},
			mappings: map[string]string{"saved-2024.3": "2026.1", "saved-2025.2": "2026.1"},
			want:     map[string]string{"2024.3": collision, "2025.2": collision}},
		"of one number the edition of the folder comes first": {
			saved: []string{"2025.2/community", "2025.2/full"}, folders: []string{"2026.1/full"},
			want: map[string]string{"2025.2/community": other, "2025.2/full": "-> 2026.1/full"}},
		"another edition with the same number does not take the folder of its own version": {
			saved: []string{"2025.2/community", "2025.2/full"}, folders: []string{"2025.2/full", "2023.1/full"},
			want: map[string]string{"2025.2/community": other, "2025.2/full": "-> 2025.2/full"}},
		"no folder": {
			saved: []string{"2024.3", "2025.2"},
			want:  map[string]string{"2024.3": string(ReasonTargetNotDetected), "2025.2": string(ReasonTargetNotDetected)}},
	} {
		t.Run(name, func(t *testing.T) {
			got, rows := planFolders(t, anyVersionModule(), c.saved, c.folders, c.mappings, nil, c.installed)
			for value, want := range c.want {
				if got[value] != want {
					t.Errorf("%s: got %q, want %q", value, got[value], want)
				}
				if want == other && (rows[value].Status != StatusSkipped || rows[value].TargetInstanceID == "" || rows[value].Remediation == nil ||
					!strings.Contains(*rows[value].Remediation, "--restore-target saved-"+value+"="+rows[value].TargetInstanceID)) {
					t.Errorf("%s: the row does not offer the finished option: %+v", value, rows[value])
				}
			}
		})
	}
}

// One saved version that fits only a folder that the app does not use is no choice between
// saved versions.
func TestOneVersionThatFitsOnlyAnotherFolderSaysSo(t *testing.T) {
	module := compatibilityTestModule(
		compatibilityTestGeneration("g1", 1, ">=1 <2026", "fingerprint-g1"),
		compatibilityTestGeneration("g2", 2, ">=2026", "fingerprint-g2"),
	)
	for _, installed := range []string{"", "2026.1"} {
		got, rows := planFolders(t, module, []string{"2025.2"}, []string{"2024.1", "2026.1"}, nil, nil, installed)
		row := rows["2025.2"]
		if got["2025.2"] != string(ReasonOnlyAnotherFolderFits) || row.Label != "Not restored" || row.TargetInstanceID != "2024.1" || row.Superseded {
			t.Errorf("installed %q: %+v", installed, row)
		}
		for _, part := range []string{"do not fit the folder of", "2026.1", "--restore-target saved-2025.2=2024.1"} {
			if !strings.Contains(said(row), part) {
				t.Errorf("installed %q: %q does not say %q", installed, said(row), part)
			}
		}
		if want := []VersionFolder{{TargetInstanceID: "2024.1", Version: "2024.1", RestoreTarget: "saved-2025.2=2024.1"}}; !slices.Equal(row.FolderChoices, want) {
			t.Errorf("installed %q: choices %v", installed, row.FolderChoices)
		}
	}
}

// A question names only the folders that can take the settings, in its options and in the
// candidates that a client shows.
func TestAQuestionOffersOnlyTheFoldersThatFit(t *testing.T) {
	module := compatibilityTestModule(
		compatibilityTestGeneration("g0", 1, ">=1 <2024", "fingerprint-g0"),
		compatibilityTestGeneration("g1", 2, ">=2024", "fingerprint-g1"),
	)
	got, rows := planFolders(t, module, []string{"2025.2"}, []string{"2023.1", "2024.3", "2026.1"}, nil, nil, "")
	row := rows["2025.2"]
	if got["2025.2"] != string(ReasonAmbiguousTargetInstance) || strings.Count(said(row), "--restore-target ") != 2 || strings.Contains(said(row), "2023.1") {
		t.Errorf("%s", said(row))
	}
	if len(row.TargetCandidates) != 2 || slices.ContainsFunc(row.TargetCandidates, func(target TargetInstance) bool { return target.ID == "2023.1" }) {
		t.Errorf("candidates %v", row.TargetCandidates)
	}
}

// Settings that are left alone for another reason say nothing about versions and folders.
func TestALaterReasonTakesTheFactsAway(t *testing.T) {
	_, rows := planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2026.1"}, nil, nil, "2026.1")
	row := rows["2025.2"]
	if row.FolderVersion != "2026.1" {
		t.Fatalf("the row has no facts to take away: %+v", row)
	}
	if row = row.WithReason(ReasonNotChecked); !reflect.DeepEqual(row.VersionFacts, VersionFacts{}) {
		t.Errorf("the row still has %+v", row.VersionFacts)
	}
}

// A person who chose already reads that the other option takes the place of that choice.
func TestASecondOptionReplacesTheFirstChoice(t *testing.T) {
	_, rows := planFolders(t, anyVersionModule(), []string{"2025.2"}, []string{"2023.1", "2026.1"}, map[string]string{"saved-2025.2": "2023.1"}, nil, "2026.1")
	if row := rows["2025.2"]; row.Remediation == nil ||
		!strings.Contains(*row.Remediation, "--restore-target saved-2025.2=2026.1 instead of the earlier option") {
		t.Errorf("%s", said(row))
	}
}

// The facts are fields of the row, and a fact that the engine does not know is absent.
func TestTheRowHasTheFactsInFieldsOfTheirOwn(t *testing.T) {
	fields := func(row ConfigResolution) map[string]string {
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		all, facts := map[string]json.RawMessage{}, map[string]string{}
		if err := json.Unmarshal(data, &all); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"folderVersion", "installedVersion", "installedWithoutFolder", "savedVersions", "unfilledFolders", "folderChoices", "terminalHint"} {
			if value, there := all[name]; there {
				facts[name] = string(value)
			}
		}
		return facts
	}
	folder := func(version, capture string) string {
		return `{"targetInstanceId":"` + version + `","version":"` + version + `","restoreTarget":"saved-` + capture + `=` + version + `"}`
	}
	for name, test := range map[string]struct {
		saved, folders []string
		installed, row string
		want           map[string]string
	}{
		"the same version": {saved: []string{"2025.2"}, folders: []string{"2025.2"}, row: "2025.2", want: map[string]string{}},
		"another version": {saved: []string{"2025.2"}, folders: []string{"2026.1"}, installed: "2026.1", row: "2025.2",
			want: map[string]string{"folderVersion": `"2026.1"`, "installedVersion": `"2026.1"`}},
		"the installed version has no folder": {saved: []string{"2025.2"}, folders: []string{"2024.1"}, installed: "2026.1.3", row: "2025.2",
			want: map[string]string{"installedVersion": `"2026.1.3"`, "installedWithoutFolder": "true", "folderChoices": "[" + folder("2024.1", "2025.2") + "]"}},
		"the settings are back, and the installed version has no folder": {saved: []string{"2025.2"}, folders: []string{"2025.2"}, installed: "2026.1.3", row: "2025.2",
			want: map[string]string{"installedVersion": `"2026.1.3"`, "installedWithoutFolder": "true",
				"terminalHint": `"After the first start, the answer gives the option for the new folder."`}},
		"a folder got nothing": {saved: []string{"2025.2"}, folders: []string{"2025.2", "2026.1"}, row: "2025.2",
			want: map[string]string{"unfilledFolders": "[" + folder("2026.1", "2025.2") + "]", "folderChoices": "[" + folder("2026.1", "2025.2") + "]"}},
		"nothing decides": {saved: []string{"2025.2"}, folders: []string{"2024.1", "2026.1"}, row: "2025.2",
			want: map[string]string{"folderChoices": "[" + folder("2026.1", "2025.2") + "," + folder("2024.1", "2025.2") + "]"}},
		"several saved versions": {saved: []string{"2024.3", "2025.2"}, folders: []string{"2026.1"}, row: "2024.3",
			want: map[string]string{"savedVersions": `["2025.2","2024.3"]`, "folderChoices": "[" + folder("2026.1", "2024.3") + "]"}},
		"two saved copies want one folder": {saved: []string{"2025.2~a", "2025.2~b"}, folders: []string{"2025.2"}, row: "2025.2~a",
			want: map[string]string{"savedVersions": `["2025.2","2025.2"]`, "folderChoices": "[" + folder("2025.2", "2025.2~a") + "]"}},
	} {
		_, rows := planFolders(t, anyVersionModule(), test.saved, test.folders, nil, nil, test.installed)
		if got := fields(rows[test.row]); !maps.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}

	bound := sameVersionModule("2025", "2026")
	layouts := func(source *SourceCapture) {
		source.Generation, source.GenerationFingerprint = "g2025", "fingerprint-g2025"
	}
	_, rows := planFolders(t, bound, []string{"2025"}, []string{"2025", "2026"}, nil, layouts, "")
	want := map[string]string{"unfilledFolders": `[{"targetInstanceId":"2026","version":"2026"}]`}
	if got := fields(rows["2025"]); !maps.Equal(got, want) {
		t.Errorf("a folder that nothing fits: got %v, want %v", got, want)
	}
	if row := rows["2025"]; row.Remediation == nil || !strings.Contains(*row.Remediation, "by hand") {
		t.Errorf("the remediation has no next step: %s", said(row))
	}
}

func TestTwoFoldersOfOneVersionAndDetectorCollideUntilAPersonChooses(t *testing.T) {
	saved := []string{"2025~a", "2025~b"}
	got, rows := planFolders(t, anyVersionModule(), saved, []string{"2025"}, nil, nil, "")
	for _, value := range saved {
		if got[value] != string(ReasonTargetCollision) {
			t.Fatalf("got %v, want a collision for both", got)
		}
		if row := rows[value]; row.Remediation == nil || !strings.Contains(*row.Remediation, "--restore-target saved-"+value+"=2025") {
			t.Errorf("%s: the row does not offer the finished option: %+v", value, row)
		}
	}
	got, _ = planFolders(t, anyVersionModule(), saved, []string{"2025"}, map[string]string{"saved-2025~b": "2025"}, nil, "")
	if got["2025~a"] != string(ReasonOtherVersionChosen) || got["2025~b"] != "-> 2025" {
		t.Fatalf("got %v, want the mapped one alone", got)
	}
}

func TestTheSameTwoFoldersOfOneVersionGetTheirOwnSettings(t *testing.T) {
	both := []string{"2025~a", "2025~b"}
	got, _ := planFolders(t, anyVersionModule(), both, both, nil, nil, "")
	if got["2025~a"] != "-> 2025~a" || got["2025~b"] != "-> 2025~b" {
		t.Fatalf("got %v", got)
	}
}

func TestADamagedNewestVersionKeepsItsPlace(t *testing.T) {
	damaged := func(source *SourceCapture) { source.PayloadIntegrityFailed = source.Instance.RawVersion == "2025.2" }
	got, _ := planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2026.1"}, nil, damaged, "")
	if got["2024.3"] != string(ReasonOtherVersionChosen) || got["2025.2"] != string(ReasonPayloadIntegrityFailed) {
		t.Fatalf("got %v", got)
	}
	got, _ = planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2026.1"}, map[string]string{"saved-2024.3": "2026.1"}, damaged, "")
	if got["2024.3"] != "-> 2026.1" {
		t.Fatalf("a person cannot choose the intact version: %v", got)
	}
}

func TestAVersionThatTheFolderCannotTakeDoesNotCompete(t *testing.T) {
	module := compatibilityTestModule(
		compatibilityTestGeneration("g1", 1, ">=1 <2026", "fingerprint-g1"),
		compatibilityTestGeneration("g2", 2, ">=2026", "fingerprint-g2"),
	)
	newer := func(source *SourceCapture) {
		if source.Instance.RawVersion == "2026.1" {
			source.Generation, source.GenerationFingerprint = "g2", "fingerprint-g2"
		}
	}
	got, _ := planFolders(t, module, []string{"2023.1", "2024.3", "2026.1"}, []string{"2025.1"}, nil, newer, "")
	if got["2024.3"] != "-> 2025.1" || got["2023.1"] != string(ReasonOtherVersionChosen) || got["2026.1"] != string(ReasonDowngradeUnsupported) {
		t.Fatalf("got %v", got)
	}
}

func TestTheRowSaysWhenANewerVersionStayedOut(t *testing.T) {
	_, rows := planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2024.3"}, nil, nil, "")
	if rows["2025.2"].Superseded {
		t.Error("the newer version stayed out, and the row says that nothing is missing")
	}
	_, rows = planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2026.1"}, nil, nil, "")
	if !rows["2024.3"].Superseded {
		t.Error("the older version stayed out for the newest one, and the row counts it as missing")
	}
	_, rows = planFolders(t, anyVersionModule(), []string{"2024.3", "2025.2"}, []string{"2026.1"}, map[string]string{"saved-2024.3": "2026.1"}, nil, "")
	if !rows["2025.2"].Superseded {
		t.Error("a person chose the older version, and the row still counts the newer one as missing")
	}
	// A binary file goes into the same version only: 2024 fits no folder here.
	module := compatibilityTestModule(
		compatibilityTestGeneration("g1", 1, ">=2024 <2025", "fingerprint-g1"),
		compatibilityTestGeneration("g2", 2, ">=2025 <2026", "fingerprint-g2"),
	)
	same := func(source *SourceCapture) {
		if source.Instance.RawVersion == "2025" {
			source.Generation, source.GenerationFingerprint = "g2", "fingerprint-g2"
		}
	}
	_, rows = planFolders(t, module, []string{"2024", "2025"}, []string{"2025"}, nil, same, "")
	if !rows["2024"].Superseded {
		t.Error("the newest version has its folder, and an older one without a folder counts as missing")
	}
	_, rows = planFolders(t, module, []string{"2024", "2025"}, []string{"2024"}, nil, same, "")
	if rows["2025"].Superseded {
		t.Error("the newest version stayed out, and the row says that nothing is missing")
	}
}

func TestSettingsOfAnotherVersionNameBothVersions(t *testing.T) {
	_, rows := planFolders(t, anyVersionModule(), []string{"2026.1"}, []string{"2025.2"}, nil, nil, "")
	row := rows["2026.1"]
	for _, part := range []string{"from version 2026.1", "the folder on this computer is from 2025.2", "may ignore a part"} {
		if !strings.Contains(row.Message, part) {
			t.Errorf("the message %q does not say %q", row.Message, part)
		}
	}
	if strings.Contains(strings.ToLower(row.Message+row.Label), "compatible") || row.Label != "Other version" {
		t.Errorf("label %q, message %q", row.Label, row.Message)
	}
	// No installed version is known, so the app that a person uses can be a newer one.
	if want := "If you use a newer version, start it once and close it. Then restore again."; row.Remediation == nil || *row.Remediation != want {
		t.Errorf("remediation %v, want %q", row.Remediation, want)
	}
	_, rows = planFolders(t, anyVersionModule(), []string{"2025.2"}, []string{"2026.1"}, nil, nil, "")
	if row := rows["2025.2"]; row.Remediation != nil {
		t.Errorf("the folder is newer than the settings, and the row asks for something: %s", *row.Remediation)
	}
	_, rows = planFolders(t, anyVersionModule(), []string{"2026.1"}, []string{"2026.1"}, nil, nil, "")
	if rows["2026.1"].Label != "Compatible" {
		t.Errorf("the same version has the label %q", rows["2026.1"].Label)
	}
}
