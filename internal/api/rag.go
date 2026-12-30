package api

import (
	"aigateway/internal/privacy"
	"aigateway/internal/provider"
	"aigateway/internal/rag"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (s *Server) index() rag.Index {
	return rag.Index{DB: s.db, AI: privacy.Client{URL: s.config.AIURL}}
}
func (s *Server) ground(ctx context.Context, w http.ResponseWriter, q *provider.Chat) int {
	last := q.Messages[len(q.Messages)-1]
	if last.Role != "user" {
		fail(w, 400, "runbook search requires a user question")
		return 400
	}
	hits, err := s.index().Search(ctx, last.Content, 3)
	if err != nil {
		fail(w, 503, "search unavailable")
		return 503
	}
	messages, ids := rag.Ground(last.Content, hits)
	if len(ids) == 0 {
		abstain(w, *q)
		return 200
	}
	w.Header().Set("X-Runbook-Sources", strings.Join(ids, ","))
	q.Messages = messages
	return 0
}
func abstain(w http.ResponseWriter, q provider.Chat) {
	now := time.Now()
	response := map[string]any{"id": fmt.Sprintf("chatcmpl-%d", now.UnixNano()), "model": q.Model, "created": now.Unix(), "object": "chat.completion"}
	choice := map[string]any{"index": 0, "finish_reason": "stop"}
	response["choices"] = []any{choice}
	msg := provider.Message{Role: "assistant", Content: rag.Refusal}
	if !q.Stream {
		choice["message"] = msg
		reply(w, 200, response)
		return
	}
	choice["delta"] = msg
	response["object"] = "chat.completion.chunk"
	w.Header().Set("Content-Type", "text/event-stream")
	data, _ := json.Marshal(response)
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
}
