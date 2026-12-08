package mdedit

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strconv"
	"strings"
	"testing"

	nethtml "golang.org/x/net/html"
)

// ---- helpers ----

func exportParseDoc(t *testing.T, s string) *nethtml.Node {
	t.Helper()
	doc, err := nethtml.Parse(strings.NewReader(s))
	if err != nil {
		t.Fatalf("net/html.Parse: %v\n%s", err, s)
	}
	if doc == nil {
		t.Fatalf("net/html.Parse returned nil\n%s", s)
	}
	return doc
}

func exportWalk(n *nethtml.Node, fn func(*nethtml.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		exportWalk(c, fn)
	}
}

func exportNodes(n *nethtml.Node, tag string) []*nethtml.Node {
	var out []*nethtml.Node
	exportWalk(n, func(x *nethtml.Node) {
		if x.Type == nethtml.ElementNode && x.Data == tag {
			out = append(out, x)
		}
	})
	return out
}

func exportFirstNode(n *nethtml.Node, tag string) *nethtml.Node {
	nodes := exportNodes(n, tag)
	if len(nodes) == 0 {
		return nil
	}
	return nodes[0]
}

func exportAttrGet(n *nethtml.Node, key string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val, true
		}
	}
	return "", false
}

func exportTextOf(n *nethtml.Node) string {
	var b strings.Builder
	exportWalk(n, func(x *nethtml.Node) {
		if x.Type == nethtml.TextNode {
			b.WriteString(x.Data)
		}
	})
	return b.String()
}

func exportFragment(t *testing.T, md string) string {
	t.Helper()
	ed := New(Options{Markdown: md})
	frag := ed.ExportHTMLFragment()
	// A fragment must parse on its own the way a browser would: wrap it in
	// a body so go's parser has a context.
	exportParseDoc(t, "<!doctype html><html><head><title>mdedit</title></head><body>"+frag+"</body></html>")
	return frag
}

func exportWant(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("export missing %q\n--- output ---\n%s", want, got)
		}
	}
}

func exportNotWant(t *testing.T, got string, bads ...string) {
	t.Helper()
	low := strings.ToLower(got)
	for _, bad := range bads {
		if strings.Contains(low, strings.ToLower(bad)) {
			t.Errorf("export contains %q\n--- output ---\n%s", bad, got)
		}
	}
}

// ---- block coverage ----

func TestExportHeadings(t *testing.T) {
	frag := exportFragment(t, "# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six")
	for i, want := range []string{"<h1>One</h1>", "<h2>Two</h2>", "<h3>Three</h3>", "<h4>Four</h4>", "<h5>Five</h5>", "<h6>Six</h6>"} {
		if !strings.Contains(frag, want) {
			t.Fatalf("heading %d: missing %q in %s", i+1, want, frag)
		}
	}
	doc := exportParseDoc(t, frag)
	for i := 1; i <= 6; i++ {
		if got := len(exportNodes(doc, "h"+itoa(i))); got != 1 {
			t.Errorf("h%d count = %d", i, got)
		}
	}
}

func TestExportLists(t *testing.T) {
	md := strings.Join([]string{
		"- alpha",
		"  - nested",
		"- beta",
		"",
		"3. three",
		"4. four",
		"",
		"- [x] done",
		"- [ ] todo",
	}, "\n")
	frag := exportFragment(t, md)
	exportWant(t, frag,
		"<ul><li>alpha<ul><li>nested</li></ul></li><li>beta</li></ul>",
		`<ol start="3"><li>three</li><li>four</li></ol>`,
		`<li class="task"><input type="checkbox" disabled checked> done</li>`,
		`<li class="task"><input type="checkbox" disabled> todo</li>`,
	)
	doc := exportParseDoc(t, frag)
	lis := exportNodes(doc, "li")
	if len(lis) != 7 {
		t.Fatalf("li count = %d, want 7", len(lis))
	}
	for _, li := range lis {
		if li.Parent == nil || (li.Parent.Data != "ul" && li.Parent.Data != "ol") {
			t.Fatalf("<li> parent = %+v", li.Parent)
		}
	}
	// The nested item must really be nested in the first item, not a sibling.
	nested := exportNodes(doc, "ul")
	if len(nested) < 3 {
		t.Fatalf("ul count = %d", len(nested))
	}
	if parent := nested[1].Parent; parent == nil || parent.Data != "li" {
		t.Fatalf("nested <ul> parent = %+v, want li", parent)
	}
}

