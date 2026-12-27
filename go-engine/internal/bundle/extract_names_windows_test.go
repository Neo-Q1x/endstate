// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"testing"
)

// The name of a device is no file, so nothing is written to the device.
func TestASaveWithTheNameOfADeviceIsRefused(t *testing.T) {
	for _, name := range []string{"CON", "configs/NUL", "configs/com1/a", "a?b", "configs/a:b"} {
		archive := writeArchive(t, [2]string{"manifest.jsonc", smallManifest}, [2]string{name, "1"})
		left, err := extractInEmptyFolder(t, archive)
		refused := (*NameError)(nil)
		if !errors.As(err, &refused) || refused.Reason != NameNotOnWindows || len(left) > 0 {
			t.Errorf("%s: %v, left %v", name, err, left)
		}
	}
}
