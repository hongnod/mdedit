package mdedit

import "testing"

func TestSourceOffsets(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[1]
	ed.blocks[1].rich.caret = 1
	if got := ed.SourceOffset(); got != 4 {
		t.Fatalf("offset = %d, want 4", got)
	}
	b, local, ok := ed.BlockAtSource(4)
	if !ok || b != ed.blocks[1] || local != 1 {
		t.Fatalf("block=%v local=%d ok=%v", b, local, ok)
	}
}

func TestHeadingSourceOffset(t *testing.T) {
	ed := New(Options{Markdown: "# H"})
	ed.focus = ed.blocks[0]
	ed.blocks[0].rich.caret = 1
	if got := ed.SourceOffset(); got != 3 {
		t.Fatalf("offset = %d, want 3", got)
	}
}