func TestExportCodeEscapesHTML(t *testing.T) {
	md := "~~~go\nif a < b && c > d {\n\tprintln(\"</script>\")\n}\n~~~"
	frag := exportFragment(t, md)
	exportWant(t, frag, `class="language-go"`, "&lt;/script&gt;", "&amp;&amp;", "&lt; b", "c &gt; d")
	exportNotWant(t, frag, "</script>")
	doc := exportParseDoc(t, frag)
	code := exportFirstNode(doc, "code")
	if code == nil {
		t.Fatal("no <code>")
	}
	if got, _ := exportAttrGet(code, "class"); got != "language-go" {
		t.Fatalf("code class = %q", got)
	}
	if got, want := exportTextOf(code), "if a < b && c > d {\n\tprintln(\"</script>\")\n}"; got != want {
		t.Fatalf("code text = %q, want %q", got, want)
	}
}

func TestExportTableAlignment(t *testing.T) {
	md := strings.Join([]string{
		"| Name | Center | Right |",
		"| :--- | :----: | ----: |",
		"| **a** | *b* | `c` |",
		"| [x](https://e.test) | plain | 2 |",
	}, "\n")
	frag := exportFragment(t, md)
	exportWant(t, frag,
		`<table>`, "<thead>", "<tbody>", "</table>",
		`<th align="left" style="text-align:left">Name</th>`,
		`<th align="center" style="text-align:center">Center</th>`,
		`<th align="right" style="text-align:right">Right</th>`,
		"<strong>a</strong>", "<em>b</em>", "<code>c</code>",
		`<a href="https://e.test">x</a>`,
	)
	doc := exportParseDoc(t, frag)
	if got := len(exportNodes(doc, "tr")); got != 3 {
		t.Fatalf("tr count = %d, want 3", got)
	}
	if got := len(exportNodes(doc, "th")); got != 3 {
		t.Fatalf("th count = %d, want 3", got)
	}
	if got := len(exportNodes(doc, "td")); got != 6 {
		t.Fatalf("td count = %d, want 6", got)
	}
}

func TestExportLinksAndImages(t *testing.T) {
	md := strings.Join([]string{
		`A [good](https://example.test "Title") and [bad](javascript:alert(1)) link,`,
		`plus [frag](#section) and [rel](./doc.html) and [data](data:text/html,x).`,
		"",
		"![shot](https://example.test/pic.png)",
		"",
		"![bad alt](javascript:alert(2))",
		"",
		`Inline ![pic](https://img.test/a.png "Pic") image.`,
	}, "\n")
	frag := exportFragment(t, md)
	exportWant(t, frag,
		`<a href="https://example.test" title="Title">good</a>`,
		`<a href="#section">frag</a>`,
		`<a href="./doc.html">rel</a>`,
		`<img src="https://example.test/pic.png" alt="shot">`,
		`<img src="https://img.test/a.png" alt="pic" title="Pic">`,
		"bad alt",
	)
	exportNotWant(t, frag, "javascript:", "data:text")
	doc := exportParseDoc(t, frag)
	for _, img := range exportNodes(doc, "img") {
		if src, ok := exportAttrGet(img, "src"); !ok || src == "" {
			t.Fatalf("img without src: %+v", img.Attr)
		}
		if _, ok := exportAttrGet(img, "alt"); !ok {
			t.Fatalf("img without alt: %+v", img.Attr)
		}
	}
}

func TestExportInlineFormatting(t *testing.T) {
	md := "Text **bold** *italic* ~~strike~~ <u>under</u> `code` $x^2$ [^1]."
	ed := New(Options{Markdown: md})
	// Add the definition so the reference renders in the document too.
	frag := ed.ExportHTMLFragment()
	exportWant(t, frag,
		"<strong>bold</strong>",
		"<em>italic</em>",
		"<del>strike</del>",
		"<u>under</u>",
		"<code>code</code>",
		`<img class="math-inline" src="data:image/png;base64,`,
		`alt="x²"`,
		`<sup><a href="#fn-1">1</a></sup>`,
	)
	exportNotWant(t, frag, "**", "~~")
	doc := exportParseDoc(t, frag)
	sup := exportFirstNode(doc, "sup")
	if sup == nil {
		t.Fatal("no <sup> for footnote reference")
	}
	a := exportFirstNode(sup, "a")
	if a == nil {
		t.Fatal("no <a> inside <sup>")
	}
	if got, _ := exportAttrGet(a, "href"); got != "#fn-1" {
		t.Fatalf("footnote href = %q", got)
	}
}

