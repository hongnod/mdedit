package mdedit

import (
	"strings"
	"testing"
)

func TestInlineFootnoteAndDefinition(t *testing.T) {
	md := "正文[^1]。\n\n[^1]: 注释内容\n"
	ed := New(Options{Markdown: md})
	if len(ed.roots) != 2 || ed.roots[1].kind != footnoteBlock {
		t.Fatalf("roots = %+v", ed.roots)
	}
	if len(ed.roots[1].children) != 1 || ed.roots[1].children[0].rich.String() != "注释内容" {
		t.Fatalf("footnote children = %+v", ed.roots[1].children)
	}
	out := ed.Markdown()
	for _, want := range []string{"正文[^1]。", "[^1]: 注释内容"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
