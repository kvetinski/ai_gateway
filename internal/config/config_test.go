package config

import "testing"

func TestModes(t *testing.T) {
	t.Setenv("GATEWAY_CONFIG", "../../configs/gateway.yaml")
	t.Setenv("DISABLE_OLLAMA", "false")
	t.Setenv("GATEWAY_MODE", "real")
	t.Setenv("OPENAI_API_KEY", "")
	cfg, err := Load()
	if err != nil || len(cfg.Providers) != 1 || !cfg.Providers[0].Local {
		t.Fatal(cfg, err)
	}
	t.Setenv("OPENAI_API_KEY", "placeholder")
	cfg, err = Load()
	if err != nil || len(cfg.Providers) != 2 || cfg.Providers[1].Name != "hosted" {
		t.Fatal(cfg, err)
	}
	t.Setenv("GATEWAY_MODE", "typo")
	if _, err = Load(); err == nil {
		t.Fatal("accepted invalid mode")
	}
}
