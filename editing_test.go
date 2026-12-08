package mdedit

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTypingMarkdownShortcuts checks that the Markdown markers typed at the
// start of a paragraph make the block they mark, as Typora and md-edit do —
// a paragraph left holding "# 标题" would reopen as a heading.
func TestTypingMarkdownShortcuts(t *testing.T) {
	for _, tc := range []struct {
		typed string
		kind  blockKind
		level int
		num   int
		want  string
	}{
		{"# ", headingBlock, 1, 0, "# hello"},
		{"### ", headingBlock, 3, 0, "### hello"},
		{"- ", bulletBlock, 0, 0, "- hello"},
		{"* ", bulletBlock, 0, 0, "- hello"},
		{"+ ", bulletBlock, 0, 0, "- hello"},
		{"1. ", numberBlock, 0, 1, "1. hello"},
		{"12) ", numberBlock, 0, 12, "12. hello"},
	} {
		ed := New(Options{Markdown: "hello\n"})
		tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
		tt.ClickAt(25, 25)
		tt.Type(tc.typed)
		b := ed.blocks[0]
		if b.kind != tc.kind || b.level != tc.level || b.rich.String() != "hello" {
			t.Errorf("%q -> kind=%s level=%d text=%q", tc.typed, kindName(b.kind), b.level, b.rich.String())
			continue
		}
		if tc.kind == numberBlock && b.number != tc.num {
			t.Errorf("%q -> number=%d, want %d", tc.typed, b.number, tc.num)
		}
		if got := ed.Markdown(); got != tc.want {
			t.Errorf("%q -> markdown %q, want %q", tc.typed, got, tc.want)
		}
	}
}

// TestTypingCodeFence checks the fence shortcut: bare backticks wait, and a
// space or Enter after them — with an optional info string — opens a code
// block, as md-edit reads a fence.
func TestTypingCodeFence(t *testing.T) {
	type want struct {
		kind blockKind
		lang string
		md   string
	}
	for _, tc := range []struct {
		doc, type_ string
		enter      bool
		want       want
	}{
		{"hello\n", "```", false, want{paraBlock, "", "\\`\\`\\`hello"}},
		{"hello\n", "``` ", false, want{codeBlock, "", "```\nhello\n```"}},
		{"hello\n", "```go ", false, want{codeBlock, "go", "```go\nhello\n```"}},
		{"\n", "```go", true, want{codeBlock, "go", "```go\n\n```"}},
		{"hello\n", "~~~js ", false, want{codeBlock, "js", "```js\nhello\n```"}},
	} {
		ed := New(Options{Markdown: tc.doc})
		tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
		tt.ClickAt(25, 25)
		tt.Type(tc.type_)
		if tc.enter {
			tt.Key(0, ui.KeyEnter)
		}
		b := ed.blocks[0]
		if b.kind != tc.want.kind {
			t.Fatalf("%q on %q: kind = %s, want %s", tc.type_, tc.doc, kindName(b.kind), kindName(tc.want.kind))
		}
		if b.kind == codeBlock && strings.TrimSpace(b.lang) != tc.want.lang {
			t.Fatalf("%q on %q: lang = %q, want %q", tc.type_, tc.doc, b.lang, tc.want.lang)
		}
		if got := ed.Markdown(); got != tc.want.md {
			t.Fatalf("%q on %q: markdown = %q, want %q", tc.type_, tc.doc, got, tc.want.md)
		}
	}
}

// TestEnterContinuesList checks that Enter at the end of a list item starts
// the next item of the same kind, rather than dropping a paragraph between.
func TestEnterContinuesList(t *testing.T) {
	for _, tc := range []struct {
		md   string
		want string
	}{
		{"- one\n- two\n", "- one\n- next\n- two"},
		{"1. one\n2. two\n", "1. one\n2. next\n2. two"},
	} {
		ed := New(Options{Markdown: tc.md})
		tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
		tt.ClickAt(60, 25)
		tt.Key(0, ui.KeyEnd)
		tt.Key(0, ui.KeyEnter)
		tt.Type("next")
		if got := ed.Markdown(); got != tc.want {
			t.Errorf("Enter in %q -> %q, want %q", tc.md, got, tc.want)
		}
	}
}

