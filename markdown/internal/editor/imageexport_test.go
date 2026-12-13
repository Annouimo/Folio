package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"
	"github.com/egoist/mygo/ui"
)

func makeTestPatternImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(40 + (x*180)/max(1, w)),
				G: uint8(30 + (y*190)/max(1, h)),
				B: uint8(160 - (x*90)/max(1, w)),
				A: 255,
			})
		}
	}
	return img
}

func assertImagesPixelIdentical(t *testing.T, label string, got, want *image.RGBA, bandHeightDIP int, scale float32) {
	t.Helper()
	if got == nil || want == nil {
		t.Fatalf("%s: nil image (got=%v, want=%v)", label, got != nil, want != nil)
	}
	if got.Bounds() != want.Bounds() {
		t.Fatalf("%s: bounds mismatch: got %v, want %v", label, got.Bounds(), want.Bounds())
	}
	if bytes.Equal(got.Pix, want.Pix) {
		return
	}
	w, h := got.Bounds().Dx(), got.Bounds().Dy()
	diffPixels := 0
	var firstX, firstY int
	var firstGot, firstWant color.RGBA
	maxChannelDiff := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			gc := got.RGBAAt(x, y)
			wc := want.RGBAAt(x, y)
			if gc != wc {
				if diffPixels == 0 {
					firstX, firstY = x, y
					firstGot, firstWant = gc, wc
				}
				diffPixels++
				for _, d := range []int{
					int(gc.R) - int(wc.R),
					int(gc.G) - int(wc.G),
					int(gc.B) - int(wc.B),
					int(gc.A) - int(wc.A),
				} {
					if d < 0 {
						d = -d
					}
					if d > maxChannelDiff {
						maxChannelDiff = d
					}
				}
			}
		}
	}
	bandPx := int(float32(bandHeightDIP) * scale)
	t.Fatalf("%s: %d/%d pixels differ (max channel delta=%d); first diff at (%d, %d) [bandPx=%d, y%%bandPx=%d]: got RGBA%v, want RGBA%v",
		label, diffPixels, w*h, maxChannelDiff, firstX, firstY, bandPx, firstY%max(1, bandPx), firstGot, firstWant)
}

func TestLongImageTallMermaidNotShrunkToA4(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("sequenceDiagram\n    participant C as Client\n    participant G as Gateway\n    participant W as Worker\n")
	for i := 1; i <= 28; i++ {
		fmt.Fprintf(&sb, "    C->>G: Request step %d\n    G->>W: Forward %d\n    W-->>C: Ack %d\n", i, i, i)
	}

	doc := document.New()
	mmd := document.NewBlock("code", sb.String())
	mmd.Language = "mermaid"
	doc.Blocks = []*document.Block{mmd}

	edLong := FromOwnedDocument(doc.Clone())
	plan := PlanLongImage(edLong, LongImageOptions{
		Editor: Options{Width: 900, Theme: ui.LightTheme()},
		Scale:  2,
	})
	if len(plan.Parts) == 0 {
		t.Fatal("expected non-empty plan")
	}
	// 84 sequence messages produce a diagram well over 2000 DIP tall (whereas A4 print clamps to 850 DIP).
	if plan.Parts[0].HeightDIP <= 1400 {
		t.Fatalf("tall Mermaid sequence diagram was clamped: HeightDIP=%d (expected > 1400 DIP)", plan.Parts[0].HeightDIP)
	}
}

