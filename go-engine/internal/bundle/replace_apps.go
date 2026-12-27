// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/Artexis10/endstate/go-engine/internal/jsontext"
	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// AppPatch changes one entry of apps.
type AppPatch struct {
	ID    string          // the id of the entry
	Patch json.RawMessage // a JSON merge patch (RFC 7396) for that entry
}

// AppChanges is what ReplaceApps changes in a save.
type AppChanges struct {
	Patch  []AppPatch
	Remove []string                   // the ids of entries that go
	Add    []json.RawMessage          // whole new entries, put after the last one in this order
	Record map[string]json.RawMessage // members of the manifest beside apps; null takes one away
	Looks  map[string]Look            // what the entries of Add look like, by id
}

var (
	// ErrAppNotFound says that no entry of the save has the ID of a patch.
	ErrAppNotFound = errors.New("no app has this id")
	// ErrAppAmbiguous says that two entries have the ID of a patch, or that a
	// new entry has an ID that exists.
	ErrAppAmbiguous = errors.New("more than one app has this id")
)

// ReplaceApps writes the save at output: the save at base with these changes.
// Everything else has the content of base, and an entry that goes takes its look along.
// output can be the same path as base.
func ReplaceApps(base, output string, changes AppChanges) error {
	write := writeSave
	if len(changes.Remove)+len(changes.Add) > 0 {
		write = func(file *os.File, base string, manifestData []byte) error {
			looks, err := looksOf(base, manifestData, changes)
			if err == nil {
				err = copySave(file, base, manifestData, looks)
			}
			return errors.Join(err, file.Sync(), file.Close())
		}
	}
	return replaceAppsUsing(base, output, changes, write, publishSave)
}

// looksOf gives the files of the looks of a manifest: those in the save at base, and
// those of the entries that come. A new entry can have the ID of one that goes, but not its look.
func looksOf(base string, manifestData []byte, changes AppChanges) (map[string][]byte, error) {
	var save struct{ Apps []struct{ ID string } }
	if err := json.Unmarshal(manifestData, &save); err != nil {
		return nil, err
	}
	var ids []string
	for _, app := range save.Apps {
		if !slices.Contains(changes.Remove, app.ID) {
			ids = append(ids, app.ID)
		}
	}
	looks := map[string]Look{}
	maps.Copy(looks, ReadLooksToKeep(base, ids))
	maps.Copy(looks, changes.Looks)
	files, err := lookFiles(looks)
	if files == nil {
		files = map[string][]byte{}
	}
	return files, err
}

