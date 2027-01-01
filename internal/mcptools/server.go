// Package mcptools lets an assistant read the findings over MCP. Nothing can be
// changed through it, and the answers are short, not to fill its context.
package mcptools

import (
	"context"
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Miklakapi/dredge/internal/scanner"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/version"
)

type tools struct {
	store  store.Store
	urgent func(store.Record) bool
}

// New serves the tools. It does not check who asks.
func New(db store.Store, urgent func(store.Record) bool) http.Handler {
	t := tools{store: db, urgent: urgent}
	server := mcp.NewServer(&mcp.Implementation{Name: "dredge", Version: version.VersionString()}, nil)
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(server, &mcp.Tool{
		Name: "overview",
		Description: "Vulnerabilities of the running apps, of the servers (server:name) and of the code repositories (repo:name), " +
			"counted per each. Start here.",
		Annotations: readOnly,
	}, answer(t.overview))

	mcp.AddTool(server, &mcp.Tool{
		Name: "findings",
		Description: "Search the findings, the worst first, also the ignored ones with their reasons. " +
			"Urgent means actively exploited, or severe with a fix.",
		Annotations: readOnly,
	}, answer(t.findings))

	mcp.AddTool(server, &mcp.Tool{
		Name: "updates",
		Description: "Newer versions of the running images, found in their registries: the newest patch, minor and major one. " +
			"Also the images with a tag like latest, which should not be used, and those that could not be checked, " +
			"the packages of the servers that have a newer version and the direct dependencies of the repositories that have one.",
		Annotations: readOnly,
	}, answer(t.updates))

	// Every request stands alone, so there are no sessions to keep.
	return mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
}

// answer turns a function returning text into a tool. Plain text takes less room than JSON.
func answer[In any](tool func(In) (string, error)) mcp.ToolHandlerFor[In, any] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		text, err := tool(in)
		if err != nil {
			return nil, nil, err
		}

		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	}
}

func rank(severity string) int {
	return slices.Index(scanner.Severities, severity)
}
