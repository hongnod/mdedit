package mdedit

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// writeRichClipboard offers RTF, HTML and plain text, so pasting into a
// browser keeps formatting while plain-text targets still work.
func writeRichClipboard(text, html, rtf string) {
	reps := []transfer.Representation{
		transfer.Bytes(transfer.HTML, []byte(html)),
		transfer.Bytes(transfer.Text, []byte(text)),
	}
	if rtf != "" {
		reps = append([]transfer.Representation{transfer.Bytes(rtfFormat, []byte(rtf))}, reps...)
	}
	data := transfer.New(transfer.NewItem(reps...))
	_ = mygo.Clipboard.Write(data)
}

func clipboardHTML() string {
	data, err := mygo.Clipboard.Read(transfer.HTML)
	if err != nil {
		return ""
	}
	b, err := data.Read(transfer.HTML)
	if err != nil {
		return ""
	}
	return string(b)
}

// rtfFormat is the clipboard's Rich Text Format, as Windows' "Rich Text
// Format" and macOS' public.rtf map to it. mygo offers it on both.
const rtfFormat transfer.Format = "text/rtf"

// clipboardRTF returns Rich Text Format data, if the clipboard offers it.
func clipboardRTF() string {
	data, err := mygo.Clipboard.Read(rtfFormat)
	if err != nil {
		return ""
	}
	b, err := data.Read(rtfFormat)
	if err != nil || len(b) == 0 {
		return ""
	}
	return string(b)
}

func clipboardImage() ([]byte, string, bool) {
	files, err := mygo.Clipboard.ReadFiles()
	if err != nil {
		return nil, "", false
	}
	for _, f := range files {
		switch strings.ToLower(filepath.Ext(f)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			return data, filepath.Base(f), true
		}
	}
	return nil, "", false
}

// PasteImage stores image bytes through ImageSaveHost and inserts an image.
func (e *Editor) PasteImage(data []byte, name string) bool {
	host, ok := e.opts.Host.(ImageSaveHost)
	if !ok || len(data) == 0 {
		return false
	}
	ref, err := host.SaveImage(context.Background(), data, name)
	if err != nil || ref == "" {
		e.announce("图片保存失败")
		return false
	}
	e.PasteMarkdown("![" + name + "](" + ref + ")")
	e.announce("已粘贴图片")
	return true
}

func richHTML(t *richText, lo, hi int) string {
	if t == nil {
		return ""
	}
	lo = max(0, min(lo, len(t.text)))
	hi = max(0, min(hi, len(t.text)))
	if lo > hi {
		lo, hi = hi, lo
	}
	var b strings.Builder
	for i := lo; i < hi; {
		j := i + 1
		for j < hi && sameAttr(t.attrs[j], t.attrs[i]) {
			j++
		}
		a := t.attrs[i]
		text := string(t.text[i:j])
		switch {
		case a.image != "":
			img := `<img alt="` + htmlEscape(a.alt) + `" src="` + htmlEscape(a.image) + `"`
			if a.title != "" {
				img += ` title="` + htmlEscape(a.title) + `"`
			}
			b.WriteString(img + ">")
		case a.math != "":
			b.WriteString("$" + htmlEscape(a.math) + "$")
		default:
			s := htmlEscape(text)
			if a.code {
				s = "<code>" + s + "</code>"
			}
			if a.link != "" {
				link := `<a href="` + htmlEscape(a.link) + `"`
				if a.title != "" {
					link += ` title="` + htmlEscape(a.title) + `"`
				}
				s = link + ">" + s + "</a>"
			}
			if a.strike {
				s = "<s>" + s + "</s>"
			}
			if a.italic {
				s = "<em>" + s + "</em>"
			}
			if a.underline {
				s = "<u>" + s + "</u>"
			}
			if a.bold {
				s = "<strong>" + s + "</strong>"
			}
			b.WriteString(s)
		}
		i = j
	}
	return b.String()
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// ---- RTF writing ----

// richRTF writes a selection as a complete RTF document, so that WordPad,
// Word, TextEdit and Pages receive the formatting along with the text.
func richRTF(t *richText, lo, hi int) string {
	return rtfDocument(richRTFBody(t, lo, hi))
}

func rtfDocument(body string) string {
	return `{\rtf1\ansi\deff0{\fonttbl{\f0\fnil Helvetica;}{\f1\fmodern Courier New;}}` +
		"\n\\f0 " + body + "}"
}

// richRTFBody writes styled runs, with no RTF header or closing brace.
func richRTFBody(t *richText, lo, hi int) string {
	if t == nil {
		return ""
	}
	lo = max(0, min(lo, len(t.text)))
	hi = max(0, min(hi, len(t.text)))
	if lo > hi {
		lo, hi = hi, lo
	}
	var b strings.Builder
	var st rtfWriteState
	link := ""
	closeLink := func() {
		if link != "" {
			b.WriteString("}}")
			link = ""
		}
	}
	for i := lo; i < hi; {
		j := i + 1
		for j < hi && sameAttr(t.attrs[j], t.attrs[i]) {
			j++
		}
		a := t.attrs[i]
		if a.link != link {
			closeLink()
			if a.link != "" {
				b.WriteString(`{\field{\*\fldinst HYPERLINK "` + rtfLink(a.link) + `"}{\fldrslt `)
				link = a.link
			}
		}
		next := rtfWriteState{bold: a.bold, italic: a.italic, underline: a.underline,
			strike: a.strike, mono: a.code || a.mono}
		rtfWriteToggle(&b, next.bold, &st.bold, `\b `, `\b0 `)
		rtfWriteToggle(&b, next.italic, &st.italic, `\i `, `\i0 `)
		rtfWriteToggle(&b, next.underline, &st.underline, `\ul `, `\ulnone `)
		rtfWriteToggle(&b, next.strike, &st.strike, `\strike `, `\strike0 `)
		rtfWriteToggle(&b, next.mono, &st.mono, `\f1 `, `\f0 `)
		switch {
		case a.image != "":
			b.WriteString(rtfText("[" + a.alt + "]"))
		case a.math != "":
			b.WriteString(rtfText("[" + mathFallbackText(a.math) + "]"))
		default:
			b.WriteString(rtfText(string(t.text[i:j])))
		}
		i = j
	}
	closeLink()
	return b.String()
}

type rtfWriteState struct {
	bold, italic, underline, strike, mono bool
}

func rtfWriteToggle(b *strings.Builder, on bool, old *bool, turnOn, turnOff string) {
	if on == *old {
		return
	}
	*old = on
	if on {
		b.WriteString(turnOn)
	} else {
		b.WriteString(turnOff)
	}
}

// rtfText escapes text for RTF, using \par and \tab for line controls and
// \uN? for non-ASCII, with surrogate pairs for characters outside the BMP.
func rtfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '{', '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\par `)
		case '\t':
			b.WriteString(`\tab `)
		case '\r':
			// skip
		default:
			if r >= 32 && r < 127 {
				b.WriteRune(r)
				continue
			}
			if r <= 0xFFFF {
				b.WriteString(`\u`)
				b.WriteString(strconv.Itoa(int(r)))
				b.WriteByte('?')
				continue
			}
			v := r - 0x10000
			hi := 0xD800 + (v >> 10)
			lo := 0xDC00 + (v & 0x3FF)
			b.WriteString(`\u`)
			b.WriteString(strconv.Itoa(int(hi)))
			b.WriteString(`?\u`)
			b.WriteString(strconv.Itoa(int(lo)))
			b.WriteByte('?')
		}
	}
	return b.String()
}

