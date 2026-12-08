# mdedit

A reusable, self-drawn WYSIWYG Markdown editor for mygo.

It does **not** use `ui/richtext` or `ui/markdown`: the block model, inline
styles, text layout, caret, selection, IME hookup, undo, HTML/CSS rendering,
clipboard conversion, math/Mermaid fallbacks and Markdown serialization all
live in this module. mygo supplies the primitives only: `ui.TextInputClient`,
`ui.TextLayout`, `Painter`, `HandleInput`, `HandleTextInput` and the
accessibility tree.

![mdedit](demo.png)

HTML/CSS 白名单与样式表：

![HTML/CSS](html.png)

Callout 与脚注：

![Callout / footnote](callout.png)

代码词法高亮：

![Code highlight](code.png)

源码视图：

![Source view](source.png)

Mermaid：flowchart 与 class/state/pie 等都由 f1sherb0y 原生矢量绘制（含中文标签），
sequence/mindmap 自绘：

![Mermaid native](testdata/mermaid-native.png)

自绘 mindmap：

![Mindmap](testdata/mindmap.png)

## Use

```go
ed := mdedit.New(mdedit.Options{
    Markdown: body,
    Host:     host, // optional: links, images, optional math/Mermaid renderers
    OnChange: func() { dirty = true },
})

// In a view:
ui.Column(c).Fill().Children(func() {
    ed.Toolbar(c)
    ed.View(c)
})

// Save:
body = ed.Markdown()
```

`Editor` owns its document and is safe to keep across frames. Multiple editors
can coexist; there is no package-level state.

## Features

### Blocks

Heading 1–6 (ATX and setext), paragraph, bullet/numbered/task list (nested
items are children of their parent item), quote, fenced code with language,
table, image, display math, Mermaid, callout, footnote definition, horizontal
rule, raw fallback and rendered HTML. A block lays out at the editor's own
width — what the frame before drew it at — not the window's, so an editor inside
a split wraps its text where it is drawn. Quotes, callouts and footnotes own a
recursive block tree, so lists, code fences, tables and nested quotes inside
them render natively. Tables keep alignment; right-click a cell to insert/delete
rows or columns, change column alignment or width (view-only, since Markdown
tables do not encode widths) and delete the table. Text, code, images, Mermaid,
math, HTML and rules also have block menus: copy Markdown/source, edit diagram
or formula source, save a Mermaid diagram as an SVG image, move the block, or
delete it. Flowchart labels with parentheses are quoted before the scene draws
them, on screen and as SVG, so `A[HTTP(S)]` renders instead of failing as an
unclosed shape. Cells render inline
Markdown until clicked for editing.

### Large documents

A document is drawn block by block around the viewport: the blocks from a screen
above it to two below are built and shaped, and the rest are spacers whose
height is what the block was drawn at before — or, for a block never drawn, a
guess from its text at the block's font. A block far from the viewport keeps no
shaped text, and a run of skipped blocks costs one spacer rather than a box each,
so what a document costs is what fits on the screen, not what it holds:

| Markdown | Blocks | Heap with the editor open |
| --- | --- | --- |
| 100 KB | 1218 | 4.7 MB |
| 200 KB | 2429 | 6.9 MB |
| 400 KB | 4858 | 11.6 MB |
| 800 KB | 9702 | 20.9 MB |

A frame costs 2.4–2.8 MB whatever the document's size. What still grows with a
document is its text and one pointer per rune to the formatting record its run
shares (`attrs []*attr` in `text.go`); before both, opening a 200 KB document
took 101.5 MB in all. Scrolling a document end to end stays bounded the same
way: it is the shaping that is dropped, and a block shapes again when it comes
back.

### Typing in the rendered mode

