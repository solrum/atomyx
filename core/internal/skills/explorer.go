package skills

import (
	"fmt"
	"strings"
)

const (
	explorerFile      = "atomyx-explorer.md"
	frontmatterFence  = "---"
	frontmatterMarker = "\n" + frontmatterFence + "\n"
)

// ExplorerBody returns the bundled explorer agent definition without
// its YAML frontmatter, so a caller can serve the same methodology the
// installed agent follows. It fails when the embedded file has no
// closed frontmatter block.
func ExplorerBody() (string, error) {
	raw, err := contentFS.ReadFile(contentRoot + "/agents/" + explorerFile)
	if err != nil {
		return "", fmt.Errorf("skills: reading %s: %w", explorerFile, err)
	}
	return stripFrontmatter(string(raw))
}

func stripFrontmatter(text string) (string, error) {
	if !strings.HasPrefix(text, frontmatterFence+"\n") {
		return "", fmt.Errorf("skills: %s has no frontmatter", explorerFile)
	}
	end := strings.Index(text[len(frontmatterFence):], frontmatterMarker)
	if end < 0 {
		return "", fmt.Errorf("skills: %s has an unclosed frontmatter block", explorerFile)
	}
	body := text[len(frontmatterFence)+end+len(frontmatterMarker):]
	return strings.TrimLeft(body, "\n"), nil
}
