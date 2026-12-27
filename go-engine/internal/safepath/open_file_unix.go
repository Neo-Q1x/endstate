// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package safepath

import (
	"os"
	"path/filepath"
	"syscall"
)

// OpenToRead opens the file at path. It fails when path itself is a link, and it does not wait
// for the other end of a pipe. The caller has to look what kind of file it got.
func OpenToRead(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}

// openAny opens what path leads to, also through links, and does not wait for the other end of a pipe.
func openAny(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}

// RealPath gives the place of an open file, with no link on the way to it. At the moment of the
// answer that place holds this file.
func RealPath(file *os.File) (string, error) {
	opened, err := file.Stat()
	if err != nil {
		return "", err
	}
	for _, ask := range []func() (string, error){
		func() (string, error) { return handlePath(file) },
		func() (string, error) { return filepath.EvalSymlinks(file.Name()) },
	} {
		place, err := ask()
		if err != nil || !filepath.IsAbs(place) {
			continue
		}
		if there, err := os.Lstat(place); err == nil && os.SameFile(there, opened) {
			return place, nil
		}
	}
	return "", ErrNoIdentity
}

// Identity gives the identity of an open file, and how many names the file has.
func Identity(file *os.File) (id FileID, names uint64, err error) {
	info, err := file.Stat()
	if err != nil {
		return FileID{}, 0, err
	}
	return identityIn(info)
}

// IdentityOf gives the identity of the file that path leads to. It opens nothing.
func IdentityOf(path string) (FileID, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileID{}, err
	}
	id, _, err := identityIn(info)
	return id, err
}

// IdentityIn gives the identity that info of this system already holds, if it does.
func IdentityIn(info os.FileInfo) (FileID, bool) {
	id, _, err := identityIn(info)
	return id, err == nil
}

func identityIn(info os.FileInfo) (FileID, uint64, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !TellsFiles(uint64(stat.Ino)) {
		return FileID{}, 0, ErrNoIdentity
	}
	return FileID{Volume: uint64(stat.Dev), Index: uint64(stat.Ino)}, uint64(stat.Nlink), nil
}

func realPlace(path string) (string, error) {
	place, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(place)
}
