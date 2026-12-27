// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/bundle"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
	"github.com/Artexis10/endstate/go-engine/internal/planner"
)

// saveChangingFolders makes a save of the files below AppData with the definitions of a
// module that finds the folder of each version. It returns "" when nothing was saved, and
// the versions that stayed behind with the code of the reason.
func saveChangingFolders(t *testing.T, local, declared *modules.Module, files map[string]string) (string, map[string]string) {
	t.Helper()
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, files)
	t.Setenv("APPDATA", filepath.Join(appData, "Roaming"))
	instances, err := modules.DiscoverInstances(local, nil, modules.DiscoveryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	request := bundle.CaptureBundleRequest{
		ManifestPath: writeTempManifest(t, `{ "version": 1, "name": "changing", "apps": [{"id":"app","refs":{"windows":"Vendor.App"}}] }`),
		OutputPath:   filepath.Join(t.TempDir(), "save.zip"), EndstateVersion: "2.39.0", OS: "windows",
	}
	versions := map[string]string{}
	for _, instance := range instances {
		versions[instance.ID] = instance.Version.Raw
		for index := range local.Config.Sets {
			set := &local.Config.Sets[index]
			generation, err := modules.SelectGeneration(set, instance.Version)
			if err != nil {
				t.Fatal(err)
			}
			request.GenerationPlans = append(request.GenerationPlans, bundle.ConfigSetCapturePlan{Module: local, Set: set, Generation: generation, Instance: instance})
		}
	}
	result, err := bundle.CreateCaptureBundle(request)
	if err != nil {
		t.Fatal(err)
	}
	behind := map[string]string{}
	for _, diagnostic := range result.Diagnostics {
		behind[versions[diagnostic.InstanceID]] = diagnostic.Code
	}
	if len(result.ConfigCaptures) == 0 {
		return "", behind
	}
	setup, err := bundle.ExtractBundle(request.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(setup)) })
	data, err := os.ReadFile(setup)
	if err != nil {
		t.Fatal(err)
	}
	for index, set := range local.Config.Sets {
		for number, generation := range set.Generations {
			data = []byte(strings.ReplaceAll(string(data), generation.Fingerprint, declared.Config.Sets[index].Generations[number].Fingerprint))
		}
	}
	if err := os.WriteFile(setup, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return setup, behind
}

// changingFolder describes the folder of one shipped module on an invented computer.
type changingFolder struct {
	module         string
	parent         string
	folder         string // %s is the version
	older, version string
	newer          string
	files          []string // what travels
	dropped        []string // what stays behind, with a login or without a source
	binary         string   // the folder whose files go into the same version only
}

var jetBrainsTravels = []string{
	"options/editor.xml", "options/editor-font.xml", "options/console-font.xml", "options/ui.lnf.xml", "options/laf.xml",
	"options/colors.scheme.xml", "options/code.style.schemes.xml", "options/windows/keymap.xml", "options/customization.xml",
	"options/postfixTemplates.xml", "keymaps/Mine.xml", "templates/Mine.xml", "codestyles/Mine.xml", "colors/Mine.icls",
}

var jetBrainsStays = []string{
	"options/security.xml", "options/github.xml", "options/proxy.settings.xml", "options/proxy.settings.pwd", "options/other.xml",
	"options/llm.mcpServers.xml", "options/jdk.table.xml", "options/recentProjects.xml", "options/a-plugin.xml", "options/windows/a-plugin.xml",
	"c.kdbx", "c.pwd", "plugins/a/a.jar", "keymaps/token.txt", "templates/key.json", "example.key", "ssl/cacerts", "tasks/a.tasks.zip",
}

func shippedChangingFolders() map[string]changingFolder {
	folders := map[string]changingFolder{
		"after-effects": {
			parent: "Roaming/Adobe/After Effects", folder: "%s", older: "9.0", version: "25.1", newer: "26.0",
			files:   []string{"ModifiedWorkspaces/Mine.xml"},
			dropped: []string{"Adobe After Effects 25.1 Prefs.txt", "ModifiedWorkspaces/login.txt", "aeks/Mine.txt"},
		},
		"cinema-4d": {
			parent: "Roaming/Maxon", folder: "Maxon Cinema 4D %s_1A2B3C4D", older: "2024", version: "2025", newer: "2026",
			files:   []string{"library/layout/Mine.l4d", "library/scripts/mine.py", "library/scripts/mine.tif"},
			dropped: []string{"prefs/cinema4d.prf", "library/scripts/token.json", "plugins/a/a.pyp"},
			binary:  "library/layout/",
		},
		"studio-one": {
			parent: "Roaming/PreSonus", folder: "Studio One %s", older: "5", version: "6", newer: "7",
			files:   []string{"MusicDevices.settings", "Key Commands/Mine.keyscheme", "User Devices/Maker/pad.device", "User Devices/Maker/pad.surface.xml", "User Devices/Maker/pad.js"},
			dropped: []string{"Studio One.settings", "Presets/Mine.preset", "User Devices/token.json"},
		},
	}
	for id, name := range map[string]string{
		"android-studio": "AndroidStudio", "clion": "CLion", "datagrip": "DataGrip", "goland": "GoLand",
		"intellij-idea": "IntelliJIdea", "intellij-idea-community": "IdeaIC", "phpstorm": "PhpStorm", "pycharm": "PyCharmCE", "pycharm-professional": "PyCharm",
		"rider": "Rider", "rubymine": "RubyMine", "rustrover": "RustRover", "webstorm": "WebStorm",
	} {
		parent := "Roaming/JetBrains"
		if id == "android-studio" {
			parent = "Roaming/Google"
		}
		folders[id] = changingFolder{
			parent: parent, folder: name + "%s", older: "2024.3", version: "2025.2", newer: "2026.1",
			files: jetBrainsTravels, dropped: jetBrainsStays,
		}
	}
	professional := folders["pycharm-professional"]
	professional.files = append(slices.Clone(jetBrainsTravels), "inspection/Mine.xml", "fileTemplates/Mine.py", "disabled_plugins.txt")
	professional.dropped = append(slices.Clone(jetBrainsStays), "inspection/token.txt", "options/token", "port", "port.lock",
		"fileTemplates/token", "fileTemplates/port", "fileTemplates/a.lock", "fileTemplates/internal/token")
	folders["pycharm-professional"] = professional
	for id, folder := range folders {
		folder.module = strings.TrimSuffix(id, "-community")
		folders[id] = folder
	}
	return folders
}

