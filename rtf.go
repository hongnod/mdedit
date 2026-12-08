package mdedit

// This file is a small, self-contained Rich Text Format reader for clipboard
// RTF, as produced by WordPad, Word, TextEdit and Pages. It depends only on
// the standard library: the parser walks the RTF group tree and collects
// styled runs, which are then rendered either as Markdown blocks
// (rtfToMarkdown) or as plain text (rtfPlainText).
//
// Supported: paragraphs and hard line breaks, bold/italic/underline/strike,
// nested formatting restored by groups, Windows-1252 hex escapes, \uN
// (including surrogate pairs) with \ucN fallbacks, bullets and numbered lists
// with \ilvl nesting, HYPERLINK fields, table cells and rows, and the common
// destinations (font tables, pictures, stylesheets, ...) that must not leak
// their contents into the text.

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---- public API ----

// rtfToMarkdown converts Rich Text Format bytes, as WordPad, Word, TextEdit
// and Pages put them on the clipboard, to Markdown blocks.
func rtfToMarkdown(data []byte) string {
	return renderMarkdown(parseRTF(data))
}

// rtfPlainText converts RTF bytes to plain text with paragraph breaks.
func rtfPlainText(data []byte) string {
	return renderPlainText(parseRTF(data))
}

// ---- document model ----

// rtfStyle is the character formatting a run carries. Link is set only for
// the result text of a hyperlink field.
type rtfStyle struct {
	bold      bool
	italic    bool
	underline bool
	strike    bool
	link      string
}

// rtfRun is a stretch of text with one style. A cell run has no text and
// stands for a table's \cell separator.
type rtfRun struct {
	text  string
	style rtfStyle
	cell  bool
}

// rtfPara is one paragraph: its lines (\line and \row start a new one), and
// the list marker captured from \pntext or \listtext.
type rtfPara struct {
	lines  [][]rtfRun
	listed bool
	level  int
	marker string
}

// ---- parser state ----

type rtfField int

const (
	fieldNone   rtfField = iota // not in a field
	fieldInst                   // inside \fldinst: collect the instruction
	fieldResult                 // inside \fldrslt: emit the visible text
)

// rtfState is everything a group can change; it is copied at '{' and
// restored at '}'.
type rtfState struct {
	style    rtfStyle
	uc       int // fallback characters after \u
	skip     bool
	listtext bool
	hide     bool
	field    rtfField
	link     string
}

type rtfParser struct {
	s      []byte
	i      int
	st     rtfState
	stack  []rtfState
	paras  []*rtfPara
	cur    []rtfRun // runs of the line being read
	lines  [][]rtfRun
	listed bool
	level  int
	marker strings.Builder

	inst        strings.Builder // the \fldinst text in progress
	pendingSkip bool            // the last control word was \*
}

// parseRTF walks the whole document and returns its paragraphs. It never
// panics on malformed input: unbalanced braces, truncated controls and
// unknown bytes are simply ignored.
func parseRTF(data []byte) []*rtfPara {
	for len(data) > 0 && data[len(data)-1] == 0 {
		data = data[:len(data)-1]
	}
	p := &rtfParser{s: data}
	p.st.uc = 1
	p.read()
	p.flushParagraph()
	return p.paras
}

// ---- scanner: groups, control words and text ----

func (p *rtfParser) read() {
	for p.i < len(p.s) {
		switch c := p.s[p.i]; c {
		case '{':
			p.stack = append(p.stack, p.st)
			p.i++
		case '}':
			p.closeGroup()
			p.i++
		case '\\':
			p.readControl()
		case '\r', '\n':
			// Line breaks in the source are only line wrapping; they stand
			// for a soft space between words, never a paragraph break.
			p.softSpace()
			p.i++
		case 0:
			p.i++
		default:
			j := p.i
			for j < len(p.s) && !isRTFSpecial(p.s[j]) {
				j++
			}
			p.emit(decodeText(p.s[p.i:j]))
			p.i = j
		}
	}
}

