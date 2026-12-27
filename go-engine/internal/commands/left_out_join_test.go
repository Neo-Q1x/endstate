// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/arp"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// One join of many readings gives what one join after the other gives, with each name compared to each
// name before it.
func TestOneJoinOfManyReadingsOfALeftOutApp(t *testing.T) {
	covers := func(entry, name manifest.LeftOutApp) bool {
		title := func(app manifest.LeftOutApp) string { return arp.Known{Name: app.Name, Version: app.Version}.Title() }
		return entry.Source == name.Source && strings.EqualFold(entry.Ref, name.Ref) && (name.Key == "" || strings.EqualFold(entry.Key, name.Key)) &&
			(name.Publisher == "" || strings.EqualFold(entry.Publisher, name.Publisher)) && (name.Name == "" || title(entry) == title(name))
	}
	join := func(was, now manifest.LeftOutApp) manifest.LeftOutApp {
		names := append(was.Names(), now.Also...)
		if now.Source == was.Source && strings.EqualFold(now.Ref, was.Ref) {
			if now.Key == "" {
				now.Key, now.Publisher = was.Key, was.Publisher
			}
			if now.Name == "" {
				now.Name, now.Version = was.Name, was.Version
			}
		}
		now.Also = nil
		for _, name := range names {
			name.Also = nil
			if !covers(now, name) && !slices.ContainsFunc(now.Also, func(other manifest.LeftOutApp) bool { return covers(other, name) }) {
				now.Also = append(now.Also, name)
			}
		}
		return now
	}
	random := rand.New(rand.NewPCG(1, 2))
	one := func(texts ...string) string { return texts[random.IntN(len(texts))] }
	app := func() manifest.LeftOutApp {
		app := manifest.LeftOutApp{Source: one("winget", "flatpak"), Ref: one("a", "A", "b", "ſ", "s"), Name: one("", "Notes", "Notes 2.0"),
			Version: one("", "2.0"), Key: one("", "k", "K", "l")}
		if app.Key != "" { // without a key, one join of all keeps a publisher that the joins one by one lose
			app.Publisher = one("", "p", "P")
		}
		return app
	}
	reading := func() manifest.LeftOutApp {
		all := app()
		for range random.IntN(4) {
			all.Also = append(all.Also, app())
		}
		return all
	}
	for range 20_000 {
		now := reading()
		var was []manifest.LeftOutApp
		for range random.IntN(4) {
			was = append(was, reading())
		}
		want := now
		for _, earlier := range was {
			want = join(earlier, want)
		}
		if len(was) == 0 {
			continue
		}
		if got := joinAllLeftOut(was, now); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v and %+v give\n%+v, want\n%+v", was, now, got, want)
		}
	}
}
