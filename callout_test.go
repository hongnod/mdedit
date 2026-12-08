package mdedit

import (
	"strings"
	"testing"
)

func TestCalloutBlock(t *testing.T) {
	md := "> [!WARNING] 注意\n> 第一行\n> 第二行 **粗体**\n"
	ed := New(Options{Markdown: md})
	if len(ed.roots) != 1 || ed.roots[0].kind != calloutBlock {
		t.Fatalf("roots = %+v", ed.roots)
	}
	if ed.roots[0].callout != "WARNING" || ed.roots[0].title != "注意" {
		t.Fatalf("callout = %+v", ed.roots[0])
	}
	if len(ed.roots[0].children) != 1 || !strings.Contains(ed.roots[0].children[0].rich.String(), "第一行") {
		t.Fatalf("children = %+v", ed.roots[0].children)
	}
	out := ed.Markdown()
	for _, want := range []string{"> [!WARNING] 注意", "> 第一行", "> 第二行 **粗体**"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
