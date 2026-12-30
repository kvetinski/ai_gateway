package integration

import (
	"aigateway/internal/api"
	"aigateway/internal/auth"
	"aigateway/internal/config"
	"aigateway/internal/mock"
	"aigateway/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func send(h http.Handler, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const chat = `{"model":"balanced","messages":[{"role":"user","content":"ping"}]}`
const stream = `{"model":"balanced","stream":true,"messages":[{"role":"user","content":"ping"}]}`

func processor(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"texts":["[EMAIL_1]"]}`)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}
func TestChat(t *testing.T) {
	srv := httptest.NewServer(mock.New())
	defer srv.Close()
	keys, _ := auth.New(t.Context(), nil, "key", 10)
	h := api.New(config.Config{AIURL: processor(t), Deadline: time.Second, Providers: []config.Backend{{Name: "balanced", URL: srv.URL + "/v1", Model: "fixture"}}}, nil, keys)
	for _, q := range []string{chat, stream} {
		w := send(h, "key", q)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Mock response") || strings.Contains(w.Body.String(), "[DONE]") != (q == stream) {
			t.Fatal(w.Body.String())
		}
	}
	if send(h, "wrong", chat).Code != 401 || send(h, "key", "{}").Code != 400 {
		t.Fatal("validation")
	}
}

func TestRealGatewayRejectsMockTraffic(t *testing.T) {
	t.Setenv("GATEWAY_CONFIG", "../../configs/gateway.yaml")
	t.Setenv("GATEWAY_MODE", "real")
	t.Setenv("DISABLE_OLLAMA", "false")
	t.Setenv("OPENAI_API_KEY", "fixture")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(400)
	}))
	defer up.Close()
	for i := range c.Providers {
		c.Providers[i].URL = up.URL
	}
	c.AIURL = processor(t)
	keys, _ := auth.New(t.Context(), nil, "key", 10)
	h := api.New(c, nil, keys)
	req := httptest.NewRequest("GET", "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || strings.Contains(w.Body.String(), "mock-") {
		t.Fatal("unexpected model list", w.Body.String())
	}
	for _, alias := range []string{"mock-balanced", "mock-reliable"} {
		for _, body := range []string{chat, stream} {
			if res := send(h, "key", strings.Replace(body, "balanced", alias, 1)); res.Code != 404 {
				t.Fatal(alias, res.Code)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatal("synthetic requests reached a real provider")
	}
}
func TestFailover(t *testing.T) {
	for _, tc := range []struct {
		fault string
		want  int
		retry bool
	}{
		{`{"status":429}`, 200, true}, {`{"status":503}`, 200, true}, {`{"status":400}`, 400, false}, {`{"interrupt":true}`, 200, false},
	} {
		primary := httptest.NewServer(mock.New())
		defer primary.Close()
		resp, err := http.Post(primary.URL+"/fault", "application/json", strings.NewReader(tc.fault))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		backup := httptest.NewServer(mock.New())
		defer backup.Close()
		keys, _ := auth.New(t.Context(), nil, "key", 10)
		h := api.New(config.Config{AIURL: processor(t), Deadline: time.Second, Providers: []config.Backend{{URL: primary.URL + "/v1", Model: "first"}, {URL: backup.URL + "/v1", Model: "second"}}}, nil, keys)
		w := send(h, "key", strings.Replace(stream, "balanced", "reliable", 1))
		if w.Code != tc.want || strings.Contains(w.Body.String(), "second") != tc.retry || strings.Contains(w.Body.String(), "[DONE]") != tc.retry {
			t.Fatal(tc, w.Body.String())
		}
	}
}
func TestPrivacy(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, err := provider.Decode(r.Body)
		if err != nil || q.Messages[0].Content != "[EMAIL_1]" {
			t.Error("unsafe input")
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer up.Close()
	keys, _ := auth.New(t.Context(), nil, "key", 10)
	c := config.Config{Deadline: time.Second, Providers: []config.Backend{{URL: up.URL, Model: "stub"}}}
	if send(api.New(c, nil, keys), "key", chat).Code != 503 {
		t.Fatal("did not fail closed")
	}
	c.AIURL = processor(t)
	if send(api.New(c, nil, keys), "key", strings.Replace(chat, "ping", "canary@example.org", 1)).Code != 200 {
		t.Fatal()
	}
}
func TestMCP(t *testing.T) {
	keys, _ := auth.New(t.Context(), nil, "key", 10)
	h := api.New(config.Config{}, nil, keys)
	for _, token := range []string{"", "Bearer key"} {
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		r.Header.Set("Authorization", token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if token == "" && w.Code != 401 || token != "" && (w.Code != 200 || !strings.Contains(w.Body.String(), "search_runbooks")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
func TestAttemptBudgetAndLocalBoundary(t *testing.T) {
	var local, remote atomic.Int32
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { local.Add(1); w.WriteHeader(503) }))
	defer down.Close()
	hosted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { remote.Add(1); w.WriteHeader(503) }))
	defer hosted.Close()
	keys, _ := auth.New(t.Context(), nil, "key", 10)
	h := api.New(config.Config{AIURL: processor(t), Deadline: 2 * time.Second, Providers: []config.Backend{{Name: "one", Local: true, URL: down.URL}, {Name: "two", URL: hosted.URL}, {Name: "three", URL: hosted.URL}}}, nil, keys)
	if w := send(h, "key", strings.Replace(chat, "balanced", "local", 1)); w.Code != 502 || local.Load() != 2 || remote.Load() != 0 {
		t.Fatal("local boundary or retry budget violated")
	}
	if w := send(h, "key", strings.Replace(chat, "balanced", "reliable", 1)); w.Code != 502 || local.Load() != 3 || remote.Load() != 1 {
		t.Fatal("retry budget violated")
	}
}
func TestMalformedCompletionFailover(t *testing.T) {
	const first = "data: " + `{"choices":[{"delta":{"role":"assistant"}}]}` + "\n\n"
	const bad = "data: " + `{"choices":[null]}` + "\n\ndata: [DONE]\n\n"
	for _, tc := range []struct {
		name, request, reply string
		committed            bool
	}{
		{"invalid JSON", chat, `{"choices":[null]}`, false},
		{"missing content", chat, `{"choices":[{"message":{"role":"assistant"}}]}`, false},
		{"invalid event", stream, "data: invalid\n\n", false},
		{"null delta choice", stream, bad, false},
		{"missing delta", stream, "data: {\"choices\":[{}]}\n\n", false},
		{"broken continuation", stream, first + bad, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Write([]byte(tc.reply))
			}))
			defer primary.Close()
			var retries atomic.Int32
			secondary := mock.New()
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				retries.Add(1)
				secondary.ServeHTTP(w, r)
			}))
			defer backup.Close()
			keys, _ := auth.New(t.Context(), nil, "key", 10)
			h := api.New(config.Config{AIURL: processor(t), Deadline: 2 * time.Second, Providers: []config.Backend{
				{Name: "a", URL: primary.URL}, {Name: "b", URL: backup.URL + "/v1", Model: "backup"},
			}}, nil, keys)
			w := send(h, "key", strings.Replace(tc.request, "balanced", "reliable", 1))
			body := w.Body.String()
			if w.Code != 200 {
				t.Fatal(w.Code, body)
			}
			if tc.committed {
				if retries.Load() != 0 || body != first {
					t.Fatal("committed stream was replayed or corrupted", body)
				}
			} else if retries.Load() != 1 || !strings.Contains(body, "backup") || strings.Contains(body, tc.reply) ||
				strings.Contains(body, "[DONE]") != (tc.request == stream) {
				t.Fatal("expected only a valid backup response", body)
			}
		})
	}
}
