package mcp

import (
	"context"
	"errors"
	"strings"

	"dev.atomyx/internal/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const exploreAppPromptName = "explore_app"

// registerExploreAppPrompt serves the embedded explorer methodology as
// the one prompt of the surface. The prompt only returns text and never
// starts a process or touches a device.
func registerExploreAppPrompt(server *mcp.Server) error {
	body, err := skills.ExplorerBody()
	if err != nil {
		return err
	}
	server.AddPrompt(&mcp.Prompt{
		Name: exploreAppPromptName,
		Description: "Start a script-free exploration session of one app with the Atomyx tools. " +
			"Returns the exploration method and the target app.",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "appId",
				Description: "Bundle id or package name of the app to explore.",
				Required:    true,
			},
			{
				Name:        "focus",
				Description: "An area, flow or risk to concentrate on. Omit to explore freely.",
			},
		},
	}, exploreAppHandler(body))
	return nil
}

func exploreAppHandler(body string) mcp.PromptHandler {
	return func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		var appID, focus string
		if req != nil && req.Params != nil {
			appID = strings.TrimSpace(req.Params.Arguments["appId"])
			focus = strings.TrimSpace(req.Params.Arguments["focus"])
		}
		if appID == "" {
			return nil, errors.New("explore_app needs the appId argument")
		}
		var text strings.Builder
		text.WriteString(body)
		text.WriteString("\n## Target\n\n- App: `" + appID + "`\n")
		if focus != "" {
			text.WriteString("- Focus: " + focus + "\n")
		}
		return &mcp.GetPromptResult{
			Description: "Explore " + appID + " with the Atomyx tools.",
			Messages: []*mcp.PromptMessage{
				{Role: "user", Content: &mcp.TextContent{Text: text.String()}},
			},
		}, nil
	}
}