func (f changingFolder) file() string {
	return filepath.Join("..", "..", "..", "modules", "apps", f.module, "module.jsonc")
}

func (f changingFolder) of(version string) string {
	return f.parent + "/" + strings.Replace(f.folder, "%s", version, 1)
}

// silentPackageManager among the installed packages makes every list of packages fail.
const silentPackageManager = "no answer"

// restoreChangingFolders restores setup into appData. installed are the versions of the
// installed packages.
func restoreChangingFolders(t *testing.T, folder changingFolder, setup, appData string, installed map[string]string, flags ApplyFlags) *ApplyResult {
	t.Helper()
	t.Setenv("APPDATA", filepath.Join(appData, "Roaming"))
	if err := os.MkdirAll(appData, 0o700); err != nil {
		t.Fatal(err)
	}
	module, shipped := releasedModule(t, folder.file())
	for index, set := range shipped.Config.Sets {
		for number, generation := range set.Generations {
			module.Config.Sets[index].Generations[number].Fingerprint = generation.Fingerprint
		}
	}
	installConfigRestoreCommandCatalog(t, module, t.TempDir())
	computer := &mockDriver{installed: map[string]bool{}, versions: installed}
	for ref := range installed {
		computer.installed[ref] = true
	}
	if computer.installed[silentPackageManager] {
		computer.batchErr = errors.New("no answer")
	}
	flags.Manifest, flags.EnableRestore = setup, true
	var answer *ApplyResult
	withMockDriver(computer, func() {
		result, envErr := RunApply(flags)
		if envErr != nil {
			t.Fatalf("RunApply: %+v", envErr)
		}
		answer = result.(*ApplyResult)
	})
	return answer
}

// whatBecame gives what became of each saved version of the first config set: the version
// of the folder that it went into, or the reason why it stayed out.
func whatBecame(t *testing.T, result *ApplyResult) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, answer := range result.ConfigResolutions {
		if answer.ConfigSetID != result.ConfigResolutions[0].ConfigSetID {
			continue
		}
		became := string(answer.Status)
		if answer.Reason != nil {
			became = string(*answer.Reason)
		} else {
			for _, target := range answer.TargetCandidates {
				if target.ID == answer.TargetInstanceID {
					became = "-> " + target.RawVersion
				}
			}
		}
		got[answer.SourceInstance.RawVersion] = became
	}
	return got
}

func inventedHome(t *testing.T) {
	t.Helper()
	for _, name := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "ENDSTATE_ROOT", "ENDSTATE_STATE_ROOT"} {
		t.Setenv(name, t.TempDir())
	}
}

// savedChangingFolder saves the folders of both versions, each file with its version in it.
func savedChangingFolder(t *testing.T, folder changingFolder, without ...string) string {
	t.Helper()
	had := map[string]string{}
	for _, version := range []string{folder.older, folder.version} {
		for _, file := range folder.files {
			if !slices.Contains(without, file) {
				had[folder.of(version)+"/"+file] = version + " " + file
			}
		}
		for _, file := range folder.dropped {
			had[folder.of(version)+"/"+file] = "invented login"
		}
	}
	local, declared := releasedModule(t, folder.file())
	setup, behind := saveChangingFolders(t, local, declared, had)
	if setup == "" || len(behind) != 0 {
		t.Fatalf("setup %q, left out %v", setup, behind)
	}
	held := ""
	for file, content := range readTree(t, filepath.Dir(setup)) {
		if strings.Contains(content, "invented login") {
			t.Errorf("the save holds %s: %.80q", file, content)
		}
		held += content
	}
	for _, version := range []string{folder.older, folder.version} {
		if last := folder.files[len(folder.files)-1]; !strings.Contains(held, version+" "+last) {
			t.Errorf("the save does not hold %s of version %s", last, version)
		}
	}
	return setup
}

// Every shipped module that finds its folder brings the settings into the folder of the other
// computer, whatever version that is: those of the same version, else those of the newest. It
// leaves everything else alone, and a binary file goes into the same version only.
func TestShippedChangingFoldersComeBackInTheFolderOfTheOtherComputer(t *testing.T) {
	folders := shippedChangingFolders()
	catalog, err := modules.LoadCatalog(filepath.Join("..", "..", "..", "modules", "apps"))
	if err != nil {
		t.Fatal(err)
	}
	for id, module := range catalog {
		if module.Config == nil {
			continue
		}
		for _, detector := range module.Config.InstanceDetectors {
			if _, tested := folders[strings.TrimPrefix(id, "apps.")]; detector.Type == "path" && strings.HasSuffix(detector.VersionPattern, "$") && !tested {
				t.Errorf("%s finds the folder of each version, and no row brings it back", id)
			}
		}
	}
	for name, folder := range folders {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			setup := savedChangingFolder(t, folder)
			for there, gets := range map[string]string{folder.older: folder.older, folder.version: folder.version, folder.newer: folder.version} {
				appData := filepath.Join(t.TempDir(), "AppData")
				want := map[string]string{}
				for _, file := range folder.dropped {
					want[folder.of(there)+"/"+file] = "of this computer"
				}
				want[folder.of(there)+"/"+folder.files[0]] = "of this computer"
				writeTree(t, appData, want)
				for _, file := range folder.files {
					if there == gets || folder.binary == "" || !strings.HasPrefix(file, folder.binary) {
						want[folder.of(there)+"/"+file] = gets + " " + file
					}
				}
				for _, turn := range []string{"first", "again"} {
					answer := restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{})
					outcome := "complete"
					if there == folder.older || there == folder.newer && folder.binary != "" {
						outcome = "partial" // a newer version stayed out, or a binary file
					}
					if turn == "first" && answer.Outcome != outcome {
						t.Errorf("version %s: %s, want %s: %v", there, answer.Outcome, outcome, whatBecame(t, answer))
					}
					if got := readTree(t, appData); !maps.Equal(got, want) {
						t.Errorf("version %s, %s: the folder holds %v, want %v", there, turn, got, want)
					}
				}
			}
		})
	}
}

