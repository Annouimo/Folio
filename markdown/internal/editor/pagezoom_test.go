package editor

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func testZoomImage(w, h int) ImageResource {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	return ImageResource{Bitmap: ui.NewBitmap(img), Width: w, Height: h}
}

func TestPageZoomColumnAndScrollAnchor(t *testing.T) {
	var parts []string
	for i := 1; i <= 40; i++ {
		parts = append(parts, fmt.Sprintf("第 %02d 段：这是一段用于测试页面缩放时列宽扩展以及滚动锚点保持能力的较长正文内容。", i))
	}
	e := New(strings.Join(parts, "\n\n"))
	zoom := float32(1.0)
	tt := ui.NewTester(func() {
		c := ui.Current()

		w := c.Size().Get().Width
		View(e, Options{Width: w, Theme: c.Theme(), Zoom: zoom})
	}, 1600, 640)
	tt.Frame()

	body100 := e.BodyWidth()
	// Scroll to the middle of the document.
	targetIdx := 20
	e.Scroll.SetY(e.rows[targetIdx].rect.Y)
	tt.Frame()
	anchorBefore := e.resizeAnchor()

	// Zoom in: column grows proportionally (up to viewport), anchor stays near top.
	zoom = 1.5
	changeOptions(e, func(o *Options) { o.Zoom = zoom })
	tt.Frame()
	if e.BodyWidth() <= body100 {
		t.Fatalf("expected body width to grow on zoom in: 100%%=%.1f 150%%=%.1f", body100, e.BodyWidth())
	}
	anchor150 := e.resizeAnchor()
	if anchor150.id != anchorBefore.id {
		t.Fatalf("scroll anchor drifted on zoom in: before=%q after=%q", anchorBefore.id, anchor150.id)
	}

	// Zoom out below 100%: column width stays at standard so zooming out shows more text per line.
	zoom = 0.7
	changeOptions(e, func(o *Options) { o.Zoom = zoom })
	tt.Frame()
	if math.Abs(float64(e.BodyWidth()-body100)) > 0.5 {
		t.Fatalf("zooming out should keep standard body width %.1f, got %.1f", body100, e.BodyWidth())
	}
}
