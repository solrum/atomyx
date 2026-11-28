package mcpconfig

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
)

var targets = []Target{
	{Platform: "android", ID: "emulator-5554"},
	{Platform: "ios", ID: "00000000-0000-0000-0000-00000000AB12"},
}

func TestServersBuildsOneBoundEntryPerDevice(t *testing.T) {
	servers, err := Servers(ClientClaudeCode, "/bin/atomyx-mcp", targets)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 {
		t.Fatalf("got %d servers, want 2", len(servers))
	}
	if servers[0].Name != "atomyx-android-or5554" || servers[1].Name != "atomyx-ios-00ab12" {
		t.Errorf("names: got %q and %q", servers[0].Name, servers[1].Name)
	}
	want := []string{"--platform", "ios", "--device", "00000000-0000-0000-0000-00000000AB12"}
	if strings.Join(servers[1].Args, " ") != strings.Join(want, " ") {
		t.Errorf("args: got %v, want %v", servers[1].Args, want)
	}
	if servers[0].Type != "stdio" {
		t.Errorf("claude-code type: got %q, want stdio", servers[0].Type)
	}
}

func TestServersCursorEntriesCarryNoType(t *testing.T) {
	servers, err := Servers(ClientCursor, "/bin/atomyx-mcp", targets[:1])
	if err != nil {
		t.Fatal(err)
	}
	if servers[0].Type != "" {
		t.Errorf("cursor type: got %q, want empty", servers[0].Type)
	}
}

func TestServersLengthensSuffixOnlyWhenNamesCollide(t *testing.T) {
	servers, err := Servers(ClientCursor, "/bin/atomyx-mcp", []Target{
		{Platform: "android", ID: "AAA111222333"},
		{Platform: "android", ID: "BBB111222333"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if servers[0].Name == servers[1].Name {
		t.Fatalf("names collide: %q", servers[0].Name)
	}
	if servers[0].Name != "atomyx-android-a111222333" {
		t.Errorf("got %q", servers[0].Name)
	}
}

func TestServersDeduplicatesTargetsAndSortsByName(t *testing.T) {
	servers, err := Servers(ClientCursor, "/bin/atomyx-mcp", []Target{targets[1], targets[0], targets[1]})
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 || servers[0].Name > servers[1].Name {
		t.Errorf("got %+v", servers)
	}
}

func TestServersRejectsBadInputWithInvalidArgument(t *testing.T) {
	cases := map[string]func() error{
		"client":  func() error { _, err := Servers("vim", "/x", targets); return err },
		"command": func() error { _, err := Servers(ClientCursor, "", targets); return err },
		"target":  func() error { _, err := Servers(ClientCursor, "/x", []Target{{Platform: "ios"}}); return err },
	}
	for name, run := range cases {
		code, _, _ := diag.Describe(run())
		if code != diag.CodeInvalidArgument {
			t.Errorf("%s: code %q, want %q", name, code, diag.CodeInvalidArgument)
		}
	}
}

func mustServers(t *testing.T, ts []Target) []Server {
	t.Helper()
	servers, err := Servers(ClientClaudeCode, "/bin/atomyx-mcp", ts)
	if err != nil {
		t.Fatal(err)
	}
	return servers
}

func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, data)
	}
	return out
}

func TestMergeKeepsOtherServersAndUnrelatedKeys(t *testing.T) {
	existing := []byte(`{"theme":"dark","mcpServers":{"other":{"command":"x","args":["a"],"env":{"K":"V"}}}}`)
	out, err := Merge(existing, mustServers(t, targets))
	if err != nil {
		t.Fatal(err)
	}
	doc := decode(t, out)
	if doc["theme"] != "dark" {
		t.Errorf("unrelated key lost: %v", doc)
	}
	table := doc["mcpServers"].(map[string]any)
	other := table["other"].(map[string]any)
	if other["command"] != "x" || other["env"].(map[string]any)["K"] != "V" {
		t.Errorf("other server changed: %v", other)
	}
	if len(table) != 3 {
		t.Errorf("got %d servers, want 3", len(table))
	}
}

