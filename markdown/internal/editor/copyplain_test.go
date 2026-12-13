package editor

import (
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestCopyPlainTextContextMenuBlockMenusReadOnlyAndRebind(t *testing.T) {
	e := New("- **第一项**\n- 第二项\n\n普通段落")
	customBindings := map[string]Combo(nil)
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 680, Theme: c.Theme(), Bindings: customBindings})
	}, 720, 480)
	focus(e, tt)

	// Empty selection disables 复制为纯文本 in right-click context menu.
	e.SetSelection(0, 0)
	tt.SetClipboard("empty-selection")
	tt.Frame()
	rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	if !ok {
		t.Fatal("missing bounds for selection start")
	}
	tt.RightClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	node, ok := tt.AccessNamed("复制为纯文本")
	if !ok {
		t.Fatal("context menu missing 复制为纯文本")
	}
	if !node.Disabled {
		t.Fatal("expected 复制为纯文本 to be disabled with empty selection")
	}
	_ = tt.Click("复制为纯文本")
	if got := tt.Clipboard(); got != "empty-selection" {
		t.Fatalf("disabled 复制为纯文本 altered clipboard: %q", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Selecting the two list items and choosing 复制为纯文本 strips "- " and "**".
	leaves := e.Doc.Leaves()
	e.SetSelection(leaves[0].Start, leaves[1].End)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	if err := tt.Click("复制为纯文本"); err != nil {
		t.Fatalf("click 复制为纯文本: %v", err)
	}
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("context menu plain copy = %q; want %q", got, want)
	}

	// Read-only mode keeps 复制为纯文本 available via both menu and shortcut.
	e.SetReadOnly(true)
	tt.SetClipboard("stale")
	tt.Frame()
	tt.RightClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	if _, ok := tt.AccessNamed("复制为纯文本"); !ok {
		t.Fatal("read-only context menu missing 复制为纯文本")
	}
	if err := tt.Click("复制为纯文本"); err != nil {
		t.Fatalf("read-only click 复制为纯文本: %v", err)
	}
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("read-only menu plain copy = %q; want %q", got, want)
	}

	tt.SetClipboard("stale2")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("read-only shortcut plain copy = %q; want %q", got, want)
	}

	// Multi-block selection supports both shortcut and right-click context menu 复制为纯文本.
	e.SetReadOnly(false)
	e.SelectBlocks(e.Doc.Blocks[0].ID, e.Doc.Blocks[1].ID)
	tt.SetClipboard("stale4")
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("multi-block shortcut plain copy = %q; want %q", got, want)
	}
	tt.SetClipboard("stale5")
	tt.RightClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2})
	if err := tt.Click("复制为纯文本"); err != nil {
		t.Fatalf("multi-block context menu 复制为纯文本: %v", err)
	}
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("multi-block context menu plain copy = %q; want %q", got, want)
	}

	// Rebinding copy-plain shifts which shortcut triggers it.
	e.clearBlocks()
	e.SetSelection(leaves[0].Start, leaves[1].End)
	customBindings = map[string]Combo{"copy-plain": {ui.Cmd | ui.Alt, ui.KeyC}}
	changeOptions(e, func(o *Options) { o.Bindings = customBindings })
	tt.SetClipboard("before-rebind")
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != "before-rebind" {
		t.Fatalf("old shortcut still triggered copy-plain after rebind: %q", got)
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyC)
	if got, want := tt.Clipboard(), "第一项\n第二项"; got != want {
		t.Fatalf("rebound shortcut plain copy = %q; want %q", got, want)
	}
}

func TestCopyPlainTextDefaultOptionUsesOnlyText(t *testing.T) {
	e := New("- **alpha**\n- beta")
	copyPlainDefault := true
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: 680, Theme: c.Theme(), CopyPlainText: copyPlainDefault})
	}, 720, 480)
	focus(e, tt)

	leaves := e.Doc.Leaves()
	e.SetSelection(leaves[0].Start, leaves[1].End)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyC)
	if got, want := tt.Clipboard(), "alpha\nbeta"; got != want {
		t.Fatalf("Cmd+C with CopyPlainText=true gave transfer.Text = %q; want %q", got, want)
	}
	data := tt.ClipboardData()
	if md, err := data.Read(transfer.Markdown); err == nil && len(md) > 0 {
		t.Fatalf("expected transfer.Markdown omitted when CopyPlainText=true, got %q", string(md))
	}
	if htmlBytes, err := data.Read(transfer.HTML); err == nil && len(htmlBytes) > 0 {
		t.Fatalf("expected transfer.HTML omitted when CopyPlainText=true, got %q", string(htmlBytes))
	}

	// Explicit Cmd+Shift+C writes ONLY plain text so even pasting into ArcMD yields plain paragraphs, not bullets.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	dst2, dst2TT := newTester("")
	focus(dst2, dst2TT)
	dst2TT.SetClipboardData(tt.ClipboardData())
	dst2TT.Key(ui.Cmd, ui.KeyV)
	for _, b := range dst2.Doc.Blocks {
		if b.Kind != "paragraph" {
			t.Fatalf("pasting explicit copy-plain created non-paragraph block %q", b.Kind)
		}
	}

	// Multi-block Cmd+C also honors CopyPlainText=true.
	e.SelectBlocks(e.Doc.Blocks[0].ID, e.Doc.Blocks[1].ID)
	tt.SetClipboard("stale")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	if got, want := tt.Clipboard(), "alpha\nbeta"; got != want {
		t.Fatalf("multi-block Cmd+C with CopyPlainText=true = %q; want %q", got, want)
	}
}
