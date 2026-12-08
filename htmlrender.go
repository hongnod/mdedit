package mdedit

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// htmlRenderer draws a parsed htmlDoc with native mygo elements. Inline
// content becomes one read-only richText per block (so CSS colors, sizes,
// weights and decorations paint per run), and block content becomes columns,
// rows, native tables and images.
type htmlRenderer struct {
	e        *Editor
	c        *ui.Context
	t        *ui.Theme
	theme    *Theme
	sheet    *cssSheet
	width    float32
	base     ui.Font
	rootSize float32
	// hideAccess hides text fragments from assistive technology, for a table
	// cell whose own label already carries their text.
	hideAccess bool
}

// htmlView renders one HTML block. The original raw HTML stays on the block
// for Markdown round-trip.
func (e *Editor) htmlView(c *ui.Context, b *block) ui.Element {
	if b.html == nil {
		b.html = parseHTMLDoc(b.raw)
	}
	t := c.Theme()
	w, _ := c.Size()
	width := w - 80
	if width < 160 {
		width = 160
	}
	sheet := e.htmlSheet
	if sheet == nil {
		sheet = b.html.sheet
	}
	r := &htmlRenderer{
		e: e, c: c, t: t, theme: e.theme, sheet: sheet,
		width: width, base: e.theme.Body, rootSize: e.theme.Body.Size,
	}
	root := r.styleDoc(b.html)
	col := ui.Column(c).FillWidth().Gap(6).Role(ui.RoleRegion).Label(e.strings.HTML).
		Description(e.blockPosition(b)).Focusable().FocusRing(true)
	col.Children(func() {
		if len(b.html.nodes) == 0 {
			// A block holding only <style> (or an empty element) has no
			// body content; name its rules instead of showing CSS as text.
			if own := b.html.sheet; own != nil && len(own.rules) > 0 {
				ui.Text(c, "CSS 样式表 · "+itoa(len(own.rules))+" 条规则").
					TextColor(t.TextMuted).Role(ui.RoleText).Label("CSS 样式表")
			} else if !b.html.semantic && strings.TrimSpace(b.raw) != "" {
				ui.Text(c, strings.TrimSpace(b.raw)).Font("monospace").TextColor(t.TextMuted)
			}
			return
		}
		r.flow(b.html.nodes, root)
	})
	if col.Focused() {
		e.focus = b
	}
	if e.focusWanted == b {
		col.Focus()
		e.focusWanted = nil
	}
	return col
}

// styleDoc resolves the document's styles, including rules that target body,
// and returns the style the body's children inherit.
func (r *htmlRenderer) styleDoc(doc *htmlDoc) htmlStyle {
	root := r.rootStyle()
	var chain []*htmlNode
	if doc.host != nil {
		chain = []*htmlNode{doc.host}
		root = r.computeStyle(doc.host, root, chain)
	}
	r.styleTree(doc.nodes, root, chain)
	return root
}

// rootStyle is the style of the body of an HTML block.
func (r *htmlRenderer) rootStyle() htmlStyle {
	return htmlStyle{color: r.t.Text, size: r.theme.Body.Size, weight: 400, align: ui.Start}
}

// styleTree resolves every node's style top-down.
func (r *htmlRenderer) styleTree(nodes []*htmlNode, parent htmlStyle, chain []*htmlNode) {
	for _, n := range nodes {
		own := append(append([]*htmlNode(nil), chain...), n)
		st := r.computeStyle(n, parent, own)
		n.style = st
		childParent := st
		if isHTMLBlockTag(n.tag) {
			// A block paints its own background as a box; its children
			// must not paint it again behind each run.
			childParent.bg, childParent.hasBg = ui.Color{}, false
		}
		r.styleTree(n.children, childParent, own)
	}
}

