package mdedit

// This file is where typing builds formatting: a block edits styled runs, not
// Markdown source, so the markers of an inline span are folded into the run
// they mark as soon as the span is complete — "**粗**" leaves a bold 粗 and the
// four asterisks never reach the document. md-edit gets the same effect by
// parsing its raw Markdown after every key; folding complete spans is the small
// version of that, and it keeps Markdown() equal to the screen.

// foldInline folds the spans of inline Markdown the block holds: the one whose
// closing marker ends at the caret, and any other complete one, so that text
// which arrives at once — a paste, an input method's commit, fast typing —
// reads as the formatting it names. It returns whether it folded anything.
//
// Emphasis markers with a space inside them stay literal, as in Markdown
// ("2 * 3 * 4" is not italic), as do escaped markers, and a span the selection
// or the caret sits inside is left for the source view to edit. The markers are
// part of the edit that typed them: one undo removes text and folding together.
func (t *richText) foldInline() bool {
	if t.plain || len(t.text) != len(t.attrs) {
		return false
	}
	folded := false
	if t.anchor == t.caret && t.caret >= 2 {
		if t.foldAt(t.caret) {
			folded = true
		}
	}
	for i := 1; i <= len(t.text); i++ {
		if t.foldAt(i) {
			folded = true
			i = 0 // the text shrank: look again from its start
		}
	}
	return folded
}

// foldAt tries to fold a span whose closing marker ends just past end.
func (t *richText) foldAt(end int) bool {
	if end < 2 || end > len(t.text) {
		return false
	}
	switch t.text[end-1] {
	case ')':
		return t.foldLinkAt(end)
	case '$':
		return t.foldMathAt(end)
	}
	return t.foldEmphasisAt(end)
}

// foldEmphasisAt folds a **, *, ***, ~~, _ or ` span that ends just past end.
func (t *richText) foldEmphasisAt(end int) bool {
	text := t.text
	marker := text[end-1]
	switch marker {
	case '*', '`', '~', '_':
	default:
		return false
	}
	// The run of markers that ends just past end, and where it starts.
	n := 1
	for end-1-n >= 0 && text[end-1-n] == marker {
		n++
	}
	switch {
	case marker == '~' && n != 2: // strikethrough is ~~
		return false
	case n > 3: // *** is the longest run worth folding
		return false
	}
	closeStart := end - n
	if closeStart <= 0 {
		return false
	}
	// Look for the opening run of the same length, nearest first.
	j := closeStart - 1
	for j >= 0 {
		if text[j] != marker {
			j--
			continue
		}
		open := j
		for open > 0 && text[open-1] == marker {
			open--
		}
		if j-open+1 != n {
			j = open - 1
			continue
		}
		if !t.canFold(marker, open, n, closeStart) {
			j = open - 1
			continue
		}
		return t.applyFoldAt(marker, n, open, closeStart, end)
	}
	return false
}

// canFold reports whether the run at open of n markers and the one at end,
// which starts the closing run, mark a span the way Markdown reads it.
func (t *richText) canFold(marker rune, open, n, end int) bool {
	text := t.text
	// An escaped marker is a literal one.
	if open > 0 && text[open-1] == '\\' {
		return false
	}
	// A span the caret or the selection is inside is not folded: editing its
	// markers is what the source view is for.
	if open < t.caret && t.caret < end+n {
		return false
	}
	if open < t.anchor && t.anchor < end+n {
		return false
	}
	inner := text[open+n : end]
	if len(inner) == 0 {
		return false
	}
	// Markdown's emphasis needs no space next to its markers; a code span may
	// not cross a line.
	if marker != '`' && (inner[0] == ' ' || inner[len(inner)-1] == ' ') {
		return false
	}
	// Underscores inside a word are part of it (file_name_here), as Markdown
	// has it: the markers must not touch a word character.
	if marker == '_' {
		if open > 0 && wordRune(text[open-1]) {
			return false
		}
		if after := end + n; after < len(text) && wordRune(text[after]) {
			return false
		}
	}
	for _, r := range inner {
		if r == '\n' {
			return false
		}
		if r == marker && marker != '`' {
			return false // "**a*b**" is not the simple span this folds
		}
	}
	// A span holding a picture or a formula, or a code run the user is typing
	// in, is left as it is.
	for i := open + n; i < end; i++ {
		if t.attrs[i].code || t.attrs[i].mono || inlineObject(*t.attrs[i]) {
			return false
		}
	}
	return true
}

