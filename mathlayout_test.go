package mdedit

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMathItalicVariables checks TeX's convention: single Latin letters and
// lowercase Greek are italic variables, while digits, capitals and words like
// sin stay upright.
func TestMathItalicVariables(t *testing.T) {
	italic := []string{"x", "f", "α", "β", "φ"}
	upright := []string{"E", "X", "Γ", "Σ", "2", "+", "=", "sin", "lim"}
	for _, s := range italic {
		if got := mtSymStyle(s); got != mathStyleVar {
			t.Errorf("mtSymStyle(%q) = %v, want italic", s, got)
		}
	}
	for _, s := range upright {
		if got := mtSymStyle(s); got != mathStyleUp {
			t.Errorf("mtSymStyle(%q) = %v, want upright", s, got)
		}
	}
}

// TestMathSpacingIsSymmetric checks that a relation gets the same space on
// both sides: the layout used to add the gap before flushing the pending run,
// which pushed the space to the far side of the operator.
func TestMathSpacingIsSymmetric(t *testing.T) {
	size := float32(20)
	// "ab" shapes as one run; "a=b" is a run, a relation, and a run.
	joined := mathTestBox(t, `ab`, size)
	equals := mathTestBox(t, `=`, size)
	related := mathTestBox(t, `a=b`, size)
	gap := related.w - joined.w - equals.w
	want := 2 * 0.278 * size
	if diff := gap - want; diff > 0.6 || diff < -0.6 {
		t.Errorf("relation spacing = %v, want about %v (2×%v)", gap, want, 0.278*size)
	}
	// The two sides must match: swap the operands and the width is the same.
	if other := mathTestBox(t, `b=a`, size); abs32(other.w-related.w) > 0.01 {
		t.Errorf("a=b is %v wide but b=a is %v", related.w, other.w)
	}
}

// TestMathAccentSitsOnItsBase checks that an accent is drawn just above the
// ink of its base, not a line higher at the font's ascent.
func TestMathAccentSitsOnItsBase(t *testing.T) {
	size := float32(20)
	base := mathTestBox(t, `x`, size)
	hat := mathTestBox(t, `\hat{x}`, size)
	if !(hat.asc > base.asc) {
		t.Fatalf("hat did not raise the box: asc %v <= %v", hat.asc, base.asc)
	}
	if gap := hat.asc - base.asc; gap > 0.55*size {
		t.Errorf("accent floats %v above the base, want under %v", gap, 0.55*size)
	}
	vec := mathTestBox(t, `\vec{v}`, size)
	if !hasStrokeAbove(vec, -0.55*size) {
		t.Error("vec did not draw an arrow above the letter")
	}
	bar := mathTestBox(t, `\bar{x}`, size)
	if !(bar.asc > base.asc) {
		t.Error("bar did not raise the box")
	}
}

// TestMathAccentFallbackText checks that accents no longer leak their command
// name into the fallback text.
func TestMathAccentFallbackText(t *testing.T) {
	cases := map[string]string{
		`\hat{x}`:   "x\u0302",
		`\bar{x}`:   "x\u0305",
		`\vec{v}`:   "v\u20d7",
		`\tilde{x}`: "x\u0303",
		`\dot{x}`:   "x\u0307",
	}
	for tex, want := range cases {
		if got := mathFallbackText(tex); got != want {
			t.Errorf("mathFallbackText(%q) = %q, want %q", tex, got, want)
		}
	}
	for _, tex := range []string{`\hat{x}`, `\vec{v}`, `\bar{x}`, `\ddot{x}`} {
		got := mathFallbackText(tex)
		if strings.Contains(got, "hat") || strings.Contains(got, "vec") || strings.Contains(got, "bar") {
			t.Errorf("mathFallbackText(%q) leaks the command name: %q", tex, got)
		}
	}
}

