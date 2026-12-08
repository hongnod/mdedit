package mdedit

// Native mindmap renderer. Mermaid mindmaps are indentation trees; this lays
// them out left-to-right and paints them with the same primitives as the
// flowchart/sequence renderers, so they stay vector and CJK labels use mygo's
// text system.

import (
	stdhtml "html"
	"strings"

	"github.com/egoist/mygo/ui"
)

type mermaidMindNode struct {
	text     string
	shape    mermaidShape
	parent   *mermaidMindNode
	children []*mermaidMindNode
	depth    int
	x, y     float32
	w, h     float32
	lines    []string
}

type mermaidMind struct {
	root          *mermaidMindNode
	nodes         []*mermaidMindNode
	width, height float32
}

func mindIndent(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func parseMermaidMind(src string) *mermaidMind {
	m := &mermaidMind{}
	type level struct {
		indent int
		node   *mermaidMindNode
	}
	var stack []level
	for _, raw := range mermaidLines(src) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "mindmap") {
			continue
		}
		if strings.HasPrefix(line, "::icon") || strings.HasPrefix(line, "classDef") ||
			strings.HasPrefix(line, "class ") || strings.HasPrefix(line, "style ") {
			continue
		}
		text, shape := mermaidMindLabel(line)
		if text == "" {
			continue
		}
		n := &mermaidMindNode{text: text, shape: shape}
		m.nodes = append(m.nodes, n)
		if m.root == nil {
			m.root = n
			stack = []level{{indent: mindIndent(raw), node: n}}
			continue
		}
		ind := mindIndent(raw)
		for len(stack) > 0 && ind <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			n.parent = m.root
			n.depth = 1
			m.root.children = append(m.root.children, n)
			stack = []level{{indent: ind, node: n}}
			continue
		}
		p := stack[len(stack)-1].node
		n.parent = p
		n.depth = p.depth + 1
		p.children = append(p.children, n)
		stack = append(stack, level{indent: ind, node: n})
	}
	return m
}

// mermaidMindLabel strips the common Mermaid node shapes and returns the text.
func mermaidMindLabel(s string) (string, mermaidShape) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "::icon("); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if i := strings.Index(s, ":::"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	if s == "" || strings.HasPrefix(s, "::icon") {
		return "", mermaidRect
	}
	// "id((text))" / "id[text]" style prefixes.
	if i := strings.IndexAny(s, "([{"); i > 0 && mindID(s[:i]) {
		s = strings.TrimSpace(s[i:])
	}
	shape := mermaidRect
	text := s
	switch {
	case strings.HasPrefix(s, "((") && strings.HasSuffix(s, "))"):
		shape, text = mermaidCircle, s[2:len(s)-2]
	case strings.HasPrefix(s, "))") && strings.HasSuffix(s, "(("):
		shape, text = mermaidRounded, s[2:len(s)-2]
	case strings.HasPrefix(s, "{{") && strings.HasSuffix(s, "}}"):
		shape, text = mermaidRounded, s[2:len(s)-2]
	case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		shape, text = mermaidRounded, s[1:len(s)-1]
	case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"):
		shape, text = mermaidRect, s[1:len(s)-1]
	}
	text = strings.TrimSpace(text)
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		text = strings.TrimSpace(text[1 : len(text)-1])
	}
	for _, br := range []string{"<br/>", "<br />", "<br>"} {
		text = strings.ReplaceAll(text, br, "\n")
	}
	text = stdhtml.UnescapeString(text)
	return text, shape
}

func mindID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func (m *mermaidMind) layout(size float32) {
	if m == nil || m.root == nil || size <= 0 {
		return
	}
	const (
		margin = 16
		gapX   = 42
		gapY   = 12
		padX   = 12
		padY   = 8
		maxW   = 190
	)
	lineH := size * 1.35
	maxWidths := make([]float32, 32)
	var measure func(n *mermaidMindNode, depth int)
	measure = func(n *mermaidMindNode, depth int) {
		n.depth = depth
		n.lines = wrapMindText(n.text, maxW, size)
		if len(n.lines) == 0 {
			n.lines = []string{""}
		}
		w := float32(0)
		for _, line := range n.lines {
			if lw := mermaidTextWidth(line, size); lw > w {
				w = lw
			}
		}
		n.w = w + 2*padX
		if n.w < 64 {
			n.w = 64
		}
		n.h = float32(len(n.lines))*lineH + 2*padY
		if n.h < 34 {
			n.h = 34
		}
		if depth >= len(maxWidths) {
			maxWidths = append(maxWidths, make([]float32, depth-len(maxWidths)+1)...)
		}
		if n.w > maxWidths[depth] {
			maxWidths[depth] = n.w
		}
		for _, c := range n.children {
			measure(c, depth+1)
		}
	}
	measure(m.root, 0)
	levelX := make([]float32, len(maxWidths))
	x := float32(margin)
	for d, w := range maxWidths {
		levelX[d] = x
		if w <= 0 {
			w = 64
		}
		x += w + gapX
	}
	cursor := float32(margin)
	var place func(n *mermaidMindNode)
	place = func(n *mermaidMindNode) {
		n.x = levelX[min(n.depth, len(levelX)-1)]
		if len(n.children) == 0 {
			n.y = cursor
			cursor += n.h + gapY
			return
		}
		for _, c := range n.children {
			place(c)
		}
		first, last := n.children[0], n.children[len(n.children)-1]
		n.y = (first.y + last.y + last.h - n.h) / 2
		if n.y < margin {
			n.y = margin
		}
	}
	place(m.root)
	maxRight := float32(0)
	maxBottom := cursor - gapY
	for _, n := range m.nodes {
		if r := n.x + n.w; r > maxRight {
			maxRight = r
		}
		if b := n.y + n.h; b > maxBottom {
			maxBottom = b
		}
	}
	m.width = maxRight + margin
	m.height = maxBottom + margin
	if m.height < 60 {
		m.height = 60
	}
}

