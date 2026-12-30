package api

import (
	"aigateway/internal/auth"
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"aigateway/internal/router"
	"context"
	"database/sql"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"net/http"
)

var requests = promauto.NewCounter(prometheus.CounterOpts{Name: "gateway_requests_total", Help: "Authenticated chat requests."})

type Server struct {
	routes   *router.Router
	config   config.Config
	db       *sql.DB
	upstream provider.Provider
}

func New(c config.Config, db *sql.DB, keys auth.Keys) http.Handler {
	s := &Server{config: c, routes: router.New(c.Providers), db: db, upstream: provider.OpenAI{Client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}}
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	r.Get("/healthz", ok)
	r.Handle("/metrics", promhttp.Handler())
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if db != nil && db.PingContext(r.Context()) != nil {
			fail(w, 503, "database unavailable")
			return
		}
		ok(w, r)
	})
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx, status := keys.Check(r.Context(), r.Header.Get("Authorization"))
				if status != 200 {
					fail(w, status, http.StatusText(status))
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
			})
		})
		r.Get("/v1/models", s.models)
		r.Post("/v1/chat/completions", s.chat)
	})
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
	for _, name := range s.routes.Models() {
		models = append(models, map[string]any{"id": name, "object": "model", "created": 0, "owned_by": "gateway"})
	}
	reply(w, 200, map[string]any{"object": "list", "data": models})
}
func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	requests.Inc()
	q, err := provider.Decode(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		fail(w, 400, "invalid or unsupported chat request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.config.Deadline)
	defer cancel()
	targets := s.routes.Candidates(q.Model)
	if len(targets) == 0 {
		fail(w, 404, "unknown model")
		return
	}
	for _, target := range targets {
		if !target.Acquire(ctx) {
			continue
		}
		defer target.Release()
		resp, err := s.upstream.Complete(ctx, target.Backend, q)
		if err == nil && provider.Relay(w, resp, q).Committed {
			return
		}
		fail(w, 502, "provider failed")
		return
	}
	fail(w, 503, "provider capacity exhausted")
}
