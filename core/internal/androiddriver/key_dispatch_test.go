package androiddriver_test

import (
	"context"
	"strings"
	"testing"

	"dev.atomyx/internal/androiddriver"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/transport"
)

func newKeyDriver(tr *fakeTransport) *androiddriver.AndroidDriver {
	return androiddriver.New(tr, process.NewFake(), androiddriver.Options{Serial: "S1"})
}

func TestAndroidDriver_PressKey_AgentKeyRoutes(t *testing.T) {
	cases := []struct {
		key  driver.KeyCode
		want string
	}{
		{driver.KeyBack, "back"},
		{driver.KeyHome, "home"},
		{driver.KeyEnter, "enter"},
		{"return", "enter"},
		{driver.KeyDelete, "delete"},
		{"backspace", "delete"},
	}
	for _, tc := range cases {
		t.Run(string(tc.key), func(t *testing.T) {
			tr := newFakeTransport()
			res, err := newKeyDriver(tr).PressKey(context.Background(), tc.key)
			if err != nil || !res.Ok {
				t.Fatalf("PressKey(%q) = %+v, %v, want ok", tc.key, res, err)
			}
			if tr.lastPressKey.Key != tc.want {
				t.Fatalf("agent key = %q, want %q", tr.lastPressKey.Key, tc.want)
			}
		})
	}
}

func TestAndroidDriver_PressKey_LiteralKeysTypeThroughInputText(t *testing.T) {
	cases := map[driver.KeyCode]string{"a": "a", "1": "1", "@": "@", driver.KeySpace: " "}
	for key, want := range cases {
		tr := newFakeTransport()
		res, err := newKeyDriver(tr).PressKey(context.Background(), key)
		if err != nil || !res.Ok {
			t.Fatalf("PressKey(%q) = %+v, %v, want ok", key, res, err)
		}
		if tr.lastTypeKb.Text != want {
			t.Fatalf("typed %q, want %q", tr.lastTypeKb.Text, want)
		}
		if tr.lastPressKey.Key != "" {
			t.Fatalf("key route used for literal %q", key)
		}
	}
}

func TestAndroidDriver_PressKey_UnsupportedKeyFailsBeforeAnyWireCall(t *testing.T) {
	for _, key := range []driver.KeyCode{"tab", "escape", "ab", ""} {
		tr := newFakeTransport()
		_, err := newKeyDriver(tr).PressKey(context.Background(), key)
		code, message, remedy := diag.Describe(err)
		if code != diag.CodeKeyUnsupported {
			t.Fatalf("PressKey(%q) code = %q, want %q", key, code, diag.CodeKeyUnsupported)
		}
		if !strings.Contains(remedy, "enter (or return)") {
			t.Fatalf("remedy = %q, want the accepted keys", remedy)
		}
		if key != "" && !strings.Contains(message, string(key)) {
			t.Fatalf("message = %q, want it to name the key", message)
		}
		if tr.calls.Load() != 0 {
			t.Fatalf("PressKey(%q) made %d wire calls, want 0", key, tr.calls.Load())
		}
	}
}

func TestAndroidDriver_PressKey_AgentNoFocusIsInputNotFocused(t *testing.T) {
	for _, key := range []driver.KeyCode{driver.KeyEnter, driver.KeyDelete} {
		tr := newFakeTransport()
		tr.pressKeyResp = transport.KeyResponse{Ok: false, Code: "INPUT_NOT_FOCUSED"}
		_, err := newKeyDriver(tr).PressKey(context.Background(), key)
		if code, _, _ := diag.Describe(err); code != diag.CodeInputNotFocused {
			t.Fatalf("PressKey(%q) code = %q, want %q", key, code, diag.CodeInputNotFocused)
		}
	}
}

func TestAndroidDriver_PressKey_RefusalWithoutCodeIsReportedInTheResult(t *testing.T) {
	tr := newFakeTransport()
	tr.pressKeyResp = transport.KeyResponse{Ok: false, Reason: "The focused field has no editor action to perform."}
	res, err := newKeyDriver(tr).PressKey(context.Background(), driver.KeyEnter)
	if err != nil {
		t.Fatalf("PressKey() error = %v, want the refusal in the result", err)
	}
	if res.Ok || res.Reason != tr.pressKeyResp.Reason {
		t.Fatalf("PressKey() = %+v, want not ok with the agent reason", res)
	}
}

func TestAndroidDriver_PressKey_LiteralWithNoKeyboardIsInputNotFocused(t *testing.T) {
	tr := newFakeTransport()
	tr.typeKbResp = &transport.TypeKeyboardResult{
		Reason: "no keypad detected",
		Code:   "INPUT_NOT_FOCUSED",
		Total:  1,
	}
	_, err := newKeyDriver(tr).PressKey(context.Background(), "a")
	if code, _, _ := diag.Describe(err); code != diag.CodeInputNotFocused {
		t.Fatalf("code = %q, want %q", code, diag.CodeInputNotFocused)
	}
}

func TestAndroidDriver_EraseText_BelowEraseAllDeletesExactlyCount(t *testing.T) {
	tr := newFakeTransport()
	if err := newKeyDriver(tr).EraseText(context.Background(), 3); err != nil {
		t.Fatalf("EraseText(3) error = %v", err)
	}
	if got := tr.lastPressKey; got.Key != "delete" || got.Count != 3 {
		t.Fatalf("agent request = %+v, want delete with count 3", got)
	}
}

func TestAndroidDriver_EraseText_NonPositiveCountDoesNothing(t *testing.T) {
	tr := newFakeTransport()
	if err := newKeyDriver(tr).EraseText(context.Background(), 0); err != nil {
		t.Fatalf("EraseText(0) error = %v", err)
	}
	if tr.calls.Load() != 0 {
		t.Fatalf("EraseText(0) made %d wire calls, want 0", tr.calls.Load())
	}
}

func TestAndroidDriver_EraseText_CountPathWithNoFocusIsInputNotFocused(t *testing.T) {
	tr := newFakeTransport()
	tr.pressKeyResp = transport.KeyResponse{Code: "INPUT_NOT_FOCUSED"}
	err := newKeyDriver(tr).EraseText(context.Background(), 2)
	if code, _, _ := diag.Describe(err); code != diag.CodeInputNotFocused {
		t.Fatalf("code = %q, want %q", code, diag.CodeInputNotFocused)
	}
}

func TestAndroidDriver_EraseText_EraseAllClearsTheWholeField(t *testing.T) {
	tr := newFakeTransport()
	if err := newKeyDriver(tr).EraseText(context.Background(), driver.EraseAll); err != nil {
		t.Fatalf("EraseText(EraseAll) error = %v", err)
	}
	if tr.lastPressKey.Key != "" {
		t.Fatalf("EraseAll used the key route: %+v", tr.lastPressKey)
	}
}

func TestAndroidDriver_PressKey_LiteralRejectionWithoutCodeStaysAgentRejected(t *testing.T) {
	tr := newFakeTransport()
	tr.typeKbResp = &transport.TypeKeyboardResult{
		Reason: "no system IME visible AND no on-screen keypad detected. Focus the target field.",
		Total:  1,
	}
	_, err := newKeyDriver(tr).PressKey(context.Background(), "a")
	if code, _, _ := diag.Describe(err); code != diag.CodeAgentRejected {
		t.Fatalf("code = %q, want %q", code, diag.CodeAgentRejected)
	}
}
