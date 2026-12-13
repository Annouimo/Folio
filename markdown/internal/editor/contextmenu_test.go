package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGlassContextMenuQARegressions(t *testing.T) {
	simulatePasteboard(t)

	// P1-1: Copying rich formatted text inside ArcMD and choosing "粘贴为纯文本"
	// pastes clean plain text without Markdown syntax markers (** / * / []()).
	e, tt := newTester("含 **加粗文字**、*斜体文字* 与 [一个链接](https://example.com)\n\n目标行")
	focus(e, tt)

	firstLeaf := e.Engine.LeafAtIndex(0)
	e.SetSelection(firstLeaf.Start, firstLeaf.End)
	tt.Frame()
	r0, _, ok := e.BoundsForRange(ui.TextInputRange{Start: firstLeaf.Start + 2, End: firstLeaf.Start + 2})
	if !ok {
		t.Fatal("missing bounds for first paragraph")
	}
	tt.RightClickAt(ui.Point{X: r0.X + 4, Y: r0.Y + r0.H/2})
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click 复制: %v", err)
	}

	secondLeaf := e.Engine.LeafAtIndex(1)
	e.SetSelection(secondLeaf.End, secondLeaf.End)
	tt.Frame()
	r1, _, ok := e.BoundsForRange(ui.TextInputRange{Start: secondLeaf.End, End: secondLeaf.End})
	if !ok {
		t.Fatal("missing bounds for second paragraph")
	}
	tt.RightClickAt(ui.Point{X: r1.X + 2, Y: r1.Y + r1.H/2})
	if err := tt.Click("粘贴为纯文本"); err != nil {
		t.Fatalf("click 粘贴为纯文本: %v", err)
	}
	wantPlain := "目标行含 加粗文字、斜体文字 与 一个链接"
	if got := e.Doc.Blocks[1].Text(); got != wantPlain {
		t.Fatalf("paste plain from in-app rich copy = %q; want %q", got, wantPlain)
	}
	for _, run := range e.Doc.Blocks[1].Runs {
		if run.Style.Bold || run.Style.Italic || run.Style.Link != "" {
			t.Fatalf("paste plain should not carry rich styles: %+v", e.Doc.Blocks[1].Runs)
		}
	}

	// P2-1 & P2-3: Submenu leaves a visible ~4 DIP gap when opening right AND
	// when flipping left near the right window edge, and omits ambiguous ">" hint.
	tt.RightClickAt(ui.Point{X: 220, Y: 120})
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu (right): %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.HasText(">") {
		t.Fatalf("insert submenu should not render ambiguous '>' hint text; texts=%q", tt.Texts())
	}
	triggerR, ok1 := tt.Find("插入元素")
	tableR, ok2 := tt.Find("表格")
	if !ok1 || !ok2 {
		t.Fatalf("missing submenu rects: trigger=%v table=%v", ok1, ok2)
	}
	// Main panel right edge is trigger right edge + 6px padding + 1px border;
	// submenu panel left edge is table item left edge - 6px padding - 1px border.
	mainRight := triggerR.X + triggerR.W + 7
	subLeft := tableR.X - 7
	if gap := subLeft - mainRight; gap < 3 || gap > 5 {
		t.Fatalf("right-opening submenu gap = %.2f DIP (mainRight=%.1f subLeft=%.1f); want ~4 DIP", gap, mainRight, subLeft)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Near right window edge (width=900): submenu flips to the left with ~4 DIP gap too.
	tt.RightClickAt(ui.Point{X: 600, Y: 120})
	if err := tt.Click("插入元素"); err != nil {
		t.Fatalf("open 插入元素 submenu (left flip): %v", err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	triggerL, ok1 := tt.Find("插入元素")
	tableL, ok2 := tt.Find("表格")
	if !ok1 || !ok2 {
		t.Fatalf("missing flipped submenu rects: trigger=%v table=%v", ok1, ok2)
	}
	mainLeft := triggerL.X - 7
	subRight := tableL.X + tableL.W + 7
	if gap := mainLeft - subRight; gap < 3 || gap > 5 {
		t.Fatalf("left-flipped submenu gap = %.2f DIP (subRight=%.1f mainLeft=%.1f); want ~4 DIP", gap, subRight, mainLeft)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// P2-2: Inside a code block, hide the quick-formatting strip (and color dots)
	// while keeping clipboard & insert actions available.
	ce, ctt := newTester("```go\nfunc main() {}\n```")
	focus(ce, ctt)
	codeStart := ui.UTF16Len("func ")
	codeEnd := ui.UTF16Len("func main")
	ce.SetSelection(codeStart, codeEnd)
	ctt.Frame()
	if _, found := ctt.AccessNamed("加粗"); found {
		t.Fatal("code block selection should not show floating selection bar")
	}
	cr, _, ok := ce.BoundsForRange(ui.TextInputRange{Start: codeStart, End: codeStart})
	if !ok {
		t.Fatal("missing bounds inside code block")
	}
	ctt.RightClickAt(ui.Point{X: cr.X + 4, Y: cr.Y + cr.H/2})
	for _, hidden := range []string{"加粗", "斜体", "下划线", "删除线", "行内代码", "添加链接", "清除样式", "清除背景"} {
		if _, found := ctt.AccessNamed(hidden); found {
			t.Fatalf("code block context menu should hide %q", hidden)
		}
	}
	for _, shown := range []string{"剪切", "复制", "复制为纯文本", "粘贴", "粘贴为纯文本", "插入元素", "全选"} {
		if _, found := ctt.AccessNamed(shown); !found {
			t.Fatalf("code block context menu missing %q", shown)
		}
	}
}

func TestGlassContextMenuRightClickDuringIMEComposition(t *testing.T) {
	e, tt := newTester("Hello")
	focus(e, tt)

	end := e.Len()
	e.SetSelection(end, end)
	e.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
	tt.Frame()

	if _, marked := e.MarkedRange(); !marked {
		t.Fatal("expected active marked text before right-click")
	}

	r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: end, End: end})
	if !ok {
		t.Fatal("missing bounds for composing range")
	}

	tt.RightClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
	if _, marked := e.MarkedRange(); marked {
		t.Fatal("expected marked text to be cleared once context menu opened")
	}
	if !e.ctxMenuOpen {
		t.Fatal("expected glass context menu to be open")
	}
	if _, found := tt.AccessNamed("粘贴为纯文本"); !found {
		t.Fatalf("expected glass context menu items after right-click; texts=%q", tt.Texts())
	}
	if got := e.Doc.Blocks[0].Text(); got != "Hellonihao" {
		t.Fatalf("document text after IME right-click = %q; want %q", got, "Hellonihao")
	}

	// Escape closes the menu and restores active IME text input on the editor.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.ctxMenuOpen {
		t.Fatal("expected Escape to close context menu")
	}
	active, noIME := tt.TextInputActive()
	if !active || noIME {
		t.Fatalf("after Escape: TextInputActive = (%v, %v); want (true, false)", active, noIME)
	}
}

