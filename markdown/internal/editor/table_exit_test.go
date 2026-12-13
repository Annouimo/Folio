package editor

import (
	"testing"
	"time"

	"github.com/Annouimo/Folio/markdown/internal/document"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func newBlockTester(blocks ...*document.Block) (*Editor, *ui.Tester) {
	e := New("")
	e.Engine.Edit(func() {
		e.Doc.Blocks = blocks
	})
	e.sync()
	tt := ui.NewTester(func() {
		c := ui.Current()

		w := c.Size().Get().Width
		View(e, Options{Width: w, Theme: c.Theme()})
	}, 900, 650)
	tt.Frame()
	return e, tt
}

func mustLeaf(t *testing.T, e *Editor, id string) document.Leaf {
	t.Helper()
	leaf, ok := e.Engine.LeafByID(id)
	if !ok {
		t.Fatalf("missing leaf %q", id)
	}
	return leaf
}

func TestTableDoubleEnterExitsFromAnyColumn(t *testing.T) {
	t.Run("middle-column", func(t *testing.T) {
		e, tt := newTester("| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |")
		focus(e, tt)
		leaf, _ := e.Engine.LeafByID(e.Doc.Blocks[0].Children[1].Children[1].ID)
		e.SetSelection(leaf.End, leaf.End)
		tt.Frame()

		tt.Key(0, ui.KeyEnter)
		if len(e.Doc.Blocks) != 1 || len(e.Doc.Blocks[0].Children) != 3 {
			t.Fatalf("first Enter should append blank row, got blocks=%d rows=%d", len(e.Doc.Blocks), len(e.Doc.Blocks[0].Children))
		}
		tt.Key(0, ui.KeyEnter)
		if len(e.Doc.Blocks) != 2 || len(e.Doc.Blocks[0].Children) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
			t.Fatalf("second Enter from middle column did not trim blank row and exit: blocks=%d rows=%d", len(e.Doc.Blocks), len(e.Doc.Blocks[0].Children))
		}
		if got := e.Engine.LeafAt(e.Caret).Block.ID; got != e.Doc.Blocks[1].ID {
			t.Fatalf("caret not focused on paragraph after exit: got %q want %q", got, e.Doc.Blocks[1].ID)
		}
	})

	t.Run("last-column-with-empty-first-column", func(t *testing.T) {
		e, tt := newTester("| A | B |\n| --- | --- |\n|  | val |")
		focus(e, tt)
		leaf, _ := e.Engine.LeafByID(e.Doc.Blocks[0].Children[1].Children[1].ID)
		e.SetSelection(leaf.End, leaf.End)
		tt.Frame()

		tt.Key(0, ui.KeyEnter)
		tt.Key(0, ui.KeyEnter)
		if len(e.Doc.Blocks) != 2 || len(e.Doc.Blocks[0].Children) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
			t.Fatalf("double Enter with blank col 0 did not exit table: blocks=%d rows=%d", len(e.Doc.Blocks), len(e.Doc.Blocks[0].Children))
		}
	})

	t.Run("inline-image-row-not-treated-as-empty", func(t *testing.T) {
		tbl := document.Table(3, 2)
		tbl.Children[0].Children[0].Runs = []document.Run{{Text: "H1"}}
		tbl.Children[1].Children[0].Runs = []document.Run{{Text: "R1"}}
		tbl.Children[2].Children[1].Runs = []document.Run{{Image: document.InlineImage{URL: "assets/pic.png", Alt: "pic"}}}

		e, tt := newBlockTester(tbl)
		focus(e, tt)
		leaf := mustLeaf(t, e, tbl.Children[2].Children[0].ID)
		e.SetSelection(leaf.End, leaf.End)
		tt.Frame()

		tt.Key(0, ui.KeyEnter)
		if len(e.Doc.Blocks) != 1 || len(e.Doc.Blocks[0].Children) != 4 {
			t.Fatalf("Enter on row containing inline image should append row instead of deleting image row: blocks=%d rows=%d", len(e.Doc.Blocks), len(e.Doc.Blocks[0].Children))
		}
	})

	t.Run("incoming-rowspan-not-trimmed-on-exit", func(t *testing.T) {
		tbl := document.Table(3, 2)
		tbl.Children[0].Children[0].Runs = []document.Run{{Text: "H1"}}
		tbl.Children[0].Children[1].Runs = []document.Run{{Text: "H2"}}
		tbl.Children[1].Children[0].Runs = []document.Run{{Text: "Merged"}}
		tbl.Children[1].Children[0].RowSpan = 2
		tbl.Children[1].Children[1].Runs = []document.Run{{Text: "R1"}}
		// Row 2 col 1 is blank, col 0 is covered by row 1's RowSpan=2.

		e, tt := newBlockTester(tbl)
		focus(e, tt)
		leaf := mustLeaf(t, e, tbl.Children[2].Children[1].ID)
		e.SetSelection(leaf.End, leaf.End)
		tt.Frame()

		tt.Key(0, ui.KeyEnter)
		if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
			t.Fatalf("Enter on blank trailing merged row did not exit: %+v", e.Doc.Blocks)
		}
		if got := len(e.Doc.Blocks[0].Children); got != 3 {
			t.Fatalf("incoming merged row was trimmed: got %d rows, want 3", got)
		}
		if span := e.Doc.Blocks[0].Children[1].Children[0].RowSpan; span != 2 {
			t.Fatalf("merged cell RowSpan changed to %d, want 2", span)
		}
	})
}

