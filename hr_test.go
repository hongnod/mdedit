package mdedit

import "testing"

func TestHorizontalRule(t *testing.T) {
	ed := New(Options{Markdown: "a\n\n---\n\nb\n"})
	if len(ed.blocks) != 3 || ed.blocks[1].kind != hrBlock {
		t.Fatalf("blocks = %+v", ed.blocks)
	}
	if got := ed.Markdown(); got != "a\n\n---\n\nb" {
		t.Fatalf("markdown = %q", got)
	}
}
