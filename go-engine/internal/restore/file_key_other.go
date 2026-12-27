// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package restore

import (
	"os"
	"syscall"
)

// fileKey is equal for two names exactly when os.SameFile holds for them.
type fileKey struct{ volume, index uint64 }

func fileKeyOf(_ string, info os.FileInfo) (fileKey, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileKey{}, false
	}
	return fileKey{uint64(stat.Dev), uint64(stat.Ino)}, true
}
