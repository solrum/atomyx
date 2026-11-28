package cli

import (
	"bytes"
	"strings"
	"testing"

	"dev.atomyx/internal/runner"
	"dev.atomyx/internal/scenario"
)

func scenarioWith(result runner.ScriptResult) scenario.ScenarioResult {
	return scenario.ScenarioResult{
		ScenarioName: "demo",
		TotalScripts: 1,
		Scripts: []scenario.ScenarioScriptResult{{
			ScriptPath: "api-capture-assert.yml",
			Status:     scenario.StatusFailed,
			Result:     &result,
		}},
	}
}

func TestPrintScenarioResultNamesTheAbortOfAFailedScript(t *testing.T) {
	var out bytes.Buffer
	printScenarioResult(&out, scenarioWith(runner.ScriptResult{Abort: &runner.RunAbort{
		Code:    "PROXY_REQUIRED",
		Message: "this script needs network capture",
		Remedy:  "Pass --proxy file:<path>.",
	}}))
	for _, want := range []string{"Aborted [PROXY_REQUIRED]: this script needs network capture", "Pass --proxy file:<path>."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPrintScenarioResultNamesTheFailedStepDetail(t *testing.T) {
	var out bytes.Buffer
	detail := "element not found"
	failed := 1
	printScenarioResult(&out, scenarioWith(runner.ScriptResult{
		FailedAtStep: &failed,
		Steps: []runner.StepResult{
			{StepIndex: 0, Command: "launchApp", Ok: true},
			{StepIndex: 1, Command: "tap", Detail: &detail},
		},
	}))
	if !strings.Contains(out.String(), "Step 2 tap: element not found") {
		t.Fatalf("output lacks the failed step detail:\n%s", out.String())
	}
}

func TestPrintScenarioResultStatesAFailedStepWithNoDetail(t *testing.T) {
	var out bytes.Buffer
	failed := 0
	printScenarioResult(&out, scenarioWith(runner.ScriptResult{
		FailedAtStep: &failed,
		Steps:        []runner.StepResult{{StepIndex: 0, Command: "tap"}},
	}))
	if !strings.Contains(out.String(), "Step 1 tap failed with no detail") {
		t.Fatalf("output lacks the failed step line:\n%s", out.String())
	}
}
