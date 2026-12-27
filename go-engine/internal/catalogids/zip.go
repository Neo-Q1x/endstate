// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package catalogids

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

var errNothingThere = errors.New("there is nothing at the address")

const (
	maxZip     = 1 << 30 // of a package, which can hold a whole installer
	maxZipFile = 1 << 20 // of a text in a package
)

// openZip loads a .zip into a temporary file. The server of Chocolatey refuses a request for a part of one.
func (r *Reader) openZip(ctx context.Context, address string) (files *zip.Reader, done func(), err error) {
	response, err := r.request(ctx, http.MethodGet, address)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return nil, nil, errNothingThere
	default:
		return nil, nil, fmt.Errorf("%s answered %s", address, response.Status)
	}
	file, err := os.CreateTemp("", "endstate-catalog-ids-*.zip")
	if err != nil {
		return nil, nil, err
	}
	done = func() {
		file.Close()
		os.Remove(file.Name())
	}
	size, err := io.Copy(file, io.LimitReader(response.Body, maxZip+1))
	if err == nil && size > maxZip {
		err = errors.New("the package is too large")
	}
	if err == nil {
		files, err = zip.NewReader(file, size)
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return files, done, nil
}

func readZipFile(file *zip.File) ([]byte, error) {
	content, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer content.Close()
	text, err := io.ReadAll(io.LimitReader(content, maxZipFile+1))
	if err == nil && len(text) > maxZipFile {
		err = fmt.Errorf("%s is too large", file.Name)
	}
	return bytes.TrimPrefix(text, []byte("\xef\xbb\xbf")), err
}