func TestExportInlineLinkNestingAndBreaks(t *testing.T) {
	md := "A [**bold** link](https://e.test \"T\") here.\nSoft line break."
	frag := exportFragment(t, md)
	exportWant(t, frag,
		`<a href="https://e.test" title="T"><strong>bold</strong> link</a>`,
		"here.<br>Soft line break.",
	)
	doc := exportParseDoc(t, frag)
	a := exportFirstNode(doc, "a")
	if a == nil {
		t.Fatal("no <a>")
	}
	if strong := exportFirstNode(a, "strong"); strong == nil {
		t.Fatalf("link lost nested emphasis: %s", frag)
	}
}

func TestExportQuoteAndCallout(t *testing.T) {
	md := strings.Join([]string{
		"> A plain quote.",
		"",
		"> [!WARNING] Careful",
		"> Body of the warning.",
		"",
		"> [!note]",
		"> Untitled note body.",
	}, "\n")
	frag := exportFragment(t, md)
	exportWant(t, frag,
		"<blockquote>", "<p>A plain quote.</p>",
		`<blockquote class="warning">`,
		`<p class="callout-title">Careful</p>`,
		"Body of the warning.",
		`<blockquote class="note">`,
		`<p class="callout-title">Note</p>`,
		"Untitled note body.",
	)
	doc := exportParseDoc(t, frag)
	if got := len(exportNodes(doc, "blockquote")); got != 3 {
		t.Fatalf("blockquote count = %d, want 3", got)
	}
}

func TestExportMathAndMermaid(t *testing.T) {
	md := strings.Join([]string{
		"$$",
		"E = mc^2",
		"$$",
		"",
		"~~~mermaid",
		"graph TD",
		"  A --> B",
		"~~~",
	}, "\n")
	frag := exportFragment(t, md)
	// Mermaid is drawn into the page as SVG: the exported document has no
	// scripts, so its source text would be all a reader saw.
	exportWant(t, frag,
		`<figure class="math"><img src="data:image/png;base64,`,
		`<figure class="mermaid">`,
		"<svg",
	)
	exportNotWant(t, frag, `<pre class="mermaid">`, "A --> B")
}

func TestExportFootnote(t *testing.T) {
	frag := exportFragment(t, "Text with a note [^a].\n\n[^a]: The footnote body.")
	exportWant(t, frag,
		`<sup><a href="#fn-a">a</a></sup>`,
		`<section class="footnote" id="fn-a">`,
		"The footnote body.",
	)
}

func TestExportHTMLBlockSanitized(t *testing.T) {
	md := strings.Join([]string{
		`<div onclick="evil()">`,
		"<script>alert(1)</script>",
		"<b>ok</b>",
		`<a href="javascript:evil()">link</a>`,
		"</div>",
	}, "\n")
	frag := exportFragment(t, md)
	exportWant(t, frag, "<b>ok</b>", "link")
	exportNotWant(t, frag, "<script", "onclick", "javascript:", "alert(1)")
	if !strings.Contains(frag, "<div>") {
		t.Fatalf("safe HTML block markup lost: %s", frag)
	}
}

func TestExportRawFallback(t *testing.T) {
	frag := exportFragment(t, `\(x^2\)`)
	exportWant(t, frag, `<pre class="raw">\(x^2\)</pre>`)
	// A raw source block that is not HTML must never be emitted as markup.
	exportNotWant(t, frag, "<script")
}

func TestExportRawHTMLSafetyHelper(t *testing.T) {
	if out, ok := exportSanitizeHTML("<div>ok</div>", true); !ok || !strings.Contains(out, "ok") {
		t.Fatalf("safe raw html: ok=%v out=%q", ok, out)
	}
	if _, ok := exportSanitizeHTML("<script>alert(1)</script>", true); ok {
		t.Fatal("unsafe raw html accepted")
	}
	if _, ok := exportSanitizeHTML("[ref]: https://example.com", true); ok {
		t.Fatal("non-HTML raw source accepted as HTML")
	}
}

func TestExportHorizontalRule(t *testing.T) {
	frag := exportFragment(t, "before\n\n---\n\nafter")
	exportWant(t, frag, "<p>before</p>", "<hr>", "<p>after</p>")
}

func TestExportEscapesText(t *testing.T) {
	frag := exportFragment(t, `a < b & c > d "quoted"`)
	exportWant(t, frag, "a &lt; b &amp; c &gt; d", "&#34;quoted&#34;")
}

