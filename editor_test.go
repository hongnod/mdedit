package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownRoundTrip(t *testing.T) {
	md := "# H\n\npara **bold** and `code`\n\n- a\n- b\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\n```go\nx\n```\n\n$$\nE = mc^2\n$$\n"
	ed := New(Options{Markdown: md})
	out := ed.Markdown()
	t.Logf("markdown:\n%s", out)
	for _, want := range []string{"# H", "**bold**", "`code`", "- a", "| a | b |", "```go", "x", "$$"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestInlineRoundTrip(t *testing.T) {
	rs, as := parseInline("a **b** *c* ~~d~~ `e` [f](https://x)", attr{})
	got := markdownInline(rs, as)
	for _, want := range []string{"**b**", "*c*", "~~d~~", "`e`", "[f](https://x)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestTypingInEditor(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 600)
	tt.ClickAt(60, 25)
	tt.Type("X")
	if got := ed.Markdown(); !strings.Contains(got, "X") {
		t.Fatalf("typed text not in document: %q", got)
	}
}

func TestToolbarBold(t *testing.T) {
	ed := New(Options{Markdown: "hello"})
	tt := ui.NewTester(func(c *ui.Context) {
		ed.Toolbar(c)
		ed.View(c)
	}, 900, 600)
	tt.ClickAt(60, 80)
	tt.Key(ui.Cmd, ui.KeyA)
	if err := tt.Click("B"); err != nil {
		t.Fatal(err)
	}
	if got := ed.Markdown(); !strings.Contains(got, "**hello**") {
		t.Fatalf("bold not applied: %q", got)
	}
}

func TestParseKinds(t *testing.T) {
	ed := New(Options{Markdown: "## h\n\n- a\n\n| a |\n| --- |\n| 1 |\n\n```go\nx\n```\n"})
	var kinds []blockKind
	for _, b := range ed.blocks {
		kinds = append(kinds, b.kind)
	}
	want := []blockKind{headingBlock, bulletBlock, tableBlock, codeBlock}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v", kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}
}
