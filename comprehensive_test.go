package mdedit

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// accessText joins the names and values a frame exposes to assistive
// technology, so a test can search them as one string.
func accessText(access []ui.AccessInfo) string {
	var b strings.Builder
	for _, a := range access {
		b.WriteString(a.Name)
		b.WriteByte(' ')
		b.WriteString(a.Value)
		b.WriteByte('\n')
	}
	return b.String()
}

// scanDocument scrolls through the document a viewport at a time and returns
// everything the frames exposed to assistive technology. The view builds only
// the blocks around the viewport and stands a spacer in for the rest, so one
// frame cannot see the whole file: reading it all means reading frame by frame,
// as a screen reader user would.
func scanDocument(t *testing.T, tt *ui.Tester, ed *Editor) []ui.AccessInfo {
	t.Helper()
	var all []ui.AccessInfo
	for y := float32(0); y <= ed.contentH; y += 1600 {
		ed.scroll.Y = y
		tt.Frame()
		all = append(all, tt.AccessAll()...)
	}
	ed.scroll.Y = 0
	tt.Frame()
	return all
}

// hasAccess reports whether any collected node has role r and name.
func hasAccess(all []ui.AccessInfo, r ui.Role, name string) bool {
	for _, a := range all {
		if a.Role == r && a.Name == name {
			return true
		}
	}
	return false
}

func kindName(k blockKind) string {
	switch k {
	case paraBlock:
		return "paragraph"
	case headingBlock:
		return "heading"
	case bulletBlock:
		return "bullet"
	case numberBlock:
		return "number"
	case taskBlock:
		return "task"
	case quoteBlock:
		return "quote"
	case codeBlock:
		return "code"
	case tableBlock:
		return "table"
	case rawBlock:
		return "raw"
	case imageBlock:
		return "image"
	case mathBlock:
		return "math"
	case calloutBlock:
		return "callout"
	case footnoteBlock:
		return "footnote"
	case hrBlock:
		return "hr"
	case htmlBlock:
		return "html"
	}
	return "unknown"
}

// TestComprehensiveDocument exercises the repository's stress document:
// parsing must not panic, comments and link definitions must stay out of the
// view, reference links and autolinks must resolve, and media must render.
func TestComprehensiveDocument(t *testing.T) {
	raw, err := os.ReadFile("testdata/test.md")
	if err != nil {
		t.Fatal(err)
	}
	ed := New(Options{Markdown: string(raw)})
	counts := map[string]int{}
	hidden := 0
	for _, b := range ed.blocks {
		counts[kindName(b.kind)]++
		if b.hidden {
			hidden++
		}
	}
	t.Logf("blocks=%d hidden=%d kinds=%v", len(ed.blocks), hidden, counts)
	if len(ed.blocks) < 200 {
		t.Fatalf("only %d blocks parsed", len(ed.blocks))
	}
	if hidden < 5 {
		t.Fatalf("hidden comments/definitions = %d", hidden)
	}

	tt := ui.NewTester(func(c *ui.Context) { ed.View(c) }, 1100, 2400)
	tt.Frame()
	first := tt.AccessAll()
	if len(first) < 100 {
		t.Fatalf("accessible nodes in one frame = %d", len(first))
	}
	// The view builds only the blocks around the viewport, so read the document
	// frame by frame while scrolling through it.
	all := scanDocument(t, tt, ed)
	texts := accessText(all)
	if strings.Contains(texts, "Comprehensive Markdown rendering test suite") {
		t.Fatal("HTML comment rendered")
	}
	for _, want := range []string{"Markdown Rendering Test Suite", "reference link", "© & < > \""} {
		if !strings.Contains(texts, want) {
			t.Fatalf("missing %q in accessible text", want)
		}
	}
	if !hasAccess(all, ui.RoleImage, "Mermaid 图表") {
		t.Fatal("Mermaid diagram not rendered")
	}
	if !hasAccess(all, ui.RoleImage, "公式") {
		t.Fatal("math not rendered")
	}

	// Reference links resolve while their definitions stay in the source.
	var resolved bool
	for _, b := range ed.blocks {
		if b.kind != paraBlock {
			continue
		}
		for _, a := range b.rich.attrs {
			if a.link == "https://example.com" {
				resolved = true
			}
		}
	}
	if !resolved {
		t.Fatal("reference links did not resolve")
	}
	out := ed.Markdown()
	t.Logf("input=%d bytes output=%d bytes", len(raw), len(out))
	for _, want := range []string{"[ref-link]: https://example.com", "***bold italic***", "| A \\| B | literal pipe |"} {
		if !strings.Contains(out, want) {
			t.Fatalf("round trip missing %q", want)
		}
	}

	// Source mapping is exact through the whole tree: find the paragraph
	// with the resolved reference links, map its start there and back, then
	// round-trip through the source view.
	var target *block
	for _, b := range ed.blocks {
		if b.rich != nil && strings.Contains(b.rich.String(), "reference link") && b.kind == paraBlock {
			target = b
			break
		}
	}
	if target == nil {
		t.Fatal("reference-link paragraph not found")
	}
	ed.focus = target
	target.rich.caret = 0
	offset := ed.SourceOffset()
	if back, caret, ok := ed.BlockAtSource(offset); !ok || back != target || caret != 0 {
		t.Fatalf("source mapping back = %v caret %d ok %v", back, caret, ok)
	}
	ed.ToggleSource()
	ed.sourceRT.caret = strings.Index(ed.sourceRT.String(), "reference link")
	ed.sourceRT.anchor = ed.sourceRT.caret
	ed.ApplySource()
	if ed.focus == nil || !strings.Contains(ed.focus.rich.String(), "reference link") {
		t.Fatalf("source apply focus = %v", ed.focus)
	}
}
