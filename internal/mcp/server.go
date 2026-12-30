package mcp

import (
	"aigateway/internal/rag"
	"context"
	"errors"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"strings"
	"time"
)

type Query struct {
	Query string `json:"query" jsonschema:"Question for the operations runbooks"`
	Limit int    `json:"limit,omitempty" jsonschema:"Number of excerpts from 1 to 10, default 3"`
}
type Result struct {
	Hits []rag.Hit `json:"hits"`
}

func Handler(idx rag.Index) http.Handler {
	server := sdk.NewServer(&sdk.Implementation{Name: "runbooks", Version: "1.0.0"}, nil)
	sdk.AddTool(server, &sdk.Tool{Name: "search_runbooks", Description: "Find read-only excerpts from operations runbooks.", Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}},
		func(ctx context.Context, _ *sdk.CallToolRequest, q Query) (*sdk.CallToolResult, Result, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if q.Limit == 0 {
				q.Limit = 3
			}
			if q.Limit < 1 || q.Limit > 10 || strings.TrimSpace(q.Query) == "" || len(q.Query) > 4096 {
				return nil, Result{}, errors.New("invalid query or limit")
			}
			safe, err := idx.AI.Redact(ctx, []string{q.Query})
			if err != nil {
				return nil, Result{}, errors.New("redaction unavailable")
			}
			hits, err := idx.Search(ctx, safe[0], q.Limit)
			if err != nil {
				return nil, Result{}, errors.New("search unavailable")
			}
			return nil, Result{Hits: hits}, nil
		})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.MaxBytesHandler(handler, 1<<20)
}
