package document

import "testing"

// Compare cached coordinates with the serialized text, not another index.
func assertLeafOffsets(t *testing.T, e *Engine) {
	t.Helper()
	text := e.Doc.PlainText()
	start := 0
	for _, leaf := range e.Doc.Leaves() {
		end := start + len(leaf.Block.Text())
		for _, at := range []int{leaf.Start, leaf.End} {
			got := e.LeafAt(at)
			if got.Block.ID != leaf.Block.ID || got.ByteStart != start || got.ByteEnd != end || got.Start != Len(text[:start]) || got.End != Len(text[:end]) {
				t.Fatalf("stale UTF-16/byte index at %d: %#v", at, got)
			}
		}
		for _, at := range []int{start, end} {
			got := e.LeafAtByte(at)
			if got.Block.ID != leaf.Block.ID || got.ByteStart != start || got.ByteEnd != end {
				t.Fatalf("stale byte lookup at %d: %#v", at, got)
			}
		}
		start = end + 1
	}
}

func TestLeafOffsetsDuringTransactions(t *testing.T) {
	e := textEngine("中文😀")
	assertLeafOffsets(t, e)
	e.Edit(func() {
		e.Replace(0, 0, "👨‍👩‍👧‍👦")
		assertLeafOffsets(t, e)
		e.Insert(Table(2, 2))
		assertLeafOffsets(t, e)
		e.Replace(e.Caret, e.Caret, "e\u0301")
		assertLeafOffsets(t, e)
	})
	assertLeafOffsets(t, e)
	e.Undo()
	assertLeafOffsets(t, e)
	e.Redo()
	assertLeafOffsets(t, e)
}
