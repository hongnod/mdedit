package mdedit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// LoadThemeJSON parses a theme from JSON or JSONC (// and /* */ comments and
// trailing commas allowed). Missing fields keep the default theme's values.
func LoadThemeJSON(data []byte) (*Theme, error) {
	t := DefaultTheme()
	if err := ApplyThemeJSON(t, data); err != nil {
		return nil, err
	}
	return t, nil
}

// ApplyThemeJSON merges data into t, keeping fields the JSON omits. A nil t is
// treated as the default theme (the merge is validated and then discarded).
func ApplyThemeJSON(t *Theme, data []byte) error {
	target := t
	if target == nil {
		target = DefaultTheme()
	}
	// Apply to a copy so an error halfway through leaves t untouched.
	work := *target

	var in themeJSONInput
	if err := json.Unmarshal(stripJSONComments(data), &in); err != nil {
		return fmt.Errorf("theme: invalid JSON: %w", err)
	}

	if jsonValuePresent(in.Body) {
		if err := applyThemeFontJSON(&work.Body, in.Body, "body"); err != nil {
			return err
		}
	}
	if jsonValuePresent(in.Mono) {
		if err := applyThemeFontJSON(&work.Mono, in.Mono, "mono"); err != nil {
			return err
		}
	}

	headings := []struct {
		name string
		dst  *float32
		raw  json.RawMessage
	}{
		{"h1", &work.H1, in.H1},
		{"h2", &work.H2, in.H2},
		{"h3", &work.H3, in.H3},
		{"h4", &work.H4, in.H4},
		{"h5", &work.H5, in.H5},
		{"h6", &work.H6, in.H6},
	}
	for _, h := range headings {
		if err := applyThemeHeading(h.dst, h.raw, h.name); err != nil {
			return err
		}
	}
	if t != nil {
		*t = work
	}
	return nil
}

// MarshalThemeJSON writes the theme as indented JSON, for round trips.
func MarshalThemeJSON(t *Theme) ([]byte, error) {
	src := t
	if src == nil {
		src = DefaultTheme()
	}
	doc := themeJSONOutput{
		Body: themeFontOutput(src.Body),
		Mono: themeFontOutput(src.Mono),
		H1:   src.H1,
		H2:   src.H2,
		H3:   src.H3,
		H4:   src.H4,
		H5:   src.H5,
		H6:   src.H6,
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("theme: cannot marshal: %w", err)
	}
	return out, nil
}

type themeJSONInput struct {
	Body json.RawMessage `json:"body"`
	Mono json.RawMessage `json:"mono"`
	H1   json.RawMessage `json:"h1"`
	H2   json.RawMessage `json:"h2"`
	H3   json.RawMessage `json:"h3"`
	H4   json.RawMessage `json:"h4"`
	H5   json.RawMessage `json:"h5"`
	H6   json.RawMessage `json:"h6"`
}

type themeJSONFont struct {
	Family     string  `json:"family,omitempty"`
	Size       float32 `json:"size,omitempty"`
	LineHeight float32 `json:"lineHeight,omitempty"`
	Weight     int     `json:"weight,omitempty"`
}

type themeJSONOutput struct {
	Body *themeJSONFont `json:"body,omitempty"`
	Mono *themeJSONFont `json:"mono,omitempty"`
	H1   float32        `json:"h1,omitempty"`
	H2   float32        `json:"h2,omitempty"`
	H3   float32        `json:"h3,omitempty"`
	H4   float32        `json:"h4,omitempty"`
	H5   float32        `json:"h5,omitempty"`
	H6   float32        `json:"h6,omitempty"`
}

func themeFontOutput(f ui.Font) *themeJSONFont {
	return &themeJSONFont{
		Family:     f.Family,
		Size:       f.Size,
		LineHeight: f.LineHeight,
		Weight:     f.Weight,
	}
}

