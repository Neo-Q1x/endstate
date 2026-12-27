// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Artexis10/endstate/go-engine/internal/appicon"
	"github.com/Artexis10/endstate/go-engine/internal/jsontext"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// Look is what a screen shows of an app beside its name. A bundle holds it in a folder of
// its own and not in the manifest, because a new icon is no change of a save.
type Look struct {
	Maker string
	Icon  []byte // a PNG of internal/appicon
}

const (
	// MaxIconBytes limits all icons of a save, and of an answer.
	MaxIconBytes = 8 << 20

	lookFolder   = manifest.BundleLookFolder
	lookIndex    = "index.json"
	maxLookIndex = 1 << 20
	maxMaker     = 256
)

// MaxIconTime limits the reading of all icons for an answer, also of those that are refused. It is
// a variable for tests.
var MaxIconTime = 10 * time.Second

type lookRow struct {
	Maker string `json:"maker,omitempty"`
	Icon  string `json:"icon,omitempty"` // a file in the folder
}

var errNoLook = errors.New("no look that is read")

// lookFiles gives the files of the folder for these looks, by app ID. It numbers the icon files,
// because an ID can hold characters that a file name cannot. A look that would make the index or
// the icons larger than a reader takes stays out.
func lookFiles(looks map[string]Look) (map[string][]byte, error) {
	rows, files, icons, left := map[string]lookRow{}, map[string][]byte{}, 0, MaxIconBytes
	room := maxLookIndex - len(`{"apps":{}}`)
	for _, id := range slices.Sorted(maps.Keys(looks)) {
		row, icon := lookRow{Maker: ReadableMaker(looks[id].Maker)}, looks[id].Icon
		if len(icon) > 0 && len(icon) <= min(left, appicon.MaxBytes) {
			row.Icon = fmt.Sprintf("%d.png", icons+1)
		}
		if row == (lookRow{}) {
			continue
		}
		entry, err := jsontext.Marshal(map[string]lookRow{id: row}) // its braces count for the comma
		if err != nil {
			return nil, err
		}
		if len(entry) > room {
			continue
		}
		room -= len(entry)
		rows[id] = row
		if row.Icon != "" {
			icons++
			left -= len(icon)
			files[row.Icon] = icon
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	index, err := jsontext.Marshal(map[string]any{"apps": rows})
	files[lookIndex] = index
	return files, err
}

// writeLooks adds the looks to the folder that becomes the bundle.
func writeLooks(root string, looks map[string]Look) error {
	files, err := lookFiles(looks)
	if err != nil || len(files) == 0 {
		return err
	}
	folder := filepath.Join(root, lookFolder)
	if err := os.Mkdir(folder, 0o755); err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ReadLooks gives, by app ID, the looks that a bundle holds, or the folder of an unpacked
// manifest. They are the data of a stranger: each one is checked, each icon is written anew,
// and one that cannot be read is absent, because the save is as good without it.
func ReadLooks(manifestPath string, ids []string, icons bool) map[string]Look {
	end := time.Now().Add(MaxIconTime)
	return readLooks(manifestPath, ids, func() bool { return icons && time.Now().Before(end) })
}

// ReadLooksToKeep is ReadLooks for a save that takes them over. It has no limit of time, because a
// slow computer must not lose for good what only the earlier save has. The size limits it.
func ReadLooksToKeep(manifestPath string, ids []string) map[string]Look {
	return readLooks(manifestPath, ids, func() bool { return true })
}

// lookRows are the rows of the index by app ID. An ID that is there twice counts as absent.
type lookRows map[string]json.RawMessage

func (rows *lookRows) UnmarshalJSON(data []byte) error {
	if *rows == nil {
		*rows = lookRows{}
	}
	values := json.NewDecoder(bytes.NewReader(data))
	if start, err := values.Token(); err != nil || start != json.Delim('{') {
		return errNoLook
	}
	for values.More() {
		id, err := values.Token()
		if err != nil {
			return err
		}
		var row json.RawMessage
		if err := values.Decode(&row); err != nil {
			return err
		}
		name := id.(string) // JSON has no other key
		if _, twice := (*rows)[name]; twice {
			row = nil
		}
		(*rows)[name] = row
	}
	return nil
}

func readLooks(manifestPath string, ids []string, mayReadIcon func() bool) map[string]Look {
	read, closeSave, err := openLooks(manifestPath)
	if err != nil {
		return nil
	}
	defer closeSave()
	var index struct {
		Apps lookRows `json:"apps"`
	}
	data, err := read(lookIndex, maxLookIndex)
	if err != nil || json.Unmarshal(data, &index) != nil {
		return nil
	}
	// A small file must not keep a person waiting because it names one ID or one icon file many
	// times, so each is read once, also when it gives nothing.
	type iconFile struct {
		icon []byte
		size int
	}
	looks, left := map[string]Look{}, MaxIconBytes
	seen, files := map[string]bool{}, map[uint64]iconFile{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		var row lookRow
		_ = json.Unmarshal(index.Apps[id], &row) // a value of another kind costs only itself
		look := Look{Maker: ReadableMaker(row.Maker)}
		number, isPNG := strings.CutSuffix(row.Icon, ".png")
		if n, err := strconv.ParseUint(number, 10, 32); isPNG && err == nil && left > 0 && mayReadIcon() {
			file, done := files[n]
			if !done {
				// The path has the number and not the text.
				data, err := read(fmt.Sprintf("%d.png", n), min(left, appicon.MaxBytes))
				if err == nil {
					file.icon, _ = appicon.FromSave(data)
				}
				file.size = max(len(data), len(file.icon)) // a file that is refused was read too
				files[n] = file
			}
			if left -= file.size; left >= 0 {
				look.Icon = file.icon
			}
		}
		if look.Maker != "" || look.Icon != nil {
			looks[id] = look
		}
	}
	return looks
}

// openLooks gives a reader of the files in the folder of looks. It reads only regular files
// that are there once.
func openLooks(manifestPath string) (read func(name string, limit int) ([]byte, error), closeSave func() error, err error) {
	if IsBundle(manifestPath) {
		archive, err := manifest.OpenBundle(manifestPath)
		if err != nil {
			return nil, nil, err
		}
		files := map[string]*zip.File{}
		for _, file := range archive.File {
			name := entryName(file.Name)
			if _, twice := files[name]; twice {
				file = nil
			}
			files[name] = file
		}
		return func(name string, limit int) ([]byte, error) {
			file := files[lookFolder+"/"+name]
			if file == nil || !file.Mode().IsRegular() {
				return nil, errNoLook
			}
			content, err := file.Open()
			if err != nil {
				return nil, err
			}
			return readUpTo(content, limit)
		}, archive.Close, nil
	}
	root, err := os.OpenRoot(filepath.Dir(manifestPath))
	if err != nil {
		return nil, nil, err
	}
	return func(name string, limit int) ([]byte, error) {
		name = filepath.Join(lookFolder, name)
		if folder, err := root.Lstat(lookFolder); err != nil || !folder.IsDir() {
			return nil, errNoLook
		}
		if info, err := root.Lstat(name); err != nil || !info.Mode().IsRegular() {
			return nil, errNoLook
		}
		content, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		return readUpTo(content, limit)
	}, root.Close, nil
}

func readUpTo(content io.ReadCloser, limit int) ([]byte, error) {
	defer content.Close()
	data, err := io.ReadAll(io.LimitReader(content, int64(limit)+1))
	if err == nil && len(data) > limit {
		err = errNoLook
	}
	return data, err
}

// entryName gives the name of an archive entry as a path below the folder of an extraction.
func entryName(name string) string {
	return path.Clean("/" + strings.ReplaceAll(name, `\`, "/"))[1:]
}

// IsLookEntry reports whether an archive entry belongs to the looks.
func IsLookEntry(name string) bool {
	return manifest.IsBundleLook(name)
}

// ReadableMaker gives the maker when a screen can show it as it is, or nothing.
func ReadableMaker(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > maxMaker || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return ""
	}
	return text
}
