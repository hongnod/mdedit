package mdedit

import "github.com/egoist/mygo/ui"

// Theme holds the typography the editor draws with. Colors come from the
// host's mygo theme; this only covers what Markdown adds on top.
type Theme struct {
	Body ui.Font
	Mono ui.Font
	H1   float32
	H2   float32
	H3   float32
	H4   float32
	H5   float32
	H6   float32
}

func DefaultTheme() *Theme {
	return &Theme{
		Body: ui.Font{Size: 17, LineHeight: 1.6},
		Mono: ui.Font{Family: "monospace", Size: 15, LineHeight: 1.5},
		H1:   32, H2: 24, H3: 20, H4: 18, H5: 16, H6: 14,
	}
}

func (t *Theme) heading(level int) float32 {
	switch level {
	case 1:
		return t.H1
	case 2:
		return t.H2
	case 3:
		return t.H3
	case 4:
		return t.H4
	case 5:
		return t.H5
	default:
		return t.H6
	}
}
