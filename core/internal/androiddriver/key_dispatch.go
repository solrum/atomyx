package androiddriver

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/transport"
)

const (
	keyReturn    = "return"
	keyBackspace = "backspace"

	// agentKeyEnter and agentKeyDelete are the names the agent's key
	// route accepts for the focused-field keys.
	agentKeyEnter  = "enter"
	agentKeyDelete = "delete"

	// agentCodeInputNotFocused is the code the agent's key route sets
	// when no editable field has input focus.
	agentCodeInputNotFocused = "INPUT_NOT_FOCUSED"

	// noKeyboardRejectionPrefix starts the reason the agent gives when
	// it found neither a system keyboard nor an on-screen keypad to type
	// through, which is what a text entry with no focused field meets.
	noKeyboardRejectionPrefix = "no system IME visible"

	literalKeyStrategy = "typed_literal"

	supportedKeysSummary = "back, home, enter (or return), delete (or backspace), space, " +
		"or a single printable character such as a, 1 or @"

	inputNotFocusedMessage = "nothing was typed because no input field has keyboard focus"
	inputNotFocusedRemedy  = "Tap the input field so it has focus, then press the key again."
)

type pressKeyRoute int

const (
	routeUnsupported pressKeyRoute = iota
	routeAgentKey
	routeLiteral
)

// routePressKey decides how a key is performed. It returns the key
// name for the agent's key route or the text to type, so an
// unrecognized key never reaches the wire.
func routePressKey(key driver.KeyCode) (pressKeyRoute, string) {
	switch string(key) {
	case string(driver.KeyBack), string(driver.KeyHome):
		return routeAgentKey, string(key)
	case string(driver.KeyEnter), keyReturn:
		return routeAgentKey, agentKeyEnter
	case string(driver.KeyDelete), keyBackspace:
		return routeAgentKey, agentKeyDelete
	case string(driver.KeySpace):
		return routeLiteral, " "
	}
	if utf8.RuneCountInString(string(key)) == 1 && isPrintable(string(key)) {
		return routeLiteral, string(key)
	}
	return routeUnsupported, ""
}

func isPrintable(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r != utf8.RuneError && unicode.IsPrint(r)
}

func newInputNotFocused(cause error) error {
	return diag.New(diag.CodeInputNotFocused, inputNotFocusedMessage, inputNotFocusedRemedy, cause)
}

// pressAgentKey sends a key name to the agent. A reply that names a
// missing focus becomes INPUT_NOT_FOCUSED, and any other refusal is
// reported through the result so the caller can try another route.
func (d *AndroidDriver) pressAgentKey(ctx context.Context, req transport.KeyRequest) (driver.KeyResult, error) {
	res, err := d.transport.PressKey(ctx, req)
	if err != nil {
		return driver.KeyResult{}, d.fail(err)
	}
	if res.Ok {
		return driver.KeyResult{Ok: true}, nil
	}
	if res.Code == agentCodeInputNotFocused {
		return driver.KeyResult{}, newInputNotFocused(nil)
	}
	return driver.KeyResult{Ok: false, Reason: res.Reason}, nil
}

// pressLiteral types text through the same path as InputText. A
// rejection that says the agent found no keyboard to type through is
// reported as a missing focus.
func (d *AndroidDriver) pressLiteral(ctx context.Context, text string) (driver.KeyResult, error) {
	if err := d.InputText(ctx, text); err != nil {
		var rejection *TypeRejectionError
		if errors.As(err, &rejection) && rejection.Typed == 0 &&
			strings.HasPrefix(rejection.Reason, noKeyboardRejectionPrefix) {
			return driver.KeyResult{}, newInputNotFocused(err)
		}
		return driver.KeyResult{}, err
	}
	return driver.KeyResult{Ok: true, Reason: literalKeyStrategy}, nil
}

// eraseCharacters removes exactly count characters before the caret
// through the agent's delete key, in one call, or fewer when the field
// holds fewer.
func (d *AndroidDriver) eraseCharacters(ctx context.Context, count int) error {
	if count <= 0 {
		return nil
	}
	res, err := d.pressAgentKey(ctx, transport.KeyRequest{Key: agentKeyDelete, Count: count})
	if err != nil {
		return err
	}
	if !res.Ok {
		return d.fail(&TypeRejectionError{Reason: res.Reason})
	}
	return nil
}
