// Copyright 2026 Substrate Systems OU
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Some people move the folder above the folders of an app to another drive and leave a link.
// The search works in the real place, and the instance keeps the ID of the written one, so
// that it is the same before and after the move.
func TestDiscoverInstancesFollowsALinkAboveTheVersionFolder(t *testing.T) {
	root := t.TempDir()
	app, moved := filepath.Join(root, "App"), filepath.Join(root, "other [drive]")
	module := packageDetectorModule(InstanceDetectorDef{ID: "versions", Type: "path", Glob: filepath.Join(app, "App *"), VersionPattern: `^App (?P<version>[0-9]+)$`})
	if err := os.MkdirAll(filepath.Join(app, "App 7"), 0o700); err != nil {
		t.Fatal(err)
	}
	before, err := DiscoverInstances(module, nil, DiscoveryOptions{})
	if err != nil || len(before) != 1 || before[0].Root != filepath.Join(app, "App 7") {
		t.Fatalf("%+v, %v", before, err)
	}
	if err := os.Rename(app, moved); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, moved, app)
	after, err := DiscoverInstances(module, nil, DiscoveryOptions{})
	if err != nil || len(after) != 1 || after[0].ID != before[0].ID || after[0].Version.Raw != "7" ||
		!strings.HasSuffix(after[0].Root, filepath.Join("other [drive]", "App 7")) {
		t.Errorf("%+v, %v", after, err)
	}
}

// Nothing on another computer is opened, and a person learns why nothing was found.
func TestDiscoverInstancesRefusesALinkToANetworkShare(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "App")
	linkOrSkip(t, `\\server\share\App`, link)
	module := packageDetectorModule(InstanceDetectorDef{ID: "versions", Type: "path", Glob: filepath.Join(link, "App *"), VersionPattern: `^App (?P<version>[0-9]+)$`})
	looked := false
	instances, err := DiscoverInstances(module, nil, DiscoveryOptions{Glob: func(string) ([]string, error) {
		looked = true
		return nil, nil
	}})
	if err == nil || !strings.Contains(err.Error(), "network share") || len(instances) != 0 || looked {
		t.Errorf("%+v, %v, looked %t", instances, err, looked)
	}
}

func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("this account cannot make a link: %v", err)
		}
		t.Fatal(err)
	}
}

// A folder can hold any number of folders with a fitting name. The engine then says so,
// and neither plans a save for each of them nor asks a person to pick one.
func TestDiscoverInstancesRefusesTooManyFolders(t *testing.T) {
	for _, count := range []int{maxPathInstances, maxPathInstances + 1} {
		root := t.TempDir()
		for index := range count {
			if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("App %d", index)), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		module := packageDetectorModule(InstanceDetectorDef{ID: "versions", Type: "path", Glob: filepath.Join(root, "App *"), VersionPattern: `^App (?P<version>[0-9]+)$`})
		instances, err := DiscoverInstances(module, nil, DiscoveryOptions{})
		if count > maxPathInstances {
			if err == nil || len(instances) != 0 || !strings.Contains(err.Error(), "too many folders") {
				t.Errorf("%d folders: %d instances, %v", count, len(instances), err)
			}
		} else if err != nil || len(instances) != count {
			t.Errorf("%d folders: %d instances, %v", count, len(instances), err)
		}
	}
}
