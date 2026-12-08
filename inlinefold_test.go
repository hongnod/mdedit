package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// typedAtStart types typed at the start of a document that holds body, and
// returns the editor and its first block.
func typedAtStart(t *testing.T, body, typed string) (*Editor, *block) {
	t.Helper()
	ed := New(Options{Markdown: body})
	if len(ed.blocks) == 0 {
		t.Fatalf("no blocks in %q", body)
	}
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Type(typed)
	return ed, ed.blocks[0]
}

// TestTypingFoldsInlineSpans checks that an inline span typed into a rendered
// block becomes formatting instead of literal markers, the way md-edit
// projects its Markdown as it is typed.
func TestTypingFoldsInlineSpans(t *testing.T) {
	for _, tc := range []struct {
		typed string
		want  string
		attr  func(attr) bool
	}{
		{"**粗**", "粗", func(a attr) bool { return a.bold && !a.italic }},
		{"*斜*", "斜", func(a attr) bool { return a.italic && !a.bold }},
		{"***both***", "both", func(a attr) bool { return a.bold && a.italic }},
		{"~~删~~", "删", func(a attr) bool { return a.strike }},
		{"`码`", "码", func(a attr) bool { return a.code }},
	} {
		ed, b := typedAtStart(t, "x\n", tc.typed)
		if got := b.rich.String(); got != tc.want+"x" {
			t.Errorf("%q -> text %q, want %q", tc.typed, got, tc.want+"x")
			continue
		}
		if !tc.attr(*b.rich.attrs[0]) {
			t.Errorf("%q -> attr %+v", tc.typed, b.rich.attrs[0])
		}
		if got, want := ed.Markdown(), tc.typed+"x"; got != want {
			t.Errorf("%q -> markdown %q, want %q", tc.typed, got, want)
		}
	}
}

// TestTypingKeepsUnfinishedSpansLiteral checks that markers stay literal until
// a span is complete: an opener alone is not formatting, and text typed after
// the closing marker is not its content.
func TestTypingKeepsUnfinishedSpansLiteral(t *testing.T) {
	_, b := typedAtStart(t, "x\n", "**粗")
	if got := b.rich.String(); got != "**粗x" {
		t.Fatalf("unfinished span -> %q", got)
	}
	if b.rich.attrs[0].bold {
		t.Fatal("an unfinished span was folded")
	}

	// A complete span, then more text: the text after it stays plain.
	_, b = typedAtStart(t, "x\n", "**粗**")
	if got := b.rich.String(); got != "粗x" {
		t.Fatalf("folded span -> %q", got)
	}
	if b.rich.attrs[1].bold {
		t.Fatalf("text after the span is bold: %+v", b.rich.attrs[1])
	}
}

// TestTypingSpacedMarkersStayLiteral checks the CommonMark rule that emphasis
// needs no space next to its markers, so prose keeps its asterisks.
func TestTypingSpacedMarkersStayLiteral(t *testing.T) {
	ed, b := typedAtStart(t, "x\n", "2 * 3 * 4")
	if got := b.rich.String(); got != "2 * 3 * 4x" {
		t.Fatalf("spaced markers -> %q", got)
	}
	for i, a := range b.rich.attrs {
		if a.italic {
			t.Fatalf("rune %d became italic", i)
		}
	}
	if got := ed.Markdown(); !strings.Contains(got, "2") || strings.Contains(got, "*3*") {
		t.Fatalf("markdown = %q", got)
	}
}

// TestTypingFoldsLink checks that "[label](url)" typed in a paragraph becomes
// the label, linked.
func TestTypingFoldsLink(t *testing.T) {
	ed, b := typedAtStart(t, "x\n", "[文档](https://x.dev)")
	if got := b.rich.String(); got != "文档x" {
		t.Fatalf("link -> text %q", got)
	}
	if b.rich.attrs[0].link != "https://x.dev" || b.rich.attrs[1].link != "https://x.dev" {
		t.Fatalf("link attrs = %+v", b.rich.attrs[:2])
	}
	if got, want := ed.Markdown(), "[文档](https://x.dev)x"; got != want {
		t.Fatalf("link -> markdown %q, want %q", got, want)
	}

	// An unclosed link stays as typed.
	_, b = typedAtStart(t, "x\n", "[文档](https://x")
	if got := b.rich.String(); got != "[文档](https://xx" {
		t.Fatalf("unclosed link -> %q", got)
	}
	if b.rich.attrs[0].link != "" {
		t.Fatal("an unclosed link became link text")
	}

	// A picture is not folded into a link.
	_, b = typedAtStart(t, "x\n", "![图](a.png)")
	if !strings.HasPrefix(b.rich.String(), "![图](a.png)") {
		t.Fatalf("image -> %q", b.rich.String())
	}
}