func TestRightClickFoldedCodeCardDoesNotUnfold(t *testing.T) {
	e, tt := newTester("Intro paragraph\n\n```go\npackage main\nfunc main() {}\n```")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)

	codeID := e.Doc.Blocks[1].ID
	e.ToggleCodeFold(codeID)
	e.SetSelection(0, 0)
	tt.Frame()
	if !e.IsCodeFolded(codeID) {
		t.Fatal("expected code card to start folded")
	}

	codeLeaf, ok := e.Engine.LeafByID(codeID)
	if !ok {
		t.Fatal("missing code leaf")
	}
	r, _, ok := e.BoundsForRange(ui.TextInputRange{Start: codeLeaf.Start, End: codeLeaf.Start})
	if !ok {
		t.Fatal("missing folded code card bounds")
	}

	tt.RightClickAt(ui.Point{X: r.X + 24, Y: r.Y + 8})
	tt.Frame()
	if !e.ctxMenuOpen {
		t.Fatal("expected glass context menu to open on folded code card")
	}
	if !e.IsCodeFolded(codeID) {
		t.Fatal("right-clicking folded code card unexpectedly unfolded it")
	}
}

func TestRightClickDisplayMathPreviewDoesNotOpenSource(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("no writing surface")
	}
	r := e.rows[1]
	x, y := bounds.X+r.rect.X+r.rect.W/2, bounds.Y+r.rect.Y+r.mathTop+8
	nextY, rev := e.rows[2].rect.Y, e.Revision()
	checkPreview := func(stage string) {
		t.Helper()
		if !e.rows[1].mathHidden || e.rows[1].mathPanel != 0 || e.rows[2].rect.Y != nextY || e.Revision() != rev {
			t.Fatalf("%s expanded the preview, reflowed the page, or edited the document", stage)
		}
	}
	tt.PressButton(ui.Point{X: x, Y: y}, 1, 1)
	checkPreview("right button down")
	tt.ReleaseButton(ui.Point{X: x, Y: y}, 1)
	if !e.ctxMenuOpen {
		t.Fatal("expected the normal context menu")
	}
	checkPreview("context menu open")
	if copyItem, ok := tt.AccessNamed("复制"); !ok || !copyItem.Disabled {
		t.Fatal("right-clicking the preview should not select the whole formula for copying")
	}
	if pasteItem, ok := tt.AccessNamed("粘贴"); !ok || pasteItem.Disabled {
		t.Fatal("expected the normal paste command")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	checkPreview("context menu dismissed")
	tt.Advance(time.Second)
	tt.ClickAt(ui.Point{X: x, Y: y})
	checkPreview("first left click")
	tt.ClickAt(ui.Point{X: x, Y: y})
	if e.rows[1].mathHidden {
		t.Fatal("second left click did not open the source")
	}
}

