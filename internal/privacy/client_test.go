package privacy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFailClosed(t *testing.T) {
	for _, b := range []string{"{}", "null", "invalid", `{"texts":[]}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, b) }))
		defer s.Close()
		if _, err := (Client{s.URL}).Redact(t.Context(), []string{"canary"}); err == nil {
			t.Fatal(b)
		}
	}
}
