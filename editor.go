package mdedit

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Options configure an Editor.
type Options struct {
	Markdown string
	ReadOnly bool
	Host     Host
	Theme    *Theme
	Strings  *Strings
	OnChange func()
	// ThemeJSON and StringsJSON load JSON/JSONC themes and language packs at
	// construction. Invalid data is ignored; load it explicitly to get the
	// error. A non-nil Theme/Strings wins over its JSON.
	ThemeJSON   []byte
	StringsJSON []byte
	// MermaidFont and MermaidBoldFont optionally name TTF/TTC files used to
	// label Mermaid PNG fallbacks. When empty, a system CJK font is used if
	// one is found, with the Go font as the last resort.
	MermaidFont     string
	MermaidBoldFont string
}

// Editor is a reusable WYSIWYG Markdown editor. It owns its blocks, selection,
// history and layouts; View builds mygo elements for the current frame.
type Editor struct {
	opts Options
	// roots is the block tree (quotes, callouts and footnotes own children);
	// blocks is the flat list of editable leaf blocks used by focus,
	// selection, undo and source mapping.
	roots  []*block
	blocks []*block
	focus  *block
	dirty  bool
	scroll ui.ScrollState

	readOnly bool

	cross       *crossSel
	replacing   bool
	sourceMode  bool
	sourceText  string
	sourceRT    *richText
	sourceFocus bool

	images     map[string]*ui.Bitmap
	errors     map[string]error
	theme      *Theme
	strings    Strings
	htmlSheet  *cssSheet
	docUndo    []docSnap
	docRedo    []docSnap
	dragCol    int
	dragX      float32
	dragW      float32
	blockRects map[*block]ui.Rect
	// dragRects is where each block's anchor was drawn, in window coordinates.
	dragRects map[*block]ui.Rect
	dragBlock *block
	dragFrom  int
	// dragging is set while a press in a field goes on, so that a pointer moved
	// over another block selects across them; selDragBlock and selDragOff are
	// where the press started (dragBlock above is the block handle's).
	dragging     bool
	selDragBlock *block
	selDragOff   int
	// imgDrag is the picture whose width is being dragged, and imgHandleRects
	// where each picture's resize handle was drawn, in window coordinates.
	imgDrag        *block
	imgGrabX       float32
	imgDragStart   float32
	imgDragMax     float32
	imgHandleRects map[*block]ui.Rect
	// frameW is the width the blocks were drawn at last frame (see blockWidth).
	frameW float32
	// setW is the width an app gave the editor with SetWidth, in DIPs; 0 means
	// the blocks measure themselves.
	setW float32
	// blockY and blockH are where each top-level block starts and how tall it
	// is, in the content's coordinates: measured for the blocks the frame
	// before drew, guessed for the rest (see layoutSlots). viewH is how tall
	// the editor is, and builtLo/builtHi the span of the last frame's drawn
	// blocks, which hit-testing stays inside.
	blockY   map[*block]float32
	blockH   map[*block]float32
	contentH float32
	viewH    float32
	builtLo  float32
	builtHi  float32

	// focusWanted is a block that keyboard navigation asked for: the next
	// frame focuses its element. pending holds announcements that the next
	// frame's context reads out to assistive technology.
	focusWanted *block
	pending     []string
	// nestDepth is the container depth currently being drawn, used to wrap
	// nested rich text at the narrower width.
	nestDepth int
	// tableFocus is the table cell currently edited; other cells show
	// formatted Markdown.
	tableFocus          *block
	tableFocusRow       int
	tableFocusCol       int
	tableFocusRequested bool
	// tableInputFocused is whether the edited cell's input took the keyboard,
	// which lets Tab and Shift+Tab move between cells instead of the focus
	// ring (it is set while the cell is drawn).
	tableInputFocused bool
	// mermaidSceneState holds the native f1sherb0y scene cache and fonts.
	mermaidSceneState *mermaidSceneState
}

type docSnap struct {
	md    string
	focus int
}

type crossSel struct {
	anchorBlock, anchorOff int
	caretBlock, caretOff   int
}

func New(opts Options) *Editor {
	theme := opts.Theme
	if theme == nil && len(opts.ThemeJSON) > 0 {
		if t, err := LoadThemeJSON(opts.ThemeJSON); err == nil {
			theme = t
		}
	}
	if theme == nil {
		theme = DefaultTheme()
	}
	strs := DefaultStrings()
	if opts.Strings != nil {
		strs = opts.Strings.withDefaults()
	} else if len(opts.StringsJSON) > 0 {
		if s, err := LoadStringsJSON(opts.StringsJSON); err == nil {
			strs = s
		}
	}
	e := &Editor{opts: opts, readOnly: opts.ReadOnly, images: map[string]*ui.Bitmap{}, errors: map[string]error{}, theme: theme, strings: strs, dragCol: -1, blockRects: map[*block]ui.Rect{}, dragRects: map[*block]ui.Rect{}, dragFrom: -1, imgHandleRects: map[*block]ui.Rect{}, blockY: map[*block]float32{}, blockH: map[*block]float32{}}
	e.SetMarkdown(opts.Markdown)
	return e
}

// SetTheme applies a typography theme.
func (e *Editor) SetTheme(t *Theme) {
	if t == nil {
		t = DefaultTheme()
	}
	e.theme = t
	e.applyTheme()
}

// ApplyThemeJSON merges a JSON/JSONC theme into the editor's theme.
func (e *Editor) ApplyThemeJSON(data []byte) error {
	t := *e.theme
	if err := ApplyThemeJSON(&t, data); err != nil {
		return err
	}
	e.SetTheme(&t)
	return nil
}

// ApplyStringsJSON merges a JSON/JSONC language pack into the editor's UI
// strings and accessibility labels.
func (e *Editor) ApplyStringsJSON(data []byte) error {
	s := e.strings
	if err := ApplyStringsJSON(&s, data); err != nil {
		return err
	}
	e.strings = s.withDefaults()
	return nil
}

func (e *Editor) applyTheme() {
	for _, b := range e.blocks {
		if b.rich == nil {
			continue
		}
		f := e.theme.Body
		switch b.kind {
		case headingBlock:
			f.Size = e.theme.heading(b.level)
			f.Weight = 700
			f.LineHeight = 1.3
		case codeBlock, rawBlock, mathBlock:
			f = e.theme.Mono
		}
		b.rich.font = f
		b.rich.mono = e.theme.Mono
		b.rich.invalidate()
	}
}

// SetMarkdown replaces the document.
func (e *Editor) SetMarkdown(md string) {
	e.roots = parseMarkdown(md)
	e.blocks = flattenLeaves(e.roots)
	for _, b := range e.blocks {
		e.wire(b)
	}
	// A new document is drawn from the start: the heights of the old one would
	// place its blocks, and its scroll offset would show the middle of it.
	clear(e.blockRects)
	clear(e.blockY)
	clear(e.blockH)
	e.scroll.X, e.scroll.Y = 0, 0
	e.rebuildHTMLStyles()
	e.applyTheme()
	e.focus = firstEditable(e.blocks)
	e.tableFocus = nil
	e.cross = nil
	e.dirty = false
}

// flattenLeaves returns the editable leaf blocks of a block tree in reading
// order.
func flattenLeaves(roots []*block) []*block {
	var out []*block
	var walk func(*block)
	walk = func(b *block) {
		if containerBlock(b) {
			for _, c := range b.children {
				walk(c)
			}
			return
		}
		out = append(out, b)
		for _, c := range b.children {
			walk(c)
		}
	}
	for _, b := range roots {
		walk(b)
	}
	return out
}

// containerBlock reports whether b owns nested blocks rather than text.
func containerBlock(b *block) bool {
	switch b.kind {
	case quoteBlock, calloutBlock, footnoteBlock:
		return true
	}
	return false
}

// rebuildHTMLStyles merges the <style> elements of every HTML block, so that
// a stylesheet in one block applies to the markup in another, as it would in
// one document. Rule order follows the blocks' order.
func (e *Editor) rebuildHTMLStyles() {
	var merged *cssSheet
	order := 0
	for _, b := range e.blocks {
		if b.kind != htmlBlock || b.html == nil || b.html.sheet == nil {
			continue
		}
		for _, r := range b.html.sheet.rules {
			if merged == nil {
				merged = &cssSheet{}
			}
			r.order = order
			order++
			merged.rules = append(merged.rules, r)
		}
	}
	e.htmlSheet = merged
}

// Markdown returns the document as Markdown.
func (e *Editor) Markdown() string {
	if e.sourceMode && e.sourceRT != nil {
		return e.sourceRT.String()
	}
	return blocksMarkdown(e.roots)
}

// Changed reports unsaved edits since New or SetMarkdown.
func (e *Editor) Changed() bool { return e.dirty }

// ClearChanged marks the current document as saved.
func (e *Editor) ClearChanged() { e.dirty = false }

// PasteMarkdown parses Markdown and inserts the blocks after the focus.
func (e *Editor) PasteMarkdown(md string) {
	e.pushDoc()
	bs := parseMarkdown(md)
	if len(bs) == 0 {
		return
	}
	e.wireRoots(bs)
	if e.focus != nil {
		e.insertAfterLeaf(e.focus, bs)
	} else {
		e.roots = append(e.roots, bs...)
		e.reindex()
	}
	e.rebuildHTMLStyles()
	if f := firstEditable(flattenLeaves(bs)); f != nil {
		e.focus = f
		f.rich.wantFocus = true
	}
	e.cross = nil
	e.dirty = true
	e.announce("已粘贴 " + itoa(len(bs)) + " 个块")
}

// wireRoots wires every leaf in a parsed block tree.
func (e *Editor) wireRoots(bs []*block) {
	for _, b := range flattenLeaves(bs) {
		e.wire(b)
	}
}

// MoveBlock moves the focused block up (-1) or down (+1).
func (e *Editor) MoveBlock(dir int) {
	b := e.focus
	if b == nil {
		return
	}
	p, i, ok := e.parentAndIndex(b)
	if !ok {
		return
	}
	siblings := e.roots
	if p != nil {
		siblings = p.children
	}
	j := i + dir
	if j < 0 || j >= len(siblings) || containerBlock(siblings[j]) {
		return
	}
	e.pushDoc()
	siblings[i], siblings[j] = siblings[j], siblings[i]
	if p == nil {
		e.roots = siblings
	} else {
		p.children = siblings
	}
	e.reindex()
	e.dirty = true
	if b.rich != nil {
		b.rich.wantFocus = true
	}
	if dir < 0 {
		e.announce("块已上移")
	} else {
		e.announce("块已下移")
	}
}

// SourceMode reports whether the source textarea is showing.
func (e *Editor) SourceMode() bool { return e.sourceMode }

// ToggleSource switches between block and source views.
func (e *Editor) ToggleSource() {
	if e.sourceMode {
		e.ApplySource()
		return
	}
	md := e.Markdown()
	e.sourceRT = newRichText(md, attr{}, e.theme.Mono, ui.Color{}, ui.Color{})
	e.sourceRT.plain = true
	e.sourceRT.caret = min(e.SourceOffset(), len(e.sourceRT.text))
	e.sourceRT.anchor = e.sourceRT.caret
	if e.focus != nil && e.focus.rich != nil {
		e.sourceRT.anchor = min(e.sourceOffsetFor(e.focus, e.focus.rich.anchor), len(e.sourceRT.text))
	}
	e.sourceMode = true
	e.sourceText = md
	e.sourceFocus = true
	e.sourceRT.accessLabel = e.strings.SourceTitle
	e.sourceRT.accessDesc = "Ctrl+Enter 应用，Esc 取消"
	e.sourceRT.onApply = func() bool { e.ApplySource(); return true }
	e.sourceRT.onEscape = func() bool {
		e.sourceMode = false
		e.announce("已取消源码视图")
		return true
	}
	e.announce("已切换到源码视图")
}

// ApplySource parses the source editor back into blocks and maps the caret.
func (e *Editor) ApplySource() {
	if e.sourceRT == nil {
		e.sourceMode = false
		return
	}
	md := e.sourceText
	if e.sourceRT != nil && e.sourceRT.String() != md {
		// Programmatic callers (and the tests) may write sourceRT directly.
		md = e.sourceRT.String()
	}
	aOff, cOff := 0, len([]rune(md))
	if e.sourceRT != nil {
		aOff, cOff = e.sourceRT.anchor, e.sourceRT.caret
	}
	if aOff > cOff {
		aOff, cOff = cOff, aOff
	}
	e.sourceMode = false
	e.sourceText = ""
	e.sourceRT = nil
	e.SetMarkdown(md)
	ab, al, aok := e.BlockAtSource(aOff)
	cb, cl, cok := e.BlockAtSource(cOff)
	if cok && cb.rich != nil {
		e.focus = cb
		cb.rich.caret = min(cl, len(cb.rich.text))
		cb.rich.anchor = cb.rich.caret
	}
	if aok && cok && ab != cb && ab.rich != nil && cb.rich != nil {
		e.cross = &crossSel{
			anchorBlock: e.indexOf(ab), anchorOff: min(al, len(ab.rich.text)),
			caretBlock: e.indexOf(cb), caretOff: cb.rich.caret,
		}
	} else if aok && cok && ab == cb && cb.rich != nil {
		cb.rich.anchor = min(al, len(cb.rich.text))
	}
	e.dirty = true
	e.announce("源码已应用到块视图")
	if e.opts.OnChange != nil {
		e.opts.OnChange()
	}
}

