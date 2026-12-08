package mdedit

import (
	"strings"
	"testing"
)

func TestInlineMathRoundTrip(t *testing.T) {
	md := "质能 $E=mc^2$ 公式\n"
	ed := New(Options{Markdown: md})
	out := ed.Markdown()
	if !strings.Contains(out, "$E=mc^2$") {
		t.Fatalf("inline math lost:\n%s", out)
	}
	rs, as := parseInline(md, attr{})
	if got := markdownInline(rs, as); !strings.Contains(got, "$E=mc^2$") {
		t.Fatalf("inline math not serialized: %q", got)
	}
}