// TestEnterOnEmptyListItemExits checks that Enter on an empty item leaves the
// list, as Markdown and every WYSIWYG editor do: the first Enter starts the
// next item, the second one ends the list.
func TestEnterOnEmptyListItemExits(t *testing.T) {
	ed := New(Options{Markdown: "- a\n- b\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(60, 25)
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if b := ed.blocks[1]; b.kind != bulletBlock || b.rich.String() != "" {
		t.Fatalf("first Enter: kind=%s text=%q", kindName(b.kind), b.rich.String())
	}
	tt.Key(0, ui.KeyEnter)
	if b := ed.blocks[1]; b.kind != paraBlock {
		t.Fatalf("second Enter: kind=%s, want paragraph", kindName(b.kind))
	}
	tt.Type("x")
	if got := ed.Markdown(); got != "- a\n\nx\n\n- b" {
		t.Fatalf("markdown = %q", got)
	}
}

// TestEnterAfterHeadingStartsParagraph checks that Enter at the end of a
// heading starts body text, not another heading.
func TestEnterAfterHeadingStartsParagraph(t *testing.T) {
	ed := New(Options{Markdown: "# title\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(40, 25)
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	tt.Type("body")
	if got := ed.Markdown(); got != "# title\n\nbody" {
		t.Fatalf("markdown = %q", got)
	}
}

// TestArrowMovesBetweenBlocks checks that Down at the last line of a block
// goes to the block below (and Up back), instead of staying put — Alt+↑/↓
// alone made plain arrows feel dead.
func TestArrowMovesBetweenBlocks(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(45, 25)
	tt.Key(0, ui.KeyDown)
	tt.Type("X")
	if got := ed.Markdown(); got != "one\n\nXtwo" {
		t.Fatalf("Down -> %q, want one\\n\\nXtwo", got)
	}
	tt.Key(0, ui.KeyUp)
	tt.Type("Y")
	if got := ed.Markdown(); got != "oneY\n\nXtwo" {
		t.Fatalf("Up -> %q, want oneY\\n\\nXtwo", got)
	}
}

// TestUnderlineShortcutFormatsSelection checks Ctrl+U, which Markdown has no
// syntax for: the run carries the underline instead, and the file gets <u>.
func TestUnderlineShortcutFormatsSelection(t *testing.T) {
	ed := New(Options{Markdown: "hello\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Key(0, ui.KeyHome)
	tt.Key(ui.Shift, ui.KeyEnd)
	tt.Key(ui.Cmd, ui.KeyU)
	if got := ed.Markdown(); got != "<u>hello</u>" {
		t.Fatalf("markdown = %q, want <u>hello</u>", got)
	}
}

// TestUnderlineCrossBlock checks the same shortcut over the editor's
// cross-block selection.
func TestUnderlineCrossBlock(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyU)
	if got := ed.Markdown(); !strings.Contains(got, "<u>one</u>") || !strings.Contains(got, "<u>two</u>") {
		t.Fatalf("markdown = %q", got)
	}
}

// TestBoldShortcutFormatsCrossBlockSelection checks that Ctrl+B formats the
// editor's cross-block selection, not just the focused field's.
func TestBoldShortcutFormatsCrossBlockSelection(t *testing.T) {
	ed := New(Options{Markdown: "hello\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyB)
	if got := ed.Markdown(); got != "**hello**" {
		t.Fatalf("markdown = %q, want **hello**", got)
	}
}

// TestTypingQuoteShortcut checks that "> " at the start of a paragraph makes a
// quote whose paragraph keeps the text, so it still takes input — a quote owns
// a block tree, and its own rich text is never drawn.
func TestTypingQuoteShortcut(t *testing.T) {
	ed := New(Options{Markdown: "hello\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Type("> ")
	block := ed.blocks[0]
	if got := block.rich.String(); got != "hello" {
		t.Fatalf("text = %q", got)
	}
	p, _, ok := ed.parentAndIndex(block)
	if !ok || p == nil || p.kind != quoteBlock {
		t.Fatalf("the paragraph is not inside a quote: %+v", p)
	}
	if got := ed.Markdown(); got != "> hello" {
		t.Fatalf("markdown = %q", got)
	}
}

// TestQuoteButtonKeepsText checks the toolbar's quote, which used to hide the
// paragraph's text inside a quote with no paragraph to draw it.
func TestQuoteButtonKeepsText(t *testing.T) {
	ed := New(Options{Markdown: "hello\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	ed.setKind(quoteBlock, 0)
	if got := ed.Markdown(); got != "> hello" {
		t.Fatalf("markdown = %q", got)
	}
	if got := ed.focus.rich.String(); got != "hello" {
		t.Fatalf("focused text = %q", got)
	}
}

// TestEnterInQuoteStartsALine checks that Enter inside a quote starts another
// line of it — a newline in the quote's paragraph, which serializes as another
// "> " line — and that an empty quote is left with Enter.
func TestEnterInQuoteStartsALine(t *testing.T) {
	ed := New(Options{Markdown: "> a\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(60, 25)
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	tt.Type("b")
	if got := ed.Markdown(); got != "> a\n> b" {
		t.Fatalf("after Enter = %q", got)
	}

	// An empty quote is left with Enter.
	empty := New(Options{Markdown: "> \n"})
	tt2 := ui.NewTester(func(c *ui.Context) { empty.View(c) }, 900, 600)
	tt2.ClickAt(60, 25)
	tt2.Key(0, ui.KeyEnter)
	if b := empty.focus; b == nil || b.kind != paraBlock {
		t.Fatalf("focus after leaving the quote = %+v", b)
	}
	if p, _, ok := empty.parentAndIndex(empty.focus); ok && p != nil {
		t.Fatalf("still inside %v", p.kind)
	}
	if got := empty.Markdown(); got != "" {
		t.Fatalf("empty quote -> %q", got)
	}
}

// TestBackspaceAtQuoteStartLeavesIt checks the other way out of a quote.
func TestBackspaceAtQuoteStartLeavesIt(t *testing.T) {
	ed := New(Options{Markdown: "> a\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(60, 25)
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyBackspace)
	if got := ed.Markdown(); got != "a" {
		t.Fatalf("markdown = %q", got)
	}
	if p, _, ok := ed.parentAndIndex(ed.focus); ok && p != nil {
		t.Fatalf("still inside %v", p.kind)
	}
}

// TestTabIndentsListItem checks Tab and Shift+Tab on list items: Tab nests the
// item under the one above, Shift+Tab takes it back out. Tab is a shortcut the
// editor claims (so the focus ring leaves it alone), which takes a frame with
// the item focused to register, as it does while the window keeps drawing.
func TestTabIndentsListItem(t *testing.T) {
	ed := New(Options{Markdown: "- a\n- b\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	b := ed.blocks[1]
	ed.focus = b
	b.rich.wantFocus = true
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := ed.Markdown(); got != "- a\n  - b" {
		t.Fatalf("after Tab = %q", got)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if got := ed.Markdown(); got != "- a\n- b" {
		t.Fatalf("after Shift+Tab = %q", got)
	}
}

// TestDoubleClickSelectsWord checks that a second press selects the word under
// the pointer, so typing replaces it.
func TestDoubleClickSelectsWord(t *testing.T) {
	ed := New(Options{Markdown: "hello world\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(40, 25)
	tt.ClickAt(40, 25)
	tt.Type("X")
	if got := ed.Markdown(); got != "X world" {
		t.Fatalf("double click -> %q", got)
	}
}

// TestTripleClickSelectsBlock checks that a third press selects the block.
func TestTripleClickSelectsBlock(t *testing.T) {
	ed := New(Options{Markdown: "hello world\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(40, 25)
	tt.ClickAt(40, 25)
	tt.ClickAt(40, 25)
	tt.Type("X")
	if got := ed.Markdown(); got != "X" {
		t.Fatalf("triple click -> %q", got)
	}
}

// TestTableTabMovesCells checks that Tab and Shift+Tab move between a table's
// cells, and that Tab at the last cell adds a row to type into. Tab is a
// claimed shortcut, so a few frames pass before it is registered (the window
// keeps drawing in the real app).
func TestTableTabMovesCells(t *testing.T) {
	ed := New(Options{Markdown: "| a | b |\n| --- | --- |\n| 1 | 2 |\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	tab := ed.blocks[0]
	if tab.kind != tableBlock {
		t.Fatalf("block = %s", kindName(tab.kind))
	}
	frames := func(n int) {
		for i := 0; i < n; i++ {
			tt.Frame()
		}
	}
	ed.tableFocus, ed.tableFocusRow, ed.tableFocusCol = tab, 0, 0
	ed.tableFocusRequested = true
	frames(3)

	tt.Key(0, ui.KeyTab)
	frames(1)
	if ed.tableFocusRow != 0 || ed.tableFocusCol != 1 {
		t.Fatalf("after Tab: cell %d,%d", ed.tableFocusRow, ed.tableFocusCol)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	frames(1)
	if ed.tableFocusRow != 0 || ed.tableFocusCol != 0 {
		t.Fatalf("after Shift+Tab: cell %d,%d", ed.tableFocusRow, ed.tableFocusCol)
	}

	// The last cell adds a row and continues in its first cell.
	before := len(tab.table.rows)
	ed.tableFocusRow, ed.tableFocusCol = before, len(tab.table.header)-1
	ed.tableFocusRequested = true
	frames(3)
	tt.Key(0, ui.KeyTab)
	frames(1)
	if got := len(tab.table.rows); got != before+1 {
		t.Fatalf("rows = %d, want %d", got, before+1)
	}
	if ed.tableFocusRow != before+1 || ed.tableFocusCol != 0 {
		t.Fatalf("new cell %d,%d", ed.tableFocusRow, ed.tableFocusCol)
	}
	if got := ed.Markdown(); !strings.Contains(got, "| 1 | 2 |\n|  |  |") {
		t.Fatalf("new row missing: %q", got)
	}
}

// TestDragAcrossBlocksSelectsBoth checks that a press in one paragraph and a
// drag over the next one selects across the two, and that typing replaces
// them, as a drag in any block editor does.
func TestDragAcrossBlocksSelectsBoth(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	r1 := ed.blockRects[ed.blocks[0]]
	r2 := ed.blockRects[ed.blocks[1]]
	if r1.H == 0 || r2.H == 0 {
		t.Fatalf("no block rects: %v %v", r1, r2)
	}
	tt.Press(r1.X+1, r1.Y+r1.H/2)
	tt.Move(r1.X+4, r1.Y+r1.H/2)
	tt.Move(r2.X+r2.W-4, r2.Y+r2.H/2)
	tt.Release(r2.X+r2.W-4, r2.Y+r2.H/2)
	if ed.cross == nil {
		t.Fatal("the drag made no cross-block selection")
	}
	if ed.cross.anchorBlock != 0 || ed.cross.caretBlock != 1 {
		t.Fatalf("selection %d..%d", ed.cross.anchorBlock, ed.cross.caretBlock)
	}
	tt.Type("X")
	if got := ed.Markdown(); got != "X" {
		t.Fatalf("after typing = %q", got)
	}
}

// testImageHost serves a picture for the image block's tests.
type testImageHost struct{}

func (testImageHost) LoadImage(ctx context.Context, ref string) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 40, 20)), nil
}

func (testImageHost) OpenLink(url string) error { return nil }

// TestImageResizeHandle checks that dragging a picture's corner grip makes it
// wider or narrower, and that Markdown keeps no width for it.
func TestImageResizeHandle(t *testing.T) {
	ed := New(Options{Markdown: "![图](a.png)\n", Host: testImageHost{}})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.Frame()
	img := ed.blocks[0]
	if img.kind != imageBlock {
		t.Fatalf("block = %s", kindName(img.kind))
	}
	img.imgW = 200
	tt.Frame()
	h, ok := ed.imgHandleRects[img]
	if !ok || h.W == 0 {
		t.Fatalf("no resize handle: %v", ed.imgHandleRects)
	}
	tt.Press(h.X+h.W/2, h.Y+h.H/2)
	tt.Move(h.X+h.W/2+40, h.Y+h.H/2)
	tt.Release(h.X+h.W/2+40, h.Y+h.H/2)
	if got := img.imgW; got != 240 {
		t.Fatalf("width after dragging 40 right = %v, want 240", got)
	}
	if md := ed.Markdown(); md != "![图](a.png)" {
		t.Fatalf("markdown changed: %q", md)
	}
}

// TestCodeShortcutFormatsSelection checks Ctrl+` around a selection, and over
// the editor's cross-block selection.
func TestCodeShortcutFormatsSelection(t *testing.T) {
	ed := New(Options{Markdown: "hello\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Key(0, ui.KeyHome)
	tt.Key(ui.Shift, ui.KeyEnd)
	tt.Key(ui.Cmd, ui.KeyBackquote)
	if got := ed.Markdown(); got != "`hello`" {
		t.Fatalf("markdown = %q", got)
	}
}

func TestCodeShortcutAcrossBlocks(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyBackquote)
	if got := ed.Markdown(); !strings.Contains(got, "`one`") || !strings.Contains(got, "`two`") {
		t.Fatalf("markdown = %q", got)
	}
}

// TestFenceKeepsCodeLiteral checks that the code a fence opens is stored as
// typed: no escaping of its markers and no inline folding.
func TestFenceKeepsCodeLiteral(t *testing.T) {
	ed := New(Options{Markdown: "\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Type("```go ")
	tt.Type("a*b **c**")
	if got := ed.Markdown(); got != "```go\na*b **c**\n```" {
		t.Fatalf("markdown = %q", got)
	}
	if b := ed.blocks[0]; len(b.rich.attrs) > 0 {
		for i, a := range b.rich.attrs {
			if a.bold || a.italic || a.code {
				t.Fatalf("rune %d in code got formatting", i)
			}
		}
	}
}
