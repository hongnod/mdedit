package mdedit

// Math layout: TeX's boxes and glue, in DIPs, as paint operations relative to a
// baseline. Every atom is shaped at its real size, so advances are the glyphs'
// own; the boxes only add what TeX adds — thin/medium/thick spaces between
// atom classes, raised and lowered scripts, a rule in the middle of a
// fraction, a radical that grows with its body, and delimiters drawn as
// curves that stretch to whatever they enclose.

import (
	"math"
	"strings"
	"unicode"
)

// mathCtx is the size and style a formula is laid out in. Inline formulas are
// set in text style: fractions and big operators come out smaller, and a big
// operator keeps its limits beside it instead of above and below, so a formula
// inside a sentence does not lift the line it is on.
type mathCtx struct {
	size   float32
	inline bool
}

// at is the same style at another size, as a fraction sets its parts smaller.
func (c mathCtx) at(size float32) mathCtx {
	c.size = size
	return c
}

// ---------------------------------------------------------------------------
// Boxes and paint operations

type mtOpKind int

const (
	mtOpRun    mtOpKind = iota // shaped glyphs, drawn on the baseline
	mtOpRule                   // a filled rectangle
	mtOpStroke                 // a stroked polyline
	mtOpDisc                   // a filled circle, for an accent's dot
)

type mtOp struct {
	kind  mtOpKind
	x, y  float32 // left edge, or start of a stroke, from the box's left and baseline
	w, h  float32 // rule extent, below y
	run   *mathRun
	pts   [][2]float32 // stroke points, box-relative
	width float32      // stroke width
}

type mtBox struct {
	w, asc, desc float32
	ops          []mtOp
}

func (b mtBox) empty() bool { return b.w <= 0 && b.asc+b.desc <= 0 }

// mtAppend places src inside dst at (dx, dy), below/right of the baseline.
func mtAppend(dst *mtBox, src mtBox, dx, dy float32) {
	for _, op := range src.ops {
		op.x, op.y = op.x+dx, op.y+dy
		if op.kind == mtOpStroke {
			pts := make([][2]float32, len(op.pts))
			for i, p := range op.pts {
				pts[i] = [2]float32{p[0] + dx, p[1] + dy}
			}
			op.pts = pts
		}
		dst.ops = append(dst.ops, op)
	}
}

func mtAppendRun(dst *mtBox, run *mathRun, dx, dy float32) {
	if run == nil || len(run.glyphs) == 0 {
		return
	}
	dst.ops = append(dst.ops, mtOp{kind: mtOpRun, x: dx, y: dy, run: run})
}

func mtRule(x, y, w, h float32) mtOp {
	return mtOp{kind: mtOpRule, x: x, y: y, w: w, h: h}
}

func mtStroke(pts [][2]float32, width float32) mtOp {
	return mtOp{kind: mtOpStroke, pts: pts, width: width}
}

func mtDisc(cx, cy, r float32) mtOp {
	return mtOp{kind: mtOpDisc, x: cx, y: cy, w: r}
}

// mtRunBox is a box holding one shaped run.
func mtRunBox(run *mathRun) mtBox {
	b := mtBox{w: run.w, asc: run.asc, desc: run.desc}
	mtAppendRun(&b, run, 0, 0)
	return b
}

// ---------------------------------------------------------------------------
// Atom classification and spacing

type mtClass int

const (
	mtClassOrd mtClass = iota
	mtClassOp
	mtClassBin
	mtClassRel
	mtClassOpen
	mtClassClose
	mtClassPunct
	mtClassInner
)

// mtSpacing is TeX's table of spaces between atom classes, in ems: a thin
// space (3mu), a medium one (4mu) and a thick one (5mu), where 1mu is 1/18em.
var mtSpacing = [8][8]float32{
	/* ord   */ {0, 0.167, 0.222, 0.278, 0, 0, 0, 0.167},
	/* op    */ {0.167, 0.167, 0, 0.278, 0, 0, 0, 0.167},
	/* bin   */ {0.222, 0.222, 0, 0, 0.222, 0, 0, 0.222},
	/* rel   */ {0.278, 0.278, 0, 0, 0.278, 0, 0, 0.278},
	/* open  */ {0, 0, 0, 0, 0, 0, 0, 0},
	/* close */ {0, 0.167, 0.222, 0.278, 0, 0, 0.167, 0.167},
	/* punct */ {0.167, 0.167, 0, 0.167, 0.167, 0.167, 0.167, 0.167},
	/* inner */ {0.167, 0.167, 0.222, 0.278, 0.167, 0, 0.167, 0.167},
}

func mtGap(prev, cur mtClass) float32 {
	if prev < 0 || int(prev) >= len(mtSpacing) || int(cur) >= len(mtSpacing) {
		return 0
	}
	return mtSpacing[prev][cur]
}

