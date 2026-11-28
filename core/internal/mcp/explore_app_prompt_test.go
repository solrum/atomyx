package mcp

import (
	"context"
	"strings"
	"testing"

	"dev.atomyx/internal/skills"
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
