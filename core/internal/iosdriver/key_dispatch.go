package iosdriver

import (
	"context"
	"unicode"
	"unicode/utf8"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
)

const (
	keyBackspace = "backspace"

	// backspaceCharacter is the character XCUITest's keyboard key
	// delete maps to, so typing it removes exactly one character.
	backspaceCharacter = "\u0008"
	keyReturn          = "return"

	literalKeyStrategy = "typed_literal"
	deleteKeyStrategy  = "erase_one"

	supportedKeysSummary = "back, home, enter (or return), delete (or backspace), space, " +
		"or a single printable character such as a, 1 or @"
)

// pressKeyRoute classifies a key for the iOS runner. The runner's
// pressKey command types any name it does not recognize as literal
// text, so the host must never forward a name the runner has no
// strategy for.
type pressKeyRoute int

const (
	routeUnsupported pressKeyRoute = iota
	routeRunner
	routeLiteral
	routeErase
)

// routePressKey decides how a key is performed and, for a literal
// route, the text to type. A single printable character is typed
// as-is because a hardware key on iOS produces text, not a key code.
func routePressKey(key driver.KeyCode) (pressKeyRoute, string) {
	switch string(key) {
	case string(driver.KeyBack), string(driver.KeyHome), string(driver.KeyEnter):
		return routeRunner, string(key)
	case keyReturn:
		return routeRunner, string(driver.KeyEnter)
	case string(driver.KeyDelete), keyBackspace:
		return routeErase, ""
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

// pressLiteral types text into the focused element through the same
// path as InputText and reports it as a verified key press.
func (d *IosDriver) pressLiteral(ctx context.Context, text string) (driver.KeyResult, error) {
	if err := d.InputText(ctx, text); err != nil {
		return driver.KeyResult{}, err
	}
	return driver.KeyResult{Ok: true, Reason: literalKeyStrategy}, nil
}

// pressErase removes one character before the caret by typing the
// delete character. The runner's clear command is not used because it
// clears the whole field and ignores a count of one.
func (d *IosDriver) pressErase(ctx context.Context) (driver.KeyResult, error) {
	if err := d.InputText(ctx, backspaceCharacter); err != nil {
		return driver.KeyResult{}, err
	}
	return driver.KeyResult{Ok: true, Reason: deleteKeyStrategy}, nil
}

func keyUnsupported(key driver.KeyCode) error {
	return diag.NewKeyUnsupported(string(key), supportedKeysSummary)
}