func (p *rtfParser) closeGroup() {
	wasInst := p.st.field == fieldInst
	if n := len(p.stack); n > 0 {
		p.st = p.stack[n-1]
		p.stack = p.stack[:n-1]
	} else {
		return // an extra '}' at the top level: ignore it
	}
	// The instruction of a field just ended: its result links to it.
	if wasInst && p.st.field != fieldInst {
		p.st.link = hyperlinkTarget(p.inst.String())
		p.inst.Reset()
	}
}

// readControl reads one control word or control symbol after a backslash.
func (p *rtfParser) readControl() {
	p.i++ // the backslash
	if p.i >= len(p.s) {
		return
	}
	c := p.s[p.i]
	if !isRTFLetter(c) {
		p.pendingSkip = false // only a control word can be a destination
	}
	switch {
	case c == '\'':
		p.readHexByte()
	case c == '*':
		// \* marks the next group as a destination to be skipped.
		p.pendingSkip = true
		p.i++
	case c == '\\' || c == '{' || c == '}':
		p.emit(string(c))
		p.i++
	case c == '~':
		p.emit("\u00a0")
		p.i++
	case c == '_':
		p.emit("\u2011")
		p.i++
	case c == '-':
		p.i++ // optional hyphen: no visible text
	case c == '\r' || c == '\n':
		p.i++ // a backslash before a newline is a paragraph break
		p.endParagraph()
	case isRTFLetter(c):
		word, num, hasParam := p.readWord()
		p.apply(word, num, hasParam)
	default:
		p.i++ // unknown control symbol
	}
}

// readWord reads a control word, its optional numeric parameter, and the
// single space that may delimit them.
func (p *rtfParser) readWord() (word string, num int, hasParam bool) {
	start := p.i
	for p.i < len(p.s) && isRTFLetter(p.s[p.i]) {
		p.i++
	}
	word = string(p.s[start:p.i])
	neg := false
	if p.i < len(p.s) && (p.s[p.i] == '-' || p.s[p.i] == '+') {
		neg = p.s[p.i] == '-'
		p.i++
	}
	numStart := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if p.i > numStart {
		if n, err := strconv.Atoi(string(p.s[numStart:p.i])); err == nil {
			num, hasParam = n, true
			if neg {
				num = -num
			}
		}
	}
	if p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++ // the delimiter, not text
	}
	return word, num, hasParam
}

// readHexByte decodes \'hh as a Windows-1252 character.
func (p *rtfParser) readHexByte() {
	if p.i+2 < len(p.s) {
		if hi, ok := hexValue(p.s[p.i+1]); ok {
			if lo, ok := hexValue(p.s[p.i+2]); ok {
				p.emit(string(cp1252Rune(hi<<4 | lo)))
			}
		}
	}
	p.i += 3
	if p.i > len(p.s) {
		p.i = len(p.s)
	}
}

// ---- emitting text ----

// emit adds text in the current context: the list marker, a field
// instruction, or the document, and drops it in skipped destinations and
// hidden text.
func (p *rtfParser) emit(s string) {
	if s == "" {
		return
	}
	switch {
	case p.st.skip:
		return
	case p.st.listtext:
		p.marker.WriteString(s)
		return
	case p.st.field == fieldInst:
		p.inst.WriteString(s)
		return
	case p.st.hide:
		return
	}
	style := p.st.style
	style.link = ""
	if p.st.field == fieldResult {
		style.link = p.st.link
	}
	p.appendRun(rtfRun{text: s, style: style})
}

// appendRun merges text into the previous run when the style is unchanged.
func (p *rtfParser) appendRun(r rtfRun) {
	if n := len(p.cur); n > 0 {
		last := &p.cur[n-1]
		if !last.cell && !r.cell && last.style == r.style {
			last.text += r.text
			return
		}
	}
	p.cur = append(p.cur, r)
}

// emitCell records a table cell separator.
func (p *rtfParser) emitCell() {
	if p.st.skip || p.st.listtext || p.st.hide || p.st.field == fieldInst {
		return
	}
	p.cur = append(p.cur, rtfRun{cell: true})
}