The document is edited as it is rendered, and the Markdown that structures it
is typed at it: `# ` at the start of a paragraph makes a heading, `- ` a
bullet, `1. ` a numbered item, `> ` a quote and a fence (` ``` ` or `~~~`) a
code block — the markers become the block instead of staying as text (a
paragraph left reading `# 标题` would reopen as a heading). A fence becomes a
block when a space or Enter follows it, as md-edit reads it: "```go" plus a
space or Enter opens a code block whose language is go, and a bare fence opens
one with no language. Enter at the end of a list item starts the
next item of the same kind, and Enter on an empty one leaves the list; in a
quote Enter starts another `> ` line, and an empty quote is left with Enter or
Backspace at its start. Tab indents a list item under the one above it and
Shift+Tab takes it back out (elsewhere Tab still moves between controls), while
in a table Tab and Shift+Tab move between cells, adding a row after the last
one. Down/Up at the first or last line move to the block above or below (Alt+↑/↓
works from any block), a second press selects the word under the pointer and a
third the whole block, a press-and-drag selects across blocks, and a picture's
bottom-right grip sets how wide it is drawn (view only: Markdown has no image
width). Ctrl+B / Ctrl+I / Ctrl+Shift+Q format a cross-block selection as they do
a selection inside one block.

Inline spans fold the same way as they are typed: `**粗**` leaves a bold run,
`*斜*` an italic one, `***both***` both, `~~删~~` a struck one and `` `码` `` a
code span, with the markers gone and the caret where its content ends.
`[文档](https://x.dev)` becomes the linked label, `$x^2$` the inline math it
draws, and `_斜_` / `__粗__` fold at word boundaries, so `file_name_here` keeps
its underscores. Every complete span in the block folds, so text that arrives at
once — a paste, an input method's commit, a fast keyboard — reads as the
formatting it names; a span the caret or the selection is inside stays as it is,
for the source view to edit. Markers with a space inside them stay literal
(`2 * 3 * 4` is prose, as in Markdown), and one undo removes text and folding
together. Ctrl+B, Ctrl+I, Ctrl+U, Ctrl+` and Ctrl+Shift+7/8/9/0/Q format a
selection, or set what is typed next when there is none; Markdown has no
underline, so Ctrl+U keeps it in the run and writes `<u>…</u>`.

### Inline

Bold, italic (including `***both***`), strikethrough, inline code with any
backtick-run length, links and images (optional titles kept), **reference
links** (`[text][label]`, `[label][]`, `[label]`), **autolinks**
(`<https://…>`, `<mailto:…>`), HTML entities, underline (Markdown's inline
`<u>…</u>`), footnote references, inline images and inline math. Code spans may
contain backticks and line breaks; fenced code uses matching fence lengths and
grows its fence when content contains backticks. Underline round-trips as
`<u>` and is produced by RTF paste.

### HTML and CSS

HTML blocks are parsed with `golang.org/x/net/html` into a semantic tree and
drawn with native elements. The original HTML stays in the block for Markdown
round-trip.

- **Inline whitelist**: `a`, `strong`, `b`, `em`, `i`, `u`, `ins`, `mark`,
  `del`, `s`, `strike`, `code`, `kbd`, `samp`, `tt`, `sup`, `sub`, `small`,
  `abbr`, `dfn`, `cite`, `var`, `q`, `span`, `time`.
- **Block whitelist**: `p`, `div`, `section`, `article`, `aside`, `header`,
  `footer`, `main`, `nav`, `address`, `fieldset`, `hgroup`, `center`,
  headings, `blockquote`, `pre`, `ul`/`ol`/`li`, `dl`/`dt`/`dd`,
  `table`/`thead`/`tbody`/`tfoot`/`tr`/`td`/`th`/`caption`, `figure`/
  `figcaption`, `details`/`summary`, `hr`, `img`, `br`.
- **CSS**: `<style>` elements and inline `style` attributes. Selectors support
  tags, `.classes`, `#ids`, compounds and descendant/child combinators with
  CSS specificity. The property whitelist is `color`, `background-color`,
  `background` (color), `font-size`, `font-weight`, `font-style`,
  `font-family` (monospace), `text-decoration`/`text-decoration-line`,
  `text-align`, `display: none` and the `font` shorthand. Lengths accept
  px/pt/em/rem/% and the common keywords; colors accept names, `#rgb[a]`,
  `#rrggbb[aa]`, `rgb[a]()` and `currentColor`.
