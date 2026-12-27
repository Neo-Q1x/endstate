// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

// endstate-catalog-ids compares each package ID of the catalog with the public package lists. It is a
// tool for the catalog and no part of the released program. It writes nothing into the catalog.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/Artexis10/endstate/go-engine/internal/catalogids"
	"github.com/Artexis10/endstate/go-engine/internal/config"
)

func main() {
	repo := flag.String("repo", "", "Endstate repository root (defaults to normal repository resolution)")
	asJSON := flag.Bool("json", false, "print every ID with what its list has, as JSON")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	gone, err := run(ctx, *repo, *asJSON, catalogids.Public(), os.Stdout, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, "endstate-catalog-ids:", err)
		os.Exit(2)
	}
	if gone > 0 {
		os.Exit(1)
	}
}

// run prints the report and gives the number of IDs that are gone.
func run(ctx context.Context, repo string, asJSON bool, lists *catalogids.Reader, out io.Writer, now time.Time) (int, error) {
	if repo == "" {
		repo = config.ResolveRepoRoot()
	}
	if repo == "" {
		return 0, fmt.Errorf("repository root is unavailable; pass --repo")
	}
	entries, others, err := catalogids.Collect(repo)
	if err != nil {
		return 0, err
	}
	kept, err := catalogids.KeptIDs()
	if err != nil {
		return 0, err
	}
	answers := lists.Read(ctx, entries)
	rows := catalogids.Judge(entries, answers, kept, now)
	counts := count(rows)
	gone := 0
	for _, states := range counts {
		gone += states[catalogids.Gone]
	}
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		return gone, encoder.Encode(map[string]any{"ids": rows, "listsNotRead": catalogids.NotRead(answers), "noListHere": others})
	}
	return gone, report(out, rows, counts, others, answers)
}

// count gives the number of IDs by list and state.
func count(rows []catalogids.Row) map[string]map[catalogids.State]int {
	counts := map[string]map[catalogids.State]int{}
	for _, row := range rows {
		if counts[row.List] == nil {
			counts[row.List] = map[catalogids.State]int{}
		}
		counts[row.List][row.State]++
	}
	return counts
}

func report(out io.Writer, rows []catalogids.Row, count map[string]map[catalogids.State]int, others map[string]int, answers map[string]catalogids.Answer) error {
	states := []catalogids.State{catalogids.Gone, catalogids.Ended, catalogids.Look, catalogids.NotChecked, catalogids.Kept, catalogids.Exists}
	notRead := catalogids.NotRead(answers)
	for _, state := range states {
		first := true
		for _, row := range rows {
			if row.State != state || state == catalogids.NotChecked && notRead[row.List] != "" {
				continue // one line below stands for a list that was not read
			}
			if state == catalogids.Exists && len(row.Notes) == 0 {
				continue
			}
			if first {
				fmt.Fprintf(out, "%s:\n", state)
				first = false
			}
			fmt.Fprintf(out, "  %s %s (%s)\n", row.List, row.ID, strings.Join(row.Where, ", "))
			for _, note := range row.Notes {
				fmt.Fprintf(out, "      %s\n", note)
			}
		}
	}
	fmt.Fprintln(out, "lists:")
	for _, list := range catalogids.Lists {
		switch {
		case notRead[list] != "":
			fmt.Fprintf(out, "  %s: NOT CHECKED, %d IDs: %s\n", list, count[list][catalogids.NotChecked], notRead[list])
		case count[list] == nil:
			fmt.Fprintf(out, "  %s: the catalog has no ID of it\n", list)
		default:
			var parts []string
			for _, state := range states {
				if n := count[list][state]; n > 0 {
					parts = append(parts, fmt.Sprintf("%d %s", n, state))
				}
			}
			fmt.Fprintf(out, "  %s: %s\n", list, strings.Join(parts, ", "))
		}
	}
	var unlisted []string
	for _, source := range slices.SortedFunc(maps.Keys(others), cmp.Compare) {
		unlisted = append(unlisted, fmt.Sprintf("%d %s", others[source], source))
	}
	_, err := fmt.Fprintf(out, "not checked, because no list here has them: %s\n", strings.Join(unlisted, ", "))
	return err
}
