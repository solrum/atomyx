package mcp

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/skills"
	"dev.atomyx/internal/storage"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func getExplorePrompt(t *testing.T, args map[string]string) (string, error) {
	t.Helper()
	body, err := skills.ExplorerBody()
	if err != nil {
		t.Fatal(err)
	}
	res, err := exploreAppHandler(body)(context.Background(), &mcp.GetPromptRequest{
		Params: &mcp.GetPromptParams{Name: exploreAppPromptName, Arguments: args},
	})
	if err != nil {
		return "", err
	}
	if len(res.Messages) != 1 || res.Messages[0].Role != "user" {
		t.Fatalf("want one user message, got %+v", res.Messages)
	}
	return res.Messages[0].Content.(*mcp.TextContent).Text, nil
}

func TestExploreAppRequiresAppID(t *testing.T) {
	for _, args := range []map[string]string{nil, {}, {"appId": "  "}, {"focus": "login"}} {
		if _, err := getExplorePrompt(t, args); err == nil {
			t.Errorf("args %v: expected an error", args)
		}
	}
}

func TestExploreAppWithAppIDOnly(t *testing.T) {
	text, err := getExplorePrompt(t, map[string]string{"appId": "dev.atomyx.demo"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "- App: `dev.atomyx.demo`") {
		t.Errorf("target section missing: %q", text)
	}
	if strings.Contains(text, "Focus:") {
		t.Errorf("focus line present without a focus: %q", text)
	}
}

func TestExploreAppWithFocus(t *testing.T) {
	text, err := getExplorePrompt(t, map[string]string{"appId": "dev.atomyx.demo", "focus": "checkout flow"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(text, "- Focus: checkout flow\n") {
		t.Errorf("focus line missing: %q", text)
	}
}

func TestExploreAppServesEmbeddedBodyWithoutFrontmatter(t *testing.T) {
	body, err := skills.ExplorerBody()
	if err != nil {
		t.Fatal(err)
	}
	text, err := getExplorePrompt(t, map[string]string{"appId": "dev.atomyx.demo"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, body) {
		t.Error("prompt text does not start with the embedded explorer body")
	}
	if strings.HasPrefix(text, "---") || strings.Contains(text, "tools: mcp__atomyx__*") {
		t.Error("frontmatter leaked into the prompt")
	}
}

// toolNameCandidate matches a backticked identifier written like a tool
// name: lower-case words joined by at least one underscore. Parameter
// names are camelCase, skill and agent names use hyphens, ids and paths
// hold dots or slashes, and error codes are upper-case, so none of them
// match. A one-word tool name such as tap cannot be told from ordinary
// code in prose, so the rule leaves it to the schema golden.
var toolNameCandidate = regexp.MustCompile("`([a-z][a-z0-9]*(?:_[a-z0-9]+)+)`")

func TestExploreAppMentionsOnlyRegisteredTools(t *testing.T) {
	text, err := getExplorePrompt(t, map[string]string{"appId": "dev.atomyx.demo"})
	if err != nil {
		t.Fatal(err)
	}
	mentioned := map[string]bool{}
	for _, m := range toolNameCandidate.FindAllStringSubmatch(text, -1) {
		mentioned[m[1]] = true
	}
	if len(mentioned) < 3 || !mentioned["get_ui_tree"] {
		t.Fatalf("the extraction rule found too few tool names, it has likely stopped matching: %v", mentioned)
	}

	cs, ctx := testServer(t, ServerDeps{
		Probe:   device.NewStaticProbe(),
		Factory: device.NewMockDriverFactory(),
		Storage: storage.NewInMemoryStorage(),
	})
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	registered := map[string]bool{}
	for _, tool := range listed.Tools {
		registered[tool.Name] = true
	}
	var unknown []string
	for name := range mentioned {
		if !registered[name] {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		t.Errorf("the explore_app prompt names tools that are not registered: %v", unknown)
	}
}
