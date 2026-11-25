package mcp

import (
	"errors"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	mockdriver "dev.atomyx/internal/driver/mock"
	"dev.atomyx/internal/storage"
)

func TestRunScriptReportsADriverRefusalWithItsOwnMessage(t *testing.T) {
	const message = "the app in front is not known to the driver, launch it with launchApp first"
	drv := mockdriver.New()
	drv.StageHierarchy(sampleTree())
	drv.PressKeyErr = diag.New(diag.CodeAgentRejected, message, diag.AgentRejectedRemedy, errors.New("raw wire text"))
	cs, ctx := testServer(t, ServerDeps{
		Probe:   device.NewStaticProbe(),
		Factory: singleMockDriverFactory{driver: drv},
		Storage: storage.NewInMemoryStorage(),
	})
	selectMockDevice(t, cs, ctx)

	script := "appId: com.example.app\nname: Smoke\nsteps:\n  - back\n"
	result, decoded := callTool(t, cs, ctx, "run_script", map[string]any{"script": script})
	if result.IsError {
		t.Fatalf("run_script: unexpected isError: %v", decoded)
	}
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
}
