package mdedit

import "testing"

// TestRtfToMarkdown covers the clipboard RTF subset the reader supports.
func TestRtfToMarkdown(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "bold italic underline strike",
			in:   `{\rtf1\ansi\b Bold\b0  and {\i italic} {\ul under} {\strike gone}\par}`,
			want: `**Bold** and *italic* <u>under</u> ~~gone~~`,
		},
		{
			name: "nested formatting restored by group",
			in:   `{\rtf1\b bold {\i both} back\par}`,
			want: `**bold *both* back**`,
		},
		{
			name: "italic span keeps bold word inside",
			in:   `{\rtf1\i italic {\b bold} more\i0\par}`,
			want: `*italic **bold** more*`,
		},
		{
			name: "underline span keeps bold word inside",
			in:   `{\rtf1\ul under {\b bold} still\ulnone\par}`,
			want: `<u>under **bold** still</u>`,
		},
		{
			name: "plain resets character formatting",
			in:   `{\rtf1\b bold \plain normal\par}`,
			want: `**bold** normal`,
		},
		{
			name: "whitespace-only formatting emits no empty pair",
			in:   `{\rtf1\b  \b0\i text\i0\par}`,
			want: `*text*`,
		},
		{
			name: "windows-1252 hex escapes",
			in:   `{\rtf1 caf\'e9 na\'efve \'93quoted\'94 \'80 5\par}`,
			want: `café naïve “quoted” € 5`,
		},
		{
			name: "unicode with fallback skipped",
			in:   `{\rtf1\uc1 Euro \u8364? done \u-10179?\u-8704?\par}`,
			want: `Euro € done 😀`,
		},
		{
			name: "unicode uc2 fallback",
			in:   `{\rtf1\uc2 \u8212?? dash\par}`,
			want: `— dash`,
		},
		{
			name: "escaped braces and backslashes",
			in:   `{\rtf1 a \{b\} \\ c\par}`,
			want: `a {b} \\ c`,
		},
		{
			name: "markdown characters escaped",
			in:   "{\\rtf1 a*b_c[d]~e`f\\par}",
			want: "a\\*b\\_c\\[d\\]\\~e\\`f",
		},
		{
			name: "non-breaking space and hyphen",
			in:   `{\rtf1 a\~b c\_d\par}`,
			want: "a\u00a0b c\u2011d",
		},
		{
			name: "bullets and numbered list with levels",
			in:   `{\rtf1\pard\ls1\ilvl0{\listtext\bullet }One\par\pard\ls1\ilvl0{\listtext\bullet }Two\par\pard\ls2\ilvl1{\listtext 1.\tab}Nested\par\pard\ls2\ilvl0{\listtext 2.\tab}Numbered\par}`,
			want: "- One\n\n- Two\n\n  1. Nested\n\n2. Numbered",
		},
		{
			name: "hyperlink field quoted",
			in:   `{\rtf1 Before {\field{\*\fldinst HYPERLINK "https://example.com/x"}{\fldrslt click}} after\par}`,
			want: `Before [click](https://example.com/x) after`,
		},
		{
			name: "hyperlink instruction wrapped in a group",
			in:   `{\rtf1{\field{\*\fldinst {HYPERLINK "https://example.com/y"}}{\fldrslt y}}\par}`,
			want: `[y](https://example.com/y)`,
		},
		{
			name: "hyperlink field unquoted",
			in:   `{\rtf1{\field{\*\fldinst HYPERLINK https://example.com/a}{\fldrslt a}}\par}`,
			want: `[a](https://example.com/a)`,
		},
		{
			name: "hyperlink internal bookmark",
			in:   `{\rtf1 See {\field{\*\fldinst HYPERLINK \l "bm1"}{\fldrslt here}}.\par}`,
			want: `See [here](#bm1).`,
		},
		{
			name: "paragraphs and hard line break",
			in:   `{\rtf1 First line\line second line\par Second paragraph\par}`,
			want: "First line\\\nsecond line\n\nSecond paragraph",
		},
		{
			name: "source newlines are soft spaces",
			in:   "{\\rtf1 alpha\nbeta\\par}",
			want: "alpha beta",
		},
		{
			name: "table cells and rows",
			in:   `{\rtf1\trowd\cellx1000\cellx2000{\pard\intbl A\cell}{\pard\intbl B\cell}\row{\pard\intbl C\cell}{\pard\intbl D\cell}\row\pard\par}`,
			want: "A | B |\\\nC | D |",
		},
		{
			name: "wordpad shaped document",
			in: "{\\rtf1\\ansi\\ansicpg1252\\deff0\\nouicompat{\\fonttbl{\\f0\\fnil\\fcharset0 Calibri;}}\n" +
				"{\\colortbl ;\\red0\\green0\\blue0;}\n" +
				"{\\*\\generator Riched20 10.0.19041;}\\viewkind4\\uc1 \n" +
				"\\pard\\sa200\\sl276\\slmult1\\f0\\fs22\\lang9 Hello \\b world\\b0!\\par\n" +
				"{\\pard\\ls1\\ilvl0\\f0\\fs22{\\listtext\\f0\\'b7\\tab}Item\\par}\n}",
			want: "Hello **world**!\n\n- Item",
		},
		{
			name: "skip destinations",
			in:   `{\rtf1{\fonttbl{\f0\fnil Arial;}}{\colortbl;\red0\green0\blue0;}{\stylesheet{\s0 Normal;}}{\pict\wmetafile8 0102030405}Visible\par}`,
			want: "Visible",
		},
		{
			name: "star destination does not leak",
			in:   `{\rtf1{\*\unknownsecret hidden}public\par}`,
			want: "public",
		},
		{
			name: "truncated group keeps text",
			in:   `{\rtf1\b bold`,
			want: `**bold**`,
		},
		{
			name: "truncated hex escape",
			in:   "{\\rtf1 \\'",
			want: "",
		},
		{
			name: "empty document",
			in:   `{\rtf1\ansi\deff0}`,
			want: "",
		},
		{
			name: "empty input",
			in:   "",
			want: "",
		},
		{
			name: "unbalanced braces",
			in:   `}}}{{\rtf1 text}}`,
			want: "text",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rtfToMarkdown([]byte(tc.in)); got != tc.want {
				t.Errorf("rtfToMarkdown(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestRtfPlainText checks the plain-text rendering, which drops formatting but
// keeps paragraph, line and table structure.
func TestRtfPlainText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "paragraphs and lines",
			in:   `{\rtf1\b Bold\b0\par Second\line line\par}`,
			want: "Bold\nSecond\nline",
		},
		{
			name: "link result text only",
			in:   `{\rtf1 {\field{\*\fldinst HYPERLINK "https://x"}{\fldrslt link}}\par}`,
			want: "link",
		},
		{
			name: "table cells",
			in:   `{\rtf1 A\cell B\cell\row C\cell D\cell\row\par}`,
			want: "A\tB\nC\tD",
		},
		{
			name: "skipped destinations",
			in:   `{\rtf1{\fonttbl{\f0 Arial;}}plain\par}`,
			want: "plain",
		},
		{
			name: "empty",
			in:   "",
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rtfPlainText([]byte(tc.in)); got != tc.want {
				t.Errorf("rtfPlainText(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestRtfMalformedDoesNotPanic feeds truncated and otherwise broken input to
// both entry points.
func TestRtfMalformedDoesNotPanic(t *testing.T) {
	inputs := []string{
		"{\\rtf1",
		"}",
		"{\\rtf1\\u",
		"{\\rtf1\\uc",
		"{\\rtf1\\'zz}",
		"{\\rtf1\\'",
		"{\\rtf1{\\*}}",
		"{\\rtf1\\u-1",
		"{\\rtf1\\u99999999}",
		"{\\rtf1\\u-10179?\\u-1?",
		"{\\rtf1\\ls1\\ilvl999999999{\\listtext\\bullet }deep\\par}",
		"{\\rtf1\\b\\i\\ul\\strike",
		"{\\rtf1{\\fonttbl{\\f0 Arial;}}text",
		"\x00\x01\x02",
		"not rtf at all",
	}
	for _, in := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panic on %q: %v", in, r)
				}
			}()
			_ = rtfToMarkdown([]byte(in))
			_ = rtfPlainText([]byte(in))
		}()
	}
}