// computeStyle applies inherited values, the tag's defaults and then the
// matching stylesheet rules and the node's inline style.
func (r *htmlRenderer) computeStyle(n *htmlNode, parent htmlStyle, chain []*htmlNode) htmlStyle {
	st := parent
	if isHTMLBlockTag(n.tag) {
		st.bg, st.hasBg = ui.Color{}, false
	}
	st.hidden = false
	if n.tag == "#text" {
		return st
	}
	parentSize := parent.size

	// User-agent defaults. Author CSS may override any of them below.
	switch n.tag {
	case "a":
		st.color = r.t.Accent
		st.underline = true
	case "strong", "b":
		st.weight = 700
	case "em", "i", "cite", "dfn", "var":
		st.italic = true
	case "u", "ins", "abbr":
		st.underline = true
	case "s", "del", "strike":
		st.strike = true
	case "code", "kbd", "samp", "tt":
		st.mono, st.code = true, true
		st.size = parentSize * 0.9
		st.hasBg = false
	case "pre":
		st.mono, st.code = true, true
		st.size = r.theme.Mono.Size
	case "mark":
		st.bg, st.hasBg = markedBackground, true
	case "small":
		st.size = parentSize * 0.875
	case "sup":
		st.size, st.shift = parentSize*0.75, parentSize*0.34
	case "sub":
		st.size, st.shift = parentSize*0.75, -parentSize*0.18
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(n.tag[1] - '0')
		st.size = r.theme.heading(level)
		st.weight = 700
	case "th":
		st.weight = 700
		st.bg, st.hasBg = r.t.Surface, true
	case "figcaption":
		st.color = r.t.TextMuted
		st.size = parentSize * 0.9
	case "blockquote":
		st.color = r.t.TextMuted
	case "center":
		st.align = ui.Center
	}

	// Stylesheet rules, in specificity then source order, then the inline
	// style, which wins over any selector.
	if r.sheet != nil {
		type match struct {
			rule cssRule
			sel  int
		}
		var matches []match
		for _, rule := range r.sheet.rules {
			for i, sel := range rule.sels {
				if sel.matches(n, chain) {
					matches = append(matches, match{rule: rule, sel: i})
					break
				}
			}
		}
		// Insertion sort keeps this small and stable: specificity first,
		// then source order.
		for i := 1; i < len(matches); i++ {
			for j := i; j > 0; j-- {
				a, b := matches[j-1].rule, matches[j].rule
				if a.spec < b.spec || (a.spec == b.spec && a.order <= b.order) {
					break
				}
				matches[j-1], matches[j] = matches[j], matches[j-1]
			}
		}
		for _, m := range matches {
			r.applyCSS(&st, m.rule.style, parentSize)
		}
	}
	if inline := parseCSSDecls(n.attr("style")); !inline.empty() {
		r.applyCSS(&st, inline, parentSize)
	}
	if n.attr("hidden") != "" || strings.EqualFold(n.attr("aria-hidden"), "true") {
		st.hidden = true
	}
	return st
}

func (r *htmlRenderer) applyCSS(st *htmlStyle, d cssStyle, parentSize float32) {
	if d.setColor && !d.color.current {
		st.color = d.color.c
	}
	if d.setBg {
		if d.bg.current {
			st.bg = st.color
		} else {
			st.bg = d.bg.c
		}
		st.hasBg = true
	}
	if d.setSize {
		st.size = d.size.resolve(parentSize, r.rootSize)
	}
	if d.setW {
		st.weight = d.weight
	}
	if d.italic != 0 {
		st.italic = d.italic > 0
	}
	if d.underline != 0 {
		st.underline = d.underline > 0
	}
	if d.strike != 0 {
		st.strike = d.strike > 0
	}
	if d.setAlign {
		st.align = d.align
	}
	if d.mono != 0 {
		st.mono = d.mono > 0
	}
	if d.none {
		st.hidden = true
	}
}

// ---- flow ----

// flow draws a sequence of nodes: runs of inline content become one text
// fragment, and block nodes become their own elements.
func (r *htmlRenderer) flow(nodes []*htmlNode, parent htmlStyle) {
	var inline []*htmlNode
	flush := func() {
		if len(inline) == 0 {
			return
		}
		rt := r.inlineRT(inline, parent)
		inline = nil
		r.appendFragment(rt, parent)
	}
	for _, n := range nodes {
		if n.style.hidden {
			continue
		}
		if n.tag == "img" && len(inline) == 0 &&
			(indexIsBlockBoundary(nodes, n)) {
			// A standalone image is a block: it can be painted by the image
			// host and named for assistive technology.
			r.image(n)
			continue
		}
		if isHTMLBlockTag(n.tag) {
			flush()
			r.block(n)
			continue
		}
		inline = append(inline, n)
	}
	flush()
}