func TestMergeReplacesTheEntryOfTheSameDevice(t *testing.T) {
	existing := []byte(`{"mcpServers":{"atomyx-android-or5554":{"command":"/old","args":[]},"atomyx-android-zzzzzz":{"command":"/keep","args":[]}}}`)
	out, err := Merge(existing, mustServers(t, targets[:1]))
	if err != nil {
		t.Fatal(err)
	}
	table := decode(t, out)["mcpServers"].(map[string]any)
	if got := table["atomyx-android-or5554"].(map[string]any)["command"]; got != "/bin/atomyx-mcp" {
		t.Errorf("same-device entry not replaced: %v", got)
	}
	if _, ok := table["atomyx-android-zzzzzz"]; !ok {
		t.Error("an atomyx entry for another device was removed")
	}
}

func TestMergeIsIdempotent(t *testing.T) {
	servers := mustServers(t, targets)
	first, err := Merge([]byte(`{"mcpServers":{"other":{"command":"x"}}}`), servers)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Merge(first, servers)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("second merge differs:\n%s\n%s", first, second)
	}
	if !bytes.HasSuffix(first, []byte("}\n")) {
		t.Error("output lacks a trailing newline")
	}
}

func TestMergeTreatsAnEmptyFileAsEmptyConfiguration(t *testing.T) {
	for _, existing := range [][]byte{nil, []byte("  \n")} {
		out, err := Merge(existing, mustServers(t, targets[:1]))
		if err != nil {
			t.Fatal(err)
		}
		if len(decode(t, out)["mcpServers"].(map[string]any)) != 1 {
			t.Errorf("got %s", out)
		}
	}
}

func TestMergeRejectsMalformedExistingFileWithACodedError(t *testing.T) {
	for _, existing := range []string{`{"mcpServers":`, `[]`, `null`, `{"mcpServers":[]}`, `{"mcpServers":null}`} {
		_, err := Merge([]byte(existing), mustServers(t, targets[:1]))
		code, message, remedy := diag.Describe(err)
		if code != diag.CodeInvalidArgument || message == "" || remedy == "" {
			t.Errorf("%s: got code %q message %q remedy %q", existing, code, message, remedy)
		}
	}
}

func TestDocumentRendersCursorWithoutType(t *testing.T) {
	servers, _ := Servers(ClientCursor, "/bin/atomyx-mcp", targets[:1])
	out, err := Document(servers)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte(`"type"`)) {
		t.Errorf("cursor document holds a type key:\n%s", out)
	}
}

func TestMergeDropsSupersededEntriesForTheSameDevice(t *testing.T) {
	existing := []byte(`{"mcpServers":{
		"atomyx-android-or5554": {"command":"/old/atomyx-mcp","args":["--platform","android","--device","emulator-5554"]},
		"atomyx-android-other": {"command":"/old/atomyx-mcp","args":["--platform","android","--device","other-1"]},
		"atomyx-custom": {"command":"/x","args":["--platform","android","--device","emulator-5554"]},
		"mine": {"command":"/mine","args":["--platform","android","--device","emulator-5554"]}
	}}`)
	renamed := []Server{{
		Name:    "atomyx-android-emulator5554",
		Command: "/new/atomyx-mcp",
		Args:    []string{"--platform", "android", "--device", "emulator-5554"},
	}}
	out, err := Merge(existing, renamed)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"atomyx-android-or5554", "atomyx-custom"} {
		if _, ok := doc.Servers[gone]; ok {
			t.Errorf("%s should have been dropped", gone)
		}
	}
	for _, kept := range []string{"atomyx-android-other", "mine", "atomyx-android-emulator5554"} {
		if _, ok := doc.Servers[kept]; !ok {
			t.Errorf("%s should have been kept", kept)
		}
	}
}
