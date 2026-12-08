package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMermaidSceneTypes(t *testing.T) {
	for _, src := range []string{
		"classDiagram\n class A",
		"stateDiagram-v2\n [*] --> A",
		"erDiagram\n A ||--o{ B : has",
		"pie title Pets\n \"Dogs\": 1",
		"architecture-beta\n service api(server)[API]",
		"gantt\n title A\n Task: 2026-01-01, 2d",
		"treemap-beta\n \"A\": 1",
	} {
		if mermaidSceneType(src) == "" {
			t.Errorf("not native: %q", src)
		}
	}
	for _, src := range []string{
		"mindmap\n root\n   A",
		"kanban\n Todo\n   Task",
		"block-beta\n columns 2",
		"C4Context\n Person(a, \"A\")",
		"zenuml\n A->B: hi",
	} {
		if mermaidSceneType(src) != "" {
			t.Errorf("unexpected native support: %q", src)
		}
	}
}

func TestMermaidSceneArchitectureRenders(t *testing.T) {
	md := "```mermaid\narchitecture-beta\n  service api(server)[API]\n  service db(database)[DB]\n  api:R --> L:db\n```"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 700)
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表")
	if !ok {
		t.Fatalf("architecture not rendered: %+v", tt.AccessAll())
	}
	if !strings.Contains(a.Description, "architecture-beta") {
		t.Fatalf("description = %q", a.Description)
	}
	if tt.HasText("architecture-beta") {
		t.Fatalf("source shown instead of the diagram: %v", tt.Texts())
	}
}

func TestMermaidSceneCJKPieRenders(t *testing.T) {
	md := "```mermaid\npie title 宠物\n  \"狗\": 3\n  \"猫\": 2\n```"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 700)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表"); !ok {
		t.Fatalf("CJK pie not rendered: %+v", tt.AccessAll())
	}
	if tt.HasText("pie title") {
		t.Fatalf("source shown instead of the diagram: %v", tt.Texts())
	}
}

// TestMermaidFlowchartSceneFirst checks that flowcharts are drawn by the
// scene renderer, whose output the SVG export uses too, and that sequences and
// mindmaps keep their own pure-Go renderers.
func TestMermaidFlowchartSceneFirst(t *testing.T) {
	for _, src := range []string{"graph LR\n  A --> B", "flowchart TD\n  A --> B"} {
		if !mermaidSceneFirst(src) {
			t.Errorf("not scene first: %q", src)
		}
	}
	for _, src := range []string{
		"sequenceDiagram\n  A->>B: hi",
		"mindmap\n  root\n    A",
		"pie title X\n  \"a\": 1",
	} {
		if mermaidSceneFirst(src) {
			t.Errorf("unexpectedly scene first: %q", src)
		}
	}
}

// TestMermaidFlowchartSceneQuotesLabels checks that the scene parses a
// flowchart whose labels hold parentheses, as HTTP(S) does, the way the SVG
// export always has.
func TestMermaidFlowchartSceneQuotesLabels(t *testing.T) {
	src := "graph LR\n  A[HTTP(S) 图片源] --> B[同步目录]"
	ed := New(Options{Markdown: ""})
	sc, ok := ed.mermaidScene(src, false)
	if !ok {
		t.Fatalf("flowchart with parentheses did not render")
	}
	svg := sc.SVG()
	for _, want := range []string{"HTTP(S)", "同步目录"} {
		if !strings.Contains(svg, want) {
			t.Errorf("scene has no %q label: %s", want, svg)
		}
	}
}

// TestMermaidFlowchartRenders checks that a flowchart block still paints a
// diagram, and not its source, now that the scene draws it.
func TestMermaidFlowchartRenders(t *testing.T) {
	md := "```mermaid\ngraph LR\n  A[用户] --> B[GPU 桌面界面]\n```"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 900, 700)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表"); !ok {
		t.Fatalf("flowchart not rendered: %+v", tt.AccessAll())
	}
	if tt.HasText("graph LR") {
		t.Fatalf("source shown instead of the diagram: %v", tt.Texts())
	}
}
