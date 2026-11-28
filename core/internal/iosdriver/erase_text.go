package iosdriver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/transport"
)

// clearFailureCode and unknownFocusedElement identify the runner's
// clear failure diagnostic for a screen where no element holds
// keyboard focus.
const (
	clearFailureCode      = "clear-text-failed"
	unknownFocusedElement = "unknown"
)

// EraseText erases count characters before the caret.
//
// Platform notes:
//   - a count below driver.EraseAll types that many delete characters,
//     so exactly count characters are removed, or fewer when the field
//     holds fewer.
//   - driver.EraseAll or more runs the runner's whole-field clear
//     chain, which is faster than typing a delete per character.
//   - both paths report a screen with no focused field as
//     INPUT_NOT_FOCUSED.
func (d *IosDriver) EraseText(ctx context.Context, count int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if count >= driver.EraseAll {
		return d.clearFocusedField(ctx)
	}
	if count <= 0 {
		return nil
	}
	return d.InputText(ctx, strings.Repeat(backspaceCharacter, count))
}

func (d *IosDriver) clearFocusedField(ctx context.Context) error {
	err := d.conn.CallInto(ctx, "clearFocusedInput", map[string]any{"maxDeletes": driver.EraseAll}, nil)
	if err != nil && isNoFocusClearFailure(err) {
		return newInputNotFocused(err)
	}
	return d.failInput(err)
}

// isNoFocusClearFailure reports whether err is the runner's clear
// diagnostic for a screen with no focused element. The runner encodes
// that diagnostic as a JSON message.
func isNoFocusClearFailure(err error) bool {
	var agentErr *transport.AgentError
	if !errors.As(err, &agentErr) {
		return false
	}
	var diagnostic struct {
		Code               string `json:"code"`
		FocusedElementType string `json:"focusedElementType"`
	}
	if json.Unmarshal([]byte(agentErr.Message), &diagnostic) != nil {
		return false
	}
	return diagnostic.Code == clearFailureCode && diagnostic.FocusedElementType == unknownFocusedElement
}
