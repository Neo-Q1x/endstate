// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package safepath

import (
	"errors"
	"runtime"
)

// FileID names a file on this computer, whatever path leads to it: every link to a file has the
// identity of the file.
type FileID struct{ Volume, Index uint64 }

// ErrNoIdentity says that a file or its place cannot be told from the others, also because the
// file moved while something looked.
var ErrNoIdentity = errors.New("the system does not say which file it is")

// TellsFiles reports whether index is the number of one file. A file system without such numbers
// gives 0 for every file, and one whose numbers are too long for the answer gives all ones.
func TellsFiles(index uint64) bool { return index != 0 && index != ^uint64(0) }

// PlaceOf gives the place that path leads to when each link on the way is followed. It contacts
// no other computer: for a path that leads to a network share it gives the text.
func PlaceOf(path string) (string, error) {
	if runtime.GOOS == "windows" {
		if share, err := LeadsToShare("", path); err != nil || share != "" {
			return share, err
		}
	}
	return realPlace(path)
}
