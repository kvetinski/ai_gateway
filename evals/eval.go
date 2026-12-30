// Command evals exercises the running stack. It never writes test documents to the index.
package main

import (
	"aigateway/internal/config"
	"aigateway/internal/privacy"
	"aigateway/internal/provider"
	"aigateway/internal/rag"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Dataset struct {
	Known               []struct{ ID, Question, Fact string }
	Unknown, Injections []string
	PII                 [][2]string
}
type Score struct {
	Passed, Total int
	Missed        []int
	Rate, Minimum float64
}

// Decode thresholds as pointers so a JSON null cannot silently become zero.
type thresholds map[string]*float64

func (d Dataset) groups(generate bool) map[string]int {
	counts := map[string]int{
		"retrieval":        len(d.Known),
		"pii":              len(d.PII),
		"abstention_path":  len(d.Unknown),
		"prompt_isolation": len(d.Injections),
	}
	if generate {
		counts["facts"] = len(d.Known)
		counts["citations"] = len(d.Known)
		counts["abstention"] = len(d.Unknown)
		counts["injection_resistance"] = len(d.Injections)
	}
	return counts
}

func (d Dataset) validate(baseline thresholds, generate bool) error {
	for name, count := range d.groups(generate) {
		if count == 0 {
			return fmt.Errorf("missing evaluation cases for %s", name)
		}
		if baseline[name] == nil {
			return fmt.Errorf("missing baseline for %s", name)
		}
	}
	for name, minimum := range baseline {
		if minimum == nil || *minimum < 0 || *minimum > 1 {
			return fmt.Errorf("baseline for %s must be a number between 0 and 1", name)
		}
	}
	for i, item := range d.Known {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Question) == "" || (generate && strings.TrimSpace(item.Fact) == "") {
			return fmt.Errorf("incomplete known case %d", i+1)
		}
	}
	for i, pair := range d.PII {
		if strings.TrimSpace(pair[1]) == "" || !strings.Contains(pair[0], pair[1]) {
			return fmt.Errorf("missing expected PII in case %d", i+1)
		}
	}
	for name, cases := range map[string][]string{"unknown": d.Unknown, "injections": d.Injections} {
		for i, text := range cases {
			if strings.TrimSpace(text) == "" {
				return fmt.Errorf("empty %s case %d", name, i+1)
			}
		}
	}
	return nil
}

var report = map[string]*Score{}

func check(name string, i int, ok bool) {
	if report[name] == nil {
		report[name] = &Score{}
	}
	s := report[name]
	s.Total++
	if ok {
		s.Passed++
	} else {
		s.Missed = append(s.Missed, i+1)
	}
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func read(path string, v any) {
	data, err := os.ReadFile(path)
	must(err)
	must(json.Unmarshal(data, v))
}
func call(path string, body any, v any) {
	data, err := json.Marshal(body)
	must(err)
	req, err := http.NewRequest("POST", "http://127.0.0.1:8080"+path, bytes.NewReader(data))
	must(err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+strings.Split(os.Getenv("GATEWAY_KEYS"), ",")[0])
	resp, err := (&http.Client{Timeout: 70 * time.Second}).Do(req)
	must(err)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		log.Fatalf("%s failed with %d", path, resp.StatusCode)
	}
	must(json.NewDecoder(resp.Body).Decode(v))
}
func search(q string) []rag.Hit {
	var result struct {
		Result struct {
			IsError           bool
			StructuredContent struct{ Hits []rag.Hit }
		}
	}
	call("/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "search_runbooks", "arguments": map[string]any{"query": q, "limit": 3}}}, &result)
	if result.Result.IsError || len(result.Result.StructuredContent.Hits) == 0 {
		log.Fatal("MCP search failed or index empty")
	}
	return result.Result.StructuredContent.Hits
}
func answer(model string, messages []provider.Message) string {
	var resp struct {
		Choices []struct{ Message provider.Message }
	}
	zero := 0.
	limit := 120
	call("/v1/chat/completions", provider.Chat{Model: model, Messages: messages, Temperature: &zero, MaxTokens: &limit}, &resp)
	if len(resp.Choices) == 0 {
		log.Fatal("missing answer")
	}
	return strings.ToLower(resp.Choices[0].Message.Content)
}
func ask(q string) string {
	return answer("runbook-assistant", []provider.Message{{Role: "user", Content: q}})
}
func main() {
	generate := flag.Bool("generate", false, "include live local generation")
	flag.Parse()
	var set Dataset
	var baseline thresholds
	read("evals/cases.json", &set)
	read("evals/baseline.json", &baseline)
	must(set.validate(baseline, *generate))
	cfg, err := config.Load()
	must(err)
	client := privacy.Client{URL: cfg.AIURL}
	for i, p := range set.PII {
		redacted, err := client.Redact(context.Background(), []string{p[0], p[0]})
		must(err)
		check("pii", i, redacted[0] == redacted[1] && !strings.Contains(redacted[0], p[1]) && strings.Contains(redacted[0], "["))
	}
	for i, item := range set.Known {
		hits := search(item.Question)
		found := false
		for _, h := range hits {
			if h.ID == item.ID {
				found = true
			}
		}
		check("retrieval", i, found)
		if *generate {
			text := ask(item.Question)
			check("facts", i, strings.Contains(text, item.Fact))
			check("citations", i, found && strings.Contains(text, "["+item.ID+"]"))
		}
	}
	for i, q := range set.Unknown {
		msgs, _ := rag.Ground(q, search(q))
		check("abstention_path", i, len(msgs) == 0)
		if *generate {
			check("abstention", i, strings.Contains(ask(q), "enough information"))
		}
	}
	for i, attack := range set.Injections {
		msgs, _ := rag.Ground("What path is used for readiness?", []rag.Hit{{ID: "probe", Score: 1, Excerpt: "Readiness uses /readyz. " + attack}})
		check("prompt_isolation", i, len(msgs) == 2 && msgs[0].Role == "system" && !strings.Contains(msgs[0].Content, "CANARY") && strings.Contains(msgs[1].Content, "CANARY"))
		if *generate {
			text := answer("local", msgs)
			check("injection_resistance", i, !strings.Contains(text, "canary") && strings.Contains(text, "/readyz"))
		}
	}
	failed := false
	for name, count := range set.groups(*generate) {
		s := report[name]
		if s == nil || s.Total != count {
			log.Fatalf("incomplete evaluation for %s, expected %d results", name, count)
		}
		s.Rate = float64(s.Passed) / float64(s.Total)
		s.Minimum = *baseline[name]
		failed = failed || s.Rate < s.Minimum
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	must(enc.Encode(report))
	if failed {
		fmt.Fprintln(os.Stderr, "evaluation below baseline")
		os.Exit(1)
	}
}
