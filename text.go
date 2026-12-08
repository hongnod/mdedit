package mdedit

import (
	"context"
	"math"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// attr is the inline formatting of one run. The rare parts of it — a link, a
// footnote, a picture or a formula — are strings, so a record is wide; the runes
// of a run share one through a pointer (attrs []*attr), and a character usually
// costs the pointer rather than the record.
type attr struct {
	bold, italic, strike, code bool
	// underline comes from Markdown's inline <u> and from HTML; mono renders
	// the run in the theme's monospace face without code's background.
	underline, mono bool
	link            string
	title           string
	footnote        string
	image           string
	alt             string
	math            string
	color           ui.Color
	// bg paints a highlight behind the run, as CSS background-color or <mark>.
	bg ui.Color
	// size overrides the run's font size in DIPs; shift raises it (positive)
	// or lowers it (negative) from the baseline, for sup/sub.
	size, shift float32
}

// sameAttrs returns n runes' worth of one formatting record, shared.
func sameAttrs(a attr, n int) []*attr {
	if n <= 0 {
		return nil
	}
	p := &a
	out := make([]*attr, n)
	for i := range out {
		out[i] = p
	}
	return out
}

// fillAttrs returns n slots, each with the plain formatting record, for a
// caller that replaces them one by one.
func fillAttrs(n int) []*attr {
	return sameAttrs(attr{}, n)
}

type snapshot struct {
	text   []rune
	attrs  []*attr
	anchor int
	caret  int
}

// richText is a single editable rich-text surface. It owns its buffer,
// selection, marked text, layout and undo history; mygo supplies input
// methods and text shaping.
type richText struct {
	text   []rune
	attrs  []*attr
	anchor int // rune offsets
	caret  int
	typing attr

	marked      bool
	markedStart int
	markedEnd   int

	font   ui.Font
	mono   ui.Font
	color  ui.Color
	link   ui.Color
	codeBg ui.Color
	selCol ui.Color
	plain  bool
	// align lays the paragraphs out; width, when set, wraps them at that many
	// DIPs instead of the window width minus the editor's padding.
	align ui.Align
	width float32
	// static marks a read-only fragment, as rendered HTML: it paints and opens
	// links but takes no focus and no text input.
	static bool
	// contextMenu, when set, replaces the text field's own menu.
	contextMenu func(m *ui.Menu)
	// Accessible name, role and description of the surface. role 0 keeps the
	// default text field, and label is the (localized) block kind.
	role         ui.Role
	accessLabel  string
	accessDesc   string
	accessLevel  int
	accessHidden bool
	wantFocus    bool

	layout    *ui.TextLayout
	layoutW   float32
	layoutVer int
	ver       int
	notified  int

	undo []snapshot
	redo []snapshot

	onChange   func()
	onEnter    func(caret int) bool
	onCmdEnter func() bool
	onBack     func() bool
	onPointer  func(off int, shift bool) bool
	// onDragMove is called with the pointer's window position while a press in
	// this field drags; returning true means the editor took the drag, as the
	// cross-block selection does when it leaves the field.
	onDragMove func(x, y float32) bool
	onDragEnd  func()
	onCommand  func(name string) bool
	onText     func(s string) bool
	onArrow    func(dir int, shift bool) bool
	onMove     func(dir int) bool
	onNav      func(dir int) bool
	onShortcut func(name string) bool
	onApply    func() bool
	onEscape   func() bool
	focused    bool
	pressing   bool
	readOnly   bool
	host       Host
	imgHost    ImageHost
	imgCache   map[string]*ui.Bitmap
	imgFail    map[string]bool
	mathHost   MathHost
	mathCache  map[string]*ui.Bitmap
	mathFail   map[string]bool

	override   bool
	overrideLo int
	overrideHi int
	hideCaret  bool
	label      string

	// clickCount, lastClick and the point of the previous press select a word
	// on a second press and the block's text on a third.
	clickCount int
	lastClick  time.Time
	lastX      float32
	lastY      float32
}

func newRichText(s string, a attr, font ui.Font, color, sel ui.Color) *richText {
	t := &richText{font: font, color: color, selCol: sel, typing: a}
	t.replaceAll(s, func(i int) attr { return a })
	t.caret = len(t.text)
	t.anchor = t.caret
	return t
}

func newRichMarkdown(s string, font ui.Font, color, sel ui.Color, refs ...map[string]string) *richText {
	t := &richText{font: font, color: color, selCol: sel}
	rs, as := parseInline(s, attr{}, refs...)
	t.text, t.attrs = rs, as
	t.caret = len(t.text)
	t.anchor = t.caret
	t.syncTyping()
	return t
}

func (t *richText) replaceAll(s string, at func(int) attr) {
	t.text = []rune(s)
	t.attrs = make([]*attr, len(t.text))
	// Consecutive runes that share a formatting share the record.
	var prev *attr
	for i := range t.text {
		a := at(i)
		if prev == nil || *prev != a {
			prev = &a
		}
		t.attrs[i] = prev
	}
	t.ver++
	t.layout = nil
}

func (t *richText) String() string { return string(t.text) }

func (t *richText) view(c *ui.Context, height float32) ui.Element {
	w, _ := c.Size()
	tw := t.width
	if tw <= 0 {
		tw = w - 80
	}
	if tw < 40 {
		tw = 40
	}
	lay := t.ensureLayout(tw)
	_, lh := lay.Size()
	h := lh
	if h < 24 {
		h = 24
	}
	if height > 0 {
		h = height
	}
	el := ui.Box(c).
		Height(h + 8).
		FillWidth().
		Cursor(ui.CursorText).
		HandleInput(t.handleInput).
		Draw(t.draw)
	if t.contextMenu != nil {
		el = el.ContextMenu(t.contextMenu)
	}
	if !t.static {
		el = el.Focusable().HandleTextInput(t).FocusRing(true)
	}
	role := t.role
	if role == ui.RoleAuto {
		role = ui.RoleTextField
	}
	el = el.Role(role)
	if t.accessHidden {
		el = el.AccessHidden(true)
	}
	if role == ui.RoleTextField || role == ui.RoleHeading {
		el = el.Value(t.String())
	}
	if !t.static {
		el = el.Multiline(true)
	}
	if t.readOnly {
		el = el.ReadOnly(true)
	}
	label := t.label
	if t.accessLabel != "" {
		label = t.accessLabel
	}
	if label != "" {
		el = el.Label(label)
	}
	if t.accessDesc != "" {
		el = el.Description(t.accessDesc)
	}
	if t.accessLevel > 0 {
		el = el.Level(t.accessLevel)
	}
	if t.wantFocus {
		el = el.Focus()
		t.wantFocus = false
	}
	return el
}

func (t *richText) ensureLayout(width float32) *ui.TextLayout {
	if t.layout != nil && t.layoutW == width && t.layoutVer == t.ver {
		return t.layout
	}
	if t.align != ui.Start {
		t.layout = ui.ShapeRichTextWith(t.spans(), t.font, ui.TextShape{Width: width, Align: t.align})
	} else {
		t.layout = ui.ShapeRichText(t.spans(), t.font, width)
	}
	t.layoutW = width
	t.layoutVer = t.ver
	return t.layout
}

func (t *richText) spans() []ui.Span {
	if len(t.text) == 0 {
		return nil
	}
	var out []ui.Span
	for i := 0; i < len(t.text); {
		j := i + 1
		for j < len(t.text) && sameAttr(t.attrs[j], t.attrs[i]) {
			j++
		}
		a := t.attrs[i]
		s := ui.Span{Text: string(t.text[i:j])}
		if a.image != "" {
			w, h := t.imageSize(a.image)
			s = ui.Span{Text: "\uFFFC", ObjectWidth: w, ObjectHeight: h}
		}
		if a.math != "" {
			w, h := t.mathSize(a.math)
			s = ui.Span{Text: "\uFFFC", ObjectWidth: w, ObjectHeight: h, ObjectDescent: 4}
		}
		if a.bold {
			s.Weight = 700
		}
		s.Italic = a.italic
		s.Strikethrough = a.strike
		s.Underline = a.underline
		if a.code || a.mono {
			s.Font = t.mono.Family
			if a.size <= 0 {
				s.Size = t.mono.Size
			}
		}
		if a.size > 0 {
			s.Size = a.size
		}
		if a.bg != (ui.Color{}) {
			s.Background = a.bg
			s.Radius = 2
			s.PaddingX = 2
		} else if a.code {
			s.Background = t.codeBg
		}
		if a.shift != 0 {
			s.BaselineShift = a.shift
		}
		if a.link != "" {
			s.Underline = true
			s.Color = t.link
		}
		if a.color != (ui.Color{}) {
			s.Color = a.color
		}
		if a.footnote != "" {
			s.Size = t.font.Size * 0.75
			s.BaselineShift = t.font.Size * 0.35
			s.Color = t.link
		}
		out = append(out, s)
		i = j
	}
	return out
}

func (t *richText) imageSize(ref string) (w, h float32) {
	b := t.image(ref)
	if b == nil {
		return 120, 28
	}
	iw, ih := b.Size()
	if iw <= 0 || ih <= 0 {
		return 120, 28
	}
	w, h = 220, 160
	if float32(iw)/w > float32(ih)/h {
		h = w * float32(ih) / float32(iw)
	} else {
		w = h * float32(iw) / float32(ih)
	}
	return w, h
}

func (t *richText) math(ref string) *ui.Bitmap {
	if t.mathCache == nil {
		t.mathCache = map[string]*ui.Bitmap{}
	}
	if b, ok := t.mathCache[ref]; ok {
		return b
	}
	if t.mathFail[ref] || t.mathHost == nil || ref == "" {
		return nil
	}
	img, err := t.mathHost.RenderMath(context.Background(), ref, 18)
	if err != nil || img == nil {
		if t.mathFail == nil {
			t.mathFail = map[string]bool{}
		}
		t.mathFail[ref] = true
		return nil
	}
	b := ui.NewBitmap(img)
	t.mathCache[ref] = b
	return b
}

func (t *richText) mathSize(tex string) (w, h float32) {
	b := t.math(tex)
	if b == nil {
		w, h = mathIntrinsicSizeInline(tex, 18)
		if h < 22 {
			h = 22
		}
		if w < 10 {
			w = 10
		}
		return w, h
	}
	iw, ih := b.Size()
	if iw <= 0 || ih <= 0 {
		return 80, 24
	}
	h = 24
	w = h * float32(iw) / float32(ih)
	return w, h
}

func (t *richText) image(ref string) *ui.Bitmap {
	if t.imgCache == nil {
		t.imgCache = map[string]*ui.Bitmap{}
	}
	if b, ok := t.imgCache[ref]; ok {
		return b
	}
	if t.imgFail[ref] || t.imgHost == nil || ref == "" {
		return nil
	}
	img, err := t.imgHost.LoadImage(context.Background(), ref)
	if err != nil || img == nil {
		if t.imgFail == nil {
			t.imgFail = map[string]bool{}
		}
		t.imgFail[ref] = true
		return nil
	}
	b := ui.NewBitmap(img)
	t.imgCache[ref] = b
	return b
}

func (t *richText) Markdown() string {
	if t.plain {
		return string(t.text)
	}
	return markdownInline(t.text, t.attrs)
}

func (t *richText) apply(fn func(*attr)) {
	a, c := t.sorted()
	if a == c {
		fn(&t.typing)
		return
	}
	t.beginEdit()
	for i := a; i < c; i++ {
		// The record may be shared by the runes of a run: give this rune its
		// own before changing it, so the rest of the run keeps its formatting.
		v := *t.attrs[i]
		fn(&v)
		t.attrs[i] = &v
	}
	t.typing = *t.attrs[max(0, c-1)]
	t.ver++
	t.layout = nil
	t.changed()
}

func (t *richText) syncTyping() {
	if t.caret > 0 && t.caret <= len(t.attrs) {
		t.typing = *t.attrs[t.caret-1]
	} else if t.caret < len(t.attrs) {
		t.typing = *t.attrs[t.caret]
	} else {
		t.typing = attr{}
	}
}

func (t *richText) ToggleBold()      { t.apply(func(a *attr) { a.bold = !a.bold }) }
func (t *richText) ToggleItalic()    { t.apply(func(a *attr) { a.italic = !a.italic }) }
func (t *richText) ToggleStrike()    { t.apply(func(a *attr) { a.strike = !a.strike }) }
func (t *richText) ToggleCode()      { t.apply(func(a *attr) { a.code = !a.code }) }
func (t *richText) ToggleUnderline() { t.apply(func(a *attr) { a.underline = !a.underline }) }
func (t *richText) ClearFormatting() { t.apply(func(a *attr) { *a = attr{} }) }

func (t *richText) draw(p *ui.Painter, r ui.Rect) {
	lay := t.ensureLayout(r.W)
	p.TextLayout(lay, r.X, r.Y, t.color)
	for _, sel := range lay.SelectionRects(t.selectionRanges()...) {
		p.Fill(ui.Rect{X: r.X + sel.X, Y: r.Y + sel.Y, W: sel.W, H: sel.H}, t.selCol, 0)
	}
	if t.focused && !t.hideCaret {
		caret := lay.Caret(t.utf16(t.caret))
		p.Fill(ui.Rect{X: r.X + caret.X, Y: r.Y + caret.Y, W: 1, H: caret.H}, t.color, 0)
	}
	var slots []int
	for i, ch := range t.text {
		if ch == '\uFFFC' {
			slots = append(slots, i)
		}
	}
	for i, obj := range lay.Objects() {
		if i >= len(slots) {
			break
		}
		a := t.attrs[slots[i]]
		rect := ui.Rect{X: r.X + obj.Rect.X, Y: r.Y + obj.Rect.Y, W: obj.Rect.W, H: obj.Rect.H}
		if bmp := t.image(a.image); bmp != nil {
			p.Image(bmp, rect, ui.Contain)
		} else if a.math != "" {
			if mb := t.math(a.math); mb != nil {
				p.Image(mb, rect, ui.Contain)
			} else if !paintMathInline(p, a.math, rect, t.link, 18) {
				p.Text(rect.X, rect.Y+rect.H/2, "$"+a.math+"$", 12, t.link)
			}
		} else {
			p.Text(rect.X, rect.Y+rect.H/2, "["+a.alt+"]", 12, t.link)
		}
	}
}

func (t *richText) selectionRanges() []ui.TextInputRange {
	if t.override {
		a, c := t.overrideLo, t.overrideHi
		if a > c {
			a, c = c, a
		}
		return []ui.TextInputRange{{Start: t.utf16(a), End: t.utf16(c)}}
	}
	if t.anchor == t.caret {
		return nil
	}
	a, c := t.utf16(t.anchor), t.utf16(t.caret)
	if a > c {
		a, c = c, a
	}
	return []ui.TextInputRange{{Start: a, End: c}}
}

// ---- ui.TextInputClient ----

func (t *richText) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	start, end := t.runeIndex(r.Start), t.runeIndex(r.End)
	if start > end {
		start, end = end, start
	}
	return string(t.text[start:end]), ui.TextInputRange{Start: t.utf16(start), End: t.utf16(end)}
}

