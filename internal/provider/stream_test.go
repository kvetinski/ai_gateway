package provider

import (
	"aigateway/internal/config"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreaming(t *testing.T) {
	const delta = "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"
	for _, tc := range []struct {
		body          string
		sent, partial bool
	}{{"data: {}\n", false, false}, {"data: [DONE]\n", false, false}, {delta, true, true}, {delta + "data: [DONE]\n\n", true, false}} {
		w := httptest.NewRecorder()
		res := relayStream(w, strings.NewReader(tc.body), false, time.Now())
		if res.Committed != tc.sent || res.Incomplete != tc.partial || w.Body.String() != map[bool]string{true: tc.body}[tc.sent] {
			t.Errorf("%+v %s", res, w.Body.String())
		}
	}
}
func TestCancelUpstream(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(done)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	resp, err := (OpenAI{srv.Client()}).Complete(ctx, config.Backend{URL: srv.URL}, Chat{Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("not canceled")
	}
}
func TestStreamUsage(t *testing.T) {
	w := httptest.NewRecorder()
	r := relayStream(w, strings.NewReader("data: {\"choices\":[{}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":7}}\n\ndata: [DONE]\n\n"), false, time.Now())
	if r.Incomplete || r.Usage == nil || r.Usage.Output != 7 || strings.Contains(w.Body.String(), "usage") {
		t.Fatal(r)
	}
	if parseUsage([]byte("{}")) != nil {
		t.Fatal("missing usage should be unknown")
	}
}