// indexIsBlockBoundary reports whether n is alone among inline nodes, as an
// image in a figure or a paragraph of its own.
func indexIsBlockBoundary(nodes []*htmlNode, target *htmlNode) bool {
	for i, n := range nodes {
		if n != target {
			continue
		}
		before := i == 0 || isHTMLBlockTag(nodes[i-1].tag)
		after := i+1 == len(nodes) || isHTMLBlockTag(nodes[i+1].tag)
		return before && after
	}
	return false
}

// inlineRT builds a read-only rich text from inline nodes.
func (r *htmlRenderer) inlineRT(nodes []*htmlNode, parent htmlStyle) *richText {
	var out htmlInline
	for _, n := range nodes {
		r.collect(n, &out, "")
	}
	text, attrs := trimInline(out.text, out.attrs)
	rt := &richText{
		font: r.base, color: r.t.Text, link: r.t.Accent,
		codeBg: r.t.Surface, selCol: r.t.Selection,
		text: text, attrs: attrs,
		align: parent.align, width: r.width,
		static: true, readOnly: true, role: ui.RoleText,
	}
	rt.caret, rt.anchor = len(text), len(text)
	rt.accessLabel = inlinePlain(text, attrs)
	rt.accessDesc = inlineLinks(attrs)
	rt.accessHidden = r.hideAccess
	return rt
}

// appendFragment draws a text fragment, with a background box when the
// fragment's style asks for one.
func (r *htmlRenderer) appendFragment(rt *richText, st htmlStyle) {
	if rt == nil || len(rt.text) == 0 {
		return
	}
	if strings.TrimSpace(rt.String()) == "" && !hasObject(rt) {
		return
	}
	if st.hasBg {
		ui.Box(r.c).FillWidth().Background(st.bg).Padding(2, 4).Children(func() {
			rt.view(r.c, 0)
		})
		return
	}
	rt.view(r.c, 0)
}

func hasObject(rt *richText) bool {
	for _, a := range rt.attrs {
		if a.image != "" || a.math != "" {
			return true
		}
	}
	return false
}

// htmlInline accumulates styled runes.
type htmlInline struct {
	text  []rune
	attrs []*attr
}

func (o *htmlInline) add(ch rune, a attr) {
	o.text = append(o.text, ch)
	o.attrs = append(o.attrs, &a)
}

func (o *htmlInline) addString(s string, a attr) {
	for _, ch := range s {
		o.add(ch, a)
	}
}

// collect walks an inline subtree into runs.
func (r *htmlRenderer) collect(n *htmlNode, out *htmlInline, link string) {
	st := n.style
	if st.hidden {
		return
	}
	switch n.tag {
	case "#text":
		out.addString(n.text, htmlAttr(st, link))
	case "br":
		out.add('\n', htmlAttr(st, link))
	case "wbr":
		return
	case "img":
		a := htmlAttr(st, link)
		a.image = strings.TrimSpace(n.attr("src"))
		a.alt = strings.TrimSpace(n.attr("alt"))
		if a.image == "" || !safeHref(a.image) {
			// No source: show the alt in its place.
			out.addString("["+a.alt+"]", with(a, func(x *attr) { x.image, x.alt = "", "" }))
			return
		}
		out.add('\uFFFC', a)
	case "q":
		out.add('“', htmlAttr(st, link))
		for _, c := range n.children {
			r.collect(c, out, link)
		}
		out.add('”', htmlAttr(st, link))
	case "a":
		if href := strings.TrimSpace(n.attr("href")); href != "" && safeHref(href) {
			link = href
		}
		for _, c := range n.children {
			r.collect(c, out, link)
		}
	default:
		for _, c := range n.children {
			r.collect(c, out, link)
		}
	}
}

// htmlAttr is the run style of a computed HTML style.
func htmlAttr(st htmlStyle, link string) attr {
	a := attr{
		bold: st.weight >= 600, italic: st.italic, underline: st.underline,
		strike: st.strike, code: st.code, mono: st.mono,
		color: st.color, size: st.size, shift: st.shift, link: link,
	}
	if st.hasBg {
		a.bg = st.bg
	}
	return a
}