// softSpace turns a line break in the RTF source into one space.
func (p *rtfParser) softSpace() {
	if len(p.cur) == 0 {
		return // no leading space in a paragraph
	}
	for i := len(p.cur) - 1; i >= 0; i-- {
		if p.cur[i].cell || p.cur[i].text == "" {
			continue
		}
		if strings.HasSuffix(p.cur[i].text, " ") {
			return // do not double a space
		}
		break
	}
	p.emit(" ")
}

// ---- paragraphs ----

// endParagraph ends a paragraph at \par, \sect or \page.
func (p *rtfParser) endParagraph() {
	if p.st.skip || p.st.listtext || p.st.hide || p.st.field == fieldInst {
		return
	}
	p.flushParagraph()
}

// flushParagraph stores the paragraph being read, if it has any text.
func (p *rtfParser) flushParagraph() {
	if len(p.cur) > 0 {
		p.lines = append(p.lines, p.cur)
		p.cur = nil
	}
	if len(p.lines) > 0 {
		p.paras = append(p.paras, &rtfPara{
			lines:  p.lines,
			listed: p.listed,
			level:  p.level,
			marker: p.marker.String(),
		})
	}
	p.lines = nil
	p.listed = false
	p.level = 0
	p.marker.Reset()
}

// lineBreak ends the line being read but keeps the paragraph open (\line,
// \row).
func (p *rtfParser) lineBreak() {
	if p.st.skip || p.st.listtext || p.st.hide || p.st.field == fieldInst {
		return
	}
	p.lines = append(p.lines, p.cur)
	p.cur = nil
}

// ---- control words ----

// apply applies one control word. Unknown words are ignored (and, inside a
// field instruction, kept as text so HYPERLINK switches such as \l survive).
func (p *rtfParser) apply(word string, num int, hasParam bool) {
	if p.pendingSkip {
		p.pendingSkip = false
		switch word {
		case "fldinst", "listtext", "pntext":
			// Destinations whose text the reader needs; open them instead
			// of skipping them.
		default:
			p.st.skip = true
		}
	}
	st := &p.st
	on := !hasParam || num != 0
	switch word {
	// Destinations that are not part of the document's text.
	case "fonttbl", "colortbl", "expandedcolortbl", "stylesheet", "info",
		"pict", "header", "headerl", "headerr", "footer", "footerl",
		"footerr", "footnote", "listtable", "listoverridetable", "themedata",
		"colorschememapping", "latentstyles", "datastore", "xmlnstbl",
		"rsidtbl", "generator", "object", "shppict", "nonshppict", "pn",
		"pnseclvl", "listname", "filetbl", "revtbl":
		st.skip = true
	// Fields.
	case "field":
		st.field, st.link = fieldNone, ""
	case "fldinst":
		st.field = fieldInst
		st.skip = false
	case "fldrslt":
		st.field = fieldResult
	// Lists.
	case "pntext", "listtext":
		st.listtext = true
		p.listed = true
	case "ls":
		p.listed = !hasParam || num > 0
	case "ilvl":
		// Cap the depth: malformed input must not cause a huge indentation.
		if hasParam && num > 0 {
			p.level = min(num, 16)
		} else {
			p.level = 0
		}
	// Breaks and table structure.
	case "par", "sect", "page":
		p.endParagraph()
	case "line":
		p.lineBreak()
	case "row":
		p.lineBreak()
	case "cell":
		p.emitCell()
	case "tab":
		if !st.listtext {
			p.emit("\t")
		}
	// Paragraph properties.
	case "pard":
		// Word writes \pard before a paragraph's list text; only clear
		// the list state when a paragraph has not really started yet.
		if !st.listtext && len(p.cur) == 0 && len(p.lines) == 0 && p.marker.Len() == 0 {
			p.listed = false
			p.level = 0
		}
	// Character formatting.
	case "plain":
		st.style.bold, st.style.italic = false, false
		st.style.underline, st.style.strike = false, false
		st.hide = false
	case "b":
		st.style.bold = on
	case "i":
		st.style.italic = on
	case "ul", "uld", "uldb", "ulw", "ulth":
		st.style.underline = on
	case "ulnone":
		st.style.underline = false
	case "strike", "striked":
		st.style.strike = on
	case "v":
		st.hide = on
	// Characters and Unicode.
	case "emdash":
		p.emit("\u2014")
	case "endash":
		p.emit("\u2013")
	case "bullet":
		p.emit("\u2022")
	case "lquote":
		p.emit("\u2018")
	case "rquote":
		p.emit("\u2019")
	case "ldblquote":
		p.emit("\u201c")
	case "rdblquote":
		p.emit("\u201d")
	case "uc":
		if hasParam && num >= 0 {
			st.uc = num
		} else {
			st.uc = 1
		}
	case "u":
		p.unicodeChar(num, hasParam)
	default:
		if st.field == fieldInst {
			// Keep switches such as HYPERLINK's \l for the link parser.
			p.inst.WriteString("\\")
			p.inst.WriteString(word)
			if hasParam {
				p.inst.WriteString(strconv.Itoa(num))
			}
			p.inst.WriteString(" ")
		}
	}
}

