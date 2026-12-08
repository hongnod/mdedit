package mdedit

import (
	"strings"
	"testing"
)

func TestInlineReferenceLinks(t *testing.T) {
	md := "[ref]: https://example.com\n\nSee [ref link][ref], [ref][], and [ref].\n"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d: %+v", len(ed.blocks), ed.blocks)
	}
	if !ed.blocks[0].hidden {
		t.Fatal("definition block should be hidden")
	}
	p := ed.blocks[1]
	if p.kind != paraBlock {
		t.Fatalf("kind = %v", p.kind)
	}
	var links int
	for _, a := range p.rich.attrs {
		if a.link == "https://example.com" {
			links++
		}
	}
	if links < len("ref link")+len("ref")+len("ref") {
		t.Fatalf("resolved link runes = %d in %q (%+v)", links, p.rich.String(), p.rich.attrs)
	}
	if got := p.rich.String(); !strings.Contains(got, "See ref link, ref, and ref.") {
		t.Fatalf("text = %q", got)
	}
	out := ed.Markdown()
	if !strings.Contains(out, "[ref]: https://example.com") {
		t.Fatalf("definition lost:\n%s", out)
	}
	if !strings.Contains(out, "[ref link](https://example.com)") {
		t.Fatalf("reference link not normalized:\n%s", out)
	}
}

func TestAutolink(t *testing.T) {
	ed := New(Options{Markdown: "see <https://example.com> and <mailto:a@b.c>"})
	if ed.blocks[0].kind != paraBlock {
		t.Fatalf("kind = %v", ed.blocks[0].kind)
	}
	var links []string
	for _, a := range ed.blocks[0].rich.attrs {
		if a.link != "" && (len(links) == 0 || links[len(links)-1] != a.link) {
			links = append(links, a.link)
		}
	}
	if len(links) != 2 || links[0] != "https://example.com" || links[1] != "mailto:a@b.c" {
		t.Fatalf("links = %v, text = %q", links, ed.blocks[0].rich.String())
	}
	if got := ed.blocks[0].rich.String(); !strings.Contains(got, "a@b.c") {
		t.Fatalf("mailto display = %q", got)
	}
}

func TestEntityDecoding(t *testing.T) {
	ed := New(Options{Markdown: "&copy; &amp; &lt; &gt; &quot;"})
	if got := ed.blocks[0].rich.String(); got != "© & < > \"" {
		t.Fatalf("text = %q", got)
	}
	if got := ed.Markdown(); !strings.Contains(got, "©") {
		t.Fatalf("round trip = %q", got)
	}
}

func TestFenceWithInlineCodeAtLineStart(t *testing.T) {
	md := "```inline ``x`` y```\n\nnext paragraph"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d: %+v", len(ed.blocks), ed.blocks)
	}
	if ed.blocks[0].kind != paraBlock {
		t.Fatalf("first kind = %v", ed.blocks[0].kind)
	}
	if got := ed.blocks[0].rich.String(); got != "inline ``x`` y" {
		t.Fatalf("text = %q", got)
	}
	// The code span must keep its code attribute.
	var code bool
	for _, a := range ed.blocks[0].rich.attrs {
		code = code || a.code
	}
	if !code {
		t.Fatal("code span not marked")
	}
}

func TestFenceRoundTripWithBackticksInside(t *testing.T) {
	md := "````markdown\n```\nnested\n```\n````"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 1 || ed.blocks[0].kind != codeBlock {
		t.Fatalf("blocks = %+v", ed.blocks)
	}
	out := ed.Markdown()
	if !strings.HasPrefix(out, "````markdown") || !strings.HasSuffix(out, "````") {
		t.Fatalf("fence = %q", out)
	}
	if !strings.Contains(out, "```\nnested\n```") {
		t.Fatalf("content = %q", out)
	}
}

func TestTripleEmphasis(t *testing.T) {
	rs, as := parseInline("***bold italic***", attr{})
	if string(rs) != "bold italic" {
		t.Fatalf("text = %q", string(rs))
	}
	for i := range as {
		if !as[i].bold || !as[i].italic {
			t.Fatalf("attr %d = %+v", i, as[i])
		}
	}
	got := markdownInline(rs, as)
	if got != "***bold italic***" {
		t.Fatalf("markdown = %q", got)
	}
}

func TestEscapedPipeInTable(t *testing.T) {
	tbl := parseTable("| A \\| B | C |\n| --- | --- |\n| 1 \\| 2 | 3 |")
	if len(tbl.header) != 2 || tbl.header[0] != "A | B" || tbl.header[1] != "C" {
		t.Fatalf("header = %q", tbl.header)
	}
	if len(tbl.rows) != 1 || tbl.rows[0][0] != "1 | 2" {
		t.Fatalf("rows = %q", tbl.rows)
	}
	if got := tbl.markdown(); !strings.Contains(got, `A \| B`) {
		t.Fatalf("markdown = %q", got)
	}
}

func TestLinkAndImageTitles(t *testing.T) {
	ed := New(Options{Markdown: `see [label](https://e "Title") and ![alt](https://e/i.png "Caption")`})
	if len(ed.blocks) != 1 || ed.blocks[0].kind != paraBlock {
		t.Fatalf("blocks = %+v", ed.blocks)
	}
	var linkTitle, imageTitle string
	for _, a := range ed.blocks[0].rich.attrs {
		if a.link != "" {
			linkTitle = a.title
		}
		if a.image != "" {
			imageTitle = a.title
		}
	}
	if linkTitle != "Title" || imageTitle != "Caption" {
		t.Fatalf("titles = %q, %q", linkTitle, imageTitle)
	}
	out := ed.Markdown()
	if !strings.Contains(out, `[label](https://e "Title")`) || !strings.Contains(out, `![alt](https://e/i.png "Caption")`) {
		t.Fatalf("markdown = %q", out)
	}
}

func TestSetextHeadings(t *testing.T) {
	ed := New(Options{Markdown: "First\n=====\n\nSecond\n---\n"})
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d: %+v", len(ed.blocks), ed.blocks)
	}
	if ed.blocks[0].kind != headingBlock || ed.blocks[0].level != 1 || ed.blocks[0].rich.String() != "First" {
		t.Fatalf("first = %+v", ed.blocks[0])
	}
	if ed.blocks[1].kind != headingBlock || ed.blocks[1].level != 2 {
		t.Fatalf("second = %+v", ed.blocks[1])
	}
}

func TestHTMLCommentHidden(t *testing.T) {
	ed := New(Options{Markdown: "<!-- hidden -->\n\ntext"})
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d", len(ed.blocks))
	}
	if !ed.blocks[0].hidden {
		t.Fatal("comment block not hidden")
	}
	if ed.blocks[1].kind != paraBlock {
		t.Fatalf("second = %v", ed.blocks[1].kind)
	}
	if got := ed.Markdown(); !strings.Contains(got, "<!-- hidden -->") {
		t.Fatalf("comment lost: %q", got)
	}
}
