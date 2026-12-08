package mdedit

import (
	"strings"
	"testing"
)

func TestQuoteAndListsRoundTrip(t *testing.T) {
	md := "> one\n> two\n\n1. first\n2. second\n\n- [x] done\n- [ ] todo\n"
	out := New(Options{Markdown: md}).Markdown()
	for _, want := range []string{"> one", "> two", "1. first", "2. second", "- [x] done", "- [ ] todo"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "> one\n\n> two") {
		t.Fatalf("quote lines split:\n%s", out)
	}
}

func TestTableAlignmentPreserved(t *testing.T) {
	md := "| a | b |\n| --- | ---: |\n| 1 | 2 |\n"
	out := New(Options{Markdown: md}).Markdown()
	if !strings.Contains(out, "| --- | ---: |") {
		t.Fatalf("alignment lost:\n%s", out)
	}
}

func TestChangedOnlyOnEdits(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	ed.blocks[0].rich.anchor = 1
	ed.blocks[0].rich.caret = 3 // selection only
	if ed.Changed() {
		t.Fatal("selection marked the document dirty")
	}
	ed.blocks[0].rich.ReplaceText(nil, "X")
	if !ed.Changed() {
		t.Fatal("edit did not mark the document dirty")
	}
}
