package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestPlainTextCopyNeverLeaksInlineImagePlaceholder(t *testing.T) {
	md := strings.Join([]string{
		"Build <img src=\"ci.svg\" alt=\"CI-OK\" width=\"60\"> and <img src=\"icon.svg\" alt=\"\" width=\"16\"> done",
		"",
		"- Item <img src=\"tag.svg\" alt=\"v2\" width=\"40\">",
		"",
		"| Col A | Col B |",
		"| --- | --- |",
		"| cell <img src=\"a.svg\" alt=\"A1\" width=\"20\"> | <img src=\"b.svg\" alt=\"\" width=\"20\">only |",
		"",
		"---",
	}, "\n")

	copyPlainOpt := false
	e := New(md)
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 720, Theme: c.Theme(), CopyPlainText: copyPlainOpt})
	}, 760, 600)
	focus(e, tt)

	// 1. Single-block explicit CopyPlainText expands Alt and drops empty-alt \ufffc.
	leaves := e.Doc.Leaves()
	e.SetSelection(leaves[0].Start, leaves[0].End)
	tt.Frame()
	e.CopyPlainText()
	if got, want := tt.Clipboard(), "Build CI-OK and  done"; got != want || strings.Contains(got, document.InlineImagePlaceholder) {
		t.Fatalf("single-block CopyPlainText = %q; want %q", got, want)
	}

	// 2. Single table cell normal Cmd+C (CopyPlainText=false) also strips \ufffc.
	e.SetSelection(leaves[4].Start, leaves[4].End)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	if got, want := tt.Clipboard(), "cell A1"; got != want || strings.Contains(got, document.InlineImagePlaceholder) {
		t.Fatalf("single-cell Cmd+C = %q; want %q", got, want)
	}

	// 3. Multi-block selection with CopyPlainText=true across paragraph, list, table, and rule.
	changeOptions(e, func(o *Options) { o.CopyPlainText = true })
	e.SetSelection(0, e.Len())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	gotAll := tt.Clipboard()
	if strings.Contains(gotAll, document.InlineImagePlaceholder) {
		t.Fatalf("multi-block plain copy leaked \\ufffc: %q", gotAll)
	}
	for _, wantSub := range []string{"Build CI-OK and  done", "Item v2", "Col A\tCol B\ncell A1\tonly"} {
		if !strings.Contains(gotAll, wantSub) {
			t.Fatalf("multi-block plain copy missing %q in %q", wantSub, gotAll)
		}
	}

	// 4. Pasting rich clipboard data with inline images into a code block never inserts \ufffc.
	clipData := tt.ClipboardData()
	codeEd, codeTT := newTester("```go\n\n```")
	focus(codeEd, codeTT)
	codeLeaf := codeEd.Doc.Leaves()[0]
	codeEd.SetSelection(codeLeaf.Start, codeLeaf.Start)
	codeTT.SetClipboardData(clipData)
	codeTT.Key(ui.Cmd, ui.KeyV)
	if strings.Contains(codeEd.Doc.Blocks[0].Text(), document.InlineImagePlaceholder) {
		t.Fatalf("paste into code block leaked \\ufffc: %q", codeEd.Doc.Blocks[0].Text())
	}

	// 5. Single rule block CopyPlainText produces empty text consistently with multi-block.
	ruleLeaf := leaves[len(leaves)-1]
	e.SetSelection(ruleLeaf.Start, ruleLeaf.End)
	tt.Frame()
	if plain := e.selectionPlainText(ui.TextInputRange{Start: ruleLeaf.Start, End: ruleLeaf.End}, e.Engine.Fragment(), ""); plain != "" {
		t.Fatalf("rule selectionPlainText = %q; want empty", plain)
	}
}

