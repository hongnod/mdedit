package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSelectAllAndReplace(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.ClickAt(60, 50)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("X")
	if got := ed.Markdown(); got != "X" {
		t.Fatalf("markdown = %q", got)
	}
}

func TestBoldTyping(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	tt := ui.NewTester(func(c *ui.Context) {
		ed.Toolbar(c)
		ed.View(c)
	}, 800, 500)
	tt.ClickAt(60, 80)
	tt.Key(ui.Cmd, ui.KeyEnd)
	if err := tt.Click("B"); err != nil {
		t.Fatal(err)
	}
	tt.Type("X")
	if got := ed.Markdown(); !strings.Contains(got, "**X**") {
		t.Fatalf("bold typing = %q", got)
	}
}

func TestEnterSplitsHeading(t *testing.T) {
	ed := New(Options{Markdown: "# H"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.ClickAt(60, 50)
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if len(ed.blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(ed.blocks))
	}
}
