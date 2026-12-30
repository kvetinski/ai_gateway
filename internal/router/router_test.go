package router

import (
	"aigateway/internal/config"
	"context"
	"testing"
)

func TestSplitAndIsolation(t *testing.T) {
	r := New([]config.Backend{{Name: "a", Weight: 7}, {Name: "b", Weight: 3, Local: true}})
	n := 0
	for range 1000 {
		if r.Candidates("balanced")[0].Backend.Name == "a" {
			n++
		}
	}
	if n != 700 || len(r.Candidates("local")) != 1 || len(r.Models()) != 3 || r.Candidates("unknown") != nil {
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
