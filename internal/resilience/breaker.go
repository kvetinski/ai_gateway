package resilience

import (
	"sync"
	"time"
)

type Outcome int

const (
	Inconclusive Outcome = iota
	Success
	Failure
)

// A generation prevents late completions from reopening or closing a newer circuit.
type Breaker struct {
	mu         sync.Mutex
	failures   int
	until      time.Time
	probing    bool
	generation uint64
}

func (b *Breaker) Allow(now time.Time) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Before(b.until) || b.probing {
		return 0, false
	}
	b.probing = !b.until.IsZero()
	return b.generation, true
}
func (b *Breaker) Finish(g uint64, outcome Outcome, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if g != b.generation {
		return
	}
	switch outcome {
	case Failure:
		b.failures++
		if b.probing || b.failures >= 5 {
			b.until = now.Add(30 * time.Second)
		}
	case Success:
		b.failures = 0
		b.until = time.Time{}
	case Inconclusive:
		// Retain the failure count and cooldown so a probe can be replaced.
	}
	// Invalidate earlier attempts on opening and after every probe,
	// including a cancelled probe whose replacement can start immediately.
	if b.probing || !b.until.IsZero() {
		b.generation++
	}
	b.probing = false
}
func (b *Breaker) Open() bool { b.mu.Lock(); defer b.mu.Unlock(); return !b.until.IsZero() }
func Transient(code int) bool { return code == 429 || code >= 500 && code <= 599 }
