package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSourceViewRoundTrip(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	ed.ToggleSource()
	if !ed.SourceMode() || !strings.Contains(ed.sourceRT.String(), "hello") {
		t.Fatalf("source mode/text = %v %q", ed.SourceMode(), ed.sourceRT.String())
	}
	ed.sourceRT.text = []rune("# 标题\n\n正文 **粗体**")
	ed.sourceRT.attrs = fillAttrs(len(ed.sourceRT.text))
	ed.sourceRT.caret = len(ed.sourceRT.text)
	ed.ApplySource()
	if ed.SourceMode() {
		t.Fatal("still in source mode")
	}
	if got := ed.Markdown(); !strings.Contains(got, "# 标题") || !strings.Contains(got, "**粗体**") {
		t.Fatalf("markdown = %q", got)
	}
}

func TestSourceEditing(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	ed.ToggleSource()
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleTextField, "Markdown 源码")
	if !ok || a.Value != "hello" {
		t.Fatalf("source field = %+v, %v", a, ok)
	}
	r, ok := tt.Find("Markdown 源码")
	if !ok {
		t.Fatal("source field has no rect")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Type("X")
	tt.Frame()
	if !strings.Contains(ed.sourceText, "X") || !strings.Contains(ed.sourceRT.String(), "X") {
		t.Fatalf("source text = %q", ed.sourceText)
	}
}
