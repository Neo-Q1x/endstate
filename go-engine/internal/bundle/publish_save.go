// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"fmt"
)

// CheckSave prepares a restore of a finished save, as restore and apply do before they change anything, and
// gives a SaveRefusedError when they would refuse it as a whole. Each other error says that nobody could look.
// Package commands has that preparation and sets it.
var CheckSave func(save string) error

// SaveRefusedError is the reason why restore and apply would refuse a save as a whole.
type SaveRefusedError struct{ Reason string }

func (e *SaveRefusedError) Error() string { return e.Reason }

// publishSave puts a finished save at destination. Every save that this engine makes goes through here.
func publishSave(temporary, destination string) error {
	if CheckSave != nil {
		var refused *SaveRefusedError
		if err := CheckSave(temporary); errors.As(err, &refused) {
			return fmt.Errorf("a restore would refuse the new save as a whole, so it was not written, and an earlier one is unchanged: %w", err)
		} else if err != nil {
			return fmt.Errorf("the new save could not be checked, so it was not written, and an earlier one is unchanged: %w", err)
		}
	}
	return replaceFileAtomically(temporary, destination)
}
