package mdedit

import (
	"bytes"
	"encoding/base64"
	stdhtml "html"
	"image"
	"image/png"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/egoist/mygo/ui"
)

// ExportHTML returns a complete standalone HTML document for the editor's
// current Markdown, with a small embedded stylesheet.
//
// The document is self-contained: it has no scripts, no external resources
// and no stylesheet beyond the one in its <head>. Every block the editor can
// draw is rendered, text and attributes are escaped, and URLs whose scheme is
// not http, https, mailto, a fragment or a relative reference are dropped.
// An empty editor still yields a valid document.
func (e *Editor) ExportHTML() string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>mdedit</title>\n<style>")
	b.WriteString(exportStyle)
	b.WriteString("</style>\n</head>\n<body>\n<main class=\"mdedit-export\">\n")
	if frag := e.ExportHTMLFragment(); frag != "" {
		b.WriteString(frag)
		b.WriteString("\n")
	}
	b.WriteString("</main>\n</body>\n</html>\n")
	return b.String()
}

// ExportHTMLFragment returns only the body markup, no <html>/<head>.
//
// The markup is generated from the editor's current Markdown, so it matches
// what Markdown() reports (including unsaved source-mode text). It never
// panics: a block that cannot be rendered is skipped, and an empty editor
// yields an empty string.
func (e *Editor) ExportHTMLFragment() string {
	if e == nil {
		return ""
	}
	var blocks []*block
	func() {
		defer func() {
			if recover() != nil {
				blocks = nil
			}
		}()
		blocks = parseMarkdown(e.Markdown())
	}()
	var b strings.Builder
	for _, bl := range flattenLeaves(blocks) {
		if e != nil && mermaidExportable(bl) {
			bl.svg = e.exportMermaidSVG(bl)
		}
	}
	exportBlocks(&b, blocks, 0)
	return strings.TrimSpace(b.String())
}

// exportMermaidSVG renders a Mermaid code block for the exported page, or ""
// when it cannot be drawn (the export then keeps the source, escaped).
func (e *Editor) exportMermaidSVG(bl *block) (out string) {
	if bl == nil || bl.rich == nil || strings.TrimSpace(bl.rich.String()) == "" {
		return ""
	}
	defer func() {
		if recover() != nil {
			out = ""
		}
	}()
	svg, err := e.mermaidSVG(bl.rich.String(), false)
	if err != nil || !strings.HasPrefix(strings.TrimSpace(svg), "<svg") {
		return ""
	}
	return svg
}

// exportStyle is the standalone document's stylesheet: readable typography, a
// centered 860 DIP measure, table borders, code backgrounds and callout
// accents.
const exportStyle = `
:root { color-scheme: light; }
* { box-sizing: border-box; }
body {
  margin: 0;
  padding: 40px 24px 72px;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans SC", sans-serif;
  font-size: 16px;
  line-height: 1.65;
  color: #1f2328;
  background: #ffffff;
}
main.mdedit-export { max-width: 860px; margin: 0 auto; }
h1, h2, h3, h4, h5, h6 { margin: 1.6em 0 .6em; line-height: 1.3; font-weight: 700; }
h1:first-child, h2:first-child, h3:first-child, h4:first-child { margin-top: 0; }
h1 { font-size: 2em; padding-bottom: .3em; border-bottom: 1px solid #d8dee4; }
h2 { font-size: 1.5em; }
h3 { font-size: 1.25em; }
h4 { font-size: 1.05em; }
h5 { font-size: 1em; }
h6 { font-size: .92em; color: #59636e; }
p { margin: 0 0 1em; }
a { color: #0969da; text-decoration: none; }
a:hover { text-decoration: underline; }
ul, ol { margin: 0 0 1em; padding-left: 1.7em; }
li { margin: .2em 0; }
li > ul, li > ol { margin: .2em 0; }
li.task { list-style: none; margin-left: -1.3em; }
code, pre, kbd { font-family: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace; font-size: .9em; }
code { padding: .15em .35em; background: #f0f2f5; border-radius: 4px; }
pre { margin: 0 0 1em; padding: 12px 14px; overflow-x: auto; background: #f6f8fa; border: 1px solid #e4e8ec; border-radius: 8px; }
pre code { padding: 0; background: none; font-size: 1em; }
pre.math, pre.mermaid { text-align: center; background: #f8f9fb; }
figure.mermaid { margin: 0 0 1em; text-align: center; }
figure.mermaid svg { max-width: 100%; height: auto; }
figure.mermaid figcaption { margin-top: .4em; font-size: .85em; color: #59636e; }
figure.math { margin: 0 0 1em; text-align: center; }
figure.math img { max-width: 100%; height: auto; }
pre.raw { white-space: pre-wrap; }
blockquote { margin: 1em 0; padding: .5em 1em; border-left: 4px solid #d0d7de; background: #fafbfc; color: #3d444d; }
blockquote > :last-child { margin-bottom: 0; }
blockquote.note { border-left-color: #0969da; background: #f1f7ff; }
blockquote.tip { border-left-color: #1a7f37; background: #f0fbf3; }
blockquote.warning { border-left-color: #bf8700; background: #fdf7e7; }
blockquote.caution { border-left-color: #cf222e; background: #fdf1f2; }
blockquote.important { border-left-color: #8250df; background: #f8f1fe; }
p.callout-title { margin: 0 0 .4em; font-weight: 700; }
table { width: 100%; margin: 0 0 1em; border-collapse: collapse; }
th, td { padding: 6px 10px; border: 1px solid #d0d7de; vertical-align: top; }
thead th { background: #f6f8fa; font-weight: 600; }
tbody tr:nth-child(2n) td { background: #fbfcfd; }
img { max-width: 100%; height: auto; border-radius: 4px; }
p.image { margin: 0 0 1em; }
hr { height: 0; margin: 2em 0; border: 0; border-top: 1px solid #d0d7de; }
section.footnote { margin: 1em 0; padding-top: .6em; border-top: 1px solid #d0d7de; color: #3d444d; font-size: .95em; }
section.footnote p { margin: 0; }
input[type="checkbox"] { margin-right: .35em; vertical-align: middle; }
`

