package main

import (
	"maps"
	"testing"
)

func TestEvaluationInputs(t *testing.T) {
	var cases Dataset
	var baseline thresholds
	read("cases.json", &cases)
	read("baseline.json", &baseline)
	for _, live := range []bool{false, true} {
		if err := cases.validate(baseline, live); err != nil {
			t.Fatal(err)
		}
		for group := range cases.groups(live) {
			partial := maps.Clone(baseline)
			delete(partial, group)
			if cases.validate(partial, live) == nil {
				t.Errorf("accepted missing threshold for %s", group)
			}
		}
	}
	deterministic := maps.Clone(baseline)
	delete(deterministic, "citations")
	if err := cases.validate(deterministic, false); err != nil {
		t.Fatal("live thresholds should be optional for a deterministic run", err)
	}
	for _, minimum := range []*float64{nil, new(-0.01), new(1.01)} {
		invalid := maps.Clone(baseline)
		invalid["pii"] = minimum
		if cases.validate(invalid, false) == nil {
			t.Fatal("invalid threshold accepted")
		}
	}
	for name, change := range map[string]func(*Dataset){
		"empty":          func(d *Dataset) { *d = Dataset{} },
		"retrieval":      func(d *Dataset) { d.Known = nil },
		"pii":            func(d *Dataset) { d.PII = nil },
		"unknown":        func(d *Dataset) { d.Unknown = nil },
		"injections":     func(d *Dataset) { d.Injections = nil },
		"blank question": func(d *Dataset) { d.Unknown = []string{" "} },
		"unrelated PII":  func(d *Dataset) { d.PII = [][2]string{{"hello", "absent"}} },
	} {
		t.Run(name, func(t *testing.T) {
			partial := cases
			change(&partial)
			if partial.validate(baseline, false) == nil {
				t.Fatal("incomplete dataset accepted")
			}
		})
	}
	cases.Known[0].Fact = ""
	if cases.validate(baseline, true) == nil {
		t.Fatal("empty phrase would match every generated answer")
	}
}
