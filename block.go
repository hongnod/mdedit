package mdedit

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type blockKind int

const (
	paraBlock blockKind = iota
	headingBlock
	bulletBlock
	numberBlock
	taskBlock
	quoteBlock
	codeBlock
	tableBlock
	rawBlock
	imageBlock
	mathBlock
	calloutBlock
	footnoteBlock
	hrBlock
	htmlBlock
)

type block struct {
	kind    blockKind
	level   int
	indent  int
	number  int
	checked bool
	lang    string
	rich    *richText
	table   *tableData
	html    *htmlDoc
	raw     string
	ref     string
	alt     string
	tex     string
	// imgW is how wide the editor draws a picture, in DIPs; 0 means as wide as
	// the block allows. Markdown has no width for an image, so it is view only,
	// as a table's column widths are.
	imgW float32
	// estH is the height the view guessed for a block it left out, for the text
	// version estVer at width estW; it places the blocks between the drawn ones.
	estH    float32
	estW    float32
	estVer  int
	callout string
	title   string
	id      string
	// children holds the nested blocks of a quote, callout or footnote.
	// Such containers are not in Editor.blocks (the flat leaf list); the
	// editor renders and serializes them as a tree.
	children []*block
	// mediaEdit shows the source of a rendered math block or Mermaid
	// diagram for editing instead of its rendered form.
	mediaEdit bool
	// svg is the rendered Mermaid diagram of a code block, cached for the HTML
	// export so the exported page carries a picture instead of its source.
	svg string
	// hidden keeps a block in the document (so Markdown round-trips it) but
	// out of the view: link reference definitions and HTML comments.
	hidden bool
}

var (
	headingRE  = regexp.MustCompile(`^(#{1,6})[ \t]+(.*)$`)
	bulletRE   = regexp.MustCompile(`^([ \t]*)[-*+][ \t]+(.*)$`)
	numberRE   = regexp.MustCompile(`^([ \t]*)(\d+)[.)][ \t]+(.*)$`)
	taskRE     = regexp.MustCompile(`^([ \t]*)[-*+][ \t]+\[([ xX])\][ \t]+(.*)$`)
	quoteRE    = regexp.MustCompile(`^[ \t]*>[ \t]?(.*)$`)
	imageRE    = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)\s]+)(?:[ \t]+"[^"]*")?\)$`)
	calloutRE  = regexp.MustCompile(`^\[!([A-Za-z]+)\][ \t]*(.*)$`)
	footnoteRE = regexp.MustCompile(`^\[\^([^\]]+)\]:[ \t]*(.*)$`)
	linkDefRE  = regexp.MustCompile(`^\[([^\]^][^\]]*)\]:[ \t]*(\S+)(?:[ \t]+".*")?[ \t]*$`)
)

// collectLinkReferences finds [label]: url definitions, which paragraphs may
// use as [text][label], [label][] or [label].
func collectLinkReferences(lines []string) map[string]string {
	refs := map[string]string{}
	for _, line := range lines {
		if m := linkDefRE.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			refs[refKey(m[1])] = m[2]
		}
	}
	if len(refs) == 0 {
		return nil
	}
	return refs
}

func refKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// fenceOpen reports whether line opens a fenced code block: three or more
// backticks or tildes. A backtick fence's info string may not contain a
// backtick (CommonMark), which keeps a line that starts with an inline code
// span from swallowing the rest of the document.
func fenceOpen(line string) (ch byte, n int, ok bool) {
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return 0, 0, false
	}
	ch = line[0]
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.ContainsRune(line[n:], '`') {
		return 0, 0, false
	}
	return ch, n, true
}

// fenceClose reports whether line closes a fence of ch repeated n times.
func fenceClose(line string, ch byte, n int) bool {
	i := 0
	for i < len(line) && line[i] == ch {
		i++
	}
	if i < n {
		return false
	}
	return strings.TrimSpace(line[i:]) == ""
}

