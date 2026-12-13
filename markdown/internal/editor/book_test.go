package editor

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"testing"

	"github.com/egoist/mygo/ui"
)

func makeBookTestPNG(t testing.TB, w, h int, top, body color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: body}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, w, max(12, h/4)), &image.Uniform{C: top}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func buildTestEPUBBytes(t testing.TB) []byte {
	t.Helper()
	coverPNG := makeBookTestPNG(t, 120, 160, color.RGBA{34, 88, 210, 255}, color.RGBA{242, 246, 255, 255})
	chartPNG := makeBookTestPNG(t, 200, 96, color.RGBA{24, 148, 92, 255}, color.RGBA{244, 250, 246, 255})

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addStored := func(name, content string) {
		hdr := &zip.FileHeader{Name: name, Method: zip.Store}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	addBytes := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	addStored("mimetype", "application/epub+zip")
	addBytes("META-INF/container.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`))

	addBytes("OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:arcmd-editor-test</dc:identifier>
    <dc:title>ArcMD 架构手册</dc:title>
    <dc:creator>Prism Engineering</dc:creator>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="cover-img" href="images/cover.png" media-type="image/png" properties="cover-image"/>
    <item id="arch-img" href="images/arch.png" media-type="image/png"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch3" href="ch3.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="ch3"/>
  </spine>
</package>`))

	addBytes("OEBPS/nav.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<body>
  <nav epub:type="toc">
    <ol>
      <li>
        <a href="ch1.xhtml">第一章 概览</a>
        <ol><li><a href="ch1.xhtml#principles">1.1 设计原则</a></li></ol>
      </li>
      <li><a href="ch2.xhtml">第二章 存储与索引</a></li>
      <li><a href="ch3.xhtml">第三章 协同编辑</a></li>
    </ol>
  </nav>
</body>
</html>`))

	addBytes("OEBPS/images/cover.png", coverPNG)
	addBytes("OEBPS/images/arch.png", chartPNG)

	addBytes("OEBPS/ch1.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>第一章 概览</title></head><body>
  <h1>第一章 概览</h1>
  <p>ArcMD 阅读引擎使用纯 Go 解析 HTML 与 EPUB，零 CGO 跨平台运行。</p>
  <h2 id="principles">1.1 设计原则</h2>
  <p>点击前往 <a href="ch2.xhtml#bench">存储性能基准</a>，或查看 <a href="https://example.com/spec">外部规范</a>。</p>
</body></html>`))

	addBytes("OEBPS/ch2.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>第二章 存储与索引</title></head><body>
  <h1>第二章 存储与索引</h1>
  <h2 id="bench">存储性能基准</h2>
  <figure>
    <img src="images/arch.png" alt="存储架构图"/>
    <figcaption>StorageBenchmark 吞吐对比</figcaption>
  </figure>
  <p>采用增量索引与 StorageBenchmark 基准测试，支持全文快速检索。</p>
</body></html>`))

	addBytes("OEBPS/ch3.xhtml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>第三章 协同编辑</title></head><body>
  <h1>第三章 协同编辑</h1>
  <p>灰度发布阶段支持三栏 Diff 与实时历史快照。</p>
</body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

type mockHTMLWebView struct {
	scrolledAnchor  string
	scrolledHeading int
	findCalls       []string
	lastForward     bool
	lastFindNext    bool
	stopFindCount   int
	reloads         int
	destroyed       bool
}

func (m *mockHTMLWebView) Native() ui.NativeWebView { return nil }
func (m *mockHTMLWebView) ScrollToAnchor(anchor string, headingIndex int) {
	m.scrolledAnchor, m.scrolledHeading = anchor, headingIndex
}
func (m *mockHTMLWebView) Find(query string, forward bool, findNext bool, onResult func(active, total int)) {
	m.findCalls = append(m.findCalls, query)
	m.lastForward, m.lastFindNext = forward, findNext
	if onResult != nil {
		onResult(1, 3)
	}
}
func (m *mockHTMLWebView) StopFind() { m.stopFindCount++ }
func (m *mockHTMLWebView) Reload()   { m.reloads++ }
func (m *mockHTMLWebView) Destroy()  { m.destroyed = true }
