package mdedit

// TeX math for the editor: a tokenizer and parser for a useful subset of
// LaTeX math into a node tree, laid out in DIPs as baseline boxes by
// mathlayout.go and painted with ui.Painter by mathpaint.go. A second walk
// produces a single-line Unicode approximation for screen readers and inline
// placeholders.
//
// Layout measures text by shaping it (mathfont.go) instead of guessing
// advances, so atoms, scripts and rules line up with the glyphs around them.

import (
	"math"
	"strings"
	"unicode"
)

// Layout constants, in ems of the current size.
const (
	mtScriptScale = 0.70 // scripts
	mtFracScale   = 0.85 // numerator/denominator
	mtRuleRatio   = 0.05 // rule thickness
	mtMaxDepth    = 64   // parser recursion guard
	mtDefaultSize = 20
)

// ---------------------------------------------------------------------------
// Tokenizer

type mtTokKind int

const (
	mtTokEOF mtTokKind = iota
	mtTokChar
	mtTokCmd
	mtTokLBrace
	mtTokRBrace
	mtTokSup
	mtTokSub
	mtTokAmp
	mtTokSpace
)

type mtTok struct {
	kind mtTokKind
	text string
}

// mtTokenize keeps whitespace as one space token (math ignores it, \text does
// not), and turns a backslash plus letters into one command token.
func mtTokenize(src string) []mtTok {
	rs := []rune(src)
	toks := make([]mtTok, 0, len(rs)+1)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			for i < len(rs) && (rs[i] == ' ' || rs[i] == '\t' || rs[i] == '\n' || rs[i] == '\r') {
				i++
			}
			toks = append(toks, mtTok{mtTokSpace, " "})
		case r == '%':
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case r == '\\':
			i++
			if i >= len(rs) {
				toks = append(toks, mtTok{mtTokCmd, ""})
				break
			}
			if unicode.IsLetter(rs[i]) {
				s := i
				for i < len(rs) && unicode.IsLetter(rs[i]) {
					i++
				}
				toks = append(toks, mtTok{mtTokCmd, string(rs[s:i])})
			} else {
				toks = append(toks, mtTok{mtTokCmd, string(rs[i])})
				i++
			}
		case r == '{':
			toks, i = append(toks, mtTok{mtTokLBrace, "{"}), i+1
		case r == '}':
			toks, i = append(toks, mtTok{mtTokRBrace, "}"}), i+1
		case r == '^':
			toks, i = append(toks, mtTok{mtTokSup, "^"}), i+1
		case r == '_':
			toks, i = append(toks, mtTok{mtTokSub, "_"}), i+1
		case r == '&':
			toks, i = append(toks, mtTok{mtTokAmp, "&"}), i+1
		default:
			toks, i = append(toks, mtTok{mtTokChar, string(r)}), i+1
		}
	}
	return append(toks, mtTok{kind: mtTokEOF})
}

// ---------------------------------------------------------------------------
// Node tree

type mtNodeKind int

const (
	mtRowNode mtNodeKind = iota
	mtSymNode
	mtTextNode
	mtSpaceNode
	mtBreakNode
	mtFracNode
	mtSqrtNode
	mtScriptNode
	mtBigOpNode
	mtDelimNode
	mtOverlineNode
	mtUnderlineNode
	mtAccentNode
	mtBinomNode
	mtMatrixNode
)

type mtNode struct {
	kind   mtNodeKind
	kids   []*mtNode
	rows   [][]*mtNode // a matrix's cells, row by row
	text   string      // symbol, literal text, or left delimiter
	text2  string      // right delimiter
	factor float32     // spacing in ems
	alt    string      // accent kind, environment name, or operator word
	style  mathStyle   // how \text and the style commands are set
}

