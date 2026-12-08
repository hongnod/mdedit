package mdedit

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestJSONCStripJSONComments(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"line comment", "// head\n{\"a\":1}", `{"a":1}`},
		{"line comment after value", `{"a":1} // tail`, `{"a":1}`},
		{"url in string", `{"url":"http://example.com//x"} // tail`, `{"url":"http://example.com//x"}`},
		{"escaped quote then slashes", `{"url":"a\"//b"}`, `{"url":"a\"//b"}`},
		{"block comment", `{"a":/* note */1}`, `{"a":1}`},
		{"block comment before close", `{"a":1/* note */}`, `{"a":1}`},
		{"trailing comma object", `{"a":1,}`, `{"a":1}`},
		{"trailing comma array", `{"a":[1,2,],}`, `{"a":[1,2]}`},
		{"comment hides trailing comma", "{\"a\":1, // note\n}", `{"a":1}`},
		{"bom", "\ufeff{\"a\":1}", `{"a":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got, want any
			if err := json.Unmarshal(stripJSONComments([]byte(tt.input)), &got); err != nil {
				t.Fatalf("stripJSONComments(%q) is not valid JSON: %v", tt.input, err)
			}
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatalf("bad test: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("stripJSONComments(%q) = %#v, want %#v", tt.input, got, want)
			}
		})
	}
}

func TestLoadThemeJSON(t *testing.T) {
	defaults := DefaultTheme()
	tests := []struct {
		name  string
		input string
		want  func(*Theme) bool
	}{
		{
			name:  "empty object uses defaults",
			input: `{}`,
			want:  func(t *Theme) bool { return *t == *defaults },
		},
		{
			name:  "whitespace only object uses defaults",
			input: " \n\t{ }\n",
			want:  func(t *Theme) bool { return *t == *defaults },
		},
		{
			name:  "json null uses defaults",
			input: `null`,
			want:  func(t *Theme) bool { return *t == *defaults },
		},
		{
			name:  "partial body keeps other defaults",
			input: `{"body":{"size":18}}`,
			want: func(t *Theme) bool {
				return t.Body.Size == 18 && t.Body.LineHeight == defaults.Body.LineHeight &&
					t.Body.Family == defaults.Body.Family && t.H1 == defaults.H1
			},
		},
		{
			name:  "partial mono keeps other defaults",
			input: `{"mono":{"size":12}}`,
			want: func(t *Theme) bool {
				return t.Mono.Size == 12 && t.Mono.Family == "monospace" && t.Mono.LineHeight == 1.5
			},
		},
		{
			name:  "font family",
			input: `{"body":{"family":"Inter"}}`,
			want:  func(t *Theme) bool { return t.Body.Family == "Inter" && t.Body.Size == defaults.Body.Size },
		},
		{
			name:  "font weight",
			input: `{"mono":{"weight":700}}`,
			want:  func(t *Theme) bool { return t.Mono.Weight == 700 && t.Mono.Size == defaults.Mono.Size },
		},
		{
			name:  "snake case aliases",
			input: `{"body":{"font_family":"Inter","font_size":17,"line_height":1.8},"mono":{"font_size":13,"line_height":1.4}}`,
			want: func(t *Theme) bool {
				return t.Body.Family == "Inter" && t.Body.Size == 17 && t.Body.LineHeight == 1.8 &&
					t.Mono.Size == 13 && t.Mono.LineHeight == 1.4
			},
		},
		{
			name:  "camel case aliases",
			input: `{"body":{"fontFamily":"Inter","fontSize":17,"lineHeight":1.8},"mono":{"fontFamily":"JetBrains Mono","fontSize":13,"lineHeight":1.4}}`,
			want: func(t *Theme) bool {
				return t.Body.Family == "Inter" && t.Body.Size == 17 && t.Body.LineHeight == 1.8 &&
					t.Mono.Family == "JetBrains Mono" && t.Mono.Size == 13 && t.Mono.LineHeight == 1.4
			},
		},
		{
			name:  "pascal case and underscore aliases",
			input: `{"mono":{"LineHeight":1.7,"Size":12,"font_Family":"Mono"}}`,
			want: func(t *Theme) bool {
				return t.Mono.LineHeight == 1.7 && t.Mono.Size == 12 && t.Mono.Family == "Mono"
			},
		},
		{
			name:  "all headings",
			input: `{"h1":36,"h2":30,"h3":24,"h4":20,"h5":18,"h6":15}`,
			want: func(t *Theme) bool {
				return t.H1 == 36 && t.H2 == 30 && t.H3 == 24 && t.H4 == 20 && t.H5 == 18 && t.H6 == 15
			},
		},
		{
			name:  "line and block comments",
			input: "// theme\n{\n  /* body */ \"h1\": 33 // heading\n}\n",
			want:  func(t *Theme) bool { return t.H1 == 33 && t.H2 == defaults.H2 },
		},
		{
			name:  "url in string is not a comment",
			input: `{"body":{"family":"https://example.com/fonts//mono"}}`,
			want: func(t *Theme) bool {
				return t.Body.Family == "https://example.com/fonts//mono"
			},
		},
		{
			name:  "escaped quote before comment marker",
			input: `{"body":{"family":"a\"//b"}}`,
			want:  func(t *Theme) bool { return t.Body.Family == `a"//b` },
		},
		{
			name:  "block comment marker inside string",
			input: `{"body":{"family":"A/*B*/C"}}`,
			want:  func(t *Theme) bool { return t.Body.Family == "A/*B*/C" },
		},
		{
			name:  "trailing commas",
			input: `{"h1":31,"body":{"size":15,},"mono":{"family":"Mono",},}`,
			want: func(t *Theme) bool {
				return t.H1 == 31 && t.Body.Size == 15 && t.Mono.Family == "Mono"
			},
		},
		{
			name:  "unknown top level keys are ignored",
			input: `{"background":"#fff","body":{"colour":"red","size":15},"h7":100}`,
			want: func(t *Theme) bool {
				return t.Body.Size == 15 && t.H1 == defaults.H1 && t.Body.Family == ""
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadThemeJSON([]byte(tt.input))
			if err != nil {
				t.Fatalf("LoadThemeJSON(%q) error: %v", tt.input, err)
			}
			if got == nil {
				t.Fatalf("LoadThemeJSON(%q) returned nil theme with nil error", tt.input)
			}
			if !tt.want(got) {
				t.Fatalf("LoadThemeJSON(%q) = %+v", tt.input, *got)
			}
		})
	}
}

func TestLoadThemeJSONErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		field string // expected in the error text, "" if not applicable
	}{
		{"invalid JSON", `{"h1":`, ""},
		{"not an object", `[1,2]`, ""},
		{"empty input", ``, ""},
		{"body not an object", `{"body":12}`, "body"},
		{"font family not a string", `{"body":{"family":12}}`, "body.family"},
		{"font size not a number", `{"body":{"size":"16"}}`, "body.size"},
		{"font size too small", `{"body":{"size":5}}`, "body.size"},
		{"font size too large", `{"body":{"size":300}}`, "body.size"},
		{"line height too small", `{"body":{"lineHeight":0.7}}`, "body.lineHeight"},
		{"line height too large", `{"mono":{"line_height":4.5}}`, "mono.line_height"},
		{"weight too small", `{"body":{"weight":99}}`, "body.weight"},
		{"weight too large", `{"mono":{"weight":901}}`, "mono.weight"},
		{"weight not an integer", `{"body":{"weight":400.5}}`, "body.weight"},
		{"heading too small", `{"h1":7}`, "h1"},
		{"heading too large", `{"h6":201}`, "h6"},
		{"NaN heading", `{"h1": NaN}`, ""},
		{"infinite heading", `{"h2": 1e999}`, "h2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadThemeJSON([]byte(tt.input))
			if err == nil {
				t.Fatalf("LoadThemeJSON(%q) = %+v, want error", tt.input, got)
			}
			if got != nil {
				t.Fatalf("LoadThemeJSON(%q) returned non-nil theme with error", tt.input)
			}
			if tt.field != "" && !strings.Contains(err.Error(), tt.field) {
				t.Fatalf("error %q does not name field %q", err, tt.field)
			}
		})
	}
}