// mtAtomClass is the TeX class of a node, which decides the space around it.
func mtAtomClass(n *mtNode) mtClass {
	if n == nil {
		return mtClassOrd
	}
	switch n.kind {
	case mtBigOpNode:
		if n.alt == "word" {
			return mtClassOp
		}
		return mtClassOp
	case mtFracNode, mtBinomNode, mtSqrtNode, mtMatrixNode, mtOverlineNode,
		mtUnderlineNode, mtAccentNode:
		return mtClassInner
	case mtDelimNode:
		if n.text != "" || n.text2 != "" {
			return mtClassInner
		}
		return mtClassOrd
	case mtSpaceNode, mtBreakNode:
		return mtClassOrd
	case mtTextNode:
		if len([]rune(n.text)) > 1 && mtFuncWords[n.text] {
			return mtClassOp
		}
		return mtClassOrd
	case mtSymNode:
		return mtTextClass(n.text)
	}
	return mtClassOrd
}

func mtTextClass(text string) mtClass {
	rs := []rune(text)
	if len(rs) != 1 {
		if mtFuncWords[text] {
			return mtClassOp
		}
		return mtClassOrd
	}
	r := rs[0]
	switch {
	case strings.ContainsRune("=<>≤≥≠≈≡∼≃≅∝→←⇒⇐↔↦∈∉⊂⊆⊃⊇∣∥⊥", r):
		return mtClassRel
	case strings.ContainsRune("+−±∓×÷·∪∩∖∗⋆∘•", r):
		return mtClassBin
	case strings.ContainsRune("([⟨⌊⌈{", r):
		return mtClassOpen
	case strings.ContainsRune(")]⟩⌋⌉}", r):
		return mtClassClose
	case r == ',' || r == ';':
		return mtClassPunct
	}
	return mtClassOrd
}

func mtIsRelation(s string) bool { return mtTextClass(s) == mtClassRel }
func mtIsBinary(s string) bool   { return mtTextClass(s) == mtClassBin }

// mtSymStyle is how a symbol is set: single Latin letters and lowercase Greek
// are italic variables, everything else upright, as TeX's math fonts do.
func mtSymStyle(text string) mathStyle {
	rs := []rune(text)
	if len(rs) != 1 {
		return mathStyleUp
	}
	r := rs[0]
	switch {
	case unicode.Is(unicode.Greek, r):
		if unicode.IsLower(r) {
			return mathStyleVar
		}
		return mathStyleUp
	case r < 0x80 && unicode.IsLetter(r):
		if unicode.IsUpper(r) {
			return mathStyleUp
		}
		return mathStyleVar
	}
	return mathStyleUp
}

// ---------------------------------------------------------------------------
// Rows and lines

func mtLayoutRowCtx(nodes []*mtNode, c mathCtx) mtBox {
	size := c.size
	var lines [][]*mtNode
	cur := make([]*mtNode, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.kind == mtBreakNode {
			lines, cur = append(lines, cur), nil
			continue
		}
		cur = append(cur, n)
	}
	lines = append(lines, cur)
	if len(lines) > 1 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1] // trailing \\
	}
	if len(lines) == 1 {
		return mtLayoutLineCtx(lines[0], c)
	}

	boxes := make([]mtBox, len(lines))
	maxW := float32(0)
	for i, line := range lines {
		boxes[i] = mtLayoutLineCtx(line, c)
		maxW = max(maxW, boxes[i].w)
	}
	out, cursor := mtBox{w: maxW}, float32(0)
	for i, b := range boxes {
		if i > 0 {
			cursor += 0.35 * size
		}
		mtAppend(&out, b, (maxW-b.w)/2, cursor+b.asc-boxes[0].asc)
		cursor += b.asc + b.desc
	}
	out.asc, out.desc = boxes[0].asc, cursor-boxes[0].asc
	return out
}

