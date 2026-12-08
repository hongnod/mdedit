// Command shot renders a Markdown document with mdedit in a headless window
// and writes a PNG. It is the dependency-free way to refresh the README
// screenshots:
//
//	go run ./cmd/shot -file testdata/demo.md -out demo.png -height 900
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"mdedit"

	"github.com/egoist/mygo/ui"
)

// shotHost opens links as no-ops and loads images from the working directory,
// so screenshots can show attachment and testdata images.
type shotHost struct{}

func (shotHost) OpenLink(string) error { return nil }

func (shotHost) LoadImage(_ context.Context, ref string) (image.Image, error) {
	for _, p := range []string{ref, filepath.Join("testdata", ref)} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		return img, err
	}
	return nil, fmt.Errorf("image not found: %s", ref)
}

func main() {
	file := flag.String("file", "", "Markdown file (default: the built-in sample)")
	out := flag.String("out", "shot.png", "PNG to write")
	width := flag.Int("width", 1120, "window width in DIPs")
	height := flag.Int("height", 800, "window height in DIPs")
	scroll := flag.Int("scroll", 0, "scroll down this many DIPs before capturing")
	toolbar := flag.Bool("toolbar", true, "draw the format toolbar")
	source := flag.Bool("source", false, "start in the Markdown source view")
	selectAll := flag.Bool("select-all", false, "select the whole document")
	flag.Parse()

	body := sample
	if *file != "" {
		raw, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		body = string(raw)
	}
	ed := mdedit.New(mdedit.Options{Markdown: body, Host: shotHost{}})
	if *source {
		ed.ToggleSource()
	}
	if *selectAll {
		ed.SelectAll()
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			if *toolbar {
				ed.Toolbar(c)
			}
			ed.View(c)
		})
	}, *width, *height)
	tt.Frame()
	if *scroll > 0 {
		// Scroll with the pointer in the right margin, away from text fields.
		tt.Scroll(float32(*width)-8, float32(*height)/2, 0, float32(*scroll))
		tt.Frame()
	}
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", *out)
}

const sample = `# mdedit

一个自绘的 WYSIWYG Markdown 编辑器：文本、光标、选区、输入法都由 mdedit 自己管理，mygo 只提供排版和绘制原语。

行内样式：**粗体**、*斜体*、~~删除线~~、<u>下划线</u>、` + "`代码`" + `。

## 块

- 标题、段落、列表、任务、引用
- 代码块保留语言
- 表格是原生单元格

| 账户 | 金额 |
| --- | ---: |
| 工行 | 123.45 |
| 现金 | -20 |

` + "```go" + `
func main() {
	fmt.Println("hello")
}
` + "```" + `

> [!TIP] 提示
> 这是 callout：标题、左边条和正文都由 mdedit 自己画。

行内公式 $E=mc^2$：没有 Host 时由纯 Go 排版，有 Host 时优先用 Host。

$$
\int_0^1 x^2\,dx = \frac{1}{3}
$$

---
`