// ---- Unicode ----

// unicodeChar emits \uN, combining a high and a low surrogate that arrive as
// two consecutive \u controls, and skips the \ucN fallback characters.
func (p *rtfParser) unicodeChar(num int, hasParam bool) {
	if !hasParam {
		p.skipFallback()
		return
	}
	r := rune(num)
	if num < 0 {
		r = rune(num + 65536)
	}
	p.skipFallback() // the fallback of this character
	if r >= 0xD800 && r <= 0xDBFF {
		if low, ok := p.readUnicodeControl(); ok {
			if low >= 0xDC00 && low <= 0xDFFF {
				r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
				p.skipFallback() // the low surrogate's fallback
			} else {
				return
			}
		}
	}
	if r >= 0xD800 && r <= 0xDFFF {
		return // an unpaired surrogate cannot be encoded
	}
	if utf8.ValidRune(r) {
		p.emit(string(r))
	}
}

// readUnicodeControl reads a \uN control word that immediately follows a high
// surrogate, without going through apply.
func (p *rtfParser) readUnicodeControl() (rune, bool) {
	if p.i+1 >= len(p.s) || p.s[p.i] != '\\' || p.s[p.i+1] != 'u' {
		return 0, false
	}
	j := p.i + 2
	neg := false
	if j < len(p.s) && (p.s[j] == '-' || p.s[j] == '+') {
		neg = p.s[j] == '-'
		j++
	}
	start := j
	for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
		j++
	}
	if j == start {
		return 0, false
	}
	n, err := strconv.Atoi(string(p.s[start:j]))
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	if n < 0 {
		n += 65536
	}
	p.i = j
	if p.i < len(p.s) && p.s[p.i] == ' ' {
		p.i++
	}
	return rune(n), true
}

// skipFallback consumes the \ucN characters that stand for the last \u.
func (p *rtfParser) skipFallback() {
	n := p.st.uc
	if n < 0 {
		n = 0
	}
	for ; n > 0 && p.i < len(p.s); n-- {
		c := p.s[p.i]
		switch {
		case c == '\\' && p.i+1 < len(p.s) && p.s[p.i+1] == '\'':
			if p.i+3 < len(p.s) {
				p.i += 4
			} else {
				p.i = len(p.s)
			}
		case c == '\\' && p.i+1 < len(p.s):
			next := p.s[p.i+1]
			if isRTFLetter(next) || next == '\r' || next == '\n' {
				return // a control word, not a fallback character
			}
			p.i += 2
		case c == '\\' || c == '{' || c == '}':
			return
		default:
			_, size := utf8.DecodeRune(p.s[p.i:])
			if size < 1 {
				size = 1
			}
			p.i += size
		}
	}
}

// ---- character decoding ----

