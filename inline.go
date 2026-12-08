package mdedit

import (
	"strings"

	nethtml "golang.org/x/net/html"
)

// parseInline reads the inline Markdown the editor shows as styles: bold,
// italic, strikethrough, inline code, links and reference links. Unsupported
// constructs stay literal; the block parser sends those blocks to Raw instead.
// refs maps normalized labels of [label]: url definitions to their URLs.
func parseInline(s string, base attr, refs ...map[string]string) ([]rune, []*attr) {
	var refMap map[string]string
	if len(refs) > 0 {
		refMap = refs[0]
	}
	rs := []rune(s)
	var out []rune
	var as []*attr
	// One record per formatting, shared by the runes that carry it: a run of
	// text costs a pointer each, the record only for the formats it uses.
	pool := map[attr]*attr{}
	var last *attr
	put := func(a attr) {
		if last != nil && *last == a {
			as = append(as, last)
			return
		}
		if p, ok := pool[a]; ok {
			last = p
			as = append(as, p)
			return
		}
		p := &a
		pool[a] = p
		last = p
		as = append(as, p)
	}
	var walk func(rs []rune, a attr)
	walk = func(rs []rune, a attr) {
		for i := 0; i < len(rs); {
			rest := string(rs[i:])
			switch {
			case strings.HasPrefix(rest, "***"):
				if end := closeAt(rs, i+3, "***"); end >= 0 {
					walk(rs[i+3:end], with(a, func(x *attr) { x.bold = true; x.italic = true }))
					i = end + 3
					continue
				}
			case strings.HasPrefix(rest, "**"):
				if end := closeAt(rs, i+2, "**"); end >= 0 {
					walk(rs[i+2:end], with(a, func(x *attr) { x.bold = true }))
					i = end + 2
					continue
				}
			case strings.HasPrefix(rest, "__"):
				if end := closeAt(rs, i+2, "__"); end >= 0 {
					walk(rs[i+2:end], with(a, func(x *attr) { x.bold = true }))
					i = end + 2
					continue
				}
			case strings.HasPrefix(rest, "~~"):
				if end := closeAt(rs, i+2, "~~"); end >= 0 {
					walk(rs[i+2:end], with(a, func(x *attr) { x.strike = true }))
					i = end + 2
					continue
				}
			case rest[0] == '*':
				if end := closeAt(rs, i+1, "*"); end >= 0 {
					walk(rs[i+1:end], with(a, func(x *attr) { x.italic = true }))
					i = end + 1
					continue
				}
			case rest[0] == '_':
				if end := closeAt(rs, i+1, "_"); end >= 0 {
					walk(rs[i+1:end], with(a, func(x *attr) { x.italic = true }))
					i = end + 1
					continue
				}
			case rest[0] == '`':
				n := backtickRun(rs, i)
				if end := codeSpanEnd(rs, i+n, n); end >= 0 {
					for _, r := range rs[i+n : end] {
						if r == '\n' {
							r = ' '
						}
						out = append(out, r)
						put(with(a, func(x *attr) { x.code = true }))
					}
					i = end + n
					continue
				}
			case rest[0] == '$' && !strings.HasPrefix(rest, "$$"):
				if end := closeAt(rs, i+1, "$"); end > i+1 {
					tex := string(rs[i+1 : end])
					out = append(out, '\uFFFC')
					put(with(a, func(x *attr) { x.math = tex }))
					i = end + 1
					continue
				}
			case strings.HasPrefix(rest, "!["):
				if text, url, title, n, ok := parseLink(rs[i+1:]); ok {
					out = append(out, '\uFFFC')
					put(with(a, func(x *attr) { x.image, x.alt, x.title = url, string(text), title }))
					i += n + 1
					continue
				}
				if text, url, n, ok := parseReference(rs[i+1:], refMap); ok {
					out = append(out, '\uFFFC')
					put(with(a, func(x *attr) { x.image, x.alt = url, string(text) }))
					i += n + 1
					continue
				}
			case rest[0] == '[' && strings.HasPrefix(rest, "[^"):
				if end := strings.Index(rest, "]"); end > 2 {
					id := rest[2:end]
					for _, r := range id {
						out = append(out, r)
						put(with(a, func(x *attr) { x.footnote = id }))
					}
					i += end + 1
					continue
				}
			case rest[0] == '[':
				if text, url, title, n, ok := parseLink(rs[i:]); ok {
					subR, subA := parseInline(string(text), with(a, func(x *attr) { x.link, x.title = url, title }), refMap)
					out = append(out, subR...)
					as = append(as, subA...)
					last = nil
					i += n
					continue
				}
				if text, url, n, ok := parseReference(rs[i:], refMap); ok {
					subR, subA := parseInline(string(text), with(a, func(x *attr) { x.link = url }), refMap)
					out = append(out, subR...)
					as = append(as, subA...)
					last = nil
					i += n
					continue
				}
			case hasTagOpen(rs, i, "u"):
				if end := hasTagClose(rs, i+3, "u"); end >= 0 {
					walk(rs[i+3:end], with(a, func(x *attr) { x.underline = true }))
					i = end + 4
					continue
				}
			case rest[0] == '<':
				if end := strings.IndexByte(rest, '>'); end > 1 {
					target := rest[1:end]
					if isAutolink(target) {
						display := target
						if strings.HasPrefix(display, "mailto:") {
							display = strings.TrimPrefix(display, "mailto:")
						}
						for _, r := range display {
							out = append(out, r)
							put(with(a, func(x *attr) { x.link = target }))
						}
						i += end + 1
						continue
					}
				}
			case rest[0] == '&':
				if semi := strings.IndexByte(rest, ';'); semi > 1 && semi <= 10 {
					entity := rest[:semi+1]
					if decoded := nethtml.UnescapeString(entity); decoded != entity {
						for _, r := range decoded {
							out = append(out, r)
							put(a)
						}
						i += semi + 1
						continue
					}
				}
			case rest[0] == '\\' && i+1 < len(rs):
				out = append(out, rs[i+1])
				put(a)
				i += 2
				continue
			}
			out = append(out, rs[i])
			put(a)
			i++
		}
	}
	walk(rs, base)
	return out, as
}

