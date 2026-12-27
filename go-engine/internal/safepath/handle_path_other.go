// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !linux && !darwin

package safepath

import "os"

func handlePath(*os.File) (string, error) { return "", ErrNoIdentity }
