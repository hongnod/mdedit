package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMermaidMindParse(t *testing.T) {
	src := "mindmap\n  root((Root))\n    A[Alpha]\n      A1\n    B(Beta)\n"
	m := parseMermaidMind(src)
	if len(m.nodes) != 4 || m.root == nil {
		t.Fatalf("nodes = %d root = %v", len(m.nodes), m.root)
	}
	if m.root.text != "Root" || m.root.shape != mermaidCircle {
		t.Fatalf("root = %q shape %v", m.root.text, m.root.shape)
	}
	if len(m.root.children) != 2 || m.root.children[0].text != "Alpha" || m.root.children[0].shape != mermaidRect {
		t.Fatalf("children = %+v", m.root.children)
	}
	if len(m.root.children[0].children) != 1 || m.root.children[0].children[0].text != "A1" {
		t.Fatalf("grandchildren = %+v", m.root.children[0].children)
	}
	if m.root.children[1].shape != mermaidRounded || m.root.children[1].text != "Beta" {
		t.Fatalf("beta = %+v", m.root.children[1])
	}
}

func TestMermaidMindLayoutAndPaint(t *testing.T) {
	src := "mindmap\n  root((项目))\n    设计\n      原型\n    实现\n      测试\n"
	m := parseMermaidMind(src)
	m.layout(mermaidBaseSize)
	if m.width <= 0 || m.height <= 0 {
		t.Fatalf("size = %v x %v", m.width, m.height)
	}
	if m.root.y < 0 || m.root.children[0].x <= m.root.x {
		t.Fatalf("layout root=%+v child=%+v", m.root, m.root.children[0])
	}
	if !mermaidPaintOnce(t, src) {
		t.Fatal("paintMermaid returned false for a mindmap")
	}
	if got := mermaidSummary(src); !strings.Contains(got, "mindmap") || !strings.Contains(got, "5 个节点") {
		t.Fatalf("summary = %q", got)
	}
}

func TestMermaidMindRenders(t *testing.T) {
	md := "```mermaid\nmindmap\n  root((项目))\n    设计\n      原型\n    实现\n      测试\n```"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 700)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表")
	if !ok {
		t.Fatalf("mindmap not rendered: %+v", tt.AccessAll())
	}
	if !strings.Contains(a.Description, "mindmap") {
		t.Fatalf("description = %q", a.Description)
	}
	if tt.HasText("mindmap") {
		t.Fatalf("source shown instead of the diagram: %v", tt.Texts())
	}
}