func (t *richText) Selection() ui.TextInputSelection {
	return ui.TextInputSelection{
		Range:    ui.TextInputRange{Start: t.utf16(t.anchor), End: t.utf16(t.caret)},
		Reversed: t.caret < t.anchor,
	}
}

func (t *richText) MarkedRange() (ui.TextInputRange, bool) {
	if !t.marked {
		return ui.TextInputRange{}, false
	}
	return ui.TextInputRange{Start: t.utf16(t.markedStart), End: t.utf16(t.markedEnd)}, true
}

func (t *richText) ReplaceText(r *ui.TextInputRange, s string) {
	if t.readOnly {
		return
	}
	if t.onText != nil && t.onText(s) {
		t.marked = false
		return
	}
	t.beginEdit()
	if r != nil {
		t.replaceRange(t.runeIndex(r.Start), t.runeIndex(r.End), s)
	} else if t.marked {
		t.replaceRange(t.markedStart, t.markedEnd, s)
	} else {
		a, c := t.anchor, t.caret
		if a > c {
			a, c = c, a
		}
		t.replaceRange(a, c, s)
	}
	t.marked = false
	t.foldInline()
	t.changed()
}

func (t *richText) SetMarkedText(r *ui.TextInputRange, s string, selected ui.TextInputRange) {
	t.beginEdit()
	var start, end int
	if r != nil {
		start, end = t.runeIndex(r.Start), t.runeIndex(r.End)
	} else if t.marked {
		start, end = t.markedStart, t.markedEnd
	} else {
		start, end = t.anchor, t.caret
		if start > end {
			start, end = end, start
		}
	}
	t.replaceRange(start, end, s)
	t.marked = true
	t.markedStart = start
	t.markedEnd = start + len([]rune(s))
	// Selected is relative to s, in UTF-16.
	sel := []rune(s)
	t.anchor = start + runeAtUTF16(sel, selected.Start)
	t.caret = start + runeAtUTF16(sel, selected.End)
	t.changed()
}

