// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package restore

import (
	"os"

	"golang.org/x/sys/windows"
)

// fileKey is equal for two names exactly when os.SameFile holds for them.
type fileKey struct{ volume, index uint64 }

// fileKeyOf asks for the identity in the way of os.SameFile: it opens the name itself and not
// what a link leads to, and asks for no right to read it.
func fileKeyOf(path string, _ os.FileInfo) (fileKey, bool) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fileKey{}, false
	}
	handle, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fileKey{}, false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return fileKey{}, false
	}
	return fileKey{uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)}, true
}