// ---- document shape ----

func TestExportStandaloneDocument(t *testing.T) {
	ed := New(Options{Markdown: "# Hello\n\nWorld."})
	out := ed.ExportHTML()
	if !strings.HasPrefix(out, "<!doctype html>") {
		t.Fatalf("missing doctype: %q", out[:min(40, len(out))])
	}
	exportWant(t, out,
		`<meta charset="utf-8">`,
		"<title>mdedit</title>",
		"<style>",
		"max-width: 860px",
		"border-collapse: collapse",
		"<main class=\"mdedit-export\">",
		"</html>",
	)
	doc := exportParseDoc(t, out)
	if title := exportFirstNode(doc, "title"); title == nil || exportTextOf(title) != "mdedit" {
		t.Fatalf("title = %+v", title)
	}
	if head := exportFirstNode(doc, "head"); head == nil || exportNodes(head, "style") == nil {
		t.Fatal("no <style> in <head>")
	}
	if body := exportFirstNode(doc, "body"); body == nil {
		t.Fatal("no <body>")
	}
	// Every element in the parsed document must be closed, which go's parser
	// expresses by giving the tree a shape: no element may be its own
	// ancestor, and every element has a parent except <html>.
	exportWalk(doc, func(n *nethtml.Node) {
		if n.Type != nethtml.ElementNode {
			return
		}
		if n.Data == "html" {
			return
		}
		if n.Parent == nil {
			t.Fatalf("orphan <%s>", n.Data)
		}
		for p := n.Parent; p != nil; p = p.Parent {
			if p == n {
				t.Fatalf("<%s> is its own ancestor", n.Data)
			}
		}
	})
}

func TestExportComprehensiveDocument(t *testing.T) {
	md := strings.Join([]string{
		"# Title",
		"",
		"Intro **bold** and *italic* with `code`, a [link](https://example.com \"Site\") and $x^2$.",
		"",
		"> Quote line",
		"",
		"> [!TIP] Tip title",
		"> Callout body",
		"",
		"- bullet",
		"  - nested",
		"- next",
		"",
		"3. three",
		"4. four",
		"",
		"- [x] done",
		"- [ ] todo",
		"",
		"~~~go",
		`fmt.Println("</script>")`,
		"~~~",
		"",
		"| Name | Score |",
		"| :--- | ----: |",
		"| A | 1 |",
		"",
		"---",
		"",
		"![shot](https://example.com/shot.png)",
		"",
		"$$",
		"E = mc^2",
		"$$",
		"",
		"~~~mermaid",
		"graph TD",
		"  A --> B",
		"~~~",
		"",
		"[^1]: The footnote.",
		"",
		"<div><script>alert(1)</script><b>kept</b></div>",
		"",
		"Trailing paragraph.",
	}, "\n")

	ed := New(Options{Markdown: md})
	out := ed.ExportHTML()
	exportParseDoc(t, out)
	exportWant(t, out,
		"<h1>Title</h1>",
		"<strong>bold</strong>",
		"<em>italic</em>",
		"<code>code</code>",
		`<a href="https://example.com" title="Site">link</a>`,
		`<img class="math-inline" src="data:image/png;base64,`,
		`alt="x²"`,
		"<blockquote>",
		"<p>Quote line</p>",
		`<blockquote class="tip">`,
		`<p class="callout-title">Tip title</p>`,
		"Callout body",
		"<ul><li>bullet<ul><li>nested</li></ul></li><li>next</li></ul>",
		`<ol start="3"><li>three</li><li>four</li></ol>`,
		`<input type="checkbox" disabled checked> done`,
		`<pre><code class="language-go">`,
		"&lt;/script&gt;",
		`<th align="left" style="text-align:left">Name</th>`,
		`<th align="right" style="text-align:right">Score</th>`,
		"<hr>",
		`<img src="https://example.com/shot.png" alt="shot">`,
		`<figure class="math"><img src="data:image/png;base64,`,
		`<figure class="mermaid">`,
		"<svg",
		`<section class="footnote" id="fn-1">`,
		"The footnote.",
		"<b>kept</b>",
		"Trailing paragraph.",
	)
	exportNotWant(t, out, "<script", "javascript:", "alert(1)", `<pre class="mermaid">`)
}

