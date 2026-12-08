package mdedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// stateVersion is the EditorState schema this package writes. UnmarshalState
// also accepts version 0, which is a plain field set with no version key.
const stateVersion = 1

// EditorState is a serializable snapshot of the editor's view state.
//
// Markdown is the document itself; the remaining fields are only how it is
// being viewed: the scroll offset, the focused block (an index into the
// editor's blocks, -1 for none), the selection inside that block, and the
// source view's own selection. Indices are rune offsets.
type EditorState struct {
	Markdown   string  `json:"markdown"`
	ScrollX    float32 `json:"scrollX"`
	ScrollY    float32 `json:"scrollY"`
	Focus      int     `json:"focus"`  // index into e.blocks, -1 for none
	Caret      int     `json:"caret"`  // rune offset in the focused block
	Anchor     int     `json:"anchor"` //
	SourceMode bool    `json:"sourceMode"`

	SourceCaret  int `json:"sourceCaret"`
	SourceAnchor int `json:"sourceAnchor"`

	// Version is the schema version; State writes 1. UnmarshalState accepts
	// 0 (fields written before the version was added) and 1.
	Version int `json:"version"`
}

// State returns a snapshot of the editor's Markdown and view state. The
// editor's blocks are untouched.
func (e *Editor) State() EditorState {
	s := EditorState{Version: stateVersion, Focus: -1}
	if e == nil {
		return s
	}
	s.Markdown = e.Markdown()
	s.ScrollX, s.ScrollY = e.scroll.X, e.scroll.Y
	if idx := e.indexOf(e.focus); idx >= 0 {
		s.Focus = idx
		if e.focus != nil && e.focus.rich != nil {
			s.Caret = e.focus.rich.caret
			s.Anchor = e.focus.rich.anchor
		}
	}
	s.SourceMode = e.sourceMode
	if e.sourceRT != nil {
		s.SourceCaret = e.sourceRT.caret
		s.SourceAnchor = e.sourceRT.anchor
	}
	return s
}

// RestoreState replaces the document and the view state from s.
//
// Stale indices never fail: the Markdown is parsed first, then focus and the
// caret/anchor are clamped to the blocks that now exist, and the scroll
// offset is restored as given. A Focus below zero leaves no block focused;
// one past the end focuses the last block. When s.SourceMode is set, the
// source view is entered and its selection clamped to the source text.
func (e *Editor) RestoreState(s EditorState) error {
	if e == nil {
		return errors.New("mdedit: cannot restore state into a nil editor")
	}
	// Leave the source view first: its buffer would otherwise be what
	// Markdown() reports, and SetMarkdown would leave it stale.
	e.sourceMode = false
	e.sourceRT = nil
	e.sourceText = ""

	e.SetMarkdown(s.Markdown)
	e.scroll.X = s.ScrollX
	e.scroll.Y = s.ScrollY

	switch {
	case s.Focus < 0 || len(e.blocks) == 0:
		e.focus = nil
	case s.Focus >= len(e.blocks):
		e.focus = e.blocks[len(e.blocks)-1]
	default:
		e.focus = e.blocks[s.Focus]
	}
	if e.focus != nil && e.focus.rich != nil {
		rt := e.focus.rich
		rt.caret = stateClamp(s.Caret, 0, len(rt.text))
		rt.anchor = stateClamp(s.Anchor, 0, len(rt.text))
		rt.syncTyping()
		rt.wantFocus = true
	}

	if s.SourceMode {
		e.ToggleSource()
		if e.sourceRT != nil {
			rt := e.sourceRT
			rt.caret = stateClamp(s.SourceCaret, 0, len(rt.text))
			rt.anchor = stateClamp(s.SourceAnchor, 0, len(rt.text))
			rt.syncTyping()
		}
	}
	return nil
}

// MarshalState encodes State as indented JSON.
func (e *Editor) MarshalState() ([]byte, error) {
	if e == nil {
		return nil, errors.New("mdedit: cannot marshal state of a nil editor")
	}
	return json.MarshalIndent(e.State(), "", "  ")
}

// UnmarshalState decodes an EditorState and restores it.
//
// Malformed JSON and an unknown version return an error without changing the
// document, because the state is decoded and checked before it is applied.
func (e *Editor) UnmarshalState(b []byte) error {
	var s EditorState
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("mdedit: decode editor state: %w", err)
	}
	if s.Version != 0 && s.Version != stateVersion {
		return fmt.Errorf("mdedit: unsupported editor state version %d", s.Version)
	}
	return e.RestoreState(s)
}

// stateClamp limits v to [lo, hi], tolerating an inverted range.
func stateClamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SaveStateFile writes State as JSON to path, for host-managed session
// persistence. The document itself is included in the snapshot.
func (e *Editor) SaveStateFile(path string) error {
	b, err := e.MarshalState()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("mdedit: save editor state: %w", err)
	}
	return nil
}

// LoadStateFile restores a snapshot written by SaveStateFile.
func (e *Editor) LoadStateFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("mdedit: load editor state: %w", err)
	}
	return e.UnmarshalState(b)
}