func (e *Editor) sourceView(c *ui.Context) ui.Element {
	t := c.Theme()
	if e.sourceRT == nil {
		e.sourceRT = newRichText(e.sourceText, attr{}, e.theme.Mono, t.Text, t.Selection)
		e.sourceRT.plain = true
		e.sourceRT.accessLabel = e.strings.SourceTitle
		e.sourceRT.accessDesc = "Ctrl+Enter 应用，Esc 取消"
	}
	e.sourceRT.color = t.Text
	e.sourceRT.selCol = t.Selection
	return ui.Column(c).Fill().Padding(12).Gap(8).Role(ui.RoleRegion).
		Label(e.strings.SourceTitle).Description("Ctrl+Enter 应用，Esc 取消").Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, e.strings.SourceTitle).TextColor(t.TextMuted).AccessHidden(true)
			if ui.Button(c, e.strings.ApplySource).Clicked() {
				e.ApplySource()
			}
			if ui.Button(c, e.strings.CancelSource).Clicked() {
				e.sourceMode = false
				e.sourceText = ""
				e.sourceRT = nil
				e.announce("已取消源码视图")
			}
		})
		// The source view uses mygo's native TextArea: IME, selection,
		// undo and the system context menu come from the widget.
		ta := ui.TextArea(c, &e.sourceText).Grow(1).Label(e.strings.SourceTitle).
			OnChange(func() {
				e.syncSource(e.sourceText)
			})
		if e.sourceFocus {
			ta = ta.Focus()
			e.sourceFocus = false
		}
	})
}

func (e *Editor) syncSource(s string) {
	if e.sourceRT == nil {
		e.sourceRT = newRichText(s, attr{}, e.theme.Mono, ui.Color{}, ui.Color{})
		e.sourceRT.plain = true
		return
	}
	e.sourceRT.text = []rune(s)
	e.sourceRT.attrs = fillAttrs(len(e.sourceRT.text))
	e.sourceRT.caret = len(e.sourceRT.text)
	e.sourceRT.anchor = e.sourceRT.caret
	e.sourceRT.ver++
	e.sourceRT.layout = nil
}

func (e *Editor) Focus() {
	if e.focus == nil {
		e.focus = firstEditable(e.blocks)
	}
}

// SelectAll selects every editable block.
func (e *Editor) SelectAll() { e.selectAll() }

func (e *Editor) Undo() {
	if len(e.docUndo) > 0 {
		e.docRedo = append(e.docRedo, e.snap())
		s := e.docUndo[len(e.docUndo)-1]
		e.docUndo = e.docUndo[:len(e.docUndo)-1]
		e.restoreDoc(s)
		e.announce("已撤销")
		return
	}
	if e.focus != nil && e.focus.rich != nil && len(e.focus.rich.undo) > 0 {
		e.focus.rich.Undo()
		e.announce("已撤销")
	}
}

func (e *Editor) Redo() {
	if len(e.docRedo) > 0 {
		e.docUndo = append(e.docUndo, e.snap())
		s := e.docRedo[len(e.docRedo)-1]
		e.docRedo = e.docRedo[:len(e.docRedo)-1]
		e.restoreDoc(s)
		e.announce("已重做")
		return
	}
	if e.focus != nil && e.focus.rich != nil && len(e.focus.rich.redo) > 0 {
		e.focus.rich.Redo()
		e.announce("已重做")
	}
}

func (e *Editor) snap() docSnap {
	return docSnap{md: e.Markdown(), focus: e.indexOf(e.focus)}
}

func (e *Editor) pushDoc() {
	e.docUndo = append(e.docUndo, e.snap())
	if len(e.docUndo) > 100 {
		e.docUndo = e.docUndo[1:]
	}
	e.docRedo = nil
}

func (e *Editor) restoreDoc(s docSnap) {
	// Undo rebuilds the document where the reader was, not at its start: the
	// scroll offset is kept, and the blocks around it are drawn again.
	scrollY := e.scroll.Y
	e.SetMarkdown(s.md)
	e.scroll.Y = scrollY
	if s.focus >= 0 && s.focus < len(e.blocks) {
		e.focus = e.blocks[s.focus]
		if e.focus.rich != nil {
			e.focus.rich.wantFocus = true
		}
	}
	e.dirty = true
}

// Toolbar builds the formatting toolbar. Put it above View in the app's layout.
func (e *Editor) Toolbar(c *ui.Context) ui.Element {
	e.flushAnnouncements(c)
	t := c.Theme()
	row := ui.Row(c).Height(40).Padding(4, 12).Gap(4).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		Role(ui.RoleToolbar).Label(e.strings.Toolbar)
	row.Children(func() {
		e.fmtButton(c, e.strings.Bold, func(r *richText) { r.ToggleBold() })
		e.fmtButton(c, e.strings.Italic, func(r *richText) { r.ToggleItalic() })
		e.fmtButton(c, e.strings.Strike, func(r *richText) { r.ToggleStrike() })
		e.fmtButton(c, e.strings.Code, func(r *richText) { r.ToggleCode() })
		ui.Text(c, "  ").TextColor(t.Border)
		e.fmtButton(c, e.strings.H1, func(r *richText) { e.setKind(headingBlock, 1) })
		e.fmtButton(c, e.strings.H2, func(r *richText) { e.setKind(headingBlock, 2) })
		e.fmtButton(c, e.strings.Paragraph, func(r *richText) { e.setKind(paraBlock, 0) })
		ui.Text(c, "  ").TextColor(t.Border)
		e.fmtButton(c, e.strings.BulletList, func(r *richText) { e.setKind(bulletBlock, 0) })
		e.fmtButton(c, e.strings.NumberList, func(r *richText) { e.setKind(numberBlock, 0) })
		e.fmtButton(c, e.strings.TaskList, func(r *richText) { e.setKind(taskBlock, 0) })
		e.fmtButton(c, e.strings.Quote, func(r *richText) { e.setKind(quoteBlock, 0) })
		ui.Text(c, "  ").TextColor(t.Border)
		undo := ui.Button(c, e.strings.Undo).Padding(3, 8).KeepFocus().Description("Ctrl+Z")
		if e.focus == nil {
			undo = undo.Disabled(true)
		}
		if undo.Clicked() {
			e.Undo()
		}
		redo := ui.Button(c, e.strings.Redo).Padding(3, 8).KeepFocus().Description("Ctrl+Shift+Z")
		if e.focus == nil {
			redo = redo.Disabled(true)
		}
		if redo.Clicked() {
			e.Redo()
		}
		ui.Text(c, "  ").TextColor(t.Border)
		for _, x := range []struct {
			label string
			kind  blockKind
		}{{e.strings.AddText, paraBlock}, {e.strings.AddCode, codeBlock}, {e.strings.AddTable, tableBlock}} {
			btn := ui.Button(c, x.label).Padding(3, 8).KeepFocus()
			if x.kind == paraBlock {
				btn = btn.Description("在当前块后插入段落 (Ctrl+Enter)").
					KeyShortcuts(ui.Cmd, ui.KeyEnter)
			}
			if btn.Clicked() {
				e.addBlock(x.kind)
			}
		}
		ui.Text(c, "  ").TextColor(t.Border)
		if ui.Button(c, e.strings.Source).Padding(3, 8).KeepFocus().Clicked() {
			e.ToggleSource()
		}
		if ui.Button(c, "↑").Padding(3, 8).KeepFocus().Label("上移当前块").
			Description("Ctrl+Shift+上").Clicked() {
			e.MoveBlock(-1)
		}
		if ui.Button(c, "↓").Padding(3, 8).KeepFocus().Label("下移当前块").
			Description("Ctrl+Shift+下").Clicked() {
			e.MoveBlock(1)
		}
	})
	return row
}

// formatName is the accessible name of a format button.
func (e *Editor) formatName(label string) string {
	switch label {
	case e.strings.Bold:
		return e.strings.BoldName
	case e.strings.Italic:
		return e.strings.ItalicName
	case e.strings.Strike:
		return e.strings.StrikeName
	case e.strings.Code:
		return e.strings.CodeName
	case e.strings.H1:
		return e.strings.Heading + " 1"
	case e.strings.H2:
		return e.strings.Heading + " 2"
	}
	return label
}

