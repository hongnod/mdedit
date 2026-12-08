package mdedit

import (
	"path/filepath"
	"testing"
)

func TestStateFileRoundTrip(t *testing.T) {
	ed := New(Options{Markdown: "# T\n\nbody **bold**"})
	ed.focus = ed.blocks[1]
	ed.blocks[1].rich.caret = 4
	ed.scroll.X, ed.scroll.Y = 3, 120
	path := filepath.Join(t.TempDir(), "session.json")
	if err := ed.SaveStateFile(path); err != nil {
		t.Fatal(err)
	}
	got := New(Options{Markdown: ""})
	if err := got.LoadStateFile(path); err != nil {
		t.Fatal(err)
	}
	if got.Markdown() != ed.Markdown() {
		t.Fatalf("markdown = %q, want %q", got.Markdown(), ed.Markdown())
	}
	if got.scroll.Y != 120 || got.focus == nil || got.focus.rich.caret != 4 {
		t.Fatalf("state = scroll %v focus %v", got.scroll, got.focus)
	}
}