// mtLayoutLine places the atoms of one line, inserting TeX's spaces between
// classes and shaping neighbouring ordinary atoms as one run, so that kerning
// inside a word survives.
func mtLayoutLineCtx(nodes []*mtNode, c mathCtx) mtBox {
	size := c.size
	var out mtBox
	x := float32(0)
	prev := mtClass(-1)

	var pending strings.Builder
	pendingStyle := mathStyleUp
	flush := func() {
		if pending.Len() == 0 {
			return
		}
		run := mathRunOf(pending.String(), size, pendingStyle)
		mtAppendRun(&out, run, x, 0)
		x += run.w
		out.asc, out.desc = max(out.asc, run.asc), max(out.desc, run.desc)
		pending.Reset()
	}

	for _, n := range nodes {
		if n == nil {
			continue
		}
		switch n.kind {
		case mtBreakNode:
			continue
		case mtSpaceNode:
			flush()
			x += n.factor * size
			continue
		}
		class := mtAtomClass(n)
		if class == mtClassBin && (prev < 0 || prev == mtClassOp || prev == mtClassRel ||
			prev == mtClassOpen || prev == mtClassPunct) {
			class = mtClassOrd // a binary operator at the start of a line is ordinary
		}
		gap := float32(0)
		if prev >= 0 {
			gap = mtGap(prev, class) * size
		}
		if style, text, ok := mtTextAtom(n); ok && class == mtClassOrd {
			// A run grows while its atoms are adjacent and styled alike, so
			// that kerning inside a word survives; anything else ends it.
			if pending.Len() > 0 && style == pendingStyle && gap == 0 {
				pending.WriteString(text)
				prev = class
				continue
			}
			flush()
			x += gap
			pendingStyle = style
			pending.WriteString(text)
			prev = class
			continue
		}
		flush()
		x += gap
		box := mtLayoutNodeCtx(n, c)
		mtAppend(&out, box, x, 0)
		x += box.w
		out.asc, out.desc = max(out.asc, box.asc), max(out.desc, box.desc)
		prev = class
	}
	flush()
	out.w = x
	return out
}

// mtTextAtom reports the style and text of an atom that is plain text, which
// layout merges into a run with its neighbours.
func mtTextAtom(n *mtNode) (mathStyle, string, bool) {
	switch n.kind {
	case mtSymNode:
		return mtSymStyle(n.text), n.text, true
	case mtTextNode:
		return n.style, n.text, true
	}
	return 0, "", false
}

// ---------------------------------------------------------------------------
// Nodes

func mtLayoutNodeCtx(n *mtNode, c mathCtx) mtBox {
	size := c.size
	if n == nil {
		return mtBox{}
	}
	size = mtSize(size)
	switch n.kind {
	case mtRowNode:
		return mtLayoutRowCtx(n.kids, c)
	case mtSymNode:
		return mtRunBox(mathRunOf(n.text, size, mtSymStyle(n.text)))
	case mtTextNode:
		return mtRunBox(mathRunOf(n.text, size, n.style))
	case mtSpaceNode:
		return mtBox{w: n.factor * size}
	case mtFracNode:
		return mtLayoutFrac(n, c)
	case mtBinomNode:
		return mtLayoutBinom(n, c)
	case mtSqrtNode:
		return mtLayoutSqrt(n, c)
	case mtScriptNode:
		return mtLayoutScript(n, c)
	case mtBigOpNode:
		return mtLayoutBigOp(n, c)
	case mtDelimNode:
		return mtLayoutDelim(n, c)
	case mtOverlineNode:
		return mtLayoutBar(n, c, true)
	case mtUnderlineNode:
		return mtLayoutBar(n, c, false)
	case mtAccentNode:
		return mtLayoutAccent(n, c)
	case mtMatrixNode:
		return mtLayoutMatrix(n, c)
	}
	return mtBox{}
}

func mtLayoutFrac(n *mtNode, c mathCtx) mtBox {
	size := c.size
	inner := mtFracInner(c)
	num, den := mtLayoutNodeCtx(mtKid(n, 0), c.at(inner)), mtLayoutNodeCtx(mtKid(n, 1), c.at(inner))
	axis, thick := 0.25*size, max(1, size*mtRuleRatio)
	pad, gap := 0.10*size, 0.12*size
	w := max(num.w, den.w) + 2*pad
	barY := -axis - thick/2
	numBase := barY - gap - num.desc
	denBase := -axis + thick/2 + gap + den.asc
	out := mtBox{w: w}
	out.ops = append(out.ops, mtRule(0, barY, w, thick))
	mtAppend(&out, num, (w-num.w)/2, numBase)
	mtAppend(&out, den, (w-den.w)/2, denBase)
	out.asc = max(-numBase+num.asc, -barY+thick)
	out.desc = max(denBase+den.desc, 0)
	return out
}

// mtLayoutBinom stacks two rows without a rule, between parentheses, as
// \binom{n}{k}.
func mtLayoutBinom(n *mtNode, c mathCtx) mtBox {
	size := c.size
	inner := mtFracInner(c)
	num, den := mtLayoutNodeCtx(mtKid(n, 0), c.at(inner)), mtLayoutNodeCtx(mtKid(n, 1), c.at(inner))
	axis, gap := 0.25*size, 0.10*size
	w := max(num.w, den.w) + 0.20*size
	content := mtBox{w: w}
	numBase := -axis - gap - num.desc
	denBase := -axis + gap + den.asc
	mtAppend(&content, num, (w-num.w)/2, numBase)
	mtAppend(&content, den, (w-den.w)/2, denBase)
	content.asc = -numBase + num.asc
	content.desc = denBase + den.desc
	return mtWrapDelims(content, "(", ")", c)
}