func with(a attr, fn func(*attr)) attr { fn(&a); return a }

// backtickRun counts the backticks starting at from.
func backtickRun(rs []rune, from int) int {
	n := 0
	for from+n < len(rs) && rs[from+n] == '`' {
		n++
	}
	return n
}

// codeSpanEnd finds a closing backtick run of exactly n, as CommonMark
// requires, from index from.
func codeSpanEnd(rs []rune, from, n int) int {
	for i := from; i < len(rs); {
		if rs[i] != '`' {
			i++
			continue
		}
		run := backtickRun(rs, i)
		if run == n {
			return i
		}
		i += run
	}
	return -1
}

// codeSpanFence returns a backtick run longer than any inside s, for
// serializing a code span that itself contains backticks.
func codeSpanFence(s string) string {
	maxRun := 0
	cur := 0
	for _, r := range s {
		if r == '`' {
			cur++
			if cur > maxRun {
				maxRun = cur
			}
		} else {
			cur = 0
		}
	}
	return strings.Repeat("`", maxRun+1)
}

// hasTagOpen reports whether rs at i starts the opening tag <name>, in any
// case, and consumes exactly the tag with no attributes.
func hasTagOpen(rs []rune, i int, name string) bool {
	if i+2+len(name) > len(rs) || rs[i] != '<' {
		return false
	}
	for j := 0; j < len(name); j++ {
		if lowerRune(rs[i+1+j]) != rune(name[j]) {
			return false
		}
	}
	return rs[i+1+len(name)] == '>'
}