// The settings of IntelliJ IDEA Community come into the IntelliJ IDEA that replaced it, also
// beside older ones of Ultimate.
func TestShippedCommunitySettingsComeIntoIntelliJIDEA(t *testing.T) {
	community, idea := shippedChangingFolders()["intellij-idea-community"], shippedChangingFolders()["intellij-idea"]
	inventedHome(t)
	local, declared := releasedModule(t, idea.file())
	setup, _ := saveChangingFolders(t, local, declared, map[string]string{
		idea.of("2024.3") + "/options/editor.xml":      "of Ultimate",
		community.of("2025.2") + "/options/editor.xml": "of Community",
	})
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, map[string]string{idea.of("2026.1") + "/options/other.xml": "own"})
	result := restoreChangingFolders(t, idea, setup, appData, nil, ApplyFlags{})
	if got := readTree(t, appData); got[idea.of("2026.1")+"/options/editor.xml"] != "of Community" || len(got) != 2 || result.Outcome != "complete" {
		t.Errorf("%s, the folder holds %v", result.Outcome, got)
	}
}

// installedCLion says in setup that it installs CLion.
func installedCLion(t *testing.T, setup string) {
	t.Helper()
	data, err := os.ReadFile(setup)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(setup, []byte(strings.Replace(string(data), "Vendor.App", "JetBrains.CLion", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Settings without a folder say why: the app was not started yet, or the setup does not
// install it. Only the first makes the run partial, because only there a person must act.
func TestSettingsWithoutAFolderSayWhy(t *testing.T) {
	folders := shippedChangingFolders()
	const start, absent = string(planner.ReasonFirstStartNeeded), string(planner.ReasonAppNotInSetup)
	for name, test := range map[string]struct {
		app             string
		inSetup         bool
		installed       map[string]string
		preview, only   bool
		silent          bool // the package manager gives no answer
		reason, outcome string
	}{
		"installed, not started yet":          {app: "clion", inSetup: true, installed: map[string]string{"JetBrains.CLion": "2025.2.1"}, reason: start, outcome: "partial"},
		"the run installs it":                 {app: "clion", inSetup: true, reason: start, outcome: "partial"},
		"a preview of a run that installs it": {app: "clion", inSetup: true, preview: true, reason: start, outcome: "partial"},
		"installed, and not in the setup":     {app: "clion", installed: map[string]string{"JetBrains.CLion": "2025.2.1"}, reason: start, outcome: "partial"},
		"not in the setup":                    {app: "clion", reason: absent, outcome: "complete"},
		"a preview, and not in the setup":     {app: "clion", preview: true, reason: absent, outcome: "preview"},
		"an app without a package":            {app: "studio-one", reason: start, outcome: "partial"},
		"--only, installed":                   {app: "clion", inSetup: true, only: true, installed: map[string]string{"JetBrains.CLion": "2025.2.1"}, reason: start, outcome: "partial"},
		"--only, a preview, installed":        {app: "clion", inSetup: true, only: true, preview: true, installed: map[string]string{"JetBrains.CLion": "2025.2.1"}, reason: start, outcome: "partial"},
		"no answer from the package manager":  {app: "clion", silent: true, reason: string(planner.ReasonTargetNotDetected), outcome: "partial"},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			folder := folders[test.app]
			setup := savedChangingFolder(t, folder)
			if test.inSetup {
				installedCLion(t, setup)
			} else if test.installed == nil {
				test.installed = map[string]string{"Vendor.App": "1"}
			}
			appData := filepath.Join(t.TempDir(), "AppData")
			flags := ApplyFlags{DryRun: test.preview}
			if test.only {
				flags.Only = "apps." + test.app
			}
			if test.silent {
				test.installed = map[string]string{"Vendor.App": "1", silentPackageManager: ""}
			}
			result := restoreChangingFolders(t, folder, setup, appData, test.installed, flags)
			if got, want := whatBecame(t, result), map[string]string{folder.older: test.reason, folder.version: test.reason}; !maps.Equal(got, want) {
				t.Errorf("%v, want %v", got, want)
			}
			if result.Outcome != test.outcome {
				t.Errorf("outcome %s, want %s", result.Outcome, test.outcome)
			}
			for _, answer := range result.ConfigResolutions {
				if answer.Remediation == nil || !strings.Contains(*answer.Remediation, "--restore-filter apps."+test.app) {
					t.Errorf("remediation %v", answer.Remediation)
				}
			}
			if got := readTree(t, appData); len(got) != 0 {
				t.Errorf("wrote %v", got)
			}
		})
	}
}

// The version of the package decides between the folders of several versions.
func TestTheInstalledVersionDecidesBetweenFolders(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	installedCLion(t, setup)
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, map[string]string{folder.of("2023.1") + "/a": "a", folder.of("2026.1") + "/a": "a"})
	result := restoreChangingFolders(t, folder, setup, appData, map[string]string{"JetBrains.CLion": "2026.1.3"}, ApplyFlags{})
	if got, want := whatBecame(t, result), map[string]string{"2024.3": string(planner.ReasonOtherVersionChosen), "2025.2": "-> 2026.1"}; !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// Settings of another version go into the folder of the installed version, or into the one that
// is there when that version is not known, and the answer names both versions. When no folder
// belongs to the installed version, they wait for its first start, and the answer asks for it. A
// version that is older than every folder can be a build number, so it counts as not known.
func TestTheAnswerNamesTheFolderAndANewerInstalledVersion(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	for name, test := range map[string]struct {
		installed   string
		folders     []string
		asks, waits bool
	}{
		"newer than the folder":       {installed: "2026.1.3", folders: []string{"2023.1"}, asks: true, waits: true},
		"the version of the folder":   {installed: "2023.1.7", folders: []string{"2023.1"}},
		"older than the folder":       {installed: "2022.3.1", folders: []string{"2023.1"}},
		"a build number instead":      {installed: "261.22158.274", folders: []string{"2023.1"}},
		"between the two folders":     {installed: "2025.3.1", folders: []string{"2023.1", "2026.1"}, asks: true, waits: true},
		"newer than the same version": {installed: "2026.1.3", folders: []string{"2025.2"}, asks: true},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			setup := savedChangingFolder(t, folder)
			installedCLion(t, setup)
			appData := filepath.Join(t.TempDir(), "AppData")
			files := map[string]string{}
			for _, version := range test.folders {
				files[folder.of(version)+"/a"] = "a"
			}
			writeTree(t, appData, files)
			result := restoreChangingFolders(t, folder, setup, appData, map[string]string{"JetBrains.CLion": test.installed}, ApplyFlags{})
			said := ""
			for _, answer := range result.ConfigResolutions {
				said += answer.Message + "\n"
			}
			if !test.waits && slices.Equal(test.folders, []string{"2023.1"}) && !strings.Contains(said, "from version 2025.2, and the folder on this computer is from 2023.1.") {
				t.Errorf("the answer does not name both versions: %s", said)
			}
			if test.waits {
				const start = string(planner.ReasonFirstStartNeeded)
				if got, want := whatBecame(t, result), map[string]string{"2024.3": start, "2025.2": start}; !maps.Equal(got, want) || result.Outcome != "partial" {
					t.Errorf("%s: %v, want partial: %v", result.Outcome, got, want)
				}
				if got := readTree(t, appData); !maps.Equal(got, files) {
					t.Errorf("wrote into a folder that the installed app does not open: %v", got)
				}
				for _, answer := range result.ConfigResolutions {
					if answer.Remediation == nil || !strings.Contains(*answer.Remediation, "--restore-filter apps.clion") {
						t.Errorf("remediation %v", answer.Remediation)
					}
				}
			}
			if asks := strings.Contains(said, "no folder of the installed version "+test.installed+". Start the app once"); asks != test.asks ||
				!test.asks && strings.Contains(said, "Start the app once") {
				t.Errorf("asks for the first start: %t, want %t: %s", asks, test.asks, said)
			}
		})
	}
}