// applyFoldAt removes the markers of the span [open, end) and sets the
// formatting they mark on what they held.
func (t *richText) applyFoldAt(marker rune, n, open, closeStart, end int) bool {
	inner := append([]rune(nil), t.text[open+n:closeStart]...)
	base := append([]*attr(nil), t.attrs[open+n:closeStart]...)
	return t.foldSpanAt(open, end, inner, func(i int) attr {
		a := *base[i]
		switch {
		case marker == '~':
			a.strike = true
		case marker == '`':
			a.code = true
		case n == 1:
			a.italic = true
		case n == 2:
			a.bold = true
		default:
			a.bold, a.italic = true, true
		}
		return a
	})
}

// foldLinkAt folds "[label](url)" into the label, linked, when its closing
// parenthesis is typed.
func (t *richText) foldLinkAt(end int) bool {
	text := t.text
	open := -1
	for i := end - 2; i >= 0; i-- {
		if text[i] == '\n' {
			break
		}
		if text[i] == '[' && !escaped(text, i) {
			open = i
			break
		}
	}
	if open < 0 {
		return false
	}
	// "![alt](url)" is a picture, which the block parser makes of a paragraph
	// of its own; typing it here stays as it is.
	if open > 0 && text[open-1] == '!' && !escaped(text, open-1) {
		return false
	}
	label, url, title, n, ok := parseLink(text[open:end])
	if !ok || n != end-open || len(label) == 0 {
		return false
	}
	if open < t.caret && t.caret < end || open < t.anchor && t.anchor < end {
		return false
	}
	base := append([]*attr(nil), t.attrs[open+1:open+1+len(label)]...)
	for _, a := range base {
		if a.code || a.mono || inlineObject(*a) {
			return false
		}
	}
	return t.foldSpanAt(open, end, label, func(i int) attr {
		a := *base[i]
		a.link, a.title = url, title
		return a
	})
}

// foldMathAt folds "$tex$" into the placeholder rune that draws inline math.
func (t *richText) foldMathAt(end int) bool {
	text := t.text
	if end >= 2 && text[end-2] == '$' {
		return false // "$$" is display math, a block of its own
	}
	open := -1
	for i := end - 2; i >= 0; i-- {
		if text[i] == '\n' {
			break
		}
		if text[i] != '$' || escaped(text, i) {
			continue
		}
		if i > 0 && text[i-1] == '$' {
			break
		}
		open = i
		break
	}
	if open < 0 {
		return false
	}
	tex := text[open+1 : end-1]
	if len(tex) == 0 || tex[0] == ' ' || tex[len(tex)-1] == ' ' {
		return false
	}
	for _, r := range tex {
		if r == '$' || r == '\n' || r == '\uFFFC' {
			return false
		}
	}
	if open < t.caret && t.caret < end || open < t.anchor && t.anchor < end {
		return false
	}
	texStr := string(tex)
	return t.foldSpanAt(open, end, []rune{'\uFFFC'}, func(int) attr { return attr{math: texStr} })
}

// foldSpanAt replaces the runes [start, end) with repl, whose i-th rune takes
// the attr attrAt returns. The caret and selection follow the text when they
// are past the span, and what is typed next continues the text around it.
func (t *richText) foldSpanAt(start, end int, repl []rune, attrAt func(int) attr) bool {
	removed := (end - start) - len(repl)
	if removed <= 0 {
		return false
	}
	text := make([]rune, 0, len(t.text)-removed)
	attrs := make([]*attr, 0, cap(text))
	text = append(text, t.text[:start]...)
	attrs = append(attrs, t.attrs[:start]...)
	// The replacement's runes share a record while their formatting matches.
	var prev *attr
	for i, r := range repl {
		text = append(text, r)
		a := attrAt(i)
		if prev == nil || *prev != a {
			prev = &a
		}
		attrs = append(attrs, prev)
	}
	text = append(text, t.text[end:]...)
	attrs = append(attrs, t.attrs[end:]...)
	t.text, t.attrs = text, attrs
	if end <= t.caret {
		t.caret -= removed
		t.anchor -= removed
		// What is typed next continues the text around the span, not the span.
		t.typing = attr{}
		if start > 0 {
			t.typing = *t.attrs[start-1]
		}
	}
	t.invalidate()
	return true
}

// escaped reports whether the rune at i follows an odd number of backslashes,
// which Markdown reads as a literal marker.
func escaped(rs []rune, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && rs[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}
