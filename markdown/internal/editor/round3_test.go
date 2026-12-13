package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 59, G: 130, B: 246, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAsyncImageZeroLayoutShiftAndLightboxZoomDamping(t *testing.T) {
	pngBytes := makeTestPNG(t, 320, 180)
	bmp, err := ui.DecodeBitmap(pngBytes)
	if err != nil {
		t.Fatal(err)
	}

	loading := true
	var loadedAt time.Time
	e := New("Before\n\n![hero](assets/hero.png)\n\nAfter")
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Theme:  c.Theme(),
			Width:  820,
			Column: 680,
			LoadImage: func(src string) ImageResource {
				if loading {
					return ImageResource{Width: 320, Height: 180, Loading: true, Local: true}
				}
				return ImageResource{Bitmap: bmp, Width: 320, Height: 180, LoadedAt: loadedAt, Local: true}
			},
		})
	}, 900, 700)
	tt.Frame()

	var placeholderBounds ui.Rect
	afterYBefore := e.rows[2].rect.Y
	if e.rows[1].picture == nil {
		t.Fatal("missing image figure during loading")
	}
	placeholderBounds = e.rows[1].picture.bounds
	if placeholderBounds.W != 320 || placeholderBounds.H != 180 {
		t.Fatalf("unexpected placeholder bounds: %+v", placeholderBounds)
	}

	// Complete background decode and invalidate: zero layout shift!
	loading = false
	loadedAt = time.Now()
	e.InvalidateImage("assets/hero.png")
	tt.Frame()
	decodedBounds := e.rows[1].picture.bounds
	afterYAfter := e.rows[2].rect.Y
	if decodedBounds != placeholderBounds || afterYAfter != afterYBefore {
		t.Fatalf("layout shifted after async image decode: bounds %+v -> %+v, afterY %v -> %v",
			placeholderBounds, decodedBounds, afterYBefore, afterYAfter)
	}
	tt.Advance(150 * time.Millisecond)
	tt.Frame()

	// Double-click the image to open the lightbox viewer and test smooth zoom damping.
	docBounds, _ := tt.Find("文档")
	cx := docBounds.X + decodedBounds.X + decodedBounds.W/2
	cy := docBounds.Y + decodedBounds.Y + decodedBounds.H/2
	tt.ClickCount(ui.Point{X: cx, Y: cy}, 2)
	tt.Frame()
	if !e.imageViewer.open {
		t.Fatal("double-click did not open image lightbox")
	}
	// Advance past initial hero open animation so shownScale settles at fit scale.
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	startShown := e.imageViewer.shownScale
	if err := tt.Click("放大图片"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(24 * time.Millisecond)
	midShown := e.imageViewer.shownScale
	if midShown <= startShown {
		t.Fatalf("lightbox zoom did not smoothly advance: start=%v mid=%v", startShown, midShown)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if abs32(e.imageViewer.shownScale-midShown) < 0.001 {
		t.Fatalf("lightbox zoom snapped on first frame instead of easing: mid=%v final=%v", midShown, e.imageViewer.shownScale)
	}
}