// The settings go back into the folder of their version, and the folder of the installed version
// gets nothing by itself. A row names that folder and the option for it, and the option works.
func TestTheEmptyFolderOfTheInstalledVersionIsNamed(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	for name, installed := range map[string]string{"known": "2026.1.3", "unknown": ""} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			setup := savedChangingFolder(t, folder)
			installedCLion(t, setup)
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, map[string]string{folder.of("2025.2") + "/a": "a", folder.of("2026.1") + "/a": "a"})
			versions := map[string]string{"JetBrains.CLion": installed}
			result := restoreChangingFolders(t, folder, setup, appData, versions, ApplyFlags{})
			if got := whatBecame(t, result); got["2025.2"] != "-> 2025.2" {
				t.Errorf("%v", got)
			}
			if got := readTree(t, filepath.Join(appData, folder.of("2026.1"))); len(got) != 1 {
				t.Errorf("wrote into the folder of the installed version: %v", got)
			}
			said := ""
			for _, answer := range result.ConfigResolutions {
				if answer.TargetInstanceID != "" && answer.Status == planner.StatusRestored && answer.Remediation != nil {
					said += *answer.Remediation + "\n"
				}
			}
			option := regexp.MustCompile(`--restore-target (\S+=[^\s.,]+)`).FindStringSubmatch(said)
			if option == nil {
				t.Fatalf("no row gives the option for the folder of 2026.1: %q", said)
			}
			withMockDriver(&mockDriver{installed: map[string]bool{"JetBrains.CLion": true}, versions: versions}, func() {
				raw, envErr := RunVerify(VerifyFlags{Manifest: setup})
				if envErr != nil {
					t.Fatalf("RunVerify: %+v", envErr)
				}
				checked := raw.(*VerifyResult).Results
				if !slices.ContainsFunc(checked, func(item VerifyItem) bool { return strings.Contains(item.Message, option[0]) }) {
					t.Errorf("verify does not name the empty folder: %+v", checked)
				}
			})
			result = restoreChangingFolders(t, folder, setup, appData, versions, ApplyFlags{RestoreTargets: []string{option[1]}})
			if got := whatBecame(t, result); got["2025.2"] != "-> 2026.1" {
				t.Errorf("with %s: %v", option[0], got)
			}
		})
	}
}

// The engine never knows the installed version of an app without a package. When only the folder
// of an older version is there, the settings go into it, and the answer says what a person does
// who uses a newer version. The run is complete.
func TestAnOlderFolderAsksWhetherANewerAppIsInUse(t *testing.T) {
	const sentence = "If you use a newer version, start it once and close it. Then restore again."
	folder := shippedChangingFolders()["after-effects"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, map[string]string{folder.of("8.0") + "/a": "a"})
	versions := map[string]string{"Vendor.App": "1"}
	result := restoreChangingFolders(t, folder, setup, appData, versions, ApplyFlags{})
	if got := whatBecame(t, result); got[folder.version] != "-> 8.0" || result.Outcome != "complete" {
		t.Errorf("%s: %v", result.Outcome, got)
	}
	for _, answer := range result.ConfigResolutions {
		written := answer.SourceInstance.RawVersion == folder.version
		if says := answer.Remediation != nil && strings.Contains(*answer.Remediation, sentence); says != written {
			t.Errorf("the row of %s asks %t, want %t", answer.SourceInstance.RawVersion, says, written)
		}
	}
	withMockDriver(&mockDriver{installed: map[string]bool{"Vendor.App": true}, versions: versions}, func() {
		raw, envErr := RunVerify(VerifyFlags{Manifest: setup})
		if envErr != nil {
			t.Fatalf("RunVerify: %+v", envErr)
		}
		checked := raw.(*VerifyResult).Results
		if !slices.ContainsFunc(checked, func(item VerifyItem) bool { return strings.Contains(item.Message, ". "+sentence) }) {
			t.Errorf("verify does not ask: %+v", checked)
		}
	})
}

