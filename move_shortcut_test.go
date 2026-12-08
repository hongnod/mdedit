package mdedit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMoveBlockShortcut(t *testing.T) {
	ed := New(Options{Markdown: "a\n\nb"})
	ed.focus = ed.blocks[0]
	ev := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyDown, Mods: ui.Cmd | ui.Shift}
	if !ed.blocks[0].rich.key(ev) {
		t.Fatal("shortcut not handled")
	}
	if got := ed.Markdown(); got != "b\n\na" {
		t.Fatalf("markdown = %q", got)
	}
}
