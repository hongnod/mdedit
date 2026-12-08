package mdedit

// Native painting for f1sherb0y/mermaid-go's scene model: paths, text and
// groups, so the diagram is drawn by mygo's Painter instead of being
// rasterized. It scales sharply and Chinese labels use mygo's text system.

import (
	"math"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/f1sherb0y/mermaid-go"
	_ "github.com/f1sherb0y/mermaid-go/diagrams"
	"github.com/f1sherb0y/mermaid-go/scene"
	"github.com/f1sherb0y/mermaid-go/text"
)

// mermaidSceneTypes lists the diagram headers the native scene renderer
// supports. Sequence and mindmap stay with mermaiddraw.go; types that are
// missing here show their source (or use another renderer).
var mermaidSceneTypes = map[string]bool{
	"flowchart":          true,
	"graph":              true,
	"sequencediagram":    true,
	"classdiagram":       true,
	"statediagram-v2":    true,
	"erdiagram":          true,
	"requirementdiagram": true,
	"architecture-beta":  true,
	"gantt":              true,
	"xychart-beta":       true,
	"journey":            true,
	"gitgraph":           true,
	"pie":                true,
	"quadrantchart":      true,
	"radar-beta":         true,
	"sankey-beta":        true,
	"packet-beta":        true,
	"timeline":           true,
	"treemap":            true,
	"treemap-beta":       true,
	"treeview":           true,
	"cynefin":            true,
	"info":               true,
}

func mermaidSceneType(src string) string {
	k := strings.ToLower(mermaidKind(src))
	if mermaidSceneTypes[k] {
		return k
	}
	return ""
}

// mermaidDrawable reports whether a pure-Go renderer can draw src.
func mermaidDrawable(src string) bool {
	return mermaidRenderable(src) || mermaidSceneType(src) != ""
}

// mermaidSceneFirst reports whether the native scene paints src before the
// pure-Go flowchart renderer. Flowcharts do, so that the diagram in the
// editor is drawn by the engine of its SVG export, and looks the same; the
// pure-Go renderer still paints them when the scene fails to parse. Sequences
// stay with mermaiddraw.go, which draws their notes and frames, and mindmaps
// with mermaidmind.go.
func mermaidSceneFirst(src string) bool {
	switch strings.ToLower(mermaidKind(src)) {
	case "flowchart", "graph":
		return true
	}
	return false
}

// mermaidSceneState holds the lazy fonts and parsed scene cache. It lives in
// this file so editor.go does not need the scene/font packages.
type mermaidSceneState struct {
	fonts  *text.Fonts
	scenes map[string]*scene.Scene
	errs   map[string]error
}

// mermaidSceneFonts lazily registers a sans family and a CJK fallback for the
// f1sherb0y scene renderer.
func (e *Editor) mermaidSceneFonts() *text.Fonts {
	if e.mermaidSceneState == nil {
		e.mermaidSceneState = &mermaidSceneState{}
	}
	if e.mermaidSceneState.fonts != nil {
		return e.mermaidSceneState.fonts
	}
	fs := text.NewFonts()
	latin := strings.TrimSpace(e.opts.MermaidFont)
	if latin == "" {
		latin = discoverMermaidLatinFont()
	}
	if latin != "" {
		for _, name := range []string{"arial", "trebuchet ms", "verdana", "sans-serif"} {
			_ = fs.AddFile(name, latin)
		}
	}
	reg, bold := discoverMermaidFonts()
	if strings.TrimSpace(e.opts.MermaidFont) != "" {
		reg = strings.TrimSpace(e.opts.MermaidFont)
	}
	if strings.TrimSpace(e.opts.MermaidBoldFont) != "" {
		bold = strings.TrimSpace(e.opts.MermaidBoldFont)
	}
	if reg != "" {
		_ = fs.AddFile("Microsoft YaHei", reg)
		if bold != "" && bold != reg {
			_ = fs.AddFile("Microsoft YaHei", bold)
		}
		fs.Fallback("Microsoft YaHei")
	}
	e.mermaidSceneState.fonts = fs
	return fs
}

