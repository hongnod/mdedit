package mdedit

import "strings"

type tableData struct {
	header []string
	align  []string
	rows   [][]string
	widths []float32
}

func parseTable(md string) *tableData {
	t := &tableData{}
	lines := strings.Split(strings.TrimRight(md, "\n"), "\n")
	if len(lines) > 0 {
		t.header = splitTableCells(lines[0])
	}
	if len(lines) > 1 {
		t.align = splitTableCells(lines[1])
	}
	for _, line := range lines[2:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		row := splitTableCells(line)
		for len(row) < len(t.header) {
			row = append(row, "")
		}
		t.rows = append(t.rows, row[:len(t.header)])
	}
	if len(t.header) == 0 {
		t.header = []string{"列 1", "列 2"}
		t.rows = [][]string{{"", ""}}
	}
	if len(t.align) != len(t.header) {
		t.align = make([]string, len(t.header))
		for i := range t.align {
			t.align[i] = "---"
		}
	}
	t.widths = make([]float32, len(t.header))
	return t
}

// splitTableCells splits a table row on unescaped pipes; "\|" is a literal
// pipe in a cell, as Markdown tables write it.
func splitTableCells(line string) []string {
	line = strings.TrimSpace(line)
	var parts []string
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			b.WriteByte('|')
			i++
			continue
		}
		if line[i] == '|' {
			parts = append(parts, b.String())
			b.Reset()
			continue
		}
		b.WriteByte(line[i])
	}
	parts = append(parts, b.String())
	if len(parts) > 0 && strings.TrimSpace(parts[0]) == "" {
		parts = parts[1:]
	}
	if len(parts) > 0 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (t *tableData) markdown() string {
	n := len(t.header)
	pad := func(row []string) []string {
		out := make([]string, n)
		for i := range out {
			if i < len(row) {
				out[i] = strings.ReplaceAll(strings.ReplaceAll(row[i], "\n", " "), "|", `\|`)
			}
		}
		return out
	}
	var b strings.Builder
	b.WriteString("| " + strings.Join(pad(t.header), " | ") + " |\n")
	b.WriteString("| " + strings.Join(pad(t.align), " | ") + " |\n")
	for _, row := range t.rows {
		b.WriteString("| " + strings.Join(pad(row), " | ") + " |\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (t *tableData) addRow() { t.insertRowAt(len(t.rows)) }

func (t *tableData) insertRowAt(at int) {
	if at < 0 {
		at = 0
	}
	if at > len(t.rows) {
		at = len(t.rows)
	}
	row := make([]string, len(t.header))
	t.rows = append(t.rows, nil)
	copy(t.rows[at+1:], t.rows[at:])
	t.rows[at] = row
}

func (t *tableData) addColumn() { t.insertColumnAt(len(t.header)) }

func (t *tableData) insertColumnAt(at int) {
	if at < 0 {
		at = 0
	}
	if at > len(t.header) {
		at = len(t.header)
	}
	t.header = append(t.header, "")
	copy(t.header[at+1:], t.header[at:])
	t.header[at] = "列"
	t.align = append(t.align, "---")
	copy(t.align[at+1:], t.align[at:])
	t.align[at] = "---"
	t.widths = append(t.widths, 0)
	copy(t.widths[at+1:], t.widths[at:])
	t.widths[at] = 0
	for i := range t.rows {
		t.rows[i] = append(t.rows[i], "")
		copy(t.rows[i][at+1:], t.rows[i][at:])
		t.rows[i][at] = ""
	}
}

func (t *tableData) removeRow() {
	if len(t.rows) > 0 {
		t.removeRowAt(len(t.rows) - 1)
	}
}

func (t *tableData) removeRowAt(at int) {
	if at < 0 || at >= len(t.rows) {
		return
	}
	t.rows = append(t.rows[:at], t.rows[at+1:]...)
}

func (t *tableData) removeColumn() {
	if len(t.header) > 1 {
		t.removeColumnAt(len(t.header) - 1)
	}
}

func (t *tableData) removeColumnAt(at int) {
	if at < 0 || at >= len(t.header) || len(t.header) <= 1 {
		return
	}
	t.header = append(t.header[:at], t.header[at+1:]...)
	t.align = append(t.align[:at], t.align[at+1:]...)
	t.widths = append(t.widths[:at], t.widths[at+1:]...)
	for i := range t.rows {
		t.rows[i] = append(t.rows[i][:at], t.rows[i][at+1:]...)
	}
}

func (t *tableData) setAlign(col int, align string) {
	if col >= 0 && col < len(t.align) {
		t.align[col] = align
	}
}
