package mdedit

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// longDoc returns a document of n paragraphs, each wrapping to a few lines.
func longDoc(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "第 %d 段：有机器从未写过水位时，只删除 HLC 早于最旧保留快照的、同一本书的 op。", i)
		b.WriteString("这给尚未同步的机器留下隐患，正确做法是让其他机器同步、写水位。\n\n")
	}
	return b.String()
}

// laidOut counts the blocks whose text has been shaped.
func laidOut(ed *Editor) int {
	n := 0
	for _, b := range ed.blocks {
		if b.rich != nil && b.rich.layout != nil {
			n++
		}
	}
	return n
}

// TestVirtualizesLongDocument checks that a document far taller than the window
// only has the blocks around the viewport shaped, and that scrolling moves the
// shaped window with it.
func TestVirtualizesLongDocument(t *testing.T) {
	ed := New(Options{Markdown: longDoc(400)})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	if ed.contentH < 6000 {
		t.Fatalf("content height = %v, want the whole document", ed.contentH)
	}
	if got := laidOut(ed); got > 40 {
		t.Fatalf("first frame shaped %d of %d blocks", got, len(ed.blocks))
	}
	first := laidOut(ed)

	// Scroll most of the way down: the blocks there are shaped, the ones far
	// above are let go.
	ed.scroll.Y = ed.contentH - 700
	tt.Frame()
	var drawn int
	for _, b := range ed.blocks {
		if r, ok := ed.blockRects[b]; ok && r.Y+r.H > 0 && r.Y < 600 {
			drawn++
		}
	}
	if drawn == 0 {
		t.Fatal("nothing drawn after scrolling")
	}
	if got := laidOut(ed); got > 60 {
		t.Fatalf("after scrolling the end shaped %d blocks", got)
	}
	if first == 0 {
		t.Fatal("nothing shaped at all")
	}

	// Back to the top: still shaped, still bounded.
	ed.scroll.Y = 0
	tt.Frame()
	if got := laidOut(ed); got > 60 {
		t.Fatalf("after scrolling back shaped %d blocks", got)
	}
}

// TestVirtualizedBlockEdits checks that a block far down the document can be
// clicked and typed into once scrolled to.
func TestVirtualizedBlockEdits(t *testing.T) {
	ed := New(Options{Markdown: longDoc(300)})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	ed.scroll.Y = 3000
	tt.Frame()
	// Find a paragraph drawn in the window and click its middle.
	target := -1
	for i, b := range ed.blocks {
		if r, ok := ed.blockRects[b]; ok && r.Y > 100 && r.Y+r.H < 500 {
			target = i
			break
		}
	}
	if target < 0 {
		t.Fatal("no block drawn after scrolling")
	}
	r := ed.blockRects[ed.blocks[target]]
	tt.ClickAt(r.X+30, r.Y+r.H/2)
	tt.Type("改")
	if got := ed.Markdown(); strings.Count(got, "改") != 1 {
		t.Fatalf("typing went missing: %q", got[:min(len(got), 80)])
	}
	if ed.focus == nil || ed.focus.rich == nil || !strings.Contains(ed.focus.rich.String(), "改") {
		t.Fatalf("the focused block missed the typing: %+v", ed.focus)
	}
}

// TestNavRevealsVirtualizedBlock checks that Alt+↓ reaching a block the view had
// left out builds and focuses it.
func TestNavRevealsVirtualizedBlock(t *testing.T) {
	ed := New(Options{Markdown: longDoc(300)})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	first := ed.blocks[0]
	first.rich.wantFocus = true
	tt.Frame()
	tt.Frame()
	for i := 0; i < 40; i++ {
		tt.Key(ui.Alt, ui.KeyDown)
		tt.Frame()
	}
	moved := ed.indexOf(ed.focus)
	if moved <= 10 {
		t.Fatalf("focus only reached block %d", moved)
	}
	if ed.focus.rich == nil || ed.focus.rich.layout == nil {
		t.Fatalf("block %d is focused but not shaped", moved)
	}
	if y := ed.blockY[ed.rootOf(ed.focus)]; y < 0 {
		t.Fatalf("no place for the focused block")
	}
}
