package mdedit

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// This file is a small, deliberately conservative CSS engine for rendered
// HTML blocks. It supports the properties the editor can actually paint:
// colors, font size, weight, style, decoration, family and paragraph
// alignment. Selectors are limited to tag, class, id and the descendant and
// child combinators; at-rules, pseudo-classes and attribute selectors are
// ignored rather than guessed at.

// cssColor is a parsed color. current marks CSS's currentColor, which resolves
// against the color inherited from the parent element.
type cssColor struct {
	c       ui.Color
	current bool
}

// cssSize is a length: value in unit. Units are 'p' (px), 't' (pt), 'e' (em),
// 'r' (rem) and '%' (percent).
type cssSize struct {
	v    float32
	unit byte
}

func (s cssSize) resolve(parent, root float32) float32 {
	switch s.unit {
	case 't':
		return s.v * 4 / 3
	case 'e':
		return s.v * parent
	case 'r':
		return s.v * root
	case '%':
		return s.v * parent / 100
	default:
		return s.v
	}
}

// cssStyle is a set of whitelisted declarations. The set flags tell unset
// properties apart from zero values.
type cssStyle struct {
	setColor  bool
	color     cssColor
	setBg     bool
	bg        cssColor
	setSize   bool
	size      cssSize
	setW      bool
	weight    int
	italic    int8 // -1 normal, 0 unset, 1 italic
	underline int8
	strike    int8
	setAlign  bool
	align     ui.Align
	mono      int8
	none      bool // display: none
}

// merge applies o over s for the properties o sets.
func (s *cssStyle) merge(o cssStyle) {
	if o.setColor {
		s.setColor, s.color = true, o.color
	}
	if o.setBg {
		s.setBg, s.bg = true, o.bg
	}
	if o.setSize {
		s.setSize, s.size = true, o.size
	}
	if o.setW {
		s.setW, s.weight = true, o.weight
	}
	if o.italic != 0 {
		s.italic = o.italic
	}
	if o.underline != 0 {
		s.underline = o.underline
	}
	if o.strike != 0 {
		s.strike = o.strike
	}
	if o.setAlign {
		s.setAlign, s.align = true, o.align
	}
	if o.mono != 0 {
		s.mono = o.mono
	}
	if o.none {
		s.none = true
	}
}

// cssSheet is a parsed <style> element. Each rule keeps its source order so
// that equal-specificity rules resolve the way CSS says.
type cssSheet struct {
	rules []cssRule
}

type cssRule struct {
	sels      []cssSel
	spec      int
	order     int
	important bool
	style     cssStyle
}

// cssSel is a selector such as "blockquote p.note": compounds left to right,
// with the combinator between compound i and i+1 in comb (0 for descendant,
// '>' for a child).
type cssSel struct {
	compounds []cssCompound
	comb      []byte
}

type cssCompound struct {
	tag     string // "" for any element, "*" also normalized to ""
	id      string
	classes []string
}

// parseCSSSheet reads the text of a <style> element.
func parseCSSSheet(src string) *cssSheet {
	src = stripCSSComments(src)
	sh := &cssSheet{}
	order := 0
	for i := 0; i < len(src); {
		open := strings.IndexByte(src[i:], '{')
		if open < 0 {
			break
		}
		open += i
		selectorText := strings.TrimSpace(src[i:open])
		// Skip at-rules wholesale, including their nested blocks.
		if strings.HasPrefix(selectorText, "@") {
			close := matchingBrace(src, open)
			if close < 0 {
				break
			}
			i = close + 1
			continue
		}
		close := matchingBrace(src, open)
		if close < 0 {
			break
		}
		decls := parseCSSDecls(src[open+1 : close])
		if !decls.empty() {
			var sels []cssSel
			spec := 0
			for _, part := range splitTop(selectorText, ',') {
				sel, ok := parseCSSSelector(part)
				if !ok {
					continue
				}
				sels = append(sels, sel)
				if s := sel.specificity(); s > spec {
					spec = s
				}
			}
			if len(sels) > 0 {
				sh.rules = append(sh.rules, cssRule{sels: sels, spec: spec, order: order, style: decls})
				order++
			}
		}
		i = close + 1
	}
	return sh
}