func mtRow(kids ...*mtNode) *mtNode { return &mtNode{kind: mtRowNode, kids: kids} }
func mtSym(s string) *mtNode        { return &mtNode{kind: mtSymNode, text: s} }
func mtSp(f float32) *mtNode        { return &mtNode{kind: mtSpaceNode, factor: f} }
func mtKid(n *mtNode, i int) *mtNode {
	if n == nil || i < 0 || i >= len(n.kids) {
		return nil
	}
	return n.kids[i]
}

// ---------------------------------------------------------------------------
// Parser

type mtParser struct {
	toks  []mtTok
	pos   int
	depth int
}

// mtParse normalizes tex, tokenizes it, and returns the root row. ok is false
// only for empty input; malformed input yields a best-effort tree.
func mtParse(tex string) (*mtNode, bool) {
	src := mtNormalize(tex)
	if strings.TrimSpace(src) == "" {
		return nil, false
	}
	p := &mtParser{toks: mtTokenize(src)}
	return mtRow(p.parseSeq(false, false)...), true
}

// mtNormalize strips one surrounding math delimiter pair.
func mtNormalize(tex string) string {
	s := strings.TrimSpace(tex)
	switch {
	case len(s) >= 4 && strings.HasPrefix(s, "$$") && strings.HasSuffix(s, "$$"):
		return strings.TrimSpace(s[2 : len(s)-2])
	case len(s) >= 2 && strings.HasPrefix(s, `\[`) && strings.HasSuffix(s, `\]`):
		return strings.TrimSpace(s[2 : len(s)-2])
	case len(s) >= 2 && strings.HasPrefix(s, `\(`) && strings.HasSuffix(s, `\)`):
		return strings.TrimSpace(s[2 : len(s)-2])
	case len(s) >= 2 && s[0] == '$' && s[len(s)-1] == '$':
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func (p *mtParser) peek() mtTok { return p.toks[p.pos] }

func (p *mtParser) next() mtTok {
	t := p.toks[p.pos]
	if t.kind != mtTokEOF {
		p.pos++
	}
	return t
}

func (p *mtParser) skipSpaces() {
	for p.peek().kind == mtTokSpace {
		p.pos++
	}
}

func (p *mtParser) peekCmd(name string) bool {
	t := p.peek()
	return t.kind == mtTokCmd && t.text == name
}

// parseSeq reads atoms until EOF, a closing brace, or the requested stop
// token, which is left for the caller.
func (p *mtParser) parseSeq(stopRight, stopBracket bool) []*mtNode {
	return p.parseSeqStop(func(t mtTok) bool {
		if stopRight && t.kind == mtTokCmd && t.text == "right" {
			return true
		}
		if stopBracket && t.kind == mtTokChar && t.text == "]" {
			return true
		}
		return false
	})
}

// parseSeqStop reads atoms until EOF, a closing brace, or stop says so,
// leaving the stopping token for the caller. A matrix cell stops at & and \\.
func (p *mtParser) parseSeqStop(stop func(mtTok) bool) []*mtNode {
	var out []*mtNode
	for {
		t := p.peek()
		if t.kind == mtTokEOF || t.kind == mtTokRBrace || stop(t) {
			return out
		}
		if t.kind == mtTokSpace || (!stop(t) && t.kind == mtTokAmp) {
			p.next()
			continue
		}
		if t.kind == mtTokSup || t.kind == mtTokSub {
			out = append(out, p.parseScripts(mtRow()))
			continue
		}
		start := p.pos
		if atom := p.parseAtom(); atom != nil {
			out = append(out, p.parseScripts(atom))
		}
		if p.pos == start {
			p.next()
		}
	}
}

// parseScripts attaches ^, _ and primes to base. Both scripts sit side by side
// to the right of the base, except under a big operator, where they stack.
func (p *mtParser) parseScripts(base *mtNode) *mtNode {
	var sup, sub *mtNode
	for {
		save := p.pos
		p.skipSpaces()
		t := p.peek()
		switch {
		case t.kind == mtTokSup:
			p.next()
			sup = mtMergeScript(sup, p.parseScriptArg())
			continue
		case t.kind == mtTokSub:
			p.next()
			sub = mtMergeScript(sub, p.parseScriptArg())
			continue
		case t.kind == mtTokChar && t.text == "'":
			p.next()
			sup = mtMergeScript(sup, mtSym("′"))
			continue
		case t.kind == mtTokCmd && mtIsScriptModifier(t.text):
			p.next() // \limits, \nolimits, \displaystyle, ...
			continue
		}
		p.pos = save
		break
	}
	if sup == nil && sub == nil {
		return base
	}
	if base == nil {
		base = mtRow()
	}
	return &mtNode{kind: mtScriptNode, kids: []*mtNode{base, sup, sub}}
}

func mtMergeScript(old, add *mtNode) *mtNode {
	if old == nil {
		return add
	}
	if add == nil {
		return old
	}
	return mtRow(old, add)
}

func mtIsScriptModifier(name string) bool {
	switch name {
	case "limits", "nolimits", "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle":
		return true
	}
	return false
}

func (p *mtParser) parseScriptArg() *mtNode {
	p.skipSpaces()
	if p.peek().kind == mtTokEOF || p.peek().kind == mtTokRBrace {
		return mtRow()
	}
	if p.peek().kind == mtTokLBrace {
		return p.parseGroup()
	}
	start := p.pos
	a := p.parseAtom()
	if a == nil {
		if p.pos == start {
			p.next()
		}
		return mtRow()
	}
	return a
}

func (p *mtParser) parseGroup() *mtNode {
	p.next()
	kids := p.parseSeq(false, false)
	if p.peek().kind == mtTokRBrace {
		p.next()
	}
	return mtRow(kids...)
}

// parseArg reads a braced group, or one atom when no brace follows (\frac12).
func (p *mtParser) parseArg() *mtNode {
	p.skipSpaces()
	if p.peek().kind == mtTokEOF || p.peek().kind == mtTokRBrace {
		return mtRow()
	}
	if p.peek().kind == mtTokLBrace {
		return p.parseGroup()
	}
	start := p.pos
	a := p.parseAtom()
	if a == nil {
		if p.pos == start {
			p.next()
		}
		return mtRow()
	}
	return a
}

func (p *mtParser) parseOptionalIndex() *mtNode {
	p.skipSpaces()
	if !(p.peek().kind == mtTokChar && p.peek().text == "[") {
		return nil
	}
	p.next()
	kids := p.parseSeq(false, true)
	if p.peek().kind == mtTokChar && p.peek().text == "]" {
		p.next()
	}
	return mtRow(kids...)
}

func (p *mtParser) parseAtom() *mtNode {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > mtMaxDepth {
		t := p.next()
		if t.kind == mtTokLBrace {
			p.skipGroupBody()
		}
		return nil
	}
	t := p.peek()
	switch t.kind {
	case mtTokLBrace:
		return p.parseGroup()
	case mtTokRBrace:
		p.next()
		return nil
	case mtTokChar:
		p.next()
		s := t.text
		// A run of letters or a run of digits becomes one symbol: "sin" stays
		// a word, while "2x" is a number followed by a variable, as TeX reads
		// it, so that the variable can be italic.
		first := []rune(s)[0]
		if unicode.IsLetter(first) {
			for p.peek().kind == mtTokChar && mtCharIsLetter(p.peek().text) {
				s += p.next().text
			}
		} else if unicode.IsDigit(first) {
			for p.peek().kind == mtTokChar && mtCharIsDigit(p.peek().text) {
				s += p.next().text
			}
		}
		switch s {
		case "~":
			return mtSp(0.33)
		case "-":
			return mtSym("−")
		case "'":
			return mtSym("′")
		}
		return mtSym(mtMapChar(s))
	case mtTokCmd:
		return p.parseCommand()
	}
	p.next()
	return nil
}

func mtCharIsLetter(s string) bool {
	rs := []rune(s)
	return len(rs) == 1 && unicode.IsLetter(rs[0])
}

func mtCharIsDigit(s string) bool {
	rs := []rune(s)
	return len(rs) == 1 && unicode.IsDigit(rs[0])
}

// mtAccentKinds maps the accent commands to the glyph drawn above their base.
var mtAccentKinds = map[string]string{
	"hat": "hat", "widehat": "hat", "check": "check", "tilde": "tilde",
	"widetilde": "tilde", "acute": "acute", "grave": "grave", "breve": "breve",
	"dot": "dot", "ddot": "ddot", "vec": "vec", "bar": "bar",
}

// parseCommand consumes one command token. Unknown commands render their bare
// name, which keeps typos visible.
func (p *mtParser) parseCommand() *mtNode {
	name := p.next().text
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		num, den := p.parseArg(), p.parseArg()
		return &mtNode{kind: mtFracNode, kids: []*mtNode{num, den}}
	case "binom", "dbinom", "tbinom":
		num, den := p.parseArg(), p.parseArg()
		return &mtNode{kind: mtBinomNode, kids: []*mtNode{num, den}}
	case "sqrt":
		idx, body := p.parseOptionalIndex(), p.parseArg()
		return &mtNode{kind: mtSqrtNode, kids: []*mtNode{idx, body}}
	case "left":
		left := p.parseDelim()
		body := p.parseSeq(true, false)
		right := ""
		if p.peekCmd("right") {
			p.next()
			right = p.parseDelim()
		}
		return &mtNode{kind: mtDelimNode, text: left, text2: right, kids: []*mtNode{mtRow(body...)}}
	case "right":
		return nil
	case "middle":
		p.parseDelim()
		return nil
	case "overline":
		return &mtNode{kind: mtOverlineNode, kids: []*mtNode{p.parseArg()}}
	case "underline":
		return &mtNode{kind: mtUnderlineNode, kids: []*mtNode{p.parseArg()}}
	case "text", "mbox", "textrm":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleText}
	case "mathrm", "operatorname":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleUp}
	case "mathbf", "bm":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleBold}
	case "mathit":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleVar}
	case "mathsf":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleSans}
	case "mathtt":
		return &mtNode{kind: mtTextNode, text: p.parseRawGroup(), style: mathStyleMono}
	case "begin":
		return p.parseEnvironment(strings.TrimSpace(p.parseRawGroup()))
	case "end":
		p.parseRawGroup()
		return nil
	case "limits", "nolimits", "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle":
		return nil
	case ",", ":", ";", ">", " ":
		return mtSp(0.22)
	case "!":
		return mtSp(-0.17)
	case "quad":
		return mtSp(1)
	case "qquad":
		return mtSp(2)
	case "enspace":
		return mtSp(0.5)
	case "thinspace":
		return mtSp(0.17)
	case "medspace":
		return mtSp(0.22)
	case "thickspace":
		return mtSp(0.28)
	case "negthinspace":
		return mtSp(-0.17)
	case "\\", "newline", "cr":
		return &mtNode{kind: mtBreakNode}
	case "{", "}", "%", "&", "_", "#", "$", "|":
		return mtSym(name)
	}
	if kind, ok := mtAccentKinds[name]; ok {
		return &mtNode{kind: mtAccentNode, alt: kind, kids: []*mtNode{p.parseArg()}}
	}
	if mtLimitWords[name] {
		return &mtNode{kind: mtBigOpNode, text: name, alt: "word"}
	}
	if sym, ok := mtSymbols[name]; ok {
		if mtBigOps[name] {
			return &mtNode{kind: mtBigOpNode, text: sym, alt: "glyph"}
		}
		return mtSym(sym)
	}
	if name == "" {
		return nil
	}
	return mtSym(name)
}