func TestLongImageMultiPartSplittingAtSafeBoundaries(t *testing.T) {
	theme := ui.LightTheme()
	bg := theme.Background.SRGB()
	isBgRow := func(img *image.RGBA, y int) bool {
		w := img.Bounds().Dx()
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y)
			if c.R != bg.R || c.G != bg.G || c.B != bg.B {
				return false
			}
		}
		return true
	}

	doc := document.New()
	doc.Blocks = nil
	for section := 1; section <= 8; section++ {
		h := document.NewBlock("heading", fmt.Sprintf("Section %d — Safe Multi-Part Pagination", section))
		h.Level = 2
		doc.Blocks = append(doc.Blocks, h)

		p := document.NewBlock("paragraph", strings.Repeat(
			fmt.Sprintf("Paragraph %d text with inline formula $x_%d^2 + y_%d^2 = r^2$ flowing across multiple wrapped lines cleanly. ", section, section, section),
			4,
		))
		doc.Blocks = append(doc.Blocks, p)

		if section%2 == 0 {
			m := document.NewBlock("math", fmt.Sprintf(`\sum_{k=1}^{%d} \frac{1}{k^2} < \frac{\pi^2}{6}`, section*10))
			doc.Blocks = append(doc.Blocks, m)
		}
	}

	const maxPartPx = 1500 // 750 DIP at 2x scale
	edSplit := FromOwnedDocument(doc.Clone())
	planSplit := PlanLongImage(edSplit, LongImageOptions{
		Editor:     Options{Width: 860, Theme: theme},
		Scale:      2,
		BandHeight: 180,
		MaxPartPx:  maxPartPx,
	})
	if len(planSplit.Parts) < 3 {
		t.Fatalf("expected >= 3 split parts, got %d", len(planSplit.Parts))
	}

	edRef := FromOwnedDocument(doc.Clone())
	planRef := PlanLongImage(edRef, LongImageOptions{
		Editor:     Options{Width: 860, Theme: theme},
		Scale:      2,
		BandHeight: 4096,
		MaxPartPx:  maxPartPx,
	})
	if len(planRef.Parts) != len(planSplit.Parts) {
		t.Fatalf("part count mismatch across BandHeights: %d vs %d", len(planSplit.Parts), len(planRef.Parts))
	}

	for i, part := range planSplit.Parts {
		if part.HeightPx > maxPartPx {
			t.Fatalf("part %d exceeded MaxPartPx: %d > %d", i, part.HeightPx, maxPartPx)
		}
		if i > 0 {
			if part.PadTop != pageTop {
				t.Fatalf("part %d expected PadTop=%d, got %d", i, pageTop, part.PadTop)
			}
			if part.DocTop != planSplit.Parts[i-1].DocBottom {
				t.Fatalf("part %d DocTop=%v != prev DocBottom=%v", i, part.DocTop, planSplit.Parts[i-1].DocBottom)
			}
		}
		if part.PadBottom != defaultLongImageMarginBot {
			t.Fatalf("part %d expected PadBottom=%d, got %d", i, defaultLongImageMarginBot, part.PadBottom)
		}

		imgStriped := planSplit.RenderPart(i)
		imgSingle := planRef.RenderPart(i)
		assertImagesPixelIdentical(t, fmt.Sprintf("part-%d", i), imgStriped, imgSingle, 180, 2)

		// Verify top framing margin (first 80 px of subsequent parts) and bottom framing margin
		// (last 80 px of non-final parts) are pure paper background with zero sliced glyph fragments.
		if i > 0 {
			for y := 0; y < 80; y++ {
				if !isBgRow(imgStriped, y) {
					t.Fatalf("part %d top padding row y=%d contains ink (sliced block/line above DocTop)", i, y)
				}
			}
		}
		if i < len(planSplit.Parts)-1 {
			h := imgStriped.Bounds().Dy()
			for y := h - 80; y < h; y++ {
				if !isBgRow(imgStriped, y) {
					t.Fatalf("part %d bottom padding row y=%d/%d contains ink (sliced block/line below DocBottom)", i, y, h)
				}
			}
		}
	}

	// Out-of-bounds guards must return nil cleanly without panicking.
	if planSplit.RenderBand(-1, 0) != nil || planSplit.RenderBand(0, 999) != nil || planSplit.RenderPart(999) != nil {
		t.Fatal("expected out-of-range RenderBand/RenderPart calls to return nil")
	}
}