func (e *Editor) fmtButton(c *ui.Context, label string, fn func(*richText)) {
	name := e.formatName(label)
	b := ui.Button(c, label).Padding(3, 8).KeepFocus().Label(name)
	switch label {
	case e.strings.Bold:
		b = b.Description("粗体 (Ctrl+B)").KeyShortcuts(ui.Cmd, ui.KeyB)
	case e.strings.Italic:
		b = b.Description("斜体 (Ctrl+I)").KeyShortcuts(ui.Cmd, ui.KeyI)
	case e.strings.H1:
		b = b.Description("标题 1 (Ctrl+Shift+1)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key1)
	case e.strings.H2:
		b = b.Description("标题 2 (Ctrl+Shift+2)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key2)
	case e.strings.Paragraph:
		b = b.Description("正文 (Ctrl+Shift+0)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key0)
	case e.strings.BulletList:
		b = b.Description("无序列表 (Ctrl+Shift+7)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key7)
	case e.strings.NumberList:
		b = b.Description("有序列表 (Ctrl+Shift+8)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key8)
	case e.strings.TaskList:
		b = b.Description("任务列表 (Ctrl+Shift+9)").KeyShortcuts(ui.Cmd|ui.Shift, ui.Key9)
	case e.strings.Quote:
		b = b.Description("引用 (Ctrl+Shift+Q)").KeyShortcuts(ui.Cmd|ui.Shift, ui.KeyQ)
	}
	if e.focus == nil || e.focus.rich == nil || e.readOnly {
		b = b.Disabled(true)
	}
	if b.Clicked() {
		if e.cross != nil {
			e.formatCross(fn)
		} else {
			fn(e.focus.rich)
		}
		e.dirty = true
		e.announce("已应用" + name)
	}
}

func (e *Editor) formatCross(fn func(*richText)) {
	aB, aO, cB, cO, ok := e.crossRange()
	if !ok {
		return
	}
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
		lo = max(0, min(lo, len(b.rich.text)))
		hi = max(0, min(hi, len(b.rich.text)))
		b.rich.anchor, b.rich.caret = lo, hi
		fn(b.rich)
	}
	e.cross = nil
	e.dirty = true
}

func (e *Editor) setKind(k blockKind, level int) {
	b := e.focus
	if b == nil {
		return
	}
	e.pushDoc()
	if k == quoteBlock {
		// A quote is a container: its text moves into the paragraph inside it,
		// which then takes the input (the kind's own rich text is not drawn).
		e.wrapQuote(b)
		return
	}
	b.kind = k
	b.level = level
	if b.rich != nil {
		switch {
		case k == headingBlock:
			b.rich.font = headingFont(level)
			b.rich.plain = false
		case k == codeBlock, k == rawBlock, k == mathBlock:
			// Code and raw text stay as typed: no escaping and no inline
			// folding, drawn in the mono font.
			b.rich.font = e.theme.Mono
			b.rich.plain = true
		default:
			b.rich.font = bodyFont
			b.rich.plain = false
		}
		b.rich.mono = e.theme.Mono
		b.rich.invalidate()
	}
	if k == taskBlock {
		b.checked = false
	}
	if b.rich != nil {
		// Changing the kind rebuilds the block's element tree, which can
		// lose the keyboard focus; ask the next frame to put it back.
		b.rich.wantFocus = true
	}
	e.dirty = true
}

// View builds the block list.
func (e *Editor) View(c *ui.Context) ui.Element {
	e.flushAnnouncements(c)
	if e.sourceMode {
		return e.sourceView(c)
	}
	// Alt+↑/↓ also works from blocks without a text field (images, rules,
	// rendered math and diagrams); a focused text field handles the key
	// itself and passes it to navBlock.
	if c.Shortcut(ui.Alt, ui.KeyUp) {
		e.navBlock(-1)
	}
	if c.Shortcut(ui.Alt, ui.KeyDown) {
		e.navBlock(1)
	}
	// Tab indents a list item and Shift+Tab takes it out; claiming the key
	// here keeps the focus ring from taking it first. From any other block
	// Tab still moves between controls.
	if b := e.focus; b != nil && b.rich != nil && b.rich.focused && isListKind(b.kind) {
		if c.Shortcut(0, ui.KeyTab) {
			e.tabItem(b, false)
		} else if c.Shortcut(ui.Shift, ui.KeyTab) {
			e.tabItem(b, true)
		}
	}
	// The same for a table's cell: Tab moves to the next cell and Shift+Tab to
	// the one before it, rather than out of the table to another control.
	if e.tableFocus != nil && e.tableInputFocused {
		if c.Shortcut(0, ui.KeyTab) {
			e.moveTableCell(e.tableFocus, 1)
		} else if c.Shortcut(ui.Shift, ui.KeyTab) {
			e.moveTableCell(e.tableFocus, -1)
		}
	}
	// Undo/redo from a static block, whose element has no text field to
	// handle the keys. A focused text field consumes them first.
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Cmd, ui.KeyY) {
		e.Redo()
	} else if c.Shortcut(ui.Cmd, ui.KeyZ) {
		e.Undo()
	}
	e.applyCross()
	e.layoutSlots(c)
	// The blocks' width from the last frame, which the frame's own window
	// width is not when the editor sits in a split: everything laid out by
	// width (text, tables, pictures, diagrams) uses it.
	e.frameW = 0
	for _, r := range e.blockRects {
		if r.W > e.frameW {
			e.frameW = r.W
		}
	}
	return ui.Scroll(c).TrackScroll(&e.scroll).Grow(1).Role(ui.RoleMain).
		Description("Markdown 文档。Alt+上/下 在块间移动，Ctrl+Shift+1–6 设置标题级别，Tab 在列表内缩进（Shift+Tab 反缩进），其他位置在控件间移动。").
		Children(func() {
			ui.Column(c).Gap(6).Padding(24).Children(func() {
				e.buildBlocks(c)
			})
		})
}

// layoutSlots records where each top-level block starts and how tall it is, in
// the content's coordinates: the height the block was drawn at last frame, or a
// guess for one that has never been drawn. What the view skips becomes a spacer
// of that height, so only the blocks around the viewport are ever shaped.
func (e *Editor) layoutSlots(c *ui.Context) {
	clear(e.blockY)
	clear(e.blockH)
	width := e.blockWidth(c)
	_, windowH := c.Size()
	e.viewH = max(200, windowH)
	y := float32(24) // the column's top padding
	for _, b := range e.roots {
		if b.hidden {
			continue
		}
		h := e.estimateHeight(b, width)
		e.blockY[b] = y
		e.blockH[b] = h
		y += h + 6 // the column's gap
	}
	e.contentH = y + 24
}

// buildBlocks draws the blocks around the viewport, and a spacer for each of
// the rest. The blocks the editor works with — the focus, the edited table cell,
// the ends of a cross-block selection and the block being dragged — are always
// drawn, wherever they are.
func (e *Editor) buildBlocks(c *ui.Context) {
	top := e.scroll.Y
	e.builtLo, e.builtHi = top-e.viewH, top+2*e.viewH
	// Blocks far from the viewport keep no shaped text: a document browsed end
	// to end stays as small as one just opened, at the cost of shaping a block
	// again when it comes back. The window is wider than the drawn one, so
	// small scrolls do not reshape what just left.
	keepLo, keepHi := top-3*e.viewH, top+4*e.viewH
	for _, b := range e.blocks {
		if b.rich == nil || b.rich.layout == nil {
			continue
		}
		y, ok := e.blockY[b]
		if !ok {
			continue // nested: its container draws it whole
		}
		if h := e.blockH[b]; y+h < keepLo || y > keepHi {
			b.rich.layout = nil
		}
	}
	attention := e.attentionRoots()
	// The blocks left out become one spacer before the drawn ones and one
	// after, not a box each: a document of thousands of blocks then costs the
	// same element tree as a page of them.
	var spacer float32
	flush := func() {
		if spacer > 0 {
			ui.Box(c).Height(spacer).FillWidth()
			spacer = 0
		}
	}
	for _, b := range e.roots {
		if b.hidden {
			continue
		}
		y, h := e.blockY[b], e.blockH[b]
		if attention[b] || (y+h >= e.builtLo && y <= e.builtHi) {
			flush()
			e.blockView(c, b)
			continue
		}
		if spacer == 0 {
			spacer = h
		} else {
			spacer += 6 + h // the gap between the blocks the spacer stands for
		}
	}
	flush()
}

// attentionRoots returns the top-level blocks that have to be drawn whatever
// the viewport says, because the editor is working with them.
func (e *Editor) attentionRoots() map[*block]bool {
	out := make(map[*block]bool, 4)
	add := func(b *block) {
		if b == nil {
			return
		}
		if r := e.rootOf(b); r != nil {
			out[r] = true
		}
	}
	add(e.focus)
	add(e.focusWanted)
	add(e.tableFocus)
	add(e.imgDrag)
	add(e.dragBlock)
	if e.cross != nil {
		add(e.blockAt(e.cross.anchorBlock))
		add(e.blockAt(e.cross.caretBlock))
	}
	return out
}

// rootOf returns the top-level block that holds b, or nil.
func (e *Editor) rootOf(b *block) *block {
	for _, r := range e.roots {
		if blockContains(r, b) {
			return r
		}
	}
	return nil
}

// rootIndexOf returns b's place among the top-level blocks, or -1.
func (e *Editor) rootIndexOf(b *block) int {
	for i, r := range e.roots {
		if r == b {
			return i
		}
	}
	return -1
}

func blockContains(root, b *block) bool {
	if root == b {
		return true
	}
	for _, c := range root.children {
		if blockContains(c, b) {
			return true
		}
	}
	return false
}

// blockAt returns the leaf block at a place in reading order, or nil.
func (e *Editor) blockAt(i int) *block {
	if i < 0 || i >= len(e.blocks) {
		return nil
	}
	return e.blocks[i]
}

// estimateHeight guesses how tall a block is: what it was drawn at last frame,
// or, for one that has not been drawn, from the text it holds — one line per
// width of runes at the block's font, plus the box's own padding. A guess only
// places blocks the view skipped, so being off shifts the scroll bar a little,
// not the text: the blocks near the viewport are drawn and measured.
func (e *Editor) estimateHeight(b *block, width float32) float32 {
	if r, ok := e.blockRects[b]; ok && r.H > 0 {
		return r.H
	}
	if containerBlock(b) {
		h := float32(12)
		for _, child := range b.children {
			h += e.estimateHeight(child, max(80, width-24)) + 4
		}
		return h
	}
	if b.rich != nil && b.estVer == b.rich.ver && b.estW == width {
		return b.estH // the same text at the same width: what it was last time
	}
	font := e.theme.Body
	switch b.kind {
	case headingBlock:
		font.Size = e.theme.heading(b.level)
		font.Weight = 700
		font.LineHeight = 1.3
	case codeBlock, rawBlock, mathBlock:
		font = e.theme.Mono
	}
	lh := font.Size * font.LineHeight
	switch b.kind {
	case imageBlock:
		return 240
	case mathBlock:
		return 160
	case hrBlock:
		return 25
	case htmlBlock:
		return 120
	case tableBlock:
		if b.table != nil {
			return float32(len(b.table.rows)+1) * 40
		}
		return 80
	}
	text := ""
	if b.rich != nil {
		text = b.rich.String()
	}
	if b.kind == codeBlock && strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") && !b.mediaEdit {
		return 260
	}
	w := float32(0)
	for _, r := range text {
		if r == '\n' {
			w += width
			continue
		}
		if r < 0x2E80 {
			w += font.Size * 0.55
		} else {
			w += font.Size
		}
	}
	lines := float32(1)
	if width > 40 {
		lines = max(1, float32(math.Ceil(float64(w/width))))
	}
	h := lines*lh + 8
	if b.rich != nil {
		b.estH, b.estW, b.estVer = h, width, b.rich.ver
	}
	return h
}

// revealBlock scrolls a block into view, for keyboard navigation that lands on
// one the view had left out.
func (e *Editor) revealBlock(b *block) {
	y, ok := e.blockY[b]
	if !ok || e.viewH <= 0 {
		return
	}
	h := e.blockH[b]
	if y < e.scroll.Y || y+h > e.scroll.Y+e.viewH {
		e.scroll.Y = max(0, y-40)
	}
}

// SetWidth tells the editor how wide its area is, in DIPs, for an app that
// knows it — one that puts the editor in a split beside a sidebar, say. The
// blocks lay out inside the editor's padding, so a frame is right the first
// time instead of after the width the frame before drew at. Zero (the default)
// goes back to measuring the blocks.
func (e *Editor) SetWidth(w float32) {
	if w < 0 {
		w = 0
	}
	e.setW = w
}

// blockWidth returns the width a block has to lay out in: the editor's own
// width less its padding, from SetWidth, else from what the block boxes were
// drawn at last frame, else from the window.
func (e *Editor) blockWidth(c *ui.Context) float32 {
	if e.setW > 0 {
		return max(120, e.setW-48)
	}
	if e.frameW > 0 {
		return e.frameW
	}
	w, _ := c.Size()
	return max(120, w-48)
}

// blockView draws one block at the top level.
func (e *Editor) blockView(c *ui.Context, b *block) {
	e.nestDepth = 0
	e.blockViewAt(c, b, false)
}

// blockViewAt draws one block; nested blocks live inside a container and do
// not get a drag handle.
func (e *Editor) blockViewAt(c *ui.Context, b *block, nested bool) {
	if b.hidden {
		return
	}
	if containerBlock(b) {
		// A container draws its children itself; recording its box gives the
		// slot map a height for it.
		ui.Box(c).FillWidth().Draw(func(p *ui.Painter, r ui.Rect) {
			e.blockRects[b] = r
		}).Children(func() { e.blockBody(c, b) })
		return
	}
	box := ui.Box(c).FillWidth().
		Draw(func(p *ui.Painter, r ui.Rect) {
			e.blockRects[b] = r
		}).
		ContextMenu(func(m *ui.Menu) {
			e.blockMenu(m, b)
			if b.rich != nil {
				m.Separator()
				m.EditItems()
			}
		})
	if b.rich == nil {
		// Blocks without an editable surface (images, rules, rendered
		// diagrams) are still reachable by keyboard and named for
		// assistive technology.
		desc := e.blockPosition(b)
		if d := e.blockDescription(b); d != "" {
			desc += "；" + d
		}
		box = box.Focusable().Role(ui.RoleGroup).Label(e.blockLabel(b)).
			Description(desc).FocusRing(true)
		if box.Focused() {
			e.focus = b
			if e.tableFocus != b {
				e.tableFocus = nil
			}
		}
		if e.focusWanted == b {
			box = box.Focus()
			e.focusWanted = nil
		}
	}
	box.Children(func() {
		if !nested && !e.readOnly {
			// The block anchor: a grip in the left margin that drags the block.
			// It was lost when the block layout was reworked; every top-level
			// block gets one, as before.
			e.dragHandle(c, b)
		}
		e.blockBody(c, b)
	})
}

func (e *Editor) blockBody(c *ui.Context, b *block) {
	t := c.Theme()
	e.paint(b, c)
	switch b.kind {
	case paraBlock, headingBlock:
		if b.kind == headingBlock && b.level <= 2 {
			ui.Column(c).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
				Padding(0, 0, 4, 0).Margin(0, 0, 4, 0).Children(func() {
				e.richView(c, b)
			})
		} else {
			e.richView(c, b)
		}
	case bulletBlock, numberBlock, taskBlock:
		ui.Row(c).Margin(0, float32(b.indent)*24).Gap(4).Children(func() {
			if b.kind == taskBlock {
				mark := "☐"
				if b.checked {
					mark = "☑"
				}
				taskLabel := "任务未完成"
				if b.checked {
					taskLabel = "任务已完成"
				}
				if ui.Button(c, mark).Width(28).KeepFocus().AlignSelf(ui.Start).Label(taskLabel).Clicked() {
					b.checked = !b.checked
					e.dirty = true
					if b.checked {
						e.announce("任务已完成")
					} else {
						e.announce("任务未完成")
					}
				}
			} else {
				mark := "•"
				if b.kind == numberBlock {
					mark = itoa(b.number) + "."
				}
				ui.Box(c).Width(28).Height(24).AlignSelf(ui.Start).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Text(r.X, r.Y+3, mark, 15, t.TextMuted)
				})
			}
			ui.Column(c).Grow(1).Children(func() {
				e.richView(c, b)
				if len(b.children) > 0 {
					ui.Column(c).Padding(0, 20).Children(func() {
						e.nestedBlocks(c, b.children)
					})
				}
			})
		})
	case quoteBlock:
		ui.Row(c).ContextMenu(func(m *ui.Menu) { e.blockMenu(m, b) }).Children(func() {
			ui.Box(c).Width(3).FillHeight().Background(t.Border)
			ui.Column(c).Grow(1).Padding(0, 12).Gap(6).Children(func() {
				e.nestedBlocks(c, b.children)
			})
		})
	case codeBlock, rawBlock:
		label := "代码块"
		if b.kind == rawBlock {
			label = "原始 Markdown"
		}
		if strings.TrimSpace(b.lang) != "" {
			label += " · " + strings.TrimSpace(b.lang)
		}
		if b.kind == codeBlock && strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") && !b.mediaEdit {
			src := b.rich.String()
			desc := e.blockPosition(b)
			if d := mermaidDescription(src); d != "" {
				desc += "；" + d
			}
			if bmp := e.mermaidBitmap(src); bmp != nil {
				ui.Column(c).Gap(4).Children(func() {
					img := ui.Image(c, bmp).Fit(ui.Contain).MaxWidth(680).MaxHeight(480).
						Role(ui.RoleImage).Label(e.strings.Mermaid).Description(desc).
						Focusable().FocusRing(true)
					if img.Focused() {
						e.focus = b
					}
					if e.focusWanted == b {
						img.Focus()
						e.focusWanted = nil
					}
					if ui.Button(c, e.strings.EditSource).Width(92).Clicked() {
						b.mediaEdit = true
						e.focus = b
						b.rich.wantFocus = true
						e.announce("已显示图表源码")
					}
				})
				return
			}
			if !mermaidRenderable(src) || mermaidSceneFirst(src) {
				if sc, ok := e.mermaidScene(src, t.Dark); ok {
					w, h, scale := mermaidSceneLayout(sc)
					if w > 0 && h > 0 {
						ui.Column(c).Gap(4).Children(func() {
							box := ui.Box(c).Width(w).Height(h).
								Role(ui.RoleImage).Label(e.strings.Mermaid).
								Description(desc).Focusable().FocusRing(true).
								Draw(func(p *ui.Painter, r ui.Rect) {
									paintMermaidScene(p, sc, r, scale)
								})
							if box.Focused() {
								e.focus = b
							}
							if e.focusWanted == b {
								box.Focus()
								e.focusWanted = nil
							}
							if ui.Button(c, e.strings.EditSource).Width(92).Clicked() {
								b.mediaEdit = true
								e.focus = b
								b.rich.wantFocus = true
								e.announce("已显示图表源码")
							}
						})
						return
					}
				}
			}
			if mermaidRenderable(src) {
				_, mh := mermaidIntrinsicSize(src, min(680, e.blockWidth(c)-40))
				if mh > 0 {
					ui.Column(c).Gap(2).Children(func() {
						box := ui.Box(c).FillWidth().Height(mh).
							Role(ui.RoleImage).Label(e.strings.Mermaid).
							Description(desc).Focusable().FocusRing(true).
							Draw(func(p *ui.Painter, r ui.Rect) {
								paintMermaid(p, src, r, t.Text, t.TextMuted, t.Surface, 14)
							})
						if box.Focused() {
							e.focus = b
						}
						if e.focusWanted == b {
							box.Focus()
							e.focusWanted = nil
						}
						if ui.Button(c, e.strings.EditSource).Width(92).Clicked() {
							b.mediaEdit = true
							e.focus = b
							b.rich.wantFocus = true
							e.announce("已显示图表源码")
						}
					})
					return
				}
			}
		}
		ui.Column(c).BorderWidth(0, 0, 0, 2).BorderColor(t.Border).
			Padding(6, 10).Children(func() {
			if b.kind == codeBlock {
				ui.Row(c).Gap(6).Height(26).Children(func() {
					ui.Text(c, e.strings.CodeBlock).TextColor(t.TextMuted)
					ui.TextInput(c, &b.lang).Label(e.strings.Language).Width(110).OnChange(func() {
						highlightCode(b.rich, strings.ToLower(strings.TrimSpace(b.lang)))
						e.dirty = true
					})
					if strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") && mermaidDrawable(b.rich.String()) {
						if ui.Button(c, e.strings.Render).Label(e.strings.Render + e.strings.Mermaid).Clicked() {
							b.mediaEdit = false
							e.announce("已渲染图表")
						}
					}
				})
			} else {
				ui.Text(c, label).TextColor(t.TextMuted)
			}
			e.richView(c, b)
		})
	case imageBlock:
		alt := b.alt
		if alt == "" {
			alt = e.strings.Image
		}
		if bmp := e.imageBitmap(c, b.ref); bmp != nil {
			maxW := float32(min(680, max(160, int(e.blockWidth(c))-40)))
			w := b.imgW
			if w <= 0 || w > maxW {
				w = maxW
			}
			ui.Column(c).Gap(6).Role(ui.RoleImage).Label(alt).Description(b.ref).Children(func() {
				ui.Box(c).Width(w).Children(func() {
					ui.Image(c, bmp).Width(w).Fit(ui.Contain).MaxHeight(520)
					e.imageResizeHandle(c, b, w, maxW)
				})
				if b.alt != "" {
					ui.Text(c, b.alt).AccessHidden(true).TextColor(t.TextMuted)
				}
			})
			return
		}
		ui.Text(c, "["+alt+"]").Font("monospace").TextColor(t.TextMuted).
			Role(ui.RoleImage).Label(alt).Description(b.ref)
	case mathBlock:
		// A host that implements MathHost wins; otherwise the pure-Go
		// fallback lays the formula out and paints it.
		mdesc := e.blockPosition(b)
		if fb := mathFallbackText(b.tex); fb != "" {
			mdesc += "；" + fb
		}
		if bmp := e.mathBitmap(c, b.tex); bmp != nil && !b.mediaEdit {
			ui.Column(c).Gap(4).Children(func() {
				img := ui.Image(c, bmp).Fit(ui.Contain).MaxWidth(680).MaxHeight(420).
					Role(ui.RoleImage).Label(e.strings.Formula).Description(mdesc).
					Focusable().FocusRing(true)
				if img.Focused() {
					e.focus = b
				}
				if e.focusWanted == b {
					img.Focus()
					e.focusWanted = nil
				}
				if ui.Button(c, e.strings.EditSource).Width(92).Clicked() {
					b.mediaEdit = true
					e.focus = b
					b.rich.wantFocus = true
					e.announce("已显示公式源码")
				}
			})
			return
		}
		if !b.mediaEdit && strings.TrimSpace(b.tex) != "" {
			_, mh := mathIntrinsicSize(b.tex, 20)
			if mh > 0 {
				ui.Column(c).Gap(2).Children(func() {
					box := ui.Box(c).FillWidth().Height(max(28, mh+8)).
						Role(ui.RoleImage).Label(e.strings.Formula).
						Description(mdesc).Focusable().FocusRing(true).
						Draw(func(p *ui.Painter, r ui.Rect) {
							paintMath(p, b.tex, ui.Rect{X: r.X, Y: r.Y + 4, W: r.W, H: r.H - 8}, t.Text, 20)
						})
					if box.Focused() {
						e.focus = b
					}
					if e.focusWanted == b {
						box.Focus()
						e.focusWanted = nil
					}
					if ui.Button(c, e.strings.EditSource).Width(92).Clicked() {
						b.mediaEdit = true
						e.focus = b
						b.rich.wantFocus = true
						e.announce("已显示公式源码")
					}
				})
				return
			}
		}
		ui.Column(c).BorderWidth(0, 0, 0, 2).BorderColor(t.Border).
			Padding(6, 10).Children(func() {
			ui.Row(c).Gap(8).Height(26).Children(func() {
				ui.Text(c, e.strings.Formula).TextColor(t.TextMuted)
				if ui.Button(c, e.strings.Render).Label(e.strings.Render + e.strings.Formula).Clicked() {
					b.mediaEdit = false
					e.announce("已渲染公式")
				}
			})
			e.richView(c, b)
		})
	case tableBlock:
		e.tableView(c, b)
	case calloutBlock:
		e.calloutView(c, b)
	case footnoteBlock:
		ui.Column(c).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
			Padding(6, 0).Gap(4).Role(ui.RoleGroup).Label(e.blockLabel(b)).
			ContextMenu(func(m *ui.Menu) { e.blockMenu(m, b) }).Children(func() {
			ui.Text(c, "[^"+b.id+"]").TextColor(t.TextMuted)
			e.nestedBlocks(c, b.children)
		})
	case hrBlock:
		ui.Box(c).Height(1).FillWidth().Margin(12, 0).Background(t.Border).
			Role(ui.RoleSeparator).Label(e.strings.Separator)
	case htmlBlock:
		e.htmlView(c, b)
	}
}