// parseEnvironment parses \begin{env} ... \end{env}. The matrix family, cases
// and the alignment environments become matrices; anything else keeps its body
// as rows so no text is lost.
func (p *mtParser) parseEnvironment(env string) *mtNode {
	name := strings.TrimSuffix(strings.TrimSpace(env), "*")
	if name == "array" || name == "alignedat" || name == "alignat" {
		p.skipBracketGroup() // column specification
	}
	rows := p.parseEnvRows()
	if len(rows) == 0 {
		return nil
	}
	return &mtNode{kind: mtMatrixNode, alt: name, rows: rows}
}

// parseEnvRows reads a matrix body: cells split by &, rows by \\ and ended by
// \end.
func (p *mtParser) parseEnvRows() [][]*mtNode {
	var rows [][]*mtNode
	var row []*mtNode
	for {
		cell := p.parseSeqStop(func(t mtTok) bool {
			if t.kind == mtTokAmp || t.kind == mtTokEOF {
				return true
			}
			return t.kind == mtTokCmd && (t.text == "\\" || t.text == "end")
		})
		row = append(row, mtRow(cell...))
		t := p.peek()
		switch {
		case t.kind == mtTokAmp:
			p.next()
			continue
		case t.kind == mtTokCmd && t.text == "\\":
			p.next()
			p.skipBracketGroup()
			rows = append(rows, row)
			row = nil
			continue
		case t.kind == mtTokCmd && t.text == "end":
			p.next()
			p.parseRawGroup()
			rows = append(rows, row)
			return rows
		default:
			rows = append(rows, row)
			return rows
		}
	}
}

