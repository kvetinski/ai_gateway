package provider

import (
	"aigateway/internal/config"
	"aigateway/internal/telemetry"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Options struct {
	IncludeUsage bool `json:"include_usage"`
}
type Chat struct {
	StreamOptions *Options  `json:"stream_options,omitempty"`
	Model         string    `json:"model"`
	Messages      []Message `json:"messages"`
	Temperature   *float64  `json:"temperature,omitempty"`
	MaxTokens     *int      `json:"max_tokens,omitempty"`
	Stream        bool      `json:"stream,omitempty"`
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
	if !q.Stream && q.StreamOptions != nil {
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
	if q.Stream {
		q.StreamOptions = &Options{IncludeUsage: true}
	}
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

type Tokens struct {
	Input  int64 `json:"prompt_tokens"`
	Output int64 `json:"completion_tokens"`
}

func parseUsage(raw json.RawMessage) *Tokens {
	var t = Tokens{-1, -1}
	if json.Unmarshal(raw, &t) != nil || t.Input < 0 || t.Output < 0 {
		return nil
	}
	return &t
}

type Result struct {
	Usage      *Tokens
	Status     int
	Committed  bool
	Incomplete bool
}

// Decode the supported text fields before forwarding the original bytes.
// A pointer distinguishes missing or null content from an empty string.
type responseMessage struct {
	Role    string  `json:"role"`
	Content *string `json:"content"`
}

type completion struct {
	Choices []struct {
		Message      *responseMessage `json:"message"`
		Delta        *responseMessage `json:"delta"`
		FinishReason string           `json:"finish_reason"`
	} `json:"choices"`
	Usage json.RawMessage `json:"usage"`
}

func (c completion) validMessages() bool {
	for _, choice := range c.Choices {
		m := choice.Message
		if m == nil || m.Role != "assistant" || m.Content == nil {
			return false
		}
	}
	return len(c.Choices) > 0
}

func (c completion) validDeltas() bool {
	for _, choice := range c.Choices {
		d := choice.Delta
		if d == nil || (d.Role != "" && d.Role != "assistant") {
			return false
		}
		// An assistant role can open a stream. A finish reason can close
		// it with an empty delta, even when neither chunk carries text.
		if d.Role == "" && d.Content == nil && choice.FinishReason == "" {
			return false
		}
	}
	return true
}

func Relay(w http.ResponseWriter, resp *http.Response, q Chat, start time.Time) Result {
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Result{Status: resp.StatusCode}
	}
	if q.Stream {
		return relayStream(w, resp.Body, q.StreamOptions != nil && q.StreamOptions.IncludeUsage, start)
	}
	const maxBody = 8 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	var out completion
	if err != nil || len(body) > maxBody || json.Unmarshal(body, &out) != nil || !out.validMessages() {
		return Result{Status: 502}
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(body)
	return Result{Usage: parseUsage(out.Usage), Status: 200, Committed: true, Incomplete: err != nil}
}

// A failure before the first validated event leaves the response untouched for failover.
func relayStream(w http.ResponseWriter, body io.Reader, includeUsage bool, start time.Time) Result {
	observed := false
	scan := bufio.NewScanner(body)
	scan.Buffer(make([]byte, 4096), 1<<20)
	result := Result{Status: 502}
	for scan.Scan() {
		line := bytes.TrimSpace(scan.Bytes())
		if len(line) == 0 || line[0] == ':' {
			continue
		}
		raw, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok {
			break
		}
		raw = bytes.TrimSpace(raw)
		if string(raw) == "[DONE]" {
			if result.Committed {
				_, err := io.WriteString(w, "data: [DONE]\n\n")
				result.Incomplete = err != nil
			}
			return result
		}
		var event completion
		if json.Unmarshal(raw, &event) != nil || event.Choices == nil || !event.validDeltas() {
			break
		}
		if len(event.Choices) == 0 {
			usage := parseUsage(event.Usage)
			if !result.Committed || usage == nil {
				break
			}
			result.Usage = usage
			if !includeUsage {
				continue
			}
		}
		if !result.Committed {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			result = Result{Status: 200, Committed: true, Incomplete: true}
		}
		if !observed && len(event.Choices) > 0 {
			if content := event.Choices[0].Delta.Content; content != nil && *content != "" {
				telemetry.Observe("first_token", start)
				observed = true
			}
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
			break
		}
		if http.NewResponseController(w).Flush() != nil {
			break
		}
	}
	return result
}
