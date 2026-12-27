// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package manifest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Artexis10/endstate/go-engine/internal/jsontext"
)

// The limit counts a text with the length that an answer writes, whichever field has it. The test
// TestEveryTextOfASetupHasTheLimit of the commands goes through all fields.
func TestTheTextsOfASetupShareOneLimit(t *testing.T) {
	t.Setenv("ENDSTATE_TEST_LONG", strings.Repeat("a", 32_000))
	long := strings.Repeat("a", 32_000)
	const rows = maxManifestTexts / 32_000
	for name, row := range map[string]string{
		"apps":    `{"id":"%d","displayName":"` + long + `"}`,
		"restore": `{"type":"delete-glob","target":"~/%d","pattern":"` + long + `"}`,
		"verify":  `{"type":"file-exists","path":"${ENDSTATE_TEST_LONG}/%d"}`,
	} {
		for _, count := range []int{rows * 9 / 10, rows + 1} {
			var list []string
			for i := range count {
				list = append(list, fmt.Sprintf(row, i))
			}
			text := `{"version":1,"apps":[],"` + name + `":[` + strings.Join(list, ",") + `]}`
			text = strings.Replace(text, `"apps":[],"apps"`, `"apps"`, 1)
			_, err := LoadManifestOrBundle(writeEntries(t, entry{"manifest.jsonc", text}))
			if over := count > rows; over != (errors.Is(err, ErrBundleDamaged) && strings.Contains(err.Error(), "too long together")) || !over && err != nil {
				t.Errorf("%d rows of %s: %v", count, name, err)
			}
		}
	}
	for char, size := range map[string]int{"\x01": 6, "\u2028": 6, `"`: 2, "<": 1} {
		for _, over := range []bool{false, true} {
			many := maxManifestTexts/size - 10
			if over {
				many += 20
			}
			setup := &Manifest{Version: 1, Name: strings.Repeat(char, many)}
			text, err := jsontext.Marshal(setup)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "setup.jsonc")
			if err := os.WriteFile(path, text, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadManifest(path); errors.Is(err, ErrValidation) != over || !over && err != nil {
				t.Errorf("%q, over the limit %t: %.200v", char, over, err)
			}
		}
	}
}

// What a setup includes counts with it, each time that it does.
func TestTheTextsOfIncludesCount(t *testing.T) {
	folder := t.TempDir()
	part := `{"version":1,"apps":[{"id":"demo","displayName":"` + strings.Repeat("a", maxManifestTexts*2/5) + `"}]}`
	if err := os.WriteFile(filepath.Join(folder, "part.jsonc"), []byte(part), 0o600); err != nil {
		t.Fatal(err)
	}
	for includes, refused := range map[string]bool{`"part.jsonc","part.jsonc"`: false, `"part.jsonc","part.jsonc","part.jsonc"`: true} {
		path := filepath.Join(folder, "setup.jsonc")
		if err := os.WriteFile(path, []byte(`{"version":1,"apps":[],"includes":[`+includes+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := LoadManifest(path)
		if errors.Is(err, ErrValidation) != refused || !refused && err != nil {
			t.Errorf("%s: %v", includes, err)
		}
		if result := ValidateProfile(path); result.Valid == refused {
			t.Errorf("%s in a profile: %+v", includes, result)
		}
	}
}
