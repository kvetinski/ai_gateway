package api

import (
	"aigateway/internal/auth"
	"aigateway/internal/config"
	"aigateway/internal/privacy"
	"aigateway/internal/provider"
	"aigateway/internal/resilience"
	"aigateway/internal/router"
	"aigateway/internal/usage"
	"context"
	"database/sql"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"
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
		r.Get("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
			data, err := usage.Summary(r.Context(), db, auth.ID(r.Context()))
			if err != nil {
				fail(w, 503, "accounting unavailable")
				return
			}
			reply(w, 200, json.RawMessage(data))
		})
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
	record := usage.Record{Key: auth.ID(ctx), Alias: q.Model, Status: 503, Start: time.Now()}
	defer func() {
		if s.db == nil {
			return
		}
		save, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		if err := record.Save(save, s.db); err != nil {
			slog.Error("usage persistence failed", "error", err)
		}
	}()
	texts := make([]string, len(q.Messages))
	for i, m := range q.Messages {
		texts[i] = m.Content
	}
	safe, err := (privacy.Client{URL: s.config.AIURL}).Redact(ctx, texts)
	if err != nil {
		fail(w, 503, "redaction unavailable")
		return
	}
	for i := range q.Messages {
		q.Messages[i].Content = safe[i]
	}
	attempts := 0
	status := 503
	// Prefer a different backend. Allow one retry on a sole healthy backend.
	for _, target := range append(targets, targets...) {
		if attempts == 2 || ctx.Err() != nil {
			break
		}
		if !target.Acquire(ctx) {
			continue
		}
		gen, allowed := target.Circuit.Allow(time.Now())
		if !allowed {
			target.Release()
			continue
		}
		start := time.Now()
		result := s.attempt(ctx, w, target, q)
		record.Attempts = append(record.Attempts, usage.Attempt{Backend: target.Backend, Result: result, Duration: time.Since(start)})
		attempts++
		target.Release()
		transient := resilience.Transient(result.Status) || result.Incomplete
		target.Circuit.Finish(gen, transient && ctx.Err() == nil, time.Now())
		if result.Committed || ctx.Err() != nil {
			if result.Committed {
				record.Status = 200
				if result.Incomplete {
					record.Status = 502
				}
				return
			}
			break
		}
		status = 502
		if !transient {
			if result.Status == 400 {
				status = 400
			}
			break
		}
		if attempts < 2 {
			wait := 200 * time.Millisecond * time.Duration(1<<(attempts-1))
			select {
			case <-ctx.Done():
			case <-time.After(wait + rand.N(wait/2)):
			}
		}
	}
	if ctx.Err() != nil {
		status = 504
	}
	record.Status = status
	fail(w, status, "inference unavailable")
}
func (s *Server) attempt(ctx context.Context, w http.ResponseWriter, target *router.Target, q provider.Chat) provider.Result {
	if s.config.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.config.Timeout)
		defer cancel()
	}
	resp, err := s.upstream.Complete(ctx, target.Backend, q)
	if err != nil {
		return provider.Result{Status: 502}
	}
	return provider.Relay(w, resp, q)
}