// mtLayoutSqrt draws the radical as a path that grows with its body, instead
// of scaling a √ glyph.
func mtLayoutSqrt(n *mtNode, c mathCtx) mtBox {
	size := c.size
	body := mtLayoutNodeCtx(mtKid(n, 1), c)
	idx := mtLayoutNodeCtx(mtKid(n, 0), c.at(size*0.55))
	thick := max(1, size*mtRuleRatio)
	top := -(body.asc + 0.10*size)
	bot := body.desc + 0.10*size
	surdW := max(0.45*size, 0.28*min(body.asc+body.desc, 3*size))
	x0 := idx.w + 0.03*size
	pts := [][2]float32{
		{x0, -0.55 * body.asc},
		{x0 + 0.16*size, bot},
		{x0 + surdW, top},
	}
	bodyX := x0 + surdW + 0.06*size
	w := bodyX + body.w + 0.06*size
	out := mtBox{w: w}
	out.ops = append(out.ops, mtStroke(pts, thick))
	out.ops = append(out.ops, mtRule(x0+surdW, top, w-(x0+surdW), thick))
	if idx.w > 0 {
		mtAppend(&out, idx, 0, top+idx.asc*0.9)
		out.asc = max(out.asc, -(top+idx.asc*0.9)+idx.asc)
	}
	mtAppend(&out, body, bodyX, 0)
	out.asc = max(out.asc, body.asc+0.10*size+thick)
	out.desc = max(out.desc, body.desc+0.10*size+thick/2)
	return out
}

// mtLayoutScript sets superscripts and subscripts, side by side for ordinary
// bases and stacked above and below a big operator or a limit word.
func mtLayoutScript(n *mtNode, c mathCtx) mtBox {
	size := c.size
	baseNode := mtKid(n, 0)
	supNode, subNode := mtKid(n, 1), mtKid(n, 2)
	base := mtLayoutNodeCtx(baseNode, c)
	// A word operator such as \lim keeps its limits below even in a sentence;
	// a symbol such as \sum puts them beside it, as TeX's text style does.
	if baseNode != nil && baseNode.kind == mtBigOpNode && (baseNode.alt == "word" || !c.inline) {
		return mtLayoutLimits(base, supNode, subNode, c)
	}
	small := size * mtScriptScale
	var sup, sub mtBox
	if supNode != nil {
		sup = mtLayoutNodeCtx(supNode, c.at(small))
	}
	if subNode != nil {
		sub = mtLayoutNodeCtx(subNode, c.at(small))
	}
	supShift := max(0.30*size, base.asc-0.36*size)
	subShift := max(0.18*size, base.desc+0.02*size)
	gap := 0.04 * size

	out := mtBox{w: base.w, asc: base.asc, desc: base.desc}
	out.ops = append(out.ops, base.ops...)
	if supNode != nil {
		mtAppend(&out, sup, base.w+gap, -supShift)
		out.asc = max(out.asc, supShift+sup.asc)
	}
	if subNode != nil {
		mtAppend(&out, sub, base.w+gap, subShift)
		out.desc = max(out.desc, subShift+sub.desc)
	}
	if supNode != nil || subNode != nil {
		out.w = base.w + gap + max(sup.w, sub.w)
	}
	return out
}

// mtLayoutLimits stacks a big operator's scripts above and below it.
func mtLayoutLimits(base mtBox, supNode, subNode *mtNode, c mathCtx) mtBox {
	size := c.size
	small := size * mtScriptScale
	var sup, sub mtBox
	if supNode != nil {
		sup = mtLayoutNodeCtx(supNode, c.at(small))
	}
	if subNode != nil {
		sub = mtLayoutNodeCtx(subNode, c.at(small))
	}
	gap := 0.08 * size
	w := max(base.w, max(sup.w, sub.w))
	out := mtBox{w: w, asc: base.asc, desc: base.desc}
	mtAppend(&out, base, (w-base.w)/2, 0)
	if supNode != nil {
		dy := -(base.asc + gap + sup.desc)
		mtAppend(&out, sup, (w-sup.w)/2, dy)
		out.asc = max(out.asc, -dy+sup.asc)
	}
	if subNode != nil {
		dy := base.desc + gap + sub.asc
		mtAppend(&out, sub, (w-sub.w)/2, dy)
		out.desc = max(out.desc, dy+sub.desc)
	}
	return out
}