// The folder of an old version that was left behind gets nothing while the folder of the
// installed version is there.
func TestALeftoverFolderGetsNoSettings(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	installedCLion(t, setup)
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, map[string]string{folder.of("2023.1") + "/a": "a", folder.of(folder.older) + "/a": "a"})
	result := restoreChangingFolders(t, folder, setup, appData, map[string]string{"JetBrains.CLion": folder.older + ".1"}, ApplyFlags{})
	want := map[string]string{folder.older: "-> " + folder.older, folder.version: string(planner.ReasonOtherVersionChosen)}
	if got := whatBecame(t, result); !maps.Equal(got, want) || result.Outcome != "partial" {
		t.Errorf("%s: %v, want partial: %v", result.Outcome, got, want)
	}
	if got := readTree(t, filepath.Join(appData, folder.of("2023.1"))); len(got) != 1 {
		t.Errorf("wrote into the leftover folder: %v", got)
	}
}

// A restore that cannot tell the folder writes nothing and says what a person can do.
func TestShippedChangingFoldersAreNotGuessed(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	for name, test := range map[string]struct {
		folders []string
		link    string // a folder that is a link to a folder outside
		file    string // a file with the name of a folder
		reason  planner.ResolutionReason
		said    string
		into    string // the folder that got the settings
	}{
		"a preview and a backup":     {folders: []string{"CLion2026.1-EAP", "CLion2025.2-backup", "CLionNova", "CLion"}, reason: planner.ReasonFirstStartNeeded, said: "Start the application once"},
		"a file with the name":       {file: "CLion2026.1"},
		"two other versions":         {folders: []string{"CLion2023.3", "CLion2026.1"}, reason: planner.ReasonAmbiguousTargetInstance, said: "--restore-target"},
		"the same version of two":    {folders: []string{"CLion2025.2", "CLion2026.1"}, into: "CLion2025.2"},
		"a link to a folder outside": {link: "CLion2025.2"},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			setup := savedChangingFolder(t, folder)
			installedCLion(t, setup)
			dir := t.TempDir()
			appData, outside := filepath.Join(dir, "AppData"), filepath.Join(dir, "outside")
			for _, made := range append([]string{""}, test.folders...) {
				if err := os.MkdirAll(filepath.Join(appData, "Roaming", "JetBrains", made), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(outside, 0o700); err != nil {
				t.Fatal(err)
			}
			if test.file != "" {
				writeTree(t, appData, map[string]string{"Roaming/JetBrains/" + test.file: "a file"})
			}
			if test.link != "" {
				if err := os.Symlink(outside, filepath.Join(appData, "Roaming", "JetBrains", test.link)); err != nil {
					if runtime.GOOS == "windows" {
						t.Skipf("this account cannot make a link: %v", err)
					}
					t.Fatal(err)
				}
			}
			result := restoreChangingFolders(t, folder, setup, appData, map[string]string{"JetBrains.CLion": ""}, ApplyFlags{})
			if test.into != "" {
				if got := whatBecame(t, result); got[folder.version] != "-> "+folder.version || len(readTree(t, filepath.Join(appData, "Roaming", "JetBrains", test.into))) != len(folder.files) {
					t.Errorf("%v", got)
				}
				return
			}
			for _, answer := range result.ConfigResolutions {
				if answer.Status == planner.StatusRestored || answer.Remediation == nil {
					t.Fatalf("%s: %s", answer.Status, answer.Message)
				}
				if test.reason != "" && (answer.Reason == nil || *answer.Reason != test.reason || !strings.Contains(*answer.Remediation, test.said)) {
					t.Errorf("reason %v, remediation %q", *answer.Reason, *answer.Remediation)
				}
			}
			if test.link != "" {
				if err := os.Remove(filepath.Join(appData, "Roaming", "JetBrains", test.link)); err != nil {
					t.Fatal(err)
				}
			}
			wrote := readTree(t, dir)
			delete(wrote, "AppData/Roaming/JetBrains/"+test.file)
			if len(wrote) != 0 {
				t.Errorf("wrote %v", wrote)
			}
		})
	}
}

// The two editions of PyCharm keep their settings side by side in folders whose names begin
// alike. Neither module reads or writes the folder of the other one.
func TestShippedPyCharmEditionsNeverShareAFolder(t *testing.T) {
	folders := shippedChangingFolders()
	for id, other := range map[string]string{"pycharm": "pycharm-professional", "pycharm-professional": "pycharm"} {
		t.Run(id, func(t *testing.T) {
			inventedHome(t)
			local, declared := releasedModule(t, folders[id].file())
			ofTheOther := map[string]string{}
			for _, version := range []string{"2024.3", "2026.1"} {
				ofTheOther[folders[other].of(version)+"/options/editor.xml"] = "of the other edition"
			}
			if setup, behind := saveChangingFolders(t, local, declared, ofTheOther); setup != "" || len(behind) != 0 {
				t.Errorf("a save took the folder of the other edition, or named it: %v", behind)
			}
			setup := savedChangingFolder(t, folders[id])
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, ofTheOther)
			restoreChangingFolders(t, folders[id], setup, appData, nil, ApplyFlags{})
			if got := readTree(t, appData); !maps.Equal(got, ofTheOther) {
				t.Errorf("a restore wrote %v", got)
			}
		})
	}
}

