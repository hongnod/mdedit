package mdedit

import "testing"

func TestStringsFallback(t *testing.T) {
	got := (Strings{Bold: "粗"}).withDefaults()
	if got.Bold != "粗" {
		t.Fatalf("bold = %q", got.Bold)
	}
	if got.Italic == "" || got.Undo == "" {
		t.Fatalf("defaults missing: %+v", got)
	}
}