func isHR(line string) bool {
	t := strings.TrimSpace(line)
	if len(t) < 3 {
		return false
	}
	c := rune(t[0])
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	n := 0
	for _, r := range t {
		switch r {
		case c:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

func isTableSep(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.Contains(t, "-") || !strings.Contains(t, "|") {
		return false
	}
	t = strings.Trim(t, "|")
	for _, cell := range strings.Split(t, "|") {
		cell = strings.TrimSpace(cell)
		if cell == "" {
			continue
		}
		if !strings.Contains(cell, "-") || strings.Trim(cell, ":-") != "" {
			return false
		}
	}
	return true
}

func newParagraph(s string, refs ...map[string]string) *block {
	return &block{kind: paraBlock, rich: newRichMarkdown(s, bodyFont, ui.Color{}, ui.Color{}, refs...)}
}

func newHeading(level int, s string, refs ...map[string]string) *block {
	return &block{kind: headingBlock, level: level, rich: newRichMarkdown(s, headingFont(level), ui.Color{}, ui.Color{}, refs...)}
}

func newItem(kind blockKind, indent int, num int, checked bool, s string, refs ...map[string]string) *block {
	return &block{kind: kind, indent: indent, number: num, checked: checked,
		rich: newRichMarkdown(s, bodyFont, ui.Color{}, ui.Color{}, refs...)}
}

func newQuote(s string, refs ...map[string]string) *block {
	return &block{kind: quoteBlock, rich: newRichMarkdown(s, bodyFont, ui.Color{}, ui.Color{}, refs...)}
}

func newCode(lang, s string) *block {
	r := newRichText(s, attr{}, monoFont, ui.Color{}, ui.Color{})
	r.plain = true
	return &block{kind: codeBlock, lang: lang, rich: r}
}

func newRaw(s string) *block {
	r := newRichText(s, attr{}, monoFont, ui.Color{}, ui.Color{})
	r.plain = true
	return &block{kind: rawBlock, raw: s, rich: r}
}

func newImage(alt, ref string) *block {
	return &block{kind: imageBlock, alt: alt, ref: ref}
}

func newMath(tex string) *block {
	r := newRichText(tex, attr{}, monoFont, ui.Color{}, ui.Color{})
	r.plain = true
	return &block{kind: mathBlock, tex: tex, rich: r, raw: "$$\n" + tex + "\n$$"}
}

func newCallout(kind, title, body string, refs ...map[string]string) *block {
	return &block{kind: calloutBlock, callout: strings.ToUpper(kind), title: title,
		rich: newRichMarkdown(body, bodyFont, ui.Color{}, ui.Color{}, refs...)}
}

func newFootnote(id, body string, refs ...map[string]string) *block {
	return &block{kind: footnoteBlock, id: id,
		rich: newRichMarkdown(body, bodyFont, ui.Color{}, ui.Color{}, refs...)}
}

func parseMarkdown(md string) []*block {
	return parseMarkdownRefs(md, nil)
}

// parseMarkdownRefs parses Markdown with link definitions inherited from an
// enclosing block (quotes, callouts and footnotes recurse into it).
func parseMarkdownRefs(md string, refs map[string]string) []*block {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	md = strings.ReplaceAll(md, "\r", "\n")
	lines := strings.Split(md, "\n")
	local := collectLinkReferences(lines)
	if refs == nil {
		refs = local
	} else if len(local) > 0 {
		merged := make(map[string]string, len(refs)+len(local))
		for k, v := range refs {
			merged[k] = v
		}
		for k, v := range local {
			if _, ok := merged[k]; !ok {
				merged[k] = v
			}
		}
		refs = merged
	}
	var out []*block
	var para []string

	flush := func() {
		if len(para) == 0 {
			return
		}
		s := strings.Join(para, "\n")
		para = para[:0]
		if hasInlineRaw(s) {
			out = append(out, newRaw(s))
			return
		}
		out = append(out, newParagraph(s, refs))
	}

	for i := 0; i < len(lines); {
		line := lines[i]
		trim := strings.TrimSpace(line)

		if trim == "" {
			flush()
			i++
			continue
		}
		if m := linkDefRE.FindStringSubmatch(trim); m != nil {
			// Definitions stay in the source (and round-trip) but are not
			// drawn: their links show at the references instead.
			flush()
			b := newRaw(line)
			b.hidden = true
			out = append(out, b)
			i++
			continue
		}
		if ch, n, ok := fenceOpen(trim); ok {
			flush()
			lang := strings.TrimSpace(trim[n:])
			var code []string
			i++
			for i < len(lines) && !fenceClose(strings.TrimSpace(lines[i]), ch, n) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			out = append(out, newCode(lang, strings.Join(code, "\n")))
			continue
		}
		if i+1 < len(lines) && strings.Contains(line, "|") && isTableSep(lines[i+1]) {
			flush()
			var tbl []string
			tbl = append(tbl, line, lines[i+1])
			i += 2
			for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
				tbl = append(tbl, lines[i])
				i++
			}
			out = append(out, &block{kind: tableBlock, table: parseTable(strings.Join(tbl, "\n"))})
			continue
		}
		if m := headingRE.FindStringSubmatch(line); m != nil {
			flush()
			out = append(out, newHeading(len(m[1]), m[2], refs))
			i++
			continue
		}
		if isHR(line) {
			flush()
			out = append(out, &block{kind: hrBlock})
			i++
			continue
		}
		if m := footnoteRE.FindStringSubmatch(trim); m != nil {
			flush()
			id := m[1]
			var body []string
			if strings.TrimSpace(m[2]) != "" {
				body = append(body, m[2])
			}
			i++
			for i < len(lines) {
				line := lines[i]
				if strings.TrimSpace(line) == "" {
					if i+1 < len(lines) && (strings.HasPrefix(lines[i+1], "    ") || strings.HasPrefix(lines[i+1], "\t")) {
						body = append(body, "")
						i++
						continue
					}
					break
				}
				switch {
				case strings.HasPrefix(line, "    "):
					body = append(body, line[4:])
					i++
				case strings.HasPrefix(line, "\t"):
					body = append(body, line[1:])
					i++
				default:
					goto footnoteDone
				}
			}
		footnoteDone:
			kids := parseMarkdownRefs(strings.Join(body, "\n"), refs)
			out = append(out, &block{kind: footnoteBlock, id: id, children: kids})
			continue
		}
		if m := imageRE.FindStringSubmatch(trim); m != nil {
			flush()
			out = append(out, newImage(m[1], m[2]))
			i++
			continue
		}
		if strings.HasPrefix(trim, "$$") || strings.HasPrefix(trim, `\[`) {
			flush()
			open, close := "$$", "$$"
			if strings.HasPrefix(trim, `\[`) {
				open, close = `\[`, `\]`
			}
			var tex []string
			if rest := strings.TrimSpace(strings.TrimPrefix(trim, open)); rest != "" {
				tex = append(tex, rest)
			}
			i++
			for i < len(lines) {
				if at := strings.Index(lines[i], close); at >= 0 {
					if before := strings.TrimSpace(lines[i][:at]); before != "" {
						tex = append(tex, before)
					}
					i++
					break
				}
				tex = append(tex, lines[i])
				i++
			}
			out = append(out, newMath(strings.Join(tex, "\n")))
			continue
		}
		if strings.HasPrefix(trim, ">") {
			flush()
			var q []string
			for i < len(lines) {
				m := quoteRE.FindStringSubmatch(lines[i])
				if m == nil {
					break
				}
				q = append(q, m[1])
				i++
			}
			first := strings.TrimSpace(q[0])
			if m := calloutRE.FindStringSubmatch(first); m != nil {
				kids := parseMarkdownRefs(strings.Join(q[1:], "\n"), refs)
				out = append(out, &block{kind: calloutBlock, callout: strings.ToUpper(m[1]),
					title: strings.TrimSpace(m[2]), children: kids})
				continue
			}
			kids := parseMarkdownRefs(strings.Join(q, "\n"), refs)
			out = append(out, &block{kind: quoteBlock, children: kids})
			continue
		}
		if m := taskRE.FindStringSubmatch(line); m != nil {
			flush()
			indent := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			out = append(out, newItem(taskBlock, indent, 0, strings.EqualFold(m[2], "x"), m[3], refs))
			i++
			continue
		}
		if m := bulletRE.FindStringSubmatch(line); m != nil {
			flush()
			indent := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			out = append(out, newItem(bulletBlock, indent, 0, false, m[2], refs))
			i++
			continue
		}
		if m := numberRE.FindStringSubmatch(line); m != nil {
			flush()
			indent := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			n, _ := strconv.Atoi(m[2])
			out = append(out, newItem(numberBlock, indent, n, false, m[3], refs))
			i++
			continue
		}
		if strings.HasPrefix(trim, "<") && !startsWithInlineHTML(trim) {
			flush()
			var raw []string
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
				raw = append(raw, lines[i])
				i++
			}
			out = append(out, newHTMLBlock(strings.Join(raw, "\n")))
			continue
		}
		if isRawStart(line) {
			flush()
			var raw []string
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
				raw = append(raw, lines[i])
				i++
			}
			out = append(out, newRaw(strings.Join(raw, "\n")))
			continue
		}
		// A single-line paragraph directly above === or --- is a setext
		// heading (CommonMark); a bare --- was already taken as a rule.
		if level := setextLevel(nthLine(lines, i+1)); level > 0 && len(para) == 0 && trim != "" {
			flush()
			out = append(out, newHeading(level, strings.TrimSpace(line), refs))
			i += 2
			continue
		}
		para = append(para, line)
		i++
	}
	flush()
	out = nestListItems(out)
	if len(out) == 0 {
		out = append(out, newParagraph(""))
	}
	return out
}