func TestVirtualizedHeadingAndFootnoteBlockBackgroundHeight(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 160; i++ {
		fmt.Fprintf(&sb, "Paragraph %d filler line to trigger viewport virtualization.\n\n", i)
	}
	sb.WriteString("<h2 style=\"background-color:#E1EAFF\" data-bg=\"blue\">Offscreen Tinted Heading</h2>\n\n")
	sb.WriteString("Trailing paragraph with ref[^fn1].\n\n")
	sb.WriteString("<div style=\"background-color:#EEeff0\" data-bg=\"gray\">\n\n[^fn1]: Offscreen tinted footnote body.\n\n</div>\n")

	e := New(sb.String())
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 760, Theme: c.Theme()})
	}, 800, 500)
	tt.Frame()

	// Scroll to the bottom so offscreen heading and footnote materialize via virtualize.go.
	e.Scroll.SetY(1e6)
	tt.Frame()
	tt.Frame()

	for i := range e.decorations {
		d := *e.indexedDecoration(i)
		if d.kind != "block-bg" {
			continue
		}
		ri, ok := e.rowIDs[d.id]
		if !ok {
			t.Fatalf("missing row for decoration %q", d.id)
		}
		r := *e.indexedRow(ri)
		if d.rect.Y+d.rect.H > r.rect.Y+r.rect.H+0.5 {
			t.Fatalf("%s block-bg rect (%+v) extends past row bounds (%+v)", r.leaf.Block.Kind, d.rect, r.rect)
		}
		if r.leaf.Block.Kind == "heading" && d.rect.Y <= r.rect.Y {
			t.Fatalf("virtualized heading block-bg did not skip top margin: dec=%+v row=%+v", d.rect, r.rect)
		}
	}
}

func TestSVGStableCachingMalformedDimensionsAndPDFAspectRatio(t *testing.T) {
	validSVG := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="3000" height="300" viewBox="0 0 3000 300"><rect width="3000" height="300" fill="currentColor"/></svg>`))
	infSVG, _ := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1e40" height="1e40"><rect width="10" height="10"/></svg>`))
	zeroSVG, _ := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0" viewBox="0 0 0 0"><rect width="0" height="0"/></svg>`))

	if infRes := SVGImageResource(infSVG, true); infRes.HasVisual() || infRes.Problem != ImageUnsupported {
		t.Fatalf("expected +Inf SVG rejected as ImageUnsupported, got %+v", infRes)
	}
	if zeroRes := SVGImageResource(zeroSVG, true); zeroRes.HasVisual() || zeroRes.Problem != ImageUnsupported {
		t.Fatalf("expected 0x0 SVG rejected as ImageUnsupported, got %+v", zeroRes)
	}

	e := New("Inline <img src=\"wide.svg\" width=\"120\"> <img src=\"inf.svg\" alt=\"InfAlt\" width=\"60\"> <img src=\"zero.svg\" alt=\"ZeroAlt\" width=\"60\">")
	loadImage := func(src string) ImageResource {
		switch src {
		case "wide.svg":
			return ImageResource{SVG: validSVG, Width: 3000, Height: 300, Local: true}
		case "inf.svg":
			return ImageResource{SVG: infSVG, Local: true}
		case "zero.svg":
			return ImageResource{SVG: zeroSVG, Local: true}
		}
		return ImageResource{Problem: ImageMissing}
	}
	dark := false
	tt := ui.NewTester(func() {
		th := ui.LightTheme()
		if dark {
			th = ui.DarkTheme()
		}
		View(e, Options{Width: 720, Theme: th, LoadImage: loadImage})
	}, 760, 480)
	tt.Frame()
	lightPtr1 := e.images["wide.svg"].SVGFor(false)
	tt.Frame()
	lightPtr2 := e.images["wide.svg"].SVGFor(false)
	dark = true
	tt.Frame()
	darkPtr1 := e.images["wide.svg"].SVGFor(true)
	tt.Frame()
	darkPtr2 := e.images["wide.svg"].SVGFor(true)

	if lightPtr1 == nil || lightPtr1 != lightPtr2 {
		t.Fatalf("light SVG pointer changed across frames: %p vs %p", lightPtr1, lightPtr2)
	}
	if darkPtr1 == nil || darkPtr1 != darkPtr2 || darkPtr1 == lightPtr1 {
		t.Fatalf("dark SVG pointer unstable: %p vs %p (light=%p)", darkPtr1, darkPtr2, lightPtr1)
	}
	if e.images["inf.svg"].HasVisual() || e.images["zero.svg"].HasVisual() {
		t.Fatal("malformed inf/zero SVGs must not report HasVisual() == true")
	}

	// rasterizeSVGForPDF preserves 10:1 aspect ratio when clamping to 4096px max edge.
	wideRes := SVGImageResource(validSVG, true)
	img := rasterizeSVGForPDF(wideRes, 3000, 300, ui.LightTheme())
	if img == nil || img.Bounds().Dx() != 4096 || img.Bounds().Dy() != 410 {
		t.Fatalf("unexpected PDF SVG raster bounds: %v; want 4096x410", img.Bounds())
	}
	if rasterizeSVGForPDF(ImageResource{SVG: infSVG}, 100, 100, ui.LightTheme()) != nil {
		t.Fatal("expected nil PDF raster for +Inf SVG")
	}
}