// decodeText turns a run of plain RTF text into a Go string. Clipboard RTF
// should be ASCII with escapes, but a stray high byte is decoded as
// Windows-1252 unless it forms valid UTF-8.
func decodeText(b []byte) string {
	ascii := true
	for _, c := range b {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}
		r, size := utf8.DecodeRune(b[i:])
		if r != utf8.RuneError || size > 1 {
			sb.WriteRune(r)
			i += size
			continue
		}
		sb.WriteRune(cp1252Rune(c))
		i++
	}
	return sb.String()
}

// cp1252High maps the bytes 0x80-0x9F of Windows-1252 to Unicode.
var cp1252High = [32]rune{
	'\u20ac', '\u0081', '\u201a', '\u0192', '\u201e', '\u2026', '\u2020', '\u2021',
	'\u02c6', '\u2030', '\u0160', '\u2039', '\u0152', '\u008d', '\u017d', '\u008f',
	'\u0090', '\u2018', '\u2019', '\u201c', '\u201d', '\u2022', '\u2013', '\u2014',
	'\u02dc', '\u2122', '\u0161', '\u203a', '\u0153', '\u009d', '\u017e', '\u0178',
}

func cp1252Rune(b byte) rune {
	if b >= 0x80 && b < 0xA0 {
		return cp1252High[b-0x80]
	}
	return rune(b)
}