// imageResizeHandle is the grip at a picture's bottom-right corner: dragging
// it sets how wide the picture is drawn. Markdown keeps no width for an image,
// so the width lives in the block, as a table's column widths do.
func (e *Editor) imageResizeHandle(c *ui.Context, b *block, w, maxW float32) {
	t := c.Theme()
	ui.Box(c).Absolute().Right(0).Bottom(0).Width(16).Height(16).
		Cursor(ui.CursorResizeNWSE).Role(ui.RoleButton).Label(e.strings.ImageWidth).
		Draw(func(p *ui.Painter, r ui.Rect) {
			e.imgHandleRects[b] = r
			p.Fill(ui.Rect{X: r.X + r.W - 7, Y: r.Y + r.H - 7, W: 7, H: 7}, t.Border, 0)
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				h := e.imgHandleRects[b]
				e.imgDrag, e.imgDragStart, e.imgDragMax = b, w, maxW
				e.imgGrabX = h.X + ev.X
				return true
			case ui.InputPointerMove:
				if e.imgDrag != b {
					return false
				}
				// The handle's rect is where it was drawn last frame, so the
				// pointer's position in the window keeps the width following
				// it, however the picture grows.
				h := e.imgHandleRects[b]
				dx := (h.X + ev.X) - e.imgGrabX
				b.imgW = min(e.imgDragMax, max(80, e.imgDragStart+dx))
				return true
			case ui.InputPointerUp:
				e.imgDrag = nil
				return true
			}
			return false
		})
}

func (e *Editor) calloutView(c *ui.Context, b *block) {
	t := c.Theme()
	color := ui.RGBA(59, 130, 246, 1)
	label := "注意"
	switch b.callout {
	case "TIP":
		color, label = ui.RGBA(16, 185, 129, 1), "提示"
	case "WARNING":
		color, label = ui.RGBA(245, 158, 11, 1), "警告"
	case "CAUTION":
		color, label = ui.RGBA(239, 68, 68, 1), "危险"
	case "IMPORTANT":
		color, label = ui.RGBA(168, 85, 247, 1), "重要"
	}
	if b.title != "" {
		label = b.title
	}
	ui.Column(c).BorderWidth(0, 0, 0, 3).BorderColor(color).
		Padding(8, 12).Gap(4).Role(ui.RoleRegion).
		Label(e.strings.Callout + " " + label).
		ContextMenu(func(m *ui.Menu) { e.blockMenu(m, b) }).Children(func() {
		ui.Text(c, label).Bold().TextColor(color)
		e.nestedBlocks(c, b.children)
		_ = t
	})
}

// nestedBlocks draws a container's child blocks, one nesting level deeper.
func (e *Editor) nestedBlocks(c *ui.Context, kids []*block) {
	e.nestDepth++
	for _, ch := range kids {
		e.blockViewAt(c, ch, true)
	}
	e.nestDepth--
}

func (e *Editor) richView(c *ui.Context, b *block) {
	if b.rich == nil {
		return
	}
	// Lay the text out at the width the blocks had last frame: the editor's
	// own, which the window's width is not when the editor sits in a split, a
	// sidebar away from it.
	b.rich.width = max(120, e.blockWidth(c)-float32(e.nestDepth)*24)
	b.rich.contextMenu = func(m *ui.Menu) {
		e.blockMenu(m, b)
		m.Separator()
		m.EditItems()
	}
	el := b.rich.view(c, 0)
	b.rich.focused = el.Focused()
	if el.Focused() {
		e.focus = b
		if e.tableFocus != b {
			e.tableFocus = nil
		}
	}
}