// exportMaxDepth bounds recursive rendering, so malformed (or later extended)
// block trees cannot recurse forever.
const exportMaxDepth = 64

// exportBlocks writes the body markup of blocks.
func exportBlocks(b *strings.Builder, blocks []*block, depth int) {
	if depth > exportMaxDepth {
		return
	}
	for i := 0; i < len(blocks); {
		bl := blocks[i]
		if bl == nil || bl.hidden {
			i++
			continue
		}
		if exportIsList(bl.kind) {
			j := i + 1
			for j < len(blocks) && blocks[j] != nil && exportIsList(blocks[j].kind) {
				j++
			}
			b.WriteString(exportListText(blocks[i:j], depth))
			i = j
			continue
		}
		b.WriteString(exportBlockText(bl, depth))
		i++
	}
}

func exportIsList(k blockKind) bool {
	return k == bulletBlock || k == numberBlock || k == taskBlock
}

// exportBlockText renders one block, recovering from a malformed model
// instead of taking the whole export down.
func exportBlockText(bl *block, depth int) (out string) {
	if bl == nil || bl.hidden || depth > exportMaxDepth {
		return ""
	}
	defer func() {
		if recover() != nil {
			out = ""
		}
	}()
	var b strings.Builder
	exportBlock(&b, bl, depth)
	return b.String()
}

func exportBlock(b *strings.Builder, bl *block, depth int) {
	switch bl.kind {
	case headingBlock:
		level := bl.level
		if level < 1 {
			level = 1
		}
		if level > 6 {
			level = 6
		}
		tag := "h" + itoa(level)
		b.WriteString("<" + tag + ">" + exportInline(bl.rich) + "</" + tag + ">\n")
	case paraBlock:
		body := exportInline(bl.rich)
		if body == "" {
			return
		}
		b.WriteString("<p>" + body + "</p>\n")
		exportChildren(b, bl, depth)
	case quoteBlock:
		b.WriteString("<blockquote>\n")
		if body := exportInline(bl.rich); body != "" {
			b.WriteString("<p>" + body + "</p>\n")
		}
		exportChildren(b, bl, depth)
		b.WriteString("</blockquote>\n")
	case calloutBlock:
		exportCallout(b, bl, depth)
	case codeBlock:
		exportCode(b, bl)
	case tableBlock:
		exportTable(b, bl.table)
	case rawBlock:
		raw := exportRawSource(bl)
		if s, ok := exportSanitizeHTML(raw, true); ok {
			b.WriteString(s + "\n")
		} else {
			b.WriteString("<pre class=\"raw\">" + exportEsc(raw) + "</pre>\n")
		}
	case imageBlock:
		exportImageBlock(b, bl)
	case mathBlock:
		tex := strings.Trim(bl.tex, "\n")
		if tex == "" && bl.rich != nil {
			tex = strings.Trim(bl.rich.String(), "\n")
		}
		if strings.TrimSpace(tex) == "" {
			return // an empty formula would export as a blank grey bar
		}
		// The page has no scripts and no MathJax: draw the formula and inline
		// the picture, as the editor draws it, instead of printing its TeX.
		if fig, ok := exportMathFigure(tex); ok {
			b.WriteString(fig)
			return
		}
		b.WriteString("<pre class=\"math\">" + exportEsc(tex) + "</pre>\n")
	case footnoteBlock:
		b.WriteString("<section class=\"footnote\" id=\"fn-" + exportAttr(exportFootnoteID(bl.id)) + "\">\n")
		if body := exportInline(bl.rich); body != "" {
			b.WriteString("<p>" + body + "</p>\n")
		}
		exportChildren(b, bl, depth)
		b.WriteString("</section>\n")
	case hrBlock:
		b.WriteString("<hr>\n")
	case htmlBlock:
		if s, ok := exportSanitizeHTML(bl.raw, false); ok {
			b.WriteString(s + "\n")
		}
	default:
		if bl.rich != nil {
			if body := exportInline(bl.rich); body != "" {
				b.WriteString("<p>" + body + "</p>\n")
			}
			return
		}
		raw := exportRawSource(bl)
		if raw != "" {
			b.WriteString("<pre class=\"raw\">" + exportEsc(raw) + "</pre>\n")
		}
	}
}

