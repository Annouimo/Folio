package markdown

import (
	"errors"
	"github.com/Annouimo/Folio/markdown/internal/document"
	"github.com/Annouimo/Folio/markdown/internal/editor"
	"github.com/Annouimo/Folio/markdown/internal/pdf"
	"github.com/egoist/mygo/ui"
	"image"
	"io"
	"strings"
)

// Editor 由 Folio 独立维护。宿主负责工作区与写盘，编辑器负责单篇文档的无损往返。
// 新增编辑命令时同时检查粘贴、复制和 Markdown 输出，避免将视图样式写入正文。
type Editor struct {
	core         *editor.Editor
	outline      bool
	outlineWidth float32
}
type Position struct {
	Anchor, Caret int
	Scroll        float32
}
type Options struct {
	// BodyTransform affects only the scroll viewport, leaving navigation fixed.
	BodyTransform func() (offsetX, opacity float32)
	Preferences
	Width   float32
	Theme   *ui.Theme
	Changed func()
	Image   func(string) image.Image
	Link    func(string)
	// LoadPreview 可先返回 loading=true，完成后由宿主调用 ImageReady。
	LoadPreview func(string) (im image.Image, loading bool)
}

func New(source string) *Editor      { return &Editor{core: editor.New(source)} }
func (e *Editor) Position() Position { return Position{e.core.Anchor, e.core.Caret, e.core.Scroll.Y()} }
func (e *Editor) Restore(p Position) {
	e.core.SetSelection(p.Anchor, p.Caret)
	e.core.Scroll.SetY(p.Scroll)
}
func (e *Editor) Focus()            { e.core.RequestFocus = true }
func (e *Editor) Find(replace bool) { e.core.OpenFind(replace) }
func (e *Editor) Outline()          { e.core.ToggleOutline() }
func (e *Editor) Composing() bool   { return e.core.Composing() }

// Revision 只计入提交的编辑，不因光标移动或输入法预编辑递增。
func (e *Editor) Revision() uint64 { return e.core.Version() }
func (e *Editor) Text() string     { return e.core.Text() }
func (e *Editor) Insert(s string)  { e.core.ReplaceText(nil, s) }
func (e *Editor) Undo()            { e.core.Undo() }
func (e *Editor) Redo()            { e.core.Redo() }

// Snapshot 在界面线程复制已提交的结构，返回的序列化操作可交给写盘队列。
func (e *Editor) Snapshot() func() (string, error) {
	d := e.core.Committed().Clone()
	return func() (string, error) {
		if err := d.Validate(); err != nil {
			return "", err
		}
		return editor.ExportChecked(d)
	}
}
func (o Options) native() editor.Options {
	x := editor.Options{Width: o.Width, Theme: o.Theme, FontFamily: o.Font, FontSize: o.Size,
		ShowWordBadge: true, Typewriter: !o.NoTypewriter, Dim: o.Focus, AutoSpace: !o.NoSpacing,
		NoAutoPair: o.NoPair, CodeNoWrap: o.NoWrap, NoCodeAutoFormat: o.NoFormat, CopyPlainText: o.PlainCopy,
		OnDocumentChange: o.Changed, OpenLink: o.Link, LoadRawImage: o.Image}
	if o.Image != nil {
		x.LoadImage = func(path string) editor.ImageResource {
			im := o.Image(path)
			if im == nil {
				return editor.ImageResource{}
			}
			return editor.ImageResource{Bitmap: ui.NewBitmap(im), Width: im.Bounds().Dx(), Height: im.Bounds().Dy(), Local: true}
		}
	}
	return x
}

func (e *Editor) View(o Options) {
	x := o.native()
	x.BodyTransform = o.BodyTransform
	x.Outline, x.OutlineWidth = e.outline, e.outlineWidth
	x.SetOutline = func(v bool) { e.outline = v }
	x.SetOutlineWidth = func(w float32) { e.outlineWidth = w }
	if o.LoadPreview != nil {
		x.LoadImage = func(path string) editor.ImageResource {
			im, busy := o.LoadPreview(path)
			if im == nil {
				return editor.ImageResource{Loading: busy, Local: true}
			}
			return editor.ImageResource{Bitmap: ui.NewBitmap(im), Width: im.Bounds().Dx(), Height: im.Bounds().Dy(), Local: true}
		}
	}
	editor.View(e.core, x)
}
func (e *Editor) ImageReady(path string) { e.core.InvalidateImage(path) }
func (e *Editor) ReleaseImages()         { e.core.ClearImages() }
func (e *Editor) InsertMarkdown(source string) error {
	if e.Composing() {
		return errors.New("请先确认输入法候选")
	}
	fragment := editor.ImportMarkdown(source)
	if err := fragment.Validate(); err != nil {
		return err
	}
	e.core.Engine.Paste(fragment)
	e.core.Focus()
	return nil
}

// ExportPDF 在 MyGo 主线程分页，调用方负责文件事务。
func (e *Editor) ExportPDF(out io.Writer, title string, o Options) error {
	if e.Composing() {
		return errors.New("请先确认输入法候选")
	}
	ed := editor.FromDocument(e.core.Committed())
	w := pdf.NewWriter(out, title)
	editor.RegisterMathPDFFonts(w)
	o.Width = 794
	o.Theme = ui.LightTheme()
	opt := o.native()
	var tops []float32
	ui.Render(func() { tops = ed.Paginate(opt, 1027) }, 1, 1, 1)
	w.ReservePages(len(tops))
	w.SetOutlines(ed.ExportOutlines(tops, 1123, 48, pdf.A4Height))
	for i, t := range tops {
		b := t + 1027
		if i+1 < len(tops) {
			b = tops[i+1]
		}
		p := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
		ed.ExportVectorPage(p, opt, t, b, i, len(tops), tops, 794, 1123, 48)
		if err := w.FinishVectorPage(p); err != nil {
			return err
		}
	}
	return w.Close()
}

// NewAt 在 UTF-8 字节边界放置光标。先解析带占位符的结构，再从行内文本移除它，
// 避免空列表被折叠。引擎从干净的文档启动，撤销历史不含占位符。
func NewAt(src string, at int) *Editor {
	if at < 0 || at > len(src) {
		return New(src)
	}
	marker := "FolioCursorMarker"
	for strings.Contains(src, marker) {
		marker += "X"
	}
	doc := editor.ImportMarkdown(src[:at] + marker + src[at:])
	for _, l := range doc.Leaves() {
		pos := l.Start
		for i, r := range l.Block.Runs {
			if left, right, ok := strings.Cut(r.Text, marker); ok {
				l.Block.Runs[i].Text = left + right
				doc.ImportSource = ""
				e := &Editor{core: editor.FromOwnedDocument(doc)}
				pos += document.Len(left)
				e.core.SetSelection(pos, pos)
				return e
			}
			pos += document.Len(r.Text)
		}
	}
	return New(src)
}

// InsertTable adds a small editable pipe table in a single undo step.
func (e *Editor) InsertTable() { e.core.InsertTableBlock(3, 3); e.core.Focus() }
