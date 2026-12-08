package mdedit

import (
	"bytes"
	"strings"
	"testing"
)

func stringsJSONModified(mut func(*Strings)) Strings {
	s := DefaultStrings()
	mut(&s)
	return s
}

func TestLoadStringsJSON(t *testing.T) {
	defaults := DefaultStrings()
	tests := []struct {
		name  string
		input string
		want  func(Strings) bool
	}{
		{
			name:  "empty object uses defaults",
			input: `{}`,
			want:  func(s Strings) bool { return s == defaults },
		},
		{
			name:  "json null uses defaults",
			input: `null`,
			want:  func(s Strings) bool { return s == defaults },
		},
		{
			name:  "partial override",
			input: `{"Bold":"BB","SourceTitle":"Source","Render":"Draw"}`,
			want: func(s Strings) bool {
				return s.Bold == "BB" && s.SourceTitle == "Source" && s.Render == "Draw" &&
					s.Italic == defaults.Italic && s.Undo == defaults.Undo
			},
		},
		{
			name:  "lower camel aliases",
			input: `{"bold":"Bold!","h1":"Heading 1","sourceTitle":"Source!","editor":"Editor!","render":"Render!"}`,
			want: func(s Strings) bool {
				return s.Bold == "Bold!" && s.H1 == "Heading 1" && s.SourceTitle == "Source!" &&
					s.Editor == "Editor!" && s.Render == "Render!"
			},
		},
		{
			name:  "comments with url",
			input: "// labels\n{\n  \"LinkText\":\"https://example.com//docs\",\n  /* bold */ \"Bold\":\"Bold\"\n}\n",
			want: func(s Strings) bool {
				return s.LinkText == "https://example.com//docs" && s.Bold == "Bold"
			},
		},
		{
			name:  "escaped quote before comment marker",
			input: `{"Bold":"a\"//b"}`,
			want:  func(s Strings) bool { return s.Bold == `a"//b` },
		},
		{
			name:  "trailing comma",
			input: `{"Bold":"B","Table":"Table",}`,
			want: func(s Strings) bool {
				return s.Bold == "B" && s.Table == "Table" && s.TableRow == defaults.TableRow
			},
		},
		{
			name:  "unknown keys ignored",
			input: `{"NotAField":"x","Bold":"B"}`,
			want:  func(s Strings) bool { return s.Bold == "B" && s.Italic == defaults.Italic },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadStringsJSON([]byte(tt.input))
			if err != nil {
				t.Fatalf("LoadStringsJSON(%q) error: %v", tt.input, err)
			}
			if !tt.want(got) {
				t.Fatalf("LoadStringsJSON(%q) = %+v", tt.input, got)
			}
		})
	}
}

