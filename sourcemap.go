package mdedit

import "strings"

// mapSentinel is a private-use rune inserted temporarily at a caret to find
// its exact byte offset in the serialized Markdown, including every hidden
// marker and container prefix.
const mapSentinel = '\uE000'

// SourceOffset maps the focused block's caret to a byte offset in Markdown().
func (e *Editor) SourceOffset() int {
	if e.focus == nil || e.focus.rich == nil {
		return 0
	}
	return e.sourceOffsetFor(e.focus, e.focus.rich.caret)
}

func (e *Editor) sourceOffsetFor(b *block, caret int) int {
	if b == nil || b.rich == nil {
		return 0
	}
	caret = max(0, min(caret, len(b.rich.text)))
	if b.kind == mathBlock {
		old := b.tex
		rs, _ := insertSentinel([]rune(old), nil, min(caret, len([]rune(old))))
		b.tex = string(rs)
		defer func() { b.tex = old }()
	} else if b.kind == rawBlock {
		old := b.raw
		rs, _ := insertSentinel([]rune(old), nil, min(caret, len([]rune(old))))
		b.raw = string(rs)
		defer func() { b.raw = old }()
	} else {
		oldText, oldAttrs := b.rich.text, b.rich.attrs
		b.rich.text, b.rich.attrs = insertSentinel(oldText, oldAttrs, caret)
		defer func() { b.rich.text, b.rich.attrs = oldText, oldAttrs }()
	}
	doc := blocksMarkdown(e.roots)
	if i := strings.IndexRune(doc, mapSentinel); i >= 0 {
		return i
	}
	return 0
}

// insertSentinel inserts mapSentinel at caret, styled like the character
// before it (or the first character) so inline markers stay around it.
func insertSentinel(rs []rune, as []*attr, caret int) ([]rune, []*attr) {
	caret = max(0, min(caret, len(rs)))
	a := &attr{}
	if caret < len(as) {
		a = as[caret]
	} else if len(as) > 0 {
		a = as[len(as)-1]
	}
	text := make([]rune, 0, len(rs)+1)
	text = append(text, rs[:caret]...)
	text = append(text, mapSentinel)
	text = append(text, rs[caret:]...)
	attrs := make([]*attr, 0, len(text))
	if len(as) > 0 {
		attrs = append(attrs, as[:caret]...)
	} else {
		attrs = append(attrs, fillAttrs(caret)...)
	}
	attrs = append(attrs, a)
	if len(as) > 0 {
		attrs = append(attrs, as[caret:]...)
	} else {
		attrs = append(attrs, fillAttrs(len(rs)-caret)...)
	}
	return text, attrs
}

// BlockAtSource finds the leaf block containing a Markdown byte offset and
// the caret nearest that offset.
func (e *Editor) BlockAtSource(offset int) (*block, int, bool) {
	if len(e.blocks) == 0 {
		return nil, 0, false
	}
	var chosen *block
	var end int
	for _, b := range e.blocks {
		if b.rich == nil {
			continue
		}
		start := e.sourceOffsetFor(b, 0)
		bEnd := e.sourceOffsetFor(b, len(b.rich.text))
		if offset <= bEnd || offset < start {
			chosen, end = b, bEnd
			break
		}
		chosen, end = b, bEnd
	}
	if chosen == nil {
		return nil, 0, false
	}
	if offset >= end {
		return chosen, len(chosen.rich.text), true
	}
	lo, hi := 0, len(chosen.rich.text)
	for lo < hi {
		mid := (lo + hi) / 2
		if e.sourceOffsetFor(chosen, mid) < offset {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return chosen, lo, true
}

func isListKind(k blockKind) bool {
	return k == bulletBlock || k == numberBlock || k == taskBlock
}