// A person names the folder when several are there, and a version other than the one that the
// engine chose. The answer has the option for it. What a person chose makes no run partial.
func TestShippedChangingFolderIsChosenByHand(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	const other = string(planner.ReasonOtherVersionChosen)
	for name, test := range map[string]struct {
		folders         []string
		before          map[string]string
		version, folder string // what the person chooses
		after           map[string]string
	}{
		"one of two folders": {folders: []string{"2023.3", "2026.1"}, version: "2025.2", folder: "2026.1",
			before: map[string]string{"2024.3": string(planner.ReasonAmbiguousTargetInstance), "2025.2": string(planner.ReasonAmbiguousTargetInstance)},
			after:  map[string]string{"2024.3": other, "2025.2": "-> 2026.1"}},
		"the older version": {folders: []string{"2026.1"}, version: "2024.3", folder: "2026.1",
			before: map[string]string{"2024.3": other, "2025.2": "-> 2026.1"},
			after:  map[string]string{"2024.3": "-> 2026.1", "2025.2": other}},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			// A save without the file that the check of the module names comes back too.
			setup := savedChangingFolder(t, folder, "options/editor.xml")
			appData, there := filepath.Join(t.TempDir(), "AppData"), map[string]string{}
			for _, version := range test.folders {
				there[folder.of(version)+"/a"] = "a"
			}
			writeTree(t, appData, there)
			preview := restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{DryRun: true})
			if got := whatBecame(t, preview); !maps.Equal(got, test.before) {
				t.Fatalf("%v, want %v", got, test.before)
			}
			choice := ""
			for _, answer := range preview.ConfigResolutions {
				for _, target := range answer.TargetCandidates {
					if answer.SourceInstance.RawVersion == test.version && target.RawVersion == test.folder {
						choice = answer.CaptureID + "=" + target.ID
					}
				}
				if test.before[test.version] == other && answer.SourceInstance.RawVersion == test.version && !strings.Contains(*answer.Remediation, "--restore-target "+choice) {
					t.Errorf("the answer does not give the option: %s", *answer.Remediation)
				}
			}
			result := restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{RestoreTargets: []string{choice}})
			if got := whatBecame(t, result); !maps.Equal(got, test.after) || result.Outcome != "complete" {
				t.Fatalf("%s, %v, want %v", result.Outcome, got, test.after)
			}
			got := readTree(t, appData)
			if len(got) != len(folder.files)-1+len(test.folders) || got[folder.of(test.folder)+"/options/laf.xml"] != test.version+" options/laf.xml" {
				t.Errorf("wrote %v", got)
			}
		})
	}
}

// A client takes the modules that it offers from the config-set rows: one row for each saved
// version, each with the module and a captureId of its own. A filter selects all of them.
func TestEachSavedVersionHasARowWithItsModule(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	for name, test := range map[string]struct {
		flags    ApplyFlags
		selected bool
	}{
		"a preview":                  {ApplyFlags{DryRun: true}, true},
		"a real run":                 {ApplyFlags{}, true},
		"a filter of the module":     {ApplyFlags{DryRun: true, RestoreFilter: "apps.clion"}, true},
		"a filter of another module": {ApplyFlags{DryRun: true, RestoreFilter: "apps.other"}, false},
		"--only with the module":     {ApplyFlags{DryRun: true, Only: "apps.clion"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			setup := savedChangingFolder(t, folder)
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, map[string]string{folder.of("2025.2") + "/a": "a"})
			loaded := loadPlacementCatalogFn
			t.Cleanup(func() { loadPlacementCatalogFn = loaded })
			loadPlacementCatalogFn = func(root string) (map[string]*modules.Module, error) { return loadModuleCatalogFn(root) }
			applied := restoreChangingFolders(t, folder, setup, appData, nil, test.flags).RestoreEntries
			for _, row := range applied {
				if row.Selected == nil || *row.Selected != test.selected {
					t.Errorf("selected is not %v: %+v", test.selected, row)
				}
			}
			withMockDriver(&mockDriver{}, func() {
				plan, envErr := RunPlan(PlanFlags{Manifest: setup})
				if envErr != nil {
					t.Fatalf("RunPlan: %+v", envErr)
				}
				restored, envErr := RunRestore(RestoreFlags{Manifest: setup, EnableRestore: true, DryRun: true})
				if envErr != nil {
					t.Fatalf("RunRestore: %+v", envErr)
				}
				for command, rows := range map[string][]RestoreEntryRow{"apply": applied, "plan": plan.(*PlanResult).RestoreEntries, "restore": restored.(*RestoreData).RestoreEntries} {
					captures := map[string]bool{}
					for _, row := range rows {
						if row.Type == rowConfigSet && row.Module == "apps.clion" && row.CaptureID != "" {
							captures[row.CaptureID] = true
						}
					}
					if len(rows) != 2 || len(captures) != 2 {
						t.Errorf("%s does not name the module on a row of each saved version: %+v", command, rows)
					}
				}
			})
		})
	}
}

// A person who moved the folder above the version folders to another drive and left a link
// gets the settings into the real place, and an undo leaves the link and the other files.
func TestSettingsComeBackThroughALinkedParentFolder(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	appData, drive := filepath.Join(t.TempDir(), "AppData"), filepath.Join(t.TempDir(), "drive")
	writeTree(t, drive, map[string]string{"CLion2025.2/options/editor.xml": "own", "CLion2025.2/port": "own"})
	link := filepath.Join(appData, filepath.FromSlash(folder.parent))
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(drive, link); err != nil {
		t.Skipf("this account cannot make links: %v", err)
	}
	result := restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{})
	if got := whatBecame(t, result); got["2025.2"] != "-> 2025.2" {
		t.Fatalf("%v", got)
	}
	if got := readTree(t, drive); got["CLion2025.2/options/editor.xml"] != "2025.2 options/editor.xml" || got["CLion2025.2/port"] != "own" {
		t.Errorf("the other drive has %v", got)
	}
	if _, envErr := RunRevert(RevertFlags{}); envErr != nil {
		t.Fatalf("RunRevert: %+v", envErr)
	}
	if got := readTree(t, drive); got["CLion2025.2/options/editor.xml"] != "own" || got["CLion2025.2/port"] != "own" || got["CLion2025.2/options/laf.xml"] != "" {
		t.Errorf("after the undo the other drive has %v", got)
	}
	if place, err := os.Readlink(link); err != nil || place != drive {
		t.Errorf("the link leads to %q, %v", place, err)
	}
}