func TestApplyStringsJSON(t *testing.T) {
	nullKeeps := stringsJSONModified(func(s *Strings) {
		s.Bold = "X"
		s.Italic = "Y"
	})
	nullKeeps.Bold = "X"
	nullKeeps.Italic = "Y"

	keepMissing := stringsJSONModified(func(s *Strings) {
		s.Bold = "X"
		s.Italic = "Y"
		s.H1 = "One"
	})
	keepMissing.Bold = "X"
	keepMissing.Italic = "Y"
	keepMissing.H1 = "One"

	tests := []struct {
		name    string
		base    Strings
		input   string
		want    Strings
		wantErr bool
	}{
		{
			name:  "null leaves the existing value",
			base:  Strings{Bold: "X", Italic: "Y"},
			input: `{"Bold":null}`,
			want:  nullKeeps,
		},
		{
			name:  "missing fields keep their value",
			base:  Strings{Bold: "X", Italic: "Y"},
			input: `{"H1":"One"}`,
			want:  keepMissing,
		},
		{
			name:  "empty value falls back to default",
			base:  Strings{Bold: "X"},
			input: `{"Bold":""}`,
			want:  DefaultStrings(),
		},
		{
			name:  "aliases merge",
			base:  Strings{},
			input: `{"bold":"Bold!","sourceTitle":"Source!","render":"Render!"}`,
			want: stringsJSONModified(func(s *Strings) {
				s.Bold = "Bold!"
				s.SourceTitle = "Source!"
				s.Render = "Render!"
			}),
		},
		{
			name:    "number value is an error",
			base:    DefaultStrings(),
			input:   `{"Bold":1}`,
			wantErr: true,
		},
		{
			name:    "array value is an error",
			base:    DefaultStrings(),
			input:   `{"Editor":[]}`,
			wantErr: true,
		},
		{
			name:    "invalid JSON is an error",
			base:    DefaultStrings(),
			input:   `{"Bold":`,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.base
			err := ApplyStringsJSON(&s, []byte(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ApplyStringsJSON(%q) = %+v, want error", tt.input, s)
				}
				return
			}
			if err != nil {
				t.Fatalf("ApplyStringsJSON(%q) error: %v", tt.input, err)
			}
			if s != tt.want {
				t.Fatalf("ApplyStringsJSON(%q) = %+v, want %+v", tt.input, s, tt.want)
			}
		})
	}

	t.Run("failed merge leaves receiver untouched", func(t *testing.T) {
		s := DefaultStrings()
		s.Bold = "X"
		before := s
		if err := ApplyStringsJSON(&s, []byte(`{"Bold":"Y","Table":42}`)); err == nil {
			t.Fatal("expected type error")
		}
		if s != before {
			t.Fatalf("strings changed after failed apply: %+v", s)
		}
	})

	t.Run("nil receiver errors instead of panicking", func(t *testing.T) {
		if err := ApplyStringsJSON(nil, []byte(`{"Bold":"B"}`)); err == nil {
			t.Fatal("ApplyStringsJSON(nil) succeeded")
		}
	})

	t.Run("valid values are unescaped", func(t *testing.T) {
		s := DefaultStrings()
		if err := ApplyStringsJSON(&s, []byte(`{"Quote":"a\nb"}`)); err != nil {
			t.Fatalf("ApplyStringsJSON error: %v", err)
		}
		if s.Quote != "a\nb" {
			t.Fatalf("Quote = %q", s.Quote)
		}
	})
}

func TestMarshalStringsJSONRoundTrip(t *testing.T) {
	s := Strings{
		Bold:        "Bold",
		H1:          "Heading 1",
		SourceTitle: "Source",
		Editor:      "Editor",
		Render:      "Render",
	}
	data, err := MarshalStringsJSON(s)
	if err != nil {
		t.Fatalf("MarshalStringsJSON error: %v", err)
	}
	if !bytes.Contains(data, []byte("\n  \"Bold\": \"Bold\"")) {
		t.Fatalf("output is not indented JSON or misses Bold:\n%s", data)
	}
	got, err := LoadStringsJSON(data)
	if err != nil {
		t.Fatalf("LoadStringsJSON error: %v", err)
	}
	if got != s.withDefaults() {
		t.Fatalf("round trip = %+v, want %+v", got, s.withDefaults())
	}
}

func TestMarshalStringsJSONDefaults(t *testing.T) {
	data, err := MarshalStringsJSON(Strings{})
	if err != nil {
		t.Fatalf("MarshalStringsJSON error: %v", err)
	}
	got, err := LoadStringsJSON(data)
	if err != nil {
		t.Fatalf("LoadStringsJSON error: %v", err)
	}
	if got != DefaultStrings() {
		t.Fatalf("round trip = %+v, want defaults", got)
	}
}

func TestStringsJSONErrorNamesField(t *testing.T) {
	var s Strings
	err := ApplyStringsJSON(&s, []byte(`{"SourceTitle":42}`))
	if err == nil || !strings.Contains(err.Error(), "SourceTitle") {
		t.Fatalf("error = %v, want it to name SourceTitle", err)
	}
}
