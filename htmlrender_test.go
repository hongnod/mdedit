package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHTMLCSSRunStyles(t *testing.T) {
	doc := parseHTMLDoc(`<p style="font-size: 18px">A <u>U</u> <mark>M</mark> <sup>2</sup> <sub>i</sub> <kbd>K</kbd> <del>D</del></p>`)
	r := testHTMLRenderer(doc)
	r.styleDoc(doc)
	p := doc.nodes[0]
	rt := r.inlineRT(p.children, p.style)
	runes := rt.text
	find := func(target string) attr {
		for i, ch := range runes {
			if string(ch) == target && i < len(rt.attrs) {
				return *rt.attrs[i]
			}
		}
		t.Fatalf("%q not in %q", target, string(runes))
		return attr{}
	}
	if a := find("U"); !a.underline {
		t.Errorf("u run = %+v", a)
	}
	if a := find("M"); a.bg != markedBackground {
		t.Errorf("mark run = %+v", a)
	}
	if a := find("2"); a.shift <= 0 || a.size >= 18 {
		t.Errorf("sup run = %+v", a)
	}
	if a := find("i"); a.shift >= 0 {
		t.Errorf("sub run = %+v", a)
	}
	if a := find("K"); !a.code || !a.mono {
		t.Errorf("kbd run = %+v", a)
	}
	if a := find("D"); !a.strike {
		t.Errorf("del run = %+v", a)
	}
	if a := find("A"); a.size != 18 {
		t.Errorf("inherited font-size = %v", a.size)
	}
}

func TestHTMLCSSTagWhitelistRenders(t *testing.T) {
	md := `<style>
		h1 { color: #ff0000 }
		.badge { background-color: #eeeeee; font-weight: bold }
	</style>
	<h1>Title</h1>
	<p>Hello <span class="badge" style="font-size: 20px">badge</span> <q>quote</q> <small>small</small></p>
	<details><summary>More</summary><p>Body</p></details>
	<figure><img src="missing.png" alt="Logo"><figcaption>A caption</figcaption></figure>`
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 1200)
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleHeading, "Title"); !ok || a.Level != 1 {
		t.Fatalf("heading = %+v, %v; all = %+v", a, ok, tt.AccessAll())
	}
	if _, ok := tt.AccessByRole(ui.RoleImage, "Logo"); !ok {
		t.Fatalf("image alt not exposed: %+v", tt.AccessAll())
	}
	h1 := ed.blocks[0].html.nodes[0]
	if h1.style.color != ui.RGB(255, 0, 0) {
		t.Fatalf("h1 color = %+v", h1.style.color)
	}
	badge := ed.blocks[0].html.nodes[1].children[1]
	if badge.tag != "span" || badge.style.weight != 700 || !badge.style.hasBg || badge.style.size != 20 {
		t.Fatalf("badge style = %+v", badge.style)
	}
	if !strings.Contains(ed.blocks[0].rich.String(), "Title") {
		t.Fatal("flattened text missing")
	}
}

func TestHTMLTableAccessibility(t *testing.T) {
	md := `<table><thead><tr><th>Name</th><th>Age</th></tr></thead><tbody><tr><td>Ada</td><td>36</td></tr></tbody></table>`
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()
	all := tt.AccessAll()
	var table, header, cell int
	var tableInfo ui.AccessInfo
	for _, a := range all {
		switch a.Role {
		case ui.RoleTable:
			table++
			tableInfo = a
		case ui.RoleColumnHeader:
			header++
		case ui.RoleCell:
			cell++
		}
	}
	if table != 1 || header < 2 || cell < 2 {
		t.Fatalf("roles: table=%d header=%d cell=%d all=%+v", table, header, cell, all)
	}
	if tableInfo.RowCount != 2 || tableInfo.ColumnCount != 2 {
		t.Fatalf("table counts = %+v", tableInfo)
	}
	if _, ok := tt.AccessByRole(ui.RoleColumnHeader, "Name"); !ok {
		t.Fatalf("column header name missing: %+v", all)
	}
	if _, ok := tt.AccessByRole(ui.RoleCell, "Ada"); !ok {
		t.Fatalf("cell name missing: %+v", all)
	}
}

func TestHTMLListAccessibility(t *testing.T) {
	ed := New(Options{Markdown: `<ol start="3"><li>Three</li><li>Four</li></ol>`})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	var items []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleListItem {
			items = append(items, a)
		}
	}
	if len(items) != 2 || items[0].PosInSet != 1 || items[0].SetSize != 2 {
		t.Fatalf("items = %+v", items)
	}
	if !tt.HasText("Three") || !tt.HasText("Four") {
		t.Fatalf("texts = %v", tt.Texts())
	}
}

func TestHTMLLinkSanitized(t *testing.T) {
	doc := parseHTMLDoc(`<p><a href="javascript:alert(1)">bad</a> <a href="https://example.com">good</a></p>`)
	r := testHTMLRenderer(doc)
	r.styleDoc(doc)
	rt := r.inlineRT(doc.nodes[0].children, doc.nodes[0].style)
	var bad, good bool
	for _, a := range rt.attrs {
		if strings.Contains(string(rt.text), "bad") && a.link == "javascript:alert(1)" {
			bad = true
		}
		if a.link == "https://example.com" {
			good = true
		}
	}
	if bad {
		t.Error("javascript: URL kept")
	}
	if !good {
		t.Error("https URL dropped")
	}
}

func TestHTMLPrePreservesWhitespace(t *testing.T) {
	doc := parseHTMLDoc(`<pre>line 1
  line 2 <b>bold</b></pre>`)
	if got := doc.nodes[0].textContent(); got != "line 1\n  line 2 bold" {
		t.Fatalf("pre text = %q", got)
	}
}

func TestHTMLDangerousTagsDropped(t *testing.T) {
	doc := parseHTMLDoc(`<p>safe</p><script>alert(1)</script><iframe src="https://x"></iframe><style>p{color:red}</style>`)
	var tags []string
	for _, n := range doc.nodes {
		tags = append(tags, n.tag)
	}
	if len(tags) != 1 || tags[0] != "p" {
		t.Fatalf("tags = %v", tags)
	}
	if strings.Contains(doc.plainText(), "alert") {
		t.Fatalf("script text leaked: %q", doc.plainText())
	}
}