// trimInline removes leading and trailing whitespace runs.
func trimInline(text []rune, attrs []*attr) ([]rune, []*attr) {
	start, end := 0, len(text)
	for start < end && isHTMLSpace(text[start]) {
		start++
	}
	for end > start && isHTMLSpace(text[end-1]) {
		end--
	}
	return text[start:end], attrs[start:end]
}

func isHTMLSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f'
}

// inlinePlain is the readable text of runs, with objects named by their alt.
func inlinePlain(text []rune, attrs []*attr) string {
	var b strings.Builder
	for i, ch := range text {
		if ch == '\uFFFC' {
			a := attrs[i]
			switch {
			case a.image != "" && a.alt != "":
				b.WriteString(a.alt)
			case a.image != "":
				b.WriteString("[图片]")
			case a.math != "":
				b.WriteString(a.math)
			}
			continue
		}
		b.WriteRune(ch)
	}
	return strings.TrimSpace(b.String())
}

// inlineLinks describes the targets of the runs' links, once each.
func inlineLinks(attrs []*attr) string {
	var seen []string
	for _, a := range attrs {
		if a.link == "" {
			continue
		}
		dup := false
		for _, s := range seen {
			if s == a.link {
				dup = true
				break
			}
		}
		if !dup {
			seen = append(seen, a.link)
		}
	}
	if len(seen) == 0 {
		return ""
	}
	return "链接：" + strings.Join(seen, "，")
}

// ---- block nodes ----

func (r *htmlRenderer) block(n *htmlNode) {
	st := n.style
	if st.hidden {
		return
	}
	switch n.tag {
	case "p", "div", "section", "article", "aside", "header", "footer", "main",
		"nav", "address", "fieldset", "hgroup", "center":
		r.container(n)
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.heading(n)
	case "blockquote":
		r.blockquote(n)
	case "pre":
		r.codeBlock(n)
	case "ul", "ol":
		r.list(n, n.tag == "ol")
	case "li":
		r.orphanItem(n)
	case "table":
		r.table(n)
	case "hr":
		ui.Box(r.c).Height(1).FillWidth().Margin(6, 0).Background(r.t.Border).Role(ui.RoleSeparator)
	case "img":
		r.image(n)
	case "figure":
		ui.Column(r.c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			r.flow(n.children, st)
		})
	case "figcaption":
		r.caption(n)
	case "caption":
		rt := r.inlineRT(n.children, n.style)
		rt.align = ui.Center
		r.appendFragment(rt, n.style)
	case "details":
		r.details(n)
	case "summary":
		r.caption(n)
	case "dl":
		r.flow(n.children, st)
	case "dt":
		r.definitionTerm(n)
	case "dd":
		ui.Box(r.c).FillWidth().Padding(0, 18).Children(func() {
			r.flow(n.children, st)
		})
	case "tr", "td", "th", "thead", "tbody", "tfoot":
		r.flow(n.children, st)
	case "br":
		r.appendFragment(r.inlineRT([]*htmlNode{n}, st), st)
	default:
		r.flow(n.children, st)
	}
}

func (r *htmlRenderer) container(n *htmlNode) {
	st := n.style
	if st.hasBg {
		ui.Box(r.c).FillWidth().Background(st.bg).Padding(4, 8).Children(func() {
			r.flow(n.children, st)
		})
		return
	}
	r.flow(n.children, st)
}

func (r *htmlRenderer) heading(n *htmlNode) {
	st := n.style
	rt := r.inlineRT(n.children, st)
	rt.font = ui.Font{Size: st.size, LineHeight: 1.3, Weight: 700}
	rt.role = ui.RoleHeading
	rt.accessLevel = int(n.tag[1] - '0')
	if strings.TrimSpace(rt.String()) == "" {
		return
	}
	r.appendFragment(rt, st)
}

func (r *htmlRenderer) caption(n *htmlNode) {
	st := n.style
	rt := r.inlineRT(n.children, st)
	if n.tag == "summary" {
		rt.weightRuns(700)
		rt.font.Weight = 700
	}
	rt.align = st.align
	r.appendFragment(rt, st)
}

