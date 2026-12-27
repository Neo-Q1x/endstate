// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package config

import "strings"

// Expand replaces ${name} and $name in text with value(name). It gives what os.Expand gives, and its time
// grows with the length of text.
func Expand(text string, value func(name string) string) string {
	var expanded strings.Builder
	lastClosing := strings.LastIndexByte(text, '}')
	for done := 0; ; {
		dollar := strings.IndexByte(text[done:], '$')
		if dollar < 0 || done+dollar == len(text)-1 {
			if done == 0 {
				return text
			}
			expanded.WriteString(text[done:])
			return expanded.String()
		}
		expanded.WriteString(text[done : done+dollar])
		start := done + dollar + 1
		name, end := variableAt(text, start, lastClosing)
		if end == start {
			expanded.WriteByte('$') // no variable
		} else if name != "" {
			expanded.WriteString(value(name))
		}
		done = end
	}
}

// variableAt gives the variable whose "$" is before start, and where the text after it begins. A "${"
// that never ends and a "${}" are variables without a name.
func variableAt(text string, start, lastClosing int) (name string, end int) {
	if text[start] == '{' {
		if start > lastClosing {
			return "", start + 1
		}
		end = start + strings.IndexByte(text[start:], '}')
		return text[start+1 : end], end + 1
	}
	if strings.IndexByte("*#$@!?-0123456789", text[start]) >= 0 {
		return text[start : start+1], start + 1
	}
	for end = start; end < len(text) && isNameByte(text[end]); end++ {
	}
	return text[start:end], end
}

func isNameByte(char byte) bool {
	return char == '_' || '0' <= char && char <= '9' || 'a' <= char && char <= 'z' || 'A' <= char && char <= 'Z'
}
