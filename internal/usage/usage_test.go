package usage

import (
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"testing"
)

func TestCost(t *testing.T) {
	a := Attempt{Backend: config.Backend{Price: &config.Price{Version: "test", Input: 1, Output: 3}}}
	if a.Cost() != nil {
		t.Fatal("missing usage")
	}
	a.Result.Usage = &provider.Tokens{Input: 1000000, Output: 500000}
	if *a.Cost() != 2.5 {
		t.Fatal()
	}
	a.Backend.Local = true
	if a.Cost() != nil {
		t.Fatal()
	}
	a.Backend.Price = nil
	if a.Cost() != nil {
		t.Fatal()
	}
}
