// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package manifest

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/config"
	"github.com/Artexis10/endstate/go-engine/internal/jsontext"
)

// maxManifestTexts limits all texts of a manifest and of what it includes together, whichever field has
// them, by their length in an answer. A save with every module of the catalogue, all their restore and
// verify entries and a home folder of 200 bytes has 860 KiB of them. The limit is 8,192 KiB, more than
// nine times that. TestTheTextsOfTheWholeCatalogueFitEightTimes builds that save.
const maxManifestTexts = 8 << 20

// countTexts adds the texts of m to m.texts, or gives refused when they are too long. It has no list of
// fields, so each field that Manifest gets counts too.
func (m *Manifest) countTexts(refused error) error {
	count := textCount{left: maxManifestTexts - m.texts}
	count.walk(reflect.ValueOf(m))
	if count.left < 0 {
		return overLimit{fmt.Errorf("%w: its texts are too long together", refused)}
	}
	m.texts = maxManifestTexts - count.left
	return nil
}

type textCount struct{ left int }

func (c *textCount) walk(value reflect.Value) {
	if c.left < 0 {
		return
	}
	switch value.Kind() {
	case reflect.String:
		c.take(value.String())
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			c.walk(value.Elem())
		}
	case reflect.Struct:
		for i := range value.NumField() {
			c.walk(value.Field(i))
		}
	case reflect.Slice, reflect.Array:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			c.take(string(value.Bytes())) // a value that is not decoded yet
			return
		}
		for i := range value.Len() {
			c.walk(value.Index(i))
		}
	case reflect.Map:
		for rows := value.MapRange(); rows.Next(); {
			c.walk(rows.Key())
			c.walk(rows.Value())
		}
	}
}

// take counts text as it is or with its variables expanded, whichever is longer. It builds no text that
// is over the limit.
func (c *textCount) take(text string) {
	size := jsontext.Size(text)
	if strings.ContainsAny(text, "$%~") {
		for _, expand := range []func(string, int) (string, bool){config.ExpandPathWithin, config.ExpandEnvWithin} {
			expanded, ok := expand(text, c.left)
			if !ok {
				c.left = -1
				return
			}
			size = max(size, jsontext.Size(expanded))
		}
	}
	c.left -= size
}
