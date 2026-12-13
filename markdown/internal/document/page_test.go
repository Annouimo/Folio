package document

import (
	"slices"

	"testing"
)

func headings(d *Document) []string {
	var out []string
	for _, b := range d.Blocks {
		out = append(out, b.Text())
	}
	return out
}

func sectionDoc() *Document {
	d := New()
	d.Blocks = nil
	add := func(kind string, level int, text string) {
		b := NewBlock(kind, text)
		b.Level = level
		d.Blocks = append(d.Blocks, b)
	}
	add("heading", 1, "Title")
	add("heading", 2, "A")
	add("paragraph", 0, "a1")
	add("heading", 3, "A.1")
	add("paragraph", 0, "a2")
	add("heading", 2, "B")
	add("paragraph", 0, "b1")
	add("heading", 2, "C")
	return d
}

// A section moves with what it heads, as one step of the history, and
// never into itself or before the page title.
func TestMoveSection(t *testing.T) {
	d := sectionDoc()
	e := NewEngine(d)
	if end := e.Doc.Section(1); end != 5 {
		t.Fatalf("section of A ends at %d", end)
	}
	b, a := e.Doc.Blocks[5].ID, e.Doc.Blocks[1].ID
	e.MoveSection(b, a)
	want := []string{"Title", "B", "b1", "A", "a1", "A.1", "a2", "C"}
	if got := headings(e.Doc); !slices.Equal(got, want) {
		t.Fatalf("moved B up: %q", got)
	}
	e.MoveSection(a, "")
	want = []string{"Title", "B", "b1", "C", "A", "a1", "A.1", "a2"}
	if got := headings(e.Doc); !slices.Equal(got, want) {
		t.Fatalf("moved A to the end: %q", got)
	}
	e.Undo()
	e.Undo()
	if got := headings(e.Doc); !slices.Equal(got, headings(d)) {
		t.Fatalf("undo: %q", got)
	}
	v := e.Version()
	e.MoveSection(a, e.Doc.Blocks[3].ID)                  // into itself
	e.MoveSection(a, e.Doc.Blocks[0].ID)                  // before the title
	e.MoveSection(e.Doc.Blocks[0].ID, e.Doc.Blocks[5].ID) // the title
	if e.Version() != v {
		t.Error("an impossible move changed the document")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMoveSectionAllowsFirstH2WithoutPageTitle(t *testing.T) {
	d := New()
	d.Blocks = nil
	add := func(kind string, level int, text string) {
		b := NewBlock(kind, text)
		b.Level = level
		d.Blocks = append(d.Blocks, b)
	}
	add("heading", 2, "美剧")
	add("paragraph", 0, "绝命毒师")
	add("heading", 2, "电影")
	add("paragraph", 0, "盗梦空间")

	e := NewEngine(d)
	if e.Doc.HasPageTitle() {
		t.Fatal("H2 first block should not be locked as a level-1 page title")
	}
	firstID, secondID := e.Doc.Blocks[0].ID, e.Doc.Blocks[2].ID

	// Moving second H2 section before index 0 succeeds when Blocks[0] is H2.
	e.MoveSection(secondID, firstID)
	want := []string{"电影", "盗梦空间", "美剧", "绝命毒师"}
	if got := headings(e.Doc); !slices.Equal(got, want) {
		t.Fatalf("after moving before H2 index 0: got %q, want %q", got, want)
	}
	e.Undo()
	if got := headings(e.Doc); !slices.Equal(got, headings(d)) {
		t.Fatalf("after undo: got %q, want %q", got, headings(d))
	}

	// Moving index-0 H2 section to the end also succeeds.
	e.MoveSection(firstID, "")
	if got := headings(e.Doc); !slices.Equal(got, want) {
		t.Fatalf("after moving index-0 H2 to end: got %q, want %q", got, want)
	}
}

func TestReplaceDocumentPreservesImportSource(t *testing.T) {
	orig := New()
	orig.Blocks[0].Runs = []Run{{Text: "item"}}
	orig.ImportSource = "* item\n"
	e := NewEngine(orig)
	v0 := e.Version()

	updated := orig.Clone()
	updated.ImportSource = "- item\n"
	e.ReplaceDocument(updated)
	if e.Version() == v0 {
		t.Fatal("ReplaceDocument did not record an edit when only ImportSource changed")
	}
	if e.Doc.ImportSource != "- item\n" {
		t.Fatalf("ImportSource = %q, want %q", e.Doc.ImportSource, "- item\n")
	}
	e.Undo()
	if e.Doc.ImportSource != "* item\n" {
		t.Fatalf("after Undo ImportSource = %q, want %q", e.Doc.ImportSource, "* item\n")
	}
	e.Redo()
	if e.Doc.ImportSource != "- item\n" {
		t.Fatalf("after Redo ImportSource = %q, want %q", e.Doc.ImportSource, "- item\n")
	}
}
