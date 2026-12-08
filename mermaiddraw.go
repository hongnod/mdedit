package mdedit

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Dependency-free fallback Mermaid renderer. Flowcharts and sequence diagrams
// are laid out in diagram units, then scaled into the block rectangle and
// painted with ui.Painter primitives only. Unsupported kinds return false so
// the editor keeps showing the editable source.

const mermaidBaseSize float32 = 14

type mermaidShape uint8

const (
	mermaidRect mermaidShape = iota
	mermaidRounded
	mermaidStadium
	mermaidCircle
	mermaidDiamond
	mermaidSubroutine
	mermaidAsym
)

const (
	mermaidNoteOver = iota
	mermaidNoteLeft
	mermaidNoteRight
)

const (
	mermaidMessage = iota
	mermaidNote
)

type mermaidPoint struct{ x, y float32 }

type mermaidXform struct{ ox, oy, scale float32 }

func (t mermaidXform) x(v float32) float32 { return t.ox + v*t.scale }
func (t mermaidXform) y(v float32) float32 { return t.oy + v*t.scale }
func (t mermaidXform) r(x, y, w, h float32) ui.Rect {
	return ui.Rect{X: t.x(x), Y: t.y(y), W: w * t.scale, H: h * t.scale}
}

// ---------------------------------------------------------------------------
// Source and text helpers

func mermaidLines(src string) []string {
	src = strings.TrimPrefix(src, "\ufeff")
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n"), "\n")
}

func mermaidToken(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

func mermaidLabel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// mermaidTextWidth is the single width estimate shared by layout and painting.
func mermaidTextWidth(s string, size float32) float32 {
	var w float32
	for _, r := range s {
		switch {
		case r < 0x80:
			w += 0.55 * size
		case mermaidWideRune(r):
			w += size
		default:
			w += 0.62 * size
		}
	}
	return w
}

func mermaidWideRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x115f) || (r >= 0x2e80 && r <= 0xa4cf) ||
		(r >= 0xac00 && r <= 0xd7a3) || (r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe30 && r <= 0xfe4f) || (r >= 0xff00 && r <= 0xff60) ||
		(r >= 0x20000 && r <= 0x3fffd)
}

func mermaidFitText(s string, maxWidth, size float32) (float32, float32) {
	w := mermaidTextWidth(s, size)
	if w > maxWidth && w > 0 && maxWidth > 0 {
		size *= maxWidth / w
		w = maxWidth
	}
	return w, size
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// ---------------------------------------------------------------------------
// Painter helpers. ui.Line is axis aligned, so every route is orthogonal and
// the diamond is rasterized with horizontal strokes.

func mermaidOutline(p *ui.Painter, b ui.Rect, c ui.Color, width float32) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	width = max(width, 1)
	p.Line(b.X, b.Y, b.X+b.W, b.Y, width, c)
	p.Line(b.X, b.Y+b.H, b.X+b.W, b.Y+b.H, width, c)
	p.Line(b.X, b.Y, b.X, b.Y+b.H, width, c)
	p.Line(b.X+b.W, b.Y, b.X+b.W, b.Y+b.H, width, c)
}

func mermaidPanel(p *ui.Painter, b ui.Rect, radius float32, border, fill ui.Color) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	radius = max(radius, 0)
	if fill.A == 0 {
		mermaidOutline(p, b, border, 1.2)
		return
	}
	p.Fill(b, border, radius)
	in := ui.Rect{X: b.X + 1.5, Y: b.Y + 1.5, W: b.W - 3, H: b.H - 3}
	if in.W > 0 && in.H > 0 {
		p.Fill(in, fill, max(radius-1.5, 0))
	}
}

func mermaidFillDiamond(p *ui.Painter, b ui.Rect, c ui.Color) {
	if b.W <= 0 || b.H <= 0 || c.A == 0 {
		return
	}
	cx, cy, hw, hh := b.X+b.W/2, b.Y+b.H/2, b.W/2, b.H/2
	step := float32(1)
	if hh > 24 {
		step = hh / 24
	}
	for y := b.Y; y < b.Y+b.H; y += step {
		dy := abs32(y+step/2-cy) / hh
		if dy < 1 {
			half := hw * (1 - dy)
			p.Line(cx-half, y+step/2, cx+half, y+step/2, step+1.2, c)
		}
	}
}