func applyThemeFontJSON(f *ui.Font, raw json.RawMessage, name string) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("theme: %s must be a font object: %w", name, err)
	}
	// Sort the keys so a document with several bad values always reports the
	// same field.
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		value := obj[key]
		if !jsonValuePresent(value) {
			continue
		}
		field := name + "." + key
		switch normalizeThemeFontKey(key) {
		case "family", "fontfamily":
			var family *string
			if err := json.Unmarshal(value, &family); err != nil {
				return fmt.Errorf("theme: %s must be a string: %w", field, err)
			}
			if family != nil {
				f.Family = *family
			}
		case "size", "fontsize":
			v, err := themeNumber(value, field)
			if err != nil {
				return err
			}
			if err := checkThemeRange(v, field, 6, 200); err != nil {
				return err
			}
			f.Size = float32(v)
		case "lineheight":
			v, err := themeNumber(value, field)
			if err != nil {
				return err
			}
			if err := checkThemeRange(v, field, 0.8, 4); err != nil {
				return err
			}
			f.LineHeight = float32(v)
		case "weight", "fontweight":
			v, err := themeNumber(value, field)
			if err != nil {
				return err
			}
			if v != math.Trunc(v) {
				return fmt.Errorf("theme: %s must be an integer weight, got %v", field, v)
			}
			if err := checkThemeRange(v, field, 100, 900); err != nil {
				return err
			}
			f.Weight = int(v)
		}
	}
	return nil
}

func applyThemeHeading(dst *float32, raw json.RawMessage, field string) error {
	if !jsonValuePresent(raw) {
		return nil
	}
	v, err := themeNumber(raw, field)
	if err != nil {
		return err
	}
	if err := checkThemeRange(v, field, 8, 200); err != nil {
		return err
	}
	*dst = float32(v)
	return nil
}

func themeNumber(raw json.RawMessage, field string) (float64, error) {
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, fmt.Errorf("theme: %s must be a number: %w", field, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("theme: %s must be finite", field)
	}
	return v, nil
}

func checkThemeRange(v float64, field string, min, max float64) error {
	if v < min || v > max {
		return fmt.Errorf("theme: %s = %v is out of range [%v, %v]", field, v, min, max)
	}
	return nil
}

// normalizeThemeFontKey folds the accepted spellings of a font field into one
// lookup key: "lineHeight", "line_height", "lineheight" and "LineHeight" all
// become "lineheight".
func normalizeThemeFontKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	var b strings.Builder
	b.Grow(len(key))
	for _, r := range key {
		if r == '_' || r == '-' || r == ' ' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func jsonValuePresent(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

// stripJSONComments turns JSONC into JSON: it removes // line comments and
// /* */ block comments (leaving string literals, including escaped quotes,
// untouched) and drops commas that trail an object or array. http:// URLs in
// strings therefore survive intact.
func stripJSONComments(data []byte) []byte {
	// Drop a UTF-8 BOM, which json.Unmarshal rejects.
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}

	out := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}

		switch {
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			i += 2
			for i < len(data) && data[i] != '\n' && data[i] != '\r' {
				i++
			}
			if i < len(data) {
				out = append(out, '\n')
			} else {
				i = len(data)
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			closed := false
			for i < len(data) {
				if data[i] == '*' && i+1 < len(data) && data[i+1] == '/' {
					i++ // leave the loop pointing at the '/'
					closed = true
					break
				}
				i++
			}
			if closed {
				out = append(out, ' ')
			} else {
				// An unterminated block comment swallows the rest; the input
				// is invalid JSONC either way, and json.Unmarshal will say so.
				out = append(out, ' ')
				i = len(data)
			}
		default:
			out = append(out, c)
		}
	}
	return removeTrailingCommas(out)
}

func removeTrailingCommas(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(data) {
				switch data[j] {
				case ' ', '\t', '\n', '\r':
					j++
					continue
				}
				break
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}
