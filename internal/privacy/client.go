package privacy

import (
	"aigateway/internal/telemetry"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"io"
	"net/http"
	"time"
)

type Client struct{ URL string }

var httpClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var unavailable = errors.New("AI processor unavailable")

func (c Client) post(ctx context.Context, path string, items []string, v any) error {
	defer telemetry.Observe(path, time.Now())
	ctx, span := telemetry.Tracer.Start(ctx, "ai"+path)
	defer span.End()
	data, err := json.Marshal(map[string]any{"texts": items})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", c.URL+path, bytes.NewReader(data))
	if err != nil {
		return unavailable
	}
	r.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(r.Header))
	resp, err := httpClient.Do(r)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(v) != nil {
		return unavailable
	}
	return nil
}
func (c Client) Redact(ctx context.Context, texts []string) ([]string, error) {
	var v struct {
		Texts  []string
		Counts map[string]int
	}
	if err := c.post(ctx, "/redact", texts, &v); err != nil || len(v.Texts) != len(texts) {
		return nil, unavailable
	}
	for _, label := range []string{"EMAIL", "IP", "PERSON", "PHONE", "CARD"} {
		if n := v.Counts[label]; n > 0 {
			telemetry.PII.WithLabelValues(label).Add(float64(n))
		}
	}
	return v.Texts, nil
}
func (c Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var v struct{ Vectors [][]float32 }
	if err := c.post(ctx, "/embed", texts, &v); err != nil || len(v.Vectors) != len(texts) {
		return nil, unavailable
	}
	for _, vec := range v.Vectors {
		if len(vec) != 384 {
			return nil, unavailable
		}
	}
	return v.Vectors, nil
}
func (c Client) Chunk(ctx context.Context, texts []string) ([][]string, error) {
	var v struct{ Chunks [][]string }
	if err := c.post(ctx, "/chunk", texts, &v); err != nil || len(v.Chunks) != len(texts) {
		return nil, unavailable
	}
	return v.Chunks, nil
}
