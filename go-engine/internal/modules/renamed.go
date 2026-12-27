// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package modules

import "strings"

// renamed gives the module that took over another one, by the name that saves, setups and
// commands of people still have. A module file cannot say this: a save holds a copy of it, and
// an engine of an earlier release refuses a copy with a field that it does not know.
var renamed = map[string]string{"apps.intellij-idea-ultimate": "apps.intellij-idea"}

// CurrentID gives the name that a module has today, for its earlier name with or without
// "apps.", and every other name as it is.
func CurrentID(id string) string {
	if now, ok := renamed[id]; ok {
		return now
	}
	if now, ok := renamed["apps."+id]; ok {
		return strings.TrimPrefix(now, "apps.")
	}
	return id
}
