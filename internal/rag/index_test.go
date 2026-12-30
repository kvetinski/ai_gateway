package rag

import "testing"

func TestSections(t *testing.T) {
	hits := sections("# Intro\n\ntext\n## Fix\nrestart\n")
	if len(hits) != 2 || hits[0].Heading != "Intro" || hits[1].Excerpt != "restart" {
		t.Fatal(hits)
	}
	if (Index{}).Put(t.Context(), "person@example.org", "secret") == nil {
		t.Fatal("nonpublic id accepted")
	}
}
