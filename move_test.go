package mdedit

import "testing"

func TestMoveBlock(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[0]
	ed.MoveBlock(1)
	if got := ed.Markdown(); got != "b\n\na" {
		t.Fatalf("markdown = %q", got)
	}
	ed.MoveBlock(-1)
	if got := ed.Markdown(); got != "a\n\nb" {
		t.Fatalf("markdown = %q", got)
	}
}
