package mdedit

import (
	"strings"
	"testing"
)

const sampleRTF = `{\rtf1\ansi\deff0{\fonttbl{\f0 Helvetica;}}{\colortbl;\red0\green0\blue0;}
\pard Hello \b bold\b0  and \i italic\i0 , \ul under\ulnone\par
\pard Second paragraph with a {\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt link}}.\par
\pard{\pntext\f0 \'b7\tab}bullet one\par
\pard{\pntext\f0 1.\tab}numbered one\par}`

func TestPasteRTFFromClipboard(t *testing.T) {
	ed := New(Options{Markdown: "start"})
	ed.focus = ed.blocks[0]
	if !ed.pasteFrom("", sampleRTF, "") {
		t.Fatal("RTF paste not handled")
	}
	md := ed.Markdown()
	for _, want := range []string{"**bold**", "*italic*", "<u>under</u>", "[link](https://example.com)", "- bullet one", "1. numbered one"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in:\n%s", want, md)
		}
	}
	if strings.Contains(md, "fonttbl") || strings.Contains(md, "red0") {
		t.Fatalf("RTF metadata leaked:\n%s", md)
	}
}

func TestPasteHTMLBeatsRTF(t *testing.T) {
	ed := New(Options{Markdown: "start"})
	ed.focus = ed.blocks[0]
	if !ed.pasteFrom("<p><strong>from html</strong></p>", sampleRTF, "") {
		t.Fatal("paste not handled")
	}
	md := ed.Markdown()
	if !strings.Contains(md, "**from html**") {
		t.Fatalf("HTML not chosen:\n%s", md)
	}
	if strings.Contains(md, "**bold**") {
		t.Fatalf("RTF used after HTML:\n%s", md)
	}
}

func TestPasteRTFReplacesCrossSelection(t *testing.T) {
	ed := New(Options{Markdown: "alpha\n\nbeta"})
	ed.focus = ed.blocks[0]
	ed.selectAll()
	if !ed.pasteFrom("", `{\rtf1\ansi\b replaced\b0 }`, "") {
		t.Fatal("paste not handled")
	}
	if got := ed.Markdown(); !strings.Contains(got, "**replaced**") || strings.Contains(got, "alpha") {
		t.Fatalf("markdown = %q", got)
	}
}

func TestInlineUnderlineRoundTrip(t *testing.T) {
	ed := New(Options{Markdown: "a <u>underlined</u> b"})
	if _, as := parseInline("a <u>underlined</u> b", attr{}); len(as) == 0 {
		t.Fatal("no runs")
	}
	md := ed.Markdown()
	if !strings.Contains(md, "<u>underlined</u>") {
		t.Fatalf("underline lost: %q", md)
	}
}
