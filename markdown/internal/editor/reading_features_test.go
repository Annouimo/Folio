package editor

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Annouimo/Folio/markdown/internal/document"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestInlineMathUTF16EditingAndRoundTrip(t *testing.T) {
	source := `😀 before $\frac{x^2}{2}$ middle $y_1$ after`
	e, tt := newTester(source)
	r := e.rows[0]
	if len(r.layout.objects) != 2 {
		t.Fatalf("objects: %d, %q", len(r.layout.objects), e.Text())
	}
	for _, o := range r.layout.objects {
		if r.layout.model(o.index) != o.start || r.layout.model(o.index+1) != o.end {
			t.Fatal("UTF16 mapping")
		}
		if len(r.layout.SelectionRects(ui.TextInputRange{Start: o.start + 1, End: o.end - 1})) == 0 {
			t.Fatal("hidden-source selection missing")
		}
	}
	last := r.layout.Caret(document.Len(source))
	if last.X <= r.layout.objects[1].rect.X {
		t.Fatal("trailing text offset lost")
	}
	if strings.TrimSpace(ExportMarkdown(e.Doc)) != source {
		t.Fatal("TeX escaped on export", ExportMarkdown(e.Doc))
	}
	b, _ := tt.Find("文档")
	o := r.layout.objects[0]
	tt.ClickAt(ui.Point{X: b.X + r.x + o.rect.X + o.rect.W/2, Y: b.Y + r.y + o.rect.Y + o.rect.H/2})
	tt.Frame()
	if e.inlineEditing == "" || len(e.rows[0].layout.objects) != 2 || !e.rows[0].layout.objects[0].editing {
		t.Fatal("formula did not enter live inline editing", e.Caret, e.focused, e.inlineEditing, len(e.rows[0].layout.objects), o.rect, r.x, r.y, b, e.clickSeq)
	}
	e.SetSelection(e.Len(), e.Len())
	tt.Frame()
	if len(e.rows[0].layout.objects) != 2 {
		t.Fatal("formula did not restore")
	}
	for _, s := range []string{`price $5 and $6`, "`$x$`", `\$escaped\$`, "$$x$$", "$ x$", "$x $"} {
		x, _ := newTester(s)
		if len(x.rows[0].layout.objects) > 0 {
			t.Errorf("literal rendered: %s", s)
		}
	}
}