func (t *richText) UnmarkText() {
	if !t.marked {
		return
	}
	t.marked = false
	// An input method's composition ends here, so text it committed folds the
	// markers it typed like any other keystroke.
	t.foldInline()
	t.changed()
}

func (t *richText) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	lay := t.layout
	if lay == nil {
		return ui.Rect{}, r, false
	}
	rects := lay.SelectionRects(r)
	if len(rects) == 0 {
		return ui.Rect{}, r, false
	}
	out := rects[0]
	for _, x := range rects[1:] {
		if x.X < out.X {
			out.X = x.X
		}
		if x.Y < out.Y {
			out.Y = x.Y
		}
		if x.X+x.W > out.X+out.W {
			out.W = x.X + x.W - out.X
		}
		if x.Y+x.H > out.Y+out.H {
			out.H = x.Y + x.H - out.Y
		}
	}
	return out, r, true
}

func (t *richText) IndexForPoint(p ui.Point) (int, bool) {
	lay := t.layout
	if lay == nil {
		return 0, false
	}
	return lay.IndexAt(p), true
}

// ---- input ----

func (t *richText) handleInput(ev ui.InputEvent) bool {
	if t.static {
		// A rendered fragment is not editable: it only opens links.
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			if lay := t.layout; lay != nil {
				ri := t.runeIndex(lay.IndexAt(ui.Point{X: ev.X, Y: ev.Y}))
				if ri < len(t.attrs) && t.attrs[ri].link != "" && t.host != nil {
					_ = t.host.OpenLink(t.attrs[ri].link)
					return true
				}
			}
		}
		return false
	}
	if t.readOnly {
		switch ev.Kind {
		case ui.InputText, ui.InputCompose:
			return true
		case ui.InputKeyDown:
			switch ev.Key {
			case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter:
				return true
			}
		case ui.InputCommand:
			if ev.Text != "copy" && ev.Text != "selectAll" {
				return true
			}
		}
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		// The secondary button is the context menu's, not a caret move.
		if ev.Button != 0 {
			return false
		}
		lay := t.layout
		if lay == nil {
			return false
		}
		t.pressing = true
		idx16 := lay.IndexAt(ui.Point{X: ev.X, Y: ev.Y})
		ri := t.runeIndex(idx16)
		if t.onPointer != nil && t.onPointer(ri, ev.Mods&ui.Shift != 0) {
			return true
		}
		if ri < len(t.attrs) && t.attrs[ri].link != "" && t.host != nil {
			_ = t.host.OpenLink(t.attrs[ri].link)
			return true
		}
		// A second press selects the word under the pointer, a third the whole
		// block, as in any text editor; the caret moves on the first.
		press := time.Now()
		near := math.Abs(float64(ev.X-t.lastX)) <= 4 && math.Abs(float64(ev.Y-t.lastY)) <= 4
		if ev.Mods == 0 && near && press.Sub(t.lastClick) <= 400*time.Millisecond {
			t.clickCount = min(t.clickCount+1, 3)
		} else {
			t.clickCount = 1
		}
		t.lastClick, t.lastX, t.lastY = press, ev.X, ev.Y
		switch {
		case t.clickCount == 2:
			t.anchor, t.caret = wordRange(t.text, ri)
			t.syncTyping()
			t.changed()
			return true
		case t.clickCount >= 3:
			t.anchor, t.caret = 0, len(t.text)
			t.syncTyping()
			t.changed()
			return true
		}
		t.caret = ri
		if ev.Mods&ui.Shift == 0 {
			t.anchor = t.caret
		}
		t.syncTyping()
		t.changed()
		return true
	case ui.InputPointerMove:
		if t.pressing {
			// A drag that leaves this field belongs to the editor, which may
			// select across blocks; inside it the caret follows the pointer.
			if t.onDragMove != nil && t.onDragMove(ev.X, ev.Y) {
				return true
			}
			if lay := t.layout; lay != nil {
				t.caret = t.runeIndex(lay.IndexAt(ui.Point{X: ev.X, Y: ev.Y}))
				t.syncTyping()
				t.changed()
			}
			return true
		}
		return false
	case ui.InputPointerUp:
		t.pressing = false
		if t.onDragEnd != nil {
			t.onDragEnd()
		}
		return true
	case ui.InputKeyDown:
		return t.key(ev)
	case ui.InputText:
		if ev.Text != "" {
			if t.onText != nil && t.onText(ev.Text) {
				return true
			}
			t.beginEdit()
			t.insert(ev.Text)
			t.foldInline()
			t.changed()
			return true
		}
	case ui.InputCompose:
		if ev.Text == "" {
			t.UnmarkText()
		} else {
			t.SetMarkedText(nil, ev.Text, ui.TextInputRange{Start: ev.Caret, End: ev.Caret})
		}
		return true
	case ui.InputCommand:
		if t.onCommand != nil && t.onCommand(ev.Text) {
			return true
		}
		switch ev.Text {
		case "copy":
			t.copy(false)
			return true
		case "cut":
			t.copy(true)
			return true
		case "paste":
			if s := mygo.Clipboard.ReadText(); s != "" {
				t.beginEdit()
				t.insert(s)
				t.foldInline()
				t.changed()
			}
			return true
		case "selectAll":
			t.anchor, t.caret = 0, len(t.text)
			t.changed()
			return true
		case "undo":
			t.Undo()
			return true
		case "redo":
			t.Redo()
			return true
		}
	}
	return false
}

