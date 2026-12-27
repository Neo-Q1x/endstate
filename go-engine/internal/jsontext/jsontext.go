// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

// Package jsontext writes the JSON that people and the app read: answers, events and setup files.
// The functions of encoding/json write "<", ">" and "&" as six characters each, for a page of a
// browser. Here they stay one character. Both texts have the same value.
//
// What has a digest over its bytes keeps encoding/json, and so do the files of other programs.
package jsontext

import (
	"bytes"
	"encoding/json"
	"io"
)

// Marshal is json.Marshal without the escapes for a page of a browser. The outer encoder keeps what a
// MarshalJSON method gives, so such a method uses this one too.
func Marshal(value any) ([]byte, error) {
	return MarshalIndent(value, "")
}

// MarshalIndent is json.MarshalIndent without a prefix, and otherwise as Marshal.
func MarshalIndent(value any, indent string) ([]byte, error) {
	var text bytes.Buffer
	if err := write(&text, value, indent); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(text.Bytes(), []byte("\n")), nil
}

// Write gives out the text of Marshal and a line end, without another copy of a long text. It writes
// nothing for a value that has no JSON.
func Write(out io.Writer, value any) error {
	return write(out, value, "")
}

func write(out io.Writer, value any, indent string) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)
	return encoder.Encode(value)
}

// Size is the number of bytes that Marshal writes for text between the two quotes.
func Size(text string) int {
	size := len(text)
	for i := range len(text) {
		switch char := text[i]; {
		case char == '"', char == '\\', char == '\b', char == '\f', char == '\n', char == '\r', char == '\t':
			size++ // a backslash before it
		case char < ' ':
			size += 5 // \u0000
		case char == 0xE2 && i+2 < len(text) && text[i+1] == 0x80 && text[i+2]&^1 == 0xA8:
			size += 3 // the two line separators have three bytes, and six when they are written
		}
	}
	return size
}
