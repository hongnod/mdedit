package mdedit

import (
	"strings"
	"testing"
)

func TestSourceOffsetSkipsInlineMarkers(t *testing.T) {
	md := "a **bold** and [link](https://example.com)"
	ed := New(Options{Markdown: md})
	b := ed.blocks[0]
	// Visible text is "a bold and link".
	for caret, want := range map[int]int{
		0:  0,
		2:  strings.Index(md, "bold"),
		6:  strings.Index(md, "** and") + 2,
		10: strings.Index(md, " and") + 4,
		11: strings.Index(md, "link"),
	} {
		b.rich.caret = caret
		ed.focus = b
		if got := ed.SourceOffset(); got != want {
			t.Errorf("caret %d: source offset = %d, want %d", caret, got, want)
		}
	}
}

func TestSourceOffsetInsideNestedQuote(t *testing.T) {
	md := "> hello **world**"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 1 {
		t.Fatalf("leaves = %+v", ed.blocks)
	}
	b := ed.blocks[0]
	ed.focus = b
	b.rich.caret = 0
	if got := ed.SourceOffset(); got != 2 {
		t.Fatalf("caret 0 offset = %d, want 2", got)
	}
	b.rich.caret = len(b.rich.text)
	if got, want := ed.SourceOffset(), strings.Index(md, "**")+2+len("world"); got != want {
		t.Fatalf("caret end offset = %d, want %d", got, want)
	}
	if got, caret, ok := ed.BlockAtSource(strings.Index(md, "world")); !ok || got != b || caret != 6 {
		t.Fatalf("block at world = %v caret %d ok %v", got, caret, ok)
	}
}

func TestSourceOffsetCodeAndMath(t *testing.T) {
	ed := New(Options{Markdown: "```go\na := 1\n```\n\n$$\nx^2\n$$"})
	code := ed.blocks[0]
	ed.focus = code
	code.rich.caret = 2
	if got, want := ed.SourceOffset(), strings.Index(ed.Markdown(), "a := 1")+2; got != want {
		t.Fatalf("code offset = %d, want %d", got, want)
	}
	math := ed.blocks[1]
	ed.focus = math
	math.rich.caret = 1
	if got, want := ed.SourceOffset(), strings.Index(ed.Markdown(), "x^2")+1; got != want {
		t.Fatalf("math offset = %d, want %d", got, want)
	}
}
