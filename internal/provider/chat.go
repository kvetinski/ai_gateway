package provider

import (
	"aigateway/internal/config"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Chat struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
}

func Decode(body io.Reader) (Chat, error) {
	var q Chat
	d := json.NewDecoder(body)
	d.DisallowUnknownFields()
	bad := errors.New("invalid chat request")
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || len(q.Messages) == 0 || q.Model == "" {
		return q, bad
	}
	if q.Temperature != nil && (*q.Temperature < 0 || *q.Temperature > 2) || q.MaxTokens != nil && *q.MaxTokens < 1 {
		return q, bad
	}
	for _, m := range q.Messages {
		if m.Content == "" || (m.Role != "system" && m.Role != "user" && m.Role != "assistant") {
			return q, bad
		}
	}
	return q, nil
}

type Provider interface {
	Complete(context.Context, config.Backend, Chat) (*http.Response, error)
}
type OpenAI struct{ Client *http.Client }

func (p OpenAI) Complete(ctx context.Context, b config.Backend, q Chat) (*http.Response, error) {
	q.Model = b.Model
	data, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.URL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if b.KeyEnv != "" {
		req.Header.Set("Authorization", "Bearer "+os.Getenv(b.KeyEnv))
	}
	return p.Client.Do(req)
}

type Result struct {
	Status     int
	Committed  bool
	Incomplete bool
}

func Relay(w http.ResponseWriter, resp *http.Response) Result {
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Result{Status: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out struct{ Choices []json.RawMessage }
	if err != nil || json.Unmarshal(body, &out) != nil || len(out.Choices) == 0 {
		return Result{Status: 502}
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(body)
	return Result{Status: 200, Committed: true, Incomplete: err != nil}
}
