// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package wingettable_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/wingettable"
	"github.com/Artexis10/endstate/go-engine/internal/wingettable/tabletest"
)

// For each app in any table of Winget, the reader gives its ID or says that the row is not clear.
func TestEachRowGivesItsIDOrIsNotClear(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	pick := func(from ...string) string { return from[random.IntN(len(from))] }
	unclear := 0
	for round := range 6000 {
		heading := tabletest.Headings[round%len(tabletest.Headings)]
		withOffers, withSource := round/11%2 == 0, round/22%2 == 0
		var rows [][]string
		var refs []string
		for i := range 1 + random.IntN(5) {
			ref := pick("Example.", "7example.", "360.", "Example.Longer.Publisher.") + pick("Notes", "360Zip", "Reader.X64", strings.Repeat("Long", 15), "3") + fmt.Sprint(i)
			if random.IntN(6) == 0 {
				ref = "9NBLGGH4NNS" + fmt.Sprint(i)
			}
			version := pick("2.5", "build313_25.1.1-2", "v.2.6.0", "Unknown", "< 2.0", "2.5 SP1", "build 7", "Example.Beta.1")
			name := pick("Example", "例のメモ", "예제 노트", "Пример", "7", "👍 Example", "e\u0301clair", "Example\u00a0Pro", "") + pick("", " "+version, " Other.App 2.5", " (64-bit) with a rather long name behind it that goes on and on", " winget")
			offer, source := "", ""
			if withOffers && random.IntN(2) == 0 {
				offer = pick("2.6", "build314_26.10.0-0", "3.0 beta", "Example.Beta.2")
			}
			if withSource {
				source = pick("winget", "msstore")
			}
			rows, refs = append(rows, []string{name, ref, version, offer, source}), append(refs, ref)
		}
		out := tabletest.Table(heading, rows...)
		answer := wingettable.Read(out + "2 upgrades available.\r\n")
		if answer.Tables != 1 {
			t.Fatalf("%d tables in\n%s", answer.Tables, out)
		}
		for _, row := range answer.Rows {
			isSame := func(got, want string) bool {
				return got == want || strings.HasSuffix(got, "…") && wingettable.IsRef(got, want)
			}
			if !slices.ContainsFunc(rows, func(want []string) bool {
				return isSame(row.Ref, want[1]) && isSame(row.Version, want[2]) && isSame(row.Available, want[3])
			}) {
				t.Fatalf("%+v in\n%s", row, out)
			}
		}
		for _, ref := range refs {
			isRow := slices.ContainsFunc(answer.Rows, func(row wingettable.Row) bool { return wingettable.IsRef(row.Ref, ref) })
			isMentioned := slices.ContainsFunc(answer.Unclear, func(line string) bool {
				return slices.ContainsFunc(wingettable.Mentions(line), func(word string) bool { return wingettable.IsRef(word, ref) })
			})
			if !isRow {
				unclear++
			}
			if !isRow && !isMentioned {
				t.Fatalf("nothing about %s in\n%s", ref, out)
			}
		}
	}
	if unclear > 600 { // of about 18000
		t.Errorf("%d rows are not clear", unclear)
	}
}
