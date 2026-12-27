// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package configdoc

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf16"
)

var notedHeader = regexp.MustCompile(`^(\[[^\[\]]*\])\s*[;#]`)

// INIHeader gives the name of the section that line opens. line has no space around it. A comment
// can follow the name, and the mark of a UTF-8 file can precede it.
func INIHeader(line string) (section string, ok bool) {
	line = strings.TrimPrefix(line, "\ufeff")
	if noted := notedHeader.FindStringSubmatch(line); noted != nil {
		line = noted[1]
	}
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", false
	}
	return line[1 : len(line)-1], true
}

// DecodeINIText gives the text of a file, and the byte order of one in UTF-16, which starts with its
// mark. Another file that has a zero byte is no text.
func DecodeINIText(data []byte) (string, binary.AppendByteOrder, bool) {
	var order binary.AppendByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	case bytes.IndexByte(data, 0) >= 0:
		return "", nil, false
	default:
		return string(data), nil, true
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.(binary.ByteOrder).Uint16(data[2*i:])
	}
	text := string(utf16.Decode(units))
	if strings.ContainsRune(text, 0) || !bytes.Equal(EncodeINIText(text, order), data) {
		return "", nil, false
	}
	return text, order, true
}

// EncodeINIText is the reverse of DecodeINIText.
func EncodeINIText(text string, order binary.AppendByteOrder) []byte {
	if order == nil {
		return []byte(text)
	}
	data := make([]byte, 0, 2*len(text))
	for _, unit := range utf16.Encode([]rune(text)) {
		data = order.AppendUint16(data, unit)
	}
	return data
}

var iniNote = regexp.MustCompile(`[ \t][;#]\s`)

// INIWithoutKeys reports that content has lines of text and none of them is a key with "=", or that
// it has such lines in UTF-16. Only the text as a whole has a meaning then. A "=" in a comment at
// the end of a line, or in a quoted text, separates no key.
func INIWithoutKeys(data []byte) bool {
	content, order, ok := DecodeINIText(data)
	if !ok {
		return true
	}
	words := false
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if _, header := INIHeader(line); header || line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		words = true
		if note := iniNote.FindStringIndex(line); note != nil {
			line = line[:note[0]]
		}
		quotes := 0
		for at, r := range line {
			switch {
			case r == '"':
				quotes++
			case r == '=' && at > 0 && quotes%2 == 0 && order == nil:
				return false
			}
		}
	}
	return words
}