- Stylesheets are merged across HTML blocks in document order, so a `<style>`
  in one block styles markup in another. A block holding only `<style>` shows
  a "CSS 样式表 · N 条规则" chip instead of leaking CSS into the document.
- Scripts, embedded content, form controls and `on*` attributes are dropped;
  `javascript:`/`data:` URLs are never opened. Unknown or unsafe markup falls
  back to a raw source box rather than being guessed at. HTML comments and
  link reference definitions stay in the source but are not drawn.

### Math and Mermaid

A host implementation wins when present:

```go
type MathHost interface { RenderMath(ctx context.Context, tex string, size float32) (image.Image, error) }
type MermaidHost interface { RenderMermaid(ctx context.Context, src string) (image.Image, error) }
```

Without a host, pure-Go renderers draw Mermaid (math, flowcharts and sequence
diagrams are self-contained):

- **Math**: a useful TeX subset — rows/groups, `\frac`, `\sqrt`, sup/sub and
  primes, `\sum`/`\prod`/`\int` with limits, `\lim`/`\max`-style operators,
  `\left…\right`, `\overline`/`\underline`, `\hat`/`\bar`/`\vec`/`\tilde` and
  the other accents, `\binom`, matrices (`matrix`, `pmatrix`, `bmatrix`,
  `Bmatrix`, `vmatrix`, `Vmatrix`, `cases`, `aligned`, `array`),
  `\text`/`\mathrm`/`\mathbf`/`\mathit`/`\mathsf`/`\mathtt`/`\operatorname`,
  spacing, line breaks, Greek letters and common operators/symbols. Unknown
  commands show their name. Inline math is painted in the text run; display
  math in a block.

  Inline math is set in text style and display math in display style: an inline
  fraction's parts are script-sized and a big operator keeps its limits beside
  it, so a formula in a sentence does not lift the line, while a display block
  stacks the limits above and below.

  Text is shaped, not guessed: single Latin letters and lowercase Greek are
  italic variables, digits and function names upright, and every atom is
  measured by the system's text engine (`mathfont.go`), so a fraction's bar,
  a superscript and the glyphs beside them line up. Rules (fraction bars,
  `\bar`, `\overline`) and geometry (stretchy delimiters, the radical, accents,
  matrix brackets) are drawn as paths that grow with their content, instead of
  scaling a glyph. Spaces between atoms follow TeX's classes: thin around
  operators and punctuation, medium around binary operators, thick around
  relations. Layout is cached per formula and size, and `mathIntrinsicSize`
  returns the same box that painting uses, so a formula always fits the space
  reserved for it.
