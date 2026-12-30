package api

import (
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"aigateway/internal/resilience"
	"aigateway/internal/router"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	h := New(config.Config{}, nil, nil)
	for _, p := range []string{"/healthz", "/readyz"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
}

type cancellingProvider struct{ cancel context.CancelFunc }

func (p cancellingProvider) Complete(ctx context.Context, _ config.Backend, _ provider.Chat) (*http.Response, error) {
	p.cancel()
	return nil, ctx.Err()
}

func TestCancelledChatPreservesFailures(t *testing.T) {
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"texts":["safe"]}`))
	}))
	defer ai.Close()
	for _, failures := range []int{4, 5} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s := Server{
			config:   config.Config{AIURL: ai.URL, Deadline: time.Second},
			routes:   router.New([]config.Backend{{Name: "primary"}}),
			upstream: cancellingProvider{cancel},
		}
		breaker := &s.routes.Candidates("reliable")[0].Circuit
		past := time.Now().Add(-31 * time.Second)
		for range failures {
			g, _ := breaker.Allow(past)
			breaker.Finish(g, resilience.Failure, past)
		}
		req := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions",
			strings.NewReader(`{"model":"reliable","messages":[{"role":"user","content":"ping"}]}`))
		s.chat(httptest.NewRecorder(), req)
		if ctx.Err() != context.Canceled {
			t.Fatal("did not reach cancelling provider")
		}
		if failures == 4 {
			g, ok := breaker.Allow(time.Now())
			if !ok {
				t.Fatal("cancellation counted as a failure")
			}
			breaker.Finish(g, resilience.Failure, time.Now())
		}
		if !breaker.Open() {
			t.Fatalf("cancellation reset the circuit after %d failures", failures)
		}
	}
}