// TestTypingFoldsInlineMath checks that "$tex$" becomes the placeholder rune
// inline math is drawn from.
func TestTypingFoldsInlineMath(t *testing.T) {
	ed, b := typedAtStart(t, "x\n", "$x^2$")
	if got := b.rich.String(); got != "\uFFFCx" {
		t.Fatalf("math -> text %q", got)
	}
	if b.rich.attrs[0].math != "x^2" {
		t.Fatalf("math attr = %+v", b.rich.attrs[0])
	}
	if got, want := ed.Markdown(), "$x^2$x"; got != want {
		t.Fatalf("math -> markdown %q, want %q", got, want)
	}

	// Spaced dollars are prose, not a formula.
	_, b = typedAtStart(t, "x\n", "$ 5 $")
	if got := b.rich.String(); got != "$ 5 $x" {
		t.Fatalf("spaced dollars -> %q", got)
	}
	if b.rich.attrs[0].math != "" {
		t.Fatal("spaced dollars became math")
	}
}

// TestFoldLeavesCodeBlocksAlone checks that a code block keeps its markers:
// its text is plain, and nothing is folded there.
func TestFoldLeavesCodeBlocksAlone(t *testing.T) {
	ed := New(Options{Markdown: "```\nx\n```\n"})
	b := ed.blocks[0]
	if b.kind != codeBlock {
		t.Fatalf("block = %s", kindName(b.kind))
	}
	b.rich.text = []rune("**a**")
	b.rich.attrs = fillAttrs(len(b.rich.text))
	b.rich.caret, b.rich.anchor = 5, 5
	if b.rich.foldInline() {
		t.Fatal("folded markers inside a code block")
	}
}

// TestUndoRemovesFoldedSpan removes the text and its folding in one step: the
// markers were part of the edit that typed them.
func TestUndoRemovesFoldedSpan(t *testing.T) {
	ed := New(Options{Markdown: "x\n"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	tt.Type("**粗**")
	if got := ed.Markdown(); got != "**粗**x" {
		t.Fatalf("after typing = %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Markdown(); got != "x" {
		t.Fatalf("after undo = %q", got)
	}
}

// TestTypingFoldsUnderscores checks that _italic_ and __bold__ fold too, but
// only at word boundaries: a name like file_name_here keeps its underscores,
// and so does emphasis glued to a word, as Markdown has it.
func TestTypingFoldsUnderscores(t *testing.T) {
	ed, b := typedAtStart(t, "\n", "_斜_")
	if got := b.rich.String(); got != "斜" || !b.rich.attrs[0].italic {
		t.Fatalf("_斜_ -> %q %+v", got, b.rich.attrs[0])
	}
	if got := ed.Markdown(); got != "*斜*" {
		t.Fatalf("markdown = %q", got)
	}

	_, b = typedAtStart(t, "\n", "__粗__")
	if got := b.rich.String(); got != "粗" || !b.rich.attrs[0].bold {
		t.Fatalf("__粗__ -> %q %+v", got, b.rich.attrs[0])
	}

	_, b = typedAtStart(t, "\n", "file_name_here")
	if got := b.rich.String(); got != "file_name_here" {
		t.Fatalf("file_name_here -> %q", got)
	}
	for i, a := range b.rich.attrs {
		if a.italic || a.bold {
			t.Fatalf("rune %d in a name became emphasis", i)
		}
	}
}

// TestTypingBurstFolds checks that text arriving in one event — a paste, an
// input method's commit, a fast keyboard — folds every complete span, not only
// one ending at the caret.
func TestTypingBurstFolds(t *testing.T) {
	ed, b := typedAtStart(t, "\n", "前 **粗** 后 *斜*")
	if got := b.rich.String(); got != "前 粗 后 斜" {
		t.Fatalf("text = %q", got)
	}
	if !b.rich.attrs[2].bold || b.rich.attrs[3].bold {
		t.Fatalf("bold runs = %+v", b.rich.attrs)
	}
	if !b.rich.attrs[6].italic {
		t.Fatalf("italic runs = %+v", b.rich.attrs)
	}
	if got := ed.Markdown(); got != "前 **粗** 后 *斜*" {
		t.Fatalf("markdown = %q", got)
	}
	// What is typed next is plain text after the last span.
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(25, 25)
	if got := b.rich.caret; got != len(b.rich.text) {
		b.rich.caret, b.rich.anchor = len(b.rich.text), len(b.rich.text)
	}
	tt.Type("!")
	if got := ed.Markdown(); got != "前 **粗** 后 *斜*!" {
		t.Fatalf("after typing = %q", got)
	}
}

// TestFoldLeavesSpanAroundCaret checks that a span the caret is inside stays as
// it is, for the source view to edit.
func TestFoldLeavesSpanAroundCaret(t *testing.T) {
	ed := New(Options{Markdown: "x\n"})
	b := ed.blocks[0]
	b.rich.text = []rune("a **b** c")
	b.rich.attrs = fillAttrs(len(b.rich.text))
	b.rich.caret, b.rich.anchor = 4, 4 // inside the b
	if b.rich.foldInline() {
		t.Fatal("folded a span the caret is inside")
	}
	if got := string(b.rich.text); got != "a **b** c" {
		t.Fatalf("text = %q", got)
	}
	// Past the span it folds, keeping the caret where it was in the text.
	b.rich.caret, b.rich.anchor = 9, 9
	if !b.rich.foldInline() {
		t.Fatal("did not fold past the caret")
	}
	if got := b.rich.String(); got != "a b c" {
		t.Fatalf("text = %q", got)
	}
	if got := b.rich.caret; got != 5 {
		t.Fatalf("caret = %d, want 5", got)
	}
	_ = ed
}
