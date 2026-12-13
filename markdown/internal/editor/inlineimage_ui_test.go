package editor

import (
	"image"
	"image/color"

	"testing"

	"github.com/egoist/mygo/ui"
)

func testSolidBitmap(w, h int, col color.RGBA) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, col)
		}
	}
	return ui.NewBitmap(img)
}

func TestLinkedInlineImageClickBehaviorAndPopoverPreservation(t *testing.T) {
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="140" height="32" viewBox="0 0 140 32"><rect width="140" height="32" rx="6" fill="#16a34a"/></svg>`))
	md := "[![Download](dl.svg)](https://example.com/download)\n"

	// 1. Read-only mode (both with DirectLinks=true for .mdz and DirectLinks=false for locked .md):
	// plain click on a linked inline image opens the link directly.
	for _, direct := range []bool{true, false} {
		var opened []string
		ro := New(md)
		ro.ReadOnly = true
		roTT := ui.NewTester(func() {
			View(ro, Options{
				Theme:       ui.LightTheme(),
				Width:       800,
				DirectLinks: direct,
				LoadImage:   func(string) ImageResource { return ImageResource{SVG: svg, Width: 140, Height: 32} },
				OpenLink:    func(u string) { opened = append(opened, u) },
			})
		}, 800, 400)
		roTT.Frame()
		docBounds, _ := roTT.Find("文档")
		obj := ro.rows[0].layout.objects[0]
		// Click right half of the linked badge to verify full-rect hit testing.
		cx := docBounds.X + ro.rows[0].x + obj.rect.X + obj.rect.W*0.8
		cy := docBounds.Y + ro.rows[0].y + obj.rect.Y + obj.rect.H*0.5
		roTT.ClickAt(ui.Point{X: cx, Y: cy})
		if len(opened) != 1 || opened[0] != "https://example.com/download" {
			t.Fatalf("read-only (directLinks=%v) click on linked image did not open URL: %v", direct, opened)
		}
	}

	// 2. Editable mode: plain click opens linkPopover with linkImage=true, and
	// editing URL + alt preserves the inline image instead of overwriting "\ufffc".
	var opened []string
	ed := New(md)
	edTT := ui.NewTester(func() {
		View(ed, Options{
			Theme:     ui.LightTheme(),
			Width:     800,
			LoadImage: func(string) ImageResource { return ImageResource{SVG: svg, Width: 140, Height: 32} },
			OpenLink:  func(u string) { opened = append(opened, u) },
		})
	}, 800, 400)
	edTT.Frame()
	docBounds, _ := edTT.Find("文档")
	obj := ed.rows[0].layout.objects[0]
	cx := docBounds.X + ed.rows[0].x + obj.rect.X + obj.rect.W*0.5
	cy := docBounds.Y + ed.rows[0].y + obj.rect.Y + obj.rect.H*0.5

	edTT.ClickAt(ui.Point{X: cx, Y: cy})
	edTT.Frame()
	if !ed.linkOpen || !ed.linkImage || ed.linkText != "Download" || ed.linkURL != "https://example.com/download" {
		t.Fatalf("plain click did not open image link popover cleanly: open=%v img=%v text=%q url=%q", ed.linkOpen, ed.linkImage, ed.linkText, ed.linkURL)
	}
	ed.linkText = "Get ArcMD"
	ed.linkURL = "https://example.com/releases"
	ed.applyLink(false)
	edTT.Frame()
	run := ed.Doc.Blocks[0].Runs[0]
	if !run.IsImage() || run.Image.URL != "dl.svg" || run.Image.Alt != "Get ArcMD" || run.Style.Link != "https://example.com/releases" {
		t.Fatalf("applyLink corrupted inline image run: %+v", run)
	}
	// Backspace after inline image deletes it atomically; Cmd+Z restores it.
	ed.SetSelection(1, 1)
	edTT.Frame()
	edTT.Key(0, ui.KeyBackspace)
	if len(ed.Doc.Blocks[0].Runs) != 0 && ed.Doc.Blocks[0].Text() != "" {
		t.Fatalf("backspace did not remove inline image: %+v", ed.Doc.Blocks[0].Runs)
	}
	edTT.Key(ui.Cmd, ui.KeyZ)
	if len(ed.Doc.Blocks[0].Runs) != 1 || !ed.Doc.Blocks[0].Runs[0].IsImage() {
		t.Fatalf("undo did not restore inline image: %+v", ed.Doc.Blocks[0].Runs)
	}
}
