package skills

import (
	"strings"
	"testing"
)

func TestExplorerBodyDropsFrontmatter(t *testing.T) {
	body, err := ExplorerBody()
	if err != nil {
		t.Fatalf("ExplorerBody: %v", err)
	}
	if strings.HasPrefix(body, frontmatterFence) || strings.Contains(body, "tools: mcp__atomyx__*") {
		t.Errorf("frontmatter left in body: %.60q", body)
	}
	if !strings.HasPrefix(body, "You are an Atomyx exploration agent.") {
		t.Errorf("body does not start at the agent text: %.60q", body)
	}
}

func TestStripFrontmatterRejectsMalformedInput(t *testing.T) {
	for name, text := range map[string]string{
		"none":     "plain text\n",
		"unclosed": "---\nname: x\nbody\n",
	} {
		if _, err := stripFrontmatter(text); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
