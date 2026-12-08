package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestThemeTypography(t *testing.T) {
	ed := New(Options{
		Markdown: "# H\n\ntext\n\n```go\nx\n```\n",
		Theme: &Theme{
			Body: ui.Font{Size: 20, LineHeight: 1.7},
			Mono: ui.Font{Family: "monospace", Size: 12},
			H1:   40, H2: 26, H3: 22, H4: 19, H5: 17, H6: 16,
		},
	})
	if got := ed.blocks[0].rich.font.Size; got != 40 {
		t.Fatalf("heading size = %v", got)
	}
	if got := ed.blocks[1].rich.font.Size; got != 20 {
		t.Fatalf("body size = %v", got)
	}
	if got := ed.blocks[2].rich.font.Size; got != 12 {
		t.Fatalf("code size = %v", got)
	}
}
