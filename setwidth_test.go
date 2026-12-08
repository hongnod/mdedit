package mdedit

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSetWidthLaysOutFirstFrame checks that an app which knows the editor's
// width gets the text wrapped right on the first frame, before any block has
// been drawn to measure.
func TestSetWidthLaysOutFirstFrame(t *testing.T) {
	md := "有机器从未写过水位时，只删除 HLC 早于最旧保留快照的、同一本书的 op。" +
		"这给尚未同步的机器留下隐患：不要手工清空 ops 目录，正确做法是让其他机器同步、写水位，" +
		"再用快照和自动清理压缩日志。否则旧的 op 会长期阻挡精确清理。\n\n" +
		"### 10.8 后台同步\n"
	ed := New(Options{Markdown: md})
	ed.SetWidth(890 - 300 - 6) // the right pane of a split: window less sidebar and splitter
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(300).FillHeight()
			ui.Column(c).Grow(1).Children(func() { ed.View(c) })
		})
	}, 890, 600)
	tt.Frame() // one frame only: nothing has been measured yet
	p, heading := ed.blocks[0], ed.blocks[1]
	_, textH := p.rich.layout.Size()
	box := ed.blockRects[p]
	if box.H < textH {
		t.Fatalf("first frame: block is %v tall for %v of text", box.H, textH)
	}
	if hr := ed.blockRects[heading]; hr.Y < box.Y+textH {
		t.Fatalf("first frame: heading at %v overlaps the paragraph ending at %v", hr.Y, box.Y+textH)
	}
}

// TestSetWidthMatchesTheDrawnBlocks checks that the width an app passes with
// SetWidth is the width the blocks are really drawn at, so an app can compute
// it as "pane width" without guessing the editor's own padding.
func TestSetWidthMatchesTheDrawnBlocks(t *testing.T) {
	ed := New(Options{Markdown: "段落一\n\n段落二\n"})
	ed.SetWidth(890 - 300 - 1 - 32) // Notevgo's split: window - sidebar - divider - page padding
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(300).FillHeight()
			ui.Column(c).Grow(1).Padding(16).Gap(8).Children(func() { ed.View(c) })
		})
	}, 890, 600)
	tt.Frame()
	tt.Frame()
	p := ed.blocks[0]
	got := ed.blockRects[p].W
	if diff := math.Abs(float64(p.rich.layoutW - got)); diff > 1.5 {
		t.Fatalf("text laid out at %v, drawn at %v: off by %v", p.rich.layoutW, got, diff)
	}
}