// mtLayoutBigOp draws an operator glyph large and centered on the math axis,
// or sets an operator word at text size.
func mtLayoutBigOp(n *mtNode, c mathCtx) mtBox {
	size := c.size
	if n.alt == "word" {
		return mtRunBox(mathRunOf(n.text, size, mathStyleUp))
	}
	scale := float32(1.45)
	if c.inline {
		scale = 1.15
	}
	run := mathRunOf(n.text, size*scale, mathStyleUp)
	dy := 0.25*size - (run.asc-run.desc)/2
	out := mtBox{w: run.w, asc: max(dy+run.asc, 0), desc: max(run.desc-dy, 0)}
	mtAppendRun(&out, run, 0, dy)
	return out
}

// mtLayoutDelim draws \left...\right with delimiters as tall as the body.
func mtLayoutDelim(n *mtNode, c mathCtx) mtBox {
	body := mtLayoutNodeCtx(mtKid(n, 0), c)
	return mtWrapDelims(body, n.text, n.text2, c)
}

// mtWrapDelims centers body between two stretchy delimiters.
func mtWrapDelims(body mtBox, left, right string, c mathCtx) mtBox {
	size := c.size
	pad := 0.10 * size
	top := -(body.asc + pad)
	bot := body.desc + pad
	lb := mtDelimBox(left, top, bot, c)
	rb := mtDelimBox(right, top, bot, c)
	gap := 0.04 * size
	out := mtBox{
		w:    lb.w + gap + body.w + gap + rb.w,
		asc:  max(body.asc+pad, max(lb.asc, rb.asc)),
		desc: max(body.desc+pad, max(lb.desc, rb.desc)),
	}
	mtAppend(&out, lb, 0, 0)
	mtAppend(&out, body, lb.w+gap, 0)
	mtAppend(&out, rb, lb.w+gap+body.w+gap, 0)
	return out
}

// mtLayoutBar draws \overline and \underline.
func mtLayoutBar(n *mtNode, c mathCtx, above bool) mtBox {
	size := c.size
	body := mtLayoutNodeCtx(mtKid(n, 0), c)
	gap, thick := 0.08*size, max(1, size*mtRuleRatio)
	out := body
	if above {
		y := -(body.asc + gap)
		out.ops = append(out.ops, mtRule(0, y, body.w, thick))
		out.asc = body.asc + gap + thick
	} else {
		y := body.desc + gap
		out.ops = append(out.ops, mtRule(0, y, body.w, thick))
		out.desc = body.desc + gap + thick
	}
	return out
}

// mtAccentGlyphs are the marks drawn above an accented symbol.

// mtLayoutAccent draws a mark above its base, centered over the base's width.
// The marks are drawn rather than set as glyphs: a font's circumflex or tilde
// sits somewhere inside its em box, which leaves an unpredictable gap above
// the letter, and some fonts have no mark at all.
func mtLayoutAccent(n *mtNode, c mathCtx) mtBox {
	size := c.size
	base := mtLayoutNodeCtx(mtKid(n, 0), c)
	thick := max(1, 0.055*size)
	switch n.alt {
	case "bar":
		y := -(base.asc + 0.10*size + thick)
		out := base
		out.ops = append(out.ops, mtRule(0, y, base.w, thick))
		out.asc = -y + thick
		return out
	case "vec":
		y := -(mtAccentTop(mtKid(n, 0), size, base.asc) + 0.12*size)
		x1, x2 := 0.05*base.w, 0.95*base.w
		out := base
		out.ops = append(out.ops, mtStroke([][2]float32{{x1, y}, {x2, y}}, thick))
		head := max(0.16*size, 2.2*thick)
		out.ops = append(out.ops, mtStroke([][2]float32{
			{x2 - head*0.8, y - head*0.55}, {x2, y}, {x2 - head*0.8, y + head*0.55},
		}, thick))
		out.asc = max(out.asc, -y+head*0.6)
		return out
	}

	w := max(base.w, 0.42*size)
	x0, x1 := (base.w-w)/2, (base.w-w)/2+w
	bottom := -(mtAccentTop(mtKid(n, 0), size, base.asc) + 0.07*size) // the mark's lower edge
	top := bottom - 0.30*size
	out := base
	switch n.alt {
	case "hat":
		out.ops = append(out.ops, mtStroke([][2]float32{
			{x0, bottom}, {(x0 + x1) / 2, top}, {x1, bottom},
		}, thick))
		out.asc = max(out.asc, -top+thick)
	case "check":
		out.ops = append(out.ops, mtStroke([][2]float32{
			{x0, top}, {(x0 + x1) / 2, bottom}, {x1, top},
		}, thick))
		out.asc = max(out.asc, -top+thick)
	case "acute", "grave":
		cx0, cx1 := x0+w*0.30, x0+w*0.62
		if n.alt == "grave" {
			cx0, cx1 = x0+w*0.62, x0+w*0.30
		}
		out.ops = append(out.ops, mtStroke([][2]float32{
			{cx0, bottom}, {cx1, top},
		}, thick))
		out.asc = max(out.asc, -top+thick)
	case "breve":
		out.ops = append(out.ops, mtStroke(mtQuadPoints(
			[3][2]float32{{x0, top}, {(x0 + x1) / 2, bottom + 0.16*size}, {x1, top}}, 8), thick))
		out.asc = max(out.asc, -top+thick)
	case "tilde":
		pts := make([][2]float32, 0, 12)
		for i := 0; i <= 12; i++ {
			t := float32(i) / 12
			y := top + 0.13*size + 0.12*size*mtWave(t)
			pts = append(pts, [2]float32{x0 + t*w, y})
		}
		out.ops = append(out.ops, mtStroke(pts, thick))
		out.asc = max(out.asc, -(top-0.02*size)+thick)
	case "dot", "ddot":
		r := max(1.2, 0.055*size)
		cy := top + 0.10*size
		if n.alt == "dot" {
			out.ops = append(out.ops, mtDisc((x0+x1)/2, cy, r))
			out.asc = max(out.asc, -cy+r)
			break
		}
		out.ops = append(out.ops, mtDisc(x0+w*0.32, cy, r))
		out.ops = append(out.ops, mtDisc(x0+w*0.68, cy, r))
		out.asc = max(out.asc, -cy+r)
	default:
		return base
	}
	return out
}

