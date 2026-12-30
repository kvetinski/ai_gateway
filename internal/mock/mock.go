// Package mock implements a deterministic OpenAI test upstream.
package mock

import (
	"aigateway/internal/provider"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type Fault struct {
	Status    int  `json:"status"`
	Delay     int  `json:"delay_ms"`
	Interrupt bool `json:"interrupt"`
}

func New() http.Handler {
	mux := http.NewServeMux()
	var mu sync.Mutex
	var fault Fault
	mux.HandleFunc("POST /fault", func(w http.ResponseWriter, r *http.Request) {
		var f Fault
		if json.NewDecoder(r.Body).Decode(&f) != nil || f.Delay < 0 || f.Delay > 120000 || f.Status != 0 && (f.Status < 400 || f.Status > 599) {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		fault = f
		mu.Unlock()
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		q, err := provider.Decode(r.Body)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		f := fault
		mu.Unlock()
		if f.Delay > 0 {
			select {
			case <-time.After(time.Duration(f.Delay) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		if f.Status != 0 {
			w.WriteHeader(f.Status)
			return
		}
		usage := map[string]int{"prompt_tokens": 10, "completion_tokens": 2, "total_tokens": 12}
		msg := provider.Message{Role: "assistant", Content: "Mock response"}
		result := map[string]any{"id": "chatcmpl-mock", "model": q.Model, "created": time.Now().Unix(), "object": "chat.completion"}
		if !q.Stream {
			w.Header().Set("Content-Type", "application/json")
			result["choices"] = []any{map[string]any{"index": 0, "message": msg, "finish_reason": "stop"}}
			result["usage"] = usage
			json.NewEncoder(w).Encode(result)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		result["object"] = "chat.completion.chunk"
		send := func() {
			data, _ := json.Marshal(result)
			fmt.Fprintf(w, "data: %s\n\n", data)
			w.(http.Flusher).Flush()
		}
		result["choices"] = []any{map[string]any{"index": 0, "delta": msg, "finish_reason": nil}}
		send()
		if f.Interrupt {
			return
		}
		result["choices"] = []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}
		send()
		if q.StreamOptions != nil && q.StreamOptions.IncludeUsage {
			result["choices"] = []any{}
			result["usage"] = usage
			send()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	return mux
}
