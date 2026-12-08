package mdedit

import (
	"context"
	"strings"
	"testing"
)

type fakeSaveHost struct{}

func (fakeSaveHost) OpenLink(string) error { return nil }
func (fakeSaveHost) SaveImage(_ context.Context, _ []byte, name string) (string, error) {
	return "saved/" + name, nil
}

func TestPasteImage(t *testing.T) {
	ed := New(Options{Markdown: "first", Host: fakeSaveHost{}})
	ed.focus = ed.blocks[0]
	if !ed.PasteImage([]byte("png"), "a.png") {
		t.Fatal("paste image failed")
	}
	if got := ed.Markdown(); !strings.Contains(got, "![a.png](saved/a.png)") {
		t.Fatalf("markdown = %q", got)
	}
}
