package editor

import (
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"
	"github.com/egoist/mygo/ui"
)

func TestClearFormattingShortcutCaretMultiBlockAndRebind(t *testing.T) {
	e := FromDocument(ImportHTML(`<h2><span style="color:red"><b>Title</b></span></h2><p><a href="https://example.com">link</a></p>`))
	var customBindings map[string]Combo
	tt := ui.NewTester(func() {
		c := ui.Current()

		w := c.Size().Get().Width
		View(e, Options{Width: w, Theme: c.Theme(), Bindings: customBindings})
	}, 800, 500)
	e.Focus()
	tt.Frame()

	// Collapsed caret inside bold red heading resets typing style on ⇧⌘\.
	e.SetSelection(ui.UTF16Len("Title"), ui.UTF16Len("Title"))
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	tt.Type(" plain")
	tt.Frame()
	runs := e.Doc.Blocks[0].Runs
	if len(runs) < 2 || runs[len(runs)-1].Text != " plain" || runs[len(runs)-1].Style != (document.Style{}) {
		t.Fatalf("typing after collapsed caret clear carried style: %+v", runs)
	}

	// Multi-block selection + ⇧⌘\ clears inline styles across both blocks while keeping heading level.
	e.SelectBlocks(e.Doc.Blocks[0].ID, e.Doc.Blocks[1].ID)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	tt.Frame()
	if e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Level != 2 {
		t.Fatalf("multi-block clear broke heading: %s L%d", e.Doc.Blocks[0].Kind, e.Doc.Blocks[0].Level)
	}
	for i, b := range e.Doc.Blocks {
		for _, r := range b.Runs {
			if r.Style != (document.Style{}) {
				t.Fatalf("block %d still styled: %+v", i, b.Runs)
			}
		}
	}
	if len(e.BlockSelection()) != 2 {
		t.Fatalf("expected multi-block selection to stay active, got %v", e.BlockSelection())
	}

	// Rebinding clear-format changes which shortcut activates it.
	e.clearBlocks()
	e.SetSelection(0, ui.UTF16Len("Title"))
	e.Wrap("**")
	customBindings = map[string]Combo{"clear-format": {ui.Cmd | ui.Alt, ui.KeyBackslash}}
	changeOptions(e, func(o *Options) { o.Bindings = customBindings })
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	if !e.Doc.Blocks[0].Runs[0].Style.Bold {
		t.Fatal("old shortcut should not trigger after rebind")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyBackslash)
	if e.Doc.Blocks[0].Runs[0].Style.Bold {
		t.Fatal("rebound shortcut did not clear formatting")
	}
}