// TestMathMatrices checks that environments become matrices with the
// delimiters their name asks for.
func TestMathMatrices(t *testing.T) {
	size := float32(18)
	plain := mathTestBox(t, `\begin{matrix}a&b\\c&d\end{matrix}`, size)
	pmat := mathTestBox(t, `\begin{pmatrix}a&b\\c&d\end{pmatrix}`, size)
	if !(pmat.w > plain.w) {
		t.Errorf("pmatrix (%v) is not wider than matrix (%v)", pmat.w, plain.w)
	}
	if !(pmat.asc+pmat.desc > plain.asc+plain.desc) {
		t.Errorf("pmatrix is not taller than its body")
	}
	single := mathTestBox(t, `a`, size)
	if !(plain.w > single.w) || !(plain.asc+plain.desc > single.asc+single.desc) {
		t.Errorf("matrix (%v×%v) not larger than one cell (%v×%v)",
			plain.w, plain.asc+plain.desc, single.w, single.asc+single.desc)
	}
	cases := mathTestBox(t, `\begin{cases}x&x>0\\-x&x\le0\end{cases}`, size)
	if !(cases.w > plain.w) {
		t.Errorf("cases (%v) has no left brace (plain %v)", cases.w, plain.w)
	}
	if got := mathFallbackText(`\begin{pmatrix}a&b\\c&d\end{pmatrix}`); !strings.Contains(got, "a, b; c, d") {
		t.Errorf("matrix fallback text = %q", got)
	}
}

// TestMathBinom checks that \binom stacks its rows between parentheses.
func TestMathBinom(t *testing.T) {
	size := float32(18)
	binom := mathTestBox(t, `\binom{n}{k}`, size)
	if !(binom.w > mathTestBox(t, `n`, size).w) {
		t.Error("binom is not wider than one of its rows")
	}
	if !(binom.asc+binom.desc > mathTestBox(t, `n`, size).asc+mathTestBox(t, `k`, size).desc) {
		t.Error("binom rows are not stacked")
	}
	if got := mathFallbackText(`\binom{n}{k}`); !strings.Contains(got, "choose") {
		t.Errorf("binom fallback text = %q", got)
	}
}

// TestMathTextStyles checks that the style commands keep their text and are
// measured, not dropped.
func TestMathTextStyles(t *testing.T) {
	for _, tex := range []string{
		`\text{速度}`, `\mathrm{d}x`, `\mathbf{v}`, `\mathit{abc}`, `\mathsf{ab}`,
		`\mathtt{ab}`, `\operatorname{argmax}`, `\sin x`, `\lim_{x\to0}`,
	} {
		if w, h := mathIntrinsicSize(tex, 18); !(w > 0) || !(h > 0) {
			t.Errorf("mathIntrinsicSize(%q) = (%v, %v)", tex, w, h)
		}
	}
	if got := mathFallbackText(`\text{速度}`); got != "速度" {
		t.Errorf("text fallback = %q", got)
	}
}

// TestMathNewConstructsPaint paints the constructs the renderer gained, to
// catch layout that panics or reports nothing to draw.
func TestMathNewConstructsPaint(t *testing.T) {
	texs := []string{
		`\hat{x}`, `\bar{x}`, `\vec{v}`, `\tilde{x}`, `\ddot{x}`, `\check{x}`,
		`\begin{pmatrix}a&b\\c&d\end{pmatrix}`, `\begin{bmatrix}1&0\\0&1\end{bmatrix}`,
		`\begin{vmatrix}a&b\\c&d\end{vmatrix}`, `\begin{cases}x&x>0\\-x&x\le0\end{cases}`,
		`\begin{aligned}a&=b\\c&=d\end{aligned}`,
		`\binom{n}{k}`, `\sqrt[3]{x+1}`, `\left\{ \frac{a}{b} \right.`,
		`\left\lfloor \frac{a}{b} \right\rfloor`, `\left\langle x \right\rangle`,
		`\text{中文 mix}`, `\mathbf{v} = \frac{d\mathbf{r}}{dt}`,
	}
	painted := make([]bool, len(texs))
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(4).Gap(4).Children(func() {
			for i, tex := range texs {
				idx, src := i, tex
				ui.Box(c).Height(80).FillWidth().Draw(func(p *ui.Painter, r ui.Rect) {
					if paintMath(p, src, r, ui.RGBA(0, 0, 0, 255), 18) {
						painted[idx] = true
					}
				})
			}
		})
	}, 600, 2000)
	tt.Frame()
	tt.Frame()
	for i, ok := range painted {
		if !ok {
			t.Errorf("paintMath(%q) reported nothing to draw", texs[i])
		}
	}
}