// mtWave is one hump up and one down, for a tilde.
func mtWave(t float32) float32 {
	return float32(math.Sin(2 * math.Pi * float64(t)))
}

// mtQuadPoints samples a quadratic curve from p0 to p2.
func mtQuadPoints(c [3][2]float32, steps int) [][2]float32 {
	out := make([][2]float32, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		mt := 1 - t
		x := mt*mt*c[0][0] + 2*mt*t*c[1][0] + t*t*c[2][0]
		y := mt*mt*c[0][1] + 2*mt*t*c[1][1] + t*t*c[2][1]
		out = append(out, [2]float32{x, y})
	}
	return out
}

// mtLayoutMatrix lays out an environment body: column widths, row baselines,
// and the delimiters its name calls for.
func mtLayoutMatrix(n *mtNode, c mathCtx) mtBox {
	size := c.size
	rows := n.rows
	if len(rows) == 0 {
		return mtBox{}
	}
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return mtBox{}
	}
	colW := make([]float32, cols)
	rowAsc := make([]float32, len(rows))
	rowDesc := make([]float32, len(rows))
	cells := make([][]mtBox, len(rows))
	for i, row := range rows {
		cells[i] = make([]mtBox, len(row))
		for j, cell := range row {
			box := mtLayoutNodeCtx(cell, c)
			cells[i][j] = box
			colW[j] = max(colW[j], box.w)
			rowAsc[i] = max(rowAsc[i], box.asc)
			rowDesc[i] = max(rowDesc[i], box.desc)
		}
	}
	colGap, rowGap := 0.9*size, 0.30*size
	totalW := float32(0)
	for j := range colW {
		if j > 0 {
			totalW += colGap
		}
		totalW += colW[j]
	}
	totalH := float32(0)
	for i := range rows {
		if i > 0 {
			totalH += rowGap
		}
		totalH += rowAsc[i] + rowDesc[i]
	}

	leftAlign := mtMatrixLeftAligned(n.alt)
	content := mtBox{w: totalW, asc: rowAsc[0], desc: totalH - rowAsc[0]}
	y := float32(0)
	for i := range rows {
		if i > 0 {
			y += rowDesc[i-1] + rowGap + rowAsc[i]
		}
		x := float32(0)
		for j, box := range cells[i] {
			dx := x
			if !leftAlign {
				dx += (colW[j] - box.w) / 2
			}
			mtAppend(&content, box, dx, y)
			x += colW[j] + colGap
		}
	}

	left, right := mtMatrixDelims(n.alt)
	if left == "" && right == "" {
		return content
	}
	pad := 0.10 * size
	top := -(content.asc + pad)
	bot := content.desc + pad
	lb := mtDelimBox(left, top, bot, c)
	rb := mtDelimBox(right, top, bot, c)
	gap := 0.06 * size
	out := mtBox{
		w:    lb.w + gap + content.w + rb.w + gap,
		asc:  max(content.asc+pad, max(lb.asc, rb.asc)),
		desc: max(content.desc+pad, max(lb.desc, rb.desc)),
	}
	mtAppend(&out, lb, 0, 0)
	mtAppend(&out, content, lb.w+gap, 0)
	mtAppend(&out, rb, lb.w+gap+content.w+gap, 0)
	return out
}

