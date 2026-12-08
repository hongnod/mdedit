package mdedit

import "testing"

func TestEditorJSONOptionsAndApply(t *testing.T) {
	ed := New(Options{
		Markdown:    "# T",
		ThemeJSON:   []byte(`{"h1": 40, "body": {"size": 18}}`),
		StringsJSON: []byte(`{"Editor": "文档", "H1": "一级标题"}`),
	})
	if ed.theme.H1 != 40 || ed.theme.Body.Size != 18 {
		t.Fatalf("theme = %+v", ed.theme)
	}
	if ed.strings.Editor != "文档" || ed.strings.H1 != "一级标题" {
		t.Fatalf("strings = %+v", ed.strings)
	}
	if err := ed.ApplyThemeJSON([]byte(`{"h2": 30}`)); err != nil {
		t.Fatal(err)
	}
	if ed.theme.H2 != 30 || ed.theme.H1 != 40 {
		t.Fatalf("theme after apply = %+v", ed.theme)
	}
	if err := ed.ApplyStringsJSON([]byte(`{"Source": "源文件"}`)); err != nil {
		t.Fatal(err)
	}
	if ed.strings.Source != "源文件" || ed.strings.Editor != "文档" {
		t.Fatalf("strings after apply = %+v", ed.strings)
	}
	if err := ed.ApplyThemeJSON([]byte(`{"h1": 9999}`)); err == nil {
		t.Fatal("out-of-range theme accepted")
	}
	if ed.theme.H1 != 40 {
		t.Fatalf("failed apply changed theme: %+v", ed.theme)
	}
}
