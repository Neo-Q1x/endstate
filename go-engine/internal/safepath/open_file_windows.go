// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package safepath

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// OpenToRead opens the file that path leads to. The caller has to look what kind of file it got,
// and which one with RealPath and Identity: Windows follows a link at the end of path.
func OpenToRead(path string) (*os.File, error) { return os.Open(path) }

func openAny(path string) (*os.File, error) { return os.Open(path) }

// RealPath gives the place of an open file as Windows names it: with the long names, and with no
// link, junction or substituted drive on the way.
func RealPath(file *os.File) (string, error) { return finalPath(windows.Handle(file.Fd())) }

// Identity gives the identity of an open file, and how many names the file has.
func Identity(file *os.File) (id FileID, names uint64, err error) {
	return identityOfHandle(windows.Handle(file.Fd()))
}

// IdentityOf gives the identity of the file that path leads to. It reads no content.
func IdentityOf(path string) (FileID, error) {
	handle, err := openForAttributes(path)
	if err != nil {
		return FileID{}, err
	}
	defer windows.CloseHandle(handle)
	id, _, err := identityOfHandle(handle)
	return id, err
}

// IdentityIn gives the identity that info of this system already holds. Windows gives none.
func IdentityIn(os.FileInfo) (FileID, bool) { return FileID{}, false }

func identityOfHandle(handle windows.Handle) (FileID, uint64, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return FileID{}, 0, err
	}
	index := uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
	if !TellsFiles(index) {
		return FileID{}, 0, ErrNoIdentity
	}
	return FileID{Volume: uint64(info.VolumeSerialNumber), Index: index}, uint64(info.NumberOfLinks), nil
}

func realPlace(path string) (string, error) {
	handle, err := openForAttributes(path)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	return finalPath(handle)
}

func openForAttributes(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return handle, nil
}

// These are the forms of a place that Windows gives, all with the long names.
const (
	volumeLetter = 0x0
	volumeGUID   = 0x1
	volumeDevice = 0x2
)

// finalPath asks for the letter of the drive first. A volume without a letter has a name of its
// own, and the driver of a virtual drive can know only the name of the device. Each form is
// always the same for one place, so two of them compare.
func finalPath(handle windows.Handle) (place string, err error) {
	for _, form := range []uint32{volumeLetter, volumeGUID, volumeDevice} {
		var refused error
		if place, refused = finalPathIn(handle, form); refused == nil {
			return place, nil
		} else if err == nil {
			err = refused
		}
	}
	return "", err
}

func finalPathIn(handle windows.Handle, form uint32) (string, error) {
	for size := uint32(windows.MAX_PATH); ; {
		name := make([]uint16, size)
		needed, err := windows.GetFinalPathNameByHandle(handle, &name[0], size, form)
		if err != nil {
			return "", err
		}
		if needed >= size {
			size = needed + 1
			continue
		}
		place := windows.UTF16ToString(name[:needed])
		if share, ok := strings.CutPrefix(place, `\\?\UNC\`); ok {
			return `\\` + share, nil
		}
		if form == volumeDevice {
			return deviceName(place), nil
		} else if form == volumeGUID {
			return place, nil
		}
		return strings.TrimPrefix(place, `\\?\`), nil
	}
}