func TestApplyThemeJSON(t *testing.T) {
	t.Run("nil target is accepted", func(t *testing.T) {
		if err := ApplyThemeJSON(nil, []byte(`{"h1":40,"body":{"size":18}}`)); err != nil {
			t.Fatalf("ApplyThemeJSON(nil) error: %v", err)
		}
		if err := ApplyThemeJSON(nil, []byte(`{"h1":999}`)); err == nil {
			t.Fatal("ApplyThemeJSON(nil) accepted an out-of-range heading")
		}
	})

	t.Run("merges without dropping fields", func(t *testing.T) {
		base := DefaultTheme()
		base.Body.Family = "Inter"
		base.Body.Size = 20
		base.Mono.Weight = 500
		base.H1 = 42
		base.H6 = 15

		err := ApplyThemeJSON(base, []byte(`{"h1":28,"body":{"lineHeight":1.9},"mono":{"family":"Fira Code"}}`))
		if err != nil {
			t.Fatalf("ApplyThemeJSON error: %v", err)
		}
		if base.H1 != 28 {
			t.Fatalf("H1 = %v, want 28", base.H1)
		}
		if base.Body.LineHeight != 1.9 {
			t.Fatalf("Body.LineHeight = %v, want 1.9", base.Body.LineHeight)
		}
		if base.Body.Family != "Inter" || base.Body.Size != 20 {
			t.Fatalf("Body lost fields: %+v", base.Body)
		}
		if base.Mono.Family != "Fira Code" || base.Mono.Weight != 500 || base.Mono.Size != 15 {
			t.Fatalf("Mono = %+v", base.Mono)
		}
		if base.H6 != 15 || base.H2 != 24 {
			t.Fatalf("headings = %+v", *base)
		}
	})

	t.Run("does not modify target on error", func(t *testing.T) {
		base := DefaultTheme()
		before := *base
		if err := ApplyThemeJSON(base, []byte(`{"h2":28,"h6":300}`)); err == nil {
			t.Fatal("expected out-of-range error")
		}
		if *base != before {
			t.Fatalf("theme changed after failed apply: %+v", *base)
		}
	})
}

func TestMarshalThemeJSONRoundTrip(t *testing.T) {
	t.Run("default theme", func(t *testing.T) {
		want := DefaultTheme()
		data, err := MarshalThemeJSON(want)
		if err != nil {
			t.Fatalf("MarshalThemeJSON error: %v", err)
		}
		if !bytes.Contains(data, []byte("\n  \"body\": {")) {
			t.Fatalf("output is not indented JSON:\n%s", data)
		}
		got, err := LoadThemeJSON(data)
		if err != nil {
			t.Fatalf("LoadThemeJSON error: %v", err)
		}
		if *got != *want {
			t.Fatalf("round trip = %+v, want %+v", *got, *want)
		}
	})

	t.Run("custom theme", func(t *testing.T) {
		want := &Theme{
			Body: ui.Font{Family: "Inter", Size: 16.5, LineHeight: 1.65, Weight: 400},
			Mono: ui.Font{Family: "JetBrains Mono", Size: 14, LineHeight: 1.5, Weight: 500},
			H1:   30, H2: 26, H3: 22, H4: 19, H5: 17, H6: 16,
		}
		data, err := MarshalThemeJSON(want)
		if err != nil {
			t.Fatalf("MarshalThemeJSON error: %v", err)
		}
		got, err := LoadThemeJSON(data)
		if err != nil {
			t.Fatalf("LoadThemeJSON error: %v", err)
		}
		if *got != *want {
			t.Fatalf("round trip = %+v, want %+v", *got, *want)
		}
	})

	t.Run("nil theme marshals defaults", func(t *testing.T) {
		data, err := MarshalThemeJSON(nil)
		if err != nil {
			t.Fatalf("MarshalThemeJSON(nil) error: %v", err)
		}
		got, err := LoadThemeJSON(data)
		if err != nil {
			t.Fatalf("LoadThemeJSON error: %v", err)
		}
		if *got != *DefaultTheme() {
			t.Fatalf("round trip = %+v, want defaults", *got)
		}
	})

	t.Run("non-finite value errors", func(t *testing.T) {
		bad := DefaultTheme()
		bad.H1 = float32(math.NaN())
		if _, err := MarshalThemeJSON(bad); err == nil {
			t.Fatal("MarshalThemeJSON accepted NaN")
		}
	})
}
