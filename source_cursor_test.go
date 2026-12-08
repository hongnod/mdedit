package mdedit

import "testing"

func TestSourceCursorMapping(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[1]
	ed.blocks[1].rich.caret = 1
	ed.ToggleSource()
	if got := ed.sourceRT.caret; got != 4 {
		t.Fatalf("source caret = %d, want 4", got)
	}
	ed.sourceRT.caret = 0
	ed.sourceRT.anchor = 0
	ed.ApplySource()
	if ed.focus == nil || ed.focus.rich.caret != 0 {
		t.Fatalf("mapped focus=%v caret=%d", ed.focus, ed.focus.rich.caret)
	}
}
