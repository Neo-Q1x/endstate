// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package configdoc

// JSONSize says what a JSON text costs once it is decoded.
type JSONSize struct {
	Values int // everything between two commas, at any depth, and each list and object
	Rows   int // the commas of the lists and objects right below the top
	Depth  int
}

// MeasureJSON counts without decoding, because a short text can need a lot of memory: "{}," has
// three bytes. It takes no notice of errors in the text, and a comment counts as text.
func MeasureJSON(text []byte) JSONSize {
	var size JSONSize
	depth, inString := 0, false
	for i := 0; i < len(text); i++ {
		switch char := text[i]; {
		case inString && char == '\\':
			i++
		case char == '"':
			inString = !inString
		case inString:
		case char == '[' || char == '{':
			depth++
			size.Values++
			size.Depth = max(size.Depth, depth)
		case char == ']' || char == '}':
			depth--
		case char == ',':
			size.Values++
			if depth == 2 {
				size.Rows++
			}
		}
	}
	return size
}