// skipBracketGroup consumes an optional [..] argument, as in \\[2pt].
func (p *mtParser) skipBracketGroup() {
	save := p.pos
	p.skipSpaces()
	if !(p.peek().kind == mtTokChar && p.peek().text == "[") {
		p.pos = save
		return
	}
	p.next()
	p.parseSeq(false, true)
	if p.peek().kind == mtTokChar && p.peek().text == "]" {
		p.next()
	}
}

func (p *mtParser) skipGroupBody() {
	for depth := 1; depth > 0; {
		switch p.next().kind {
		case mtTokEOF:
			return
		case mtTokLBrace:
			depth++
		case mtTokRBrace:
			depth--
		}
	}
}

func (p *mtParser) parseDelim() string {
	p.skipSpaces()
	t := p.peek()
	switch t.kind {
	case mtTokChar:
		p.next()
		if t.text == "." {
			return ""
		}
		return mtMapChar(t.text)
	case mtTokCmd:
		p.next()
		switch t.text {
		case ".", "\\":
			return ""
		case "{", "}":
			return t.text
		case "|":
			return "‖"
		case "langle", "rangle", "lfloor", "rfloor", "lceil", "rceil", "vert", "Vert",
			"lvert", "rvert", "lbrace", "rbrace", "lbrack", "rbrack":
			return mtSymbols[t.text]
		}
		if s, ok := mtSymbols[t.text]; ok {
			return s
		}
		return t.text
	case mtTokLBrace:
		p.next()
		return "{"
	case mtTokRBrace:
		p.next()
		return "}"
	}
	return ""
}

