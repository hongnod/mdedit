package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRichRTFRoundTrip(t *testing.T) {
	rs, as := parseInline("**bold** <u>under</u> ~~gone~~ [x](https://e) 世界😀", attr{})
	tr := &richText{text: rs, attrs: as}
	rtf := richRTF(tr, 0, len(rs))
	if !strings.HasPrefix(rtf, `{\rtf1`) || !strings.Contains(rtf, "HYPERLINK") {
		t.Fatalf("rtf = %q", rtf)
	}
	md := rtfToMarkdown([]byte(rtf))
	for _, want := range []string{"**bold**", "<u>under</u>", "~~gone~~", "[x](https://e)", "世界"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in RTF round trip:\n%s\nrtf:\n%s", want, md, rtf)
		}
	}
	if !strings.Contains(md, "😀") {
		t.Fatalf("surrogate pair lost: %q", md)
	}
}

func TestRichClipboardHTML(t *testing.T) {
	tr := newRichText("ab", attr{bold: true, link: "https://x"}, ui.Font{Size: 16}, ui.Color{}, ui.Color{})
	got := richHTML(tr, 0, len(tr.text))
	if !strings.Contains(got, "<strong>") || !strings.Contains(got, `<a href="https://x">`) {
		t.Fatalf("html = %q", got)
	}
	tr = newRichText("u", attr{underline: true, strike: true}, ui.Font{Size: 16}, ui.Color{}, ui.Color{})
	got = richHTML(tr, 0, len(tr.text))
	if !strings.Contains(got, "<u>") || !strings.Contains(got, "<s>") {
		t.Fatalf("decorated html = %q", got)
	}
}

func TestSelectedHTMLAcrossBlocks(t *testing.T) {
	ed := New(Options{Markdown: "**a**\n\nb"})
	ed.focus = ed.blocks[0]
	ed.selectAll()
	text, html, ok := ed.selectedHTML()
	if !ok || text != "a\n\nb" {
		t.Fatalf("text=%q ok=%v", text, ok)
	}
	if !strings.Contains(html, "<strong>a</strong>") || !strings.Contains(html, "<p>b</p>") {
		t.Fatalf("html = %q", html)
	}
}