// rtfLink makes a URL safe inside a field instruction.
func rtfLink(url string) string {
	url = strings.ReplaceAll(url, `"`, "%22")
	url = strings.ReplaceAll(url, "\\", "%5C")
	url = strings.ReplaceAll(url, "{", "%7B")
	url = strings.ReplaceAll(url, "}", "%7D")
	url = strings.ReplaceAll(url, "\r", "")
	url = strings.ReplaceAll(url, "\n", "")
	return url
}

// selectedRTF writes the current selection (or cross-block selection) as RTF.
func (e *Editor) selectedRTF() string {
	if e.cross != nil {
		aB, aO, cB, cO, ok := e.crossRange()
		if !ok {
			return ""
		}
		var b strings.Builder
		for i := aB; i <= cB; i++ {
			if i > aB {
				b.WriteString(`\par\par `)
			}
			bl := e.blocks[i]
			lo := 0
			if i == aB {
				lo = aO
			}
			hi := 0
			if bl.rich != nil {
				hi = len(bl.rich.text)
			}
			if i == cB {
				hi = cO
			}
			switch {
			case bl.rich != nil:
				b.WriteString(richRTFBody(bl.rich, lo, hi))
			case bl.table != nil:
				b.WriteString(rtfText(bl.table.markdown()))
			}
		}
		return rtfDocument(b.String())
	}
	t := e.focus
	if t == nil || t.rich == nil {
		return ""
	}
	a, c := t.rich.sorted()
	if a == c {
		return ""
	}
	return rtfDocument(richRTFBody(t.rich, a, c))
}

func (e *Editor) selectedHTML() (text, html string, ok bool) {
	if e.cross != nil {
		aB, aO, cB, cO, good := e.crossRange()
		if !good {
			return "", "", false
		}
		var parts []string
		for i := aB; i <= cB; i++ {
			b := e.blocks[i]
			if b.rich == nil {
				continue
			}
			lo := 0
			if i == aB {
				lo = aO
			}
			hi := len(b.rich.text)
			if i == cB {
				hi = cO
			}
			parts = append(parts, "<p>"+richHTML(b.rich, lo, hi)+"</p>")
		}
		return e.crossText(), strings.Join(parts, ""), true
	}
	t := e.focus
	if t == nil || t.rich == nil {
		return "", "", false
	}
	a, c := t.rich.sorted()
	if a == c {
		return "", "", false
	}
	return string(t.rich.text[a:c]), "<p>" + richHTML(t.rich, a, c) + "</p>", true
}