func mtMatrixLeftAligned(env string) bool {
	switch env {
	case "aligned", "align", "alignedat", "alignat", "array", "cases", "dcases",
		"split", "eqnarray", "gathered":
		return true
	}
	return false
}

// mtMatrixDelims returns the delimiters an environment draws around its body.
func mtMatrixDelims(env string) (left, right string) {
	switch env {
	case "pmatrix":
		return "(", ")"
	case "bmatrix":
		return "[", "]"
	case "Bmatrix":
		return "{", "}"
	case "vmatrix":
		return "|", "|"
	case "Vmatrix":
		return "‖", "‖"
	case "cases", "dcases":
		return "{", ""
	case "rcases":
		return "", "}"
	}
	return "", ""
}

func mtDelimOpen(env string) string {
	left, _ := mtMatrixDelims(env)
	return left
}

func mtDelimClose(env string) string {
	_, right := mtMatrixDelims(env)
	return right
}

// ---------------------------------------------------------------------------
// Delimiters and other drawn shapes

// mtDelimBox draws one stretchy delimiter between the baseline-relative
// heights top (negative, above) and bot (positive, below).
func mtDelimBox(kind string, top, bot float32, c mathCtx) mtBox {
	size := c.size
	if kind == "" || kind == "." {
		return mtBox{}
	}
	h := bot - top
	if h <= 0 {
		return mtBox{}
	}
	thick := max(1, 0.07*size)
	switch kind {
	case "|", "‖":
		n := 1
		if kind == "‖" {
			n = 2
		}
		w := thick * float32(2*n-1)
		out := mtBox{w: w, asc: -top, desc: bot}
		for i := 0; i < n; i++ {
			out.ops = append(out.ops, mtRule(float32(i)*(w-thick)/float32(max(n-1, 1)), top, thick, h))
		}
		return out
	case "(", ")":
		// A sine profile bulges toward the middle and hooks in at the ends, the
		// way a parenthesis does; a circular arc of the same width looks like a
		// straight stroke once it is several ems tall.
		w := 0.38 * size
		beyond := top - 0.02*size
		under := bot + 0.02*size
		const steps = 16
		pts := make([][2]float32, 0, steps+1)
		for i := 0; i <= steps; i++ {
			t := float32(i) / steps
			y := beyond + t*(under-beyond)
			bulge := float32(math.Sin(math.Pi * float64(t)))
			x := w * bulge
			if kind == "(" {
				x = w * (1 - bulge)
			}
			pts = append(pts, [2]float32{x, y})
		}
		return mtStrokeBox(pts, thick, -top, bot)
	case "[", "]":
		w := 0.34 * size
		var pts [][2]float32
		if kind == "[" {
			pts = [][2]float32{{w, top}, {0, top}, {0, bot}, {w, bot}}
		} else {
			pts = [][2]float32{{0, top}, {w, top}, {w, bot}, {0, bot}}
		}
		return mtStrokeBox(pts, thick, -top, bot)
	case "{", "}":
		w := 0.42 * size
		pts := mtBracePoints(w, top, bot)
		if kind == "}" {
			mirrored := make([][2]float32, len(pts))
			for i, p := range pts {
				mirrored[i] = [2]float32{w - p[0], p[1]}
			}
			pts = mirrored
		}
		return mtStrokeBox(pts, thick, -top, bot)
	case "⟨", "⟩":
		w := 0.34 * size
		var pts [][2]float32
		if kind == "⟨" {
			pts = [][2]float32{{w, top}, {0, (top + bot) / 2}, {w, bot}}
		} else {
			pts = [][2]float32{{0, top}, {w, (top + bot) / 2}, {0, bot}}
		}
		return mtStrokeBox(pts, thick, -top, bot)
	case "⌊", "⌋":
		// A floor bracket is a vertical stroke with a tick along the bottom.
		w := 0.30 * size
		var pts [][2]float32
		if kind == "⌊" {
			pts = [][2]float32{{0, top}, {0, bot}, {w, bot}}
		} else {
			pts = [][2]float32{{w, top}, {w, bot}, {0, bot}}
		}
		return mtStrokeBox(pts, thick, -top, bot)
	case "⌈", "⌉":
		// A ceiling bracket has its tick along the top.
		w := 0.30 * size
		var pts [][2]float32
		if kind == "⌈" {
			pts = [][2]float32{{0, bot}, {0, top}, {w, top}}
		} else {
			pts = [][2]float32{{w, bot}, {w, top}, {0, top}}
		}
		return mtStrokeBox(pts, thick, -top, bot)
	}
	// An unknown delimiter falls back to its glyph at text size.
	return mtRunBox(mathRunOf(kind, size, mathStyleUp))
}

