package mdedit

import (
	"strings"
	"testing"
)

func TestHTMLToMarkdown(t *testing.T) {
	got := htmlToMarkdown(`<p>Hello <strong>world</strong> and <a href="https://x">link</a>.</p>`)
	for _, want := range []string{"Hello", "**world**", "[link](https://x)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestHTMLToMarkdownUnderlineAndStrike(t *testing.T) {
	got := htmlToMarkdown(`<p><u>under</u> and <del>gone</del></p>`)
	if !strings.Contains(got, "<u>under</u>") || !strings.Contains(got, "~~gone~~") {
		t.Fatalf("markdown = %q", got)
	}
	ed := New(Options{Markdown: got})
	if ed.blocks[0].kind != paraBlock {
		t.Fatalf("kind = %v, markdown = %q", ed.blocks[0].kind, got)
	}
	if !ed.blocks[0].rich.attrs[0].underline {
		t.Fatalf("attrs = %+v", ed.blocks[0].rich.attrs)
	}
}

func TestPasteMarkdownInsertsBlocks(t *testing.T) {
	ed := New(Options{Markdown: "first"})
	ed.focus = ed.blocks[0]
	ed.PasteMarkdown("## pasted\n\nbody")
	if len(ed.blocks) != 3 {
		t.Fatalf("blocks = %d", len(ed.blocks))
	}
	if got := ed.Markdown(); !strings.Contains(got, "## pasted") {
		t.Fatalf("markdown = %q", got)
	}
}
