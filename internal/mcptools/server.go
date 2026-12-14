// Package mcptools lets an assistant read the findings over MCP. Nothing can be
// changed through it, and the answers are short, not to fill its context.
package mcptools

import (
	"context"
	"net/http"
	"slices"
	"time"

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
		Name:        "overview",
		Description: "Vulnerabilities of the running apps and of the servers (server:name), counted per each. Start here.",
		Annotations: readOnly,
	}, answer(t.overview))

	mcp.AddTool(server, &mcp.Tool{
		Name: "findings",
		Description: "Search the findings, the worst first, also the ignored ones with their reasons. " +
			"Urgent means actively exploited, or severe with a fix.",
		Annotations: readOnly,
	}, answer(t.findings))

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

// gone returns the apps that the last scan did not see, so they run no more.
// A server that was off keeps its older result and is never gone.
func gone(images []store.Image, lastScan time.Time) map[string]bool {
	apps := map[string]bool{}
	for _, image := range images {
		old := !store.IsServer(image.App) && image.LastSeen.Before(lastScan.Truncate(time.Second))
		if before, known := apps[image.App]; !known || before {
			apps[image.App] = old
		}
	}

	return apps
}

// problem tells why silence about an image means nothing, and is empty when it does not.
func problem(image store.Image) string {
	switch {
	case image.Failed:
		return "not scanned"
	case image.Packages == 0:
		return "nothing recognized inside"
	}

	return ""
}