func TestInlineMathSourceDragSelection(t *testing.T) {
	const formula = `\frac{x^2}{2}`
	e, tt := newTester("😀 before $" + formula + "$ after.\n\nAnother paragraph.")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	r := e.rows[0]
	o := r.layout.objects[0]
	bounds, _ := tt.Find("文档")
	tt.ClickAt(ui.Point{X: bounds.X + r.x + o.rect.X + o.rect.W/2, Y: bounds.Y + r.y + o.rect.Y + o.rect.H/2})
	if e.inlinePopLayout == nil {
		t.Fatal("source popover did not open")
	}
	start := e.inlinePopStart
	x, y := bounds.X+e.inlinePopSource.X, bounds.Y+e.inlinePopRect.Y+e.inlinePopRect.H/2
	point := func(i int) float32 { return x + e.inlinePopLayout.Caret(i).X }
	a, z := point(6), point(9)
	tt.Press(ui.Point{X: a, Y: y}, 0)
	tt.MoveTo(ui.Point{X: z, Y: y})
	tt.Release(ui.Point{X: z, Y: y})
	if got := e.Selection().Range; got.Start != start+6 || got.End != start+9 {
		t.Fatalf("wrong source selection: %+v", got)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "x^2" {
		t.Fatalf("copied %q, want x^2", got)
	}

	// A reverse drag beyond the popover stays in the TeX rather than
	// selecting the paragraph behind it or including the opening dollar.
	tt.Press(ui.Point{X: z, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x - 30, Y: y + 40})
	tt.Release(ui.Point{X: x - 30, Y: y + 40})
	if e.Anchor != start+9 || e.Caret != start || e.inlinePopLayout == nil {
		t.Fatalf("reverse drag left the TeX source: anchor %d, caret %d", e.Anchor, e.Caret)
	}

	tt.Advance(600 * time.Millisecond)
	tt.Press(ui.Point{X: point(len(formula)), Y: y}, ui.Shift)
	tt.Release(ui.Point{X: point(len(formula)), Y: y})
	if e.Anchor != start+9 || e.Caret != start+len(formula) {
		t.Fatalf("Shift-click did not extend the TeX selection: anchor %d, caret %d", e.Anchor, e.Caret)
	}

	tt.Advance(600 * time.Millisecond)
	tt.ClickCount(ui.Point{X: a, Y: y}, 2)
	if got := e.Selection().Range; got.Start != start || got.End != start+len(formula) {
		t.Fatalf("double-click should select the TeX token without delimiters: %+v", got)
	}
}

func TestInlineMathSourcePointerStaysInPopover(t *testing.T) {
	const formula = `\frac{x^2}{2}`
	for _, name := range []string{"right click", "drag to viewport edge"} {
		t.Run(name, func(t *testing.T) {
			e, tt := newTester("Before $" + formula + "$ after.\n\n" + strings.Repeat("Another paragraph for scrolling.\n\n", 35))
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			r := e.rows[0]
			o := r.layout.objects[0]
			bounds, _ := tt.Find("文档")
			tt.ClickAt(ui.Point{X: bounds.X + r.x + o.rect.X + o.rect.W/2, Y: bounds.Y + r.y + o.rect.Y + o.rect.H/2})
			if e.inlinePopLayout == nil {
				t.Fatal("source popover did not open")
			}
			x := bounds.X + e.inlinePopSource.X
			y := bounds.Y + e.inlinePopRect.Y + e.inlinePopRect.H/2
			point := func(i int) float32 { return x + e.inlinePopLayout.Caret(i).X }
			if name == "right click" {
				anchor, caret := e.Anchor, e.Caret
				tt.RightClickAt(ui.Point{X: point(6), Y: y})
				if e.inlinePopLayout == nil || e.Anchor != anchor || e.Caret != caret {
					t.Fatalf("right-click moved the selection from %d:%d to %d:%d or closed the popover", anchor, caret, e.Anchor, e.Caret)
				}
				if !e.ctxMenuOpen {
					t.Fatal("right-click did not open the context menu")
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if e.ctxMenuOpen || e.inlinePopLayout == nil || e.Anchor != anchor || e.Caret != caret {
					t.Fatalf("dismissing the context menu did not return to the same source position: menu=%v, popover=%v, focus=%v, selection=%d:%d", e.ctxMenuOpen, e.inlinePopLayout != nil, e.focused, e.Anchor, e.Caret)
				}
				return
			}
			if e.Scroll.Y() >= e.Scroll.MaxY() {
				t.Fatal("document needs room to scroll down")
			}
			initialY, start := e.Scroll.Y(), e.inlinePopStart
			a, z := point(6), point(9)
			edge := bounds.Y + e.viewport - 5
			tt.Press(ui.Point{X: a, Y: y}, 0)
			tt.MoveTo(ui.Point{X: z, Y: edge})
			for range 10 {
				tt.Advance(20 * time.Millisecond)
				tt.Frame()
			}
			tt.Release(ui.Point{X: z, Y: edge})
			if e.Scroll.Y() != initialY {
				t.Errorf("dragging TeX source scrolled the document: %g → %g", initialY, e.Scroll.Y())
			}
			if e.inlinePopLayout == nil || e.Anchor != start+6 || e.Caret != start+9 {
				t.Errorf("drag at the viewport edge lost the source selection: %d:%d", e.Anchor, e.Caret)
			}
		})
	}
}

func TestInlineMathDigitStartAndAdjacentLiteralDollarRoundTrip(t *testing.T) {
	// Issue #91: digit-starting inline formulas ($1$, $0$, $1 \le i \le n$)
	// followed by $a_i$, plus adjacent escaped/code '$' and spaced \(...\)/$$...$$.
	cases := []struct {
		name      string
		src       string
		wantCount int
		wantNoEsc bool
	}{
		{
			name:      "digit-range-then-ai",
			src:       `设 $1 \le i \le n$，则 $a_i$ 满足条件。`,
			wantCount: 2,
			wantNoEsc: true,
		},
		{
			name:      "digit-only-and-ai",
			src:       `取 $0$、$1$ 与 $a_i$`,
			wantCount: 3,
			wantNoEsc: true,
		},
		{
			name:      "digit-coeff",
			src:       `系数 $2a_i + 1$ 为正`,
			wantCount: 1,
			wantNoEsc: true,
		},
		{
			name:      "escaped-dollar-before-ai",
			src:       `花费 \$5，$a_i$ 成立`,
			wantCount: 1,
		},
		{
			name:      "code-dollar-before-ai",
			src:       "符号 `$`，$a_i$ 成立",
			wantCount: 1,
		},
		{
			name:      "code-backslash-before-ai",
			src:       "符号 `\\`$a_i$ 成立",
			wantCount: 1,
		},
		{
			name:      "unclosed-dollar-prev-line-soft",
			src:       "unclosed $foo\nnext line $a_i$",
			wantCount: 1,
		},
		{
			name:      "unclosed-dollar-prev-line-hard",
			src:       "unclosed $foo  \nnext line $a_i$",
			wantCount: 1,
		},
		{
			name:      "spaced-paren-and-inline-double-dollar",
			src:       `前缀 \( a_i \) 与 $$ b_j $$ 后缀`,
			wantCount: 2,
		},
		{
			name:      "heading-digit-and-ai",
			src:       `## $1 \le i \le n$ 与 $a_i$`,
			wantCount: 2,
			wantNoEsc: true,
		},
		{
			name:      "digit-math-and-local-image-with-spaces",
			src:       "See $1$ and ![a](assets/a b.png)\nthen $a_i$.",
			wantCount: 3, // Two formulas and one image.
			wantNoEsc: true,
		},
	}

	countObjects := func(ed *Editor) int {
		total := 0
		for _, r := range ed.rows {
			if r.layout != nil {
				total += len(r.layout.objects)
			}
		}
		return total
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newTester(tc.src)
			if got := countObjects(e); got != tc.wantCount {
				t.Fatalf("initial render objects = %d, want %d; runs=%+v", got, tc.wantCount, e.Doc.Blocks[0].Runs)
			}
			// Edit end of paragraph to force re-serialization (not raw ImportSource reuse),
			// then re-import and verify formulas still render without corrupting into $a_i\$.
			e.SetSelection(e.Len(), e.Len())
			e.ReplaceText(nil, "!")
			exported := ExportMarkdown(e.Doc)
			if strings.Contains(exported, `$a_i\$`) || strings.Contains(exported, `a_i\$`) {
				t.Fatalf("exported Markdown corrupted closing dollar into \\$: %q", exported)
			}
			if tc.wantNoEsc && strings.Contains(exported, `\$`) {
				t.Fatalf("unexpected escaped dollar in exported Markdown: %q", exported)
			}
			reopened, _ := newTester(exported)
			if got := countObjects(reopened); got != tc.wantCount {
				t.Fatalf("reopened render objects = %d, want %d; exported=%q runs=%+v", got, tc.wantCount, exported, reopened.Doc.Blocks[0].Runs)
			}
		})
	}

	// Link URL containing '$' must stay untouched while math in link/prose still works.
	linkSrc := `见 [链接](https://example.com/$a$/$b$) 与 $1 \le i \le n$ 和 $a_i$`
	e, _ := newTester(linkSrc)
	if got := len(e.rows[0].layout.objects); got != 2 {
		t.Fatalf("link case objects = %d, want 2; runs=%+v", got, e.Doc.Blocks[0].Runs)
	}
	foundLink := false
	for _, r := range e.Doc.Blocks[0].Runs {
		if r.Style.Link == "https://example.com/$a$/$b$" {
			foundLink = true
			break
		}
	}
	if !foundLink {
		t.Fatalf("link destination corrupted: %+v", e.Doc.Blocks[0].Runs)
	}

	// GFM table cells with digit-starting math and $a_i$.
	tableSrc := "| 序号 | 公式 |\n| --- | --- |\n| $1$ | $1 \\le i \\le n$，$a_i$ |\n"
	te, _ := newTester(tableSrc)
	row := te.Doc.Blocks[0].Children[1]
	c0 := row.Children[0]
	c1 := row.Children[1]
	if got := len(inlineTokensInBlock(c0, c0.Text())); got != 1 {
		t.Fatalf("table cell 0 tokens = %d, want 1; runs=%+v", got, c0.Runs)
	}
	if got := len(inlineTokensInBlock(c1, c1.Text())); got != 2 {
		t.Fatalf("table cell 1 tokens = %d, want 2; runs=%+v", got, c1.Runs)
	}
}

