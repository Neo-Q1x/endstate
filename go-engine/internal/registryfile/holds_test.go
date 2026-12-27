// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package registryfile

import (
	"fmt"
	"slices"
	"testing"
)

func TestWhatARegistryFileWrites(t *testing.T) {
	file := []byte("Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER\\Software\\Example\\In]\r\n@=\"default\"\r\n\"Word\"=\"now\"\r\n\"Gone\"=-\r\n\r\n[-HKEY_CURRENT_USER\\Software\\Old]\r\n\r\n")
	var written []string
	each := func(key, name string, value bool) { written = append(written, fmt.Sprint(key, " ", name, " ", value)) }
	EachWritten(file, each)
	const key = `HKEY_CURRENT_USER\Software\Example\In`
	if want := []string{key + "  false", key + "  true", key + " Word true"}; !slices.Equal(written, want) {
		t.Errorf("the file writes %q, want %q", written, want)
	}
	if EachWritten([]byte("no registry file"), each); len(written) != 3 {
		t.Error("a text that is no registry file writes something")
	}
}
