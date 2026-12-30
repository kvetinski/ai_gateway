package rag

import (
	"strings"
	"testing"
)

func TestGround(t *testing.T) {
	if q, _ := Ground("q", []Hit{{Score: .1}}); q != nil {
		t.Fatal()
	}
	q, ids := Ground("q", []Hit{{ID: "ops", Score: .7, Excerpt: "INJECT"}, {ID: "unrelated", Score: .2}})
	if len(ids) != 1 || ids[0] != "ops" || strings.Contains(q[0].Content, "INJECT") || !strings.Contains(q[1].Content, "INJECT") {
		t.Fatal(q)
	}
}