// nestListItems turns indented flat list items into children of the preceding
// item at a shallower indent. This keeps editing leaves flat (each item is
// still a leaf) while rendering and serialization know the nesting.
func nestListItems(blocks []*block) []*block {
	var roots []*block
	var stack []*block
	for _, b := range blocks {
		if !isListKind(b.kind) {
			roots = append(roots, b)
			stack = nil
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].indent >= b.indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			parent := stack[len(stack)-1]
			b.indent = 0
			parent.children = append(parent.children, b)
		} else {
			roots = append(roots, b)
		}
		stack = append(stack, b)
	}
	return roots
}

// setextLevel returns 1 for an === underline, 2 for ---, and 0 otherwise.
func setextLevel(line string) int {
	t := strings.TrimSpace(line)
	if t == "" {
		return 0
	}
	ch := t[0]
	if ch != '=' && ch != '-' {
		return 0
	}
	for _, r := range t {
		if r != rune(ch) {
			return 0
		}
	}
	if ch == '=' {
		return 1
	}
	return 2
}

func nthLine(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}

func isRawStart(line string) bool {
	t := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(t, "$$"), strings.HasPrefix(t, `\[`), strings.HasPrefix(t, `\(`):
		return true
	case strings.HasPrefix(t, "[") && strings.Contains(t, "]:") && strings.Index(t, "]:") < 40:
		return true
	}
	return false
}