func (t *richText) key(ev ui.InputEvent) bool {
	shift := ev.Mods&ui.Shift != 0
	cmd := ev.Mods&ui.Cmd != 0
	if ev.Mods&ui.Alt != 0 && !cmd {
		switch ev.Key {
		case ui.KeyUp:
			if t.onNav != nil {
				return t.onNav(-1)
			}
		case ui.KeyDown:
			if t.onNav != nil {
				return t.onNav(1)
			}
		}
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 && t.onEscape != nil {
		return t.onEscape()
	}
	if cmd {
		if shift {
			if name := formatShortcut(ev.Key); name != "" && t.onShortcut != nil && t.onShortcut(name) {
				return true
			}
		}
		switch ev.Key {
		case ui.KeyEnter:
			if t.onApply != nil {
				return t.onApply()
			}
		case ui.KeyUp:
			if shift && t.onMove != nil && t.onMove(-1) {
				return true
			}
		case ui.KeyDown:
			if shift && t.onMove != nil && t.onMove(1) {
				return true
			}
		case ui.KeyB:
			if t.onCommand != nil && t.onCommand("bold") {
				return true
			}
			t.ToggleBold()
			return true
		case ui.KeyI:
			if t.onCommand != nil && t.onCommand("italic") {
				return true
			}
			t.ToggleItalic()
			return true
		case ui.KeyU:
			if t.onCommand != nil && t.onCommand("underline") {
				return true
			}
			t.ToggleUnderline()
			return true
		case ui.KeyBackquote:
			if t.onCommand != nil && t.onCommand("code") {
				return true
			}
			t.ToggleCode()
			return true
		case ui.KeyC:
			if t.onCommand != nil && t.onCommand("copy") {
				return true
			}
			t.copy(false)
			return true
		case ui.KeyX:
			if t.onCommand != nil && t.onCommand("cut") {
				return true
			}
			t.copy(true)
			return true
		case ui.KeyV:
			if t.onCommand != nil && t.onCommand("paste") {
				return true
			}
		case ui.KeyA:
			if t.onCommand != nil && t.onCommand("selectAll") {
				return true
			}
		case ui.KeyZ:
			if shift {
				if t.onCommand != nil && t.onCommand("redo") {
					return true
				}
				t.Redo()
			} else {
				if t.onCommand != nil && t.onCommand("undo") {
					return true
				}
				t.Undo()
			}
			return true
		case ui.KeyY:
			if t.onCommand != nil && t.onCommand("redo") {
				return true
			}
			t.Redo()
			return true
		}
	}
	switch ev.Key {
	case ui.KeyLeft:
		if shift && t.caret == 0 && t.onArrow != nil && t.onArrow(-1, true) {
			return true
		}
		t.move(-1, shift)
		return true
	case ui.KeyRight:
		if shift && t.caret == len(t.text) && t.onArrow != nil && t.onArrow(1, true) {
			return true
		}
		t.move(1, shift)
		return true
	case ui.KeyUp, ui.KeyDown:
		dir := 1
		if ev.Key == ui.KeyUp {
			dir = -1
		}
		if shift && t.onArrow != nil && t.onArrow(dir, true) {
			return true
		}
		lay := t.layout
		if lay == nil {
			return false
		}
		caret := lay.Caret(t.utf16(t.caret))
		dy := float32(t.font.Size) * 1.6
		if ev.Key == ui.KeyUp {
			dy = -dy
		}
		idx := lay.IndexAt(ui.Point{X: caret.X, Y: caret.Y + dy})
		prev := t.caret
		t.caret = t.runeIndex(idx)
		if !shift && t.caret == prev && t.onNav != nil {
			// Already on the first or last line: the arrow moves to the block
			// above or below, as in every block editor.
			if t.onNav(dir) {
				return true
			}
		}
		if !shift {
			t.anchor = t.caret
		}
		t.syncTyping()
		t.changed()
		return true
	case ui.KeyHome:
		if !shift {
			t.anchor = 0
		}
		t.caret = 0
		t.syncTyping()
		t.changed()
		return true
	case ui.KeyEnd:
		if !shift {
			t.anchor = len(t.text)
		}
		t.caret = len(t.text)
		t.syncTyping()
		t.changed()
		return true
	case ui.KeyBackspace:
		a, c := t.sorted()
		if a == c && a == 0 && t.onBack != nil && t.onBack() {
			return true
		}
		t.beginEdit()
		if a == c && a > 0 {
			a--
		}
		t.replaceRange(a, c, "")
		t.changed()
		return true
	case ui.KeyDelete:
		t.beginEdit()
		a, c := t.sorted()
		if a == c && c < len(t.text) {
			c++
		}
		t.replaceRange(a, c, "")
		t.changed()
		return true
	case ui.KeyEnter:
		// Ctrl+Enter inserts a block after the current one instead of splitting
		// it: the caret stays where it is and nothing is cut.
		if ev.Mods&ui.Cmd != 0 && t.onCmdEnter != nil && t.onCmdEnter() {
			return true
		}
		if t.onEnter != nil && t.onEnter(t.caret) {
			return true
		}
		t.beginEdit()
		t.insert("\n")
		t.changed()
		return true
	case ui.KeyA:
		if ev.Mods&ui.Cmd != 0 {
			t.anchor, t.caret = 0, len(t.text)
			t.changed()
			return true
		}
	}
	return false
}

// formatShortcut names the Ctrl+Shift shortcuts that change a block's kind.
// The visible toolbar sets the same kinds, so the keyboard path and the
// pointer path share setKind.
func formatShortcut(k ui.Key) string {
	switch k {
	case ui.Key1:
		return "h1"
	case ui.Key2:
		return "h2"
	case ui.Key3:
		return "h3"
	case ui.Key4:
		return "h4"
	case ui.Key5:
		return "h5"
	case ui.Key6:
		return "h6"
	case ui.Key7:
		return "bullet"
	case ui.Key8:
		return "number"
	case ui.Key9:
		return "task"
	case ui.Key0:
		return "para"
	case ui.KeyQ:
		return "quote"
	}
	return ""
}

func (t *richText) move(dir int, shift bool) {
	if t.layout == nil {
		return
	}
	pos := t.layout.MoveCaret(ui.TextCaretPosition{Index: t.utf16(t.caret), Affinity: ui.TextDownstream}, dir)
	t.caret = t.runeIndex(pos.Index)
	if !shift {
		t.anchor = t.caret
	}
	t.syncTyping()
	t.changed()
}

func (t *richText) sorted() (int, int) {
	a, c := t.anchor, t.caret
	if a > c {
		return c, a
	}
	return a, c
}

func (t *richText) insert(s string) {
	a, c := t.sorted()
	t.replaceRange(a, c, s)
}

func (t *richText) replaceRange(start, end int, s string) {
	if start > end {
		start, end = end, start
	}
	start = max(0, min(start, len(t.text)))
	end = max(start, min(end, len(t.text)))
	ins := []rune(s)
	at := t.typing
	newText := make([]rune, 0, len(t.text)+len(ins)-(end-start))
	newAttrs := make([]*attr, 0, cap(newText))
	newText = append(newText, t.text[:start]...)
	newAttrs = append(newAttrs, t.attrs[:start]...)
	insAttr := &at
	for range ins {
		newAttrs = append(newAttrs, insAttr)
	}
	newText = append(newText, ins...)
	newText = append(newText, t.text[end:]...)
	newAttrs = append(newAttrs, t.attrs[end:]...)
	t.text, t.attrs = newText, newAttrs
	t.caret = start + len(ins)
	t.anchor = t.caret
	t.ver++
	t.layout = nil
}

func (t *richText) beginEdit() {
	t.undo = append(t.undo, snapshot{append([]rune(nil), t.text...), append([]*attr(nil), t.attrs...), t.anchor, t.caret})
	if len(t.undo) > 200 {
		t.undo = t.undo[1:]
	}
	t.redo = nil
}

func (t *richText) Undo() {
	if len(t.undo) == 0 {
		return
	}
	t.redo = append(t.redo, snapshot{append([]rune(nil), t.text...), append([]*attr(nil), t.attrs...), t.anchor, t.caret})
	s := t.undo[len(t.undo)-1]
	t.undo = t.undo[:len(t.undo)-1]
	t.restore(s)
}

func (t *richText) Redo() {
	if len(t.redo) == 0 {
		return
	}
	t.undo = append(t.undo, snapshot{append([]rune(nil), t.text...), append([]*attr(nil), t.attrs...), t.anchor, t.caret})
	s := t.redo[len(t.redo)-1]
	t.redo = t.redo[:len(t.redo)-1]
	t.restore(s)
}

func (t *richText) restore(s snapshot) {
	t.text, t.attrs = s.text, s.attrs
	t.anchor, t.caret = s.anchor, s.caret
	t.ver++
	t.layout = nil
	t.changed()
}

func (t *richText) changed() {
	if t.onChange != nil && t.notified != t.ver {
		t.notified = t.ver
		t.onChange()
	}
}

func (t *richText) invalidate() {
	t.ver++
	t.layout = nil
}

func (t *richText) copy(cut bool) {
	a, c := t.sorted()
	if a == c {
		return
	}
	mygo.Clipboard.WriteText(string(t.text[a:c]))
	if cut {
		t.beginEdit()
		t.replaceRange(a, c, "")
		t.changed()
	}
}

// utf16 returns the UTF-16 offset of rune index i.
func (t *richText) utf16(i int) int {
	i = max(0, min(i, len(t.text)))
	return utf16Len(t.text[:i])
}

func (t *richText) runeIndex(u int) int {
	if u <= 0 {
		return 0
	}
	n := 0
	for i := 0; i < len(t.text); i++ {
		n += len(utf16.Encode([]rune{t.text[i]}))
		if n >= u {
			return i + 1
		}
	}
	return len(t.text)
}

func utf16Len(rs []rune) int { return len(utf16.Encode(rs)) }

func runeAtUTF16(rs []rune, u int) int {
	if u <= 0 {
		return 0
	}
	n := 0
	for i := range rs {
		n += len(utf16.Encode(rs[i : i+1]))
		if n >= u {
			return i + 1
		}
	}
	return len(rs)
}

// wordRange returns the word around the rune at i: the run of letters, digits
// and underscores it is in (which takes a whole run of CJK in), or the rune
// itself when it is not one. A point just past a word belongs to that word.
func wordRange(text []rune, i int) (start, end int) {
	i = max(0, min(i, len(text)))
	if len(text) == 0 {
		return 0, 0
	}
	if i == len(text) || !wordRune(text[i]) {
		if i > 0 && wordRune(text[i-1]) {
			i--
		} else {
			return i, i
		}
	}
	start, end = i, i+1
	for start > 0 && wordRune(text[start-1]) {
		start--
	}
	for end < len(text) && wordRune(text[end]) {
		end++
	}
	return start, end
}

// wordRune reports whether r is part of a word for double-click selection.
func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// sameAttr reports whether two runs carry the same formatting.
func sameAttr(a, b *attr) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
