package editor

import (
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"

	"github.com/egoist/mygo/ui"
)

func TestTabSeparatedPasteMakesTable(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	tt.SetClipboard("名称\t数量\n苹果\t3\n香蕉\t12\n")
	tt.Key(ui.Cmd, ui.KeyV)
	var table *document.Block
	for _, b := range e.Doc.Blocks {
		if b.Kind == "table" {
			table = b
		}
	}
	if table == nil || len(table.Children) != 3 || table.Children[2].Children[1].Text() != "12" {
		t.Fatal("tab-separated rows paste as a table", blockTexts(e))
	}
	// Prose with commas stays prose, unless asked.
	e2, tt2 := newTester("")
	focus(e2, tt2)
	tt2.SetClipboard("Hello, world\nGood, night")
	tt2.Key(ui.Cmd, ui.KeyV)
	if e2.Doc.Blocks[0].Kind == "table" {
		t.Fatal("commas alone are not a table")
	}
	tt2.SetClipboard("a,b\n1,2")
	if !e2.PasteAsTable() {
		t.Fatal("paste as table")
	}
	found := false
	for _, b := range e2.Doc.Blocks {
		found = found || b.Kind == "table"
	}
	if !found {
		t.Fatal("no table from CSV")
	}
}

func TestColumnToolbarSorts(t *testing.T) {
	e, tt := newTester("| 名称 | 数量 |\n|---|---|\n| b | 2 |\n| a | 10 |\n| c | 1 |")
	focus(e, tt)
	id := e.Doc.Blocks[0].ID
	e.SelectTableLine(id, false, 1)
	tt.Frame()
	if err := tt.Click("按此列降序排序"); err != nil {
		t.Fatal(err)
	}
	rows := e.Doc.Blocks[0].Children
	if rows[1].Children[1].Text() != "10" || rows[3].Children[1].Text() != "1" || rows[0].Children[0].Text() != "名称" {
		t.Fatal("sorted by the column, header kept")
	}
}