// parseRawGroup reads a balanced braced group as literal text for \text.
func (p *mtParser) parseRawGroup() string {
	p.skipSpaces()
	if p.peek().kind != mtTokLBrace {
		t := p.next()
		if t.kind == mtTokCmd {
			return mtCmdText(t.text)
		}
		return t.text
	}
	p.next()
	var b strings.Builder
	for depth := 1; depth > 0; {
		t := p.next()
		switch t.kind {
		case mtTokEOF:
			return strings.TrimSpace(b.String())
		case mtTokRBrace:
			if depth--; depth == 0 {
				return strings.TrimSpace(b.String())
			}
			b.WriteString("}")
		case mtTokLBrace:
			depth++
			b.WriteString("{")
		case mtTokSpace:
			b.WriteString(" ")
		case mtTokChar:
			b.WriteString(t.text)
		case mtTokSup:
			b.WriteString("^")
		case mtTokSub:
			b.WriteString("_")
		case mtTokAmp:
			b.WriteString("&")
		case mtTokCmd:
			b.WriteString(mtCmdText(t.text))
		}
	}
	return ""
}

func mtCmdText(name string) string {
	if sym, ok := mtSymbols[name]; ok {
		return sym
	}
	switch name {
	case "\\":
		return " "
	case "{", "}", "%", "&", "_", "#", "$", "|":
		return name
	case "quad":
		return "  "
	}
	return name
}