func TestRightClickDisplayMathSourceKeepsTextSelection(t *testing.T) {
	e, tt := newTester("Before\n\n" + integralMarkdown + "\n\nAfter")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	focus(e, tt)
	r := e.rows[1]
	const selected = `\int`
	e.SetSelection(r.leaf.Start, r.leaf.Start+len(selected))
	tt.Frame()
	r = e.rows[1]
	if r.mathHidden {
		t.Fatal("expected the source to be open")
	}
	bounds, _ := tt.Find("文档")
	at := r.layout.Caret(1)
	tt.RightClickAt(ui.Point{X: bounds.X + r.x + at.X, Y: bounds.Y + r.y + at.Y + at.H/2})
	tt.Frame()
	if !e.ctxMenuOpen || e.rows[1].mathHidden {
		t.Fatal("context menu closed the source")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != selected {
		t.Fatalf("copied %q, want just the text selection %q", got, selected)
	}
	r = e.rows[1]
	end := r.layout.Caret(len(integralSource))
	x, y := bounds.X+r.x+end.X, bounds.Y+r.y+end.Y+end.H/2
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.SetClipboard("+1")
	tt.RightClickAt(ui.Point{X: x, Y: y})
	if err := tt.Click("粘贴"); err != nil {
		t.Fatal(err)
	}
	if len(e.Doc.Blocks) != 3 || e.Doc.Blocks[1].Text() != integralSource+"+1" {
		t.Fatalf("paste should append to the source, got %q", e.Text())
	}
}

func TestGlassContextMenuRightClickMovesCaretAndPreservesSelection(t *testing.T) {
	e := New("First line\n\nMiddle spacer\n\nAnother spacer\n\nSixth paragraph target")
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: c.Size().Get().Width, Theme: c.Theme()})
	}, 900, 620)
	focus(e, tt)

	// Start with collapsed caret at offset 0 on First line.
	e.SetSelection(0, 0)
	tt.Frame()

	lastBlock := e.Doc.Blocks[len(e.Doc.Blocks)-1]
	targetLeaf, _ := e.Engine.LeafByID(lastBlock.ID)
	targetIdx := targetLeaf.Start + ui.UTF16Len("Sixth ")
	targetRect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: targetIdx, End: targetIdx})
	if !ok {
		t.Fatal("missing bounds for target paragraph")
	}

	// Right-click moves collapsed caret to the clicked paragraph before opening menu.
	tt.RightClickAt(ui.Point{X: targetRect.X + 4, Y: targetRect.Y + targetRect.H/2})
	if !e.ctxMenuOpen {
		t.Fatal("expected context menu to open")
	}
	if e.Anchor != e.Caret || e.Caret < targetLeaf.Start {
		t.Fatalf("expected right-click to move collapsed caret into target paragraph (>= %d), got (%d, %d)", targetLeaf.Start, e.Anchor, e.Caret)
	}

	// Dismiss menu, establish a range selection on First line, then right-click far below:
	// the non-empty selection must stay intact.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.ctxMenuOpen {
		t.Fatal("expected Escape to close context menu")
	}
	selEnd := ui.UTF16Len("First")
	e.SetSelection(0, selEnd)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: targetRect.X + 4, Y: targetRect.Y + targetRect.H/2})
	if !e.ctxMenuOpen {
		t.Fatal("expected context menu to reopen")
	}
	if e.Anchor != 0 || e.Caret != selEnd {
		t.Fatalf("expected non-empty selection (0, %d) to be preserved, got (%d, %d)", selEnd, e.Anchor, e.Caret)
	}
}