func TestClickingBelowTrailingTableAddsParagraph(t *testing.T) {
	e := New("# Title\n\n| A | B |\n| --- | --- |\n| 1 | 2 |")
	tt := ui.NewTester(func() {
		c := ui.Current()

		w := c.Size().Get().Width
		View(e, Options{
			Width: w,
			Theme: c.Theme(),
			Footer: func() {
				ui.Box().Style(s.Height(60)).Children(func() {
					ui.Text("反向链接")
				})
			},
		})
	}, 900, 700)
	tt.Frame()
	tt.Frame() // let footerH settle
	focus(e, tt)

	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("missing editor surface")
	}
	d, ok := e.tableDecoration(e.Doc.Blocks[1].ID)
	if !ok {
		t.Fatal("missing table decoration")
	}
	tableBottom := d.rect.Y + d.rect.H
	cx := bounds.X + d.rect.X + d.rect.W/2

	// 1. Clicking inside the old dead strip directly under the table border (bottom + 4) hovers pill and inserts paragraph.
	nearY := bounds.Y + tableBottom + 4
	tt.MoveTo(ui.Point{X: cx, Y: nearY})
	tt.Frame()
	if _, hovered := e.hoveredEndParagraph(); !hovered || tt.Cursor() != s.CursorPointer {
		t.Fatalf("hovering directly below table did not activate end-paragraph affordance: hovered=%v cursor=%v", hovered, tt.Cursor())
	}
	tt.ClickAt(ui.Point{X: cx, Y: nearY})
	if len(e.Doc.Blocks) != 3 || e.Doc.Blocks[2].Kind != "paragraph" {
		t.Fatalf("click directly below table border did not append paragraph: %+v", e.Doc.Blocks)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(e.Doc.Blocks) != 2 {
		t.Fatalf("undo did not remove paragraph appended below table: %d blocks", len(e.Doc.Blocks))
	}

	// 2. Clicking inside the footer band must not insert a paragraph.
	if e.footerH <= 0 {
		t.Fatalf("expected positive footerH, got %v", e.footerH)
	}
	footerMidY := bounds.Y + e.footerTop() + e.footerH/2
	tt.ClickAt(ui.Point{X: cx, Y: footerMidY})
	if len(e.Doc.Blocks) != 2 {
		t.Fatalf("click inside footer band unexpectedly appended paragraph: %d blocks", len(e.Doc.Blocks))
	}

	// 3. Clicking blank canvas below the footer appends and focuses a new paragraph.
	belowFooterY := bounds.Y + e.footerTop() + e.footerH + 40
	tt.ClickAt(ui.Point{X: cx, Y: belowFooterY})
	if len(e.Doc.Blocks) != 3 || e.Doc.Blocks[2].Kind != "paragraph" {
		t.Fatalf("click below footer did not append paragraph: %+v", e.Doc.Blocks)
	}
	tt.Type("typed")
	if e.Doc.Blocks[2].Text() != "typed" {
		t.Fatalf("paragraph text = %q, want %q", e.Doc.Blocks[2].Text(), "typed")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyZ)

	// 4. ReadOnly never inserts on click below table.
	e.SetReadOnly(true)
	tt.Frame()
	tt.ClickAt(ui.Point{X: cx, Y: nearY})
	tt.ClickAt(ui.Point{X: cx, Y: belowFooterY})
	if len(e.Doc.Blocks) != 2 {
		t.Fatalf("ReadOnly click below table unexpectedly appended paragraph: %d blocks", len(e.Doc.Blocks))
	}
}

func TestCmdEnterInsideTableSyncsCaretToNewParagraph(t *testing.T) {
	e, tt := newTester("| A | B |\n| --- | --- |\n| 1 | 2 |")
	focus(e, tt)
	leaf, _ := e.Engine.LeafByID(e.Doc.Blocks[0].Children[0].Children[1].ID)
	e.SetSelection(leaf.End, leaf.End)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyEnter)
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
		t.Fatalf("Cmd+Enter did not insert paragraph after table: %+v", e.Doc.Blocks)
	}
	if got := e.Engine.LeafAt(e.Caret).Block.ID; got != e.Doc.Blocks[1].ID {
		t.Fatalf("e.Caret not synced to new paragraph: got %q want %q", got, e.Doc.Blocks[1].ID)
	}
	tt.Type("outside")
	if e.Doc.Blocks[1].Text() != "outside" {
		t.Fatalf("typed text = %q, want %q", e.Doc.Blocks[1].Text(), "outside")
	}

	e.SetReadOnly(true)
	e.refused = false
	e.refusedAt = time.Time{}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	if (!e.refused && e.refusedAt.IsZero()) || len(e.Doc.Blocks) != 2 {
		t.Fatalf("ReadOnly Cmd+Enter should refuse without inserting: refused=%v refusedAt=%v blocks=%d", e.refused, e.refusedAt, len(e.Doc.Blocks))
	}
}
