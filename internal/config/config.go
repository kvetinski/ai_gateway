package config

import (
	"errors"
	"go.yaml.in/yaml/v3"
	"os"
	"time"
)

type Config struct {
	Listen   string
	Deadline time.Duration
}

func Load() (Config, error) {
	c := Config{Listen: ":8080", Deadline: 60 * time.Second}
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
	if c.Deadline <= 0 {
		return c, errors.New("invalid deadline")
	}
	return c, nil
}