func (s *cssStyle) empty() bool {
	return !s.setColor && !s.setBg && !s.setSize && !s.setW && s.italic == 0 &&
		s.underline == 0 && s.strike == 0 && !s.setAlign && s.mono == 0 && !s.none
}

func stripCSSComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "/*") {
			if end := strings.Index(s[i+2:], "*/"); end >= 0 {
				i += end + 4
				continue
			}
			break
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// matchingBrace returns the index of the '}' closing the '{' at open.
func matchingBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitTop splits s at sep, ignoring separators inside parentheses or quotes.
func splitTop(s string, sep byte) []string {
	var out []string
	depth := 0
	quote := byte(0)
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

// parseCSSSelector parses one selector. It reports false for selectors the
// engine cannot honor (pseudo-classes, attribute selectors, sibling
// combinators), so they are ignored rather than misapplied.
func parseCSSSelector(s string) (cssSel, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, ":+~[]()") {
		return cssSel{}, false
	}
	var out cssSel
	var cur strings.Builder
	flush := func() bool {
		c, ok := parseCSSCompound(strings.TrimSpace(cur.String()))
		cur.Reset()
		if !ok {
			return false
		}
		out.compounds = append(out.compounds, c)
		return true
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '>':
			if cur.Len() > 0 {
				if !flush() {
					return cssSel{}, false
				}
				out.comb = append(out.comb, '>')
			} else if len(out.comb) == len(out.compounds) && len(out.comb) > 0 {
				// A child combinator written with spaces around it
				// replaces the descendant combinator the space added.
				out.comb[len(out.comb)-1] = '>'
			} else {
				return cssSel{}, false
			}
			for i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t') {
				i++
			}
		case ' ', '\t', '\n', '\r':
			if cur.Len() > 0 {
				if !flush() {
					return cssSel{}, false
				}
				out.comb = append(out.comb, ' ')
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		if !flush() {
			return cssSel{}, false
		}
	}
	if len(out.compounds) == 0 || len(out.comb) != len(out.compounds)-1 {
		return cssSel{}, false
	}
	// A trailing child combinator has no right side to match.
	for _, c := range out.comb {
		if c != ' ' && c != '>' {
			return cssSel{}, false
		}
	}
	return out, true
}

func parseCSSCompound(s string) (cssCompound, bool) {
	if s == "" {
		return cssCompound{}, false
	}
	var c cssCompound
	i := 0
	if s[i] != '.' && s[i] != '#' && s[i] != '*' {
		j := i
		for j < len(s) && s[j] != '.' && s[j] != '#' {
			j++
		}
		c.tag = strings.ToLower(s[i:j])
		i = j
	} else if s[i] == '*' {
		i++
	}
	for i < len(s) {
		kind := s[i]
		if kind != '.' && kind != '#' {
			return cssCompound{}, false
		}
		j := i + 1
		for j < len(s) && s[j] != '.' && s[j] != '#' {
			j++
		}
		name := s[i+1 : j]
		if name == "" {
			return cssCompound{}, false
		}
		if kind == '#' {
			c.id = name
		} else {
			c.classes = append(c.classes, name)
		}
		i = j
	}
	if c.tag == "*" {
		c.tag = ""
	}
	return c, true
}

func (s cssSel) specificity() int {
	n := 0
	for _, c := range s.compounds {
		if c.id != "" {
			n += 100
		}
		n += 10 * len(c.classes)
		if c.tag != "" {
			n++
		}
	}
	return n
}

// matches reports whether n, whose ancestry is chain (root first, n last),
// matches the selector.
func (s cssSel) matches(n *htmlNode, chain []*htmlNode) bool {
	ci := len(s.compounds) - 1
	ni := len(chain) - 1
	if !s.compounds[ci].matches(chain[ni]) {
		return false
	}
	for ci > 0 {
		ci--
		switch s.comb[ci] {
		case '>':
			ni--
			if ni < 0 || !s.compounds[ci].matches(chain[ni]) {
				return false
			}
		default:
			found := false
			for ni--; ni >= 0; ni-- {
				if s.compounds[ci].matches(chain[ni]) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

func (c cssCompound) matches(n *htmlNode) bool {
	if n == nil || n.tag == "#text" {
		return false
	}
	if c.tag != "" && n.tag != c.tag {
		return false
	}
	if c.id != "" && n.attr("id") != c.id {
		return false
	}
	if len(c.classes) > 0 {
		have := strings.Fields(n.attr("class"))
		for _, want := range c.classes {
			ok := false
			for _, h := range have {
				if h == want {
					ok = true
					break
				}
			}
			if !ok {
				return false
			}
		}
	}
	return true
}

// parseCSSDecls parses a declaration block into whitelisted properties.
func parseCSSDecls(src string) cssStyle {
	var st cssStyle
	for _, decl := range splitTop(src, ';') {
		prop, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		prop = strings.ToLower(strings.TrimSpace(prop))
		value = strings.TrimSpace(value)
		if strings.HasSuffix(strings.ToLower(value), "!important") {
			value = strings.TrimSpace(value[:len(value)-len("!important")])
		}
		applyCSSDecl(&st, prop, value)
	}
	return st
}

func applyCSSDecl(st *cssStyle, prop, value string) {
	v := strings.ToLower(strings.TrimSpace(value))
	switch prop {
	case "color":
		if c, ok := parseCSSColor(v); ok {
			st.setColor, st.color = true, c
		}
	case "background-color":
		if c, ok := parseCSSColor(v); ok {
			st.setBg, st.bg = true, c
		}
	case "background":
		// The color of a background shorthand, if it has one; images are
		// left out as the editor does not load CSS images.
		if fields := strings.Fields(v); len(fields) > 0 {
			if c, ok := parseCSSColor(fields[0]); ok {
				st.setBg, st.bg = true, c
			}
		}
	case "font-size":
		if s, ok := parseCSSSize(v); ok {
			st.setSize, st.size = true, s
		}
	case "font-weight":
		if w, ok := parseCSSWeight(v); ok {
			st.setW, st.weight = true, w
		}
	case "font-style":
		switch v {
		case "italic", "oblique":
			st.italic = 1
		case "normal":
			st.italic = -1
		}
	case "font-family":
		if isMonoFamily(v) {
			st.mono = 1
		} else {
			st.mono = -1
		}
	case "text-decoration", "text-decoration-line":
		underline, strike := false, false
		for _, f := range strings.Fields(v) {
			switch f {
			case "underline", "overline":
				underline = true
			case "line-through":
				strike = true
			case "none":
				underline, strike = false, false
			}
		}
		if underline {
			st.underline = 1
		} else if v == "none" {
			st.underline = -1
		}
		if strike {
			st.strike = 1
		}
	case "text-align":
		switch v {
		case "left", "start":
			st.setAlign, st.align = true, ui.Start
		case "center":
			st.setAlign, st.align = true, ui.Center
		case "right", "end":
			st.setAlign, st.align = true, ui.End
		case "justify":
			st.setAlign, st.align = true, ui.Start
		}
	case "display":
		if v == "none" {
			st.none = true
		}
	case "font":
		// Enough of the shorthand for the common "italic bold 14px/1.5
		// monospace" form: style, weight, size and family.
		fields := strings.Fields(v)
		for _, f := range fields {
			switch {
			case f == "italic" || f == "oblique":
				st.italic = 1
			case f == "bold":
				st.setW, st.weight = true, 700
			case isMonoFamily(f):
				st.mono = 1
			}
		}
		for _, f := range fields {
			size := strings.SplitN(f, "/", 2)[0]
			if s, ok := parseCSSSize(size); ok {
				st.setSize, st.size = true, s
				break
			}
		}
	}
}

func isMonoFamily(v string) bool {
	return strings.Contains(v, "monospace") || strings.Contains(v, "mono")
}

func parseCSSWeight(v string) (int, bool) {
	switch v {
	case "normal":
		return 400, true
	case "bold", "bolder":
		return 700, true
	case "lighter":
		return 300, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 1000 {
		return 0, false
	}
	return n, true
}

func parseCSSSize(v string) (cssSize, bool) {
	units := []struct {
		suffix string
		unit   byte
		scale  float32
	}{{"px", 'p', 1}, {"pt", 't', 1}, {"rem", 'r', 1}, {"em", 'e', 1}, {"%", '%', 1}}
	keywords := map[string]float32{
		"xx-small": 0.6, "x-small": 0.75, "small": 0.875, "medium": 1,
		"large": 1.125, "x-large": 1.5, "xx-large": 2, "smaller": 0.833, "larger": 1.2,
	}
	if f, ok := keywords[v]; ok {
		return cssSize{v: f, unit: 'e'}, true
	}
	for _, u := range units {
		if strings.HasSuffix(v, u.suffix) {
			n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(v, u.suffix)), 32)
			if err != nil || n <= 0 {
				return cssSize{}, false
			}
			return cssSize{v: float32(n) * u.scale, unit: u.unit}, true
		}
	}
	return cssSize{}, false
}

// parseCSSColor parses the color syntaxes the editor can paint.
func parseCSSColor(v string) (cssColor, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return cssColor{}, false
	}
	if v == "currentcolor" {
		return cssColor{current: true}, true
	}
	if v == "transparent" {
		return cssColor{c: ui.RGBA(0, 0, 0, 0)}, true
	}
	if c, ok := cssNamedColors[v]; ok {
		return cssColor{c: c}, true
	}
	if strings.HasPrefix(v, "#") {
		return parseHexColor(v[1:])
	}
	if strings.HasPrefix(v, "rgb(") || strings.HasPrefix(v, "rgba(") {
		open := strings.IndexByte(v, '(')
		close := strings.LastIndexByte(v, ')')
		if open < 0 || close < open {
			return cssColor{}, false
		}
		parts := splitTop(v[open+1:close], ',')
		if len(parts) < 3 {
			return cssColor{}, false
		}
		var ch [3]uint8
		for i := 0; i < 3; i++ {
			p := strings.TrimSpace(parts[i])
			if strings.HasSuffix(p, "%") {
				n, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 32)
				if err != nil {
					return cssColor{}, false
				}
				ch[i] = uint8(clampFloat(float32(n)*2.55, 0, 255))
			} else {
				n, err := strconv.ParseFloat(p, 32)
				if err != nil {
					return cssColor{}, false
				}
				ch[i] = uint8(clampFloat(float32(n), 0, 255))
			}
		}
		a := float32(1)
		if len(parts) >= 4 {
			p := strings.TrimSpace(parts[3])
			if strings.HasSuffix(p, "%") {
				n, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 32)
				if err != nil {
					return cssColor{}, false
				}
				a = float32(n / 100)
			} else {
				n, err := strconv.ParseFloat(p, 32)
				if err != nil {
					return cssColor{}, false
				}
				a = float32(n)
			}
		}
		return cssColor{c: ui.RGBA(ch[0], ch[1], ch[2], clampFloat(a, 0, 1))}, true
	}
	return cssColor{}, false
}

func parseHexColor(h string) (cssColor, bool) {
	for _, r := range h {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return cssColor{}, false
		}
	}
	dig := func(i int) uint8 {
		n, _ := strconv.ParseUint(h[i:i+1], 16, 8)
		return uint8(n) * 17
	}
	switch len(h) {
	case 3:
		return cssColor{c: ui.RGB(dig(0), dig(1), dig(2))}, true
	case 4:
		a, _ := strconv.ParseUint(h[3:4], 16, 8)
		return cssColor{c: ui.RGBA(dig(0), dig(1), dig(2), float32(a*17)/255)}, true
	case 6:
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return cssColor{}, false
		}
		return cssColor{c: ui.RGB(uint8(n>>16), uint8(n>>8), uint8(n))}, true
	case 8:
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return cssColor{}, false
		}
		return cssColor{c: ui.RGBA(uint8(n>>24), uint8(n>>16), uint8(n>>8), float32(n&0xff)/255)}, true
	}
	return cssColor{}, false
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// cssNamedColors holds the names the editor accepts, including the basic 16
// and the common web colors.
var cssNamedColors = map[string]ui.Color{
	"black":         ui.RGB(0, 0, 0),
	"silver":        ui.RGB(192, 192, 192),
	"gray":          ui.RGB(128, 128, 128),
	"grey":          ui.RGB(128, 128, 128),
	"white":         ui.RGB(255, 255, 255),
	"maroon":        ui.RGB(128, 0, 0),
	"red":           ui.RGB(255, 0, 0),
	"purple":        ui.RGB(128, 0, 128),
	"fuchsia":       ui.RGB(255, 0, 255),
	"magenta":       ui.RGB(255, 0, 255),
	"green":         ui.RGB(0, 128, 0),
	"lime":          ui.RGB(0, 255, 0),
	"olive":         ui.RGB(128, 128, 0),
	"yellow":        ui.RGB(255, 255, 0),
	"navy":          ui.RGB(0, 0, 128),
	"blue":          ui.RGB(0, 0, 255),
	"teal":          ui.RGB(0, 128, 128),
	"aqua":          ui.RGB(0, 255, 255),
	"cyan":          ui.RGB(0, 255, 255),
	"orange":        ui.RGB(255, 165, 0),
	"gold":          ui.RGB(255, 215, 0),
	"pink":          ui.RGB(255, 192, 203),
	"brown":         ui.RGB(165, 42, 42),
	"indigo":        ui.RGB(75, 0, 130),
	"violet":        ui.RGB(238, 130, 238),
	"beige":         ui.RGB(245, 245, 220),
	"ivory":         ui.RGB(255, 255, 240),
	"khaki":         ui.RGB(240, 230, 140),
	"coral":         ui.RGB(255, 127, 80),
	"salmon":        ui.RGB(250, 128, 114),
	"tomato":        ui.RGB(255, 99, 71),
	"crimson":       ui.RGB(220, 20, 60),
	"darkred":       ui.RGB(139, 0, 0),
	"darkgreen":     ui.RGB(0, 100, 0),
	"darkblue":      ui.RGB(0, 0, 139),
	"darkgray":      ui.RGB(169, 169, 169),
	"darkgrey":      ui.RGB(169, 169, 169),
	"lightgray":     ui.RGB(211, 211, 211),
	"lightgrey":     ui.RGB(211, 211, 211),
	"lightblue":     ui.RGB(173, 216, 230),
	"lightgreen":    ui.RGB(144, 238, 144),
	"lightyellow":   ui.RGB(255, 255, 224),
	"lightpink":     ui.RGB(255, 182, 193),
	"steelblue":     ui.RGB(70, 130, 180),
	"skyblue":       ui.RGB(135, 206, 235),
	"royalblue":     ui.RGB(65, 105, 225),
	"seagreen":      ui.RGB(46, 139, 87),
	"forestgreen":   ui.RGB(34, 139, 34),
	"goldenrod":     ui.RGB(218, 165, 32),
	"chocolate":     ui.RGB(210, 105, 30),
	"slategray":     ui.RGB(112, 128, 144),
	"slategrey":     ui.RGB(112, 128, 144),
	"whitesmoke":    ui.RGB(245, 245, 245),
	"gainsboro":     ui.RGB(220, 220, 220),
	"rebeccapurple": ui.RGB(102, 51, 153),
	"transparent":   ui.RGBA(0, 0, 0, 0),
}
