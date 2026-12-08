package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMathBlockRendersWithoutHost(t *testing.T) {
	ed := New(Options{Markdown: "$$\n\\frac{1}{2}\n$$"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, "公式")
	if !ok {
		t.Fatalf("no formula image: %+v", tt.AccessAll())
	}
	if !strings.Contains(a.Description, "1/2") {
		t.Fatalf("formula description = %q", a.Description)
	}
	if tt.HasText("frac") {
		t.Fatalf("source shown instead of the formula: %v", tt.Texts())
	}
	// The source stays reachable through the edit toggle.
	if !tt.HasText("改源码") {
		t.Fatalf("no source toggle: %v", tt.Texts())
	}
}

func TestMathBlockSourceToggle(t *testing.T) {
	ed := New(Options{Markdown: "$$\nE = mc^2\n$$"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 500)
	tt.Frame()
	if err := tt.Click("改源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !ed.blocks[0].mediaEdit {
		t.Fatal("source editor not shown")
	}
	if !tt.HasText("E = mc^2") && !tt.HasText("公式") {
		t.Fatalf("source field missing: %v", tt.Texts())
	}
}

func TestMermaidFallbackRenders(t *testing.T) {
	md := "```mermaid\nflowchart TD\n  A[Start] --> B{OK?}\n  B -->|yes| C[Done]\n```"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 600)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表")
	if !ok {
		t.Fatalf("no diagram: %+v", tt.AccessAll())
	}
	if !strings.Contains(a.Description, "flowchart") || !strings.Contains(a.Description, "节点") {
		t.Fatalf("diagram description = %q", a.Description)
	}
	if tt.HasText("flowchart TD") {
		t.Fatalf("source shown instead of the diagram: %v", tt.Texts())
	}
}

func TestMermaidUnsupportedFallsBackToSource(t *testing.T) {
	ed := New(Options{Markdown: "```mermaid\nzenuml\n  A->B: hi\n```"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表"); ok {
		t.Fatal("unsupported diagram rendered")
	}
	if a, ok := tt.AccessByRole(ui.RoleTextField, "代码块 mermaid"); !ok || !strings.Contains(a.Value, "zenuml") {
		t.Fatalf("source field = %+v, %v", a, ok)
	}
}

func TestHTMLStylesheetAppliesAcrossBlocks(t *testing.T) {
	md := "<style>.note { color: #ff0000 }</style>\n\n<p class=\"note\">red</p>"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	if len(ed.blocks) != 2 || ed.blocks[1].kind != htmlBlock {
		t.Fatalf("blocks = %+v", ed.blocks)
	}
	if got := ed.blocks[1].html.nodes[0].style.color; got != ui.RGB(255, 0, 0) {
		t.Fatalf("color = %+v", got)
	}
	// The style-only block names its rules instead of showing CSS source.
	if !tt.HasText("CSS 样式表") || tt.HasText(".note {") {
		t.Fatalf("style block texts = %v", tt.Texts())
	}
}

func TestInlineUnderlineIsNotRaw(t *testing.T) {
	ed := New(Options{Markdown: "a <u>u</u> b"})
	if ed.blocks[0].kind != paraBlock {
		t.Fatalf("kind = %v", ed.blocks[0].kind)
	}
	if got := ed.blocks[0].rich.String(); got != "a u b" {
		t.Fatalf("text = %q", got)
	}
	if !ed.blocks[0].rich.attrs[2].underline {
		t.Fatalf("attrs = %+v", ed.blocks[0].rich.attrs)
	}
}

func TestHTMLImageAltFallback(t *testing.T) {
	ed := New(Options{Markdown: `<p><img src="missing.png" alt="Photo"> caption</p>`})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 300)
	tt.Frame()
	// An inline image without a host renders its alt in the text run.
	if !tt.HasText("Photo") {
		t.Fatalf("alt not shown: %v", tt.Texts())
	}
}
