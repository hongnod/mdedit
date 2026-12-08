package mdedit

import (
	"strings"
	"testing"
)

func TestHTMLBlockquoteAndImage(t *testing.T) {
	md := `<blockquote>Quote</blockquote><img src="x.png" alt="x">`
	ed := New(Options{Markdown: md})
	got := ed.blocks[0].rich.String()
	if !strings.Contains(got, "Quote") || !strings.Contains(got, "x") {
		t.Fatalf("html text = %q", got)
	}
}