// Each undo takes back one run: first the choice of a person, then the restore of two versions
// before it. Every file is as it was, byte for byte.
func TestTwoUndosTakeBackAChoiceAndTheRestoreBeforeIt(t *testing.T) {
	folder := shippedChangingFolders()["clion"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	appData := filepath.Join(t.TempDir(), "AppData")
	writeTree(t, appData, map[string]string{
		folder.of("2024.3") + "/options/editor.xml": "own of 2024.3", folder.of("2024.3") + "/port": "own",
		folder.of("2025.2") + "/options/editor.xml": "own of 2025.2", folder.of("2025.2") + "/keymaps/Own.xml": "own",
	})
	before := readTree(t, appData)

	result := restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{})
	if got, want := whatBecame(t, result), map[string]string{"2024.3": "-> 2024.3", "2025.2": "-> 2025.2"}; !maps.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	restored := readTree(t, appData)

	choice, into := "", ""
	for _, answer := range result.ConfigResolutions {
		switch answer.SourceInstance.RawVersion {
		case "2024.3":
			choice = answer.CaptureID
		case "2025.2":
			into = answer.TargetInstanceID
		}
	}
	result = restoreChangingFolders(t, folder, setup, appData, nil, ApplyFlags{RestoreTargets: []string{choice + "=" + into}})
	if got, want := whatBecame(t, result), map[string]string{"2024.3": "-> 2025.2", "2025.2": string(planner.ReasonOtherVersionChosen)}; !maps.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := readTree(t, appData); got[folder.of("2025.2")+"/options/editor.xml"] != "2024.3 options/editor.xml" {
		t.Fatalf("the choice did not write: %v", got)
	}

	for _, want := range []map[string]string{restored, before} {
		if _, envErr := RunRevert(RevertFlags{}); envErr != nil {
			t.Fatalf("RunRevert: %+v", envErr)
		}
		if got := readTree(t, appData); !maps.Equal(got, want) {
			t.Errorf("after the undo: %v, want %v", got, want)
		}
	}
}

// The earlier name of a module still names it, in each option that takes one.
func TestTheEarlierNameOfAModuleStillNamesIt(t *testing.T) {
	folder := shippedChangingFolders()["intellij-idea"]
	inventedHome(t)
	setup := savedChangingFolder(t, folder)
	for name, flags := range map[string]ApplyFlags{
		"restore filter":       {RestoreFilter: "apps.intellij-idea-ultimate"},
		"restore filter, bare": {RestoreFilter: "intellij-idea-ultimate"},
		"only":                 {Only: "apps.intellij-idea-ultimate"},
	} {
		t.Run(name, func(t *testing.T) {
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, map[string]string{folder.of("2025.2") + "/a": "a"})
			result := restoreChangingFolders(t, folder, setup, appData, nil, flags)
			if got := whatBecame(t, result); got["2025.2"] != "-> 2025.2" || len(result.Warnings) != 0 {
				t.Errorf("%v, warnings %v", got, result.Warnings)
			}
		})
	}
	if got := parseCaptureOnly("apps.intellij-idea-ultimate,apps.intellij-idea", []string{"apps"}).moduleIDs; !slices.Equal(got, []string{"apps.intellij-idea"}) {
		t.Errorf("a save takes %v", got)
	}
	if got := unknownRestoreFilterModules("apps.intellij-idea-ultimate, intellij-idea-ultimate", catalogOf(t)); len(got) != 0 {
		t.Errorf("not known: %v", got)
	}
}

