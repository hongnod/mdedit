package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCodeHighlight(t *testing.T) {
	ed := New(Options{Markdown: "```go\nfunc main() {\n\treturn\n}\n```\n"})
	b := ed.blocks[0]
	found := false
	for _, a := range b.rich.attrs {
		if a.color != (ui.Color{}) {
			found = true
		}
	}
	if !found {
		t.Fatal("no highlighted runs")
	}
	if got := ed.Markdown(); got != "```go\nfunc main() {\n\treturn\n}\n```" {
		t.Fatalf("markdown = %q", got)
	}
}
