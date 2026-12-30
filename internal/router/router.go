package router

import (
	"aigateway/internal/config"
	"aigateway/internal/resilience"
	"context"
	"sync"
)

type Target struct {
	Circuit          resilience.Breaker
	Backend          config.Backend
	active, admitted chan struct{}
	score            int
}

func (t *Target) Acquire(ctx context.Context) bool {
	select {
	case t.admitted <- struct{}{}:
	default:
		return false
	}
	select {
	case t.active <- struct{}{}:
		return true
	case <-ctx.Done():
		<-t.admitted
		return false
	}
}
func (t *Target) Release() { <-t.active; <-t.admitted }

type Router struct {
	mu    sync.Mutex
	pools map[string][]*Target
}

func New(backends []config.Backend) *Router {
	r := &Router{pools: map[string][]*Target{}}
	var pool, mocks []*Target
	for _, b := range backends {
		if b.Limit == 0 {
			b.Limit = 16
		}
		if b.Weight == 0 {
			b.Weight = 1
		}
		t := &Target{Backend: b, active: make(chan struct{}, b.Limit), admitted: make(chan struct{}, b.Limit+b.Queue)}
		if b.Local {
			r.pools["local"] = append(r.pools["local"], t)
			r.pools["runbook-assistant"] = r.pools["local"]
		}
		if b.Mock {
			mocks = append(mocks, t)
		} else {
			pool = append(pool, t)
		}
	}
	// Test clients pin these aliases for every request, even across a mode change.
	if len(mocks) > 0 {
		r.pools["mock-balanced"] = mocks
		r.pools["mock-reliable"] = mocks
		pool = mocks
	}
	if len(pool) > 0 {
		r.pools["balanced"] = pool
		r.pools["reliable"] = pool
	}
	return r
}
func (r *Router) Models() []string {
	var names []string
	for _, name := range []string{"balanced", "reliable", "local", "runbook-assistant", "mock-balanced", "mock-reliable"} {
		if len(r.pools[name]) > 0 {
			names = append(names, name)
		}
	}
	return names
}
func (r *Router) Candidates(alias string) []*Target {
	pool := r.pools[alias]
	out := append([]*Target(nil), pool...)
	if (alias != "balanced" && alias != "mock-balanced") || len(pool) < 2 {
		return out
	}
	// Smooth weighted round robin distributes even short runs of requests.
	r.mu.Lock()
	defer r.mu.Unlock()
	best, total := 0, 0
	for i, t := range pool {
		t.score += t.Backend.Weight
		total += t.Backend.Weight
		if t.score > pool[best].score {
			best = i
		}
	}
	pool[best].score -= total
	out[0], out[best] = out[best], out[0]
	return out
}