func TestInlineImageCaretHalvesMixedLinkPopoverOutlineAndRelocateIME(t *testing.T) {
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="24" viewBox="0 0 80 24"><rect width="80" height="24" fill="#2563eb"/></svg>`))
	md := strings.Join([]string{
		"# <img src=\"logo.svg\" alt=\"ArcMD\" width=\"40\"> Release $v_1$",
		"",
		"<img src=\"plain.svg\" alt=\"Plain\" width=\"80\"> tail",
		"",
		"<a href=\"https://old.example\"><img src=\"logo.svg\" alt=\"Icon\" width=\"24\"> Docs</a>",
	}, "\n")
	ed := New(md)
	var opened []string
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(ed, Options{
			Width:      920,
			Theme:      c.Theme(),
			Outline:    true,
			SetOutline: func(bool) {},
			OpenLink:   func(u string) { opened = append(opened, u) },
			LoadImage: func(string) ImageResource {
				return SVGImageResource(svg, true)
			},
		})
	}, 960, 560)
	focus(ed, tt)

	// 1. Outline heading strips \ufffc into Alt while keeping math rendering non-nil.
	if len(ed.outline) != 1 || strings.Contains(ed.outline[0].text, document.InlineImagePlaceholder) || ed.outline[0].text != "ArcMD Release $v_1$" {
		t.Fatalf("unexpected outline item: %+v", ed.outline)
	}
	if om := ed.outlineMathRow(ed.outline[0], 400); om == nil {
		t.Fatal("expected non-nil outlineMathRow for heading with inline image + math")
	}

	// 2. Clicking left vs right half of non-linked inline image places caret before vs after image.
	rPlain := *ed.indexedRow(1)
	objPlain := rPlain.layout.objects[0]
	leftIdx := rPlain.layout.IndexAt(ui.Point{X: objPlain.rect.X + 2, Y: objPlain.rect.Y + objPlain.rect.H/2})
	rightIdx := rPlain.layout.IndexAt(ui.Point{X: objPlain.rect.X + objPlain.rect.W - 2, Y: objPlain.rect.Y + objPlain.rect.H/2})
	if leftIdx != 0 || rightIdx != 1 {
		t.Fatalf("inline image half-click indices = (%d, %d); want (0, 1)", leftIdx, rightIdx)
	}

	// 3. Mixed image+text link opens URL-only popover (hiding raw \ufffc label) and updates URL cleanly.
	mixedLeaf := ed.Doc.Leaves()[2]
	ed.SetSelection(mixedLeaf.Start+1, mixedLeaf.Start+1)
	ed.EditLink()
	tt.Frame()
	if !ed.linkOpen || !ed.linkHasInlineImage || strings.Contains(ed.linkText, document.InlineImagePlaceholder) {
		t.Fatalf("mixed link popover state: open=%v hasImg=%v text=%q", ed.linkOpen, ed.linkHasInlineImage, ed.linkText)
	}
	ed.linkURL = "https://new.example"
	ed.applyLink(false)
	for _, r := range ed.Doc.Blocks[2].Runs {
		if r.Style.Link != "https://new.example" {
			t.Fatalf("mixed link URL was not updated on all runs: %+v", ed.Doc.Blocks[2].Runs)
		}
	}

	// 4. RelocateImages updates active single-leaf IME composition snapshot runs.
	ed.SetSelection(rPlain.leaf.End, rPlain.leaf.End)
	ed.SetMarkedText(nil, "pin", ui.TextInputRange{Start: 0, End: 3})
	if ed.leafComp == nil {
		t.Fatal("expected active leafComp during IME preedit")
	}
	ed.RelocateImages(map[string]string{"plain.svg": "moved/plain.svg"})
	ed.UnmarkText()
	if got := ed.Doc.Blocks[1].Runs[0].Image.URL; got != "moved/plain.svg" {
		t.Fatalf("after UnmarkText, inline image URL = %q; want moved/plain.svg", got)
	}
	_ = transfer.Text
	_ = opened
}
