package integration

import (
	"aigateway/internal/api"
	"aigateway/internal/auth"
	"aigateway/internal/config"
	"aigateway/internal/mock"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// Use HTTP fixtures for both stages to isolate the proxy without model or storage time.
func BenchmarkProxy(b *testing.B) {
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"texts":["safe"]}`)) }))
	defer ai.Close()
	srv := httptest.NewServer(mock.New())
	defer srv.Close()
	keys, _ := auth.New(b.Context(), nil, "key", 10000000)
	h := api.New(config.Config{Deadline: time.Second, AIURL: ai.URL, Providers: []config.Backend{{Name: "mock", URL: srv.URL + "/v1", Model: "fixture"}}}, nil, keys)
	samples := make([]time.Duration, b.N)
	b.ResetTimer()
	for i := range b.N {
		q := chat
		if i%2 == 0 {
			q = stream
		}
		start := time.Now()
		if send(h, "key", q).Code != 200 {
			b.Fatal("failed request")
		}
		samples[i] = time.Since(start)
	}
	b.StopTimer()
	slices.Sort(samples)
	b.ReportMetric(float64(samples[b.N*95/100].Microseconds())/1000, "ms-p95")
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
}
