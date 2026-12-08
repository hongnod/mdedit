package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func mermaidPaintOnce(t *testing.T, src string) bool {
	t.Helper()
	var got bool
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).FillWidth().FillHeight().Draw(func(p *ui.Painter, r ui.Rect) {
			got = paintMermaid(p, src, r, ui.RGB(20, 20, 20), ui.RGB(130, 130, 130), ui.RGB(255, 255, 255), 14)
		})
	}, 900, 600)
	tt.Frame()
	return got
}

func TestMermaidKind(t *testing.T) {
	cases := []struct{ src, want string }{
		{"flowchart TD\n A --> B", "flowchart"},
		{"graph LR\n A --> B", "graph"},
		{"\n\nsequenceDiagram\n A->>B: hi", "sequenceDiagram"},
		{"   \n%% just a comment\n", ""},
		{"", ""},
		{"pie title Pets\n \"Dogs\": 3", "pie"},
		{"classDiagram\n A <|-- B", "classDiagram"},
	}
	for _, c := range cases {
		if got := mermaidKind(c.src); got != c.want {
			t.Errorf("mermaidKind(%q) = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestMermaidSummaryFlowchart(t *testing.T) {
	got := mermaidSummary("flowchart TD\n A[Start] --> B{OK?}\n B -->|yes| C[Done]")
	for _, want := range []string{"flowchart TD", "3 个节点", "2 条连线"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q missing %q", got, want)
		}
	}
}

func TestMermaidSummarySequence(t *testing.T) {
	src := "sequenceDiagram\n participant A as Alice\n participant B as Bob\n A->>B: hi\n B-->>A: yo\n Note over A,B: n"
	got := mermaidSummary(src)
	for _, want := range []string{"sequenceDiagram", "2 个参与者", "2 条消息", "1 条注释"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q missing %q", got, want)
		}
	}
}

func TestMermaidSummaryUnsupported(t *testing.T) {
	if got := mermaidSummary("zenuml\n A->B: hi"); !strings.Contains(got, "zenuml") || !strings.Contains(got, "不支持") {
		t.Errorf("unsupported summary = %q", got)
	}
	if got := mermaidSummary("pie title Pets"); !strings.Contains(got, "pie") || !strings.Contains(got, "图表") {
		t.Errorf("pie summary = %q", got)
	}
	if got := mermaidSummary(""); got != "" {
		t.Errorf("empty summary = %q, want empty", got)
	}
}

func TestMermaidFlowchartParseNodes(t *testing.T) {
	src := "flowchart TD\n" +
		" A[Start] --> B(Process) --> C([Stadium])\n" +
		" D((Circle)) --> E{Diamond}\n" +
		" F[[Sub]] --> G>Flag]\n" +
		" H\n"
	f := parseMermaidFlow(src)
	if len(f.nodes) != 8 {
		t.Fatalf("node count = %d, want 8", len(f.nodes))
	}
	if len(f.edges) != 4 {
		t.Fatalf("edge count = %d, want 4", len(f.edges))
	}
	checks := []struct {
		id    string
		label string
		shape mermaidShape
	}{
		{"A", "Start", mermaidRect},
		{"B", "Process", mermaidRounded},
		{"C", "Stadium", mermaidStadium},
		{"D", "Circle", mermaidCircle},
		{"E", "Diamond", mermaidDiamond},
		{"F", "Sub", mermaidSubroutine},
		{"G", "Flag", mermaidAsym},
		{"H", "H", mermaidRect},
	}
	for _, c := range checks {
		n := f.byID[c.id]
		if n == nil {
			t.Errorf("missing node %q", c.id)
			continue
		}
		if n.label != c.label || n.shape != c.shape {
			t.Errorf("node %q = (%q, %v), want (%q, %v)", c.id, n.label, n.shape, c.label, c.shape)
		}
	}
}

func TestMermaidFlowchartChains(t *testing.T) {
	f := parseMermaidFlow("flowchart LR\n A --> B --> C --> D")
	if f.dir != "LR" {
		t.Errorf("dir = %q, want LR", f.dir)
	}
	if len(f.nodes) != 4 || len(f.edges) != 3 {
		t.Fatalf("nodes/edges = %d/%d, want 4/3", len(f.nodes), len(f.edges))
	}
	for i, e := range f.edges {
		if e.from != i || e.to != i+1 {
			t.Errorf("edge %d = %d->%d, want %d->%d", i, e.from, e.to, i, i+1)
		}
	}
}

func TestMermaidFlowchartEdgeLabels(t *testing.T) {
	src := "flowchart TD\n" +
		" A -->|yes| B\n" +
		" C -- no --> D\n" +
		" E -.->|maybe| F\n" +
		" G ==> H\n" +
		" I --- J\n"
	f := parseMermaidFlow(src)
	if len(f.edges) != 5 {
		t.Fatalf("edge count = %d, want 5", len(f.edges))
	}
	if f.edges[0].label != "yes" {
		t.Errorf("arrow label = %q, want yes", f.edges[0].label)
	}
	if f.edges[1].label != "no" {
		t.Errorf("text label = %q, want no", f.edges[1].label)
	}
	if f.edges[2].label != "maybe" || !f.edges[2].dashed {
		t.Errorf("dashed label = %q dashed=%v, want maybe/true", f.edges[2].label, f.edges[2].dashed)
	}
	if !f.edges[3].thick {
		t.Errorf("==> edge not thick")
	}
	if !f.edges[4].link {
		t.Errorf("--- edge not a plain link")
	}
}

func TestMermaidFlowchartQuotedLabels(t *testing.T) {
	src := "flowchart TD\n A[\"Hello, world\"] --> B{\"Yes?\"}\n C[Plain label] --> D"
	f := parseMermaidFlow(src)
	if n := f.byID["A"]; n == nil || n.label != "Hello, world" {
		t.Errorf("quoted rect label = %+v", n)
	}
	if n := f.byID["B"]; n == nil || n.label != "Yes?" || n.shape != mermaidDiamond {
		t.Errorf("quoted diamond label = %+v", n)
	}
	if n := f.byID["C"]; n == nil || n.label != "Plain label" {
		t.Errorf("plain label = %+v", n)
	}
}

func TestMermaidFlowchartCycle(t *testing.T) {
	src := "flowchart TD\n A --> B\n B --> C\n C --> A\n C --> D"
	f := parseMermaidFlow(src)
	if len(f.nodes) != 4 || len(f.edges) != 4 {
		t.Fatalf("nodes/edges = %d/%d, want 4/4", len(f.nodes), len(f.edges))
	}
	for _, n := range f.nodes {
		if n.layer < 0 || n.layer >= len(f.nodes) {
			t.Errorf("node %q has unbounded layer %d", n.id, n.layer)
		}
	}
	w, h := mermaidIntrinsicSize(src, 1000)
	if !(w > 0) || !(h > 0) {
		t.Fatalf("cycle intrinsic size = %vx%v", w, h)
	}
}

func TestMermaidFlowchartDirectionDimensions(t *testing.T) {
	lr := "flowchart LR\n A --> B --> C --> D"
	td := "flowchart TD\n A --> B --> C --> D"
	wLR, hLR := mermaidIntrinsicSize(lr, 2000)
	wTD, hTD := mermaidIntrinsicSize(td, 2000)
	if !(wLR > hLR) {
		t.Errorf("LR size %vx%v, want wider than tall", wLR, hLR)
	}
	if !(hTD > wTD) {
		t.Errorf("TD size %vx%v, want taller than wide", wTD, hTD)
	}
}

func TestMermaidIntrinsicSizeBounds(t *testing.T) {
	src := "flowchart TD\n A[Start] --> B{OK?}\n B -->|yes| C[Done]"
	for _, maxW := range []float32{1, 40, 120, 1000} {
		w, h := mermaidIntrinsicSize(src, maxW)
		if !(w > 0) || !(h > 0) {
			t.Errorf("maxWidth %v: size %vx%v not positive", maxW, w, h)
		}
		if w > maxW+0.01 {
			t.Errorf("maxWidth %v: width %v exceeds bound", maxW, w)
		}
	}
	if w, h := mermaidIntrinsicSize("", 0); !(w > 0) || !(h > 0) {
		t.Errorf("empty intrinsic size = %vx%v", w, h)
	}
	if w, h := mermaidIntrinsicSize("pie title X", 100); !(w > 0) || !(h > 0) || w > 100.01 {
		t.Errorf("unsupported intrinsic size = %vx%v", w, h)
	}
}

func TestMermaidIntrinsicSizeLongLabels(t *testing.T) {
	short := "flowchart LR\n A --> B"
	long := "flowchart LR\n" +
		" A[This label is deliberately very long and should widen the diagram considerably] -->" +
		" B[Another label that is also quite long for good measure]"
	cjk := "flowchart LR\n A[这是一个非常长的中文节点标签用于测试宽度增长] --> B[另一个也很长的中文标签]"
	ws, _ := mermaidIntrinsicSize(short, 4000)
	wl, _ := mermaidIntrinsicSize(long, 4000)
	wc, _ := mermaidIntrinsicSize(cjk, 4000)
	if wl <= ws {
		t.Errorf("long label width %v not wider than short %v", wl, ws)
	}
	if wc <= ws {
		t.Errorf("CJK label width %v not wider than short %v", wc, ws)
	}
	wb, _ := mermaidIntrinsicSize(long, 220)
	if wb > 220.01 {
		t.Errorf("bounded width = %v, want <= 220", wb)
	}
}

func TestMermaidSequenceParse(t *testing.T) {
	src := "sequenceDiagram\n" +
		" participant A as Alice\n" +
		" actor B as Bob\n" +
		" A->>B: Hello\n" +
		" B-->>A: Hi\n" +
		" Note over A,B: Shared\n" +
		" Note right of B: Right\n" +
		" loop Retry\n" +
		"   A->B: Try\n" +
		"   alt ok\n" +
		"     B-->A: Yes\n" +
		"   else no\n" +
		"     B-->A: No\n" +
		"   end\n" +
		" end\n"
	s := parseMermaidSequence(src)
	if len(s.parts) != 2 {
		t.Fatalf("participant count = %d, want 2", len(s.parts))
	}
	if s.parts[0].label != "Alice" || s.parts[1].label != "Bob" {
		t.Errorf("aliases = %q/%q, want Alice/Bob", s.parts[0].label, s.parts[1].label)
	}
	if got := s.messageCount(); got != 5 {
		t.Errorf("message count = %d, want 5", got)
	}
	if got := s.noteCount(); got != 2 {
		t.Errorf("note count = %d, want 2", got)
	}
	if len(s.events) != 7 {
		t.Fatalf("event count = %d, want 7", len(s.events))
	}
	if s.events[0].dashed || !s.events[1].dashed {
		t.Errorf("arrow dash styles = %v/%v", s.events[0].dashed, s.events[1].dashed)
	}
}

func TestMermaidSequenceFrames(t *testing.T) {
	src := "sequenceDiagram\n participant A\n participant B\n A->>B: Hello\n loop Retry\n A->B: Try\n alt ok\n B-->A: Yes\n else no\n B-->A: No\n end\n end\n"
	s := parseMermaidSequence(src)
	if len(s.frames) != 2 {
		t.Fatalf("frame count = %d, want 2", len(s.frames))
	}
	byTitle := map[string]*mermaidSeqFrame{}
	for _, fr := range s.frames {
		byTitle[fr.title] = fr
	}
	loop, alt := byTitle["Retry"], byTitle["ok"]
	if loop == nil || alt == nil {
		t.Fatalf("frames = %+v", s.frames)
	}
	if loop.depth != 0 || alt.depth != 1 {
		t.Errorf("depths = %d/%d, want 0/1", loop.depth, alt.depth)
	}
	if !(loop.start <= alt.start && alt.end <= loop.end) {
		t.Errorf("nesting loop[%d:%d] alt[%d:%d]", loop.start, loop.end, alt.start, alt.end)
	}
}

func TestMermaidSequenceNotes(t *testing.T) {
	src := "sequenceDiagram\n Note over A: one\n Note left of B: left\n Note right of B: right\n A->>B: hi\n"
	s := parseMermaidSequence(src)
	if len(s.parts) != 2 {
		t.Fatalf("participant count = %d, want 2", len(s.parts))
	}
	if s.events[0].notePos != mermaidNoteOver || s.events[0].from != s.events[0].to {
		t.Errorf("over note = %+v", s.events[0])
	}
	if s.events[1].notePos != mermaidNoteLeft || s.events[1].from != s.events[1].to {
		t.Errorf("left note = %+v", s.events[1])
	}
	if s.events[2].notePos != mermaidNoteRight {
		t.Errorf("right note = %+v", s.events[2])
	}
}

func TestMermaidSequenceUnclosedFrame(t *testing.T) {
	s := parseMermaidSequence("sequenceDiagram\n A->>B: hi\n loop\n A->>B: again")
	if len(s.frames) != 1 {
		t.Fatalf("frame count = %d, want 1", len(s.frames))
	}
	if s.frames[0].end != 2 || s.frames[0].depth != 0 {
		t.Errorf("unclosed frame = %+v", s.frames[0])
	}
}

func TestMermaidPaintFlowchartSmoke(t *testing.T) {
	src := "flowchart TD\n A[Start] --> B{OK?}\n B -->|yes| C[Done]"
	if !mermaidPaintOnce(t, src) {
		t.Fatal("paintMermaid returned false for a supported flowchart")
	}
}

func TestMermaidPaintSequenceSmoke(t *testing.T) {
	src := "sequenceDiagram\n participant A as Alice\n participant B as Bob\n A->>B: Hello\n loop Retry\n B-->>A: Hi\n end\n Note over A,B: shared\n"
	if !mermaidPaintOnce(t, src) {
		t.Fatal("paintMermaid returned false for a supported sequence diagram")
	}
}

func TestMermaidPaintRejects(t *testing.T) {
	for _, src := range []string{"pie title Pets\n \"Dogs\": 3", "", "sequenceDiagram"} {
		if mermaidPaintOnce(t, src) {
			t.Errorf("paintMermaid(%q) = true, want false", src)
		}
	}
}

func TestMermaidMalformedNoPanic(t *testing.T) {
	srcs := []string{
		"flowchart TD\n -->\n --> -->",
		"flowchart TD\n A[foo --> B",
		"flowchart TD\n\n\n",
		"flowchart LR\n A --> ",
		"flowchart TD\n ]]](((",
		"sequenceDiagram\nA->>: hi\n->>B\n",
		"sequenceDiagram\nloop\nend\nend",
		"sequenceDiagram\nNote over : bad\n",
		"flowchart TD\n A[[x] --> B{",
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).FillWidth().FillHeight().Draw(func(p *ui.Painter, r ui.Rect) {
			for _, src := range srcs {
				paintMermaid(p, src, r, ui.RGB(20, 20, 20), ui.RGB(130, 130, 130), ui.RGB(255, 255, 255), 14)
			}
		})
	}, 900, 600)
	tt.Frame()
	for _, src := range srcs {
		if w, h := mermaidIntrinsicSize(src, 200); !(w > 0) || !(h > 0) {
			t.Errorf("intrinsic size of %q = %vx%v", src, w, h)
		}
		_ = mermaidSummary(src)
		_ = mermaidKind(src)
	}
}