// A save of an earlier release names the folder of one version. It comes back into that
// folder, also when the computer has the folder of a newer version, and also when a person
// names the module.
func TestAReleasedSaveOfPyCharmComesBackIntoItsFolder(t *testing.T) {
	// What an entry of each release has, and what it brings
	releases := map[string]map[string]string{
		"2.38.1": {"options": "options/editor.xml", "keymaps": "keymaps/Mine.xml"},
		"2.39.0": {
			"options/editor.xml": "", "options/editor-font.xml": "", "options/console-font.xml": "", "options/ui.lnf.xml": "", "options/laf.xml": "",
			"options/colors.scheme.xml": "", "options/code.style.schemes.xml": "", "options/windows/keymap.xml": "", "options/customization.xml": "", "options/postfixTemplates.xml": "",
			"keymaps": "keymaps/Mine.xml", "colors": "colors/Mine.icls", "codestyles": "codestyles/Mine.xml", "fileTemplates": "fileTemplates/Mine.py",
			"templates": "templates/Mine.xml", "inspection": "inspection/Mine.xml", "disabled_plugins.txt": "",
		},
	}
	for name, filter := range map[string]string{"2.38.1": "", "2.38.1 with a filter": "apps.pycharm-professional", "2.39.0": "", "2.39.0 with a filter": "apps.pycharm-professional"} {
		t.Run(name, func(t *testing.T) {
			release, _, _ := strings.Cut(name, " ")
			inventedHome(t)
			appData := filepath.Join(computerOf(t, "windows"), "AppData")
			catalog, root := catalogOf(t), t.TempDir()
			originalCatalog, originalRoot := loadPlacementCatalogFn, resolveRepoRootFn
			t.Cleanup(func() { loadPlacementCatalogFn, resolveRepoRootFn = originalCatalog, originalRoot })
			loadPlacementCatalogFn = func(string) (map[string]*modules.Module, error) { return catalog, nil }
			resolveRepoRootFn = func() string { return root }

			const newer, own = "Roaming/JetBrains/PyCharm2026.2/options/editor.xml", "own"
			entries, saved, want := []string{}, map[string]string{}, map[string]string{newer: own}
			for place, brings := range releases[release] {
				source, target := path.Base(place), placesOf(`%APPDATA%\JetBrains\PyCharm2026.1\`+strings.ReplaceAll(place, "/", `\`))
				entries = append(entries, `{ "type": "copy", "source": "./configs/pycharm-professional/`+source+`", "target": `+strconv.Quote(target)+
					`, "backup": true, "optional": true, "fromModule": "apps.pycharm-professional" }`)
				if brings == "" {
					brings = place
				} else {
					source = brings
				}
				saved["configs/pycharm-professional/"+source] = "saved " + place
				want["Roaming/JetBrains/PyCharm2026.1/"+brings] = "saved " + place
			}
			setup := writeTempManifest(t, `{ "version": 1, "name": "earlier", "apps": [], "restore": [`+strings.Join(entries, ",\n")+`] }`)
			writeTree(t, filepath.Dir(setup), saved)
			writeTree(t, appData, map[string]string{newer: own})
			withMockDriver(&mockDriver{}, func() {
				if _, envErr := RunApply(ApplyFlags{Manifest: setup, EnableRestore: true, RestoreFilter: filter}); envErr != nil {
					t.Fatalf("RunApply: %+v", envErr)
				}
			})
			if got := readTree(t, appData); !maps.Equal(got, want) {
				t.Errorf("the computer has %v, want %v", got, want)
			}
		})
	}
}

// The answer of a save names a version that the module does not describe, and says why
// nothing was saved. Several versions are no reason: all of them are saved.
func TestTheAnswerNamesTheVersionThatStayedBehind(t *testing.T) {
	many := map[string]string{}
	for index := range 65 {
		many["Roaming/JetBrains/CLion"+strconv.Itoa(2000+index)+".1/options/editor.xml"] = "{}"
	}
	for name, test := range map[string]struct {
		module         string
		files          map[string]string
		status, reason string
		names          []string
	}{
		"two versions": {"clion", map[string]string{"Roaming/JetBrains/CLion2025.2/options/editor.xml": "a", "Roaming/JetBrains/CLion2026.1/options/editor.xml": "b"},
			"captured", "", nil},
		"one version": {"clion", map[string]string{"Roaming/JetBrains/CLion2026.1/options/editor.xml": "b"}, "captured", "", nil},
		"a version that the module does not describe": {"studio-one", map[string]string{"Roaming/PreSonus/Studio One 7/MusicDevices.settings": "a", "Roaming/PreSonus/Studio One 8/MusicDevices.settings": "b"},
			"captured", bundle.CaptureReasonVersionNotSupported, []string{"version \"8\""}},
		"too many folders": {"clion", many, "skipped", bundle.CaptureReasonFailed, []string{"too many folders"}},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, test.files)
			t.Setenv("APPDATA", filepath.Join(appData, "Roaming"))
			// The invented computer has no list of packages, so the module matches by its folder.
			data, err := os.ReadFile(filepath.Join("..", "..", "..", "modules", "apps", test.module, "module.jsonc"))
			if err != nil {
				t.Fatal(err)
			}
			writeTree(t, appData, map[string]string{"module.jsonc": strings.Replace(string(data), `"exe": ["clion64.exe"]`, `"pathExists": ["%APPDATA%\\JetBrains"]`, 1)})
			module, _ := releasedModule(t, filepath.Join(appData, "module.jsonc"))
			entries, got := captureModules(t, CaptureFlags{}, module)
			wantEntry(t, entries[module.ID], test.status, test.reason)
			if failed := test.reason == bundle.CaptureReasonFailed; (len(got.ConfigsCaptureErrors) > 0) != failed {
				t.Errorf("errors %v", got.ConfigsCaptureErrors)
			}
			said := ""
			for _, diagnostic := range got.ConfigCapture.Diagnostics {
				said += diagnostic.Detail
			}
			for _, word := range test.names {
				if !strings.Contains(said, word) {
					t.Errorf("the answer does not name %s: %s", word, said)
				}
			}
		})
	}
}

// An installed app whose folder nothing fits is in the answer, as every other installed app
// is. An app of which nothing is there is not.
func TestAnInstalledAppWithoutAFittingFolderStaysInTheAnswer(t *testing.T) {
	const ref = "JetBrains.CLion"
	for name, test := range map[string]struct {
		installed bool
		files     map[string]string
		reason    string // "" when the app has no entry
	}{
		"only a backup folder": {true, map[string]string{"Roaming/JetBrains/CLion2026.1-backup/options/editor.xml": "a"}, bundle.CaptureReasonNotFound},
		"no folder":            {true, nil, bundle.CaptureReasonNotFound},
		"no app":               {false, map[string]string{"Roaming/JetBrains/CLion2026.1-backup/options/editor.xml": "a"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			inventedHome(t)
			appData := filepath.Join(t.TempDir(), "AppData")
			writeTree(t, appData, test.files)
			t.Setenv("APPDATA", filepath.Join(appData, "Roaming"))
			module, _ := releasedModule(t, filepath.Join("..", "..", "..", "modules", "apps", "clion", "module.jsonc"))
			withCaptureCatalogLoader(t, map[string]*modules.Module{module.ID: module}, nil)
			setup := writeCaptureInputManifest(t, t.TempDir())
			got, err := finalizeCaptureConfig(captureConfigFinalizeRequest{
				Flags: CaptureFlags{Out: setup}, ManifestPath: setup,
				Apps: []manifest.App{{ID: "clion", Refs: map[string]string{"windows": ref}, Driver: "winget", Installed: test.installed}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if test.reason == "" {
				if len(got.ConfigModules) != 0 || len(got.ConfigModuleMap) != 0 {
					t.Errorf("the answer names an app that is not there: %+v %v", got.ConfigModules, got.ConfigModuleMap)
				}
				return
			}
			if len(got.ConfigModules) != 1 {
				t.Fatalf("%d entries, want 1", len(got.ConfigModules))
			}
			wantEntry(t, got.ConfigModules[0], "skipped", test.reason)
			if got.ConfigModuleMap[ref] != module.ID {
				t.Errorf("configModuleMap %v does not have %s", got.ConfigModuleMap, ref)
			}
		})
	}
}
