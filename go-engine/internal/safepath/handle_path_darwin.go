// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package safepath

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

func handlePath(file *os.File) (string, error) {
	var name [1024]byte // PATH_MAX, which F_GETPATH asks for
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		return "", errno
	}
	end := bytes.IndexByte(name[:], 0)
	if end < 0 {
		return "", ErrNoIdentity
	}
	return string(name[:end]), nil
}