func mtMapChar(s string) string {
	switch s {
	case "*":
		return "∗"
	}
	return s
}

func mtRuneIsWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// ---------------------------------------------------------------------------
// Supported commands and symbols

var mtBigOps = map[string]bool{
	"sum": true, "prod": true, "coprod": true, "int": true, "iint": true,
	"iiint": true, "oint": true, "bigcup": true, "bigcap": true,
	"bigodot": true, "bigoplus": true, "bigotimes": true, "bigsqcup": true,
	"bigvee": true, "bigwedge": true,
}

// mtLimitWords are operators written as words, whose scripts stack above and
// below them.
var mtLimitWords = map[string]bool{
	"lim": true, "limsup": true, "liminf": true, "max": true, "min": true,
	"sup": true, "inf": true, "det": true, "gcd": true, "Pr": true,
}

// mtFuncWords are upright words that are not operators with limits; they keep
// the thin space TeX puts after a function name.
var mtFuncWords = map[string]bool{
	"sin": true, "cos": true, "tan": true, "cot": true, "sec": true, "csc": true,
	"arcsin": true, "arccos": true, "arctan": true, "sinh": true, "cosh": true,
	"tanh": true, "coth": true, "log": true, "ln": true, "lg": true, "exp": true,
	"arg": true, "deg": true, "dim": true, "hom": true, "ker": true, "mod": true,
	"bmod": true,
}

var mtSymbols = map[string]string{
	// Greek
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε",
	"varepsilon": "ε", "zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ",
	"iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ",
	"omicron": "ο", "pi": "π", "varpi": "ϖ", "rho": "ρ", "varrho": "ϱ",
	"sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ", "phi": "φ",
	"varphi": "ϕ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
	"Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ",
	"Omega": "Ω",
	// Operators and relations
	"cdot": "·", "times": "×", "div": "÷", "pm": "±", "mp": "∓",
	"ast": "∗", "star": "⋆", "circ": "∘", "bullet": "•", "setminus": "∖",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "neq": "≠", "ne": "≠",
	"approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫",
	// Arrows
	"to": "→", "rightarrow": "→", "leftarrow": "←", "gets": "←",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "leftrightarrow": "↔",
	"Leftrightarrow": "⇔", "mapsto": "↦", "uparrow": "↑", "downarrow": "↓",
	// Big operators
	"sum": "∑", "prod": "∏", "coprod": "∐", "int": "∫", "iint": "∬",
	"iiint": "∭", "oint": "∮", "bigcup": "⋃", "bigcap": "⋂",
	"bigodot": "⨀", "bigoplus": "⨁", "bigotimes": "⨂", "bigsqcup": "⨄",
	"bigvee": "⋁", "bigwedge": "⋀",
	// Misc
	"partial": "∂", "nabla": "∇", "forall": "∀", "exists": "∃", "nexists": "∄",
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "subseteq": "⊆",
	"supset": "⊃", "supseteq": "⊇", "cup": "∪", "cap": "∩",
	"emptyset": "∅", "varnothing": "∅", "infty": "∞", "ldots": "…",
	"dots": "…", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱", "degree": "°",
	"angle": "∠", "measuredangle": "∡", "perp": "⊥", "parallel": "∥",
	"mid": "|", "nmid": "∤", "langle": "⟨", "rangle": "⟩", "lfloor": "⌊",
	"rfloor": "⌋", "lceil": "⌈", "rceil": "⌉", "vert": "|", "Vert": "‖",
	"lvert": "|", "rvert": "|", "lbrack": "[", "rbrack": "]",
	"lbrace": "{", "rbrace": "}",
	"therefore": "∴", "because": "∵", "aleph": "ℵ", "hbar": "ℏ", "ell": "ℓ",
	"Re": "ℜ", "Im": "ℑ", "wp": "℘", "prime": "′", "backslash": "\\",
	"clubsuit": "♣", "diamondsuit": "♢", "heartsuit": "♡", "spadesuit": "♠",
}