- **Mermaid**: `flowchart`/`graph`, `classDiagram`, `stateDiagram-v2`,
  `erDiagram`, `requirementDiagram`, `architecture-beta`, `gantt`,
  `xychart-beta`, `journey`, `gitGraph`, `pie`, `quadrantChart`, `radar-beta`,
  `sankey-beta`, `packet-beta`, `timeline`, `treemap-beta`, `treeView`,
  `cynefin` and `info` are native vector drawings from
  [f1sherb0y/mermaid-go](https://github.com/f1sherb0y/mermaid-go)'s scene model,
  painted into mygo's `Painter` (paths, text, groups, shadows) with
  CJK-capable text — the engine the **导出 SVG** saves, so a flowchart looks the
  same in the editor and in the file. A flowchart the scene cannot parse falls
  back to the self-contained renderer, which also paints `sequenceDiagram` and
  `mindmap`. `kanban`, `block-beta`, `C4Context`, `C4Container`,
  `zenuml`, C4 Component and unknown types show their source.
  `Options.MermaidFont` / `MermaidBoldFont` provide TTF/TTC files; otherwise a
  system CJK family is found automatically.

Both rendered forms offer **改源码** to edit the source and **渲染** to render
it again. Host rendering is also available for the block forms.

### Clipboard

- Copy/cut writes RTF, HTML and plain text (`writeRichClipboard`).
- Paste prefers HTML, then **RTF** (`text/rtf`, as TextEdit, Pages, WordPad and
  Word copy it), then plain text; clipboard image files go through
  `ImageSaveHost.SaveImage` and become image blocks.
- The self-contained RTF reader handles groups, character formatting
  (bold/italic/underline/strike), Windows-1252 and Unicode escapes, lists,
  hyperlink fields, tables as pipe text and paragraph breaks. Fonts, sizes and
  colors are ignored; the package-level `rtfToMarkdown`/`rtfPlainText`
  functions are used by paste and the tests.

### Editing

- Typing, IME composition, caret, selection by pointer drag and Shift+arrows,
  Home/End, Backspace/Delete, copy/cut/paste, undo/redo, Ctrl+B/I,
  Ctrl+Z/Y/Shift+Z, backspace-at-start block merge.
- Cross-block selection: Ctrl+A, Shift+↑/↓/←/→ at block edges, Shift+click;
  copy/cut/delete/type across blocks.
- Block ordering: toolbar ↑/↓, Alt+↑/↓ or the block context menu's 上移/下移.
- The source view uses mygo's native TextArea: typing, selection, IME, scrolling
  and the system context menu; Apply/Cancel buttons switch back.
- Undo/redo covers block-local edits plus structural operations (move, add,
  split, merge, kind/style change, cross-block delete, paste) via document
  snapshots.
- Source view: `ToggleSource()` / `ApplySource()`; caret and selection map
  exactly to source and back (`SourceOffset`/`BlockAtSource`), including hidden
  inline markers, nested container prefixes and code/math bodies. In source
  view Ctrl+Enter applies and Esc cancels.
- Table cells show formatted Markdown (bold, italic, code, links, images)
  when they are not focused; clicking a cell swaps in the Markdown source
  editor for that cell.
- Every top-level block shows a **block anchor** (`⠿`) in the left margin:
  dragging it reorders the block, dropping it above or below another block's
  middle. Nested blocks (inside quotes, callouts, footnotes) get none.
- **Ctrl+Enter** (or the toolbar's `＋文`, or the block menu's
  *在下方插入段落*) inserts a new empty paragraph **after the block the caret
  is in**, inside that block's container. The caret's block is left whole —
  unlike Enter, which splits it.

### Accessibility and keyboard

- The editor is a **main landmark** described with its navigation keys; blocks
  live in a labelled document.
- Each block exposes an accessible name (`标题 2`, `正文`, `代码块 go`,
  `表格`, `公式`, …) and a description with its position (`第 3 块，共 12 块`).
  Headings are `RoleHeading` with their `Level`, so heading navigation works
  while they stay editable. Tables expose `RoleTable` with row/column counts,
  `RoleRow`, and labelled header/data text fields. Images, rendered formulas
  and diagrams are `RoleImage` with alt/summary descriptions. Separators and
  callouts have their own roles and labels.
- Actions announce themselves to screen readers through `Context.Announce`:
  undo/redo, cut/copy/paste, block move/insert, kind changes, table row/column
  changes, task completion, source view switching and image save failures.
- Keyboard: **Alt+↑/↓** moves the focus between blocks (including images,
  rules, math and diagrams); **Ctrl+Shift+1–6** sets heading level,
  **Ctrl+Shift+7/8/9** bullet/numbered/task, **Ctrl+Shift+0** paragraph,
  **Ctrl+Shift+Q** quote; **Ctrl+Enter** inserts a paragraph after the caret's
  block; **Ctrl+Enter/Esc** apply/cancel source view. Every
  editable block and static block shows a focus ring. Toolbar buttons expose
  `KeyShortcuts` and descriptions.

### Theme, i18n and hosts

- `Options.Theme`: body/mono fonts and H1–H6 sizes; colors come from mygo.
- `Options.Strings`: toolbar/source labels **and** accessibility labels
  (heading, table, image, formula, Mermaid, separators, edit/render toggles,
  etc.); zero fields fall back to Chinese.
- `Host.OpenLink`, `ImageHost.LoadImage`, `ImageSaveHost.SaveImage`; optional
  `MathHost`/`MermaidHost` override the pure-Go renderers. Bitmaps are cached
  by reference.
- `Options.ThemeJSON` / `Options.StringsJSON` load JSON/JSONC themes and
  language packs at construction; `ApplyThemeJSON` / `ApplyStringsJSON` merge
  them later. Missing fields inherit the defaults; bad values return an error
  without touching the editor.
- `Options.MermaidFont` / `MermaidBoldFont` name TTF/TTC files for Mermaid
  labels; by default a system CJK family is found automatically.
- `ExportHTML()` / `ExportHTMLFragment()` produce a standalone, sanitized
  HTML document (inline formatting, nested lists/quotes/callouts, tables,
  code, math and Mermaid, footnotes). **Formulas and Mermaid diagrams are drawn
  into the page as pictures**: display formulas and inline formulas are
  rasterized to PNG data URLs at 2× scale (inline ones at the page's text size,
  lowered by `vertical-align` so they sit on the text baseline, with the
  fallback text as `alt`). Both kinds are sized in CSS pixels, so a browser does
  not show the 2× rendering at twice its size, and Mermaid diagrams become
  inline SVG. The export has no scripts, so a `<pre>` of the source would be all
  a reader saw. A
  formula that cannot be drawn falls back to `<code class="math">$…$</code>`, a
  diagram that cannot be rendered falls back to its escaped source, and empty
  code/math blocks are skipped instead of exporting blank bars.
- `State()` / `RestoreState()` plus `MarshalState`/`UnmarshalState` and
  `SaveStateFile`/`LoadStateFile` persist the document, scroll offset, focus,
  selection and source-view mode for host-managed sessions.
- `SetWidth(w)` tells the editor how wide its area is, for an app that puts it
  in a split beside a sidebar: blocks lay their text out at that width on the
  very first frame, instead of at the width the frame before drew them at. Call
  it each frame with the pane's width, or leave it at zero to measure.

## Architecture

| File | What |
|---|---|
| `text.go` | one editable rich-text surface: `ui.TextInputClient`, layout, painting, runs, alignment, accessible labels |
| `inline.go` | inline Markdown parse/serialize (`<u>`, reference links, entities, titles) |
| `block.go` | block tree and parser/serializer: quote/callout/footnote children, nested list items |
| `editor.go` | `Editor`, toolbar, block tree rendering, formatted table cells, public API, announcements, keyboard navigation |
| `table.go` | table model |
| `html.go` | HTML parse into a semantic tree, plain text, URL safety |
| `css.go` | conservative CSS parser: selectors, specificity, colors, lengths, whitelisted properties |
| `htmlrender.go` | HTML/CSS → native mygo elements (rich runs, lists, tables, images, details) |
| `export.go` | standalone HTML export / fragment |
| `state.go` | JSON editor state, session file save/load |
| `theme_json.go`, `i18n_json.go` | JSON/JSONC theme and language-pack import |
| `rtf.go` | self-contained RTF → Markdown/plain text reader |
| `mathdraw.go` | pure-Go TeX subset parser, symbol tables, Unicode fallback |
| `mathfont.go` | shaped math runs and ink metrics, cached by text, size and style |
| `mathlayout.go` | TeX boxes: atoms, spacing classes, scripts, fractions, matrices, drawn delimiters |
| `mathpaint.go` | layout cache, `paintMath` and `mathIntrinsicSize` |
| `mermaiddraw.go` | pure-Go flowchart/sequence parser, layout and painter; flowcharts fall back to it |
| `mermaidmind.go` | pure-Go indentation mindmap parser, tree layout and painter |
| `mermaidscene.go` | f1sherb0y scene → mygo native paths/text/groups; font registration |
| `highlight.go` | dependency-free lexical code highlighting |
| `sourcemap.go` | exact leaf ↔ Markdown source offsets through every marker/prefix |
| `clipboard.go` | HTML/RTF/plain/image clipboard conversion |
| `theme.go`, `i18n.go` | typography and strings |
| `cmd/demo` | a window that embeds the editor |
| `cmd/shot` | headless PNG renderer used for the screenshots |

## Run

```powershell
$env:CGO_ENABLED = "0"
go run ./cmd/demo
go run ./cmd/demo -file "D:\Rust\labs\ddiary\data\documents\减内脏脂肪正确思路.md"
go run ./cmd/shot -file testdata/parity.md -out html.png -width 1000 -height 700
go test ./...
```

`cmd/shot` draws the same `Toolbar`/`View` in `ui.NewTester` and writes its
image, so screenshots need no window server. `testdata/test.md` is a
700-line stress document; `TestComprehensiveDocument` renders it headlessly
and checks that comments/link definitions stay hidden, reference links and
autolinks resolve, entities render, and math/Mermaid paint.

## Limits (current)

- **HTML/CSS** is a rendering whitelist, not a browser: no external
  stylesheets, flex/grid/positioning, animations, URL-loading CSS, colspan/
  rowspan or forms. Pseudo-classes, attribute selectors and `@media` are
  ignored; unsupported markup falls back to source text.
- Quotes, callouts and footnotes are recursive block trees; nested list items
  are children of their parent item. A list item's continuation code block or
  indented paragraph is still parsed as a following sibling rather than a
  child, so it is not indented inside the item.
- Table cells render inline Markdown while unfocused; clicking one shows its
  Markdown source in a text field. `<br>`/inline HTML inside a cell is not
  parsed, and cells have no colspan/rowspan.
- Markdown extensions that are not implemented stay literal: definition lists,
  `^superscript^`/`~subscript~`, emoji shortcodes, and inline HTML other than
  `<u>` (such paragraphs fall back to a raw source box).
- **Math** is a TeX subset, not a full TeX engine: it has no `\over`/`\atop`,
  no `\color`, `\tag`, `\label`, `\phantom`, `\hspace` or `\begin{...}` beyond
  the matrix family, cases and the alignment environments; those degrade to
  their names or source.
- **Mermaid** flowcharts, sequence diagrams, mindmaps and the f1sherb0y scene
  types are native vector; `kanban`, `block-beta`, C4 Context/Container,
  `zenuml`, C4 Component and unknown types show source. Flowcharts are drawn by
  the scene unless it cannot parse them; either way they sit in a block of at
  most 680×480 DIPs, so a large diagram is scaled down on screen while **导出
  SVG** keeps it full size. The native scene paints
  paths/text/groups and approximates shadows; blur, blend modes and clip paths
  are not reproduced.
- **RTF** reading covers formatting, lists, links, tables, Windows-1252 and
  Unicode; writing covers bold/italic/underline/strike, hyperlinks and
  Unicode. Fonts, sizes, colors and alignment are ignored when reading and not
  emitted when writing.
- Cross-block selection still leaves table and image blocks out of the
  highlight; there is no find/replace.
- Code highlighting is lexical, not tree-sitter. Footnotes render definitions
  and superscript references but do not scroll-link or back-reference.
- Undo does not cover table row/column edits or view-only state (table widths,
  scroll). HTML blocks are read-only except through the source view.
- Accessibility is built on mygo's tree: HTML paragraphs are read-only labelled
  text nodes, and links inside them are not separate link nodes. The painted
  text of a block is exposed as the text field's value.

See [the parity table](../docs/mdedit-parity.md) for the item-by-item status.

