package mdedit

// Painting and intrinsic size of a formula. Both go through the same cached
// layout box, so the space reserved for a formula is exactly the space it
// draws in, whichever frame draws it.

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

type mathBoxKey struct {
	tex    string
	size   float32
	inline bool
}

const mathBoxCacheMax = 1024

// mathBoxes holds laid out formulas. A nil box records a formula the renderer
// cannot draw, so a broken formula is not parsed again on every frame.
var mathBoxes = struct {
	sync.Mutex
	m map[mathBoxKey]*mtBox
}{m: map[mathBoxKey]*mtBox{}}

// mathLayoutBox lays tex out at size in the requested style, or returns the box
// the last call made.
func mathLayoutBox(tex string, size float32, inline bool) (mtBox, bool) {
	key := mathBoxKey{tex: tex, size: size, inline: inline}
	mathBoxes.Lock()
	if box, ok := mathBoxes.m[key]; ok {
		mathBoxes.Unlock()
		if box == nil {
			return mtBox{}, false
		}
		return *box, true
	}
	mathBoxes.Unlock()

	root, ok := mtParse(tex)
	if !ok || !mtHasContent(root) {
		mathBoxes.Lock()
		mathBoxes.m[key] = nil
		mathBoxes.Unlock()
		return mtBox{}, false
	}
	box := mtLayoutNodeCtx(root, mathCtx{size: size, inline: inline})
	if box.w <= 0 || box.asc+box.desc <= 0 || !mtFinite(box.w) || !mtFinite(box.asc+box.desc) {
		mathBoxes.Lock()
		mathBoxes.m[key] = nil
		mathBoxes.Unlock()
		return mtBox{}, false
	}
	mathBoxes.Lock()
	if len(mathBoxes.m) >= mathBoxCacheMax {
		mathBoxes.m = map[mathBoxKey]*mtBox{}
	}
	mathBoxes.m[key] = &box
	mathBoxes.Unlock()
	return box, true
}

// paintMath draws display math inside r, as a block does.
func paintMath(p *ui.Painter, tex string, r ui.Rect, color ui.Color, size float32) bool {
	return paintMathCtx(p, tex, r, color, size, false)
}

// paintMathInline draws math in text style, as a formula inside a sentence.
func paintMathInline(p *ui.Painter, tex string, r ui.Rect, color ui.Color, size float32) bool {
	return paintMathCtx(p, tex, r, color, size, true)
}

// paintMathCtx lays tex out inside r and draws it with p, clipped to r. It
// returns false when tex has no supported content, so callers can show the
// source instead. Malformed input is rendered best-effort and never panics.
func paintMathCtx(p *ui.Painter, tex string, r ui.Rect, color ui.Color, size float32, inline bool) bool {
	if p == nil {
		return false
	}
	box, ok := mathLayoutBox(tex, mtSize(size), inline)
	if !ok {
		return false
	}
	if r.W <= 0 || r.H <= 0 {
		return true // supported, but nowhere to draw
	}
	x := r.X + (r.W-box.w)/2
	if box.w > r.W {
		x = r.X
	}
	baseline := r.Y + box.asc
	p.Clip(r, 0, func() {
		for _, op := range box.ops {
			switch op.kind {
			case mtOpRun:
				if op.run != nil && len(op.run.glyphs) > 0 {
					p.Glyphs(op.run.glyphs, x+op.x, baseline+op.y, color)
				}
			case mtOpDisc:
				if op.w > 0 {
					p.FillPath(new(ui.Path).Circle(x+op.x, baseline+op.y, op.w), color)
				}
			case mtOpRule:
				if op.w > 0 && op.h > 0 {
					p.Fill(ui.Rect{X: x + op.x, Y: baseline + op.y, W: op.w, H: op.h}, color, 0)
				}
			case mtOpStroke:
				if len(op.pts) > 1 {
					pts := make([][2]float32, len(op.pts))
					for i, q := range op.pts {
						pts[i] = [2]float32{x + q[0], baseline + q[1]}
					}
					p.StrokePolyline(pts, op.width, color)
				}
			}
		}
	})
	return true
}

// mathIntrinsicSize returns the size in DIPs of display math at size.
func mathIntrinsicSize(tex string, size float32) (w, h float32) {
	return mathIntrinsicSizeCtx(tex, size, false)
}

// mathIntrinsicSizeInline returns the size in DIPs of inline math at size.
func mathIntrinsicSizeInline(tex string, size float32) (w, h float32) {
	return mathIntrinsicSizeCtx(tex, size, true)
}

// mathIntrinsicSizeCtx returns the size in DIPs of tex at size in the given
// style. It never panics and always returns a positive size.
func mathIntrinsicSizeCtx(tex string, size float32, inline bool) (w, h float32) {
	size = mtSize(size)
	box, ok := mathLayoutBox(tex, size, inline)
	if ok {
		w, h = box.w, box.asc+box.desc
	}
	if !mtFinite(w) || w < 1 {
		w = max(1, size*0.5)
	}
	if !mtFinite(h) || h < 1 {
		h = max(1, size*1.2)
	}
	return w, h
}
