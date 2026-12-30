package api

import (
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
)

type Server struct {
	config   config.Config
	upstream provider.Provider
}

func New(c config.Config) http.Handler {
	s := &Server{config: c, upstream: provider.OpenAI{Client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}}
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	r.Get("/healthz", ok)
	r.Get("/readyz", ok)
	r.Get("/v1/models", s.models)
	r.Post("/v1/chat/completions", s.chat)
	return r
}
func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}
func fail(w http.ResponseWriter, code int, message string) {
	kind := "invalid_request_error"
	if code >= 500 {
		kind = "server_error"
	}
	reply(w, code, map[string]any{"error": map[string]any{"message": message, "type": kind, "code": code}})
}
func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	var models []map[string]any
	for _, b := range s.config.Providers {
		models = append(models, map[string]any{"id": b.Name, "object": "model", "created": 0, "owned_by": "gateway"})
	}
	reply(w, 200, map[string]any{"object": "list", "data": models})
}
func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	q, err := provider.Decode(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || q.Stream {
		fail(w, 400, "invalid or unsupported chat request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.config.Deadline)
	defer cancel()
	for _, b := range s.config.Providers {
		if b.Name != q.Model {
			continue
		}
		resp, err := s.upstream.Complete(ctx, b, q)
		if err == nil && provider.Relay(w, resp).Committed {
			return
		}
		fail(w, 502, "provider failed")
		return
	}
	fail(w, 404, "unknown model")
}
