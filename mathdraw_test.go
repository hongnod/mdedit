package mdedit

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func mathTestRoot(t *testing.T, tex string) *mtNode {
	t.Helper()
	root, ok := mtParse(tex)
	if !ok {
		t.Fatalf("mtParse(%q) reported no content", tex)
	}
	return root
}

func mathTestBox(t *testing.T, tex string, size float32) mtBox {
	t.Helper()
	return mtLayoutNode(mathTestRoot(t, tex), size)
}

// ---------------------------------------------------------------------------
// Fallback text

func TestMathFallbackText(t *testing.T) {
	tests := []struct {
		tex  string
		want string
	}{
		{`\frac{a}{b}`, "a/b"},
		{`\frac{a+b}{2}`, "(a + b)/2"},
		{`\frac{\frac{1}{x}}{2}`, "(1/x)/2"},
		{`x^2`, "x²"},
		{`x_1`, "x₁"},
		{`x_i^2`, "x²ᵢ"},
		{`\alpha`, "α"},
		{`\alpha + \beta`, "α + β"},
		{`\infty \le \pi`, "∞ ≤ π"},
		{`\sqrt{x}`, "√(x)"},
		{`\sqrt[3]{x}`, "3√(x)"},
		{`\text{hello world}`, "hello world"},
		{`\left( x \right)`, "(x)"},
		{`\left. x \right.`, "x"},
		{`\overline{AB}`, "AB\u0305"},
		{`\underline{x}`, "x\u0332"},
		{`\foo`, "foo"},
		{`E = mc^2`, "E = mc²"},
		{`$x^2$`, "x²"},
		{``, ""},
		{`   `, ""},
	}
	for _, tc := range tests {
		if got := mathFallbackText(tc.tex); got != tc.want {
			t.Errorf("mathFallbackText(%q) = %q, want %q", tc.tex, got, tc.want)
		}
	}
}

func TestMathFallbackTextOperatorsAndSingleLine(t *testing.T) {
	got := mathFallbackText(`\sum_{i=0}^{n} x_i`)
	for _, want := range []string{"∑", "ⁿ", "ᵢ"} {
		if !strings.Contains(got, want) {
			t.Errorf("mathFallbackText(sum) = %q, missing %q", got, want)
		}
	}
	if got := mathFallbackText("x \\\\ y"); strings.ContainsAny(got, "\r\n") {
		t.Errorf("fallback text is not single-line: %q", got)
	}
	if got := mathFallbackText(`\unknowncmd`); got == "" {
		t.Errorf("unknown command fallback should keep the bare name")
	}
}

// ---------------------------------------------------------------------------
// Intrinsic size

