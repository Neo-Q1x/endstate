// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package winget

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/driver"
	"github.com/Artexis10/endstate/go-engine/internal/wingettable"
)

// unknownArgument is the exit code of Winget for an option that it does not have.
const unknownArgument = 0x8A150002

// listDetails runs `winget list` with args and --details. Winget before 1.28 does not know that
// option: then out is the plain table, which does not name the entry in the uninstall list.
func listDetails(winget func(args ...string) (string, int, error), args ...string) (out string, table bool, err error) {
	args = append([]string{"list"}, args...)
	out, code, err := winget(append(args[:len(args):len(args)], "--details")...)
	if err == nil && uint32(code) == unknownArgument {
		out, code, err = winget(args...)
		table = code == 0 // else it says that there is no app
	}
	if err == nil {
		err = exitError(code)
	}
	return out, table, err
}

var wholeNumber = regexp.MustCompile(`\d+`)

// parseUpgradeTable reads the plain table of `winget list --upgrade-available --source winget`, as
// ReportListResult in Workflows/WorkflowBase.cpp of winget-cli writes it: a table and the number of
// updates, or one line that says that there is none. Up to two more parts follow, each after an empty line
// and with a heading of its own: apps that update only by name, and apps with a pin.
// Winget cuts a long ID. Such a row is in cut and not in apps.
//
// The answer says which updates there are and what gets installed, so one unclear row refuses it whole: a
// row left out would tell the person that an app is up to date.
func parseUpgradeTable(out string) (apps, cut []driver.Update, pinsHidden bool, err error) {
	var parts [][]string // without empty lines
	isNew := true
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(withoutProgress(line), " ")
		switch {
		case strings.TrimSpace(line) == "":
			isNew = true
			continue
		case strings.Contains(line, "--include-pinned"):
			pinsHidden = true
			continue
		case isNew:
			parts, isNew = append(parts, nil), false
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], line)
	}

	rows, count := 0, -1
	for i, lines := range parts {
		dashes := slices.IndexFunc(lines, wingettable.IsRule)
		before := lines
		if dashes > 0 {
			before = lines[:dashes-1]
		}
		if i == 0 && slices.ContainsFunc(before, func(line string) bool { return strings.Contains(line, "winget") }) {
			// As in parseUpgrades: Winget names the source that failed, and ends with 0.
			return nil, nil, false, driver.ErrUpdatesUnreachable
		}
		if dashes < 1 {
			if i > 0 || len(lines) != 1 { // else the one line that says that there is no update
				return nil, nil, false, unreadable("no table")
			}
			continue
		}
		table := lines[dashes+1:]
		if i == 0 {
			if len(table) < 2 {
				return nil, nil, false, unreadable("the end is missing")
			}
			if count, err = strconv.Atoi(wholeNumber.FindString(table[len(table)-1])); err != nil {
				return nil, nil, false, unreadable("the number of updates is missing")
			}
			table = table[:len(table)-1]
		}
		read, err := readUpgradeRows(lines[dashes-1], table)
		if err != nil {
			return nil, nil, false, err
		}
		rows += len(read)
		for _, app := range read {
			if strings.HasSuffix(app.Ref, "…") {
				cut = append(cut, app)
			} else {
				apps = append(apps, app)
			}
		}
	}
	if len(parts) == 0 && !pinsHidden {
		return nil, nil, false, unreadable("no output")
	}
	if count >= 0 && count != rows {
		return nil, nil, false, unreadable("an app is missing")
	}
	return apps, cut, pinsHidden, nil
}

// readUpgradeRows reads the rows below one heading. Each has to be clear and to name the offered version.
func readUpgradeRows(heading string, lines []string) ([]driver.Update, error) {
	var found []driver.Update
	for _, row := range wingettable.ReadRows(heading, lines) {
		if row == nil || row.Available == "" {
			return nil, unreadable("a row does not fit its heading")
		}
		if strings.HasSuffix(row.Available, "…") { // no command can ask for a part of a version
			row.Available = ""
		}
		found = append(found, driver.Update{Name: row.Name, Ref: row.Ref, Version: certain(row.Version), Available: row.Available})
	}
	if len(found) == 0 {
		return nil, unreadable("a table without rows")
	}
	return found, nil
}

// parsePins reads `winget pin list` and says of an app whether a pin can hold it. A pin for an entry of the
// uninstall list does not name the app, so the list then gives no answer.
func parsePins(out string) (isPinned func(ref string) bool, err error) {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(withoutProgress(line)); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 1 && !strings.Contains(lines[0], "winget") { // the one line that says that there is no pin
		return func(string) bool { return false }, nil
	}
	if len(lines) < 3 || strings.Trim(lines[1], "-") != "" {
		return nil, unreadable("no list of pins")
	}
	var words []string
	for _, line := range lines[2:] {
		row := strings.Fields(line)
		if !slices.Contains(row, "winget") {
			return nil, unreadable("a pin without its app")
		}
		words = append(words, row...)
	}
	return func(ref string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return wingettable.IsRef(word, ref) })
	}, nil
}