func TestClipboardMarkdownHTMLAndLiteralPaste(t *testing.T) {
	for _, source := range []string{"# Title", "- one\n- two", "| a | b |\n|---|---|\n| 1 | 2 |", "```go\nx := 1\n```"} {
		e, tt := newTester("")
		focus(e, tt)
		tt.SetClipboard(source)
		tt.Key(ui.Cmd, ui.KeyV)
		if e.Doc.Blocks[0].Kind == "paragraph" {
			t.Fatal("flattened Markdown", source)
		}
		e.SetSelection(0, e.Len())
		tt.Key(ui.Cmd, ui.KeyC)
		data, err := tt.ClipboardData().Read(transfer.HTML)
		if err == nil || len(data) > 0 {
			t.Fatal("unexpected HTML")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if e.Text() != "" {
			t.Fatal("paste not one undo")
		}
	}
	d := ImportHTML(`<p>H<sub>2</sub>O and x<sup>2</sup> <a href="https://example.com/?x=1&amp;y=2">link</a></p>`)
	round := ImportMarkdown(ExportMarkdown(d))
	if !reflect.DeepEqual(d.Blocks[0].Runs, round.Blocks[0].Runs) {
		t.Fatal("scripts roundtrip", ExportMarkdown(d), round.Blocks[0].Runs)
	}
	e, tt := newTester("```\ncode\n```")
	focus(e, tt)
	e.SetSelection(4, 4)
	tt.SetClipboard("# literal")
	tt.Key(ui.Cmd, ui.KeyV)
	if e.Text() != "code# literal" || e.Doc.Blocks[0].Kind != "code" {
		t.Fatal("literal paste")
	}
}

func TestBracketPairingSelectionIMEAndUndo(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	tt.Type("（")
	if e.Text() != "（）" || e.Caret != 1 {
		t.Fatal(e.Text(), e.Caret)
	}
	tt.Key(0, ui.KeyBackspace)
	if e.Text() != "" {
		t.Fatal("paired deletion")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "（）" {
		t.Fatal("paired undo")
	}
	e.SetSelection(0, e.Len())
	tt.Type("你好😀")
	e.SetSelection(0, e.Len())
	tt.Type("「")
	if e.Text() != "「你好😀」" || e.Selection().Range.End != 5 {
		t.Fatal("wrap", e.Text(), e.Selection())
	}
	e.SetSelection(0, e.Len())
	tt.Type("")
	tt.Compose("（", 1)
	if e.Text() != "" {
		t.Fatal("preedit saved")
	}
	tt.Type("（")
	if e.Text() != "（）" || e.Caret != 1 {
		t.Fatal("IME pair", e.Text(), e.Caret)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "" {
		t.Fatal("IME pair undo")
	}
	tt.Type("(")
	tt.Type("x")
	tt.Type(")")
	if e.Text() != "(x)" || e.Caret != 3 {
		t.Fatal("closer duplicated", e.Text(), e.Caret)
	}
	e.SetSelection(0, e.Len())
	tt.Type("don't")
	if e.Text() != "don't" {
		t.Fatal("apostrophe paired")
	}
}

func TestFootnoteClickReturnAndScripts(t *testing.T) {
	e, tt := newTester("Text[^proof] and x<sup>2</sup>.\n\n[^proof]: A note with **bold** text.")
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "footnote" || len(e.rows[0].layout.objects) != 1 {
		t.Fatal("footnote import", e.Doc.Blocks)
	}
	r := e.rows[0]
	o := r.layout.objects[0]
	b, _ := tt.Find("文档")
	tt.ClickAt(ui.Point{X: b.X + r.x + o.rect.X + 2, Y: b.Y + r.y + o.rect.Y + 2})
	if e.LeafAt(e.Caret).Block.Kind != "footnote" {
		t.Fatal("click did not jump", e.Caret, e.focused, e.clickSeq, o.rect, r.x, r.y, b, e.notes)
	}
	if !e.ReturnFootnote() || e.Caret != 4 {
		t.Fatal("return lost originating reference", e.Caret)
	}
	md := ExportMarkdown(e.Doc)
	round := ImportMarkdown(md)
	if round.Blocks[1].NoteLabel != "proof" || round.Blocks[0].Text() != e.Doc.Blocks[0].Text() {
		t.Fatal("footnote round trip", md)
	}
	e.SetSelection(1, 1)
	e.InsertFootnote()
	tt.Frame()
	if e.LeafAt(e.Caret).Block.Kind != "footnote" || !e.ReturnFootnote() || e.Caret != 1 {
		t.Fatal("new footnote has no return target")
	}
}

func TestLinkPopoverEditsWholeStyledLink(t *testing.T) {
	e, tt := newTester("Visit [**our** site](https://example.com) today.")
	focus(e, tt)
	e.SetSelection(8, 8)
	e.EditLink()
	tt.Frame()
	if e.linkText != "our site" || !tt.HasText("编辑链接") {
		t.Fatal("link range", e.linkText)
	}
	e.linkText = "新链接"
	e.linkURL = "https://example.org"
	tt.Frame()
	if err := tt.Click("应用链接"); err != nil {
		t.Fatal(err)
	}
	if e.Text() != "Visit 新链接 today." || e.linkAt(7) != "https://example.org" {
		t.Fatal("link not applied", e.Text())
	}
	e.Undo()
	if e.Text() != "Visit our site today." {
		t.Fatal("link undo")
	}
	e.EditLink()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if e.linkOpen {
		t.Fatal("escape")
	}
}

func TestClickingAfterLinkPlacesCaretWithoutOpeningPopover(t *testing.T) {
	url := "https://github.com/Ciao1019/ArcMD/issues/20"
	e := New("- [" + url + "](" + url + ")")
	var opened string
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 820, Theme: c.Theme(), OpenLink: func(u string) { opened = u }})
	}, 820, 600)
	tt.Frame()

	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	r := e.rows[0]
	rects := r.layout.SelectionRects(ui.TextInputRange{Start: 0, End: r.leaf.End - r.leaf.Start})
	if len(rects) == 0 {
		t.Fatal("missing link selection rects")
	}
	linkRect := rects[0]
	cy := b.Y + r.y + linkRect.Y + linkRect.H/2
	afterX := b.X + r.x + linkRect.X + linkRect.W + 48
	midX := b.X + r.x + linkRect.X + linkRect.W/2

	// Clicking in blank space to the right of the link places caret at end without opening popover.
	tt.ClickAt(ui.Point{X: afterX, Y: cy})
	tt.Frame()
	if e.linkOpen || tt.HasText("编辑链接") {
		t.Fatal("clicking after link unexpectedly opened link popover")
	}
	if e.Caret != r.leaf.End || e.Anchor != r.leaf.End {
		t.Fatalf("expected caret at line end %d, got (%d, %d)", r.leaf.End, e.Anchor, e.Caret)
	}
	tt.Type(" 已修复")
	tt.Frame()
	if e.Text() != url+" 已修复" || e.Doc.Blocks[0].Runs[len(e.Doc.Blocks[0].Runs)-1].Style.Link != "" {
		t.Fatalf("typing after link failed or extended link: %+v", e.Doc.Blocks[0].Runs)
	}

	// Cmd-clicking in blank space to the right of the link does not trigger OpenLink.
	tt.Press(ui.Point{X: afterX + 60, Y: cy}, ui.Cmd)
	tt.Release(ui.Point{X: afterX + 60, Y: cy})
	tt.Frame()
	if opened != "" {
		t.Fatalf("Cmd-clicking blank space after link opened %q", opened)
	}

	// Dragging across the link selects text without opening the popover.
	tt.Press(ui.Point{X: midX - 30, Y: cy}, 0)
	tt.MoveTo(ui.Point{X: midX + 30, Y: cy})
	tt.Frame()
	tt.Release(ui.Point{X: midX + 30, Y: cy})
	tt.Frame()
	if e.linkOpen || e.Anchor == e.Caret {
		t.Fatalf("dragging across link should select text without popover: linkOpen=%v sel=(%d,%d)", e.linkOpen, e.Anchor, e.Caret)
	}

	// Single-clicking directly inside the link glyphs opens the link popover; Cmd-clicking opens URL.
	tt.Press(ui.Point{X: midX, Y: cy}, ui.Cmd)
	tt.Release(ui.Point{X: midX, Y: cy})
	tt.Frame()
	if opened != url {
		t.Fatalf("Cmd-clicking link glyphs got %q, want %q", opened, url)
	}
	tt.Advance(time.Second)
	tt.ClickAt(ui.Point{X: midX, Y: cy})
	tt.Frame()
	if !e.linkOpen || !tt.HasText("编辑链接") {
		t.Fatal("clicking directly inside link glyphs did not open link popover")
	}
}

