package mdedit

import (
	"strings"
	"testing"
)

func TestHTMLBlockRendering(t *testing.T) {
	md := "<p>Hello <strong>world</strong> and <a href=\"https://x\">link</a>.</p>"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 1 || ed.blocks[0].kind != htmlBlock {
		t.Fatalf("blocks = %+v", ed.blocks)
	}
	if got := ed.blocks[0].rich.String(); got != "Hello world and link." {
		t.Fatalf("html text = %q", got)
	}
	if !strings.Contains(ed.Markdown(), "<strong>world</strong>") {
		t.Fatalf("html lost: %q", ed.Markdown())
	}
}
