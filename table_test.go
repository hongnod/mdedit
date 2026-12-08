package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTableRowColumnOperations(t *testing.T) {
	tab := parseTable("| A | B |\n| --- | ---: |\n| 1 | 2 |")
	tab.insertRowAt(1)
	if len(tab.rows) != 2 || len(tab.rows[1]) != 2 {
		t.Fatalf("rows = %+v", tab.rows)
	}
	tab.insertColumnAt(1)
	if len(tab.header) != 3 || len(tab.align) != 3 || len(tab.rows[0]) != 3 {
		t.Fatalf("columns = %+v / %+v", tab.header, tab.rows)
	}
	tab.setAlign(1, ":---:")
	tab.removeColumnAt(1)
	tab.removeRowAt(1)
	if len(tab.header) != 2 || len(tab.rows) != 1 || tab.align[0] != "---" {
		t.Fatalf("after remove = %+v / %+v / %+v", tab.header, tab.align, tab.rows)
	}
	tab.removeRowAt(0)
	if len(tab.rows) != 0 {
		t.Fatalf("rows = %+v", tab.rows)
	}
}

func TestTableCellContextMenu(t *testing.T) {
	ed := New(Options{Markdown: "| A | B |\n| --- | --- |\n| 1 | 2 |"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.Frame()
	if err := tt.RightClick("A"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	found := false
	for _, item := range menu {
		if item == "在下方插入行" {
			found = true
		}
	}
	if !found {
		t.Fatalf("table menu = %q", menu)
	}
	if err := tt.ChooseMenuItem("在下方插入行"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := ed.Markdown(); !strings.Contains(got, "|  |  |") {
		t.Fatalf("row not inserted: %q", got)
	}
}

func TestTableCellsRenderInlineMarkdown(t *testing.T) {
	ed := New(Options{Markdown: "| Head |\n| --- |\n| **bold** and `code` |"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleText, "bold and code"); !ok {
		t.Fatalf("formatted cell text missing: %+v", tt.AccessAll())
	}
	// Clicking the cell reveals its Markdown source for editing.
	r, ok := tt.Find("**bold** and `code`")
	if !ok {
		t.Fatalf("cell not found: %v", tt.Texts())
	}
	tt.ClickAt(r.X+5, r.Y+5)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleTextField, "单元格 第1行 第1列")
	if !ok || a.Value != "**bold** and `code`" {
		t.Fatalf("cell editor = %+v, %v", a, ok)
	}
}