func TestExportEmptyDocument(t *testing.T) {
	ed := New(Options{})
	if frag := ed.ExportHTMLFragment(); frag != "" {
		t.Fatalf("empty fragment = %q", frag)
	}
	out := ed.ExportHTML()
	exportWant(t, out, "<!doctype html>", "<title>mdedit</title>", "</html>")
	doc := exportParseDoc(t, out)
	if body := exportFirstNode(doc, "body"); body == nil || strings.TrimSpace(exportTextOf(body)) != "" {
		t.Fatalf("empty document body = %q", exportTextOf(body))
	}
	// An editor whose Markdown is only blank blocks is still valid.
	blank := New(Options{Markdown: "\n\n   \n"})
	exportParseDoc(t, blank.ExportHTML())
}

func TestExportNilAndWeirdEditorsDoNotPanic(t *testing.T) {
	var nilEditor *Editor
	if got := nilEditor.ExportHTMLFragment(); got != "" {
		t.Fatalf("nil editor fragment = %q", got)
	}
	if got := nilEditor.ExportHTML(); !strings.Contains(got, "</html>") {
		t.Fatalf("nil editor document = %q", got)
	}
	// A block whose rich text and table are nil must be skipped, not panic.
	ed := New(Options{Markdown: "x"})
	ed.blocks = []*block{{kind: tableBlock}, {kind: imageBlock}, {kind: codeBlock}, {kind: paraBlock}}
	exportParseDoc(t, ed.ExportHTML())
	// The per-block renderer contains such panics on its own.
	if got := exportBlockText(&block{kind: tableBlock}, 0); got != "" {
		t.Fatalf("nil table rendered %q", got)
	}
	if got := exportBlockText(nil, 0); got != "" {
		t.Fatalf("nil block rendered %q", got)
	}
	if got := exportChildBlocks(nil); got != nil {
		t.Fatalf("nil block children = %v", got)
	}
}

// TestExportInlineMathIsAPicture checks that a formula inside a sentence is
// drawn into the page as a picture on the text baseline, rather than printed as
// its TeX source next to display formulas that are already pictures.
func TestExportInlineMathIsAPicture(t *testing.T) {
	frag := exportFragment(t, "Euler: $e^{i\\pi}+1=0$ inside a sentence.")
	exportWant(t, frag,
		`<img class="math-inline" src="data:image/png;base64,`,
		`style="width:`,
	)
	exportNotWant(t, frag, `<code class="math">`, `$e^{i\pi}+1=0$`)

	doc := exportParseDoc(t, frag)
	img := exportFirstNode(doc, "img")
	if img == nil {
		t.Fatalf("no <img> for inline math: %s", frag)
	}
	if class, _ := exportAttrGet(img, "class"); class != "math-inline" {
		t.Fatalf("img class = %q", class)
	}
	alt, _ := exportAttrGet(img, "alt")
	if alt == "" || strings.Contains(alt, "\\pi") {
		t.Fatalf("alt = %q, want the fallback text, not the TeX", alt)
	}
	style, _ := exportAttrGet(img, "style")
	w, h := exportStyleLength(t, style, "width"), exportStyleLength(t, style, "height")
	if h <= 0 || w <= 0 {
		t.Fatalf("style = %q, want a positive size", style)
	}
	// The formula reaches below the baseline (the descender of the picture), so
	// it is lowered by less than its height.
	below := exportStyleLength(t, style, "vertical-align")
	if below < 0 || below > h {
		t.Fatalf("vertical-align = %v, height = %v", below, h)
	}

	// The picture carries no background: the offscreen surface starts white and
	// the export turns that white back into transparency, or every formula
	// would sit on a white box and crop to the frame instead of its ink.
	src, _ := exportAttrGet(img, "src")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(src, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("picture is not decodable base64: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("picture is not a PNG: %v", err)
	}
	if _, _, _, a := decoded.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("picture corner alpha = %d, want a transparent background", a>>8)
	}
	// A tight crop keeps the picture near the size of the formula, not of the
	// offscreen frame it was drawn in.
	if h > 40 || h < 6 {
		t.Fatalf("inline picture height = %v, want a tight crop", h)
	}
}

// exportStyleLength reads one px length out of an inline style attribute.
func exportStyleLength(t *testing.T, style, name string) float32 {
	t.Helper()
	i := strings.Index(style, name+":")
	if i < 0 {
		return 0
	}
	rest := style[i+len(name)+1:]
	rest = strings.TrimPrefix(rest, "-")
	if j := strings.IndexAny(rest, "px;"); j >= 0 {
		rest = rest[:j]
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rest), 32)
	if err != nil {
		t.Fatalf("style %q: %s = %q: %v", style, name, rest, err)
	}
	return float32(v)
}
