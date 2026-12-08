package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBlockAnchorDragsBlock checks the grip in the left margin: pressing it and
// dragging past the next block's middle reorders the document. The anchor was
// lost when the block layout was reworked; this keeps it from disappearing
// silently again.
func TestBlockAnchorDragsBlock(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	r0 := ed.blockRects[ed.blocks[0]]
	r1 := ed.blockRects[ed.blocks[1]]
	if r0.H == 0 || r1.H == 0 {
		t.Fatalf("no block rects: %v %v", r0, r1)
	}
	// The handle is an 18×18 box at Left(-18) of the block, so its centre sits
	// 9 DIPs left of the block's own left edge.
	h, ok := ed.dragRects[ed.blocks[0]]
	if !ok || h.W == 0 {
		t.Fatalf("no block anchor: %v", ed.dragRects)
	}
	x, y := h.X+h.W/2, h.Y+h.H/2
	tt.Press(x, y)
	tt.Move(x, r1.Y+r1.H+6)
	tt.Release(x, r1.Y+r1.H+6)
	if got := ed.Markdown(); got != "two\n\none" {
		t.Fatalf("after dragging the anchor = %q, want blocks swapped", got)
	}
}

// TestCtrlEnterInsertsBlockAfterCursor checks the command the toolbar's "＋文"
// runs: a new empty paragraph after the block the caret is in, with the caret's
// block left whole.
func TestCtrlEnterInsertsBlockAfterCursor(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	tt.ClickAt(45, 25)
	if ed.focus == nil || ed.focus.rich == nil {
		t.Fatal("no focused block")
	}
	// Caret in the middle of the first block, not at its end.
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyRight)
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Type("X")
	if got := ed.Markdown(); got != "one\n\nX\n\ntwo" {
		t.Fatalf("after Ctrl+Enter and typing = %q, want a block between the two", got)
	}
	if len(ed.blocks) != 3 {
		t.Fatalf("blocks = %d, want 3", len(ed.blocks))
	}
	if b := ed.blocks[2]; b.rich == nil || b.rich.String() != "two" {
		t.Fatalf("last block = %q", b.rich.String())
	}
}

// TestAddBlockAfterKeepsContainer checks that the insert stays in the block's
// container: a paragraph inside a quote gets its new sibling inside the quote.
func TestAddBlockAfterKeepsContainer(t *testing.T) {
	ed := New(Options{Markdown: "> a\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	tt.ClickAt(60, 25)
	if ed.focus == nil {
		t.Fatal("no focused block")
	}
	inner := ed.focus
	ed.addBlockAfter(inner, paraBlock)
	if p, _, ok := ed.parentAndIndex(ed.focus); !ok || p == nil || p.kind != quoteBlock {
		t.Fatalf("new block is not inside the quote: %v", p)
	}
	if p, _, ok := ed.parentAndIndex(inner); !ok || p == nil || p.kind != quoteBlock {
		t.Fatalf("original block left the quote: %v", p)
	}
}

// TestMoveBlockByMovesDown locks the index arithmetic the anchor and the block
// menu share: moving the first block down one slot must actually move it.
func TestMoveBlockByMovesDown(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb\n\nc"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	ed.moveBlockBy(ed.blocks[0], 1)
	if got := ed.Markdown(); got != "b\n\na\n\nc" {
		t.Fatalf("after moving down = %q", got)
	}
	ed.moveBlockBy(ed.blocks[1], -1)
	if got := ed.Markdown(); got != "a\n\nb\n\nc" {
		t.Fatalf("after moving back up = %q", got)
	}
}
