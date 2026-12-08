package mdedit

// Shaped math text. Layout needs real advances to place atoms, scripts and
// delimiters: guessed widths (0.55em per letter) are what made the old
// renderer overlap and drift. Shaping is the only part of math layout that
// consults the system's fonts, so every run is cached by text, size and style
// and layout stays deterministic: paintMath and mathIntrinsicSize lay the same
// formula out the same way, and a frame shapes nothing twice.

import (
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// mathStyle is how a run is set. Math has its own conventions: single Latin
// letters and lowercase Greek are italic variables, digits, operators and
// words like sin are upright, \text keeps the UI font (CJK included), and
// \mathrm, \mathbf, \mathsf and \mathtt set their own.
type mathStyle uint8

const (
	mathStyleVar  mathStyle = iota // a variable: italic
	mathStyleUp                    // digits, operators, function names: upright
	mathStyleText                  // \text: upright, the UI font
	mathStyleBold
	mathStyleSans
	mathStyleMono
)

// mathRun is one shaped run of text, measured once.
type mathRun struct {
	glyphs []ui.Glyph
	w      float32
	asc    float32
	desc   float32
}

type mathRunKey struct {
	text  string
	size  float32
	style mathStyle
}

const mathRunCacheMax = 4096

var mathRuns = struct {
	sync.Mutex
	m map[mathRunKey]*mathRun
}{m: map[mathRunKey]*mathRun{}}

// mathRunOf shapes text at size in style, or returns it from the cache.
func mathRunOf(text string, size float32, style mathStyle) *mathRun {
	if text == "" {
		return &mathRun{}
	}
	key := mathRunKey{text: text, size: size, style: style}
	mathRuns.Lock()
	run, ok := mathRuns.m[key]
	mathRuns.Unlock()
	if ok {
		return run
	}
	f := ui.Font{Size: size}
	switch style {
	case mathStyleVar:
		f.Italic = true
	case mathStyleBold:
		f.Weight = 700
	case mathStyleSans:
		f.Family = "sans-serif"
	case mathStyleMono:
		f.Family = "monospace"
	}
	glyphs := ui.Shape(text, f)
	run = &mathRun{glyphs: glyphs, w: mathGlyphsWidth(glyphs)}
	run.asc, run.desc = mathTextMetrics(text, size)
	mathRuns.Lock()
	if len(mathRuns.m) >= mathRunCacheMax {
		mathRuns.m = map[mathRunKey]*mathRun{}
	}
	mathRuns.m[key] = run
	mathRuns.Unlock()
	return run
}

func mathGlyphsWidth(glyphs []ui.Glyph) float32 {
	var w float32
	for _, g := range glyphs {
		w = max(w, g.X+g.Advance)
	}
	return w
}

// mathTextMetrics is how far text reaches above and below the baseline, in
// DIPs. It follows the shape of the characters rather than the font's full
// line box: a math box that included the leading would push every inline
// formula to a taller line than the prose around it.
func mathTextMetrics(text string, size float32) (asc, desc float32) {
	asc, desc = 0.80*size, 0.20*size
	cjk := false
	for _, r := range text {
		if unicode.Is(unicode.Han, r) || r >= 0x2E80 {
			cjk = true
			break
		}
	}
	if cjk {
		return 0.88 * size, 0.12 * size
	}
	return asc, desc
}