func (e *Editor) dragHandle(c *ui.Context, b *block) {
	ui.Box(c).Absolute().Left(-18).Top(2).Width(18).Height(18).Cursor(ui.CursorGrab).
		Draw(func(p *ui.Painter, r ui.Rect) {
			e.dragRects[b] = r
			p.Text(r.X, r.Y+13, "⠿", 12, c.Theme().TextMuted)
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				e.pushDoc()
				e.dragBlock = b
				e.dragFrom = e.rootIndexOf(b)
				return true
			case ui.InputPointerMove:
				if e.dragBlock == nil {
					return false
				}
				// Where the pointer is in the document, from the handle's own
				// offset: the slot map places every block, drawn or not, so a
				// drag can reach past the blocks the view left out.
				y := e.blockY[b] + ev.Y
				from := e.rootIndexOf(b)
				// gap is the slot the pointer sits in, counted before the
				// dragged block is taken out; moveBlockTo wants the index the
				// block ends up at, which is one less once it leaves its slot.
				gap := from
				for i, x := range e.roots {
					if x.hidden {
						continue
					}
					if y < e.blockY[x]+e.blockH[x]/2 {
						gap = i
						break
					}
					gap = i + 1
				}
				to := gap
				if to > from {
					to--
				}
				if to != from {
					e.moveBlockTo(b, to)
				}
				return true
			case ui.InputPointerUp:
				e.dragBlock = nil
				e.dragFrom = -1
				return true
			}
			return false
		})
}

// moveBlockTo moves b to index to among its siblings, where to is the index the
// block ends up at. Anything between the two slots shifts the other way.
func (e *Editor) moveBlockTo(b *block, to int) {
	p, from, ok := e.parentAndIndex(b)
	if !ok {
		return
	}
	siblings := e.roots
	if p != nil {
		siblings = p.children
	}
	to = max(0, min(to, len(siblings)-1))
	if to == from || containerBlock(siblings[to]) {
		return
	}
	item := siblings[from]
	siblings = append(siblings[:from], siblings[from+1:]...)
	siblings = append(siblings[:to], append([]*block{item}, siblings[to:]...)...)
	if p == nil {
		e.roots = siblings
	} else {
		p.children = siblings
	}
	e.reindex()
	e.focus = b
	if b.rich != nil {
		b.rich.wantFocus = true
	}
	e.dirty = true
}

func (e *Editor) paint(b *block, c *ui.Context) {
	if b.rich == nil {
		return
	}
	t := c.Theme()
	b.rich.color = t.Text
	b.rich.link = t.Accent
	b.rich.selCol = t.Selection
	b.rich.codeBg = t.Surface
	b.rich.accessLabel = e.blockLabel(b)
	b.rich.accessLevel = 0
	b.rich.accessDesc = e.blockPosition(b)
	b.rich.role = ui.RoleTextField
	if b.kind == headingBlock {
		b.rich.accessLevel = b.level
		// A heading stays editable, but it is a heading to assistive
		// technology so that heading navigation works.
		b.rich.role = ui.RoleHeading
	}
	if b.kind == codeBlock {
		if lang := strings.TrimSpace(b.lang); lang != "" {
			b.rich.accessDesc += "；语言 " + lang
		}
	}
	if b.kind == codeBlock || b.kind == rawBlock {
		b.rich.color = t.Text
	}
}

func (e *Editor) tableView(c *ui.Context, b *block) {
	t := c.Theme()
	tab := b.table
	widths := e.tableWidths(tab, e.blockWidth(c))
	ui.Column(c).BorderWidth(1).BorderColor(t.Border).Radius(6).Gap(0).
		ContextMenu(func(m *ui.Menu) { e.tableMenu(m, b, -1, -1) }).Children(func() {
		ui.Column(c).Gap(0).Role(ui.RoleTable).Label(e.strings.Table).
			RowCount(len(tab.rows) + 1).ColumnCount(len(tab.header)).Children(func() {
			e.tableRow(c, b, tab.header, func(i int) *string { return &tab.header[i] }, 0, true, widths, len(tab.rows) == 0)
			for r := range tab.rows {
				row := r
				e.tableRow(c, b, tab.rows[row], func(i int) *string { return &tab.rows[row][i] }, row+1, false, widths, row == len(tab.rows)-1)
			}
		})
	})
}

// moveTableCell moves the edited cell right (delta 1) or left (delta -1). At
// the last cell it adds a row and continues in its first cell, as a table
// typed through follows the typing.
func (e *Editor) moveTableCell(b *block, delta int) {
	tab := b.table
	if tab == nil || len(tab.header) == 0 {
		return
	}
	cols := len(tab.header)
	if e.tableFocusRow > len(tab.rows) || e.tableFocusCol >= cols {
		return
	}
	total := cols * (len(tab.rows) + 1)
	idx := e.tableFocusRow*cols + e.tableFocusCol + delta
	if idx < 0 {
		return // the first cell: nothing before it
	}
	if idx >= total {
		e.pushDoc()
		tab.rows = append(tab.rows, make([]string, cols))
		e.dirty = true
	}
	row, col := idx/cols, idx%cols
	e.tableFocus, e.tableFocusRow, e.tableFocusCol = b, row, col
	e.tableFocusRequested = true
	e.focus = b
}

func (e *Editor) tableWidths(tab *tableData, avail float32) []float32 {
	n := len(tab.header)
	if n == 0 {
		return nil
	}
	if avail < 240 {
		avail = 240
	}
	base := avail / float32(n)
	widths := make([]float32, n)
	total := float32(0)
	for i := range widths {
		if i < len(tab.widths) && tab.widths[i] > 0 {
			widths[i] = tab.widths[i]
		} else {
			widths[i] = base
		}
		total += widths[i]
	}
	if total > avail {
		factor := avail / total
		for i := range widths {
			widths[i] *= factor
		}
	}
	return widths
}

func (e *Editor) tableRow(c *ui.Context, b *block, cells []string, at func(int) *string, rowIndex int, header bool, widths []float32, lastRow bool) {
	t := c.Theme()
	ui.Row(c).Gap(0).AlignItems(ui.Stretch).Role(ui.RoleRow).RowIndex(rowIndex + 1).Children(func() {
		for i := range cells {
			label := e.strings.DataCell + " 第" + itoa(rowIndex) + e.strings.TableRow +
				" 第" + itoa(i+1) + e.strings.TableCol
			if header {
				label = e.strings.HeaderCell + " 第" + itoa(i+1) + e.strings.TableCol
			}
			w := float32(160)
			if i < len(widths) {
				w = widths[i]
			}
			if w < 60 {
				w = 60
			}
			bodyW := w - 18
			if bodyW < 30 {
				bodyW = 30
			}
			right, bottom := float32(1), float32(1)
			if i == len(cells)-1 {
				right = 0
			}
			if lastRow {
				bottom = 0
			}
			cellAlign := ui.Start
			if i < len(b.table.align) {
				switch {
				case strings.HasPrefix(b.table.align[i], ":") && strings.HasSuffix(b.table.align[i], ":"):
					cellAlign = ui.Center
				case strings.HasSuffix(b.table.align[i], ":"):
					cellAlign = ui.End
				}
			}
			box := ui.Box(c).Width(w).BorderWidth(0, right, bottom, 0).BorderColor(t.Border).Padding(4, 8)
			if header {
				box = box.Background(t.Surface)
			}
			focused := e.tableFocus == b && e.tableFocusRow == rowIndex && e.tableFocusCol == i
			if focused {
				box = box.Role(ui.RoleCell)
				box.Children(func() {
					in := ui.TextInput(c, at(i)).Label(label)
					if header {
						in = in.Bold()
					}
					in = in.Width(bodyW).TextAlign(cellAlign)
					in = in.OnChange(func() { e.dirty = true })
					in = in.ContextMenu(func(m *ui.Menu) {
						e.tableMenu(m, b, rowIndex, i)
						m.Separator()
						m.EditItems()
					})
					e.tableInputFocused = in.Focused()
					if e.tableFocusRequested {
						in.Focus()
						e.tableFocusRequested = false
					}
				})
				continue
			}
			role := ui.RoleCell
			if header {
				role = ui.RoleColumnHeader
			}
			box = box.Role(role).RowIndex(rowIndex + 1).ColumnIndex(i + 1).
				Label(strings.TrimSpace(*at(i))).Focusable().Cursor(ui.CursorText).
				ContextMenu(func(m *ui.Menu) { e.tableMenu(m, b, rowIndex, i) }).
				OnClick(func() {
					e.tableFocus = b
					e.tableFocusRow = rowIndex
					e.tableFocusCol = i
					e.tableFocusRequested = true
					e.focus = b
				})
			box.Children(func() {
				rt := newRichMarkdown(*at(i), e.theme.Body, t.Text, t.Selection)
				rt.static = true
				rt.readOnly = true
				rt.width = bodyW
				rt.align = cellAlign
				rt.color = t.Text
				rt.link = t.Accent
				rt.codeBg = t.Surface
				rt.selCol = t.Selection
				if header {
					rt.weightRuns(700)
				}
				rt.role = ui.RoleText
				rt.accessLabel = rt.String()
				rt.view(c, 0)
			})
		}
	})
}

func (e *Editor) tableEdit(msg string, keepFocus bool, fn func()) {
	e.pushDoc()
	fn()
	e.dirty = true
	if !keepFocus {
		e.tableFocus = nil
		e.tableFocusRequested = false
	}
	e.announce(msg)
}

func (e *Editor) blockMenu(m *ui.Menu, b *block) {
	md := strings.TrimSpace(blocksMarkdown([]*block{b}))
	if md != "" {
		if m.Item("复制 Markdown").Chosen() {
			writeRichClipboard(md, "", "")
		}
		if m.Item("复制纯文本").Chosen() {
			if b.rich != nil {
				mygo.Clipboard.WriteText(b.rich.String())
			} else {
				mygo.Clipboard.WriteText(md)
			}
		}
	}
	switch b.kind {
	case imageBlock:
		if m.Item("复制图片地址").Chosen() {
			mygo.Clipboard.WriteText(b.ref)
		}
	case codeBlock:
		if m.Item("复制代码").Chosen() {
			mygo.Clipboard.WriteText(b.rich.String())
		}
		if strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") {
			if b.mediaEdit {
				if m.Item("渲染图表").Chosen() {
					b.mediaEdit = false
					e.announce("已渲染图表")
				}
			} else if m.Item("编辑图表源码").Chosen() {
				e.editMediaSource(b, "已显示图表源码")
			}
			if host, ok := e.opts.Host.(FileSaveHost); ok && strings.TrimSpace(b.rich.String()) != "" {
				if m.Item("保存为图片（SVG）").Chosen() {
					if svg, err := e.mermaidSVG(b.rich.String(), false); err != nil {
						e.announce("保存图片失败：" + err.Error())
					} else if err := host.SaveFile(context.Background(), "mermaid.svg", []byte(svg)); err != nil {
						e.announce("保存图片失败：" + err.Error())
					}
				}
			}
		}
	case mathBlock:
		if m.Item("复制 TeX").Chosen() {
			mygo.Clipboard.WriteText(b.tex)
		}
		if b.mediaEdit {
			if m.Item("渲染公式").Chosen() {
				b.mediaEdit = false
				e.announce("已渲染公式")
			}
		} else if m.Item("编辑公式源码").Chosen() {
			e.editMediaSource(b, "已显示公式源码")
		}
	case htmlBlock:
		if m.Item("复制原始 HTML").Chosen() {
			mygo.Clipboard.WriteText(b.raw)
		}
	}
	m.Separator()
	if m.Item("在下方插入段落").Chosen() {
		e.addBlockAfter(b, paraBlock)
	}
	if m.Item("上移").Chosen() {
		e.moveBlockBy(b, -1)
	}
	if m.Item("下移").Chosen() {
		e.moveBlockBy(b, 1)
	}
	if b.kind != tableBlock {
		if m.Item("删除块").Chosen() {
			e.deleteBlock(b)
		}
	} else if m.Item("删除整个表格").Chosen() {
		e.deleteBlock(b)
	}
}

func (e *Editor) editMediaSource(b *block, msg string) {
	b.mediaEdit = true
	e.focus = b
	if b.rich != nil {
		b.rich.wantFocus = true
	}
	e.announce(msg)
}

func (e *Editor) moveBlockBy(b *block, delta int) {
	_, index, ok := e.parentAndIndex(b)
	if !ok {
		return
	}
	target := index + delta
	if target < 0 {
		return
	}
	e.pushDoc()
	e.moveBlockTo(b, target)
	e.announce("已移动块")
}

func (e *Editor) deleteBlock(b *block) {
	e.pushDoc()
	e.removeLeaf(b)
	e.focus = firstEditable(e.roots)
	e.dirty = true
	e.announce("已删除块")
}

