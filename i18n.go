package mdedit

// Strings are the editor's UI labels. Zero fields fall back to the Chinese
// defaults, so an application can localize only what it needs.
type Strings struct {
	Bold, Italic, Strike, Code string
	H1, H2, Paragraph          string
	BulletList, NumberList     string
	TaskList, Quote            string
	Undo, Redo                 string
	AddText, AddCode, AddTable string
	Source, ApplySource        string
	CancelSource, SourceTitle  string
	HTML, Image, Math, Mermaid string
	Editor, Toolbar, Blocks    string
	Table, TableRow, TableCol  string
	HeaderCell, DataCell       string
	Language, CodeBlock        string
	Formula, Diagram           string
	Separator, Callout, Foot   string
	Raw, LinkText              string
	Heading                    string
	BoldName, ItalicName       string
	StrikeName, CodeName       string
	EditSource, Render         string
	ImageWidth                 string
}

func DefaultStrings() Strings {
	return Strings{
		Bold: "B", Italic: "I", Strike: "S", Code: "`",
		H1: "H1", H2: "H2", Paragraph: "正文",
		BulletList: "• 列表", NumberList: "1. 列表", TaskList: "任务", Quote: "引用",
		Undo: "撤销", Redo: "重做",
		AddText: "＋文", AddCode: "＋码", AddTable: "＋表",
		Source: "源码", ApplySource: "应用到块视图", CancelSource: "取消",
		SourceTitle: "Markdown 源码",
		HTML:        "HTML 内容", Image: "图片", Math: "公式", Mermaid: "Mermaid 图表",
		Editor: "Markdown 编辑器", Toolbar: "格式工具栏", Blocks: "文档块",
		Table: "表格", TableRow: "行", TableCol: "列",
		HeaderCell: "表头", DataCell: "单元格",
		Language: "代码语言", CodeBlock: "代码块",
		Formula: "公式", Diagram: "图表",
		Separator: "分隔线", Callout: "提示块", Foot: "脚注",
		Raw: "原始 Markdown", LinkText: "链接", Heading: "标题",
		BoldName: "粗体", ItalicName: "斜体", StrikeName: "删除线", CodeName: "行内代码",
		EditSource: "改源码", Render: "渲染",
		ImageWidth: "调整图片宽度",
	}
}

func (s Strings) withDefaults() Strings {
	d := DefaultStrings()
	if s.Bold == "" {
		s.Bold = d.Bold
	}
	if s.Italic == "" {
		s.Italic = d.Italic
	}
	if s.Strike == "" {
		s.Strike = d.Strike
	}
	if s.Code == "" {
		s.Code = d.Code
	}
	if s.H1 == "" {
		s.H1 = d.H1
	}
	if s.H2 == "" {
		s.H2 = d.H2
	}
	if s.Paragraph == "" {
		s.Paragraph = d.Paragraph
	}
	if s.BulletList == "" {
		s.BulletList = d.BulletList
	}
	if s.NumberList == "" {
		s.NumberList = d.NumberList
	}
	if s.TaskList == "" {
		s.TaskList = d.TaskList
	}
	if s.Quote == "" {
		s.Quote = d.Quote
	}
	if s.Undo == "" {
		s.Undo = d.Undo
	}
	if s.Redo == "" {
		s.Redo = d.Redo
	}
	if s.AddText == "" {
		s.AddText = d.AddText
	}
	if s.AddCode == "" {
		s.AddCode = d.AddCode
	}
	if s.AddTable == "" {
		s.AddTable = d.AddTable
	}
	if s.Source == "" {
		s.Source = d.Source
	}
	if s.ApplySource == "" {
		s.ApplySource = d.ApplySource
	}
	if s.CancelSource == "" {
		s.CancelSource = d.CancelSource
	}
	if s.SourceTitle == "" {
		s.SourceTitle = d.SourceTitle
	}
	if s.HTML == "" {
		s.HTML = d.HTML
	}
	if s.Image == "" {
		s.Image = d.Image
	}
	if s.Math == "" {
		s.Math = d.Math
	}
	if s.Mermaid == "" {
		s.Mermaid = d.Mermaid
	}
	s.Editor = def(s.Editor, d.Editor)
	s.Toolbar = def(s.Toolbar, d.Toolbar)
	s.Blocks = def(s.Blocks, d.Blocks)
	s.Table = def(s.Table, d.Table)
	s.TableRow = def(s.TableRow, d.TableRow)
	s.TableCol = def(s.TableCol, d.TableCol)
	s.HeaderCell = def(s.HeaderCell, d.HeaderCell)
	s.DataCell = def(s.DataCell, d.DataCell)
	s.Language = def(s.Language, d.Language)
	s.CodeBlock = def(s.CodeBlock, d.CodeBlock)
	s.Formula = def(s.Formula, d.Formula)
	s.Diagram = def(s.Diagram, d.Diagram)
	s.Separator = def(s.Separator, d.Separator)
	s.Callout = def(s.Callout, d.Callout)
	s.Foot = def(s.Foot, d.Foot)
	s.Raw = def(s.Raw, d.Raw)
	s.LinkText = def(s.LinkText, d.LinkText)
	s.Heading = def(s.Heading, d.Heading)
	s.BoldName = def(s.BoldName, d.BoldName)
	s.ItalicName = def(s.ItalicName, d.ItalicName)
	s.StrikeName = def(s.StrikeName, d.StrikeName)
	s.CodeName = def(s.CodeName, d.CodeName)
	s.EditSource = def(s.EditSource, d.EditSource)
	s.Render = def(s.Render, d.Render)
	s.ImageWidth = def(s.ImageWidth, d.ImageWidth)
	return s
}

func def(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
