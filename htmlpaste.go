package mdedit

import (
	"strings"

	"golang.org/x/net/html"
)

// htmlToMarkdown converts the common clipboard HTML subset back to Markdown.
func htmlToMarkdown(raw string) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return strings.TrimSpace(raw)
	}
	var b strings.Builder
	var walk func(n *html.Node)
	line := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n\n") {
			b.WriteString("\n\n")
		}
		b.WriteString(s)
	}
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		if n.Type != html.ElementNode {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			return
		}
		switch n.Data {
		case "script", "style", "head":
			return
		case "p", "div":
			b.WriteString("\n")
		case "h1", "h2", "h3", "h4", "h5", "h6":
			b.WriteString("\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " ")
		case "br":
			b.WriteString("\n")
		case "strong", "b":
			b.WriteString("**")
		case "em", "i":
			b.WriteString("*")
		case "code":
			b.WriteString("`")
		case "a":
			b.WriteString("[")
		case "img":
			b.WriteString("![" + attrValue(n, "alt") + "](" + attrValue(n, "src") + ")")
			return
		case "u", "ins":
			b.WriteString("<u>")
		case "del", "s", "strike":
			b.WriteString("~~")
		case "li":
			b.WriteString("\n- ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		switch n.Data {
		case "strong", "b":
			b.WriteString("**")
		case "em", "i":
			b.WriteString("*")
		case "code":
			b.WriteString("`")
		case "u", "ins":
			b.WriteString("</u>")
		case "del", "s", "strike":
			b.WriteString("~~")
		case "a":
			b.WriteString("](" + attrValue(n, "href") + ")")
		}
	}
	walk(doc)
	_ = line
	return strings.TrimSpace(b.String())
}
