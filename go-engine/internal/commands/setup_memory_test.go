// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package commands

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/envelope"
)

// writeFullSave writes a save that is near all limits together, or a part of it: the files and the list of
// them, the texts and the values of the setup, its rows, and the files that a run reads as a whole. It
// writes each file when it has it, so the test needs no memory for them.
func writeFullSave(t *testing.T, part int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "full.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)
	add := func(name string, write func(io.StringWriter)) {
		member, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		content := bufio.NewWriter(member)
		write(content)
		if err := content.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	list := func(w io.StringWriter, rows int, row func(i int) string) {
		for i := range rows {
			if i > 0 {
				w.WriteString(",")
			}
			w.WriteString(row(i))
		}
	}
	merges := max(1, 60/part)
	add("manifest.jsonc", func(w io.StringWriter) {
		w.WriteString(`{"version":1,"name":"demo","apps":[`)
		list(w, 29_000/part, func(i int) string {
			return fmt.Sprintf(`{"id":"demo-%d","refs":{"linux":"demo%d","darwin":"demo%d"},"manual":{"verifyPath":"/a%d"}}`, i, i, i, i)
		})
		w.WriteString(`],"restore":[{"type":"copy","source":"./configs/demo","target":"~/demo"},`)
		list(w, merges, func(i int) string {
			return fmt.Sprintf(`{"type":"merge-json","source":"./reads/%d.json","target":"~/merged/%d.json"}`, i, i)
		})
		w.WriteString(`,`)
		list(w, 5_000/part, func(i int) string { return fmt.Sprintf(`{"type":"copy","source":"./a","target":"~/copied/%d"}`, i) })
		w.WriteString(`],"verify":[`)
		list(w, 30_000/part, func(i int) string { return fmt.Sprintf(`{"type":"file-exists","path":"/demo/%d"}`, i) })
		w.WriteString(`],"leftOut":[{"source":"apt","ref":"demo","also":[`)
		list(w, 200_000/part, func(i int) string { return fmt.Sprintf(`{"source":"apt","ref":"a%d"}`, i) })
		w.WriteString(`]}]}`)
	})
	add("a", func(w io.StringWriter) { w.WriteString("saved") })
	for i := range merges {
		add(fmt.Sprintf("reads/%d.json", i), func(w io.StringWriter) {
			w.WriteString("{")
			list(w, 199_000, func(key int) string { return fmt.Sprintf(`"key-%06d":%d`, key, key) })
			w.WriteString("}")
		})
	}
	folder := "configs/demo/" + strings.Repeat("d", 60) + "/" + strings.Repeat("n", 180)
	for i := range 380_000 / part {
		add(fmt.Sprintf("%s%06d", folder, i), func(w io.StringWriter) { w.WriteString("saved") })
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// The memory of a command stays below the bound in the contract for a save that is near all limits
// together. An eighth of that save needs less than an eighth of the bound, whichever command takes it. The
// whole save runs with the commands that do not unpack it.
func TestTheMemoryForTheLargestSaveHasABound(t *testing.T) {
	const bound = 2 << 30
	discard, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer discard.Close()
	stderr := os.Stderr
	os.Stderr = discard // the events
	defer func() { os.Stderr = stderr }()
	t.Setenv("ENDSTATE_ROOT", t.TempDir())
	emptyHome(t)

	commands := scalingCommands(t)
	withFakeRealizer(&fakeRealizer{}, func() {
		for _, test := range []struct {
			part  int
			names []string
		}{{8, slices.Sorted(maps.Keys(commands))}, {1, []string{"plan", "scan"}}} {
			path := writeFullSave(t, test.part)
			for _, name := range test.names {
				reason := ""
				used := peakOf(func() {
					answer, refused := commands[name](path)
					if refused != nil {
						reason = fmt.Sprint(refused.Code, " ", refused.Message, " ", refused.Detail)
						return
					}
					_ = envelope.Write(io.Discard, envelope.NewSuccess(name, "x", "1", "1", answer))
				})
				if reason != "" {
					t.Errorf("%s with a save of 1/%d: %.300q", name, test.part, reason)
				}
				if used > bound/uint64(test.part) {
					t.Errorf("%s with a save of 1/%d takes %d MiB", name, test.part, used>>20)
				}
				t.Logf("%s with a save of 1/%d: %d MiB", name, test.part, used>>20)
			}
		}
	})
}