// "Open link" in the link popover closes it: where the link leads must not
// stay covered by the popover.
func TestLinkPopoverOpenLinkClosesPopover(t *testing.T) {
	url := "https://github.com/Ciao1019/ArcMD/issues/20"
	e := New("- [" + url + "](" + url + ")")
	var opened string
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 820, Theme: c.Theme(), OpenLink: func(u string) { opened = u }})
	}, 820, 600)
	tt.Frame()

	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	r := e.rows[0]
	rects := r.layout.SelectionRects(ui.TextInputRange{Start: 0, End: r.leaf.End - r.leaf.Start})
	if len(rects) == 0 {
		t.Fatal("missing link selection rects")
	}
	linkRect := rects[0]
	x := b.X + r.x + linkRect.X + linkRect.W/2
	y := b.Y + r.y + linkRect.Y + linkRect.H/2
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if !e.linkOpen || !tt.HasText("编辑链接") {
		t.Fatal("clicking the link did not open the link popover")
	}
	if err := tt.Click("打开链接"); err != nil {
		t.Fatalf("click 打开链接: %v", err)
	}
	tt.Frame()
	if opened != url {
		t.Fatalf("打开链接 opened %q, want %q", opened, url)
	}
	if e.linkOpen {
		t.Fatal("the popover stayed open after opening the link")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("编辑链接") {
		t.Fatalf("the popover still shows after opening the link: %q", tt.Texts())
	}
}

func TestReadOnlyDirectLinksAndCustomNotice(t *testing.T) {
	e := New("[Jump](guide/setup.md)")
	e.ReadOnly = true
	var opened string
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Width:          820,
			Theme:          c.Theme(),
			DirectLinks:    true,
			ReadOnlyNotice: "MDZip archive is read-only",
			OpenLink:       func(u string) { opened = u },
		})
	}, 820, 600)
	tt.Frame()

	b, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	r := e.rows[0]
	rects := r.layout.SelectionRects(ui.TextInputRange{Start: 0, End: r.leaf.End - r.leaf.Start})
	if len(rects) == 0 {
		t.Fatal("missing link rect")
	}
	cx := b.X + r.x + rects[0].X + rects[0].W/2
	cy := b.Y + r.y + rects[0].Y + rects[0].H/2
	tt.ClickAt(ui.Point{X: cx, Y: cy})
	tt.Frame()
	if opened != "guide/setup.md" {
		t.Fatalf("single click with DirectLinks=true opened %q, want guide/setup.md", opened)
	}
	if e.readOnlyNotice != "MDZip archive is read-only" {
		t.Fatalf("readOnlyNotice = %q", e.readOnlyNotice)
	}
}
