package mdedit

import "testing"

func TestSourceSelectionMapsToCrossSelection(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[0]
	ed.blocks[0].rich.anchor = 0
	ed.blocks[0].rich.caret = 1
	ed.ToggleSource()
	ed.sourceRT.anchor = 0
	ed.sourceRT.caret = 4
	ed.ApplySource()
	if ed.cross == nil {
		t.Fatal("expected a cross-block selection")
	}
	if ed.cross.anchorBlock != 0 || ed.cross.caretBlock != 1 {
		t.Fatalf("cross = %+v", ed.cross)
	}
}