func replaceAppsUsing(base, output string, changes AppChanges, write func(file *os.File, base string, manifestData []byte) error, replace func(temporary, destination string) error) error {
	data, err := manifest.ReadBundleManifest(base)
	if err != nil {
		return fmt.Errorf("replace apps: %w", err)
	}
	data, err = ChangeApps(manifest.StripJsoncComments(data), changes)
	if err != nil {
		return fmt.Errorf("replace apps: %w", err)
	}
	// The loader goes by the ending of the name. CreateTemp gives mode 0600.
	file, err := os.CreateTemp(filepath.Dir(output), "."+filepath.Base(output)+".tmp-*"+manifest.BundleExt)
	if err != nil {
		return fmt.Errorf("replace apps: create temporary save: %w", err)
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := write(file, base, data); err != nil {
		return fmt.Errorf("replace apps: write save: %w", err)
	}
	if _, err := manifest.LoadManifestOrBundle(temporary); err != nil {
		return fmt.Errorf("replace apps: check save: %w", err)
	}
	if err := replace(temporary, output); err != nil {
		return fmt.Errorf("replace apps: publish save: %w", err)
	}
	return nil
}

// writeSave always closes file, and base is closed when it returns: Windows
// cannot replace or remove an open file.
func writeSave(file *os.File, base string, manifestData []byte) error {
	return errors.Join(copySave(file, base, manifestData, nil), file.Sync(), file.Close())
}

// copySave copies base with another manifest, and with these files of the looks unless looks is nil.
func copySave(file *os.File, base string, manifestData []byte, looks map[string][]byte) error {
	archive, err := manifest.OpenBundle(base)
	if err != nil {
		return err
	}
	defer archive.Close()
	w := zip.NewWriter(file)
	if err := w.SetComment(archive.Comment); err != nil {
		return err
	}
	for _, entry := range archive.File {
		if looks != nil && IsLookEntry(entry.Name) {
			continue
		}
		if !manifest.IsBundleManifest(entry.Name) {
			if err := w.Copy(entry); err != nil {
				return fmt.Errorf("copy %q: %w", entry.Name, err)
			}
			continue
		}
		header := entry.FileHeader
		header.Extra = nil // CreateHeader adds the time again
		out, err := w.CreateHeader(&header)
		if err != nil {
			return err
		}
		if _, err := out.Write(manifestData); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(looks)) {
		out, err := w.Create(path.Join(lookFolder, name))
		if err != nil {
			return err
		}
		if _, err := out.Write(looks[name]); err != nil {
			return err
		}
	}
	return w.Close()
}

// ChangeApps gives the text of a manifest with these changes. data has no comments.
func ChangeApps(data []byte, changes AppChanges) ([]byte, error) {
	top, err := parseObject(data)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	var apps []json.RawMessage
	if i := top.last("apps"); i >= 0 {
		if err := json.Unmarshal(top[i].value, &apps); err != nil {
			return nil, fmt.Errorf("manifest: apps: %w", err)
		}
	}
	ids := make([]string, len(apps))
	for i, app := range apps {
		if ids[i], err = appID(app); err != nil {
			return nil, fmt.Errorf("manifest: app %d: %w", i, err)
		}
	}

	for _, change := range changes.Patch {
		if change.ID == "" {
			return nil, errors.New("a patch has no id")
		}
		i := slices.Index(ids, change.ID)
		if i < 0 {
			return nil, fmt.Errorf("%w: %q", ErrAppNotFound, change.ID)
		}
		if slices.Contains(ids[i+1:], change.ID) {
			return nil, fmt.Errorf("%w: %q", ErrAppAmbiguous, change.ID)
		}
		if _, err := parseObject(change.Patch); err != nil {
			return nil, fmt.Errorf("patch for app %q: %w", change.ID, err)
		}
		if apps[i], err = mergePatch(apps[i], change.Patch); err != nil {
			return nil, fmt.Errorf("patch for app %q: %w", change.ID, err)
		}
		if id, err := appID(apps[i]); err != nil || id != change.ID {
			return nil, fmt.Errorf("patch for app %q changes its id", change.ID)
		}
	}
	for _, id := range changes.Remove {
		i := slices.Index(ids, id)
		if i < 0 || id == "" {
			return nil, fmt.Errorf("%w: %q", ErrAppNotFound, id)
		}
		if slices.Contains(ids[i+1:], id) {
			return nil, fmt.Errorf("%w: %q", ErrAppAmbiguous, id)
		}
		apps, ids = slices.Delete(apps, i, i+1), slices.Delete(ids, i, i+1)
	}
	for i, app := range changes.Add {
		entry, err := parseObject(app)
		if err != nil {
			return nil, fmt.Errorf("new app %d: %w", i, err)
		}
		id, err := appID(app)
		if err != nil || id == "" || entry.last("id") < 0 {
			return nil, fmt.Errorf("new app %d has no id", i)
		}
		if slices.Contains(ids, id) {
			return nil, fmt.Errorf("%w: %q", ErrAppAmbiguous, id)
		}
		apps, ids = append(apps, app), append(ids, id)
	}

	if len(apps) > 0 || len(changes.Remove) > 0 {
		list := []byte("[")
		for i, app := range apps {
			if i > 0 {
				list = append(list, ',')
			}
			list = append(list, app...)
		}
		top.set(member{name: "apps", key: []byte(`"apps"`), value: append(list, ']')})
	}
	for _, name := range slices.Sorted(maps.Keys(changes.Record)) {
		value := changes.Record[name]
		if name == "apps" || !json.Valid(value) {
			return nil, fmt.Errorf("the member %q cannot be changed", name)
		}
		if string(bytes.TrimSpace(value)) == "null" {
			top = slices.DeleteFunc(top, func(m member) bool { return m.name == name })
			continue
		}
		key, _ := jsontext.Marshal(name)
		top.set(member{name: name, key: key, value: value})
	}
	if err := top.gate(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = json.Indent(&out, top.encode(), "", "  ")
	return out.Bytes(), err
}

// HasChoicesVersion says whether the text of the save has the version of a save with choices. A loaded save
// has its form as its version, so only the text tells it.
func HasChoicesVersion(path string) bool {
	data, err := manifest.ReadBundleManifest(path)
	if err != nil {
		return false
	}
	top, err := parseObject(manifest.StripJsoncComments(data))
	at := top.last("version")
	return err == nil && at >= 0 && string(bytes.TrimSpace(top[at].value)) == fmt.Sprint(manifest.ChoicesVersion)
}

// gate gives the save the version that its content needs: manifest.ChoicesVersion with the member form
// while an app is left out of it or waits in it, and the form as its version again when none is. An engine
// that does not know these lists refuses the first, and reads the second as before.
func (o *object) gate() error {
	choices := false
	for _, name := range []string{"leftOut", "waitingApps"} {
		i := o.last(name)
		if i < 0 {
			continue
		}
		var list []json.RawMessage
		if err := json.Unmarshal((*o)[i].value, &list); err != nil {
			return fmt.Errorf("manifest: %s: %w", name, err)
		}
		choices = choices || len(list) > 0
	}
	at := o.last("version")
	if at < 0 {
		return nil // no engine reads the file
	}
	gated, version := []byte(fmt.Sprint(manifest.ChoicesVersion)), bytes.TrimSpace((*o)[at].value)
	switch form := o.last("form"); {
	case choices && !bytes.Equal(version, gated):
		(*o)[at].value = gated
		if form >= 0 {
			(*o)[form].value = version
		} else {
			*o = slices.Insert(*o, at+1, member{name: "form", key: []byte(`"form"`), value: slices.Clone(version)})
		}
	case !choices && bytes.Equal(version, gated) && form >= 0:
		(*o)[at].value = (*o)[form].value
		*o = slices.DeleteFunc(*o, func(m member) bool { return m.name == "form" })
	}
	return nil
}

// appID reads the id as the loader does, which also takes a member "ID".
func appID(app json.RawMessage) (string, error) {
	var entry struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(app, &entry)
	return entry.ID, err
}

// PatchApp gives the entry app with patch, a JSON merge patch (RFC 7396). The members that the patch does
// not name keep their text, as with a patch of ReplaceApps.
func PatchApp(app, patch json.RawMessage) (json.RawMessage, error) {
	if _, err := parseObject(app); err != nil {
		return nil, err
	}
	if _, err := parseObject(patch); err != nil {
		return nil, err
	}
	return mergePatch(app, patch)
}

// mergePatch is MergePatch of RFC 7396 on raw text.
func mergePatch(target, patch json.RawMessage) (json.RawMessage, error) {
	if !isObject(patch) {
		return patch, nil
	}
	changes, err := parseObject(patch)
	if err != nil {
		return nil, err
	}
	var merged object
	if isObject(target) {
		if merged, err = parseObject(target); err != nil {
			return nil, err
		}
	}
	for _, change := range changes {
		if string(change.value) == "null" {
			merged = slices.DeleteFunc(merged, func(m member) bool { return m.name == change.name })
			continue
		}
		var old json.RawMessage
		if i := merged.last(change.name); i >= 0 {
			old = merged[i].value
		}
		value, err := mergePatch(old, change.value)
		if err != nil {
			return nil, err
		}
		merged.set(member{change.name, change.key, value})
	}
	return merged.encode(), nil
}

// object is a JSON object that keeps the order and the text of its members.
type object []member

type member struct {
	name       string
	key, value json.RawMessage // as in the source; key has its quotes
}

func isObject(data json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(data), []byte("{"))
}

func parseObject(data json.RawMessage) (object, error) {
	if !json.Valid(data) || !isObject(data) {
		return nil, errors.New("not a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	var members object
	for decoder.More() {
		start := decoder.InputOffset()
		name, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		m := member{name: name.(string), key: bytes.TrimLeft(data[start:decoder.InputOffset()], ", \t\r\n")}
		if err := decoder.Decode(&m.value); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, nil
}

// last finds the member that counts when a name occurs twice, or gives -1.
func (o object) last(name string) int {
	for i := len(o) - 1; i >= 0; i-- {
		if o[i].name == name {
			return i
		}
	}
	return -1
}

func (o *object) set(m member) {
	if i := o.last(m.name); i >= 0 {
		(*o)[i].value = m.value
	} else {
		*o = append(*o, m)
	}
}

func (o object) encode() json.RawMessage {
	out := []byte("{")
	for i, m := range o {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(append(append(out, m.key...), ':'), m.value...)
	}
	return append(out, '}')
}
