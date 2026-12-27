// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/configdoc"
)

// heldOpen says that a read or a write of path failed with err because a program holds path
// open. A test replaces it.
var heldOpen = fileHeldOpen

const (
	oneFileOpen = " is open in another program. Close it and set up again."
	othersStay  = " The other files of this folder were set up."
)

// writeFailure is the error of an entry whose write of target failed.
func writeFailure(doing string, err error, target string) string {
	if heldOpen(err, target) {
		return filepath.Base(target) + oneFileOpen
	}
	return doing + ": " + err.Error()
}

// readFailure is the error of an entry that could not read target, or a file in it, before it
// wrote anything.
func readFailure(doing string, err error, target string) string {
	if text := configdoc.TooLargeText(err); text != "" {
		return text
	}
	path := target
	var failed *os.PathError
	if errors.As(err, &failed) {
		path = failed.Path
	}
	if !heldOpen(err, path) {
		return doing + ": " + err.Error()
	}
	return nameIn(target, path) + oneFileOpen
}

// nameIn gives the path of a file in the folder target, or the name of the file when it is target.
func nameIn(target, path string) string {
	if inside, err := filepath.Rel(target, path); err == nil && inside != "." && filepath.IsLocal(inside) {
		return filepath.ToSlash(inside)
	}
	return filepath.Base(path)
}

// FailureText is the text of an error that stopped the settings of an app. When a program holds
// open the file that the error names, it says so in the words of a restore entry.
func FailureText(err error, targets []string) string {
	var failed *os.PathError
	if !errors.As(err, &failed) || !heldOpen(err, failed.Path) {
		return err.Error()
	}
	name := filepath.Base(failed.Path)
	for _, target := range targets {
		if inside := nameIn(target, failed.Path); len(inside) > len(name) {
			name = inside
		}
	}
	return name + oneFileOpen
}

// openFiles names each file of a folder that was not written because a program holds it open.
func openFiles(names []string) string {
	if len(names) == 1 {
		return names[0] + oneFileOpen
	}
	return "These files are open in another program: " + strings.Join(names, ", ") + ". Close them and set up again."
}
