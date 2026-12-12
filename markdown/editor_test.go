package markdown

import (
	"bytes"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"testing"
)

func TestInputAndHistory(t *testing.T) {
	e := New("")
	e.Focus()
	tt := ui.NewTester(func() { e.View(Options{Theme: ui.Current().Theme(), Width: 880}) }, 880, 680)
	tt.Frame()
	tt.Type("用")
	tt.Type("Go")
	tt.Compose("中文", 2)
	if !e.Composing() {
		t.Fatal("composition")
	}
	tt.Type("中文")
	if e.Text() != "用 Go 中文" {
		t.Fatal(e.Text())
	}
	snapshot := e.Snapshot()
	tt.Type("！")
	saved, err := snapshot()
	if err != nil || saved != "用 Go 中文\n" {
		t.Fatal(saved, err)
	}
	e.Undo()
	e.Redo()
	if !strings.HasSuffix(e.Text(), "！") {
		t.Fatal(e.Text())
	}
}
func TestRoundTrip(t *testing.T) {
	for _, src := range []string{"今天用ArcMD写了3篇日记。\r\n", "中文**Go**测试，中文`go test`测试，中文$x^2$测试。\n", "[项目](https://example.org/Go)\n\n$$\nx^2\n$$\n", "~~~unknown\nunhandled\n~~~\n"} {
		for range 2 {
			got, err := New(src).Snapshot()()
			if err != nil || got != src {
				t.Fatalf("%q %v", got, err)
			}
			src = got
		}
	}
}
func BenchmarkOpen(b *testing.B) {
	for _, n := range []int{1, 50, 500} {
		src := strings.Repeat("今天写下 **Folio** 的设计和 $x^2$。\n\n", n)
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				New(src)
			}
		})
	}
}

func TestPasteAndExport(t *testing.T) {
	e := New("")
	e.Focus()
	tt := ui.NewTester(func() { e.View(Options{Theme: ui.Current().Theme(), Width: 880}) }, 880, 680)
	tt.Frame()
	src := "今天用ArcMD写了3篇日记。"
	tt.SetClipboard(src)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if e.Text() != src {
		t.Fatal(e.Text())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != src {
		t.Fatal(tt.Clipboard())
	}
	e = New("# 标题\n\n$x^2$\n\n$$\nx^2\n$$\n")
	var buf bytes.Buffer
	if err := e.ExportPDF(&buf, "test", Options{}); err != nil || !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Fatal(err, buf.Len())
	}
}
func TestOutlineAndImage(t *testing.T) {
	e := New("# 文档\n\n## 第一节\n\n正文\n")
	view := func() { e.View(Options{Width: 1200, Theme: ui.Current().Theme()}) }
	tt := ui.NewTester(view, 1200, 800)
	tt.Frame()
	e.Outline()
	tt.Frame()
	if !e.core.OutlineOpen() {
		t.Fatal("outline did not open")
	}
	if err := e.InsertMarkdown("![](assets/a.png)"); err != nil {
		t.Fatal(err)
	}
	source, err := e.Snapshot()()
	if err != nil || !strings.Contains(source, "assets/a.png") {
		t.Fatal(source, err)
	}
}

func TestClipboardFormats(t *testing.T) {
	for _, src := range []string{"普通段落", "- **第一项**\n- 第二项"} {
		for _, plain := range []bool{false, true} {
			for _, key := range []ui.Key{ui.KeyC, ui.KeyX} {
				e := New(src)
				e.Focus()
				tt := ui.NewTester(func() { o := Options{Theme: ui.Current().Theme(), Width: 800}; o.PlainCopy = plain; e.View(o) }, 800, 600)
				tt.Frame()
				tt.Key(ui.Cmd, ui.KeyA)
				check := func() {
					if f := tt.ClipboardData().Formats(); len(f) != 1 || f[0] != transfer.Text || tt.Clipboard() == "" {
						t.Fatal(src, plain, key, f)
					}
				}
				tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
				check()
				tt.Key(ui.Cmd, key)
				check()
			}
		}
	}
}
