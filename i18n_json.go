package mdedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// LoadStringsJSON parses UI strings from JSON/JSONC, filling missing fields
// from the Chinese defaults.
func LoadStringsJSON(data []byte) (Strings, error) {
	var s Strings
	if err := ApplyStringsJSON(&s, data); err != nil {
		return Strings{}, err
	}
	return s, nil
}

// ApplyStringsJSON merges data into s; missing fields keep s's value and then
// fall back to defaults for empty fields.
func ApplyStringsJSON(s *Strings, data []byte) error {
	if s == nil {
		return errors.New("mdedit: ApplyStringsJSON: nil Strings")
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(stripJSONComments(data), &obj); err != nil {
		return fmt.Errorf("strings: invalid JSON: %w", err)
	}

	// Apply to a copy so an error halfway through leaves s untouched.
	work := *s
	fields := reflect.ValueOf(&work).Elem()
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	// Sort the keys so duplicate spellings of one field and multiple bad
	// values are handled deterministically.
	sort.Strings(keys)
	for _, key := range keys {
		raw := obj[key]
		index, ok := stringsJSONFields[strings.ToLower(strings.TrimSpace(key))]
		if !ok || !jsonValuePresent(raw) {
			continue
		}
		var value *string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("strings: %s must be a string: %w", key, err)
		}
		if value != nil {
			fields.Field(index).SetString(*value)
		}
	}

	*s = work.withDefaults()
	return nil
}

// MarshalStringsJSON writes the effective strings as indented JSON.
func MarshalStringsJSON(s Strings) ([]byte, error) {
	out, err := json.MarshalIndent(s.withDefaults(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("strings: cannot marshal: %w", err)
	}
	return out, nil
}

// stringsJSONFields maps the lowercased name of every Strings field, which
// covers both the exact field name ("SourceTitle") and its lowerCamelCase
// alias ("sourceTitle"), to the field's index.
var stringsJSONFields = func() map[string]int {
	typ := reflect.TypeOf(Strings{})
	m := make(map[string]int, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		m[strings.ToLower(typ.Field(i).Name)] = i
	}
	return m
}()
