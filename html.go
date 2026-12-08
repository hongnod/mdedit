package mdedit

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
)

// htmlDoc is a parsed HTML block: a small semantic tree, the stylesheets of
// its <style> elements, and the flattened text kept for copy/selection.
//
// The tree is built with x/net/html, so malformed markup is repaired the way
// a browser would. Only tags the renderer can show are kept; scripts, frames
// and form controls are dropped. The original raw HTML is what the Markdown
// round-trip writes.
type htmlDoc struct {
	nodes []*htmlNode
	sheet *cssSheet
	// host is the synthetic <body> ancestor, so that stylesheets can target
	// body and body descendants. It is never drawn itself.
	host     *htmlNode
	semantic bool
}

// htmlNode is an element or a text run. tag is lowercase, or "#text".
type htmlNode struct {
	tag      string
	text     string
	attrs    []html.Attribute
	children []*htmlNode
	style    htmlStyle
}

// htmlStyle is the computed style of one node. The fields the renderer can
// paint map to richText run attributes.
type htmlStyle struct {
	color     ui.Color
	bg        ui.Color
	hasBg     bool
	size      float32
	weight    int
	italic    bool
	underline bool
	strike    bool
	code      bool
	mono      bool
	align     ui.Align
	shift     float32
	hidden    bool
}

// parseHTMLDoc parses raw HTML into the render tree. It never fails: input
// that cannot be parsed is marked non-semantic and shown as source.
func parseHTMLDoc(raw string) *htmlDoc {
	doc := &htmlDoc{}
	root, err := html.Parse(strings.NewReader(raw))
	if err != nil || root == nil {
		return doc
	}
	// <style> elements feed the cascade; the rest of <head> is not content.
	var css strings.Builder
	var collectCSS func(n *html.Node)
	collectCSS = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "style":
				media := attrValue(n, "media")
				if media == "" || strings.Contains(strings.ToLower(media), "all") || strings.Contains(strings.ToLower(media), "screen") {
					css.WriteString(nodeText(n))
					css.WriteByte('\n')
				}
				return
			case "script", "title", "meta", "link", "base":
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collectCSS(c)
		}
	}
	collectCSS(root)
	doc.sheet = parseCSSSheet(css.String())

	body := findElement(root, "body")
	src := root
	if body != nil {
		src = body
		doc.host = &htmlNode{tag: "body", attrs: body.Attr}
	}
	doc.semantic = true
	for c := src.FirstChild; c != nil; c = c.NextSibling {
		if n := convertHTMLNode(c, false); n != nil {
			doc.nodes = append(doc.nodes, n)
		}
	}
	doc.nodes = compactHTMLText(doc.nodes)
	return doc
}

// findElement returns the first descendant element with tag.
func findElement(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, tag); found != nil {
			return found
		}
	}
	return nil
}

// nodeText returns the text of an element's descendants.
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// convertHTMLNode turns an x/net/html node into a render node. It returns nil
// for nodes that never show. preformatted keeps whitespace inside <pre>.
func convertHTMLNode(n *html.Node, preformatted bool) *htmlNode {
	switch n.Type {
	case html.TextNode:
		if preformatted {
			if n.Data == "" {
				return nil
			}
			return &htmlNode{tag: "#text", text: n.Data}
		}
		if strings.TrimSpace(n.Data) == "" {
			// Collapse whitespace-only text, keeping a single space between
			// inline elements as HTML does.
			if n.Data == "" {
				return nil
			}
			return &htmlNode{tag: "#text", text: " "}
		}
		return &htmlNode{tag: "#text", text: collapseHTMLSpace(n.Data)}
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if skip := htmlSkipTags[tag]; skip {
			return nil
		}
		out := &htmlNode{tag: tag, attrs: n.Attr}
		childPre := preformatted || tag == "pre"
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if child := convertHTMLNode(c, childPre); child != nil {
				out.children = append(out.children, child)
			}
		}
		out.children = compactHTMLText(out.children)
		if out.tag == "br" || out.tag == "hr" || out.tag == "img" {
			out.children = nil
		}
		return out
	}
	return nil
}

