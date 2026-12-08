package mdedit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	md := "# Title\n\nHello **bold** world.\n\n- item\n"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) < 3 {
		t.Fatalf("blocks = %d", len(ed.blocks))
	}
	ed.scroll.X = 12
	ed.scroll.Y = 34
	ed.focus = ed.blocks[1]
	ed.focus.rich.caret = 3
	ed.focus.rich.anchor = 1

	state := ed.State()
	if state.Version != 1 {
		t.Fatalf("version = %d", state.Version)
	}
	if state.Markdown != ed.Markdown() {
		t.Fatalf("markdown = %q, want %q", state.Markdown, ed.Markdown())
	}
	if state.ScrollX != 12 || state.ScrollY != 34 {
		t.Fatalf("scroll = %v,%v", state.ScrollX, state.ScrollY)
	}
	if state.Focus != 1 {
		t.Fatalf("focus = %d", state.Focus)
	}
	if state.Caret != 3 || state.Anchor != 1 {
		t.Fatalf("caret/anchor = %d/%d", state.Caret, state.Anchor)
	}
	if state.SourceMode {
		t.Fatal("source mode on")
	}

	data, err := ed.MarshalState()
	if err != nil {
		t.Fatalf("MarshalState: %v", err)
	}
	if !strings.Contains(string(data), "\n  \"markdown\"") {
		t.Fatalf("state is not indented JSON: %s", data)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("state is not valid JSON: %v", err)
	}
	if v, ok := decoded["version"].(float64); !ok || v != 1 {
		t.Fatalf("json version = %#v", decoded["version"])
	}

	restored := New(Options{Markdown: "different document"})
	if err := restored.UnmarshalState(data); err != nil {
		t.Fatalf("UnmarshalState: %v", err)
	}
	if got, want := restored.Markdown(), ed.Markdown(); got != want {
		t.Fatalf("markdown = %q, want %q", got, want)
	}
	if restored.scroll.X != 12 || restored.scroll.Y != 34 {
		t.Fatalf("scroll = %v,%v", restored.scroll.X, restored.scroll.Y)
	}
	if idx := restored.indexOf(restored.focus); idx != 1 {
		t.Fatalf("focus block = %d, want 1", idx)
	}
	if restored.focus.rich.caret != 3 || restored.focus.rich.anchor != 1 {
		t.Fatalf("caret/anchor = %d/%d", restored.focus.rich.caret, restored.focus.rich.anchor)
	}
	if restored.SourceMode() {
		t.Fatal("restored into source mode")
	}
}

func TestStateSourceModeRoundTrip(t *testing.T) {
	md := "# Title\n\nBody text here."
	ed := New(Options{Markdown: md})
	ed.ToggleSource()
	if !ed.SourceMode() {
		t.Fatal("not in source mode")
	}
	ed.sourceRT.caret = 5
	ed.sourceRT.anchor = 2

	state := ed.State()
	if !state.SourceMode {
		t.Fatal("state lost source mode")
	}
	if state.SourceCaret != 5 || state.SourceAnchor != 2 {
		t.Fatalf("source caret/anchor = %d/%d", state.SourceCaret, state.SourceAnchor)
	}
	if state.Markdown != md {
		t.Fatalf("state markdown = %q", state.Markdown)
	}

	data, err := ed.MarshalState()
	if err != nil {
		t.Fatalf("MarshalState: %v", err)
	}
	restored := New(Options{})
	if err := restored.UnmarshalState(data); err != nil {
		t.Fatalf("UnmarshalState: %v", err)
	}
	if !restored.SourceMode() {
		t.Fatal("source mode not restored")
	}
	if restored.sourceRT == nil {
		t.Fatal("source buffer missing")
	}
	if restored.sourceRT.caret != 5 || restored.sourceRT.anchor != 2 {
		t.Fatalf("source caret/anchor = %d/%d", restored.sourceRT.caret, restored.sourceRT.anchor)
	}
	if restored.Markdown() != md {
		t.Fatalf("source text = %q", restored.Markdown())
	}
}