func mtStrokeBox(pts [][2]float32, thick, asc, desc float32) mtBox {
	out := mtBox{asc: asc + thick/2, desc: desc + thick/2}
	for _, p := range pts {
		out.w = max(out.w, p[0])
	}
	out.w += thick / 2
	out.ops = append(out.ops, mtStroke(pts, thick))
	return out
}

// mtBracePoints samples a curly brace from its top right, through a cusp at the
// left in the middle, to its bottom right.
func mtBracePoints(w, top, bot float32) [][2]float32 {
	mid := (top + bot) / 2
	h := bot - top
	var pts [][2]float32
	// The upper hook and stem: a cubic from (w, top) to the cusp side.
	up := [4][2]float32{
		{w, top}, {0.35 * w, top + 0.02*h}, {0.30 * w, mid - 0.22*h}, {0.06 * w, mid - 0.04*h},
	}
	pts = append(pts, mtCubicPoints(up, 10)...)
	pts = append(pts, [2]float32{0, mid})
	dn := [4][2]float32{
		{0.06 * w, mid + 0.04*h}, {0.30 * w, mid + 0.22*h}, {0.35 * w, bot - 0.02*h}, {w, bot},
	}
	pts = append(pts, mtCubicPoints(dn, 10)...)
	return pts
}

func mtCubicPoints(c [4][2]float32, steps int) [][2]float32 {
	out := make([][2]float32, 0, steps)
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		mt := 1 - t
		x := mt*mt*mt*c[0][0] + 3*mt*mt*t*c[1][0] + 3*mt*t*t*c[2][0] + t*t*t*c[3][0]
		y := mt*mt*mt*c[0][1] + 3*mt*mt*t*c[1][1] + 3*mt*t*t*c[2][1] + t*t*t*c[3][1]
		if i > 0 && i < steps {
			out = append(out, [2]float32{x, y})
		}
	}
	out = append([][2]float32{{c[0][0], c[0][1]}}, out...)
	return append(out, [2]float32{c[3][0], c[3][1]})
}

// mtAccentTop is how high above the baseline the ink of a base reaches, which
// is where an accent starts: a lowercase x reaches its x-height, not the
// font's ascent, or the mark would float a line above the letter.
func mtAccentTop(n *mtNode, size, boxAsc float32) float32 {
	text := mtBaseText(n)
	if text == "" {
		return boxAsc
	}
	return mtTextInkTop(text, size)
}

// mtBaseText returns the text of a base that is plain text, or "" for a base
// that is a construct of its own.
func mtBaseText(n *mtNode) string {
	switch n.kind {
	case mtSymNode, mtTextNode:
		return n.text
	case mtRowNode:
		var b []rune
		for _, k := range n.kids {
			if k == nil || k.kind == mtSpaceNode || k.kind == mtBreakNode {
				continue
			}
			s, _, ok := mtTextAtom(k)
			_ = s
			if !ok {
				return ""
			}
			b = append(b, []rune(k.text)...)
		}
		return string(b)
	}
	return ""
}

// mtTextInkTop is the height of text's tallest ink above the baseline, in
// DIPs, by character class.
func mtTextInkTop(text string, size float32) float32 {
	top := float32(0)
	for _, r := range text {
		var h float32
		switch {
		case unicode.Is(unicode.Han, r) || r >= 0x2E80:
			h = 0.86
		case r == ' ':
			continue
		case unicode.Is(unicode.Greek, r):
			if unicode.IsLower(r) {
				h = 0.50
			} else {
				h = 0.72
			}
		case r < 0x80 && unicode.IsDigit(r):
			h = 0.72
		case r < 0x80 && unicode.IsUpper(r):
			h = 0.72
		case r < 0x80 && unicode.IsLower(r):
			switch r {
			case 'b', 'd', 'f', 'h', 'k', 'l', 't', 'i', 'j':
				h = 0.74
			default:
				h = 0.50
			}
		default:
			h = 0.70
		}
		top = max(top, h*size)
	}
	if top == 0 {
		top = 0.70 * size
	}
	return top
}

// mtFracInner is the size a fraction's parts are set at: script size inline,
// where a fraction must not tower over the line, and a little larger in
// display style.
func mtFracInner(c mathCtx) float32 {
	if c.inline {
		return c.size * mtScriptScale
	}
	return c.size * mtFracScale
}

// mtLayoutNode lays a formula out in display style, as a block and the exported
// images do.
func mtLayoutNode(n *mtNode, size float32) mtBox {
	return mtLayoutNodeCtx(n, mathCtx{size: mtSize(size)})
}

// mtLayoutRow lays a row out in display style.
func mtLayoutRow(nodes []*mtNode, size float32) mtBox {
	return mtLayoutRowCtx(nodes, mathCtx{size: mtSize(size)})
}
