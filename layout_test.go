package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBlocksFitTheirWidth lays the editor out in a split, a sidebar away from
// the window's edge, with a paragraph long enough to wrap: the block must be as
// tall as the text it draws, or the heading under it lands on the text.
func TestBlocksFitTheirWidth(t *testing.T) {
	md := "有机器从未写过水位时，只删除 HLC 早于最旧保留快照的、同一本书的 op。" +
		"这给尚未同步的机器留下隐患：不要手工清空 ops 目录，正确做法是让其他机器同步、写水位，" +
		"再用快照和自动清理压缩日志。否则旧的 op 会长期阻挡精确清理。\n\n" +
		"### 10.8 后台同步\n\n每 15 秒执行一次：\n"
	ed := New(Options{Markdown: md})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Box(c).Width(300).FillHeight()
			ui.Column(c).Grow(1).Children(func() { ed.View(c) })
		})
	}, 890, 600)
	tt.Frame()
	tt.Frame()
	p, heading := ed.blocks[0], ed.blocks[1]
	if p.rich.layout == nil {
		t.Fatal("no layout")
	}
	_, textH := p.rich.layout.Size()
	box, ok := ed.blockRects[p]
	if !ok {
		t.Fatal("no block rect")
	}
	t.Logf("text height=%v block height=%v", textH, box.H)
	if box.H < textH {
		t.Fatalf("block is %v tall for %v of text: the heading lands on it", box.H, textH)
	}
	hr := ed.blockRects[heading]
	if hr.Y < box.Y+textH {
		t.Fatalf("heading at %v overlaps the paragraph ending at %v", hr.Y, box.Y+textH)
	}
}
