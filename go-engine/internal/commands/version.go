// Copyright 2025 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"github.com/Artexis10/endstate/go-engine/internal/config"
	"github.com/Artexis10/endstate/go-engine/internal/envelope"
)

// VersionData is the answer of `endstate version`.
type VersionData struct {
	Version string `json:"version"`
}

// String is the line that a person sees without --json.
func (v VersionData) String() string { return "endstate " + v.Version }

// RunVersion gives the version of this engine. It reads nothing else.
func RunVersion() (interface{}, *envelope.Error) {
	return VersionData{Version: config.ReadVersion(config.ResolveRepoRoot())}, nil
}