func TestMathIntrinsicSizePositive(t *testing.T) {
	inputs := []string{
		``, `   `, `$`, `$$`, `\`, `{`, `}`, `^`, `_`, `\frac{`, `\sqrt[`,
		`\left(`, `x^{`, `\text{unclosed`, `\frac{}{}`, `\displaystyle`,
		strings.Repeat("{", 300) + "x", strings.Repeat(`\frac{1}{2}`, 40),
	}
	for _, tex := range inputs {
		w, h := mathIntrinsicSize(tex, 20)
		if !(w > 0) || !(h > 0) {
			t.Errorf("mathIntrinsicSize(%q) = (%v, %v), want positive", tex, w, h)
		}
		if math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) ||
			math.IsNaN(float64(h)) || math.IsInf(float64(h), 0) {
			t.Errorf("mathIntrinsicSize(%q) = (%v, %v), want finite", tex, w, h)
		}
	}
	for _, size := range []float32{0, -3, float32(math.NaN()), float32(math.Inf(1))} {
		w, h := mathIntrinsicSize(`x^2`, size)
		if !(w > 0) || !(h > 0) {
			t.Errorf("mathIntrinsicSize with size %v = (%v, %v), want positive", size, w, h)
		}
	}
}

func TestMathIntrinsicSizeMonotonic(t *testing.T) {
	wShort, _ := mathIntrinsicSize(`x`, 20)
	wLong, _ := mathIntrinsicSize(`x + y + z + w`, 20)
	if !(wLong > wShort) {
		t.Errorf("longer expression not wider: %v <= %v", wLong, wShort)
	}
	wGreekShort, _ := mathIntrinsicSize(`\alpha`, 20)
	wGreekLong, _ := mathIntrinsicSize(`\alpha + \beta + \gamma`, 20)
	if !(wGreekLong > wGreekShort) {
		t.Errorf("longer Greek expression not wider: %v <= %v", wGreekLong, wGreekShort)
	}
}

func TestMathIntrinsicSizeFractionTaller(t *testing.T) {
	_, plainH := mathIntrinsicSize(`x`, 20)
	_, fracH := mathIntrinsicSize(`\frac{a}{b}`, 20)
	if !(fracH > plainH) {
		t.Errorf("fraction height %v not greater than symbol height %v", fracH, plainH)
	}
}

func TestMathIntrinsicSizeMatchesLayout(t *testing.T) {
	for _, tex := range []string{`E = mc^2`, `\frac{a}{b}`, `\sqrt{x+1}`, `\sum_{i=0}^{n} i`} {
		b := mathTestBox(t, tex, 18)
		w, h := mathIntrinsicSize(tex, 18)
		if math.Abs(float64(w-b.w)) > 0.01 || math.Abs(float64(h-(b.asc+b.desc))) > 0.01 {
			t.Errorf("%q intrinsic (%v, %v) != layout (%v, %v)", tex, w, h, b.w, b.asc+b.desc)
		}
	}
}

// ---------------------------------------------------------------------------
// Parser and layout internals

func TestMathRowLayoutSumsWidths(t *testing.T) {
	size := float32(20)
	parts := []*mtNode{mtSym("a"), mtSym("b"), mtSym("c")}
	row := mtLayoutRow(parts, size)
	var sum float32
	var maxAsc, maxDesc float32
	for _, n := range parts {
		b := mtLayoutNode(n, size)
		sum += b.w
		maxAsc = max(maxAsc, b.asc)
		maxDesc = max(maxDesc, b.desc)
	}
	if math.Abs(float64(row.w-sum)) > 0.01 {
		t.Errorf("row width %v != sum %v", row.w, sum)
	}
	if row.asc != maxAsc || row.desc != maxDesc {
		t.Errorf("row (%v, %v) != max (%v, %v)", row.asc, row.desc, maxAsc, maxDesc)
	}
}

func TestMathFractionWidthCoversParts(t *testing.T) {
	size := float32(20)
	root := mathTestRoot(t, `\frac{abc}{de}`)
	frac := mtKid(root, 0)
	if frac == nil || frac.kind != mtFracNode {
		t.Fatalf("first node is not a fraction: %#v", frac)
	}
	fb := mtLayoutNode(frac, size)
	num := mtLayoutNode(mtKid(frac, 0), size*mtFracScale)
	den := mtLayoutNode(mtKid(frac, 1), size*mtFracScale)
	if fb.w < num.w || fb.w < den.w {
		t.Errorf("fraction width %v smaller than parts (%v, %v)", fb.w, num.w, den.w)
	}
	if fb.asc <= 0 || fb.desc <= 0 {
		t.Errorf("fraction box has no extent: asc=%v desc=%v", fb.asc, fb.desc)
	}
}

func TestMathScriptRaisesAndLowers(t *testing.T) {
	size := float32(20)
	plain := mathTestBox(t, `x`, size)
	sup := mathTestBox(t, `x^2`, size)
	sub := mathTestBox(t, `x_2`, size)
	if !(sup.asc > plain.asc) {
		t.Errorf("superscript did not raise: asc %v <= %v", sup.asc, plain.asc)
	}
	if !(sub.desc > plain.desc) {
		t.Errorf("subscript did not lower: desc %v <= %v", sub.desc, plain.desc)
	}
	both := mathTestBox(t, `x_i^2`, size)
	if !(both.w > plain.w) || !(both.asc > plain.asc) || !(both.desc > plain.desc) {
		t.Errorf("side-by-side scripts not laid out: %+v vs %+v", both, plain)
	}
}

func TestMathBigOpLimitsStack(t *testing.T) {
	size := float32(20)
	sum := mathTestBox(t, `\sum_{i=0}^{n}`, size)
	plain := mathTestBox(t, `x`, size)
	if !(sum.asc > plain.asc) || !(sum.desc > plain.desc) {
		t.Errorf("big operator limits not stacked: asc=%v desc=%v", sum.asc, sum.desc)
	}
	limits := mathTestBox(t, `\sum\limits_{i=0}^{n}`, size)
	if !(limits.asc > plain.asc) || !(limits.desc > plain.desc) {
		t.Errorf("\\limits modifier broke stacking: asc=%v desc=%v", limits.asc, limits.desc)
	}
}

func TestMathDelimiterStretches(t *testing.T) {
	size := float32(20)
	plainFrac := mathTestBox(t, `\frac{a}{b}`, size)
	delim := mathTestBox(t, `\left( \frac{a}{b} \right)`, size)
	if !(delim.w > plainFrac.w) || !(delim.asc+delim.desc > plainFrac.asc+plainFrac.desc) {
		t.Errorf("delimiters did not stretch: %+v vs %+v", delim, plainFrac)
	}
}

func TestMathParseNestedGroups(t *testing.T) {
	root := mathTestRoot(t, `\frac{1}{1+\frac{1}{x}}`)
	frac := mtKid(root, 0)
	if frac == nil || frac.kind != mtFracNode {
		t.Fatalf("root is not a fraction")
	}
	den := mtKid(frac, 1)
	if den == nil || den.kind != mtRowNode || len(den.kids) < 3 {
		t.Fatalf("nested denominator not parsed: %#v", den)
	}
	found := false
	for _, k := range den.kids {
		if k != nil && k.kind == mtFracNode {
			found = true
		}
	}
	if !found {
		t.Fatalf("nested fraction not found in denominator")
	}
}

func TestMathHasContent(t *testing.T) {
	cases := map[string]bool{
		"":                false,
		"   ":             false,
		`\displaystyle`:   false,
		`\begin{aligned}`: false,
		`x`:               true,
		`\frac{}{}`:       true,
		`\sqrt{}`:         true,
	}
	for tex, want := range cases {
		root, ok := mtParse(tex)
		got := ok && mtHasContent(root)
		if got != want {
			t.Errorf("mtHasContent(%q) = %v, want %v", tex, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Painting (headless smoke tests)

func TestMathPaintSmoke(t *testing.T) {
	var painted bool
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
			painted = paintMath(p, `E = mc^2`, r, ui.RGBA(0, 0, 0, 1), 20)
		})
	}, 400, 200)
	tt.Frame()
	if !painted {
		t.Fatal("paintMath reported no supported content for E = mc^2")
	}
}

func TestMathPaintEmptyReturnsFalse(t *testing.T) {
	var results []bool
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tex := range []string{"", "   ", `\displaystyle`} {
				results = append(results, paintMath(p, tex, r, ui.RGBA(0, 0, 0, 1), 20))
			}
		})
	}, 300, 120)
	tt.Frame()
	if len(results) < 3 {
		t.Fatalf("draw ran with %d results, want at least 3", len(results))
	}
	for i, got := range results {
		if got {
			t.Errorf("paintMath result %d = true, want false", i)
		}
	}
}

func TestMathPaintMalformedNoPanic(t *testing.T) {
	bad := []string{
		`\`, `\frac{`, `\sqrt[`, `\left(`, `x^{`, `\text{unclosed`,
		`{`, `}`, `^`, `_`, `$`, `\\`, strings.Repeat("{", 200),
	}
	sizes := []float32{18, 0, -2, float32(math.NaN())}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tex := range bad {
				for _, size := range sizes {
					paintMath(p, tex, r, ui.RGBA(0, 0, 0, 1), size)
				}
			}
			paintMath(nil, `x`, r, ui.RGBA(0, 0, 0, 1), 12)
			paintMath(p, `x`, ui.Rect{}, ui.RGBA(0, 0, 0, 1), 12)
		})
	}, 400, 200)
	tt.Frame()
}

func TestMathPaintNoPainterReturnsFalse(t *testing.T) {
	if paintMath(nil, `x^2`, ui.Rect{X: 0, Y: 0, W: 10, H: 10}, ui.RGBA(0, 0, 0, 1), 20) {
		t.Fatal("paintMath with a nil painter should return false")
	}
}

func TestMathMalformedRandomNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []rune("abc012{}^_\\&%$[]()+-= /|.,")
	inputs := make([]string, 0, 400)
	for i := 0; i < 400; i++ {
		var b strings.Builder
		for j, n := 0, rng.Intn(48); j < n; j++ {
			b.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		inputs = append(inputs, b.String())
	}
	for _, tex := range inputs {
		w, h := mathIntrinsicSize(tex, 16)
		if !(w > 0) || !(h > 0) {
			t.Fatalf("mathIntrinsicSize(%q) = (%v, %v)", tex, w, h)
		}
		_ = mathFallbackText(tex)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tex := range inputs {
				paintMath(p, tex, r, ui.RGBA(0, 0, 0, 1), 16)
			}
		})
	}, 300, 200)
	tt.Frame()
}