func wrapMindText(s string, maxWidth, size float32) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			out = append(out, "")
			continue
		}
		words := strings.Fields(para)
		if len(words) <= 1 {
			out = append(out, mindHardWrap(para, maxWidth, size)...)
			continue
		}
		line := ""
		for _, word := range words {
			next := word
			if line != "" {
				next = line + " " + word
			}
			if mermaidTextWidth(next, size) <= maxWidth {
				line = next
				continue
			}
			if line != "" {
				out = append(out, line)
			}
			if mermaidTextWidth(word, size) > maxWidth {
				parts := mindHardWrap(word, maxWidth, size)
				if len(parts) > 0 {
					out = append(out, parts[:len(parts)-1]...)
					line = parts[len(parts)-1]
				} else {
					line = ""
				}
			} else {
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func mindHardWrap(s string, maxWidth, size float32) []string {
	var out []string
	var line []rune
	for _, r := range s {
		line = append(line, r)
		if mermaidTextWidth(string(line), size) > maxWidth {
			if len(line) > 1 {
				line = line[:len(line)-1]
				out = append(out, string(line))
				line = []rune{r}
			} else {
				out = append(out, string(line))
				line = nil
			}
		}
	}
	if len(line) > 0 {
		out = append(out, string(line))
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func (m *mermaidMind) summary() string {
	if m == nil || len(m.nodes) == 0 {
		return "mindmap"
	}
	return "mindmap · " + itoa(len(m.nodes)) + " 个节点"
}

func (m *mermaidMind) paint(p *ui.Painter, r ui.Rect, fg, muted, bg ui.Color, size float32) {
	if m == nil || m.root == nil || m.width <= 0 || m.height <= 0 {
		return
	}
	scale := min(1, min(r.W/m.width, r.H/m.height))
	if !(scale > 0) {
		return
	}
	xf := mermaidXform{ox: r.X + (r.W-m.width*scale)/2, oy: r.Y + (r.H-m.height*scale)/2, scale: scale}
	lineW := max(1, size*0.075*scale)
	fill := bg
	if fill.A == 0 {
		fill = fg.Alpha(0.06)
	}
	p.Clip(r, 0, func() {
		for _, n := range m.nodes {
			if n.parent == nil {
				continue
			}
			p1x, p1y := xf.x(n.parent.x+n.parent.w), xf.y(n.parent.y+n.parent.h/2)
			p2x, p2y := xf.x(n.x), xf.y(n.y+n.h/2)
			mid := p1x + (p2x-p1x)*0.5
			mermaidSeg(p, p1x, p1y, mid, p1y, lineW, muted, false, 0, 0)
			mermaidSeg(p, mid, p1y, mid, p2y, lineW, muted, false, 0, 0)
			mermaidSeg(p, mid, p2y, p2x, p2y, lineW, muted, false, 0, 0)
		}
		for _, n := range m.nodes {
			mermaidPaintMindNode(p, n, xf, size, fg, fill)
		}
	})
}

func mermaidPaintMindNode(p *ui.Painter, n *mermaidMindNode, xf mermaidXform, size float32, fg, fill ui.Color) {
	b := xf.r(n.x, n.y, n.w, n.h)
	radius := float32(5)
	switch n.shape {
	case mermaidCircle:
		radius = min(b.W, b.H) / 2
	case mermaidRounded:
		radius = min(b.W, b.H) * 0.24
	case mermaidRect:
		radius = 3
	}
	mermaidPanel(p, b, radius, fg, fill)
	fs := size * xf.scale
	if n.parent == nil {
		fs *= 1.05
	}
	if fs < 5 {
		fs = 5
	}
	lineH := fs * 1.35
	total := float32(len(n.lines)) * lineH
	y := b.Y + (b.H-total)/2
	for _, line := range n.lines {
		tw := mermaidTextWidth(line, fs)
		p.Text(b.X+(b.W-tw)/2, y, line, fs, fg)
		y += lineH
	}
}