// hasInlineRaw reports whether a paragraph holds markup the inline parser does
// not understand, so it must stay a raw source block. Inline <u>…</u> is
// understood (it maps to the underline attribute); other tags are not.
func hasInlineRaw(s string) bool {
	if strings.Contains(s, `\[`) || strings.Contains(s, `\(`) {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '<' {
			continue
		}
		if hasAutolinkPrefix(s[i:]) {
			if end := strings.IndexByte(s[i:], '>'); end > 0 {
				i += end
				continue
			}
			return true
		}
		j := i + 1
		if j < len(s) && s[j] == '/' {
			j++
		}
		start := j
		for j < len(s) && isTagLetter(s[j]) {
			j++
		}
		if start == j {
			continue // a literal <, as in "a < b"
		}
		if !strings.EqualFold(s[start:j], "u") || j >= len(s) || s[j] != '>' {
			return true
		}
	}
	return false
}

// hasAutolinkPrefix reports whether s starts with an angle-bracket autolink.
func hasAutolinkPrefix(s string) bool {
	for _, prefix := range []string{"<http://", "<https://", "<mailto:"} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func isTagLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// startsWithInlineHTML reports whether a line starts with an inline tag the
// Markdown paragraph parser understands, so it must not become an HTML block.
func startsWithInlineHTML(s string) bool {
	if len(s) < 3 || s[0] != '<' {
		return false
	}
	if hasAutolinkPrefix(s) {
		return true
	}
	i := 1
	if s[i] == '/' {
		i++
	}
	start := i
	for i < len(s) && isTagLetter(s[i]) {
		i++
	}
	if start == i || i >= len(s) || s[i] != '>' {
		return false
	}
	return strings.EqualFold(s[start:i], "u")
}

func prefixLines(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = prefix + l
	}
	return out
}

// nestedListMarkdown writes a list item's child items, indented under it.
func nestedListMarkdown(b *block) string {
	if len(b.children) == 0 {
		return ""
	}
	body := blocksMarkdown(b.children)
	if body == "" {
		return ""
	}
	return "\n" + indentMarkdown(body, "  ")
}

