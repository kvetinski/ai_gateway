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
		b.Finish(g, Failure, now)
	}
	b.Finish(0, Success, now)
	if _, ok := b.Allow(now); ok || !b.Open() {
		t.Fatal()
	}
	for _, outcome := range []Outcome{Failure, Success} {
		now = now.Add(31 * time.Second)
		g, ok := b.Allow(now)
		if !ok {
			t.Fatal()
		}
		if _, ok = b.Allow(now); ok {
			t.Fatal("second probe allowed")
		}
		b.Finish(g, outcome, now)
	}
	if b.Open() || !Transient(429) || !Transient(503) || Transient(400) {
		t.Fatal()
	}
}

func TestCancelledProbe(t *testing.T) {
	var b Breaker
	now := time.Now()
	for range 5 {
		g, _ := b.Allow(now)
		b.Finish(g, Failure, now)
	}
	now = now.Add(31 * time.Second)
	probe, ok := b.Allow(now)
	if !ok {
		t.Fatal("expected a probe")
	}
	b.Finish(probe, Inconclusive, now)
	replacement, ok := b.Allow(now)
	if !ok || !b.Open() {
		t.Fatal("cancelled probe must leave the breaker open and release the probe slot")
	}
	b.Finish(probe, Success, now)
	if _, allowed := b.Allow(now); allowed || !b.Open() {
		t.Fatal("stale probe affected its replacement")
	}
	b.Finish(replacement, Success, now)
	if b.Open() {
		t.Fatal("successful replacement should close the breaker")
	}
}
