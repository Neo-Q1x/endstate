// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"slices"

	"github.com/Artexis10/endstate/go-engine/internal/distro"
	"github.com/Artexis10/endstate/go-engine/internal/keep"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// sourcesOfSystem are the words of seenSource that only some systems have. The distribution managers of
// Linux are in distro.
var sourcesOfSystem = map[string][]string{
	"windows": {"winget", "msstore", "chocolatey", "uninstall_list"},
	"linux":   {"flatpak", "snap", "nix", "nix_user"},
	"darwin":  {"brew", "nix", "nix_user"},
}

// sourcesHere says which sources can have an app of this computer. A source that this computer cannot
// have never answers, and that is no failure.
type sourcesHere struct {
	goos     string
	managers []string // the distribution managers of this Linux that were read, when any is known
	other    bool     // a capture looks for programs that no package manager has
}

// newSourcesHere is for a computer on which a reading tried the sources in read.
func newSourcesHere(read []string) sourcesHere {
	managers := slices.DeleteFunc(slices.Clone(read), func(source string) bool { return !distro.IsManager(source) })
	return sourcesHere{captureGOOSFn(), managers, true}
}

// sourcesHereOf is for the computer of both saves. A save names only the sources that answered. No
// capture on Windows has other: a row with it is one that only the person can check.
func sourcesHereOf(file, before *manifest.Manifest) sourcesHere {
	read := slices.Concat(file.ReadSources, before.ReadSources)
	here := newSourcesHere(read)
	here.other = slices.Contains(read, "other")
	return here
}

// have says that source can have an app of this computer. A word that this engine does not know can be
// one of a later engine for this system.
func (s sourcesHere) have(source string) bool {
	switch {
	case source == "by_hand": // the label of a row, which no source gives
		return false
	case distro.IsManager(source):
		return s.goos == "linux" && (len(s.managers) == 0 || slices.Contains(s.managers, source))
	case source == "other":
		return s.other
	case slices.Contains(sourcesOfSystem[s.goos], source):
		return true
	}
	for _, sources := range sourcesOfSystem {
		if slices.Contains(sources, source) {
			return false
		}
	}
	return true
}

// of gives the sources of this computer that can have an app of content. A row can declare a package for
// each system, and only the one of this system is asked for.
func (s sourcesHere) of(content keep.Content) (sources []string) {
	add := func(app keep.App) {
		if s.have(app.Source) && !slices.Contains(sources, app.Source) {
			sources = append(sources, app.Source)
		}
	}
	for _, app := range content.Apps {
		add(app)
		for _, name := range app.Also {
			add(name)
		}
	}
	for _, app := range content.LeftOut {
		add(app)
	}
	return sources
}

// mark says of each app of content whether a source of this computer can have it. An app that the person
// left out counts by its first name: a choice stays while that name is one of another system.
func (s sourcesHere) mark(content keep.Content) keep.Content {
	content.Apps, content.LeftOut, content.Waiting = slices.Clone(content.Apps), slices.Clone(content.LeftOut), slices.Clone(content.Waiting)
	elsewhere := func(app keep.App) bool {
		return !s.have(app.Source) && !slices.ContainsFunc(app.Also, func(name keep.App) bool { return s.have(name.Source) })
	}
	for n, app := range content.Apps {
		content.Apps[n].Elsewhere = elsewhere(app)
	}
	for n, app := range content.LeftOut {
		content.LeftOut[n].Elsewhere = !s.have(app.Source)
	}
	for n, w := range content.Waiting {
		content.Waiting[n].App.Elsewhere = elsewhere(w.App)
	}
	return content
}