func hexValue(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isRTFLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isRTFSpecial(c byte) bool {
	switch c {
	case '\\', '{', '}', '\r', '\n', 0:
		return true
	}
	return false
}

// ---- hyperlink fields ----

// hyperlinkTarget extracts the target of a HYPERLINK field instruction. A
// bookmark target becomes "#name"; anything else is used as the URL.
func hyperlinkTarget(inst string) string {
	s := strings.TrimSpace(inst)
	const word = "HYPERLINK"
	if len(s) < len(word) || !strings.EqualFold(s[:len(word)], word) {
		return ""
	}
	s = strings.TrimSpace(s[len(word):])
	if rest, ok := cutControl(s, "l"); ok {
		bookmark := firstToken(rest)
		if bookmark == "" {
			return ""
		}
		return "#" + strings.TrimPrefix(bookmark, "#")
	}
	target := firstToken(s)
	if target == "" || strings.HasPrefix(target, "\\") {
		return ""
	}
	return target
}

// cutControl reports whether s starts with the control word \name and
// returns what follows it.
func cutControl(s, name string) (string, bool) {
	if len(s) < len(name)+1 || s[0] != '\\' {
		return "", false
	}
	if !strings.EqualFold(s[1:1+len(name)], name) {
		return "", false
	}
	rest := s[1+len(name):]
	if rest != "" && isRTFLetter(rest[0]) {
		return "", false // a longer control word
	}
	return strings.TrimSpace(rest), true
}

// firstToken returns the first argument of a field instruction: a quoted
// string if there is one, otherwise the first whitespace-delimited token.
func firstToken(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if end := strings.IndexByte(s[1:], '"'); end >= 0 {
			return s[1 : end+1]
		}
		return s[1:] // unterminated quote: take the rest
	}
	if i := strings.IndexAny(s, " \t\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

// ---- Markdown rendering ----

// mdFlag is one inline style and the Markdown that opens and closes it.
type mdFlag struct {
	open  string
	close string
}

const (
	mdBold = iota
	mdItalic
	mdStrike
	mdUnderline
	mdFlagCount
)

var mdFlags = [mdFlagCount]mdFlag{
	mdBold:      {"**", "**"},
	mdItalic:    {"*", "*"},
	mdStrike:    {"~~", "~~"},
	mdUnderline: {"<u>", "</u>"},
}

// activeFlags returns the set of styles a run carries.
func activeFlags(s rtfStyle) [mdFlagCount]bool {
	return [mdFlagCount]bool{
		mdBold:      s.bold,
		mdItalic:    s.italic,
		mdStrike:    s.strike,
		mdUnderline: s.underline,
	}
}

func renderMarkdown(paras []*rtfPara) string {
	var blocks []string
	for _, p := range paras {
		if s := markdownParagraph(p); s != "" {
			blocks = append(blocks, s)
		}
	}
	return tidyMarkdown(strings.Join(blocks, "\n\n"))
}

// markdownParagraph renders one paragraph, prefixing list markers and nesting
// level when the paragraph is a list item.
func markdownParagraph(p *rtfPara) string {
	var lines []string
	for _, runs := range p.lines {
		line := strings.TrimRight(renderRunsMD(runs), " \t")
		if line == "" {
			continue // a line with no text adds no hard break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	if p.listed {
		marker, _ := listMarker(p.marker)
		indent := strings.Repeat("  ", p.level)
		cont := indent + strings.Repeat(" ", len(marker))
		for i := range lines {
			if i == 0 {
				lines[i] = indent + marker + lines[i]
			} else {
				lines[i] = cont + lines[i]
			}
		}
		return strings.Join(lines, "\\\n")
	}
	// Leading indentation at the start of a paragraph could turn it into a
	// code block.
	lines[0] = strings.TrimLeft(lines[0], " \t")
	return strings.Join(lines, "\\\n")
}

// rtfInline is one word or whitespace token of a line.
type rtfInline struct {
	text  string
	style rtfStyle
	space bool
}

// renderRunsMD renders one line of runs: cells as pipes and link text as a
// Markdown link.
func renderRunsMD(runs []rtfRun) string {
	var b strings.Builder
	for i := 0; i < len(runs); {
		if runs[i].cell {
			b.WriteString(" | ")
			i++
			continue
		}
		link := runs[i].style.link
		j := i
		for j < len(runs) && !runs[j].cell && runs[j].style.link == link {
			j++
		}
		tokens := inlineTokens(runs[i:j])
		assignSpaceStyles(tokens)
		inner := renderTokens(tokens)
		if link == "" {
			b.WriteString(inner)
			i = j
			continue
		}
		if text, lead, trail, ok := trimSpaceEdges(inner); ok {
			b.WriteString(lead)
			b.WriteString("[")
			b.WriteString(text)
			b.WriteString("](")
			b.WriteString(linkDestination(link))
			b.WriteString(")")
			b.WriteString(trail)
		}
		i = j
	}
	return b.String()
}

// inlineTokens splits runs into words and whitespace. Splitting lets the
// renderer keep spaces inside an emphasis span while never putting one right
// next to a marker.
func inlineTokens(runs []rtfRun) []rtfInline {
	var out []rtfInline
	for _, r := range runs {
		s := r.text
		for s != "" {
			first, _ := utf8.DecodeRuneInString(s)
			space := unicode.IsSpace(first)
			j := 0
			for j < len(s) {
				rr, size := utf8.DecodeRuneInString(s[j:])
				if unicode.IsSpace(rr) != space {
					break
				}
				j += size
			}
			out = append(out, rtfInline{text: s[:j], style: r.style, space: space})
			s = s[j:]
		}
	}
	return out
}

// assignSpaceStyles gives every whitespace token the styles its neighbouring
// words have in common, so a space between two bold words does not close and
// reopen the bold span.
func assignSpaceStyles(tokens []rtfInline) {
	prev := make([]int, len(tokens))
	last := -1
	for i := range tokens {
		prev[i] = last
		if !tokens[i].space {
			last = i
		}
	}
	next := make([]int, len(tokens))
	last = -1
	for i := len(tokens) - 1; i >= 0; i-- {
		next[i] = last
		if !tokens[i].space {
			last = i
		}
	}
	for i := range tokens {
		if !tokens[i].space {
			continue
		}
		p, n := prev[i], next[i]
		if p < 0 || n < 0 {
			tokens[i].style = rtfStyle{}
			continue
		}
		a, b := tokens[p].style, tokens[n].style
		tokens[i].style = rtfStyle{
			bold:      a.bold && b.bold,
			italic:    a.italic && b.italic,
			strike:    a.strike && b.strike,
			underline: a.underline && b.underline,
		}
	}
}

// renderTokens writes text and Markdown, opening and closing a style only
// where it changes. A style that began earlier stays outermost, so italic
// with a bold word inside reads *italic **bold** more*, and bold with an
// italic word inside reads **bold *italic* more**.
func renderTokens(tokens []rtfInline) string {
	var b strings.Builder
	var stack []int // the flags that are open, outermost first
	for _, t := range tokens {
		want := activeFlags(t.style)
		// The longest prefix of the stack that is still wanted can stay
		// open; the flags above it have to close.
		keep := 0
		for keep < len(stack) && want[stack[keep]] {
			keep++
		}
		var reopen []int
		for i := len(stack) - 1; i >= keep; i-- {
			flag := stack[i]
			if want[flag] {
				reopen = append(reopen, flag)
			}
			b.WriteString(mdFlags[flag].close)
		}
		stack = stack[:keep]
		for i := len(reopen) - 1; i >= 0; i-- {
			flag := reopen[i]
			b.WriteString(mdFlags[flag].open)
			stack = append(stack, flag)
		}
		for flag := 0; flag < mdFlagCount; flag++ {
			if want[flag] && !containsFlag(stack, flag) {
				b.WriteString(mdFlags[flag].open)
				stack = append(stack, flag)
			}
		}
		b.WriteString(escapeMarkdown(t.text))
	}
	for i := len(stack) - 1; i >= 0; i-- {
		b.WriteString(mdFlags[stack[i]].close)
	}
	return b.String()
}

func containsFlag(stack []int, flag int) bool {
	for _, f := range stack {
		if f == flag {
			return true
		}
	}
	return false
}

// trimSpaceEdges splits the whitespace at both ends of an already rendered
// link label.
func trimSpaceEdges(s string) (core, lead, trail string, ok bool) {
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += size
	}
	k := len(s)
	for k > i {
		r, size := utf8.DecodeLastRuneInString(s[:k])
		if !unicode.IsSpace(r) {
			break
		}
		k -= size
	}
	if i > k {
		return "", s, "", false
	}
	if i == k {
		return "", s[:i], s[k:], false
	}
	return s[i:k], s[:i], s[k:], true
}

// listMarker turns the captured list text into a Markdown marker. It reports
// whether the item is numbered.
func listMarker(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "- ", false
	}
	if n := leadingDigits(s); n > 0 {
		rest := strings.TrimSpace(s[n:])
		if rest == "" || strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, ")") {
			return s[:n] + ". ", true
		}
	}
	if t := strings.Trim(s, "()"); t != s && t != "" && leadingDigits(t) == len(t) {
		return t + ". ", true
	}
	return "- ", false
}