// weightRuns makes every run bold, for summary and dt.
func (t *richText) weightRuns(w int) {
	for i := range t.attrs {
		v := *t.attrs[i]
		v.bold = w >= 600
		t.attrs[i] = &v
	}
	t.invalidate()
}

func (r *htmlRenderer) definitionTerm(n *htmlNode) {
	rt := r.inlineRT(n.children, n.style)
	rt.weightRuns(700)
	rt.font.Weight = 700
	r.appendFragment(rt, n.style)
}

func (r *htmlRenderer) blockquote(n *htmlNode) {
	st := n.style
	ui.Row(r.c).FillWidth().Children(func() {
		ui.Box(r.c).Width(3).FillHeight().Background(r.t.Border)
		ui.Column(r.c).Grow(1).Padding(0, 12).Children(func() {
			r.flow(n.children, st)
		})
	})
}

func (r *htmlRenderer) codeBlock(n *htmlNode) {
	code := strings.TrimRight(n.textContent(), "\n")
	if code == "" {
		return
	}
	rt := &richText{
		font: r.theme.Mono, color: r.t.Text, selCol: r.t.Selection,
		static: true, readOnly: true, role: ui.RoleText,
		plain: true, width: r.width - 24,
	}
	rt.replaceAll(code, func(int) attr { return attr{} })
	rt.caret, rt.anchor = len(rt.text), len(rt.text)
	rt.accessLabel = code
	ui.Box(r.c).FillWidth().Background(r.t.Surface).Padding(6, 10).Children(func() {
		rt.view(r.c, 0)
	})
}

func (r *htmlRenderer) list(n *htmlNode, ordered bool) {
	items := make([]*htmlNode, 0, len(n.children))
	for _, c := range n.children {
		if c.tag == "li" && !c.style.hidden {
			items = append(items, c)
		}
	}
	if len(items) == 0 {
		r.flow(n.children, n.style)
		return
	}
	start := 1
	if s := strings.TrimSpace(n.attr("start")); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			start = v
		}
	}
	sub := *r
	sub.width = max(80, r.width-28)
	ui.Column(r.c).FillWidth().Gap(3).Role(ui.RoleList).Children(func() {
		for i, li := range items {
			marker := "•"
			if ordered {
				marker = strconv.Itoa(start+i) + "."
			}
			item := sub
			row := ui.Row(r.c).FillWidth().Role(ui.RoleListItem).PositionInSet(i+1, len(items))
			if !li.hasBlockChild() {
				// The item's label carries its text; hide the duplicate
				// text fragment from the accessibility tree.
				item.hideAccess = true
				row = row.Label(strings.TrimSpace(li.textContent()))
			}
			row.Children(func() {
				ui.Box(r.c).Width(26).Height(24).AlignSelf(ui.Start).Draw(func(p *ui.Painter, rect ui.Rect) {
					p.Text(rect.X, rect.Y+1, marker, li.style.size, r.t.TextMuted)
				})
				ui.Column(r.c).Grow(1).Children(func() {
					item.flow(li.children, li.style)
				})
			})
		}
	})
}

func (r *htmlRenderer) orphanItem(n *htmlNode) {
	ui.Row(r.c).FillWidth().Role(ui.RoleListItem).PositionInSet(1, 1).Children(func() {
		ui.Box(r.c).Width(26).Height(24).AlignSelf(ui.Start).Draw(func(p *ui.Painter, rect ui.Rect) {
			p.Text(rect.X, rect.Y+1, "•", n.style.size, r.t.TextMuted)
		})
		ui.Column(r.c).Grow(1).Children(func() {
			r.flow(n.children, n.style)
		})
	})
}