func discoverMermaidLatinFont() string {
	for _, p := range []string{
		`C:\Windows\Fonts\arial.ttf`,
		`C:\Windows\Fonts\segoeui.ttf`,
		`/System/Library/Fonts/Helvetica.ttc`,
		`/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`,
		`/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf`,
	} {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// mermaidSVG renders src to an SVG image with the same engine as the
// on-screen scene, so the exported file and the editor's diagram agree.
// Labels with parentheses are quoted first, because Mermaid's parser reads
// them as unclosed shapes.
func (e *Editor) mermaidSVG(src string, dark bool) (string, error) {
	src = mermaidQuoteLabels(src)
	sc, err := renderMermaidScene(src, dark, e.mermaidSceneFonts())
	if err != nil {
		return "", err
	}
	return sc.SVG(), nil
}

// mermaidQuoteLabels quotes square-bracket node labels in flowcharts. Shapes
// whose delimiter starts with (, / or \ keep their own syntax.
func mermaidQuoteLabels(src string) string {
	kind := strings.ToLower(mermaidKind(src))
	if kind != "flowchart" && kind != "graph" {
		return src
	}
	lines := strings.Split(src, "\n")
	for n, line := range lines {
		var out strings.Builder
		for i := 0; i < len(line); i++ {
			if line[i] != '[' || (i+1 < len(line) && strings.ContainsRune("(/\\\"", rune(line[i+1]))) {
				out.WriteByte(line[i])
				continue
			}
			end := -1
			for j := i + 1; j < len(line); j++ {
				if line[j] == ']' && line[j-1] != '\\' {
					end = j
					break
				}
			}
			if end < 0 {
				out.WriteString(line[i:])
				break
			}
			label := line[i+1 : end]
			if strings.HasPrefix(label, "\"") && strings.HasSuffix(label, "\"") {
				out.WriteString(line[i : end+1])
				i = end
				continue
			}
			label = strings.ReplaceAll(label, `"`, `\"`)
			out.WriteString("[\"")
			out.WriteString(label)
			out.WriteString("\"]")
			i = end
		}
		lines[n] = out.String()
	}
	return strings.Join(lines, "\n")
}

func (e *Editor) mermaidScene(src string, dark bool) (*scene.Scene, bool) {
	if e.mermaidSceneState == nil {
		e.mermaidSceneState = &mermaidSceneState{}
	}
	st := e.mermaidSceneState
	if st.scenes == nil {
		st.scenes = map[string]*scene.Scene{}
		st.errs = map[string]error{}
	}
	key := mermaidSceneKey(src, dark)
	if sc, ok := st.scenes[key]; ok {
		return sc, sc != nil
	}
	if _, failed := st.errs[key]; failed {
		return nil, false
	}
	if mermaidSceneType(src) == "" {
		return nil, false
	}
	// The same quoting the SVG export uses: Mermaid's parser reads the
	// parentheses of a label such as HTTP(S) as an unclosed shape.
	sc, err := renderMermaidScene(mermaidQuoteLabels(src), dark, e.mermaidSceneFonts())
	if err != nil || sc == nil {
		st.errs[key] = err
		return nil, false
	}
	st.scenes[key] = sc
	return sc, true
}

func discoverMermaidFonts() (string, string) {
	type pair struct{ regular, bold string }
	candidates := []pair{
		{`C:\Windows\Fonts\msyh.ttc`, `C:\Windows\Fonts\msyhbd.ttc`},
		{`C:\Windows\Fonts\simhei.ttf`, `C:\Windows\Fonts\simhei.ttf`},
		{`/System/Library/Fonts/PingFang.ttc`, `/System/Library/Fonts/PingFang.ttc`},
		{`/System/Library/Fonts/STHeiti Light.ttc`, `/System/Library/Fonts/STHeiti Medium.ttc`},
		{`/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`, `/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc`},
		{`/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc`, `/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc`},
		{`/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc`, `/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc`},
	}
	for _, p := range candidates {
		if fileExists(p.regular) {
			if !fileExists(p.bold) {
				p.bold = p.regular
			}
			return p.regular, p.bold
		}
	}
	return "", ""
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func mermaidSceneKey(src string, dark bool) string {
	return "scene:" + boolKey(dark) + ":" + src
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func renderMermaidScene(src string, dark bool, fonts *text.Fonts) (sc *scene.Scene, err error) {
	defer func() {
		if r := recover(); r != nil {
			sc, err = nil, errMermaidScenePanic(r)
		}
	}()
	theme := "default"
	if dark {
		theme = "dark"
	}
	return mermaid.Render(src, mermaid.Options{
		Fonts:  fonts,
		Config: map[string]any{"theme": theme},
	})
}

type mermaidScenePanic string

func (e mermaidScenePanic) Error() string { return "mermaid scene: " + string(e) }

func errMermaidScenePanic(r any) error {
	if e, ok := r.(error); ok {
		return e
	}
	if s, ok := r.(string); ok {
		return mermaidScenePanic(s)
	}
	return mermaidScenePanic("render panic")
}

// mermaidSceneLayout returns the DIP size and scale used inside a diagram
// block.
func mermaidSceneLayout(sc *scene.Scene) (w, h, scale float32) {
	const maxW, maxH float32 = 680, 480
	vb := sc.ViewBox
	if vb.W <= 0 || vb.H <= 0 {
		return 0, 0, 0
	}
	scale = min(maxW/float32(vb.W), maxH/float32(vb.H))
	if scale > 2 {
		scale = 2
	}
	if scale <= 0 {
		scale = 1
	}
	return float32(vb.W) * scale, float32(vb.H) * scale, scale
}

func paintMermaidScene(p *ui.Painter, sc *scene.Scene, r ui.Rect, scale float32) {
	if sc == nil || scale <= 0 {
		return
	}
	if !sc.Background.IsNone() {
		p.Fill(r, sceneColor(sc.Background, 1), 0)
	}
	offX := r.X - float32(sc.ViewBox.X)*scale
	offY := r.Y - float32(sc.ViewBox.Y)*scale
	drawMermaidSceneItems(p, sc.Items, scene.Identity, 1, scale, offX, offY)
}

func drawMermaidSceneItems(p *ui.Painter, items []scene.Item, parent scene.Matrix, alpha, scale, offX, offY float32) {
	for _, item := range items {
		switch x := item.(type) {
		case *scene.Group:
			mat := x.Transform
			if !mat.IsIdentity() {
				mat = mat.Then(parent)
			} else {
				mat = parent
			}
			a := alpha
			if x.Opacity > 0 {
				a *= float32(x.Opacity)
			}
			drawMermaidSceneItems(p, x.Items, mat, a, scale, offX, offY)
		case *scene.Path:
			drawMermaidPath(p, x, parent, alpha, scale, offX, offY)
		case *scene.Text:
			drawMermaidText(p, x, parent, alpha, scale, offX, offY)
		}
	}
}

func drawMermaidPath(p *ui.Painter, x *scene.Path, m scene.Matrix, alpha, scale, offX, offY float32) {
	if len(x.Segs) == 0 {
		return
	}
	ms := matrixScale(m)
	if x.Shadow != nil && !x.Shadow.Color.IsNone() {
		sx := offX + float32(x.Shadow.DX)*scale*ms
		sy := offY + float32(x.Shadow.DY)*scale*ms
		sp := mermaidScenePath(x.Segs, m, scale, sx, sy)
		p.FillPath(sp, sceneColor(x.Shadow.Color, alpha))
	}
	path := mermaidScenePath(x.Segs, m, scale, offX, offY)
	path.FillRule(mermaidFillRule(x.EvenOdd))
	if !x.Fill.IsNone() {
		p.FillPath(path, sceneColor(x.Fill, alpha))
	}
	if !x.Stroke.IsNone() && x.StrokeWidth > 0 {
		path.Cap(mermaidCap(x.Cap)).Join(mermaidJoin(x.Join))
		if w := float32(x.StrokeWidth) * ms * scale; w > 0 {
			if len(x.Dash) > 0 {
				dash := make([]float32, len(x.Dash))
				for i, d := range x.Dash {
					dash[i] = float32(d) * ms * scale
				}
				path.Dash(0, dash...)
			}
			p.StrokePath(path, w, sceneColor(x.Stroke, alpha))
		}
	}
}

func mermaidScenePath(segs []scene.Seg, m scene.Matrix, scale, offX, offY float32) *ui.Path {
	path := &ui.Path{}
	pt := func(q scene.Pt) (float32, float32) {
		x, y := m.Apply(q.X, q.Y)
		return float32(x)*scale + offX, float32(y)*scale + offY
	}
	for _, s := range segs {
		switch s.Op {
		case scene.MoveTo:
			x, y := pt(s.P[0])
			path.MoveTo(x, y)
		case scene.LineTo:
			x, y := pt(s.P[0])
			path.LineTo(x, y)
		case scene.QuadTo:
			cx, cy := pt(s.P[0])
			x, y := pt(s.P[1])
			path.QuadTo(cx, cy, x, y)
		case scene.CubeTo:
			c1x, c1y := pt(s.P[0])
			c2x, c2y := pt(s.P[1])
			x, y := pt(s.P[2])
			path.CubeTo(c1x, c1y, c2x, c2y, x, y)
		case scene.Close:
			path.Close()
		}
	}
	return path
}

func drawMermaidText(p *ui.Painter, x *scene.Text, m scene.Matrix, alpha, scale, offX, offY float32) {
	if len(x.Runs) == 0 || x.Size <= 0 {
		return
	}
	px, py := m.Apply(x.X, x.Y)
	x0, y0 := float32(px)*scale+offX, float32(py)*scale+offY
	ms := matrixScale(m)
	size := float32(x.Size) * scale * ms
	if size < 1 {
		size = 1
	}
	spans := make([]ui.Span, 0, len(x.Runs))
	for _, run := range x.Runs {
		if run.Text == "" {
			continue
		}
		s := ui.Span{
			Text:      run.Text,
			Weight:    run.Weight,
			Italic:    run.Italic,
			Underline: run.Underline,
		}
		if !run.Color.IsNone() {
			s.Color = sceneColor(run.Color, alpha)
		}
		spans = append(spans, s)
	}
	if len(spans) == 0 {
		return
	}
	font := ui.Font{Family: "sans-serif", Size: size}
	lay := ui.ShapeRichText(spans, font, 100000)
	w, _ := lay.Size()
	dx := float32(0)
	switch x.Anchor {
	case scene.Middle:
		dx = -w / 2
	case scene.End:
		dx = -w
	}
	dy := -size * 0.8
	switch x.Baseline {
	case scene.Central:
		dy = -size * 0.5
	case scene.MiddleBaseline:
		dy = -size * 0.6
	case scene.Hanging:
		dy = 0
	}
	col := sceneColor(x.Color, alpha)
	angle := x.Rotate
	if !m.IsIdentity() {
		angle += math.Atan2(m.B, m.A) * 180 / math.Pi
	}
	if angle != 0 {
		p.Transform(ui.Rotation(float32(angle)), x0, y0, func() {
			p.TextLayout(lay, x0+dx, y0+dy, col)
		})
		return
	}
	p.TextLayout(lay, x0+dx, y0+dy, col)
}

func sceneColor(c scene.Color, alpha float32) ui.Color {
	a := float32(c.A) * alpha
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	return ui.RGBA(c.R, c.G, c.B, a)
}

func matrixScale(m scene.Matrix) float32 {
	d := math.Abs(m.A*m.D - m.B*m.C)
	if d <= 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return 1
	}
	return float32(math.Sqrt(d))
}

func mermaidFillRule(even bool) ui.FillRule {
	if even {
		return ui.EvenOdd
	}
	return ui.NonZero
}

func mermaidCap(c scene.Cap) ui.LineCap {
	switch c {
	case scene.RoundCap:
		return ui.RoundCap
	case scene.SquareCap:
		return ui.SquareCap
	default:
		return ui.ButtCap
	}
}

func mermaidJoin(j scene.Join) ui.LineJoin {
	switch j {
	case scene.RoundJoin:
		return ui.RoundJoin
	case scene.BevelJoin:
		return ui.BevelJoin
	default:
		return ui.MiterJoin
	}
}
