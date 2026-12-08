package mdedit

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAccessibleDocumentStructure(t *testing.T) {
	ed := New(Options{Markdown: "# Title\n\nBody text\n\n- one\n- two"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()

	all := tt.AccessAll()
	if _, ok := tt.AccessByRole(ui.RoleMain, ""); !ok {
		t.Fatalf("no main landmark: %+v", all)
	}
	h, ok := tt.AccessByRole(ui.RoleHeading, "标题 1")
	if !ok || h.Level != 1 || h.Value != "Title" {
		t.Fatalf("heading = %+v, %v", h, ok)
	}
	p, ok := tt.AccessByRole(ui.RoleTextField, "正文")
	if !ok || p.Value != "Body text" || p.ReadOnly {
		t.Fatalf("paragraph field = %+v, %v", p, ok)
	}
	if p.Description == "" {
		t.Fatal("paragraph has no position description")
	}
	var focusable int
	for _, a := range all {
		if a.Focusable {
			focusable++
		}
	}
	if focusable < 3 {
		t.Fatalf("focusable elements = %d, all = %+v", focusable, all)
	}
}

func TestAccessibleTable(t *testing.T) {
	ed := New(Options{Markdown: "| A | B |\n| --- | --- |\n| 1 | 2 |"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()
	table, ok := tt.AccessByRole(ui.RoleTable, "表格")
	if !ok {
		t.Fatalf("no table: %+v", tt.AccessAll())
	}
	if table.RowCount != 2 || table.ColumnCount != 2 {
		t.Fatalf("table = %+v", table)
	}
	head, ok := tt.AccessByRole(ui.RoleColumnHeader, "A")
	if !ok {
		t.Fatalf("header cell = %+v, %v", head, ok)
	}
	cell, ok := tt.AccessByRole(ui.RoleCell, "2")
	if !ok {
		t.Fatalf("data cell = %+v, %v", cell, ok)
	}
	// Clicking a formatted cell switches it to the source editor.
	if err := tt.Click("2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleTextField, "单元格 第1行 第2列"); !ok || a.Value != "2" {
		t.Fatalf("focused cell = %+v, %v", a, ok)
	}
	var row ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRow && a.RowIndex == 2 {
			row = a
		}
	}
	if row.Role != ui.RoleRow {
		t.Fatalf("no second row: %+v", tt.AccessAll())
	}
}

func TestAccessibleMediaAndRule(t *testing.T) {
	ed := New(Options{Markdown: "![logo](pic.png)\n\n---\n\n```go\nx := 1\n```"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleImage, "logo"); !ok || a.Description != "pic.png" {
		t.Fatalf("image = %+v, %v", a, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleSeparator, "分隔线"); !ok {
		t.Fatalf("no separator: %+v", tt.AccessAll())
	}
	code, ok := tt.AccessByRole(ui.RoleTextField, "代码块 go")
	if !ok || code.Value != "x := 1" {
		t.Fatalf("code = %+v, %v", code, ok)
	}
}

func TestKeyboardBlockNavigation(t *testing.T) {
	ed := New(Options{Markdown: "# Title\n\nBody text\n\n- item"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()
	r, ok := tt.Find("正文")
	if !ok {
		t.Fatalf("paragraph not laid out: %v", tt.Texts())
	}
	tt.ClickAt(r.X+8, r.Y+8)
	tt.Frame()
	if ed.focus != ed.blocks[1] {
		t.Fatalf("focus = %v", ed.blockLabel(ed.focus))
	}
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Frame()
	if ed.focus != ed.blocks[2] {
		t.Fatalf("Alt+Down focus = %v", ed.blockLabel(ed.focus))
	}
	tt.Key(ui.Alt, ui.KeyUp)
	tt.Frame()
	if ed.focus != ed.blocks[1] {
		t.Fatalf("Alt+Up focus = %v", ed.blockLabel(ed.focus))
	}
}

func TestKeyboardNavReachesRenderedMedia(t *testing.T) {
	ed := New(Options{Markdown: "text\n\n$$\nE = mc^2\n$$\n\n![a](p.png)"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 700)
	tt.Frame()
	r, ok := tt.Find("正文")
	if !ok {
		t.Fatalf("paragraph not laid out: %v", tt.Texts())
	}
	tt.ClickAt(r.X+8, r.Y+8)
	tt.Frame()
	if ed.focus != ed.blocks[0] {
		t.Fatalf("focus = %v", ed.blockLabel(ed.focus))
	}
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Frame()
	if ed.focus != ed.blocks[1] {
		t.Fatalf("formula not focused: %v", ed.blockLabel(ed.focus))
	}
	if a, ok := tt.AccessByRole(ui.RoleImage, "公式"); !ok || !a.Focused {
		t.Fatalf("formula access = %+v, %v", a, ok)
	}
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Frame()
	if ed.focus != ed.blocks[2] {
		t.Fatalf("image not focused: %v", ed.blockLabel(ed.focus))
	}
}

func TestKeyboardFormatShortcuts(t *testing.T) {
	ed := New(Options{Markdown: "Body text"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	r, _ := tt.Find("正文")
	tt.ClickAt(r.X+8, r.Y+8)
	tt.Frame()

	tt.Key(ui.Cmd|ui.Shift, ui.Key1)
	tt.Frame()
	if ed.blocks[0].kind != headingBlock || ed.blocks[0].level != 1 {
		t.Fatalf("block = %+v", ed.blocks[0])
	}
	if got := tt.Announcements(); !slices.Contains(got, "已设为标题 1") {
		t.Fatalf("announcements = %q", got)
	}

	tt.Key(ui.Cmd|ui.Shift, ui.Key9)
	tt.Frame()
	if ed.blocks[0].kind != taskBlock {
		t.Fatalf("block = %+v", ed.blocks[0])
	}

	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if ed.blocks[0].kind != headingBlock {
		t.Fatalf("undo did not restore the kind: %+v", ed.blocks[0])
	}
}

func TestAnnouncementsForActions(t *testing.T) {
	ed := New(Options{Markdown: "one\n\ntwo"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	ed.focus = ed.blocks[0]
	ed.MoveBlock(1)
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, "块已下移") {
		t.Fatalf("move announcements = %q", got)
	}
	ed.Undo()
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, "已撤销") {
		t.Fatalf("undo announcements = %q", got)
	}
	ed.PasteMarkdown("a\n\nb")
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, "已粘贴 2 个块") {
		t.Fatalf("paste announcements = %q", got)
	}
}

func TestSourceViewAccessible(t *testing.T) {
	ed := New(Options{Markdown: "# T"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	ed.ToggleSource()
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, "已切换到源码视图") {
		t.Fatalf("announcements = %q", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleRegion, "Markdown 源码"); !ok {
		t.Fatalf("no source region: %+v", tt.AccessAll())
	}
	if a, ok := tt.AccessByRole(ui.RoleTextField, "Markdown 源码"); !ok || a.Value != "# T" {
		t.Fatalf("source field = %+v, %v", a, ok)
	}
}

func TestToolbarAccessible(t *testing.T) {
	ed := New(Options{Markdown: "x"})
	tt := ui.NewTester(func(c *ui.Context) {
		ed.Toolbar(c)
		ed.View(c)
	}, 1000, 400)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleToolbar, "格式工具栏"); !ok {
		t.Fatalf("no toolbar: %+v", tt.AccessAll())
	}
	b, ok := tt.AccessByRole(ui.RoleButton, "粗体")
	if !ok || b.KeyShortcuts == "" {
		t.Fatalf("bold button = %+v, %v", b, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "上移当前块"); !ok {
		t.Fatalf("move button missing: %+v", tt.AccessAll())
	}
}
