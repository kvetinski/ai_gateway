package api

import (
	"aigateway/internal/config"
	"net/http/httptest"
	"testing"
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
