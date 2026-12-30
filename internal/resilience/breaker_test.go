package resilience

import (
	"testing"
	"time"
)

func TestCircuit(t *testing.T) {
	var b Breaker
	now := time.Now()
	for range 5 {
		g, ok := b.Allow(now)
		if !ok {
			t.Fatal()
		}
		b.Finish(g, true, now)
	}
	b.Finish(0, false, now)
	if _, ok := b.Allow(now); ok || !b.Open() {
		t.Fatal()
	}
	for _, fail := range []bool{true, false} {
		now = now.Add(31 * time.Second)
		g, ok := b.Allow(now)
		if !ok {
			t.Fatal()
		}
		if _, ok = b.Allow(now); ok {
			t.Fatal("second probe allowed")
		}
		b.Finish(g, fail, now)
	}
	if b.Open() || !Transient(429) || !Transient(503) || Transient(400) {
		t.Fatal()
	}
}