// hasTagClose returns the index of the closing tag </name> at or after from.
func hasTagClose(rs []rune, from int, name string) int {
	want := []rune("</" + name + ">")
	if len(want) == 0 {
		return -1
	}
	for i := from; i+len(want) <= len(rs); i++ {
		if rs[i] != '<' {
			continue
		}
		match := true
		for j := range want {
			if lowerRune(rs[i+j]) != want[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func lowerRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

func closeAt(rs []rune, from int, mark string) int {
	m := []rune(mark)
	for i := from; i+len(m) <= len(rs); i++ {
		match := true
		for j := range m {
			if rs[i+j] != m[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// parseReference parses [text][label], [text][] and [label] against the
// document's link definitions. n counts runes from rs[0].
func parseReference(rs []rune, refs map[string]string) (text []rune, url string, n int, ok bool) {
	if len(refs) == 0 || len(rs) < 3 || rs[0] != '[' {
		return nil, "", 0, false
	}
	end := closingBracket(rs, 1)
	if end < 0 {
		return nil, "", 0, false
	}
	label := rs[1:end]
	n = end + 1
	if n < len(rs) && rs[n] == '[' {
		close := closingBracket(rs, n+1)
		if close < 0 {
			return nil, "", 0, false
		}
		if lab := rs[n+1 : close]; len(lab) > 0 {
			label = lab
		}
		n = close + 1
	}
	url, ok = refs[refKey(string(label))]
	if !ok || url == "" {
		return nil, "", 0, false
	}
	return rs[1:end], strings.Trim(url, "<>"), n, true
}

// closingBracket returns the index of the ] closing a bracket whose content
// starts at from, honoring nested brackets.
func closingBracket(rs []rune, from int) int {
	depth := 0
	for i := from; i < len(rs); i++ {
		switch rs[i] {
		case '[':
			depth++
		case ']':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// isAutolink reports whether target is a URL CommonMark autolinks in angle
// brackets.
func isAutolink(target string) bool {
	for _, prefix := range []string{"http://", "https://", "mailto:"} {
		if strings.HasPrefix(target, prefix) {
			return !strings.ContainsAny(target, " \t\n<>")
		}
	}
	return false
}

func parseLink(rs []rune) (text []rune, url, title string, n int, ok bool) {
	if len(rs) < 4 || rs[0] != '[' {
		return nil, "", "", 0, false
	}
	depth := 0
	end := -1
	for i := 1; i < len(rs); i++ {
		switch rs[i] {
		case '[':
			depth++
		case ']':
			if depth == 0 {
				end = i
				i = len(rs)
			} else {
				depth--
			}
		}
	}
	if end < 0 || end+1 >= len(rs) || rs[end+1] != '(' {
		return nil, "", "", 0, false
	}
	close := -1
	depth = 0
	for i := end + 2; i < len(rs); i++ {
		switch rs[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				close = i
				i = len(rs)
			} else {
				depth--
			}
		}
	}
	if close < 0 {
		return nil, "", "", 0, false
	}
	dest := strings.TrimSpace(string(rs[end+2 : close]))
	var rest string
	if strings.HasPrefix(dest, "<") {
		if j := strings.IndexByte(dest, '>'); j > 0 {
			dest, rest = dest[1:j], strings.TrimSpace(dest[j+1:])
		}
	} else if i := strings.IndexAny(dest, " \t\n"); i > 0 {
		dest, rest = dest[:i], strings.TrimSpace(dest[i:])
	}
	title = strings.TrimSpace(rest)
	if len(title) >= 2 {
		switch {
		case title[0] == '"' && title[len(title)-1] == '"',
			title[0] == '\'' && title[len(title)-1] == '\'',
			title[0] == '(' && title[len(title)-1] == ')':
			title = title[1 : len(title)-1]
		default:
			title = ""
		}
	} else {
		title = ""
	}
	if dest == "" {
		return nil, "", "", 0, false
	}
	return rs[1:end], dest, title, close + 1, true
}

// markdownInline writes runes with their attributes back as Markdown. It
// groups adjacent runs of the same emphasis into one delimiter pair, so that
// "bold, then bold italic, then bold" becomes "**bold *italic* more**"
// rather than five touching asterisks.
func markdownInline(rs []rune, as []*attr) string {
	var b strings.Builder
	writeInlineRuns(&b, rs, as, false, false, false)
	return b.String()
}

func writeInlineRuns(b *strings.Builder, rs []rune, as []*attr, skipBold, skipItalic, skipStrike bool) {
	for i := 0; i < len(rs); {
		a := as[i]
		switch {
		case a.bold && !skipBold && !inlineObject(*a):
			end := i + 1
			for end < len(rs) && as[end].bold && !inlineObject(*as[end]) {
				end++
			}
			b.WriteString("**")
			writeInlineRuns(b, rs[i:end], as[i:end], true, skipItalic, skipStrike)
			b.WriteString("**")
			i = end
		case a.italic && !skipItalic && !inlineObject(*a):
			end := i + 1
			for end < len(rs) && as[end].italic && !inlineObject(*as[end]) {
				end++
			}
			b.WriteString("*")
			writeInlineRuns(b, rs[i:end], as[i:end], skipBold, true, skipStrike)
			b.WriteString("*")
			i = end
		case a.strike && !skipStrike && !inlineObject(*a):
			end := i + 1
			for end < len(rs) && as[end].strike && !inlineObject(*as[end]) {
				end++
			}
			b.WriteString("~~")
			writeInlineRuns(b, rs[i:end], as[i:end], skipBold, skipItalic, true)
			b.WriteString("~~")
			i = end
		default:
			j := i + 1
			for j < len(rs) && sameAttr(as[j], a) {
				j++
			}
			writeInlineRun(b, string(rs[i:j]), *a)
			i = j
		}
	}
}

// inlineObject reports whether a run is an inline object, which emphasis must
// not be grouped across.
func inlineObject(a attr) bool {
	return a.image != "" || a.math != ""
}

// writeInlineRun writes one run whose emphasis wrappers are already applied.
func writeInlineRun(b *strings.Builder, text string, a attr) {
	switch {
	case a.image != "":
		b.WriteString("![" + escapeInline(a.alt) + "](" + linkDest(a.image, a.title) + ")")
		return
	case a.math != "":
		b.WriteString("$" + a.math + "$")
		return
	}
	if a.code {
		fence := codeSpanFence(text)
		b.WriteString(fence + text + fence)
		return
	}
	esc := escapeInline(text)
	switch {
	case a.footnote != "":
		esc = "[^" + a.footnote + "]"
	case a.link != "":
		esc = "[" + esc + "](" + linkDest(a.link, a.title) + ")"
	}
	if a.underline {
		esc = "<u>" + esc + "</u>"
	}
	b.WriteString(esc)
}

// linkDest writes a URL with its optional title.
func linkDest(url, title string) string {
	if title == "" {
		return url
	}
	return url + ` "` + strings.ReplaceAll(title, `"`, `\"`) + `"`
}

func escapeInline(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '*', '_', '`', '[', ']', '~', '<', '>':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
