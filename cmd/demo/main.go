package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mdedit"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type demoHost struct{ base string }

func (h demoHost) OpenLink(url string) error {
	fmt.Println("open:", url)
	return nil
}

func (h demoHost) LoadImage(_ context.Context, ref string) (image.Image, error) {
	for _, p := range []string{ref, filepath.Join(h.base, ref), filepath.Join(h.base, "attachments", ref)} {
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

const sample = `# mdedit

一个自绘的 **WYSIWYG** Markdown 编辑器：文本、光标、选区、输入法都由 mdedit 自己管理，mygo 只提供排版和绘制原语。

行内样式：**粗体**、*斜体*、~~删除线~~、<u>下划线</u>、` + "`代码`" + `。

![块级布局](testdata/sample.png)

行内图片：![logo](testdata/sample.png) 也可以嵌在段落里。

行内公式：$E=mc^2$ 由纯 Go 排版，Host 可覆盖。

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

## HTML / CSS

<style>
  .note { background-color: #fef3c7; color: #92400e }
  h3 { color: #2563eb }
</style>
<h3>样式表</h3>
<p>行内 <strong>粗体</strong>、<em>斜体</em>、<u>下划线</u>、<mark>高亮</mark>、<code>code</code>、<sup>2</sup> 和 <a href="https://example.com">链接</a>。</p>
<ul><li>支持 class 选择器</li><li class="note">行内 style 覆盖样式表</li></ul>

## Mermaid

` + "```mermaid" + `
flowchart TD
  A[Markdown] --> B{渲染方式}
  B -->|Host| C[位图]
  B -->|纯 Go| D[自绘]
` + "```" + `

---

$$
E = mc^2
$$
`

func main() {
	file := flag.String("file", "", "Markdown file")
	capture := flag.String("capture", "", "write a PNG and quit")
	selectAll := flag.Bool("select-all", false, "select the whole document")
	source := flag.Bool("source", false, "start in Markdown source view")
	flag.Parse()

	body := sample
	base := "."
	if *file != "" {
		raw, err := os.ReadFile(*file)
		if err != nil {
			log.Fatal(err)
		}
		body = stripFrontMatter(string(raw))
		base = filepath.Dir(*file)
	}

	ed := mdedit.New(mdedit.Options{Markdown: body, Host: demoHost{base: base}})
	if *source {
		ed.ToggleSource()
	}
	if *selectAll {
		ed.SelectAll()
	}
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "mdedit",
			Width:     1120,
			Height:    800,
			MinWidth:  720,
			MinHeight: 480,
			StateKey:  "mdedit",
			Content: ui.View(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					ed.Toolbar(c)
					ed.View(c)
				})
			}),
		})
		if *capture != "" {
			go func() {
				time.Sleep(1500 * time.Millisecond)
				png, err := win.CapturePage()
				if err != nil {
					fmt.Println("capture:", err)
				} else if err := os.WriteFile(*capture, png, 0o644); err != nil {
					fmt.Println("capture:", err)
				} else {
					fmt.Println("captured:", *capture)
				}
				mygo.App.Quit()
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func stripFrontMatter(s string) string {
	if !strings.HasPrefix(s, "---\n") && !strings.HasPrefix(s, "---\r\n") {
		return s
	}
	rest := s[strings.IndexByte(s, '\n')+1:]
	if i := strings.Index(rest, "\n---"); i >= 0 {
		rest = rest[i+4:]
		return strings.TrimPrefix(rest, "\r\n")
	}
	return s
}
