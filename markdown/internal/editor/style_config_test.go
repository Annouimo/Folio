package editor

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPageStyleTokensComparisonAndTypography(t *testing.T) {
	theme := ui.LightTheme()
	base := pageOf(Page{}, theme)
	clone := clonePage(base)
	if !samePage(base, clone) {
		t.Fatal("cloned base Page did not compare equal")
	}

	checks := []func(*Page){
		func(p *Page) { p.BoldWeight = 700 },
		func(p *Page) { p.HeadingWeight = 700 },
		func(p *Page) { p.TableAlign = "center" },
		func(p *Page) { p.TableHeaderAlign = "right" },
		func(p *Page) { p.TableHeaderWeight = 700 },
		func(p *Page) { p.HeadingText = s.RGB(20, 40, 120) },
		func(p *Page) { p.BoldText = s.RGB(180, 30, 40) },
		func(p *Page) { p.TableHeaderText = s.RGB(10, 90, 60) },
		func(p *Page) { p.TableStripe = s.RGB(240, 244, 250) },

		func(p *Page) { p.InlineTexFill = s.RGB(230, 243, 255) },
		func(p *Page) { p.TexBlockFill = s.RGB(240, 248, 255) },
	}
	for i, mutate := range checks {
		p := clonePage(base)
		mutate(&p)
		if samePage(base, p) {
			t.Fatalf("mutation %d was ignored by samePage", i)
		}
		if !samePage(p, clonePage(p)) {
			t.Fatalf("mutation %d lost by clonePage", i)
		}
	}

	// Verify HeadingWeight, BoldWeight, HeadingText, BoldText, and explicit TextColor precedence.
	headingColor := s.RGB(18, 52, 86)
	boldColor := s.RGB(190, 40, 20)

	doc := ImportMarkdown("## 章节标题\n\n普通 **加粗** 与 <span data-color=\"red\">**红色加粗**</span>")
	ed := FromDocument(doc)
	pg := Page{
		HeadingWeight: 750,
		BoldWeight:    800,
		HeadingText:   headingColor,
		BoldText:      boldColor,
	}
	ed.layout(Options{Width: 900, Theme: theme, Page: pg})

	// Check heading block metrics & span colors.
	hBlock := ed.Doc.Blocks[0]
	hm := ed.blockMetrics(hBlock, 740, false)
	if hm.font.Weight != 750 {
		t.Fatalf("heading font.Weight = %d, want 750", hm.font.Weight)
	}
	hSpans := ed.blockSpans(hBlock, hm.font, false, theme)
	if len(hSpans) == 0 || s.Resolve(hSpans[0].Style).TextColor() != headingColor {
		t.Fatalf("heading span color = %+v, want %+v", hSpans, headingColor)
	}

	// Check bold run weight/color and explicit run color override.
	pBlock := ed.Doc.Blocks[1]
	pm := ed.blockMetrics(pBlock, 740, false)
	pSpans := ed.blockSpans(pBlock, pm.font, false, theme)
	var sawBoldCustom, sawExplicitRed bool
	for _, sp := range pSpans {
		switch strings.TrimSpace(sp.Text) {
		case "加粗":
			if int(s.Resolve(sp.Style).FontWeight()) != 800 || s.Resolve(sp.Style).TextColor() != boldColor {
				t.Fatalf("bold span = (weight=%d, color=%+v), want (800, %+v)", int(s.Resolve(sp.Style).FontWeight()), s.Resolve(sp.Style).TextColor(), boldColor)
			}
			sawBoldCustom = true
		case "红色加粗":
			if int(s.Resolve(sp.Style).FontWeight()) != 800 || s.Resolve(sp.Style).TextColor() != boldColor {
				t.Fatalf("explicit colored bold span = (weight=%d, color=%+v), want (800, %+v)", int(s.Resolve(sp.Style).FontWeight()), s.Resolve(sp.Style).TextColor(), boldColor)
			}
			sawExplicitRed = true
		}
	}
	if !sawBoldCustom || !sawExplicitRed {
		t.Fatalf("missing expected spans in %+v", pSpans)
	}
}