func (e *Editor) tableMenu(m *ui.Menu, b *block, row, col int) {
	tab := b.table
	act := func(label string, keepFocus bool, fn func()) {
		if m.Item(label).Chosen() {
			e.tableEdit(label, keepFocus, fn)
		}
	}
	if row >= 0 && col >= 0 && col < len(tab.header) {
		if row <= 0 {
			act("在下方插入行", false, func() { tab.insertRowAt(0) })
		} else {
			act("在上方插入行", false, func() { tab.insertRowAt(row - 1) })
			act("在下方插入行", false, func() { tab.insertRowAt(row) })
		}
		act("在左侧插入列", false, func() { tab.insertColumnAt(col) })
		act("在右侧插入列", false, func() { tab.insertColumnAt(col + 1) })
		m.Separator()
		if row > 0 {
			act("删除本行", false, func() { tab.removeRowAt(row - 1) })
		}
		if len(tab.header) > 1 {
			act("删除本列", false, func() { tab.removeColumnAt(col) })
		}
		m.Separator()
		act("本列左对齐", true, func() { tab.setAlign(col, "---") })
		act("本列居中", true, func() { tab.setAlign(col, ":---:") })
		act("本列右对齐", true, func() { tab.setAlign(col, "---:") })
		m.Separator()
		act("本列变宽", true, func() {
			if tab.widths[col] == 0 {
				tab.widths[col] = 180
			} else {
				tab.widths[col] = min(640, tab.widths[col]+40)
			}
		})
		act("本列变窄", true, func() {
			if tab.widths[col] == 0 {
				tab.widths[col] = 120
			} else {
				tab.widths[col] = max(60, tab.widths[col]-40)
			}
		})
		m.Separator()
	}
	act("增加一行", false, func() { tab.addRow() })
	act("增加一列", false, func() { tab.addColumn() })
	if m.Item("删除整个表格").Chosen() {
		e.pushDoc()
		e.removeLeaf(b)
		e.focus = firstEditable(e.roots)
		e.dirty = true
		e.announce("已删除表格")
	}
}

func (e *Editor) addBlock(k blockKind) {
	e.addBlockAfter(e.focus, k)
}

// addBlockAfter inserts a new block after b in b's container, or at the end of
// the document when b is nil. The caret's block is not split: the new block is
// empty and takes the focus, so typing continues in it.
func (e *Editor) addBlockAfter(b *block, k blockKind) {
	e.pushDoc()
	var nb *block
	switch k {
	case codeBlock:
		nb = newCode("go", "")
	case tableBlock:
		nb = &block{kind: tableBlock, table: parseTable("| 列 1 | 列 2 |\n| --- | --- |\n|  |  |")}
	default:
		nb = newParagraph("")
	}
	if nb.rich != nil {
		nb.rich.readOnly = e.readOnly
	}
	e.wire(nb)
	if b != nil {
		e.insertAfterLeaf(b, []*block{nb})
	} else {
		e.roots = append(e.roots, nb)
		e.reindex()
	}
	e.focus = nb
	if nb.rich != nil {
		nb.rich.wantFocus = true
	}
	e.dirty = true
	e.announce("已插入" + e.blockLabel(nb))
}

func (e *Editor) imageBitmap(c *ui.Context, ref string) *ui.Bitmap {
	if b, ok := e.images["img:"+ref]; ok {
		return b
	}
	if _, failed := e.errors["img:"+ref]; failed {
		return nil
	}
	host, ok := e.opts.Host.(ImageHost)
	if !ok || ref == "" {
		return nil
	}
	img, err := host.LoadImage(context.Background(), ref)
	if err != nil || img == nil {
		e.errors["img:"+ref] = err
		return nil
	}
	b := ui.NewBitmap(img)
	e.images["img:"+ref] = b
	return b
}

func (e *Editor) mathBitmap(c *ui.Context, tex string) *ui.Bitmap {
	key := "math:" + tex
	if b, ok := e.images[key]; ok {
		return b
	}
	if _, failed := e.errors[key]; failed {
		return nil
	}
	host, ok := e.opts.Host.(MathHost)
	if !ok || strings.TrimSpace(tex) == "" {
		return nil
	}
	img, err := host.RenderMath(context.Background(), tex, 20)
	if err != nil || img == nil {
		e.errors[key] = err
		return nil
	}
	b := ui.NewBitmap(img)
	e.images[key] = b
	return b
}

func (e *Editor) mermaidBitmap(src string) *ui.Bitmap {
	key := "mermaid:" + src
	if b, ok := e.images[key]; ok {
		return b
	}
	if _, failed := e.errors[key]; failed {
		return nil
	}
	host, ok := e.opts.Host.(MermaidHost)
	if !ok || strings.TrimSpace(src) == "" {
		return nil
	}
	img, err := host.RenderMermaid(context.Background(), src)
	if err != nil || img == nil {
		e.errors[key] = err
		return nil
	}
	b := ui.NewBitmap(img)
	e.images[key] = b
	return b
}

func (e *Editor) wire(b *block) {
	if b.rich == nil {
		return
	}
	b.rich.readOnly = e.readOnly
	if b.kind == htmlBlock {
		b.rich.readOnly = true
	}
	b.rich.host = e.opts.Host
	if h, ok := e.opts.Host.(ImageHost); ok {
		b.rich.imgHost = h
	}
	if h, ok := e.opts.Host.(MathHost); ok {
		b.rich.mathHost = h
	}
	b.rich.onPointer = func(off int, shift bool) bool { return e.pointer(b, off, shift) }
	b.rich.onDragMove = func(x, y float32) bool { return e.dragOver(b, x, y) }
	b.rich.onDragEnd = func() { e.dragging = false }
	b.rich.onCommand = func(name string) bool { return e.command(name) }
	b.rich.onText = func(s string) bool {
		if e.cross == nil {
			return false
		}
		return e.replaceCross(s)
	}
	b.rich.onArrow = func(dir int, shift bool) bool { return e.arrow(b, dir, shift) }
	b.rich.onMove = func(dir int) bool { e.MoveBlock(dir); return true }
	b.rich.onNav = func(dir int) bool { return e.navBlock(dir) }
	b.rich.onShortcut = func(name string) bool { return e.applyShortcut(name) }
	b.rich.onChange = func() {
		if !e.replacing {
			e.cross = nil
		}
		if b.kind == mathBlock {
			b.tex = b.rich.String()
		}
		if b.kind == codeBlock {
			highlightCode(b.rich, strings.ToLower(strings.TrimSpace(b.lang)))
		}
		e.markdownShortcut(b)
		e.dirty = true
		if e.opts.OnChange != nil {
			e.opts.OnChange()
		}
	}
	b.rich.onBack = func() bool { return e.backspaceStart(b) }
	b.rich.onEnter = func(caret int) bool { return e.enterBlock(b, caret) }
	b.rich.onCmdEnter = func() bool { e.addBlockAfter(b, paraBlock); return true }
	if b.kind == codeBlock {
		highlightCode(b.rich, strings.ToLower(strings.TrimSpace(b.lang)))
	}
}

// enterBlock handles Enter in a block that has its own idea of a new line:
// headings start body text, lists continue (an empty item leaves the list) and
// a quote's paragraphs add a line to the quote, or leave it when empty. Other
// blocks return false, and the field inserts a newline.
func (e *Editor) enterBlock(b *block, caret int) bool {
	if b.rich == nil {
		return false
	}
	switch b.kind {
	case headingBlock:
		e.splitAfter(b, caret)
		return true
	case bulletBlock, numberBlock, taskBlock:
		if b.rich.String() == "" {
			// Enter on an empty list item leaves the list, as Markdown and
			// every WYSIWYG editor do; Enter elsewhere continues it.
			e.setKind(paraBlock, 0)
			e.announce("已退出列表")
			return true
		}
		e.splitAfter(b, caret)
		return true
	case paraBlock:
		// Enter at the end of a fence line opens a code block, as md-edit
		// does: "```" and "```go" become a code block with "go" as its
		// language.
		if caret >= len(b.rich.text) {
			if lang, ok := fenceOpening(b.rich.String()); ok {
				e.fenceBlock(b, lang)
				return true
			}
		}
		p, _, ok := e.parentAndIndex(b)
		if !ok || p == nil || p.kind != quoteBlock {
			return false
		}
		// Another line of the quote is a newline in its paragraph: the
		// serializer writes each line with "> ". Only an empty quote is left
		// with Enter, as Markdown's own "> " line does.
		if b.rich.String() == "" && len(p.children) == 1 {
			e.unwrapQuote(p, b)
			e.announce("已退出引用")
			return true
		}
		return false
	}
	return false
}

// tabItem indents a list item under the item above it, and Shift+Tab takes it
// back out. Tab in any other block is left to the focus ring.
func (e *Editor) tabItem(b *block, shift bool) bool {
	if !isListKind(b.kind) {
		return false
	}
	if shift {
		e.outdentItem(b)
	} else {
		e.indentItem(b)
	}
	return true
}

func (e *Editor) indentItem(b *block) {
	p, i, ok := e.parentAndIndex(b)
	if !ok || i == 0 {
		return
	}
	var siblings []*block
	if p == nil {
		siblings = e.roots
	} else {
		siblings = p.children
	}
	prev := siblings[i-1]
	if prev == nil || !isListKind(prev.kind) {
		return
	}
	e.pushDoc()
	if p == nil {
		e.roots = append(e.roots[:i], e.roots[i+1:]...)
	} else {
		p.children = append(p.children[:i], p.children[i+1:]...)
	}
	prev.children = append(prev.children, b)
	b.indent = 0
	e.reindex()
	e.focus = b
	b.rich.wantFocus = true
	e.dirty = true
}

func (e *Editor) outdentItem(b *block) {
	p, i, ok := e.parentAndIndex(b)
	if !ok || p == nil {
		return // a root item has nothing to outdent from
	}
	grand, j, ok := e.parentAndIndex(p)
	if !ok {
		return
	}
	e.pushDoc()
	p.children = append(p.children[:i], p.children[i+1:]...)
	b.indent = 0
	if grand == nil {
		rest := append([]*block(nil), e.roots[j+1:]...)
		e.roots = append(append(e.roots[:j+1], b), rest...)
	} else {
		rest := append([]*block(nil), grand.children[j+1:]...)
		grand.children = append(append(grand.children[:j+1], b), rest...)
	}
	e.reindex()
	e.focus = b
	b.rich.wantFocus = true
	e.dirty = true
}

// wrapQuote turns a leaf block into a quote whose paragraph holds its text, so
// the block keeps taking input: a quote owns a block tree, and its text lives
// in the paragraph inside it.
func (e *Editor) wrapQuote(b *block) {
	if b.rich == nil || b.kind == quoteBlock {
		return
	}
	child := newParagraph("")
	child.rich.text, child.rich.attrs = b.rich.text, b.rich.attrs
	child.rich.caret, child.rich.anchor = b.rich.caret, b.rich.anchor
	child.rich.typing = b.rich.typing
	b.rich.text, b.rich.attrs = nil, nil
	b.rich.caret, b.rich.anchor = 0, 0
	b.kind, b.level = quoteBlock, 0
	b.children = []*block{child}
	e.wire(child)
	e.reindex()
	e.focus = child
	child.rich.wantFocus = true
	e.dirty = true
}

// unwrapQuote turns a one-paragraph quote back into that paragraph.
func (e *Editor) unwrapQuote(q, child *block) {
	p, i, ok := e.parentAndIndex(q)
	if !ok {
		return
	}
	e.pushDoc()
	child.kind, child.level = paraBlock, 0
	q.children = nil
	if p == nil {
		rest := append([]*block(nil), e.roots[i+1:]...)
		e.roots = append(append(e.roots[:i], child), rest...)
	} else {
		rest := append([]*block(nil), p.children[i+1:]...)
		p.children = append(append(p.children[:i], child), rest...)
	}
	e.reindex()
	e.focus = child
	child.rich.wantFocus = true
	e.dirty = true
}

// exitQuoteLine removes an empty quote line and continues with a paragraph
// after the quote.

func (e *Editor) splitAfter(b *block, caret int) {
	e.pushDoc()
	rs := b.rich.text
	if caret < 0 {
		caret = 0
	}
	if caret > len(rs) {
		caret = len(rs)
	}
	left := string(rs[:caret])
	right := string(rs[caret:])
	b.rich.text = []rune(left)
	b.rich.attrs = b.rich.attrs[:len([]rune(left))]
	b.rich.anchor, b.rich.caret = len(b.rich.text), len(b.rich.text)
	b.rich.invalidate()

	nb := newParagraph(right)
	// A list continues in the item it was in: Enter on "2. x" starts "3.".
	switch b.kind {
	case bulletBlock, taskBlock:
		nb.kind = b.kind
		nb.indent = b.indent
	case numberBlock:
		nb.kind = numberBlock
		nb.indent = b.indent
		nb.number = b.number + 1
	}
	nb.rich.onChange = b.rich.onChange
	e.wire(nb)
	e.insertAfterLeaf(b, []*block{nb})
	e.focus = nb
	nb.rich.wantFocus = true
	e.dirty = true
}

