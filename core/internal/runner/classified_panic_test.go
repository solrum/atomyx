package runner

import (
	"errors"
	"fmt"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/script"
)

const appNotKnownMessage = "the app in front is not known to the driver, launch it with launchApp first"

type stringPanicCommand struct{}

func (stringPanicCommand) Command() string { return script.CommandBack }
func (stringPanicCommand) Execute(script.ScriptStep, *CommandContext) CommandResult {
	panic("boom")
}

func TestExecute_ClassifiedDriverRefusalIsAnOrdinaryStepFailure(t *testing.T) {
	refusal := diag.New(diag.CodeAgentRejected, appNotKnownMessage, diag.AgentRejectedRemedy, errors.New("raw wire text"))
	cases := []struct {
		name string
		err  error
	}{
		{"coded error", refusal},
		{"coded error wrapped with transport text", fmt.Errorf("POST /actions/back on 127.0.0.1:22087: %w", refusal)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := newTestRunner()
			logger := newCapturingLogger()
			tr.runner.deps.Logger = logger
			tr.runner.stepLog = logger
			tr.driver.PressKeyErr = tc.err

			result := run(t, tr, "appId: com.test\n---\n- back\n")

			step := lastStep(t, result)
			if result.Ok || step.Ok {
				t.Fatalf("result = %s, want a failed step", debugSteps(result.Steps))
			}
			if got := detail(step); got != appNotKnownMessage {
				t.Fatalf("detail = %q, want %q", got, appNotKnownMessage)
			}
			if step.Code != diag.CodeAgentRejected {
				t.Fatalf("code = %q, want %q", step.Code, diag.CodeAgentRejected)
			}
			for _, e := range *logger.errors {
				if e.msg == "command handler panicked" {
					t.Fatalf("logged a classified refusal as a handler panic: %+v", e)
				}
			}
			assertClassifiedDebugLog(t, logger, fmt.Sprintf("%v: raw wire text", tc.err))
		})
	}
}

func assertClassifiedDebugLog(t *testing.T, logger *capturingLogger, want string) {
	t.Helper()
	for _, e := range *logger.debugs {
		if e.msg == "command handler failed with a classified error" {
			if got := e.ctx["error"]; got != want {
				t.Fatalf("debug log error = %v, want %q", got, want)
			}
			return
		}
	}
	t.Fatalf("no debug log for the classified error, got %+v", *logger.debugs)
}

func TestExecute_ClassifiedLogTextIncludesTheCodedCause(t *testing.T) {
	cases := []struct {
		name string
		rec  any
		want string
	}{
		{"coded error with a cause", diag.New(diag.CodeAgentRejected, "refused", "", errors.New("wire")), "refused: wire"},
		{"coded error without a cause", diag.New(diag.CodeAgentRejected, "refused", "", nil), "refused"},
		{"non-error value", "boom", "boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifiedLogText(tc.rec); got != tc.want {
				t.Fatalf("classifiedLogText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExecute_UnclassifiedPanicStillReportsAnException(t *testing.T) {
	cases := []struct {
		name    string
		command CommandDefinition
		driver  error
		want    string
	}{
		{"non-error value", stringPanicCommand{}, nil, "Exception: boom"},
		{"error with no diag code", panicCommand{}, nil, "Exception: boom"},
		{"driver error with no diag code", nil, errors.New("unclassified"), "Exception: unclassified"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tr *testRunner
			if tc.command != nil {
				tr = newTestRunner(tc.command)
			} else {
				tr = newTestRunner()
			}
			tr.driver.PressKeyErr = tc.driver

			result := run(t, tr, "appId: com.test\n---\n- back\n")

			step := lastStep(t, result)
			if got := detail(step); got != tc.want {
				t.Fatalf("detail = %q, want %q", got, tc.want)
			}
			if step.Code != "" {
				t.Fatalf("code = %q, want empty for an unclassified failure", step.Code)
			}
		})
	}
}
