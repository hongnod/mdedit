package mdedit

import "github.com/egoist/mygo/ui"

var codeKeywords = map[string]map[string]bool{
	"go":     words("func var const type struct interface map chan go defer select case switch if else for range return package import nil true false"),
	"rust":   words("fn let mut pub struct enum impl trait use mod match if else for while loop return self Self true false"),
	"python": words("def class import from as if elif else for while return yield lambda None True False try except finally with"),
	"js":     words("function const let var class import export from if else for while return async await new this true false null"),
	"ts":     words("function const let var class interface type import export from if else for while return async await new this true false null"),
	"json":   words("true false null"),
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	w := ""
	for _, r := range s {
		if r == ' ' {
			if w != "" {
				m[w] = true
				w = ""
			}
			continue
		}
		w += string(r)
	}
	if w != "" {
		m[w] = true
	}
	return m
}

var (
	codeKeyword = ui.RGBA(86, 156, 214, 1)
	codeString  = ui.RGBA(206, 145, 120, 1)
	codeComment = ui.RGBA(106, 153, 85, 1)
	codeNumber  = ui.RGBA(181, 206, 168, 1)
)

// highlightCode is a small, dependency-free highlighter for common code
// fences. It is intentionally lexical: comments, strings, numbers and
// keywords. A real tree-sitter grammar can replace it later.
func highlightCode(t *richText, lang string) {
	if t == nil {
		return
	}
	kw := codeKeywords[lang]
	if kw == nil {
		kw = codeKeywords["go"]
	}
	lineComment := "//"
	if lang == "python" || lang == "sh" || lang == "bash" {
		lineComment = "#"
	}
	rs := t.text
	t.paintColor(0, len(rs), ui.Color{})
	for i := 0; i < len(rs); {
		if string(rs[i:min(len(rs), i+len(lineComment))]) == lineComment {
			j := i
			for j < len(rs) && rs[j] != '\n' {
				j++
			}
			t.paintColor(i, j, codeComment)
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
			continue
		}
		if rs[i] == '"' || rs[i] == '\'' || rs[i] == '`' {
			q := rs[i]
			t.paintColor(i, i+1, codeString)
			i++
			for i < len(rs) {
				t.paintColor(i, i+1, codeString)
				if rs[i] == '\\' && i+1 < len(rs) {
					i += 2
					continue
				}
				if rs[i] == q {
					i++
					break
				}
				i++
			}
			continue
		}
		if rs[i] >= '0' && rs[i] <= '9' {
			start := i
			for i < len(rs) && ((rs[i] >= '0' && rs[i] <= '9') || rs[i] == '.' || rs[i] == 'x' || (rs[i] >= 'a' && rs[i] <= 'f')) {
				i++
			}
			t.paintColor(start, i, codeNumber)
			continue
		}
		if isIdent(rs[i]) {
			start := i
			for i < len(rs) && isIdent(rs[i]) {
				i++
			}
			if kw[string(rs[start:i])] {
				t.paintColor(start, i, codeKeyword)
			}
			continue
		}
		i++
	}
	t.invalidate()
}

func isIdent(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// paintColor gives the runes [from, to) one color, sharing a record among the
// ones that already matched: a shared record is never changed in place, so one
// code span cannot recolor another.
func (t *richText) paintColor(from, to int, c ui.Color) {
	var prev *attr
	for i := max(0, from); i < min(to, len(t.attrs)); i++ {
		v := *t.attrs[i]
		v.color = c
		if prev == nil || *prev != v {
			prev = &v
		}
		t.attrs[i] = prev
	}
}