// fenceOpening reports whether text opens a code block — three or more
// backticks or tildes, then an optional single-word info string — and returns
// that info string. Like md-edit, a fence becomes a block once a space follows
// it or Enter is pressed on it, so "```go" is read as a fence with "go" as its
// language rather than as code.
func fenceOpening(text string) (lang string, ok bool) {
	if len(text) < 3 {
		return "", false
	}
	ch := text[0]
	if ch != '`' && ch != '~' {
		return "", false
	}
	n := 0
	for n < len(text) && text[n] == ch {
		n++
	}
	if n < 3 {
		return "", false
	}
	rest := text[n:]
	if rest == "" {
		return "", true
	}
	if strings.ContainsAny(rest, "`~") || strings.Contains(rest, " ") {
		return "", false // still the fence line, or not an info string
	}
	return rest, true
}

// markdownShortcut turns the Markdown markers typed at the start of a
// paragraph into the block they mark, the way Typora and md-edit do: "# " a
// heading, "- " a bullet, "1. " a numbered item, and "```" a code block. The
// markers themselves never stay behind, so what is typed is what the document
// says — a paragraph reading "# 标题" would otherwise reopen as a heading.
func (e *Editor) markdownShortcut(b *block) {
	if b.kind != paraBlock || b.rich == nil {
		return
	}
	t := b.rich
	text := string(t.text)
	var (
		kind   blockKind
		level  int
		number int
		cut    int
	)
	// "> " makes the paragraph a quote, whose text moves inside it.
	if strings.HasPrefix(text, "> ") {
		cut := 2
		t.text = append([]rune(nil), t.text[cut:]...)
		t.attrs = append([]*attr(nil), t.attrs[cut:]...)
		t.caret = max(0, t.caret-cut)
		t.anchor = t.caret
		t.invalidate()
		t.syncTyping()
		e.focus = b
		e.wrapQuote(b)
		return
	}
	// A fence: "```" or "~~~", then an optional single-word info string. It
	// becomes a code block when a space follows it ("``` ", "```go ") or when
	// Enter is pressed on the line (see enterBlock), as md-edit reads it; what
	// follows the info string is the block's content, which is not typed before
	// the fence becomes a block.
	if t.caret > 0 && t.caret <= len(t.text) {
		if before := string(t.text[:t.caret]); strings.HasSuffix(before, " ") {
			fence := strings.TrimRight(before, " ")
			if lang, ok := fenceOpening(fence); ok {
				kind, cut = codeBlock, len(fence)+1
				b.lang = lang
			}
		}
	}
	for n := 6; n >= 1 && kind == paraBlock; n-- {
		if p := strings.Repeat("#", n) + " "; strings.HasPrefix(text, p) {
			kind, level, cut = headingBlock, n, len(p)
		}
	}
	if kind == paraBlock {
		if strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "* ") || strings.HasPrefix(text, "+ ") {
			kind, cut = bulletBlock, 2
		}
	}
	if kind == paraBlock {
		i := 0
		for i < len(text) && text[i] >= '0' && text[i] <= '9' {
			i++
		}
		if i > 0 && i+1 < len(text) && (text[i] == '.' || text[i] == ')') && text[i+1] == ' ' {
			if n, err := strconv.Atoi(text[:i]); err == nil && n >= 1 && n <= 9999 {
				kind, number, cut = numberBlock, n, i+2
			}
		}
	}
	if kind == paraBlock {
		return
	}
	// The marker becomes the block, and whatever followed it stays as its text.
	t.text = append([]rune(nil), t.text[cut:]...)
	t.attrs = append([]*attr(nil), t.attrs[cut:]...)
	t.caret = max(0, t.caret-cut)
	t.anchor = t.caret
	t.invalidate()
	t.syncTyping()
	e.focus = b
	e.setKind(kind, level)
	if kind == numberBlock {
		b.number = number
	}
	t.wantFocus = true
}

// fenceBlock turns the focused paragraph into a code block whose language is
// lang and clears the fence line from it, the way typing "``` " or pressing
// Enter on a fence line does.
func (e *Editor) fenceBlock(b *block, lang string) {
	if b.rich == nil {
		return
	}
	e.focus = b
	b.rich.beginEdit()
	b.rich.text, b.rich.attrs = nil, nil
	b.rich.caret, b.rich.anchor = 0, 0
	b.rich.invalidate()
	b.rich.changed()
	e.setKind(codeBlock, 0)
	b.lang = lang
	b.rich.wantFocus = true
	e.dirty = true
}

func (e *Editor) backspaceStart(b *block) bool {
	e.pushDoc()
	// Backspace at the start of a quote's only line leaves the quote, the way
	// Enter on an empty one does.
	if p, _, ok := e.parentAndIndex(b); ok && p != nil && p.kind == quoteBlock && len(p.children) == 1 {
		e.unwrapQuote(p, b)
		e.announce("已退出引用")
		return true
	}
	idx := e.indexOf(b)
	if idx <= 0 {
		return false
	}
	prev := e.blocks[idx-1]
	if b.rich != nil && b.rich.String() == "" {
		e.removeLeaf(b)
		e.focus = prev
		if prev.rich != nil {
			prev.rich.wantFocus = true
		}
		e.dirty = true
		return true
	}
	if prev.rich == nil || b.rich == nil {
		return false
	}
	text := b.rich.String()
	prev.rich.beginEdit()
	prev.rich.replaceRange(len(prev.rich.text), len(prev.rich.text), text)
	prev.rich.anchor = len(prev.rich.text)
	prev.rich.caret = prev.rich.anchor
	prev.rich.changed()
	e.removeLeaf(b)
	e.focus = prev
	prev.rich.wantFocus = true
	e.dirty = true
	return true
}

func (e *Editor) indexOf(b *block) int {
	for i, x := range e.blocks {
		if x == b {
			return i
		}
	}
	return -1
}

// parentAndIndex finds b's container (nil for a root) and its sibling index.
func (e *Editor) parentAndIndex(b *block) (*block, int, bool) {
	for i, x := range e.roots {
		if x == b {
			return nil, i, true
		}
	}
	var walk func(parent *block) (*block, int, bool)
	walk = func(parent *block) (*block, int, bool) {
		for i, c := range parent.children {
			if c == b {
				return parent, i, true
			}
			if len(c.children) > 0 {
				if p, i, ok := walk(c); ok {
					return p, i, true
				}
			}
		}
		return nil, 0, false
	}
	for _, root := range e.roots {
		if len(root.children) > 0 {
			if p, i, ok := walk(root); ok {
				return p, i, true
			}
		}
	}
	return nil, -1, false
}

// insertAfterLeaf inserts blocks after b in b's container, and rebuilds the
// flat leaf list.
func (e *Editor) insertAfterLeaf(b *block, items []*block) {
	if len(items) == 0 {
		return
	}
	p, i, ok := e.parentAndIndex(b)
	if !ok {
		e.roots = append(e.roots, items...)
		e.reindex()
		return
	}
	if p == nil {
		e.roots = append(e.roots[:i+1], append(items, e.roots[i+1:]...)...)
	} else {
		p.children = append(p.children[:i+1], append(items, p.children[i+1:]...)...)
	}
	e.reindex()
}

// removeLeaf removes b from the tree.
func (e *Editor) removeLeaf(b *block) {
	p, i, ok := e.parentAndIndex(b)
	if !ok {
		return
	}
	if p == nil {
		e.roots = append(e.roots[:i], e.roots[i+1:]...)
	} else {
		p.children = append(p.children[:i], p.children[i+1:]...)
	}
	e.reindex()
}

func (e *Editor) reindex() {
	e.blocks = flattenLeaves(e.roots)
}

