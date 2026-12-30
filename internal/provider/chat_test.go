package provider

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, q := range []string{
		`{}`, `{"model":"a","messages":[{"role":"user","content":"ok"}],"tools":[]}`,
		`{"model":"a","messages":[{"role":"user","content":"ok"}],"max_tokens":0}`,
		`{"model":"a","messages":[{"role":"user","content":"ok"}]}{}`,
	} {
		if _, err := Decode(strings.NewReader(q)); err == nil {
			t.Error(q)
		}
	}
	if _, err := Decode(strings.NewReader(`{"model":"a","messages":[{"role":"user","content":"ok"}]}`)); err != nil {
		t.Fatal(err)
	}
}
