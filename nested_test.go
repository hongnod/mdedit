package mdedit

import (
	"strings"
	"testing"
)

func TestNestedListTree(t *testing.T) {
	md := "- a\n  - b\n    - c\n- d"
	ed := New(Options{Markdown: md})
	if len(ed.roots) != 2 {
		t.Fatalf("roots = %+v", ed.roots)
	}
	a := ed.roots[0]
	if len(a.children) != 1 || a.children[0].rich.String() != "b" {
		t.Fatalf("a children = %+v", a.children)
	}
	if len(a.children[0].children) != 1 || a.children[0].children[0].rich.String() != "c" {
		t.Fatalf("b children = %+v", a.children[0].children)
	}
	if len(ed.blocks) != 4 {
		t.Fatalf("leaves = %d", len(ed.blocks))
	}
	if got := ed.Markdown(); !strings.Contains(got, "- a\n  - b\n    - c\n- d") {
		t.Fatalf("markdown = %q", got)
	}
}

func TestNestedQuoteTree(t *testing.T) {
	md := "> outer\n>\n> > inner\n> >\n> > - one\n> > - two\n"
	ed := New(Options{Markdown: md})
	if len(ed.roots) != 1 || ed.roots[0].kind != quoteBlock {
		t.Fatalf("roots = %+v", ed.roots)
	}
	outer := ed.roots[0]
	if len(outer.children) != 2 {
		t.Fatalf("outer children = %+v", outer.children)
	}
	inner := outer.children[1]
	if inner.kind != quoteBlock || len(inner.children) != 3 ||
		inner.children[1].kind != bulletBlock || inner.children[2].kind != bulletBlock {
		t.Fatalf("inner = %+v, children = %+v", inner, inner.children)
	}
	// The flat leaf list drives editing; only leaves are in it.
	if len(ed.blocks) != 4 {
		t.Fatalf("flat leaves = %d: %+v", len(ed.blocks), ed.blocks)
	}
	if got := ed.Markdown(); !strings.Contains(got, "> > inner") {
		t.Fatalf("markdown = %q", got)
	}
}

func TestNestedCalloutTree(t *testing.T) {
	md := "> [!NOTE] Title\n> intro\n>\n> - one\n> - two\n>\n> ```go\n> x := 1\n> ```\n"
	ed := New(Options{Markdown: md})
	if len(ed.roots) != 1 || ed.roots[0].kind != calloutBlock {
		t.Fatalf("roots = %+v", ed.roots)
	}
	c := ed.roots[0]
	var kinds []blockKind
	for _, ch := range c.children {
		kinds = append(kinds, ch.kind)
	}
	want := []blockKind{paraBlock, bulletBlock, bulletBlock, codeBlock}
	if len(kinds) != len(want) {
		t.Fatalf("children = %v", kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("children = %v", kinds)
		}
	}
	out := ed.Markdown()
	if !strings.Contains(out, "> [!NOTE] Title") || !strings.Contains(out, "> ```go") {
		t.Fatalf("markdown = %q", out)
	}
}

func TestNestedFootnoteTree(t *testing.T) {
	md := "text[^1]\n\n[^1]: first\n\n    second paragraph\n\n    - item\n"
	ed := New(Options{Markdown: md})
	fn := ed.roots[len(ed.roots)-1]
	if fn.kind != footnoteBlock {
		t.Fatalf("roots = %+v", ed.roots)
	}
	var kinds []blockKind
	for _, ch := range fn.children {
		kinds = append(kinds, ch.kind)
	}
	if len(kinds) < 2 {
		t.Fatalf("footnote children = %v", kinds)
	}
	if !strings.Contains(ed.Markdown(), "        second paragraph") &&
		!strings.Contains(ed.Markdown(), "    second paragraph") {
		t.Fatalf("markdown = %q", ed.Markdown())
	}
}

func TestNestedEditingUsesLeaves(t *testing.T) {
	ed := New(Options{Markdown: "> one\n>\n> - two\n> - three"})
	if len(ed.blocks) != 3 {
		t.Fatalf("leaves = %d", len(ed.blocks))
	}
	ed.focus = ed.blocks[1]
	ed.blocks[1].rich.caret = 0
	ed.blocks[1].rich.anchor = 0
	ed.PasteMarkdown("inserted")
	if len(ed.blocks) != 4 {
		t.Fatalf("leaves after paste = %d", len(ed.blocks))
	}
	out := ed.Markdown()
	if !strings.Contains(out, "> inserted") {
		t.Fatalf("markdown = %q", out)
	}
}
