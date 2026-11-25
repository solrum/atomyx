package mcp

import (
	"errors"
	"testing"

	"dev.atomyx/internal/diag"
	mockdriver "dev.atomyx/internal/driver/mock"
)

func TestRunScriptReportsADriverRefusalWithItsOwnMessage(t *testing.T) {
	const message = "the app in front is not known to the driver, launch it with launchApp first"
	drv := mockdriver.New()
	drv.StageHierarchy(sampleTree())
	drv.PressKeyErr = diag.New(diag.CodeAgentRejected, message, diag.AgentRejectedRemedy, errors.New("raw wire text"))
	r := newRunServerWith(t, func(deps *ServerDeps) {
		deps.Factory = singleMockDriverFactory{driver: drv}
	})
	selectMockDevice(t, r.cs, t.Context())

	script := "appId: com.example.app\nname: Smoke\nsteps:\n  - back\n"
	decoded := r.call("run_script", map[string]any{"script": script})
	if decoded["ok"] != false {
		t.Fatalf("run_script: got %v, want ok:false", decoded)
	}
	steps, ok := decoded["steps"].([]any)
	if !ok || len(steps) != 1 {
		t.Fatalf("run_script steps: got %v, want a single entry", decoded["steps"])
	}
	step0 := steps[0].(map[string]any)
	if step0["ok"] != false || step0["detail"] != message {
		t.Fatalf("run_script steps[0]: got %v, want ok:false with detail %q", step0, message)
	}
	// Steps on the wire carry no code, so the recorded run is where the
	// refusal's code is observable.
	if meta := r.onlyMeta(t); meta.ErrorCode != diag.CodeAgentRejected {
		t.Fatalf("recorded run error code = %q, want %q", meta.ErrorCode, diag.CodeAgentRejected)
	}
}