// compactHTMLText drops whitespace-only text nodes between block elements and
// at the edges, keeping one space between inline elements as HTML shows.
func compactHTMLText(children []*htmlNode) []*htmlNode {
	if len(children) == 0 {
		return children
	}
	out := make([]*htmlNode, 0, len(children))
	for i, c := range children {
		if c.tag == "#text" && strings.TrimSpace(c.text) == "" {
			prevOK := len(out) > 0 && !isHTMLBlockTag(out[len(out)-1].tag)
			nextOK := i+1 < len(children) && !isHTMLBlockTag(children[i+1].tag)
			if prevOK && nextOK {
				c.text = " "
				out = append(out, c)
			}
			continue
		}
		out = append(out, c)
	}
	return out
}

// collapseHTMLSpace folds runs of HTML whitespace into one space, keeping a
// single leading or trailing space so inline elements stay separated.
func collapseHTMLSpace(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r', '\f':
			if !space {
				b.WriteByte(' ')
				space = true
			}
		default:
			space = false
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Tags dropped entirely. Form controls carry no text; embedded content is
// not painted by the editor.
var htmlSkipTags = map[string]bool{
	"script": true, "style": true, "head": true, "title": true, "meta": true,
	"link": true, "base": true, "noscript": true, "template": true,
	"iframe": true, "frame": true, "frameset": true, "object": true,
	"embed": true, "applet": true, "canvas": true, "svg": true, "math": true,
	"video": true, "audio": true, "source": true, "track": true,
	"input": true, "button": true, "select": true,
	"option": true, "textarea": true, "datalist": true, "output": true,
}

// attr returns an attribute value, case-insensitively.
func (n *htmlNode) attr(key string) string {
	for _, a := range n.attrs {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

// attrValue returns an x/net/html node's attribute value, case-insensitively.
func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

// isHTMLBlockTag reports whether a tag starts a block box.
func isHTMLBlockTag(tag string) bool {
	switch tag {
	case "address", "article", "aside", "blockquote", "caption", "center", "details", "dialog",
		"dd", "div", "dl", "dt", "fieldset", "figcaption", "figure", "footer",
		"form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr",
		"li", "main", "nav", "ol", "p", "pre", "section", "summary", "table",
		"tbody", "td", "tfoot", "th", "thead", "tr", "ul":
		return true
	}
	return false
}

// hasBlockChild reports whether the node holds a block element.
func (n *htmlNode) hasBlockChild() bool {
	for _, c := range n.children {
		if isHTMLBlockTag(c.tag) {
			return true
		}
	}
	return false
}

// textContent returns the node's text with <br> as a newline and images as
// their alt.
func (n *htmlNode) textContent() string {
	var b strings.Builder
	var walk func(*htmlNode)
	walk = func(n *htmlNode) {
		switch n.tag {
		case "#text":
			b.WriteString(n.text)
		case "br":
			b.WriteByte('\n')
		case "img":
			b.WriteString(n.attr("alt"))
		default:
			for _, c := range n.children {
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// plainText is the flattened text of the document, used for copy/selection
// and as the accessible description of the block.
func (d *htmlDoc) plainText() string {
	if d == nil {
		return ""
	}
	var parts []string
	for _, n := range d.nodes {
		s := strings.TrimSpace(n.textContent())
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

// safeHref reports whether a URL may be opened or loaded. Only the schemes a
// document can safely hand to the OS are accepted; relative references are
// fine.
func safeHref(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(raw, "\x00", "")))
	if u == "" {
		return false
	}
	u = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			return -1
		}
		return r
	}, u)
	if strings.HasPrefix(u, "#") || strings.HasPrefix(u, "/") || strings.HasPrefix(u, "./") || strings.HasPrefix(u, "../") {
		return true
	}
	for _, scheme := range []string{"http://", "https://", "mailto:", "tel:"} {
		if strings.HasPrefix(u, scheme) {
			return true
		}
	}
	// A relative reference with no scheme, and no colon before any path
	// separator, is allowed.
	if i := strings.IndexAny(u, ":/?#"); i >= 0 && u[i] == ':' {
		return false
	}
	return true
}

// newHTMLBlock parses raw HTML for display. rich keeps flattened text so that
// copy, Ctrl+A and source mapping keep working on the block.
func newHTMLBlock(raw string) *block {
	doc := parseHTMLDoc(raw)
	r := newRichText(doc.plainText(), attr{}, bodyFont, ui.Color{}, ui.Color{})
	r.plain = true
	r.readOnly = true
	hidden := len(doc.nodes) == 0 && (doc.sheet == nil || len(doc.sheet.rules) == 0)
	return &block{kind: htmlBlock, raw: raw, html: doc, rich: r, hidden: hidden}
}
