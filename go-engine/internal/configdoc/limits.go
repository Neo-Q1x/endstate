// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package configdoc

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/Artexis10/endstate/go-engine/internal/safepath"
)

// Limit limits a settings file that is read into memory as a whole, where each value needs far
// more than its text.
type Limit struct {
	Bytes  int64
	Values int // lines, or the values of a JSON file
	JSON   bool
}

var (
	// SavedJSON and SavedLines are for a file of a save.
	SavedJSON  = Limit{4 << 20, 200_000, true}
	SavedLines = Limit{4 << 20, 200_000, false}
	// OwnJSON and OwnLines are for a file of the computer. It can be larger, since earlier entries
	// of a save can have added to it.
	OwnJSON  = Limit{16 << 20, 1_000_000, true}
	OwnLines = Limit{16 << 20, 1_000_000, false}
)

// RegistryBytes limits a file with registry keys. A restore and an update of a save both read it.
const RegistryBytes = 32 << 20

// maxDepth is for JSON, whose text is written with two more spaces for each level.
const maxDepth = 100

type tooLargeError struct{ path string }

func (e tooLargeError) Error() string {
	return filepath.Base(e.path) + " is too large to be set up, so nothing was changed."
}

// TooLarge gives the error of a file at path that is over its limit.
func TooLarge(path string) error { return tooLargeError{path} }

// TooLargeText gives the plain sentence of a TooLarge error in err, and "" when err has none.
func TooLargeText(err error) string {
	var large tooLargeError
	if errors.As(err, &large) {
		return large.Error()
	}
	return ""
}

// Check refuses content over the limit before it is decoded.
func (l Limit) Check(path string, content []byte) error {
	values, depth := bytes.Count(content, []byte("\n")), 0
	if l.JSON {
		size := MeasureJSON(content)
		values, depth = size.Values, size.Depth
	}
	if int64(len(content)) > l.Bytes || values > l.Values || depth > maxDepth {
		return TooLarge(path)
	}
	return nil
}

// Read gives the content and the mode of the regular file at path.
func (l Limit) Read(path string) ([]byte, os.FileMode, error) {
	content, mode, err := safepath.ReadRegularFileBounded(path, l.Bytes)
	if errors.Is(err, safepath.ErrByteLimit) {
		err = TooLarge(path)
	}
	if err == nil {
		err = l.Check(path, content)
	}
	if err != nil {
		return nil, 0, err
	}
	return content, mode, nil
}
