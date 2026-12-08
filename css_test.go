package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseCSSColor(t *testing.T) {
	cases := []struct {
		in   string
		want ui.Color
		ok   bool
	}{
		{"red", ui.RGB(255, 0, 0), true},
		{"RebeccaPurple", ui.RGB(102, 51, 153), true},
		{"#0f0", ui.RGB(0, 255, 0), true},
		{"#ff0000", ui.RGB(255, 0, 0), true},
		{"#11223344", ui.RGBA(0x11, 0x22, 0x33, 68.0/255), true},
		{"rgb(1, 2, 3)", ui.RGB(1, 2, 3), true},
		{"rgba(255, 0, 0, 0.5)", ui.RGBA(255, 0, 0, 0.5), true},
		{"rgb(100%, 0%, 0%)", ui.RGB(255, 0, 0), true},
		{"rgb(255,0,0,0.25)", ui.RGBA(255, 0, 0, 0.25), true},
		{"notacolor", ui.Color{}, false},
		{"#12", ui.Color{}, false},
		{"rgb(1,2)", ui.Color{}, false},
	}
	for _, c := range cases {
		got, ok := parseCSSColor(c.in)
		if ok != c.ok || (ok && got.c != c.want) {
			t.Errorf("parseCSSColor(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if c, ok := parseCSSColor("currentColor"); !ok || !c.current {
		t.Errorf("currentColor = %+v, %v", c, ok)
	}
}

func TestParseCSSSize(t *testing.T) {
	cases := []struct {
		in     string
		parent float32
		want   float32
	}{
		{"16px", 10, 16},
		{"12pt", 10, 16},
		{"2em", 10, 20},
		{"1.5rem", 10, 24},
		{"150%", 10, 15},
		{"large", 10, 11.25},
		{"smaller", 20, 16.66},
	}
	for _, c := range cases {
		s, ok := parseCSSSize(c.in)
		if !ok {
			t.Errorf("parseCSSSize(%q) failed", c.in)
			continue
		}
		if got := s.resolve(c.parent, 16); absf(got-c.want) > 0.02 {
			t.Errorf("parseCSSSize(%q).resolve(%v) = %v, want %v", c.in, c.parent, got, c.want)
		}
	}
	for _, bad := range []string{"", "0px", "big", "-2px"} {
		if _, ok := parseCSSSize(bad); ok {
			t.Errorf("parseCSSSize(%q) should fail", bad)
		}
	}
}

func TestCSSSelectors(t *testing.T) {
	sheet := parseCSSSheet(`
		p { color: #111111 }
		.note { color: #222222 }
		div p.note { color: #333333 }
		#lead { color: #444444 }
		section > p { color: #555555 }
		p:hover { color: #666666 }
		p[data-x] { color: #777777 }
	`)
	if len(sheet.rules) != 5 {
		t.Fatalf("rules = %d, want 5 (pseudo and attribute selectors skipped)", len(sheet.rules))
	}
	if got, want := sheet.rules[2].spec, 12; got != want {
		t.Fatalf("specificity = %d, want %d", got, want)
	}
	doc := parseHTMLDoc(`<div><p id="lead" class="note">x</p></div>`)
	r := testHTMLRenderer(doc)
	r.sheet = sheet
	r.styleDoc(doc)
	st := doc.nodes[0].children[0].style
	if st.color != ui.RGB(0x44, 0x44, 0x44) {
		t.Fatalf("color = %+v, want #444444 (id wins)", st.color)
	}
}

func TestCSSCascadeAndInlineStyle(t *testing.T) {
	doc := parseHTMLDoc(`<style>
		body { color: #00ff00; font-size: 18px }
		p { font-weight: bold; color: #ff0000 }
		.note { color: #0000ff; background-color: #eeeeee; text-decoration: underline line-through }
		div p.note { font-style: italic; text-align: center }
		@media print { p { color: #000000 } }
		.hide { display: none }
	</style>
	<div><p class="note" style="font-size: 20px; color: #123456">hello</p><p class="hide">gone</p></div>`)
	r := testHTMLRenderer(doc)
	r.styleDoc(doc)
	p := doc.nodes[0].children[0]
	want := htmlStyle{
		color: ui.RGB(0x12, 0x34, 0x56), bg: ui.RGB(0xee, 0xee, 0xee), hasBg: true,
		size: 20, weight: 700, italic: true, underline: true, strike: true,
		align: ui.Center,
	}
	st := p.style
	if st.color != want.color || st.size != want.size || st.weight != want.weight ||
		st.italic != want.italic || st.underline != want.underline || st.strike != want.strike ||
		st.align != want.align || st.bg != want.bg || !st.hasBg {
		t.Fatalf("style = %+v, want %+v", st, want)
	}
	if !doc.nodes[0].children[1].style.hidden {
		t.Fatal("display:none not hidden")
	}
	// The body rule inherits into the div; the paragraph overrides it.
	if got := doc.nodes[0].style.color; got != ui.RGB(0x00, 0xff, 0x00) {
		t.Fatalf("div color = %+v", got)
	}
}

func TestCSSCurrentColorBackgroundAndTagDefaults(t *testing.T) {
	doc := parseHTMLDoc(`<p>a <a href="https://x">link</a> <code>x</code> <mark>m</mark> <sup>2</sup> <sub>i</sub></p>`)
	r := testHTMLRenderer(doc)
	r.styleDoc(doc)
	p := doc.nodes[0]
	var a, code, mark, sup, sub *htmlNode
	for _, c := range p.children {
		switch c.tag {
		case "a":
			a = c
		case "code":
			code = c
		case "mark":
			mark = c
		case "sup":
			sup = c
		case "sub":
			sub = c
		}
	}
	if a == nil || !a.style.underline || a.style.color != r.t.Accent {
		t.Fatalf("a style = %+v", a)
	}
	if code == nil || !code.style.code || !code.style.mono {
		t.Fatalf("code style = %+v", code)
	}
	if mark == nil || !mark.style.hasBg || mark.style.bg != markedBackground {
		t.Fatalf("mark style = %+v", mark)
	}
	if sup == nil || sup.style.shift <= 0 || sup.style.size >= p.style.size {
		t.Fatalf("sup style = %+v", sup)
	}
	if sub == nil || sub.style.shift >= 0 {
		t.Fatalf("sub style = %+v", sub)
	}

	doc = parseHTMLDoc(`<p style="color: #ff0000"><span style="background: currentColor">x</span></p>`)
	r = testHTMLRenderer(doc)
	r.styleDoc(doc)
	if got := doc.nodes[0].children[0].style.bg; got != ui.RGB(255, 0, 0) {
		t.Fatalf("currentColor background = %+v", got)
	}
}

func testHTMLRenderer(doc *htmlDoc) *htmlRenderer {
	theme := DefaultTheme()
	return &htmlRenderer{
		t: &ui.Theme{
			Text: ui.RGB(30, 30, 30), TextMuted: ui.RGB(120, 120, 120),
			Accent: ui.RGB(40, 90, 200), Surface: ui.RGB(240, 240, 240),
			Border: ui.RGB(200, 200, 200), Selection: ui.RGB(180, 200, 255),
		},
		theme: theme, sheet: doc.sheet, width: 600, base: theme.Body, rootSize: theme.Body.Size,
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