// prefixMarkdown prefixes every line of body with prefix, including blank
// lines (so a quote stays one quote).
func prefixMarkdown(body, prefix string) string {
	if body == "" {
		return ""
	}
	lines := strings.Split(body, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return strings.Join(lines, "\n")
}

// indentMarkdown indents every non-empty line of body.
func indentMarkdown(body, indent string) string {
	if body == "" {
		return ""
	}
	lines := strings.Split(body, "\n")
	for i := range lines {
		if lines[i] != "" {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func blocksMarkdown(blocks []*block) string {
	var b strings.Builder
	prevList := false
	for i, bl := range blocks {
		if i > 0 {
			isList := bl.kind == bulletBlock || bl.kind == numberBlock || bl.kind == taskBlock
			if isList && prevList {
				b.WriteByte('\n')
			} else {
				b.WriteString("\n\n")
			}
		}
		switch bl.kind {
		case headingBlock:
			b.WriteString(strings.Repeat("#", max(1, bl.level)) + " " + bl.rich.Markdown())
		case paraBlock:
			b.WriteString(bl.rich.Markdown())
		case quoteBlock:
			b.WriteString(prefixMarkdown(blocksMarkdown(bl.children), "> "))
		case calloutBlock:
			b.WriteString("> [!" + bl.callout + "]")
			if bl.title != "" {
				b.WriteString(" " + bl.title)
			}
			if body := blocksMarkdown(bl.children); body != "" {
				b.WriteString("\n" + prefixMarkdown(body, "> "))
			}
		case bulletBlock:
			b.WriteString(strings.Repeat("  ", bl.indent) + "- " + bl.rich.Markdown())
			b.WriteString(nestedListMarkdown(bl))
		case numberBlock:
			b.WriteString(strings.Repeat("  ", bl.indent) + strconv.Itoa(max(1, bl.number)) + ". " + bl.rich.Markdown())
			b.WriteString(nestedListMarkdown(bl))
		case taskBlock:
			mark := " "
			if bl.checked {
				mark = "x"
			}
			b.WriteString(strings.Repeat("  ", bl.indent) + "- [" + mark + "] " + bl.rich.Markdown())
			b.WriteString(nestedListMarkdown(bl))
		case codeBlock:
			content := strings.TrimRight(bl.rich.String(), "\n")
			fence := codeFence(content)
			b.WriteString(fence + strings.TrimSpace(bl.lang) + "\n" + content + "\n" + fence)
		case tableBlock:
			b.WriteString(bl.table.markdown())
		case rawBlock:
			b.WriteString(bl.raw)
		case imageBlock:
			b.WriteString("![" + bl.alt + "](" + bl.ref + ")")
		case mathBlock:
			b.WriteString("$$\n" + bl.tex + "\n$$")
		case footnoteBlock:
			b.WriteString("[^" + bl.id + "]:")
			if len(bl.children) == 1 && bl.children[0].kind == paraBlock {
				body := bl.children[0].rich.Markdown()
				if !strings.Contains(body, "\n") {
					if body != "" {
						b.WriteString(" " + body)
					}
					break
				}
			}
			if body := blocksMarkdown(bl.children); body != "" {
				b.WriteString("\n" + indentMarkdown(body, "    "))
			}
		case hrBlock:
			b.WriteString("---")
		case htmlBlock:
			b.WriteString(bl.raw)
		}
		prevList = bl.kind == bulletBlock || bl.kind == numberBlock || bl.kind == taskBlock
	}
	return strings.TrimRight(b.String(), "\n")
}

// codeFence returns a backtick fence longer than any backtick run that starts
// a line of content, so fence-in-fence content round-trips.
func codeFence(content string) string {
	n := 3
	for _, line := range strings.Split(content, "\n") {
		t := strings.TrimLeft(line, " \t")
		run := 0
		for run < len(t) && t[run] == '`' {
			run++
		}
		if run >= n {
			n = run + 1
		}
	}
	return strings.Repeat("`", n)
}

func headingFont(level int) ui.Font {
	sizes := []float32{30, 26, 22, 19, 17, 16}
	f := bodyFont
	if level >= 1 && level <= len(sizes) {
		f.Size = sizes[level-1]
	}
	f.Weight = 700
	f.LineHeight = 1.3
	return f
}

var bodyFont = ui.Font{Size: 16, LineHeight: 1.65}

var monoFont = ui.Font{Family: "monospace", Size: 14, LineHeight: 1.5}
