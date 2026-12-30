package config

import (
	"errors"
	"go.yaml.in/yaml/v3"
	"os"
	"time"
)

type Price struct {
	Version       string
	Input, Output float64
}
type Backend struct {
	Price  *Price
	Weight int
	Limit  int
	Queue  int
	Mock   bool
	Name   string
	URL    string
	Model  string
	KeyEnv string `yaml:"key_env"`
	Local  bool
}
type Config struct {
	AIURL     string
	Timeout   time.Duration
	RPM       int
	Providers []Backend
	Listen    string
	Deadline  time.Duration
}

func Load() (Config, error) {
	c := Config{AIURL: "http://ai:8000", Timeout: 45 * time.Second, RPM: 6000, Listen: ":8080", Deadline: 60 * time.Second}
	path := os.Getenv("GATEWAY_CONFIG")
	if path == "" {
		path = "configs/gateway.yaml"
	}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	if v := os.Getenv("GATEWAY_LISTEN"); v != "" {
		c.Listen = v
	}
	if url := os.Getenv("AI_URL"); url != "" {
		c.AIURL = url
	}
	mode := os.Getenv("GATEWAY_MODE")
	if mode != "" && mode != "demo" && mode != "real" {
		return c, errors.New("GATEWAY_MODE must be demo or real")
	}
	enabled := c.Providers[:0]
	for _, b := range c.Providers {
		if mode == "real" && b.Mock {
			continue
		}
		if b.Name == "ollama" && os.Getenv("DISABLE_OLLAMA") == "true" {
			continue
		}
		if b.KeyEnv != "" && os.Getenv(b.KeyEnv) == "" {
			continue
		}
		if u := os.Getenv("OLLAMA_URL"); b.Name == "ollama" && u != "" {
			b.URL = u
		}
		enabled = append(enabled, b)
	}
	c.Providers = enabled
	if len(c.Providers) == 0 {
		return c, errors.New("no providers")
	}
	seen := map[string]bool{}
	for _, b := range c.Providers {
		if p := b.Price; p != nil && (p.Input < 0 || p.Output < 0 || p.Version == "") {
			return c, errors.New("invalid rate card")
		}
		if seen[b.Name] || b.Limit < 0 || b.Queue < 0 || b.Weight < 0 {
			return c, errors.New("duplicate backend or invalid limits")
		}
		seen[b.Name] = true
		if b.Name == "" || b.URL == "" || b.Model == "" {
			return c, errors.New("invalid provider")
		}
	}
	if c.Deadline <= 0 || c.Timeout <= 0 {
		return c, errors.New("invalid deadline")
	}
	return c, nil
}