// ---------------------------------------------------------------------------
// Content and the single-line Unicode approximation

func mtHasContent(n *mtNode) bool {
	if n == nil {
		return false
	}
	switch n.kind {
	case mtSymNode, mtTextNode, mtBigOpNode:
		return strings.TrimSpace(n.text) != ""
	case mtRowNode:
		for _, k := range n.kids {
			if mtHasContent(k) {
				return true
			}
		}
		return false
	case mtMatrixNode:
		for _, row := range n.rows {
			for _, cell := range row {
				if mtHasContent(cell) {
					return true
				}
			}
		}
		return false
	case mtFracNode, mtSqrtNode, mtScriptNode, mtDelimNode, mtOverlineNode,
		mtUnderlineNode, mtAccentNode, mtBinomNode:
		return true
	}
	return false
}

// mathFallbackText returns a readable single-line Unicode approximation of tex
// (for screen readers and inline placeholders). It never panics.
func mathFallbackText(tex string) string {
	root, ok := mtParse(tex)
	if !ok {
		return ""
	}
	s := strings.NewReplacer("\r", " ", "\n", " ").Replace(mtPlain(root))
	return strings.Join(strings.Fields(s), " ")
}

// mtAccentMarks is the combining mark that stands for an accent in the
// fallback text.
var mtAccentMarks = map[string]string{
	"hat": "\u0302", "check": "\u030c", "tilde": "\u0303", "acute": "\u0301",
	"grave": "\u0300", "breve": "\u0306", "dot": "\u0307", "ddot": "\u0308",
	"vec": "\u20d7", "bar": "\u0305",
}

func mtPlain(n *mtNode) string {
	if n == nil {
		return ""
	}
	switch n.kind {
	case mtRowNode:
		var b strings.Builder
		prev := ""
		for _, k := range n.kids {
			if k == nil {
				continue
			}
			if k.kind == mtBreakNode {
				if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
					b.WriteString(" ")
				}
				prev = ""
				continue
			}
			s := mtPlain(k)
			if s == "" {
				continue
			}
			if prev != "" && !strings.HasSuffix(prev, " ") && !strings.HasPrefix(s, " ") &&
				(mtIsRelation(prev) || mtIsRelation(s) || mtIsBinary(prev) || mtIsBinary(s)) {
				b.WriteString(" ")
			}
			b.WriteString(s)
			prev = s
		}
		return b.String()
	case mtSymNode, mtTextNode, mtBigOpNode:
		return n.text
	case mtSpaceNode:
		if n.factor >= 2 {
			return "  "
		}
		if n.factor <= 0 {
			return ""
		}
		return " "
	case mtBreakNode:
		return " "
	case mtFracNode:
		return mtPlainArg(mtKid(n, 0)) + "/" + mtPlainArg(mtKid(n, 1))
	case mtBinomNode:
		return "(" + mtPlain(mtKid(n, 0)) + " choose " + mtPlain(mtKid(n, 1)) + ")"
	case mtSqrtNode:
		return mtPlain(mtKid(n, 0)) + "√(" + mtPlain(mtKid(n, 1)) + ")"
	case mtScriptNode:
		s := mtPlain(mtKid(n, 0))
		if sup := mtKid(n, 1); sup != nil {
			s += mtSupText(mtPlain(sup))
		}
		if sub := mtKid(n, 2); sub != nil {
			s += mtSubText(mtPlain(sub))
		}
		return s
	case mtDelimNode:
		return n.text + mtPlain(mtKid(n, 0)) + n.text2
	case mtOverlineNode:
		return mtPlain(mtKid(n, 0)) + "\u0305"
	case mtUnderlineNode:
		return mtPlain(mtKid(n, 0)) + "\u0332"
	case mtAccentNode:
		return mtPlain(mtKid(n, 0)) + mtAccentMarks[n.alt]
	case mtMatrixNode:
		var b strings.Builder
		b.WriteString("[" + mtDelimOpen(n.alt))
		for i, row := range n.rows {
			if i > 0 {
				b.WriteString("; ")
			}
			for j, cell := range row {
				if j > 0 {
					b.WriteString(", ")
				}
				b.WriteString(mtPlain(cell))
			}
		}
		b.WriteString(mtDelimClose(n.alt) + "]")
		return b.String()
	}
	return ""
}