func (r *htmlRenderer) table(n *htmlNode) {
	var rows []*htmlNode
	var walk func(*htmlNode)
	walk = func(x *htmlNode) {
		if x.tag == "tr" {
			rows = append(rows, x)
			return
		}
		for _, c := range x.children {
			walk(c)
		}
	}
	walk(n)
	if len(rows) == 0 {
		r.flow(n.children, n.style)
		return
	}
	cols := 0
	for _, row := range rows {
		if n := len(tableCells(row)); n > cols {
			cols = n
		}
	}
	if cols == 0 {
		return
	}
	cellWidth := (r.width - float32(cols-1)) / float32(cols)
	if cellWidth < 60 {
		cellWidth = 60
	}
	sub := *r
	sub.width = max(40, cellWidth-14)
	sub.hideAccess = true
	var caption *htmlNode
	for _, c := range n.children {
		if c.tag == "caption" {
			caption = c
			break
		}
	}
	ui.Column(r.c).FillWidth().Gap(4).Children(func() {
		if caption != nil {
			rt := r.inlineRT(caption.children, caption.style)
			rt.align = ui.Center
			rt.color = r.t.TextMuted
			r.appendFragment(rt, caption.style)
		}
		ui.Column(r.c).FillWidth().Role(ui.RoleTable).RowCount(len(rows)).ColumnCount(cols).Children(func() {
			for ri, row := range rows {
				cells := tableCells(row)
				ui.Row(r.c).FillWidth().Role(ui.RoleRow).RowIndex(ri + 1).Children(func() {
					for ci := 0; ci < cols; ci++ {
						var cell *htmlNode
						if ci < len(cells) {
							cell = cells[ci]
						}
						header := cell != nil && cell.tag == "th"
						box := ui.Box(r.c).Grow(1).BorderWidth(1).BorderColor(r.t.Border).Padding(3, 5)
						if header {
							box = box.Background(r.t.Surface)
						}
						role := ui.RoleCell
						if header {
							role = ui.RoleColumnHeader
						}
						box = box.Role(role).RowIndex(ri + 1).ColumnIndex(ci + 1)
						if cell != nil {
							if label := strings.TrimSpace(cell.textContent()); label != "" {
								box = box.Label(label)
							}
						}
						box.Children(func() {
							if cell == nil {
								return
							}
							sub.flow(cell.children, cell.style)
						})
					}
				})
			}
		})
	})
}

func tableCells(row *htmlNode) []*htmlNode {
	var out []*htmlNode
	for _, c := range row.children {
		if c.tag == "td" || c.tag == "th" {
			out = append(out, c)
		}
	}
	return out
}

func (r *htmlRenderer) image(n *htmlNode) {
	src := strings.TrimSpace(n.attr("src"))
	alt := strings.TrimSpace(n.attr("alt"))
	if alt == "" {
		alt = r.e.strings.Image
	}
	if src == "" || !safeHref(src) {
		el := ui.Text(r.c, "["+alt+"]").TextColor(r.t.TextMuted).Role(ui.RoleImage).Label(alt)
		if r.hideAccess {
			el = el.AccessHidden(true)
		}
		return
	}
	bmp := r.e.imageBitmap(r.c, src)
	if bmp == nil {
		el := ui.Text(r.c, "["+alt+"]").TextColor(r.t.TextMuted).Role(ui.RoleImage).Label(alt)
		if r.hideAccess {
			el = el.AccessHidden(true)
		}
		return
	}
	img := ui.Image(r.c, bmp).Fit(ui.Contain).MaxWidth(min(680, r.width)).MaxHeight(480).
		Role(ui.RoleImage).Label(alt)
	if r.hideAccess {
		img = img.AccessHidden(true)
	}
}

func (r *htmlRenderer) details(n *htmlNode) {
	st := n.style
	var summary *htmlNode
	var rest []*htmlNode
	for _, c := range n.children {
		if c.tag == "summary" && summary == nil {
			summary = c
			continue
		}
		rest = append(rest, c)
	}
	ui.Column(r.c).FillWidth().Gap(4).Role(ui.RoleGroup).Children(func() {
		if summary != nil {
			ui.Row(r.c).Gap(6).Children(func() {
				ui.Text(r.c, "▾").TextColor(r.t.TextMuted).AccessHidden(true)
				r.caption(summary)
			})
		}
		r.flow(rest, st)
	})
}

// markedBackground is the highlight behind <mark> and CSS backgrounds that
// ask for one.
var markedBackground = ui.RGBA(250, 204, 21, 0.35)
