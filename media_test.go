package mdedit

import (
	"strings"
	"testing"
)

func TestImageAndMathBlocks(t *testing.T) {
	md := "![diagram](attachments/x.png)\n\n$$\nE = mc^2\n$$\n"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(ed.blocks))
	}
	if ed.blocks[0].kind != imageBlock || ed.blocks[0].ref != "attachments/x.png" {
		t.Fatalf("image block = %+v", ed.blocks[0])
	}
	if ed.blocks[1].kind != mathBlock || ed.blocks[1].tex != "E = mc^2" {
		t.Fatalf("math block = %+v", ed.blocks[1])
	}
	out := ed.Markdown()
	for _, want := range []string{"![diagram](attachments/x.png)", "$$\nE = mc^2\n$$"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