func mtPlainArg(n *mtNode) string {
	s := mtPlain(n)
	if mtNeedsParens(n) {
		return "(" + s + ")"
	}
	return s
}

func mtNeedsParens(n *mtNode) bool {
	if n == nil || n.kind == mtRowNode && len(n.kids) == 0 {
		return false
	}
	if n.kind == mtFracNode || n.kind == mtBinomNode {
		return true
	}
	if n.kind != mtRowNode {
		return false
	}
	count, only := 0, (*mtNode)(nil)
	for _, k := range n.kids {
		if k != nil && k.kind != mtSpaceNode && k.kind != mtBreakNode {
			count, only = count+1, k
		}
	}
	if count > 1 {
		return true
	}
	return count == 1 && mtNeedsParens(only)
}

func mtSupText(s string) string { return mtScriptText(s, mtSupMap, "^") }
func mtSubText(s string) string { return mtScriptText(s, mtSubMap, "_") }

func mtScriptText(s string, m map[rune]rune, mark string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		out, ok := m[r]
		if !ok {
			return mark + "(" + s + ")"
		}
		b.WriteRune(out)
	}
	return b.String()
}

var mtSupMap = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶',
	'7': '⁷', '8': '⁸', '9': '⁹', '+': '⁺', '−': '⁻', '-': '⁻', '=': '⁼',
	'(': '⁽', ')': '⁾', 'n': 'ⁿ', 'i': 'ⁱ', 'a': 'ᵃ', 'b': 'ᵇ', 'c': 'ᶜ',
	'd': 'ᵈ', 'e': 'ᵉ', 'f': 'ᶠ', 'g': 'ᵍ', 'h': 'ʰ', 'j': 'ʲ', 'k': 'ᵏ',
	'l': 'ˡ', 'm': 'ᵐ', 'o': 'ᵒ', 'p': 'ᵖ', 'r': 'ʳ', 's': 'ˢ', 't': 'ᵗ',
	'u': 'ᵘ', 'v': 'ᵛ', 'w': 'ʷ', 'x': 'ˣ', 'y': 'ʸ', 'z': 'ᶻ',
}

var mtSubMap = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄', '5': '₅', '6': '₆',
	'7': '₇', '8': '₈', '9': '₉', '+': '₊', '−': '₋', '-': '₋', '=': '₌',
	'(': '₍', ')': '₎', 'a': 'ₐ', 'e': 'ₑ', 'h': 'ₕ', 'i': 'ᵢ', 'j': 'ⱼ',
	'k': 'ₖ', 'l': 'ₗ', 'm': 'ₘ', 'n': 'ₙ', 'o': 'ₒ', 'p': 'ₚ', 'r': 'ᵣ',
	's': 'ₛ', 't': 'ₜ', 'u': 'ᵤ', 'v': 'ᵥ', 'x': 'ₓ',
}

// mtFinite reports whether v is a usable size, guarding the layout against
// NaN and infinities from malformed input.
func mtFinite(v float32) bool {
	v64 := float64(v)
	return !math.IsNaN(v64) && !math.IsInf(v64, 0)
}

func mtSize(size float32) float32 {
	if !mtFinite(size) || size <= 0 {
		return mtDefaultSize
	}
	return min(max(size, 1), 4096)
}
