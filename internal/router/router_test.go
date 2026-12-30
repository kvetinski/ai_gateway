package router

import (
	"aigateway/internal/config"
	"context"
	"slices"
	"testing"
)

func TestMockAliases(t *testing.T) {
	r := New([]config.Backend{
		{Name: "a", Mock: true, Weight: 7},
		{Name: "b", Mock: true, Weight: 3},
		{Name: "hosted"},
	})
	for _, alias := range []string{"mock-balanced", "mock-reliable"} {
		if !slices.Contains(r.Models(), alias) {
			t.Fatal("missing alias", alias)
		}
		first := 0
		for range 10 {
			pool := r.Candidates(alias)
			if len(pool) != 2 || !pool[0].Backend.Mock || !pool[1].Backend.Mock {
				t.Fatal("non-mock candidate", alias)
			}
			if pool[0].Backend.Name == "a" {
				first++
			}
		}
		if alias == "mock-balanced" && first != 7 || alias == "mock-reliable" && first != 10 {
			t.Fatal(alias, first)
		}
	}
}

func TestSplitAndIsolation(t *testing.T) {
	r := New([]config.Backend{{Name: "a", Weight: 7}, {Name: "b", Weight: 3, Local: true}})
	n := 0
	for range 1000 {
		if r.Candidates("balanced")[0].Backend.Name == "a" {
			n++
		}
	}
	if n != 700 || len(r.Candidates("local")) != 1 || len(r.Models()) != 4 || r.Candidates("unknown") != nil {
		t.Fatal(n)
	}
	if r.Candidates("reliable")[0].Backend.Name != "a" {
		t.Fatal("priority")
	}
}
func TestBounded(t *testing.T) {
	r := New([]config.Backend{{Mock: true, Limit: 1, Queue: 1}, {Local: true}})
	target := r.Candidates("balanced")[0]
	if !target.Backend.Mock || !target.Acquire(t.Context()) {
		t.Fatal()
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if target.Acquire(ctx) {
		t.Fatal()
	}
	target.admitted <- struct{}{}
	if target.Acquire(ctx) {
		t.Fatal()
	}
	<-target.admitted
	target.Release()
}
