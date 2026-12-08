package mdedit

import (
	"strings"
	"testing"
)

func TestInlineImageRoundTrip(t *testing.T) {
	md := "before ![alt](testdata/sample.png) after\n"
	ed := New(Options{Markdown: md})
	out := ed.Markdown()
	if !strings.Contains(out, "![alt](testdata/sample.png)") {
		t.Fatalf("image lost:\n%s", out)
	}
	rs, as := parseInline(md, attr{})
	got := markdownInline(rs, as)
	if !strings.Contains(got, "![alt](testdata/sample.png)") {
		t.Fatalf("inline image not serialized: %q", got)
	}
}
