package mdedit

import "testing"

func TestStructuralUndo(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[0]
	ed.MoveBlock(1)
	if got := ed.Markdown(); got != "b\n\na" {
		t.Fatalf("moved = %q", got)
	}
	ed.Undo()
	if got := ed.Markdown(); got != "a\n\nb" {
		t.Fatalf("undo = %q", got)
	}
	ed.Redo()
	if got := ed.Markdown(); got != "b\n\na" {
		t.Fatalf("redo = %q", got)
	}
}
