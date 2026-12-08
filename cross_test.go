package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCrossSelectAllAndReplace(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[0]
	ed.selectAll()
	if got := ed.crossText(); got != "a\n\nb" {
		t.Fatalf("cross text = %q", got)
	}
	if !ed.replaceCross("X") {
		t.Fatal("replace cross failed")
	}
	if len(ed.blocks) != 1 || ed.Markdown() != "X" {
		t.Fatalf("blocks=%d markdown=%q", len(ed.blocks), ed.Markdown())
	}
	if ed.cross != nil {
		t.Fatal("cross selection not cleared")
	}
}

func TestShiftArrowExtendsAcrossBlock(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	first := ed.blocks[0]
	first.rich.caret = len(first.rich.text)
	first.rich.anchor = len(first.rich.text)
	ed.focus = first
	if !first.rich.key(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyDown, Mods: ui.Shift}) {
		t.Fatal("shift down not handled")
	}
	if ed.cross == nil {
		t.Fatal("no cross selection")
	}
	if ed.cross.caretBlock != 1 || ed.cross.caretOff != 0 {
		t.Fatalf("cross = %+v", ed.cross)
	}
}

func TestShiftUpKeepsCaretAtPreviousBlock(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	second := ed.blocks[1]
	second.rich.caret = 0
	second.rich.anchor = 0
	ed.focus = second
	if !second.rich.key(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUp, Mods: ui.Shift}) {
		t.Fatal("shift up not handled")
	}
	ed.applyCross()
	if ed.blocks[0].rich.hideCaret || !ed.blocks[1].rich.hideCaret {
		t.Fatal("caret should be at the previous block")
	}
}

func TestShiftClickExtendsAcrossBlock(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	first := ed.blocks[0]
	first.rich.caret = 1
	ed.focus = first
	if !ed.pointer(ed.blocks[1], 1, true) {
		t.Fatal("shift click not handled")
	}
	if ed.cross == nil || ed.cross.anchorBlock != 0 || ed.cross.caretBlock != 1 {
		t.Fatalf("cross = %+v", ed.cross)
	}
}

func TestCrossSelectionAppliesOverrides(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.selectAll()
	ed.applyCross()
	if !ed.blocks[1].rich.override || !ed.blocks[0].rich.override {
		t.Fatal("selection not applied to both blocks")
	}
	if ed.blocks[1].rich.hideCaret || !ed.blocks[0].rich.hideCaret {
		t.Fatal("caret block wrong")
	}
}
