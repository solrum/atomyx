package mcp

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestToolArgumentFailureNamesTheArgumentAndNeverAFilePath(t *testing.T) {
	schema := compileToolSchema("probe_tool", jsObject(map[string]any{"id": jsStringMinLen(1)}))
	cases := map[string]string{
		`{"id":""}`: "argument '/id': length must be >= 1",
	}
	for raw, want := range cases {
		err := validateToolArguments(schema, json.RawMessage(raw))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("validate(%s) = %v, want it to contain %q", raw, err, want)
		}
		assertNoPath(t, err.Error())
	}

	required := compileToolSchema("probe_required", map[string]any{"type": "object", "required": []string{"id"}})
	err := validateToolArguments(required, json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "arguments: missing properties: 'id'") {
		t.Fatalf("missing property error = %v", err)
	}
	assertNoPath(t, err.Error())
}

func TestEveryRegisteredToolSchemaFailsWithoutLeakingTheWorkingDirectory(t *testing.T) {
	for name, schema := range toolValueConstraintSchemas {
		err := validateToolArguments(schema, json.RawMessage(`{"id":-1,"limit":-1,"nth":-1,"fraction":5,"durationMs":-1,"selector":{"nth":-1}}`))
		if err != nil {
			assertNoPath(t, name+": "+err.Error())
		}
	}
}

func assertNoPath(t *testing.T, text string) {
	t.Helper()
	cwd, _ := os.Getwd()
	if strings.Contains(text, "file://") || (cwd != "" && strings.Contains(text, cwd)) || strings.Contains(text, "-input.json") {
		t.Fatalf("message %q carries a path or a schema resource name", text)
	}
}