func TestStateRestoreLeavesSourceMode(t *testing.T) {
	ed := New(Options{Markdown: "text"})
	ed.ToggleSource()
	if err := ed.RestoreState(EditorState{Markdown: "other text", Version: 1}); err != nil {
		t.Fatalf("RestoreState: %v", err)
	}
	if ed.SourceMode() {
		t.Fatal("source mode still on")
	}
	if ed.Markdown() != "other text" {
		t.Fatalf("markdown = %q", ed.Markdown())
	}
}

func TestStateStaleFocusClamps(t *testing.T) {
	md := "# a\n\nb\n\nc"
	ed := New(Options{Markdown: md})
	if len(ed.blocks) != 3 {
		t.Fatalf("blocks = %d", len(ed.blocks))
	}
	state := EditorState{Markdown: md, Focus: 99, Caret: 999, Anchor: -4, Version: 1}
	if err := ed.RestoreState(state); err != nil {
		t.Fatalf("RestoreState: %v", err)
	}
	idx := ed.indexOf(ed.focus)
	if idx != len(ed.blocks)-1 {
		t.Fatalf("focus = %d, want %d", idx, len(ed.blocks)-1)
	}
	rt := ed.focus.rich
	if rt == nil {
		t.Fatal("focused block has no rich text")
	}
	if rt.caret != len(rt.text) {
		t.Fatalf("caret = %d, want %d", rt.caret, len(rt.text))
	}
	if rt.anchor != 0 {
		t.Fatalf("anchor = %d, want 0", rt.anchor)
	}

	// A negative focus means no block is focused.
	state.Focus = -1
	if err := ed.RestoreState(state); err != nil {
		t.Fatalf("RestoreState: %v", err)
	}
	if ed.focus != nil {
		t.Fatalf("focus = %v, want nil", ed.focus)
	}
	if got := ed.State().Focus; got != -1 {
		t.Fatalf("state focus = %d, want -1", got)
	}
}

func TestStateMalformedJSONKeepsDocument(t *testing.T) {
	ed := New(Options{Markdown: "# keep me\n\nunchanged"})
	before := ed.Markdown()

	if err := ed.UnmarshalState([]byte("{not json")); err == nil {
		t.Fatal("malformed JSON accepted")
	}
	if got := ed.Markdown(); got != before {
		t.Fatalf("document changed after malformed JSON: %q", got)
	}

	if err := ed.UnmarshalState([]byte(`{"markdown":"# replaced","version":7}`)); err == nil {
		t.Fatal("unknown version accepted")
	}
	if got := ed.Markdown(); got != before {
		t.Fatalf("document changed after bad version: %q", got)
	}

	// Version 0 is what a state written before the version field looks like.
	if err := ed.UnmarshalState([]byte(`{"markdown":"# v0"}`)); err != nil {
		t.Fatalf("version 0 rejected: %v", err)
	}
	if got := ed.Markdown(); got != "# v0" {
		t.Fatalf("markdown = %q", got)
	}
}

func TestStateEmptyAndNilEditor(t *testing.T) {
	ed := New(Options{})
	ed.focus = nil
	state := ed.State()
	if state.Focus != -1 {
		t.Fatalf("focus = %d, want -1", state.Focus)
	}
	if state.Version != 1 {
		t.Fatalf("version = %d", state.Version)
	}
	if err := ed.RestoreState(state); err != nil {
		t.Fatalf("RestoreState: %v", err)
	}
	if err := ed.UnmarshalState([]byte(`{"markdown":"","focus":0,"caret":0,"anchor":0}`)); err != nil {
		t.Fatalf("empty state: %v", err)
	}

	var nilEditor *Editor
	if _, err := nilEditor.MarshalState(); err == nil {
		t.Fatal("nil editor marshaled")
	}
	if err := nilEditor.UnmarshalState([]byte(`{}`)); err == nil {
		t.Fatal("nil editor unmarshaled")
	}
}
