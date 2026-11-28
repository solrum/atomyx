package iosdriver_test

import (
	"context"
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/transport"
)

func newEraseDriver(conn *fakeConn) *iosdriver.IosDriver {
	return iosdriver.New(conn, process.NewFake(), iosdriver.Options{Background: process.NewFakeBackground(), UDID: "SIM-1", Kind: iosdriver.KindSimulator})
}

func TestIosDriver_EraseText_ExactCountTypesDeleteCharacters(t *testing.T) {
	conn := newFakeConn()
	d := newEraseDriver(conn)

	if err := d.EraseText(context.Background(), 3); err != nil {
		t.Fatalf("EraseText() error = %v", err)
	}
	calls := conn.Calls()
	if len(calls) != 1 || calls[0].cmdType != "typeText" {
		t.Fatalf("calls = %+v, want one typeText call", calls)
	}
	if got, want := calls[0].args["text"], strings.Repeat("\u0008", 3); got != want {
		t.Fatalf("typeText text = %q, want %q", got, want)
	}
}

func TestIosDriver_EraseText_NonPositiveCountSendsNothing(t *testing.T) {
	conn := newFakeConn()
	d := newEraseDriver(conn)

	if err := d.EraseText(context.Background(), 0); err != nil {
		t.Fatalf("EraseText() error = %v", err)
	}
	if calls := conn.Calls(); len(calls) != 0 {
		t.Fatalf("calls = %+v, want none", calls)
	}
}

func TestIosDriver_EraseText_EraseAllUsesClearChain(t *testing.T) {
	conn := newFakeConn()
	d := newEraseDriver(conn)

	if err := d.EraseText(context.Background(), driver.EraseAll); err != nil {
		t.Fatalf("EraseText() error = %v", err)
	}
	calls := conn.Calls()
	if len(calls) != 1 || calls[0].cmdType != "clearFocusedInput" {
		t.Fatalf("calls = %+v, want one clearFocusedInput call", calls)
	}
}

func TestIosDriver_EraseText_NoFocusIsInputNotFocused(t *testing.T) {
	noFocusClear := &transport.AgentError{Message: `{"code":"clear-text-failed","focusedElementType":"unknown","hasHardwareKeyboard":true,"strategiesTried":["a"]}`}
	cases := []struct {
		name    string
		count   int
		command string
		err     error
	}{
		{"exact count", 3, "typeText", nil},
		{"clear all", driver.EraseAll, "clearFocusedInput", noFocusClear},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := newFakeConn()
			conn.Respond(tc.command, func(map[string]any) (map[string]any, error) {
				if tc.err != nil {
					return nil, tc.err
				}
				return map[string]any{"success": false}, nil
			})
			err := newEraseDriver(conn).EraseText(context.Background(), tc.count)
			if code, _, _ := diag.Describe(err); code != diag.CodeInputNotFocused {
				t.Fatalf("code = %q, want %q (err %v)", code, diag.CodeInputNotFocused, err)
			}
		})
	}
}

func TestIosDriver_EraseText_ClearFailureWithFocusStaysAgentRejected(t *testing.T) {
	conn := newFakeConn()
	conn.Respond("clearFocusedInput", func(map[string]any) (map[string]any, error) {
		return nil, &transport.AgentError{Message: `{"code":"clear-text-failed","focusedElementType":"XCUIElementType(rawValue: 49)"}`}
	})
	err := newEraseDriver(conn).EraseText(context.Background(), driver.EraseAll)
	if code, _, _ := diag.Describe(err); code == diag.CodeInputNotFocused {
		t.Fatalf("code = %q, a failed clear on a focused field is not a focus error", code)
	}
}