// exportChildren renders optional nested blocks. The current block model has
// no children field; when it gains one (conventionally `children []*block`),
// quote, callout, footnote, paragraph and list items render it recursively.
func exportChildren(b *strings.Builder, bl *block, depth int) {
	kids := exportChildBlocks(bl)
	if len(kids) == 0 {
		return
	}
	var child strings.Builder
	exportBlocks(&child, kids, depth+1)
	b.WriteString(strings.TrimRight(child.String(), "\n"))
}

// exportChildBlocks returns a stable copy of a block's nested blocks.
func exportChildBlocks(bl *block) (out []*block) {
	if bl == nil {
		return nil
	}
	for _, c := range bl.children {
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// exportRawSource is the source text of a raw (non-Markdown) block.
func exportRawSource(bl *block) string {
	if bl.raw != "" {
		return bl.raw
	}
	if bl.rich != nil {
		return bl.rich.String()
	}
	return ""
}

// mermaidExportable reports whether a block is a Mermaid fence the export
// should draw rather than print.
func mermaidExportable(bl *block) bool {
	return bl != nil && bl.kind == codeBlock && bl.rich != nil &&
		strings.EqualFold(strings.TrimSpace(bl.lang), "mermaid")
}

func exportCode(b *strings.Builder, bl *block) {
	content := ""
	if bl.rich != nil {
		content = strings.TrimRight(bl.rich.String(), "\n")
	} else {
		content = strings.TrimRight(bl.raw, "\n")
	}
	if strings.EqualFold(strings.TrimSpace(bl.lang), "mermaid") {
		if strings.TrimSpace(content) == "" {
			return // an empty fence would export as a blank grey bar
		}
		// A rendered diagram travels with the page: the exported document has
		// no scripts, so <pre class="mermaid"> would show its source text.
		if svg := strings.TrimSpace(bl.svg); svg != "" {
			b.WriteString("<figure class=\"mermaid\">" + svg + "</figure>\n")
			return
		}
		b.WriteString("<pre class=\"mermaid\">" + exportEsc(content) + "</pre>\n")
		return
	}
	b.WriteString("<pre><code")
	if lang := exportLang(bl.lang); lang != "" {
		b.WriteString(" class=\"language-" + exportAttr(lang) + "\"")
	}
	b.WriteString(">" + exportEsc(content) + "</code></pre>\n")
}

// exportMathPic is a formula drawn as a PNG for the page: a data URL, the size
// to show it at in CSS pixels, and how far the text baseline sits below its top.
type exportMathPic struct {
	url  string
	w, h float32
	// baseline is how far below the picture's top the text baseline sits, and
	// below how far above its bottom: an inline picture is placed by the
	// second, as CSS vertical-align counts from the box's bottom edge.
	baseline, below float32
}

// exportMathFigure draws a display formula the way the editor does and returns
// it as a centered figure, or false when it cannot be drawn.
//
// The picture is rendered at twice the page's resolution (scale 2) so it stays
// sharp, with a transparent background so it sits on the page's own color, and
// sized in CSS pixels so a browser does not show it at twice its size. Nothing
// else is embedded: the exported document still has no scripts and no external
// resources.
func exportMathFigure(tex string) (string, bool) {
	pic, ok := exportMathPicture(tex, exportMathSize, false)
	if !ok {
		return "", false
	}
	alt := strings.TrimSpace(mathFallbackText(tex))
	if alt == "" {
		alt = tex
	}
	return "<figure class=\"math\"><img src=\"" + pic.url + "\" alt=\"" + exportAttr(alt) +
		"\" style=\"width:" + exportNum(pic.w) + "px;max-width:100%;height:auto\"></figure>\n", true
}

// exportMathPicture draws a formula in display or inline style, cropped to its
// ink, with the size and baseline the page needs to place it.
func exportMathPicture(tex string, size float32, inline bool) (pic exportMathPic, ok bool) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return pic, false
	}
	defer func() {
		if recover() != nil {
			pic, ok = exportMathPic{}, false
		}
	}()
	box, laid := mathLayoutBox(tex, size, inline)
	if !laid {
		return pic, false
	}
	// The layout's height can miss how far a lower limit or a radical reaches,
	// so the offscreen frame is larger than the formula and the result is
	// cropped to its ink: nothing clips, nothing is wasted.
	width := int(box.w) + 2*exportMathSlackX
	height := int(box.asc+box.desc) + 2*exportMathSlackY
	if width > exportMathMaxWidth || height > exportMathMaxHeight {
		return pic, false // pathologically large: keep the TeX rather than a huge PNG
	}
	img := ui.Render(func(c *ui.Context) {
		ui.Box(c).Width(float32(width)).Height(float32(height)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				// The clip is the rect, so the rect itself must be taller than
				// the formula: a lower limit reaches below the layout's desc.
				paintMathCtx(p, tex,
					ui.Rect{X: 0, Y: exportMathSlackY,
						W: float32(width), H: float32(height) - exportMathSlackY},
					exportMathColor, size, inline)
			})
	}, width, height, exportMathScale)
	// The offscreen surface starts white, so the formula arrives as ink blended
	// over white rather than over transparency: recover its coverage, so the
	// picture carries no background and crops to its ink.
	img = mathPictureInk(img, exportMathColor)
	img, crop := cropOpaqueRect(img, exportMathMargin)
	if !mathPictureHasInk(img) {
		return pic, false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return pic, false
	}
	// Where the baseline falls inside the cropped picture, in device pixels,
	// then in the DIPs the page lays the picture out in.
	baseline := float32(exportMathSlackY+int(box.asc))*exportMathScale - float32(crop.Min.Y)
	pic = exportMathPic{
		url:      "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
		w:        float32(img.Bounds().Dx()) / exportMathScale,
		h:        float32(img.Bounds().Dy()) / exportMathScale,
		baseline: baseline / exportMathScale,
	}
	pic.below = pic.h - pic.baseline
	return pic, true
}

