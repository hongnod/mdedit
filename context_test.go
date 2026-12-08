package mdedit

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func menuHas(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestTextBlockContextMenu(t *testing.T) {
	ed := New(Options{Markdown: "Hello **world**"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	r, ok := tt.Find("正文")
	if !ok {
		t.Fatal("text block not found")
	}
	tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
	if !menuHas(tt.Menu(), "复制 Markdown") {
		t.Fatalf("text menu = %q", tt.Menu())
	}
	if !menuHas(tt.Menu(), "删除块") {
		t.Fatalf("text menu has no delete: %q", tt.Menu())
	}
}

func TestImageBlockContextMenu(t *testing.T) {
	ed := New(Options{Markdown: "![示意图](missing.png)"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	if err := tt.RightClick("示意图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHas(tt.Menu(), "复制图片地址") {
		t.Fatalf("image menu = %q", tt.Menu())
	}
}

func TestCodeBlockContextMenu(t *testing.T) {
	ed := New(Options{Markdown: "```go\nfmt.Println(1)\n```"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 800, 400)
	tt.Frame()
	if err := tt.RightClick("代码块"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHas(tt.Menu(), "复制代码") {
		t.Fatalf("code menu = %q", tt.Menu())
	}
}
func TestMermaidBlockContextMenu(t *testing.T) {
	ed := New(Options{Markdown: "```mermaid\ngraph TD; A-->B\n```"})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 500)
	tt.Frame()
	if err := tt.RightClick("Mermaid 图表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHas(tt.Menu(), "编辑图表源码") {
		t.Fatalf("mermaid menu = %q", tt.Menu())
	}
}

type saveHost struct {
	name string
	data []byte
}

func (h *saveHost) OpenLink(string) error { return nil }
func (h *saveHost) SaveFile(_ context.Context, name string, data []byte) error {
	h.name, h.data = name, data
	return nil
}

func TestMermaidSaveSVG(t *testing.T) {
	h := &saveHost{}
	ed := New(Options{Markdown: "```mermaid\ngraph TD; A-->B\n```", Host: h})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 500)
	tt.Frame()
	if err := tt.RightClick("Mermaid 图表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("保存为图片（SVG）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.name != "mermaid.svg" || !strings.Contains(string(h.data), "<svg") {
		t.Fatalf("saved %q (%d bytes)", h.name, len(h.data))
	}
}
func TestMermaidQuoteLabels(t *testing.T) {
	src := "flowchart LR\n  A[HTTP(S) 图片源] --> B[(数据库)]"
	got := mermaidQuoteLabels(src)
	if !strings.Contains(got, `A["HTTP(S) 图片源"]`) {
		t.Fatalf("label not quoted: %q", got)
	}
	if !strings.Contains(got, `B[(数据库)]`) {
		t.Fatalf("cylinder shape changed: %q", got)
	}
	ed := New(Options{})
	svg, err := ed.mermaidSVG(src, false)
	if err != nil || !strings.Contains(svg, "<svg") {
		t.Fatalf("svg export failed: %v", err)
	}
}