func leadingDigits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// tidyMarkdown trims line ends and collapses runs of blank lines.
func tidyMarkdown(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// escapeMarkdown escapes the characters that would otherwise be read as
// Markdown syntax.
func escapeMarkdown(s string) string {
	if !strings.ContainsAny(s, "\\*_`[]~") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '*', '_', '`', '[', ']', '~':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// linkDestination makes a URL safe inside a Markdown link destination.
func linkDestination(url string) string {
	var b strings.Builder
	for i := 0; i < len(url); i++ {
		switch c := url[i]; c {
		case ' ', '\t', '\r', '\n':
			if c == ' ' {
				b.WriteString("%20")
			}
		case '(', ')':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ---- plain text rendering ----

func renderPlainText(paras []*rtfPara) string {
	var out []string
	for _, p := range paras {
		lines := plainLines(p)
		if len(lines) == 0 {
			continue
		}
		if p.listed {
			marker, _ := listMarker(p.marker)
			indent := strings.Repeat("  ", p.level)
			cont := indent + strings.Repeat(" ", len(marker))
			for i := range lines {
				if i == 0 {
					lines[i] = indent + marker + lines[i]
				} else {
					lines[i] = cont + lines[i]
				}
			}
		}
		out = append(out, lines...)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// plainLines renders a paragraph's lines without any markup. Table cells are
// separated by tabs.
func plainLines(p *rtfPara) []string {
	var lines []string
	for _, runs := range p.lines {
		var b strings.Builder
		for _, r := range runs {
			if r.cell {
				b.WriteString("\t")
				continue
			}
			b.WriteString(r.text)
		}
		lines = append(lines, strings.TrimRight(b.String(), " \t"))
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