// mathPictureInk turns a rendering of ink over white into one with a
// transparent background: every pixel is the ink blended over white, so the
// darkest channel says how much of it the ink covered. Recovering that coverage
// lets the formula sit on any page background instead of on a white box.
func mathPictureInk(img *image.RGBA, ink ui.Color) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	ir, ig, ib := int(ink.R), int(ink.G), int(ink.B)
	span := 255 - min(ir, min(ig, ib))
	if span <= 0 {
		return img
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i := img.PixOffset(x, y)
			r, g, bl := int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
			dark := 255 - min(r, min(g, bl))
			a := min(255, dark*255/span)
			j := out.PixOffset(x, y)
			if a == 0 {
				out.Pix[j], out.Pix[j+1], out.Pix[j+2], out.Pix[j+3] = 0, 0, 0, 0
				continue
			}
			// image.RGBA holds premultiplied color.
			out.Pix[j] = uint8(ir * a / 255)
			out.Pix[j+1] = uint8(ig * a / 255)
			out.Pix[j+2] = uint8(ib * a / 255)
			out.Pix[j+3] = uint8(a)
		}
	}
	return out
}

// mathPictureHasInk reports whether a rendering shows anything at all.
func mathPictureHasInk(img *image.RGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] != 0 {
				return true
			}
		}
	}
	return false
}

// cropOpaque trims the transparent border of a rendering, leaving margin device
// pixels around the ink. An empty rendering comes back unchanged.
func cropOpaque(img *image.RGBA, margin int) *image.RGBA {
	sub, _ := cropOpaqueRect(img, margin)
	return sub
}

