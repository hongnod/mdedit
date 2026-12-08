package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBackspaceMergesBlocks(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	second := ed.blocks[1]
	second.rich.caret = 0
	second.rich.anchor = 0
	if !second.rich.key(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyBackspace}) {
		t.Fatal("backspace not handled")
	}
	if len(ed.blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(ed.blocks))
	}
	if got := ed.Markdown(); got != "ab" {
		t.Fatalf("markdown = %q", got)
	}
}

func TestBackspaceRemovesEmptyBlock(t *testing.T) {
	ed := New(Options{Markdown: "a\n\n"})
	// Markdown "a\n\n" parses to one paragraph; append an empty leaf.
	p := newParagraph("")
	ed.wire(p)
	ed.roots = append(ed.roots, p)
	ed.reindex()
	ed.focus = p
	if !p.rich.key(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyBackspace}) {
		t.Fatal("backspace not handled")
	}
	if len(ed.blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(ed.blocks))
	}
}
