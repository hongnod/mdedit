package mdedit

import (
	"context"
	"image"
)

// Host is what the editor asks the application for. Only OpenLink is
// required; the other interfaces are optional and the editor falls back to
// showing the source when they are not implemented.
type Host interface {
	OpenLink(url string) error
}

// ImageHost loads an image reference (an attachment, a local path or a URL)
// for an image block. The editor caches the bitmap by reference.
type ImageHost interface {
	LoadImage(ctx context.Context, ref string) (image.Image, error)
}

// ImageSaveHost stores pasted image bytes and returns the Markdown ref.
type ImageSaveHost interface {
	SaveImage(ctx context.Context, data []byte, name string) (ref string, err error)
}

// MathHost renders TeX for a display-math block. nil means "keep the source".
type MathHost interface {
	RenderMath(ctx context.Context, tex string, size float32) (image.Image, error)
}

// MermaidHost renders a Mermaid diagram. nil means "keep the source".
type MermaidHost interface {
	RenderMermaid(ctx context.Context, src string) (image.Image, error)
}

// FileSaveHost saves an exported image (for example Mermaid SVG) where the
// user chooses. The editor only offers "保存为图片" when the app implements it.
type FileSaveHost interface {
	SaveFile(ctx context.Context, name string, data []byte) error
}