// cropOpaqueRect is cropOpaque reporting the rectangle it kept, which tells a
// caller where the drawing sat inside the frame.
func cropOpaqueRect(img *image.RGBA, margin int) (*image.RGBA, image.Rectangle) {
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[y*img.Stride:]
		for x := b.Min.X; x < b.Max.X; x++ {
			if row[x*4+3] == 0 {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if minX > maxX || minY > maxY {
		return img, b
	}
	rect := image.Rect(
		max(b.Min.X, minX-margin), max(b.Min.Y, minY-margin),
		min(b.Max.X, maxX+1+margin), min(b.Max.Y, maxY+1+margin))
	if sub, ok := img.SubImage(rect).(*image.RGBA); ok {
		return sub, rect
	}
	return img, b
}

// exportInlineMathHTML draws an inline formula as a picture that sits on the
// text baseline, so the page shows the formula rather than its TeX. When it
// cannot be drawn the source stays, as it did before.
func exportInlineMathHTML(tex string) string {
	if pic, ok := exportMathPicture(tex, exportInlineMathSize, true); ok {
		alt := strings.TrimSpace(mathFallbackText(tex))
		if alt == "" {
			alt = tex
		}
		// CSS counts vertical-align from the box's bottom edge, so the picture
		// is lowered by however much of the formula reaches below the baseline.
		align := ""
		if pic.below > 0.05 {
			align = "vertical-align:-" + exportNum(pic.below) + "px;"
		} else if pic.below < -0.05 {
			align = "vertical-align:" + exportNum(-pic.below) + "px;"
		}
		return "<img class=\"math-inline\" src=\"" + pic.url + "\" alt=\"" + exportAttr(alt) +
			"\" style=\"width:" + exportNum(pic.w) + "px;height:" + exportNum(pic.h) + "px;" + align + "\">"
	}
	return "<code class=\"math\">$" + exportEsc(tex) + "$</code>"
}

// exportNum formats a CSS pixel length without trailing zeros.
func exportNum(v float32) string {
	s := strconv.FormatFloat(float64(v), 'f', 2, 32)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

const (
	// exportMathSize is a display formula's type size in DIPs, and the page's
	// body text is 16px, so an inline formula is set at exportInlineMathSize to
	// match the words around it. exportMathScale is the device pixels per DIP
	// in the pictures.
	exportMathSize       = 20
	exportInlineMathSize = 16
	exportMathScale      = 2
	// exportMathSlackX and exportMathSlackY leave room around the laid-out
	// formula for what its metrics do not account for; the ink is cropped back
	// afterwards, so the slack costs nothing in the file.
	exportMathSlackX = 12
	exportMathSlackY = 18
	// exportMathMargin is the transparent border kept around the ink, in device
	// pixels.
	exportMathMargin = 4
	// exportMathMaxWidth and exportMathMaxHeight bound the offscreen frame; a
	// formula larger than this falls back to its source.
	exportMathMaxWidth  = 3000
	exportMathMaxHeight = 1200
)

// exportMathColor matches the exported page's body color.
var exportMathColor = ui.RGBA(31, 35, 40, 255)

// exportLang keeps the first token of a fence info string and only the
// characters a language class may hold.
func exportLang(lang string) string {
	lang = strings.TrimSpace(lang)
	if i := strings.IndexAny(lang, " \t"); i >= 0 {
		lang = lang[:i]
	}
	lang = strings.TrimPrefix(lang, ".")
	var b strings.Builder
	for _, r := range lang {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '+', r == '#', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func exportCallout(b *strings.Builder, bl *block, depth int) {
	kind := exportCalloutKind(bl.callout)
	b.WriteString("<blockquote class=\"" + kind + "\">\n")
	title := strings.TrimSpace(bl.title)
	if title == "" {
		title = exportCalloutTitle(kind)
	}
	b.WriteString("<p class=\"callout-title\">" + exportCell(title) + "</p>\n")
	if body := exportInline(bl.rich); body != "" {
		b.WriteString("<p>" + body + "</p>\n")
	}
	exportChildren(b, bl, depth)
	b.WriteString("</blockquote>\n")
}

// exportCalloutKind maps a callout name onto the five classes the stylesheet
// knows, defaulting to note.
func exportCalloutKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "tip":
		return "tip"
	case "warning":
		return "warning"
	case "caution":
		return "caution"
	case "important":
		return "important"
	default:
		return "note"
	}
}

func exportCalloutTitle(kind string) string {
	switch kind {
	case "tip":
		return "Tip"
	case "warning":
		return "Warning"
	case "caution":
		return "Caution"
	case "important":
		return "Important"
	default:
		return "Note"
	}
}

func exportImageBlock(b *strings.Builder, bl *block) {
	alt := bl.alt
	if !exportURLAllowed(bl.ref) {
		// An unsafe source is dropped; the alternative text still shows.
		if alt = strings.TrimSpace(alt); alt != "" {
			b.WriteString("<p>" + exportEsc(alt) + "</p>\n")
		}
		return
	}
	b.WriteString("<p class=\"image\"><img src=\"" + exportAttr(bl.ref) + "\" alt=\"" + exportAttr(alt) + "\"></p>\n")
}

func exportTable(b *strings.Builder, t *tableData) {
	if t == nil || len(t.header) == 0 {
		return
	}
	cols := len(t.header)
	b.WriteString("<table>\n<thead>\n<tr>")
	for i, h := range t.header {
		b.WriteString("<th" + exportAlignAttr(i, t.align) + ">" + exportCell(h) + "</th>")
	}
	b.WriteString("</tr>\n</thead>\n<tbody>\n")
	for _, row := range t.rows {
		b.WriteString("<tr>")
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			b.WriteString("<td" + exportAlignAttr(i, t.align) + ">" + exportCell(cell) + "</td>")
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody>\n</table>\n")
}

// exportAlignAttr turns one tableData alignment ("---", ":--", "--:", ":-:")
// into align and style attributes.
func exportAlignAttr(col int, align []string) string {
	if col < 0 || col >= len(align) {
		return ""
	}
	a := strings.TrimSpace(align[col])
	left := strings.HasPrefix(a, ":")
	right := strings.HasSuffix(a, ":")
	switch {
	case left && right:
		return " align=\"center\" style=\"text-align:center\""
	case right:
		return " align=\"right\" style=\"text-align:right\""
	case left:
		return " align=\"left\" style=\"text-align:left\""
	default:
		return ""
	}
}

// exportCell renders one table cell's inline Markdown, at least bold, italic,
// code and links.
func exportCell(s string) (out string) {
	defer func() {
		if recover() != nil {
			out = exportEsc(s)
		}
	}()
	rs, as := parseInline(s, attr{})
	return exportInlineText(rs, as)
}

// ---- lists ----

// exportListLevel is one open <ul>/<ol> and whether its current <li> is open.
type exportListLevel struct {
	indent int
	tag    string
	liOpen bool
}

func exportListText(items []*block, depth int) (out string) {
	defer func() {
		if recover() != nil {
			out = ""
		}
	}()
	var b strings.Builder
	exportList(&b, items, depth)
	return b.String()
}

// exportList groups consecutive list blocks into nested <ul>/<ol> lists. The
// block model's indent field is the only nesting information available, so
// items nested only by their markers are rendered as sibling items.
func exportList(b *strings.Builder, items []*block, depth int) {
	if depth > exportMaxDepth {
		return
	}
	var stack []exportListLevel
	closeLevel := func() {
		if len(stack) == 0 {
			return
		}
		top := stack[len(stack)-1]
		if top.liOpen {
			b.WriteString("</li>")
		}
		b.WriteString("</" + top.tag + ">")
		stack = stack[:len(stack)-1]
	}
	closeAll := func() {
		for len(stack) > 0 {
			closeLevel()
		}
	}
	openList := func(indent int, tag string, bl *block) {
		b.WriteString("<" + tag)
		if tag == "ol" && bl.number > 1 {
			b.WriteString(" start=\"" + itoa(bl.number) + "\"")
		}
		b.WriteString(">")
		stack = append(stack, exportListLevel{indent: indent, tag: tag})
	}
	for _, it := range items {
		if it == nil {
			continue
		}
		indent := it.indent
		if indent < 0 {
			indent = 0
		}
		tag := "ul"
		if it.kind == numberBlock {
			tag = "ol"
		}
		for len(stack) > 0 && indent < stack[len(stack)-1].indent {
			closeLevel()
		}
		switch {
		case len(stack) == 0:
			openList(indent, tag, it)
		case indent > stack[len(stack)-1].indent:
			if top := &stack[len(stack)-1]; !top.liOpen {
				b.WriteString("<li>")
				top.liOpen = true
			}
			openList(indent, tag, it)
		default:
			top := &stack[len(stack)-1]
			if top.tag != tag {
				closeLevel()
				openList(indent, tag, it)
			} else {
				if top.liOpen {
					b.WriteString("</li>")
				}
			}
		}
		cls := ""
		if it.kind == taskBlock {
			cls = " class=\"task\""
		}
		b.WriteString("<li" + cls + ">")
		stack[len(stack)-1].liOpen = true
		if it.kind == taskBlock {
			b.WriteString("<input type=\"checkbox\" disabled")
			if it.checked {
				b.WriteString(" checked")
			}
			b.WriteString("> ")
		}
		b.WriteString(exportInline(it.rich))
		exportChildren(b, it, depth)
	}
	closeAll()
	b.WriteString("\n")
}

// ---- inline ----

// exportTag is one open inline element. key distinguishes elements whose
// attributes differ, so that a link with another href is closed and reopened.
type exportTag struct {
	name string
	key  string
}

// exportInline renders a rich text surface as HTML.
func exportInline(rt *richText) (out string) {
	if rt == nil {
		return ""
	}
	defer func() {
		if recover() != nil {
			out = exportEsc(rt.String())
		}
	}()
	return exportInlineText(rt.text, rt.attrs)
}

// exportInlineText writes runes with their attributes as nested inline HTML.
func exportInlineText(text []rune, attrs []*attr) string {
	var b strings.Builder
	n := len(text)
	if len(attrs) < n {
		n = len(attrs)
	}
	var open []exportTag
	closeTo := func(k int) {
		for i := len(open) - 1; i >= k; i-- {
			b.WriteString("</" + open[i].name + ">")
		}
		if k < len(open) {
			open = open[:k]
		}
	}
	for i := 0; i < n; {
		a := attrs[i]
		j := i + 1
		for j < n && sameAttr(attrs[j], a) {
			j++
		}
		want := exportTags(*a)
		k := 0
		for k < len(open) && k < len(want) && open[k] == want[k] {
			k++
		}
		closeTo(k)
		for _, t := range want[k:] {
			if t.name == "a" {
				b.WriteString("<a href=\"" + exportAttr(a.link) + "\"")
				if a.title != "" {
					b.WriteString(" title=\"" + exportAttr(a.title) + "\"")
				}
				b.WriteString(">")
			} else {
				b.WriteString("<" + t.name + ">")
			}
			open = append(open, t)
		}
		exportLeaf(&b, string(text[i:j]), *a)
		i = j
	}
	closeTo(0)
	return b.String()
}

// exportTags is the (ordered) set of wrappers one attr run needs.
func exportTags(a attr) []exportTag {
	var tags []exportTag
	if a.link != "" && exportURLAllowed(a.link) {
		tags = append(tags, exportTag{name: "a", key: a.link + "\x00" + a.title})
	}
	if a.bold {
		tags = append(tags, exportTag{name: "strong"})
	}
	if a.italic {
		tags = append(tags, exportTag{name: "em"})
	}
	if a.strike {
		tags = append(tags, exportTag{name: "del"})
	}
	if a.underline {
		tags = append(tags, exportTag{name: "u"})
	}
	if a.code {
		tags = append(tags, exportTag{name: "code"})
	}
	return tags
}

// exportLeaf writes one run's content: an image, inline math, a footnote
// reference, or escaped text with line breaks.
func exportLeaf(b *strings.Builder, s string, a attr) {
	switch {
	case a.image != "":
		if exportURLAllowed(a.image) {
			b.WriteString("<img src=\"" + exportAttr(a.image) + "\" alt=\"" + exportAttr(a.alt) + "\"")
			if a.title != "" {
				b.WriteString(" title=\"" + exportAttr(a.title) + "\"")
			}
			b.WriteString(">")
		} else if alt := strings.TrimSpace(a.alt); alt != "" {
			b.WriteString(exportEsc(alt))
		}
		return
	case a.math != "":
		b.WriteString(exportInlineMathHTML(a.math))
		return
	case a.footnote != "":
		id := exportFootnoteID(a.footnote)
		label := strings.TrimSpace(s)
		if label == "" {
			label = a.footnote
		}
		b.WriteString("<sup><a href=\"#fn-" + exportAttr(id) + "\">" + exportEsc(label) + "</a></sup>")
		return
	}
	for i, part := range strings.Split(s, "\n") {
		if i > 0 {
			b.WriteString("<br>")
		}
		b.WriteString(exportEsc(part))
	}
}

// exportFootnoteID keeps a footnote identifier usable as a fragment.
func exportFootnoteID(id string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(id) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == ':':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "note"
	}
	return b.String()
}

// exportEsc escapes text content.
func exportEsc(s string) string { return stdhtml.EscapeString(s) }

// exportAttr escapes an attribute value.
func exportAttr(s string) string { return stdhtml.EscapeString(s) }

// exportURLAllowed reports whether a URL may be emitted: http, https, mailto,
// a fragment or a relative reference.
func exportURLAllowed(raw string) bool {
	u := strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', '\x00':
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	if u == "" {
		return false
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "#") || strings.HasPrefix(low, "/") ||
		strings.HasPrefix(low, "./") || strings.HasPrefix(low, "../") {
		return true
	}
	for _, scheme := range []string{"http://", "https://", "mailto:"} {
		if strings.HasPrefix(low, scheme) {
			return true
		}
	}
	// A relative reference with no scheme has no ":" before any path
	// separator.
	if i := strings.IndexAny(low, ":/?#"); i >= 0 && low[i] == ':' {
		return false
	}
	return true
}

// ---- raw HTML ----

// exportDropTags are elements an export never carries: they either execute,
// load resources, or style the exported document.
var exportDropTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "frame": true,
	"frameset": true, "object": true, "embed": true, "applet": true,
	"form": true, "input": true, "button": true, "select": true,
	"textarea": true, "link": true, "meta": true, "base": true,
	"noscript": true, "template": true, "svg": true, "math": true,
	"audio": true, "video": true, "source": true, "track": true,
}

// exportSanitizeHTML parses raw HTML, drops scripts, styles, event handlers
// and URLs with an unsafe scheme, and returns the remaining markup.
//
// requireSafe is for raw source blocks: they are exported only when the whole
// source was safe; otherwise the caller escapes them as text. HTML blocks are
// exported after cleaning instead.
func exportSanitizeHTML(raw string, requireSafe bool) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed[0] != '<' {
		return "", false
	}
	root, err := nethtml.Parse(strings.NewReader(raw))
	if err != nil || root == nil {
		return "", false
	}
	unsafeFound := exportCleanTree(root)
	if requireSafe && unsafeFound {
		return "", false
	}
	var b strings.Builder
	for _, c := range exportBodyChildren(root) {
		if err := nethtml.Render(&b, c); err != nil {
			return "", false
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", false
	}
	return out, true
}

// exportBodyChildren returns the nodes of a parsed fragment: the <body>'s
// children when the parser made one, and the root's children otherwise.
func exportBodyChildren(root *nethtml.Node) []*nethtml.Node {
	var find func(*nethtml.Node) *nethtml.Node
	find = func(n *nethtml.Node) *nethtml.Node {
		if n.Type == nethtml.ElementNode && n.Data == "body" {
			return n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if found := find(c); found != nil {
				return found
			}
		}
		return nil
	}
	src := root
	if body := find(root); body != nil {
		src = body
	}
	var out []*nethtml.Node
	for c := src.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

// exportCleanTree removes dangerous nodes and attributes; it reports whether
// it removed anything unsafe.
func exportCleanTree(n *nethtml.Node) bool {
	unsafeFound := false
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if !exportCleanNode(c, &unsafeFound) {
				n.RemoveChild(c)
			} else {
				walk(c)
			}
			c = next
		}
	}
	walk(n)
	return unsafeFound
}

// exportCleanNode sanitizes one node and reports whether to keep it.
func exportCleanNode(n *nethtml.Node, unsafeFound *bool) bool {
	switch n.Type {
	case nethtml.CommentNode:
		return false
	case nethtml.ElementNode:
		if exportDropTags[strings.ToLower(n.Data)] {
			*unsafeFound = true
			return false
		}
		kept := n.Attr[:0]
		for _, a := range n.Attr {
			k := strings.ToLower(a.Key)
			if strings.HasPrefix(k, "on") || k == "srcdoc" {
				*unsafeFound = true
				continue
			}
			switch k {
			case "href", "src", "action", "formaction", "poster", "background", "xlink:href", "srcset":
				if !exportURLAllowed(a.Val) {
					*unsafeFound = true
					continue
				}
			case "style":
				if exportUnsafeStyle(a.Val) {
					*unsafeFound = true
					continue
				}
			}
			kept = append(kept, a)
		}
		n.Attr = kept
	}
	return true
}

// exportUnsafeStyle reports whether inline CSS could execute or load code.
func exportUnsafeStyle(s string) bool {
	low := strings.ToLower(s)
	for _, bad := range []string{"javascript:", "vbscript:", "expression(", "behavior:", "-moz-binding", "url("} {
		if strings.Contains(low, bad) {
			return true
		}
	}
	return false
}