// TestMathDelimitersStretchByHeight checks that a stretchy delimiter is as tall
// as what it wraps, rather than a scaled glyph.
func TestMathDelimitersStretchByHeight(t *testing.T) {
	size := float32(20)
	short := mathTestBox(t, `\left( x \right)`, size)
	tall := mathTestBox(t, `\left( \frac{\frac{a}{b}}{\frac{c}{d}} \right)`, size)
	if !(tall.asc+tall.desc > short.asc+short.desc) {
		t.Errorf("delimiters did not grow with the body: %v vs %v",
			tall.asc+tall.desc, short.asc+short.desc)
	}
	// The parenthesis is a stroke, so the box must be a little wider than the
	// body it wraps, not a full em.
	if tall.w < short.w {
		t.Error("tall delimiters are narrower than short ones")
	}
}

// hasStrokeAbove reports whether box draws a stroke reaching above y.
func hasStrokeAbove(box mtBox, y float32) bool {
	for _, op := range box.ops {
		if op.kind != mtOpStroke {
			continue
		}
		for _, p := range op.pts {
			if p[1] < y {
				return true
			}
		}
	}
	return false
}

// TestMathInlineIsTextStyle checks that a formula inside a sentence is set in
// text style: a smaller fraction, and a big operator whose limits sit beside it
// rather than above and below, so the line it is on does not grow.
func TestMathInlineIsTextStyle(t *testing.T) {
	size := float32(18)
	blockW, blockH := mathIntrinsicSize(`\frac{a}{b}`, size)
	inlineW, inlineH := mathIntrinsicSizeInline(`\frac{a}{b}`, size)
	if !(inlineH < blockH) {
		t.Errorf("inline fraction is %v tall, display %v", inlineH, blockH)
	}
	if !(inlineW < blockW) {
		t.Errorf("inline fraction is %v wide, display %v", inlineW, blockW)
	}

	blockSumW, blockSumH := mathIntrinsicSize(`\sum_{i=1}^{n}`, size)
	inlineSumW, inlineSumH := mathIntrinsicSizeInline(`\sum_{i=1}^{n}`, size)
	if !(inlineSumH < blockSumH) {
		t.Errorf("inline sum is %v tall, display %v", inlineSumH, blockSumH)
	}
	if !(inlineSumW > blockSumW) {
		t.Errorf("inline sum is %v wide, display %v: its limits are not beside it",
			inlineSumW, blockSumW)
	}

	// A word operator such as \lim keeps its limits below in both styles.
	_, limInlineH := mathIntrinsicSizeInline(`\lim_{x\to0}`, size)
	_, limBlockH := mathIntrinsicSize(`\lim_{x\to0}`, size)
	if !(limInlineH > 0.8*limBlockH) {
		t.Errorf("inline \\lim lost its limits: %v tall, display %v", limInlineH, limBlockH)
	}

	// The inline box is what painting uses, so a formula drawn inline fits the
	// height its caller reserved.
	var painted bool
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Height(40).FillWidth().Draw(func(p *ui.Painter, r ui.Rect) {
			painted = paintMathInline(p, `\sum_{i=1}^{n} i^2`, r, ui.RGBA(0, 0, 0, 255), size)
		})
	}, 300, 60)
	tt.Frame()
	if !painted {
		t.Fatal("paintMathInline reported nothing to draw")
	}
}

// TestMathInlineAndDisplayShareParse checks that both styles agree on what a
// formula contains, so switching a block between them never loses text.
func TestMathInlineAndDisplayShareParse(t *testing.T) {
	tex := `x = \frac{-b + \sqrt{b^2 - 4ac}}{2a}`
	w1, h1 := mathIntrinsicSize(tex, 18)
	w2, h2 := mathIntrinsicSizeInline(tex, 18)
	if !(w1 > 0 && h1 > 0 && w2 > 0 && h2 > 0) {
		t.Fatalf("sizes: display (%v, %v), inline (%v, %v)", w1, h1, w2, h2)
	}
	if w1 == w2 && h1 == h2 {
		t.Error("inline and display math measured identically")
	}
	if got := mathFallbackText(tex); got == "" {
		t.Error("fallback text is empty")
	}
}