// mermaidSeg draws one horizontal or vertical segment, dashed if asked.
func mermaidSeg(p *ui.Painter, x0, y0, x1, y1, width float32, c ui.Color, dashed bool, dash, gap float32) {
	if !dashed {
		p.Line(x0, y0, x1, y1, width, c)
		return
	}
	dash, gap = max(dash, 1), max(gap, 1)
	step := dash + gap
	if x0 == x1 {
		if y1 < y0 {
			y0, y1 = y1, y0
		}
		for y := y0; y < y1; y += step {
			p.Line(x0, y, x0, min(y+dash, y1), width, c)
		}
		return
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	for x := x0; x < x1; x += step {
		p.Line(x, y0, min(x+dash, x1), y0, width, c)
	}
}

// mermaidArrow paints a small filled triangle whose tip is at (x, y).
func mermaidArrow(p *ui.Painter, x, y float32, dir string, size float32, c ui.Color) {
	size = max(size, 3)
	base, n := size*0.45, int(max(size, 3))
	for i := 0; i < n; i++ {
		t := float32(i) / float32(n)
		half := base * (1 - t)
		switch dir {
		case "down":
			yy := y - size + t*size
			p.Line(x-half, yy, x+half, yy, 1.4, c)
		case "up":
			yy := y + size - t*size
			p.Line(x-half, yy, x+half, yy, 1.4, c)
		case "right":
			xx := x - size + t*size
			p.Line(xx, y-half, xx, y+half, 1.4, c)
		default:
			xx := x + size - t*size
			p.Line(xx, y-half, xx, y+half, 1.4, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Public-ish API

// mermaidKind returns the declared diagram keyword ("flowchart", "graph",
// "sequenceDiagram", ...), lowercased where sensible; "" for empty.
func mermaidKind(src string) string {
	for _, raw := range mermaidLines(src) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "```") {
			continue
		}
		switch tok := mermaidToken(line); strings.ToLower(tok) {
		case "":
		case "sequencediagram":
			return "sequenceDiagram"
		case "flowchart", "graph":
			return strings.ToLower(tok)
		default:
			return tok
		}
	}
	return ""
}

// mermaidSummary describes a diagram in one short line, for labels and screen
// readers: e.g. "flowchart TD · 4 个节点 · 3 条连线" or
// "sequenceDiagram · 3 个参与者 · 5 条消息".
func mermaidSummary(src string) string {
	kind := mermaidKind(src)
	switch strings.ToLower(kind) {
	case "":
		return ""
	case "flowchart", "graph":
		f := parseMermaidFlow(src)
		return fmt.Sprintf("%s %s · %d 个节点 · %d 条连线", kind, f.dir, len(f.nodes), len(f.edges))
	case "sequencediagram":
		s := parseMermaidSequence(src)
		out := fmt.Sprintf("sequenceDiagram · %d 个参与者 · %d 条消息", len(s.parts), s.messageCount())
		if n := s.noteCount(); n > 0 {
			out += fmt.Sprintf(" · %d 条注释", n)
		}
		return out
	case "mindmap":
		return parseMermaidMind(src).summary()
	default:
		if mermaidSceneType(src) != "" {
			return kind + " 图表"
		}
		return kind + " · 暂不支持绘制"
	}
}

// mermaidIntrinsicSize returns the DIP size the fallback renderer wants for
// src at the given maximum width (it may be smaller). Positive always.
func mermaidIntrinsicSize(src string, maxWidth float32) (w, h float32) {
	if !(maxWidth > 0) {
		maxWidth = 480
	}
	var lw, lh float32
	switch strings.ToLower(mermaidKind(src)) {
	case "flowchart", "graph":
		f := parseMermaidFlow(src)
		f.layout(mermaidBaseSize)
		lw, lh = f.width, f.height
	case "sequencediagram":
		s := parseMermaidSequence(src)
		s.layout(mermaidBaseSize)
		lw, lh = s.width, s.height
	case "mindmap":
		m := parseMermaidMind(src)
		m.layout(mermaidBaseSize)
		lw, lh = m.width, m.height
	}
	if lw <= 0 || lh <= 0 {
		lw, lh = 480, 160
	}
	scale := min(1, maxWidth/lw)
	w, h = lw*scale, lh*scale
	if !(w > 0) {
		w = 1
	}
	if !(h > 0) {
		h = 1
	}
	return w, h
}

// paintMermaid draws src inside r. It returns false when the diagram type is
// unsupported or the source is empty, so the caller keeps showing the source.
func paintMermaid(p *ui.Painter, src string, r ui.Rect, fg, muted, bg ui.Color, size float32) bool {
	if p == nil || strings.TrimSpace(src) == "" {
		return false
	}
	if !(size > 0) {
		size = mermaidBaseSize
	}
	switch strings.ToLower(mermaidKind(src)) {
	case "flowchart", "graph":
		f := parseMermaidFlow(src)
		if len(f.nodes) == 0 {
			return false
		}
		f.layout(size)
		if f.width > 0 && f.height > 0 {
			f.paint(p, r, fg, muted, bg, size)
			return true
		}
	case "sequencediagram":
		s := parseMermaidSequence(src)
		if len(s.parts) == 0 && len(s.events) == 0 {
			return false
		}
		s.layout(size)
		if s.width > 0 && s.height > 0 {
			s.paint(p, r, fg, muted, bg, size)
			return true
		}
	case "mindmap":
		m := parseMermaidMind(src)
		if len(m.nodes) == 0 {
			return false
		}
		m.layout(size)
		if m.width > 0 && m.height > 0 {
			m.paint(p, r, fg, muted, bg, size)
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Flowchart model and parser

type mermaidNode struct {
	id, label string
	shape     mermaidShape
	idx       int
	layer     int
	x, y      float32
	w, h      float32
}

type mermaidEdge struct {
	from, to            int
	label               string
	dashed, thick, link bool
}

type mermaidRoute struct {
	pts            []mermaidPoint
	label          string
	labelX, labelY float32
	dashed, thick  bool
	arrow          bool
	dir            string
}

type mermaidFlow struct {
	dir    string
	nodes  []*mermaidNode
	edges  []mermaidEdge
	byID   map[string]*mermaidNode
	routes []mermaidRoute
	width  float32
	height float32
}

var mermaidFlowShapes = []struct {
	open, close string
	shape       mermaidShape
}{
	{"[[", "]]", mermaidSubroutine}, {"([", "])", mermaidStadium}, {"[(", ")]", mermaidStadium},
	{"((", "))", mermaidCircle}, {"[", "]", mermaidRect}, {"(", ")", mermaidRounded},
	{"{", "}", mermaidDiamond}, {">", "]", mermaidAsym},
}

func parseMermaidFlow(src string) *mermaidFlow {
	f := &mermaidFlow{dir: "TD", byID: map[string]*mermaidNode{}}
	header := false
	for _, raw := range mermaidLines(src) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "```") {
			continue
		}
		for _, part := range strings.Split(line, ";") {
			stmt := strings.TrimSpace(part)
			if stmt == "" {
				continue
			}
			if !header {
				tok := mermaidToken(stmt)
				header = true
				if low := strings.ToLower(tok); low == "flowchart" || low == "graph" {
					rest := strings.TrimSpace(stmt[len(tok):])
					for _, d := range []string{"TD", "TB", "BT", "LR", "RL"} {
						if strings.HasPrefix(strings.ToUpper(rest), d) {
							f.dir, rest = d, strings.TrimSpace(rest[len(d):])
							break
						}
					}
					if rest == "" {
						continue
					}
					stmt = rest
				}
			}
			if mermaidIgnoreFlow(strings.ToLower(stmt)) {
				continue
			}
			f.statement(stmt)
		}
	}
	return f
}

func mermaidIgnoreFlow(low string) bool {
	for _, kw := range []string{"classdef", "class ", "click ", "style ", "linkstyle", "subgraph", "direction ", "end"} {
		if low == strings.TrimSpace(kw) || strings.HasPrefix(low, kw) {
			return true
		}
	}
	return false
}

func (f *mermaidFlow) statement(s string) {
	n, next, ok := mermaidFlowNode(s, 0)
	if !ok {
		return
	}
	prev := f.add(n)
	for i := next; ; {
		i = mermaidSkip(s, i)
		e, j, ok := mermaidFlowEdge(s, i)
		if !ok {
			return
		}
		i = mermaidSkip(s, j)
		n, j, ok = mermaidFlowNode(s, i)
		if !ok {
			return
		}
		to := f.add(n)
		f.edges = append(f.edges, mermaidEdge{from: prev, to: to, label: e.label, dashed: e.dashed, thick: e.thick, link: e.link})
		prev, i = to, j
	}
}

func (f *mermaidFlow) add(n mermaidNode) int {
	if old := f.byID[n.id]; old != nil {
		if n.label != n.id || n.shape != mermaidRect {
			old.label, old.shape = n.label, n.shape
		}
		return old.idx
	}
	n.idx = len(f.nodes)
	node := n
	f.nodes = append(f.nodes, &node)
	f.byID[n.id] = &node
	return n.idx
}

func mermaidSkip(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func mermaidIDChar(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func mermaidFindClose(s string, from int, close string) (int, bool) {
	if from < len(s) && s[from] == '"' {
		if q := strings.IndexByte(s[from+1:], '"'); q >= 0 && strings.HasPrefix(s[from+1+q+1:], close) {
			return from + 1 + q + 1, true
		}
	}
	if k := strings.Index(s[from:], close); k >= 0 {
		return from + k, true
	}
	return 0, false
}

func mermaidFlowNode(s string, i int) (mermaidNode, int, bool) {
	i = mermaidSkip(s, i)
	start := i
	for i < len(s) && mermaidIDChar(s[i]) {
		i++
	}
	if i == start {
		return mermaidNode{}, i, false
	}
	id := s[start:i]
	n := mermaidNode{id: id, label: id, shape: mermaidRect}
	j := mermaidSkip(s, i)
	for _, sh := range mermaidFlowShapes {
		if !strings.HasPrefix(s[j:], sh.open) {
			continue
		}
		from := j + len(sh.open)
		if at, ok := mermaidFindClose(s, from, sh.close); ok {
			n.label, n.shape = mermaidLabel(s[from:at]), sh.shape
			return n, at + len(sh.close), true
		}
		n.label, n.shape = mermaidLabel(s[from:]), sh.shape
		return n, len(s), true
	}
	return n, i, true
}

type mermaidEdgeTok struct {
	label         string
	dashed, thick bool
	link          bool
}

func mermaidFlowEdge(s string, i int) (mermaidEdgeTok, int, bool) {
	rest := s[i:]
	var tok mermaidEdgeTok
	width := 3
	switch {
	case strings.HasPrefix(rest, "-.->"):
		tok.dashed, width = true, 4
	case strings.HasPrefix(rest, "==>"):
		tok.thick = true
	case strings.HasPrefix(rest, "-->"):
	case strings.HasPrefix(rest, "---"):
		tok.link = true
	default:
		closed := ""
		switch {
		case strings.HasPrefix(rest, "--") && !strings.HasPrefix(rest, "-->") && !strings.HasPrefix(rest, "---"):
			closed = "-->"
		case strings.HasPrefix(rest, "-.") && !strings.HasPrefix(rest, "-.->"):
			closed, tok.dashed = ".->", true
		case strings.HasPrefix(rest, "==") && !strings.HasPrefix(rest, "==>"):
			closed, tok.thick = "==>", true
		}
		if closed == "" {
			return tok, i, false
		}
		k := strings.Index(rest[2:], closed)
		if k < 0 {
			return tok, i, false
		}
		tok.label = mermaidLabel(rest[2 : 2+k])
		return tok, i + 2 + k + len(closed), true
	}
	j := i + width
	if j < len(s) && s[j] == '|' {
		if k := strings.IndexByte(s[j+1:], '|'); k >= 0 {
			tok.label, j = mermaidLabel(s[j+1:j+1+k]), j+1+k+1
		}
	}
	return tok, j, true
}

// ---------------------------------------------------------------------------
// Flowchart layout

func mermaidNodeBoxSize(n *mermaidNode, size float32) (float32, float32) {
	tw, padX, padY := mermaidTextWidth(n.label, size), size*0.9, size*0.55
	var w, h float32
	switch n.shape {
	case mermaidDiamond:
		w, h = tw*1.7+padX*2, size*1.35+padY*2
	case mermaidCircle:
		w, h = max(tw+padX*2, size+padY*2), max(tw+padX*2, size+padY*2)
	case mermaidStadium:
		w, h = tw+padX*2+size*0.9, size+padY*2
	default:
		w, h = tw+padX*2, size+padY*2
	}
	return max(w, size*2), max(h, size*1.5)
}

func (f *mermaidFlow) assignLayers() [][]*mermaidNode {
	n := len(f.nodes)
	if n == 0 {
		return nil
	}
	layer, indeg, out := make([]int, n), make([]int, n), make([][]int, n)
	for _, e := range f.edges {
		out[e.from] = append(out[e.from], e.to)
		indeg[e.to]++
	}
	seen := make([]bool, n)
	var q []int
	for i := range f.nodes {
		if indeg[i] == 0 {
			seen[i] = true
			q = append(q, i)
		}
	}
	walk := func() {
		for len(q) > 0 {
			u := q[0]
			q = q[1:]
			for _, v := range out[u] {
				if !seen[v] {
					seen[v] = true
					layer[v] = layer[u] + 1
					q = append(q, v)
				}
			}
		}
	}
	walk()
	for i := range f.nodes {
		if !seen[i] {
			seen[i] = true
			q = append(q, i)
			walk()
		}
	}
	maxLayer := 0
	for _, l := range layer {
		maxLayer = max(maxLayer, l)
	}
	rows := make([][]*mermaidNode, maxLayer+1)
	for i, nd := range f.nodes {
		nd.layer = layer[i]
		rows[layer[i]] = append(rows[layer[i]], nd)
	}
	outRows := rows[:0]
	for _, row := range rows {
		if len(row) > 0 {
			outRows = append(outRows, row)
		}
	}
	return outRows
}

// mermaidPlace spreads nodes along one axis and centers each layer on the
// other. Layers are rows in a TD diagram and columns in an LR diagram.
func mermaidPlace(rows [][]*mermaidNode, vertical bool, gapAlong, gapAcross float32) {
	layerSize := func(n *mermaidNode) float32 {
		if vertical {
			return n.h
		}
		return n.w
	}
	spreadSize := func(n *mermaidNode) float32 {
		if vertical {
			return n.w
		}
		return n.h
	}
	maxSpread := float32(0)
	for _, row := range rows {
		sum := float32(0)
		for i, n := range row {
			if i > 0 {
				sum += gapAcross
			}
			sum += spreadSize(n)
		}
		maxSpread = max(maxSpread, sum)
	}
	pos := float32(0)
	for _, row := range rows {
		layerExtent, spreadExtent := float32(0), float32(0)
		for i, n := range row {
			layerExtent = max(layerExtent, layerSize(n))
			if i > 0 {
				spreadExtent += gapAcross
			}
			spreadExtent += spreadSize(n)
		}
		off := (maxSpread - spreadExtent) / 2
		for _, n := range row {
			if vertical {
				n.x, n.y = off, pos+(layerExtent-n.h)/2
				off += n.w + gapAcross
			} else {
				n.y, n.x = off, pos+(layerExtent-n.w)/2
				off += n.h + gapAcross
			}
		}
		pos += layerExtent + gapAlong
	}
}

func mermaidFlowExtent(nodes []*mermaidNode) (minX, minY, maxX, maxY float32) {
	minX, minY = nodes[0].x, nodes[0].y
	maxX, maxY = minX+nodes[0].w, minY+nodes[0].h
	for _, n := range nodes[1:] {
		minX, minY = min(minX, n.x), min(minY, n.y)
		maxX, maxY = max(maxX, n.x+n.w), max(maxY, n.y+n.h)
	}
	return
}

func (f *mermaidFlow) layout(size float32) {
	if len(f.nodes) == 0 {
		f.width, f.height = 0, 0
		return
	}
	for _, n := range f.nodes {
		n.w, n.h = mermaidNodeBoxSize(n, size)
	}
	vertical := f.dir != "LR" && f.dir != "RL"
	mermaidPlace(f.assignLayers(), vertical, size*3.2, size*2.4)
	minX, minY, maxX, maxY := mermaidFlowExtent(f.nodes)
	if f.dir == "RL" {
		for _, n := range f.nodes {
			n.x = minX + maxX - n.x - n.w
		}
	}
	if f.dir == "BT" {
		for _, n := range f.nodes {
			n.y = minY + maxY - n.y - n.h
		}
	}
	f.route(size)
	f.finish(size)
}

func (f *mermaidFlow) route(size float32) {
	vertical := f.dir != "LR" && f.dir != "RL"
	ls := size * 0.82
	maxRight, minTop, maxBottom := f.nodes[0].x+f.nodes[0].w, f.nodes[0].y, f.nodes[0].y+f.nodes[0].h
	for _, n := range f.nodes[1:] {
		maxRight, minTop, maxBottom = max(maxRight, n.x+n.w), min(minTop, n.y), max(maxBottom, n.y+n.h)
	}
	route := func(e mermaidEdge, a, b *mermaidNode) mermaidRoute {
		r := mermaidRoute{label: e.label, dashed: e.dashed, thick: e.thick, arrow: !e.link}
		if a == b {
			ax, ay, ry, arm := a.x+a.w, a.y+a.h/2, a.y-size*0.9, a.x+a.w+size*1.3
			r.pts = []mermaidPoint{{ax, ay - a.h*0.2}, {arm, ay - a.h*0.2}, {arm, ry}, {a.x + a.w/2, ry}, {a.x + a.w/2, a.y}}
			r.dir, r.labelX, r.labelY = "down", arm+size*0.3, ay-ls/2
		} else if vertical {
			if b.layer <= a.layer {
				// Back and same-layer edges go around the right and over the
				// top, so they do not cut through unrelated nodes.
				lane, top := maxRight+size*1.2, minTop-size*1.2
				ay := a.y + a.h/2
				r.pts = []mermaidPoint{{a.x + a.w, ay}, {lane, ay}, {lane, top}, {b.x + b.w/2, top}, {b.x + b.w/2, b.y}}
				r.dir = "down"
				r.labelX, r.labelY = lane+size*0.3, (ay+top)/2-ls/2
			} else {
				down := b.y+b.h/2 >= a.y+a.h/2
				sx, sy, tx, ty := a.x+a.w/2, a.y+a.h, b.x+b.w/2, b.y
				if !down {
					sy, ty = a.y, b.y+b.h
				}
				r.dir = "down"
				if !down {
					r.dir = "up"
				}
				if abs32(tx-sx) < 0.5 {
					r.pts = []mermaidPoint{{sx, sy}, {tx, ty}}
					r.labelX, r.labelY = tx+size*0.3, (sy+ty)/2-ls/2
				} else {
					my := (sy + ty) / 2
					r.pts = []mermaidPoint{{sx, sy}, {sx, my}, {tx, my}, {tx, ty}}
					r.labelX, r.labelY = (sx+tx)/2-mermaidTextWidth(e.label, ls)/2, my-ls-size*0.15
				}
			}
		} else {
			if b.layer <= a.layer {
				// Left-going edges run below all content for the same reason.
				lane := maxBottom + size*1.2
				sx, tx := a.x+a.w/2, b.x+b.w/2
				r.pts = []mermaidPoint{{sx, a.y + a.h}, {sx, lane}, {tx, lane}, {tx, b.y + b.h}}
				r.dir = "up"
				r.labelX, r.labelY = (sx+tx)/2-mermaidTextWidth(e.label, ls)/2, lane+size*0.2
			} else {
				right := b.x+b.w/2 >= a.x+a.w/2
				sx, sy, tx, ty := a.x+a.w, a.y+a.h/2, b.x, b.y+b.h/2
				if !right {
					sx, tx = a.x, b.x+b.w
				}
				r.dir = "right"
				if !right {
					r.dir = "left"
				}
				if abs32(ty-sy) < 0.5 {
					r.pts = []mermaidPoint{{sx, sy}, {tx, ty}}
					r.labelX, r.labelY = (sx+tx)/2-mermaidTextWidth(e.label, ls)/2, ty-ls-size*0.15
				} else {
					mx := (sx + tx) / 2
					r.pts = []mermaidPoint{{sx, sy}, {mx, sy}, {mx, ty}, {tx, ty}}
					r.labelX, r.labelY = mx+size*0.3, (sy+ty)/2-ls/2
				}
			}
		}
		return r
	}
	for _, e := range f.edges {
		f.routes = append(f.routes, route(e, f.nodes[e.from], f.nodes[e.to]))
	}
}

func (f *mermaidFlow) finish(size float32) {
	minX, minY, maxX, maxY := mermaidFlowExtent(f.nodes)
	ls := size * 0.82
	for _, r := range f.routes {
		for _, pt := range r.pts {
			minX, minY = min(minX, pt.x), min(minY, pt.y)
			maxX, maxY = max(maxX, pt.x), max(maxY, pt.y)
		}
		if r.label != "" {
			minX, minY = min(minX, r.labelX), min(minY, r.labelY)
			maxX, maxY = max(maxX, r.labelX+mermaidTextWidth(r.label, ls)), max(maxY, r.labelY+ls)
		}
	}
	pad := size * 1.5
	dx, dy := pad-minX, pad-minY
	for _, n := range f.nodes {
		n.x, n.y = n.x+dx, n.y+dy
	}
	for i := range f.routes {
		for j := range f.routes[i].pts {
			f.routes[i].pts[j].x += dx
			f.routes[i].pts[j].y += dy
		}
		f.routes[i].labelX += dx
		f.routes[i].labelY += dy
	}
	f.width, f.height = maxX-minX+2*pad, maxY-minY+2*pad
}

// ---------------------------------------------------------------------------
// Flowchart painting

func (f *mermaidFlow) paint(p *ui.Painter, r ui.Rect, fg, muted, bg ui.Color, size float32) {
	scale := min(1, min(r.W/f.width, r.H/f.height))
	if !(scale > 0) {
		return
	}
	xf := mermaidXform{ox: r.X + (r.W-f.width*scale)/2, oy: r.Y + (r.H-f.height*scale)/2, scale: scale}
	lineW := max(1, size*0.085*scale)
	arrowSize := max(4, size*0.42*scale)
	labelSize := size * 0.82 * scale
	p.Clip(r, 0, func() {
		for _, rt := range f.routes {
			w := lineW
			if rt.thick {
				w *= 1.8
			}
			for i := 0; i+1 < len(rt.pts); i++ {
				a, b := rt.pts[i], rt.pts[i+1]
				mermaidSeg(p, xf.x(a.x), xf.y(a.y), xf.x(b.x), xf.y(b.y), w, muted, rt.dashed, size*0.32*scale, size*0.22*scale)
			}
		}
		for _, n := range f.nodes {
			mermaidPaintFlowNode(p, n, xf, size, fg, bg)
		}
		for _, rt := range f.routes {
			if rt.arrow && len(rt.pts) > 0 {
				last := rt.pts[len(rt.pts)-1]
				mermaidArrow(p, xf.x(last.x), xf.y(last.y), rt.dir, arrowSize, muted)
			}
			if rt.label != "" {
				p.Text(xf.x(rt.labelX), xf.y(rt.labelY), rt.label, labelSize, muted)
			}
		}
	})
}

func mermaidPaintFlowNode(p *ui.Painter, n *mermaidNode, xf mermaidXform, size float32, fg, bg ui.Color) {
	b := xf.r(n.x, n.y, n.w, n.h)
	if n.shape == mermaidDiamond {
		fill := bg
		if fill.A == 0 {
			fill = fg.Alpha(0.12)
		}
		mermaidFillDiamond(p, b, fg)
		mermaidFillDiamond(p, ui.Rect{X: b.X + 2, Y: b.Y + 2, W: b.W - 4, H: b.H - 4}, fill)
	} else {
		radius := float32(0)
		switch n.shape {
		case mermaidRounded:
			radius = min(b.W, b.H) * 0.18
		case mermaidStadium:
			radius = b.H / 2
		case mermaidCircle:
			radius = min(b.W, b.H) / 2
		}
		mermaidPanel(p, b, radius, fg, bg)
	}
	if n.shape == mermaidSubroutine {
		inset := max(2, size*0.18*xf.scale)
		p.Line(b.X+inset, b.Y, b.X+inset, b.Y+b.H, 1.2, fg)
		p.Line(b.X+b.W-inset, b.Y, b.X+b.W-inset, b.Y+b.H, 1.2, fg)
	}
	tw, fs := mermaidFitText(n.label, b.W-4*size*0.3*xf.scale, size*xf.scale)
	p.Text(b.X+(b.W-tw)/2, b.Y+(b.H-max(fs, 5))/2, n.label, max(fs, 5), fg)
}

// ---------------------------------------------------------------------------
// Sequence diagram model and parser

type mermaidSeqPart struct {
	id, label string
	x, y      float32
	w, h, cx  float32
}

type mermaidSeqEvent struct {
	kind, from, to int
	text           string
	dashed, cross  bool
	notePos        int
	y              float32
	bx, by, bw, bh float32
	arm            float32
}

type mermaidSeqFrame struct {
	title                    string
	start, end, depth        int
	left, right, top, bottom float32
}

type mermaidSeq struct {
	parts         []*mermaidSeqPart
	events        []mermaidSeqEvent
	frames        []*mermaidSeqFrame
	byID          map[string]int
	width, height float32
	bottom        float32
}

func (s *mermaidSeq) part(id string) int {
	if id == "" {
		id = "?"
	}
	if i, ok := s.byID[id]; ok {
		return i
	}
	s.parts = append(s.parts, &mermaidSeqPart{id: id, label: id})
	s.byID[id] = len(s.parts) - 1
	return len(s.parts) - 1
}

func (s *mermaidSeq) messageCount() int {
	n := 0
	for _, e := range s.events {
		if e.kind == mermaidMessage {
			n++
		}
	}
	return n
}

func (s *mermaidSeq) noteCount() int {
	n := 0
	for _, e := range s.events {
		if e.kind == mermaidNote {
			n++
		}
	}
	return n
}

func mermaidSeqBlock(low string) string {
	for _, kw := range []string{"loop", "alt", "opt", "par", "critical", "break", "rect", "box"} {
		if low == kw || strings.HasPrefix(low, kw+" ") {
			return kw
		}
	}
	return ""
}

func parseMermaidSequence(src string) *mermaidSeq {
	s := &mermaidSeq{byID: map[string]int{}}
	var stack []int
	header := false
	for _, raw := range mermaidLines(src) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "```") {
			continue
		}
		low := strings.ToLower(line)
		if !header {
			header = true
			if strings.HasPrefix(low, "sequencediagram") {
				continue
			}
		}
		if kw := mermaidSeqBlock(low); kw != "" {
			title := mermaidLabel(strings.TrimSpace(line[len(kw):]))
			if title == "" {
				title = kw
			}
			s.frames = append(s.frames, &mermaidSeqFrame{title: title, start: len(s.events), depth: len(stack)})
			stack = append(stack, len(s.frames)-1)
			continue
		}
		switch {
		case strings.HasPrefix(low, "participant "), strings.HasPrefix(low, "actor "):
			s.parseParticipant(line)
		case strings.HasPrefix(low, "note "), low == "note":
			s.parseNote(line)
		case low == "end" || strings.HasPrefix(low, "end "):
			if n := len(stack); n > 0 {
				s.frames[stack[n-1]].end = len(s.events)
				stack = stack[:n-1]
			}
		case low == "autonumber" || strings.HasPrefix(low, "autonumber "),
			strings.HasPrefix(low, "title "), strings.HasPrefix(low, "acctitle"),
			strings.HasPrefix(low, "accdescr"), strings.HasPrefix(low, "activate "),
			strings.HasPrefix(low, "deactivate "), strings.HasPrefix(low, "destroy "),
			strings.HasPrefix(low, "create "), strings.HasPrefix(low, "links"),
			strings.HasPrefix(low, "link "), strings.HasPrefix(low, "properties"),
			strings.HasPrefix(low, "details"), low == "else", strings.HasPrefix(low, "else "),
			low == "and", strings.HasPrefix(low, "and "):
		default:
			s.parseMessage(line)
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		s.frames[stack[i]].end = len(s.events)
	}
	for _, fr := range s.frames {
		fr.end = max(fr.end, fr.start)
	}
	return s
}

func (s *mermaidSeq) parseParticipant(line string) {
	rest := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
	id, label := rest, rest
	if i := strings.Index(strings.ToLower(rest), " as "); i >= 0 {
		id, label = rest[:i], rest[i+4:]
	}
	id, label = mermaidLabel(id), mermaidLabel(label)
	if id != "" {
		i := s.part(id)
		if label != "" {
			s.parts[i].label = label
		}
	}
}

func (s *mermaidSeq) parseMessage(line string) {
	left, text := line, ""
	if i := strings.Index(line, ":"); i >= 0 {
		left, text = line[:i], strings.TrimSpace(line[i+1:])
	}
	left = strings.TrimSpace(left)
	for _, tok := range []string{"-->>", "->>", "-->", "->", "--x", "-x", "--)", "-)"} {
		i := strings.Index(left, tok)
		if i < 0 {
			continue
		}
		from, to := mermaidLabel(strings.TrimSpace(left[:i])), mermaidLabel(strings.TrimSpace(left[i+len(tok):]))
		if from == "" || to == "" {
			return
		}
		s.events = append(s.events, mermaidSeqEvent{kind: mermaidMessage, from: s.part(from), to: s.part(to), text: text,
			dashed: strings.HasPrefix(tok, "--"), cross: strings.Contains(tok, "x")})
		return
	}
}

func (s *mermaidSeq) parseNote(line string) {
	rest, pos := strings.TrimSpace(line[len("note"):]), mermaidNoteOver
	switch lr := strings.ToLower(rest); {
	case strings.HasPrefix(lr, "over "):
		rest = strings.TrimSpace(rest[5:])
	case strings.HasPrefix(lr, "right of "):
		rest, pos = strings.TrimSpace(rest[9:]), mermaidNoteRight
	case strings.HasPrefix(lr, "left of "):
		rest, pos = strings.TrimSpace(rest[8:]), mermaidNoteLeft
	}
	names, text := rest, ""
	if i := strings.Index(rest, ":"); i >= 0 {
		names, text = rest[:i], strings.TrimSpace(rest[i+1:])
	}
	var ids []string
	for _, raw := range strings.Split(names, ",") {
		if id := mermaidLabel(raw); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	from := s.part(ids[0])
	to := from
	if len(ids) > 1 {
		to = s.part(ids[1])
	}
	s.events = append(s.events, mermaidSeqEvent{kind: mermaidNote, from: from, to: to, text: text, notePos: pos})
}

// ---------------------------------------------------------------------------
// Sequence layout

func (s *mermaidSeq) layout(size float32) {
	if len(s.parts) == 0 && len(s.events) == 0 {
		s.width, s.height = 0, 0
		return
	}
	partH := size * 1.9
	x := float32(0)
	for _, pt := range s.parts {
		pt.w = max(size*3.2, mermaidTextWidth(pt.label, size)+size*1.7)
		pt.h, pt.x, pt.cx = partH, x, x+pt.w/2
		x += pt.w + size*1.5
	}
	rowH := size * 2.2
	y := partH + size*2.4
	extraBefore, extraAfter := make([]float32, len(s.events)), make([]float32, len(s.events))
	startCount, endCount := make([]int, len(s.events)), make([]int, len(s.events))
	for _, fr := range s.frames {
		if fr.start < len(s.events) {
			extraBefore[fr.start] += size * 1.6
			startCount[fr.start]++
			if fr.end > fr.start {
				extraAfter[fr.end-1] += size * 0.7
				endCount[fr.end-1]++
			}
		}
	}
	for i := range s.events {
		y += extraBefore[i]
		s.events[i].y = y + rowH/2
		y += rowH + extraAfter[i]
	}
	s.bottom = y + size*0.8
	labelSize := size * 0.82
	for i := range s.events {
		e := &s.events[i]
		if e.kind == mermaidNote {
			w := max(size*3, mermaidTextWidth(e.text, labelSize)+size*1.4)
			h := size * 1.8
			cx := s.parts[e.from].cx
			if e.from != e.to {
				cx = (s.parts[e.from].cx + s.parts[e.to].cx) / 2
			}
			if e.notePos == mermaidNoteOver && e.from != e.to {
				w = max(w, abs32(s.parts[e.from].cx-s.parts[e.to].cx)+size*1.6)
			}
			switch e.notePos {
			case mermaidNoteLeft:
				e.bx = s.parts[e.from].cx - w - size*0.9
			case mermaidNoteRight:
				e.bx = s.parts[e.from].cx + size*0.9
			default:
				e.bx = cx - w/2
			}
			e.by, e.bw, e.bh = e.y-h/2, w, h
			continue
		}
		e.bw, e.bh = mermaidTextWidth(e.text, labelSize), labelSize
		mid := (s.parts[e.from].cx + s.parts[e.to].cx) / 2
		if e.from == e.to {
			e.arm = size * 2.6
			mid = s.parts[e.from].cx + e.arm/2
		}
		e.bx, e.by = mid-e.bw/2, e.y-labelSize-size*0.2
	}
	minCx, maxCx := float32(0), float32(0)
	if len(s.parts) > 0 {
		minCx, maxCx = s.parts[0].cx, s.parts[len(s.parts)-1].cx
	}
	for _, fr := range s.frames {
		inset := float32(fr.depth) * size * 0.5
		fr.left, fr.right = minCx-size*1.3+inset, maxCx+size*1.3-inset
		fr.right = max(fr.right, fr.left+size*2.5)
		if fr.start < len(s.events) {
			rank := 0
			for _, o := range s.frames {
				if o.start == fr.start && o.depth < fr.depth {
					rank++
				}
			}
			fr.top = s.events[fr.start].y - rowH/2 - size*1.6*float32(startCount[fr.start]-rank)
		} else {
			fr.top = y - size*0.4
		}
		fr.bottom = fr.top + rowH*0.6
		if fr.end > fr.start {
			last := fr.end - 1
			rank := 0
			for _, o := range s.frames {
				if o.end == fr.end && o.end > o.start && o.depth < fr.depth {
					rank++
				}
			}
			fr.bottom = s.events[last].y + rowH/2 + size*0.4 + size*0.7*float32(endCount[last]-1-rank)
		}
		fr.bottom = max(fr.bottom, fr.top+size*1.8)
	}
	minX, minY, maxX, maxY := float32(0), float32(0), float32(0), s.bottom
	for _, pt := range s.parts {
		minX, maxX = min(minX, pt.x), max(maxX, pt.x+pt.w)
	}
	for _, e := range s.events {
		minX, minY = min(minX, e.bx), min(minY, e.by)
		maxX, maxY = max(maxX, e.bx+e.bw), max(maxY, e.by+e.bh)
		if e.kind == mermaidMessage && e.from == e.to {
			maxX = max(maxX, s.parts[e.from].cx+e.arm)
		}
	}
	for _, fr := range s.frames {
		minX, minY = min(minX, fr.left), min(minY, fr.top)
		maxX, maxY = max(maxX, fr.right), max(maxY, fr.bottom)
	}
	pad := size * 1.4
	dx, dy := pad-minX, pad-minY
	for _, pt := range s.parts {
		pt.x, pt.cx, pt.y = pt.x+dx, pt.cx+dx, pt.y+dy
	}
	for i := range s.events {
		s.events[i].y, s.events[i].bx, s.events[i].by = s.events[i].y+dy, s.events[i].bx+dx, s.events[i].by+dy
	}
	for _, fr := range s.frames {
		fr.left, fr.right, fr.top, fr.bottom = fr.left+dx, fr.right+dx, fr.top+dy, fr.bottom+dy
	}
	s.bottom += dy
	s.width, s.height = maxX-minX+2*pad, maxY-minY+2*pad
}

// ---------------------------------------------------------------------------
// Sequence painting

func (s *mermaidSeq) paint(p *ui.Painter, r ui.Rect, fg, muted, bg ui.Color, size float32) {
	scale := min(1, min(r.W/s.width, r.H/s.height))
	if !(scale > 0) {
		return
	}
	xf := mermaidXform{ox: r.X + (r.W-s.width*scale)/2, oy: r.Y + (r.H-s.height*scale)/2, scale: scale}
	lineW := max(1, size*0.07*scale)
	arrowSize := max(4, size*0.4*scale)
	labelSize := size * 0.82 * scale
	dash, gap := max(1, size*0.3*scale), max(1, size*0.22*scale)
	p.Clip(r, 0, func() {
		for _, pt := range s.parts {
			lx := xf.x(pt.cx)
			mermaidSeg(p, lx, xf.y(pt.y+pt.h+size*0.2), lx, xf.y(s.bottom-size*0.2), lineW, muted, true, dash, gap)
		}
		for _, fr := range s.frames {
			mermaidOutline(p, ui.Rect{X: xf.x(fr.left), Y: xf.y(fr.top), W: (fr.right - fr.left) * scale, H: (fr.bottom - fr.top) * scale}, muted, lineW)
		}
		for i := range s.events {
			e := &s.events[i]
			if e.kind != mermaidMessage {
				continue
			}
			x1, y, x2 := xf.x(s.parts[e.from].cx), xf.y(e.y), xf.x(s.parts[e.to].cx)
			if e.from == e.to {
				arm, y0, y1 := e.arm*scale, y-size*0.5*scale, y+size*0.5*scale
				mermaidSeg(p, x1, y0, x1+arm, y0, lineW, muted, e.dashed, dash, gap)
				mermaidSeg(p, x1+arm, y0, x1+arm, y1, lineW, muted, e.dashed, dash, gap)
				mermaidSeg(p, x1+arm, y1, x1, y1, lineW, muted, e.dashed, dash, gap)
				mermaidArrow(p, x1, y1, "left", arrowSize, muted)
				continue
			}
			mermaidSeg(p, x1, y, x2, y, lineW, muted, e.dashed, dash, gap)
			dir := "right"
			if x2 < x1 {
				dir = "left"
			}
			mermaidArrow(p, x2, y, dir, arrowSize, muted)
		}
		for _, pt := range s.parts {
			b := xf.r(pt.x, pt.y, pt.w, pt.h)
			mermaidPanel(p, b, size*0.35*scale, fg, bg)
			tw, fs := mermaidFitText(pt.label, b.W-size*0.5*scale, size*scale)
			p.Text(b.X+(b.W-tw)/2, b.Y+(b.H-max(fs, 5))/2, pt.label, max(fs, 5), fg)
		}
		for _, e := range s.events {
			if e.kind != mermaidNote {
				continue
			}
			b := xf.r(e.bx, e.by, e.bw, e.bh)
			mermaidPanel(p, b, size*0.25*scale, muted, bg)
			tw, fs := mermaidFitText(e.text, b.W-size*0.8*scale, size*0.82*scale)
			fs = max(fs, 5)
			p.Text(b.X+(b.W-tw)/2, b.Y+(b.H-fs)/2, e.text, fs, fg)
		}
		for _, e := range s.events {
			if e.kind == mermaidMessage && e.text != "" {
				p.Text(xf.x(e.bx), xf.y(e.by), e.text, labelSize, fg)
			}
		}
		for _, fr := range s.frames {
			fs := max(size*0.78*scale, 5)
			tx, ty := xf.x(fr.left)+max(2, size*0.45*scale), xf.y(fr.top)+max(1, size*0.2*scale)
			if bg.A > 0 {
				p.Fill(ui.Rect{X: tx - 1, Y: ty - 1, W: mermaidTextWidth(fr.title, fs) + 2, H: fs}, bg, 0)
			}
			p.Text(tx, ty, fr.title, fs, muted)
		}
	})
}