func (e *Editor) applyCross() {
	for _, b := range e.blocks {
		if b.rich != nil {
			b.rich.override = false
			b.rich.hideCaret = false
		}
	}
	if e.cross == nil {
		return
	}
	aB, aO, cB, cO, ok := e.crossRange()
	if !ok {
		e.cross = nil
		return
	}
	caretB, caretOff := e.cross.caretBlock, e.cross.caretOff
	if caretB < 0 || caretB >= len(e.blocks) {
		caretB = cB
		caretOff = cO
	}
	for i, b := range e.blocks {
		if b.rich == nil || i < aB || i > cB {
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
		lo = max(0, min(lo, len(b.rich.text)))
		hi = max(0, min(hi, len(b.rich.text)))
		if lo > hi {
			lo, hi = hi, lo
		}
		b.rich.override = true
		b.rich.overrideLo = lo
		b.rich.overrideHi = hi
		b.rich.hideCaret = i != caretB
		if i == caretB {
			caretOff = max(0, min(caretOff, len(b.rich.text)))
			b.rich.caret = caretOff
			b.rich.anchor = caretOff
			b.rich.syncTyping()
		}
	}
}

func (e *Editor) crossRange() (aB, aO, cB, cO int, ok bool) {
	if e.cross == nil {
		return 0, 0, 0, 0, false
	}
	aB, aO = e.cross.anchorBlock, e.cross.anchorOff
	cB, cO = e.cross.caretBlock, e.cross.caretOff
	if aB < 0 || cB < 0 || aB >= len(e.blocks) || cB >= len(e.blocks) {
		return 0, 0, 0, 0, false
	}
	if aB > cB || (aB == cB && aO > cO) {
		aB, cB = cB, aB
		aO, cO = cO, aO
	}
	return aB, aO, cB, cO, true
}

func (e *Editor) pointer(b *block, off int, shift bool) bool {
	e.dragging, e.selDragBlock, e.selDragOff = !shift, b, off
	if !shift {
		e.cross = nil
		return false
	}
	idx := e.indexOf(b)
	if idx < 0 || b.rich == nil {
		return false
	}
	if e.cross == nil {
		if e.focus == nil || e.focus.rich == nil || e.focus == b {
			return false
		}
		e.cross = &crossSel{
			anchorBlock: e.indexOf(e.focus),
			anchorOff:   e.focus.rich.caret,
			caretBlock:  idx,
			caretOff:    off,
		}
	} else {
		e.cross.caretBlock, e.cross.caretOff = idx, off
	}
	e.focus = b
	b.rich.caret, b.rich.anchor = off, off
	return true
}

// dragOver extends the selection to the block under the pointer while a press
// in another block drags over it, which is how a drag selects across blocks.
// It reports whether the editor took the drag; inside the block the press
// began in, the field keeps the caret, as usual.
func (e *Editor) dragOver(anchorBlock *block, x, y float32) bool {
	if !e.dragging || e.selDragBlock == nil {
		return false
	}
	// The field gets the pointer's position in its own space; the other
	// blocks are hit in the window's, through the rects the frame recorded.
	base, ok := e.blockRects[anchorBlock]
	if !ok {
		return false
	}
	b, off, ok := e.hitDrag(base.X+x, base.Y+y)
	if !ok {
		return false
	}
	anchor := e.indexOf(e.selDragBlock)
	if anchor < 0 || b == e.selDragBlock {
		e.cross = nil
		return false
	}
	idx := e.indexOf(b)
	if idx < 0 || b.rich == nil {
		return false
	}
	if e.cross == nil {
		e.cross = &crossSel{anchorBlock: anchor, anchorOff: e.selDragOff, caretBlock: idx, caretOff: off}
	} else {
		e.cross.caretBlock, e.cross.caretOff = idx, off
	}
	e.focus = b
	b.rich.caret, b.rich.anchor = off, off
	return true
}

// hitDrag returns the block under a window point and the rune offset in it.
func (e *Editor) hitDrag(x, y float32) (*block, int, bool) {
	for _, b := range e.blocks {
		// A block the last frame left out keeps a stale rect: only the drawn
		// ones can be under the pointer.
		if top, ok := e.blockY[b]; ok && (top+e.blockH[b] < e.builtLo || top > e.builtHi) {
			continue
		}
		r, ok := e.blockRects[b]
		if !ok || b.rich == nil || b.rich.layout == nil {
			continue
		}
		if x < r.X || x > r.X+r.W || y < r.Y || y > r.Y+r.H {
			continue
		}
		off := b.rich.runeIndex(b.rich.layout.IndexAt(ui.Point{X: x - r.X, Y: y - r.Y}))
		return b, off, true
	}
	return nil, 0, false
}

func (e *Editor) command(name string) bool {
	switch name {
	case "bold", "italic", "underline", "code":
		// A cross-block selection is the editor's, not the focused field's:
		// the field would toggle the format for what comes next instead.
		if e.cross == nil {
			return false
		}
		switch name {
		case "bold":
			e.formatCross(func(r *richText) { r.ToggleBold() })
		case "italic":
			e.formatCross(func(r *richText) { r.ToggleItalic() })
		case "underline":
			e.formatCross(func(r *richText) { r.ToggleUnderline() })
		default:
			e.formatCross(func(r *richText) { r.ToggleCode() })
		}
		e.announce("已设置格式")
		return true
	case "selectAll":
		e.selectAll()
		return true
	case "undo":
		e.Undo()
		return true
	case "redo":
		e.Redo()
		return true
	case "copy":
		if text, html, ok := e.selectedHTML(); ok {
			writeRichClipboard(text, html, e.selectedRTF())
			e.announce("已复制")
			return true
		}
	case "cut":
		if text, html, ok := e.selectedHTML(); ok {
			writeRichClipboard(text, html, e.selectedRTF())
			e.announce("已剪切")
			if e.cross != nil {
				e.replaceCross("")
			} else if e.focus != nil && e.focus.rich != nil {
				a, c := e.focus.rich.sorted()
				e.focus.rich.beginEdit()
				e.focus.rich.replaceRange(a, c, "")
				e.focus.rich.changed()
			}
			return true
		}
	case "delete":
		if e.cross != nil {
			e.replaceCross("")
			e.announce("已删除选区")
			return true
		}
		if e.focus != nil && e.focus.rich != nil {
			a, c := e.focus.rich.sorted()
			if a != c {
				e.focus.rich.beginEdit()
				e.focus.rich.replaceRange(a, c, "")
				e.focus.rich.changed()
				e.announce("已删除选区")
				return true
			}
		}
	case "paste":
		if data, name, ok := clipboardImage(); ok && e.PasteImage(data, name) {
			return true
		}
		plain := ""
		if e.cross != nil {
			plain = mygo.Clipboard.ReadText()
		}
		return e.pasteFrom(clipboardHTML(), clipboardRTF(), plain)
	}
	return false
}

// pasteFrom inserts the best clipboard representation: HTML, then RTF, then
// plain text (which only replaces a cross-block selection; a caret paste is
// left to the text field). It is separate from the native clipboard so the
// priority can be tested.
func (e *Editor) pasteFrom(html, rtf, plain string) bool {
	if html != "" {
		if e.cross != nil {
			e.replaceCross("")
		}
		e.PasteMarkdown(htmlToMarkdown(html))
		return true
	}
	// TextEdit, Pages, WordPad and Word copy RTF without HTML.
	if rtf != "" {
		if md := rtfToMarkdown([]byte(rtf)); md != "" {
			if e.cross != nil {
				e.replaceCross("")
			}
			e.PasteMarkdown(md)
			return true
		}
	}
	if e.cross != nil && plain != "" {
		e.replaceCross(plain)
		e.announce("已粘贴")
		return true
	}
	return false
}

func (e *Editor) selectAll() {
	var first, last *block
	for _, b := range e.blocks {
		if b.rich == nil || b.hidden {
			continue
		}
		if first == nil {
			first = b
		}
		last = b
	}
	if first == nil || last == nil {
		return
	}
	e.cross = &crossSel{
		anchorBlock: e.indexOf(first), anchorOff: 0,
		caretBlock: e.indexOf(last), caretOff: len(last.rich.text),
	}
	e.focus = last
	last.rich.caret = len(last.rich.text)
	last.rich.anchor = last.rich.caret
	e.announce("已全选")
}

func (e *Editor) crossText() string {
	aB, aO, cB, cO, ok := e.crossRange()
	if !ok {
		return ""
	}
	var parts []string
	for i := aB; i <= cB; i++ {
		b := e.blocks[i]
		lo := 0
		if i == aB {
			lo = aO
		}
		hi := 0
		if b.rich != nil {
			hi = len(b.rich.text)
		}
		if i == cB {
			hi = cO
		}
		switch {
		case b.rich != nil:
			lo = max(0, min(lo, len(b.rich.text)))
			hi = max(0, min(hi, len(b.rich.text)))
			parts = append(parts, string(b.rich.text[lo:hi]))
		case b.table != nil:
			parts = append(parts, b.table.markdown())
		}
	}
	return strings.Join(parts, "\n\n")
}

func (e *Editor) replaceCross(s string) bool {
	e.pushDoc()
	aB, aO, cB, cO, ok := e.crossRange()
	if !ok {
		return false
	}
	start, end := e.blocks[aB], e.blocks[cB]
	if start.rich == nil || end.rich == nil {
		e.cross = nil
		return false
	}
	if start == end {
		lo, hi := aO, cO
		start.rich.beginEdit()
		start.rich.replaceRange(lo, hi, s)
		start.rich.changed()
		e.cross = nil
		e.focus = start
		e.dirty = true
		return true
	}
	lo := max(0, min(aO, len(start.rich.text)))
	hi := max(0, min(cO, len(end.rich.text)))
	prefix := string(start.rich.text[:lo])
	suffix := string(end.rich.text[hi:])
	combined := prefix + s + suffix
	rs, as := parseInline(combined, attr{})
	e.replacing = true
	start.rich.text, start.rich.attrs = rs, as
	start.rich.invalidate()
	start.rich.caret = len([]rune(prefix)) + len([]rune(s))
	start.rich.anchor = start.rich.caret
	start.rich.syncTyping()
	start.rich.changed()
	e.replacing = false
	victims := append([]*block(nil), e.blocks[aB+1:cB+1]...)
	for _, victim := range victims {
		e.removeLeaf(victim)
	}
	e.cross = nil
	e.focus = start
	e.dirty = true
	return true
}

func (e *Editor) arrow(b *block, dir int, shift bool) bool {
	if !shift {
		return false
	}
	idx := e.indexOf(b)
	if idx < 0 || b.rich == nil {
		return false
	}
	if dir > 0 && b.rich.caret != len(b.rich.text) {
		return false
	}
	if dir < 0 && b.rich.caret != 0 {
		return false
	}
	next := idx + dir
	for next >= 0 && next < len(e.blocks) && e.blocks[next].rich == nil {
		next += dir
	}
	if next < 0 || next >= len(e.blocks) {
		return false
	}
	target := e.blocks[next]
	anchorB, anchorO := idx, b.rich.caret
	if e.cross != nil {
		anchorB, anchorO, _, _, _ = e.crossRange()
	}
	off := 0
	if dir < 0 {
		off = len(target.rich.text)
	}
	e.cross = &crossSel{
		anchorBlock: anchorB, anchorOff: anchorO,
		caretBlock: next, caretOff: off,
	}
	e.focus = target
	target.rich.caret, target.rich.anchor = off, off
	return true
}

func firstEditable(bs []*block) *block {
	for _, b := range bs {
		if b.rich != nil && !b.hidden {
			return b
		}
	}
	return nil
}

// ---- accessibility ----

// announce queues a message that the next frame reads out to assistive
// technology, after whatever the screen reader is reading.
func (e *Editor) announce(s string) {
	if s != "" {
		e.pending = append(e.pending, s)
	}
}

// flushAnnouncements sends queued messages through c.
func (e *Editor) flushAnnouncements(c *ui.Context) {
	for _, s := range e.pending {
		c.Announce(s)
	}
	e.pending = nil
}

// blockLabel is the accessible name of a block.
func (e *Editor) blockLabel(b *block) string {
	switch b.kind {
	case headingBlock:
		return e.strings.Heading + " " + itoa(b.level)
	case paraBlock:
		return e.strings.Paragraph
	case bulletBlock:
		return e.strings.BulletList
	case numberBlock:
		return e.strings.NumberList
	case taskBlock:
		return e.strings.TaskList
	case quoteBlock:
		return e.strings.Quote
	case codeBlock:
		if lang := strings.TrimSpace(b.lang); lang != "" {
			return e.strings.CodeBlock + " " + lang
		}
		return e.strings.CodeBlock
	case tableBlock:
		return e.strings.Table
	case rawBlock:
		return e.strings.Raw
	case imageBlock:
		return e.strings.Image
	case mathBlock:
		return e.strings.Formula
	case calloutBlock:
		return e.strings.Callout
	case footnoteBlock:
		return e.strings.Foot + " " + b.id
	case hrBlock:
		return e.strings.Separator
	case htmlBlock:
		return e.strings.HTML
	}
	return e.strings.Paragraph
}

// blockPosition describes a block's place in the document.
func (e *Editor) blockPosition(b *block) string {
	return "第 " + itoa(e.visiblePosition(b)) + " 块，共 " + itoa(e.visibleCount()) + " 块"
}

func (e *Editor) visibleCount() int {
	n := 0
	for _, b := range e.blocks {
		if !b.hidden {
			n++
		}
	}
	return n
}

func (e *Editor) visiblePosition(b *block) int {
	n := 1
	for _, x := range e.blocks {
		if x == b {
			return n
		}
		if !x.hidden {
			n++
		}
	}
	return n
}

// blockDescription is the description assistive technology reads after the
// name of a block that is not an editable text field.
func (e *Editor) blockDescription(b *block) string {
	switch b.kind {
	case imageBlock:
		if b.alt != "" {
			return b.alt + "，" + b.ref
		}
		return b.ref
	case mathBlock:
		return strings.TrimSpace(b.tex)
	case calloutBlock:
		if b.title != "" {
			return b.title
		}
		return b.callout
	case tableBlock:
		if b.table != nil {
			return itoa(len(b.table.rows)+1) + " " + e.strings.TableRow + " " +
				itoa(len(b.table.header)) + " " + e.strings.TableCol
		}
	case codeBlock:
		if b.rich != nil && strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") {
			return mermaidDescription(b.rich.String())
		}
	}
	return ""
}

// blockRole is the role of a block that has no editable text.
func (e *Editor) blockRole(b *block) ui.Role {
	switch b.kind {
	case imageBlock, mathBlock:
		return ui.RoleImage
	}
	return ui.RoleGroup
}

// mermaidDescription names a diagram for assistive technology.
func mermaidDescription(src string) string {
	if s := mermaidSummary(src); s != "" {
		return s
	}
	return strings.TrimSpace(strings.SplitN(strings.TrimSpace(src), "\n", 2)[0])
}

// mermaidRenderable reports whether the pure-Go renderer can paint the
// diagram: always for sequences and mindmaps, and for flowcharts, which the
// scene draws first, when it cannot parse them.
func mermaidRenderable(src string) bool {
	switch strings.ToLower(mermaidKind(src)) {
	case "flowchart", "graph", "sequencediagram", "mindmap":
		return true
	}
	return false
}

// navBlock moves the keyboard focus to the block dir away (-1 up, +1 down),
// clamping at the ends. The next frame focuses the new block.
func (e *Editor) navBlock(dir int) bool {
	if len(e.blocks) == 0 {
		return true
	}
	idx := e.indexOf(e.focus)
	next := e.nextVisible(idx+dir, dir)
	if next < 0 {
		return true
	}
	target := e.blocks[next]
	e.cross = nil
	e.focus = target
	e.focusWanted = target
	e.revealBlock(target)
	if target.rich != nil && !e.renderedBlock(target) {
		if dir < 0 {
			target.rich.caret = len(target.rich.text)
		} else {
			target.rich.caret = 0
		}
		target.rich.anchor = target.rich.caret
		target.rich.syncTyping()
		target.rich.wantFocus = true
	}
	return true
}

// nextVisible returns the next block from index from in direction dir that is
// shown, or -1.
func (e *Editor) nextVisible(from, dir int) int {
	for i := from; i >= 0 && i < len(e.blocks); i += dir {
		if !e.blocks[i].hidden {
			return i
		}
	}
	return -1
}

// renderedBlock reports whether a block draws something other than its text
// field, so keyboard navigation focuses the rendered element instead.
func (e *Editor) renderedBlock(b *block) bool {
	switch b.kind {
	case htmlBlock:
		return true
	case mathBlock:
		return !b.mediaEdit && strings.TrimSpace(b.tex) != ""
	case codeBlock:
		return !b.mediaEdit && strings.EqualFold(strings.TrimSpace(b.lang), "mermaid") &&
			mermaidDrawable(b.rich.String())
	}
	return false
}

// applyShortcut changes the focused block's kind for the Ctrl+Shift keys.
func (e *Editor) applyShortcut(name string) bool {
	b := e.focus
	if b == nil {
		return false
	}
	switch name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		e.setKind(headingBlock, int(name[1]-'0'))
	case "para":
		e.setKind(paraBlock, 0)
	case "bullet":
		e.setKind(bulletBlock, 0)
	case "number":
		e.setKind(numberBlock, 0)
	case "task":
		e.setKind(taskBlock, 0)
	case "quote":
		e.setKind(quoteBlock, 0)
	default:
		return false
	}
	e.announce("已设为" + e.blockLabel(b))
	return true
}

func itoa(n int) string {
	if n <= 0 {
		return "1"
	}
	return strconv.Itoa(n)
}
