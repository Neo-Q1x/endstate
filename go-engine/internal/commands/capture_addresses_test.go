// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/discovery"
	"github.com/Artexis10/endstate/go-engine/internal/events"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
	"github.com/Artexis10/endstate/go-engine/internal/provision"
	"github.com/Artexis10/endstate/go-engine/internal/realizer"
)

const addressWithLogin = "git+https://user:sample-word@example.com/owner/tool?rev=0123456789abcdef0123456789abcdef01234567#default"

// noLoginIn fails when the written setup file or the answer has the login, and gives the
// warnings about addresses back.
func noLoginIn(t *testing.T, out string, result interface{}) []CommandWarning {
	t.Helper()
	written := readCaptureManifestBytes(t, out)
	answered, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(written)+string(answered), "sample-word") {
		t.Errorf("the login is in the capture:\n%s\n%s", written, answered)
	}
	var warnings []CommandWarning
	for _, warning := range result.(*CaptureResult).Warnings {
		if warning.Code == "input_provenance_unavailable" {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

func TestCaptureLeavesOutAPackageWhoseAddressHoldsALogin(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.jsonc")
	set := nixSet("ripgrep")
	set.Elements["tool"] = realizer.Element{Name: addressWithLogin}
	fr := &fakeRealizer{currentSet: set}
	var emitted bytes.Buffer
	withFakeGenerations(nil, nil, func() {
		result, failure := runCaptureRealizer(CaptureFlags{Out: out}, fr, events.NewEmitterWithWriter("capture-1", true, &emitted))
		if failure != nil {
			t.Fatal(failure)
		}
		warnings := noLoginIn(t, out, result)
		if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "tool") {
			t.Errorf("warnings = %+v", warnings)
		}
	})
	if !strings.Contains(emitted.String(), "ripgrep") || strings.Contains(emitted.String(), "sample-word") {
		t.Errorf("events = %s", emitted.String())
	}
	if apps := readCapturedManifest(t, out).Apps; len(apps) != 1 || apps[0].ID != "ripgrep" {
		t.Errorf("apps = %+v", apps)
	}
}

// What an earlier capture wrote is written again by --update, so it is looked at as well.
func TestCaptureUpdateLeavesOutAnEarlierAddressWithALogin(t *testing.T) {
	dir := t.TempDir()
	existing, out := filepath.Join(dir, "existing.jsonc"), filepath.Join(dir, "out.jsonc")
	earlier := fmt.Sprintf(`{"version":1,"name":"box","apps":[{"id":"tool","refs":{%q:%q}},{"id":"kept","refs":{%q:"kept"}}],"homeManager":{"flake":%q}}`,
		runtime.GOOS, addressWithLogin, runtime.GOOS, addressWithLogin)
	if err := os.WriteFile(existing, []byte(earlier), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := CaptureFlags{Out: out, Update: true, Manifest: existing}
	fr := &fakeRealizer{currentSet: nixSet("ripgrep")}
	withFakeGenerations([]*provision.Generation{pkgGen()}, nil, func() {
		result, failure := runCaptureRealizer(flags, fr, noopEmitter())
		if failure != nil {
			t.Fatal(failure)
		}
		if warnings := noLoginIn(t, out, result); len(warnings) != 2 {
			t.Errorf("want a warning for the package and one for Home Manager: %+v", warnings)
		}
	})
	mf := readCapturedManifest(t, out)
	if len(mf.Apps) != 2 || mf.HomeManager != nil {
		t.Errorf("manifest = %+v", mf)
	}

	orig := newRealizerFn
	newRealizerFn = func() (realizer.Realizer, error) { return nil, ErrNoRealizer }
	defer func() { newRealizerFn = orig }()
	withMockSnapshot(sampleApps(), nil, func() {
		noopDisplayNames(func() {
			emptyCatalog(func() {
				result, failure := RunCapture(flags)
				if failure != nil {
					t.Fatal(failure)
				}
				if warnings := noLoginIn(t, out, result); len(warnings) != 1 {
					t.Errorf("warnings = %+v", warnings)
				}
			})
		})
	})
}

// With --only, the rest of the earlier save stays, and the same rule holds for it. Each warning is about
// what is in neither the new save nor its Home Manager part.
func TestCaptureUpdateWithOnlyLeavesOutAnEarlierAddress(t *testing.T) {
	existing, out := filepath.Join(t.TempDir(), "existing.jsonc"), filepath.Join(t.TempDir(), "out.jsonc")
	earlier := fmt.Sprintf(`{"version":1,"name":"box","apps":[{"id":"tool","refs":{%q:%q}},{"id":"kept","refs":{%q:"kept"}}],"homeManager":{"flake":%q}}`,
		runtime.GOOS, addressWithLogin, runtime.GOOS, addressWithLogin)
	if err := os.WriteFile(existing, []byte(earlier), 0o600); err != nil {
		t.Fatal(err)
	}
	withFakeGenerations([]*provision.Generation{pkgGen()}, nil, func() {
		result, failure := runCaptureRealizer(CaptureFlags{Out: out, Update: true, Manifest: existing, Only: "ripgrep"}, &fakeRealizer{currentSet: nixSet("ripgrep")}, noopEmitter())
		if failure != nil {
			t.Fatal(failure)
		}
		if warnings := noLoginIn(t, out, result); len(warnings) != 2 {
			t.Errorf("want a warning for the package and one for Home Manager: %+v", warnings)
		}
	})
	if mf := readCapturedManifest(t, out); len(mf.Apps) != 2 || mf.HomeManager != nil {
		t.Errorf("manifest = %+v", mf)
	}
}

func TestTheHomeManagerPartOfANewSave(t *testing.T) {
	useShippedCatalogue(t)
	const clean, login = "https://example.com/theme", "https://user:sample-word@example.com/theme"
	programs := func(pairs ...string) *manifest.HomeManagerConfig {
		all := map[string]any{}
		for i := 0; i < len(pairs); i += 2 {
			all[pairs[i]] = map[string]any{"theme": pairs[i+1]}
		}
		return &manifest.HomeManagerConfig{Settings: &manifest.HomeManagerSettings{Programs: all}}
	}
	flake := func(address string) *manifest.HomeManagerConfig { return &manifest.HomeManagerConfig{Flake: address} }
	secret := programs("atuin", clean)
	secret.Secrets = []manifest.HomeManagerSecret{{Name: "EXAMPLE", Path: login}}
	for name, tc := range map[string]struct {
		all          bool // without --only
		earlier, now *manifest.HomeManagerConfig
		want         string // the flake, or each program with its theme
		left         string // what the warning about a login names
	}{
		"the earlier address":                  {earlier: flake(login), left: "configuration"},
		"the earlier address, and the program": {earlier: flake(login), now: programs("alacritty", clean), want: "alacritty=" + clean, left: "configuration"},
		"an earlier secret":                    {earlier: secret, now: programs("alacritty", clean), want: "alacritty=" + clean, left: "configuration"},
		"only the address of now":              {earlier: flake("github:example/dots"), now: flake(login), want: "github:example/dots"},
		"another program":                      {earlier: programs("atuin", login, "alacritty", "old"), now: programs("alacritty", clean), want: "alacritty=" + clean, left: "programs.atuin"},
		"the program before":                   {earlier: programs("atuin", clean, "alacritty", login), now: programs("alacritty", clean), want: "alacritty=" + clean + " atuin=" + clean},
		"the program now":                      {earlier: programs("atuin", clean, "alacritty", clean), now: programs("alacritty", login), want: "atuin=" + clean, left: "programs.alacritty"},
		"another program now":                  {earlier: programs("atuin", clean), now: programs("atuin", login, "alacritty", clean), want: "alacritty=" + clean + " atuin=" + clean},
		"no earlier part":                      {now: programs("atuin", clean, "alacritty", login), left: "programs.alacritty"},
		"everything":                           {all: true, now: programs("atuin", login, "alacritty", clean), want: "alacritty=" + clean, left: "programs.atuin"},
	} {
		generations := []*provision.Generation{pkgGen()}
		if tc.now != nil {
			generations = append(generations, &provision.Generation{HomeManager: &provision.HomeGenRef{Flake: tc.now.Flake, Settings: tc.now.Settings, Generation: 1}})
		}
		withFakeGenerations(generations, nil, func() {
			selection := captureSelection{appIDs: []string{"alacritty"}}
			if tc.all {
				selection = captureSelection{}
			}
			home, warnings := captureHomeManager(&CaptureFlags{}, nil, !tc.all, tc.earlier, selection)
			got := ""
			if home != nil {
				got = home.Flake
			}
			if home != nil && home.Settings != nil {
				var parts []string
				for program, value := range home.Settings.Programs {
					parts = append(parts, program+"="+fmt.Sprint(value.(map[string]any)["theme"]))
				}
				slices.Sort(parts)
				got = strings.Join(parts, " ")
			}
			var left []string
			for _, warning := range warnings {
				if warning.Code == "input_provenance_unavailable" {
					left = append(left, warning.Message)
				}
			}
			if got != tc.want || (tc.left == "") != (len(left) == 0) || len(left) > 1 || len(left) == 1 && !strings.Contains(left[0], tc.left+" ") {
				t.Errorf("%s: %q, %q; want %q and a warning about %q", name, got, left, tc.want, tc.left)
			}
		})
	}
}

func TestCaptureRecoversNoHomeManagerAddressWithALogin(t *testing.T) {
	out := filepath.Join(t.TempDir(), "hm.jsonc")
	fr := &fakeRealizer{currentSet: nixSet("ripgrep")}
	fr.homeObservation = realizer.HomeObservation{Present: true, Generation: 3, ActivationOutput: "/nix/store/legacy-home-output"}
	withFakeGenerations([]*provision.Generation{hmGen(addressWithLogin, 3)}, nil, func() {
		result, failure := runCaptureRealizer(CaptureFlags{Out: out}, fr, noopEmitter())
		if failure != nil {
			t.Fatal(failure)
		}
		if warnings := noLoginIn(t, out, result); len(warnings) != 1 || !strings.Contains(warnings[0].Message, "Home Manager") {
			t.Errorf("warnings = %+v", warnings)
		}
	})
	if mf := readCapturedManifest(t, out); mf.HomeManager != nil {
		t.Errorf("homeManager = %+v", mf.HomeManager)
	}
}

// Recorded Home Manager settings lose the part with the address and keep the rest.
func TestHomeSettingsLoseOnlyThePartWithALogin(t *testing.T) {
	home := &manifest.HomeManagerConfig{Settings: &manifest.HomeManagerSettings{
		Git:      &manifest.GitSettings{UserName: "Sample"},
		Tmux:     &manifest.TmuxSettings{Enable: true, ExtraConfig: "set -g status-right 'https://user:sample-word@example.com'"},
		Shell:    &manifest.ShellSettings{SessionVariables: map[string]string{"HTTPS_PROXY": "http://user:sample-word@example.com:3128"}},
		Programs: map[string]any{"alpha": map[string]any{"url": "https://example.com/?token=sample-word"}, "beta": map[string]any{"enable": true, "count": 3}},
	}}
	got, warnings := homeWithoutLogins(home)
	if got == nil || got.Settings == nil || got.Settings.Git == nil || got.Settings.Tmux != nil || got.Settings.Shell != nil || len(got.Settings.Programs) != 1 || got.Settings.Programs["beta"] == nil {
		t.Errorf("settings = %+v", got)
	}
	if len(warnings) != 1 || warnings[0].Code != "input_provenance_unavailable" || strings.Contains(warnings[0].Message, "sample-word") {
		t.Fatalf("warnings = %+v", warnings)
	}
	for _, part := range []string{"tmux", "shell", "programs.alpha"} {
		if !strings.Contains(warnings[0].Message, part) {
			t.Errorf("the warning does not name %s: %s", part, warnings[0].Message)
		}
	}
	if same, none := homeWithoutLogins(got); same != got || none != nil {
		t.Errorf("settings without an address changed: %+v %+v", same, none)
	}
}

// An app that is installed from an address with a login is here all the same. Neither the scan nor an
// update may call it gone, and nothing that is made from the reading may show the address.
func TestAnAppWithALoginInItsAddressIsNotGone(t *testing.T) {
	computer := func(withLogin bool) {
		found := map[string][]discovery.Evidence{
			"editor": {{Source: "executable", Kind: discovery.EvidenceExecutable, Ref: "editor"}},
			"jq":     {{Source: "nix-user-profile", Kind: discovery.EvidencePackage, Ref: seenPin + "jq", Version: "1.7"}},
		}
		if withLogin {
			delete(found, "jq")
		}
		seenLinux(t, []string{"dnf"}, found)
		read := discoverLinuxFn
		discoverLinuxFn = func(ctx context.Context, request discovery.Request, r realizer.Realizer) (discovery.Result, error) {
			result, err := read(ctx, request, r)
			result.Sources = append(result.Sources, discovery.SourceStatus{ID: "nix-user-profile", State: discovery.SourceSucceeded})
			if withLogin { // as the profile reader says it, which never gives the address
				result.Unresolved = []discovery.UnresolvedItem{{ID: "jq", DisplayName: "jq"}}
				result.Warnings = []discovery.Warning{{Code: "input_provenance_unavailable", Source: "nix-user-profile", ItemID: "jq", Message: "The native runtime entry has no portable immutable source."}}
			}
			return result, err
		}
	}
	hidden := func(what, text string) {
		t.Helper()
		if strings.Contains(text, "sample-word") {
			t.Errorf("%s has the login: %s", what, text)
		}
	}
	computer(false)
	_, first := linuxSeenCapture(t, CaptureFlags{})
	computer(true)
	answer := scan(t, ScanFlags{Manifest: first.OutputPath})
	hidden("the scan", answer.raw)
	if got := row(t, answer, "jq"); !strings.HasSuffix(got, "not_checked/source_failed") {
		t.Errorf("the scan says %q", got)
	}
	alone := scan(t, ScanFlags{})
	hidden("a scan without a save", alone.raw)

	out, updated := linuxSeenCapture(t, CaptureFlags{Update: true, Manifest: first.OutputPath})
	if warnings := noLoginIn(t, out, updated); len(warnings) != 1 || !strings.Contains(warnings[0].Message, "jq") {
		t.Errorf("the update warns of %+v", warnings)
	}
	if save := savedFile(t, updated); !slices.ContainsFunc(save.Apps, func(app manifest.App) bool { return app.ID == "jq" && strings.HasSuffix(app.Refs["linux"], "#jq") }) {
		t.Errorf("the update lost the app: %+v", save.Apps)
	}
	out, second := linuxSeenCapture(t, CaptureFlags{})
	if warnings := noLoginIn(t, out, second); len(warnings) != 1 {
		t.Errorf("a new save warns of %+v", warnings)
	}

	// An older engine wrote such an address, and a person can write one.
	save := savedFile(t, first)
	for i := range save.Apps {
		if save.Apps[i].ID == "jq" {
			save.Apps[i].Refs = map[string]string{"linux": addressWithLogin}
		}
	}
	save.LeftOut = append(save.LeftOut, manifest.LeftOutApp{Source: "nix", Ref: addressWithLogin})
	text, err := json.Marshal(save)
	if err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(t.TempDir(), "edited.jsonc")
	if err := os.WriteFile(edited, text, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, withLogin := range []bool{true, false} {
		computer(withLogin)
		hidden("the scan of an edited save", scan(t, ScanFlags{Manifest: edited}).raw)
	}
	out, updated = linuxSeenCapture(t, CaptureFlags{Update: true, Manifest: edited})
	if warnings := noLoginIn(t, out, updated); len(warnings) != 1 {
		t.Errorf("the update of an edited save warns of %+v", warnings)
	}
	if save := savedFile(t, updated); !save.AdditiveOnly {
		t.Error("a save without an app of the earlier one is no whole list")
	}
}

// An update of one app takes the Home Manager settings of the others over, without a login.
func TestAnUpdateOfOneAppKeepsNoLoginOfHomeManager(t *testing.T) {
	seenLinux(t, []string{"dnf"}, map[string][]discovery.Evidence{
		"jq": {{Source: "endstate-profile", Kind: discovery.EvidencePackage, Ref: seenPin + "jq", Version: "1.7"}},
	})
	earlier := filepath.Join(t.TempDir(), "earlier.jsonc")
	text := fmt.Sprintf(`{"version":1,"captureOS":"linux","apps":[{"id":"other","refs":{"linux":"other"}}],"homeManager":{"settings":{"tmux":{"enable":true,"extraConfig":%q},"git":{"userName":"Sample"}}}}`, addressWithLogin)
	if err := os.WriteFile(earlier, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	out, updated := linuxSeenCapture(t, CaptureFlags{Update: true, Only: "jq", Manifest: earlier})
	if warnings := noLoginIn(t, out, updated); len(warnings) != 1 || !strings.Contains(warnings[0].Message, "tmux") {
		t.Errorf("the update warns of %+v", warnings)
	}
	if home := savedFile(t, updated).HomeManager; home == nil || home.Settings == nil || home.Settings.Git == nil || home.Settings.Tmux != nil {
		t.Errorf("homeManager = %+v", home)
	}
}
