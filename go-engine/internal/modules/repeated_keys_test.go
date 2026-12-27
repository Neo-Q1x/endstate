// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package modules

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/manifest"
)

// repeatedKeys gives each key that stands twice in one object of data, with the keys around it.
func repeatedKeys(data []byte) (repeated []string, err error) {
	decoder := json.NewDecoder(bytes.NewReader(manifest.StripJsoncComments(data)))
	var value func(at string) error
	value = func(at string) error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		if token != json.Delim('{') && token != json.Delim('[') {
			return nil
		}
		seen := map[string]bool{}
		for decoder.More() {
			next := at + "[]"
			if token == json.Delim('{') {
				key, err := decoder.Token()
				if err != nil {
					return err
				}
				next = at + "." + key.(string)
				if seen[next] {
					repeated = append(repeated, next)
				}
				seen[next] = true
			}
			if err := value(next); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	}
	if err := value(""); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file goes on after its first value")
	}
	return repeated, nil
}

// JSON takes the later one of two equal keys and says nothing. A merge without a conflict can write both.
func TestNoKeyStandsTwice(t *testing.T) {
	for _, sample := range []struct {
		text string
		want []string
	}{
		{`{"a": {"b": 1}, "c": {"b": 1}, "d": [{"b": 1}, {"b": 2}]} // "a": 1`, nil},
		{`{"platforms": {"linux": {}}, "id": "x", "platforms": {}}`, []string{".platforms"}},
		{`{"a": [1, {"b": {"c": 1, /* no */ "c": [2]}}]}`, []string{".a[].b.c"}},
	} {
		if got, err := repeatedKeys([]byte(sample.text)); err != nil || !slices.Equal(got, sample.want) {
			t.Errorf("%s: %q, %v, want %q", sample.text, got, err, sample.want)
		}
	}

	root := filepath.Join(representativeRepoRoot(t), "modules")
	files := []string{filepath.Join(root, "generation-history.json")}
	for _, name := range []string{"module.jsonc", "validation.jsonc"} {
		found, err := filepath.Glob(filepath.Join(root, "*", "*", name))
		if err != nil || len(found) == 0 {
			t.Fatalf("no %s: %v", name, err)
		}
		files = append(files, found...)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		repeated, err := repeatedKeys(data)
		if err != nil {
			t.Errorf("%s: %v", file, err)
		}
		for _, key := range repeated {
			t.Errorf("%s: the key %s stands twice", file, key)
		}
	}
}
