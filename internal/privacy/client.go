package privacy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type Client struct{ URL string }

var httpClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var unavailable = errors.New("AI processor unavailable")

func (c Client) post(ctx context.Context, path string, items []string, v any) error {
	data, err := json.Marshal(map[string]any{"texts": items})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", c.URL+path, bytes.NewReader(data))
	if err != nil {
		return unavailable
	}
	r.Header.Set("Content-Type", "application/json")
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
	return v.Texts, nil
}
