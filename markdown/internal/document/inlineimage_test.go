package document

import (
	"testing"
)

func TestInlineImageEditingRelocationAndUndo(t *testing.T) {
	p := NewBlock("paragraph", "")
	p.Runs = []Run{
		{Text: "Hi "},
		InlineImageRun(InlineImage{URL: "assets/a.png", Alt: "A"}, Style{Link: "https://example.com"}),
		{Text: " end"},
	}
	d := &Document{Format: "folio", Version: CurrentVersion, Blocks: []*Block{p}}
	e := NewEngine(d)

	// Typing immediately after a linked inline image must not inherit Image or Link.
	e.SetSelection(4, 4)
	e.Replace(4, 4, "!")
	if got := e.Doc.Blocks[0].Runs; len(got) != 3 || !got[1].IsImage() || got[2].IsImage() || got[2].Style.Link != "" || got[2].Text != "! end" {
		t.Fatalf("typing after linked inline image leaked style/image: %+v", got)
	}

	// Updating Alt via SetInlineImageAlt keeps URL/Width/Link intact and is undoable.
	if !e.SetInlineImageAlt(3, "NewAlt") {
		t.Fatal("SetInlineImageAlt returned false")
	}
	if e.Doc.Blocks[0].Runs[1].Image.Alt != "NewAlt" || e.Doc.Blocks[0].Runs[1].Style.Link != "https://example.com" {
		t.Fatalf("SetInlineImageAlt corrupted run: %+v", e.Doc.Blocks[0].Runs[1])
	}

	// Deleting the single placeholder removes the inline image atomically; Undo restores it.
	e.Replace(3, 4, "")
	if len(e.Doc.Blocks[0].Runs) != 1 || e.Doc.Blocks[0].Text() != "Hi ! end" {
		t.Fatalf("deleting inline image failed: %+v", e.Doc.Blocks[0].Runs)
	}
	// ImageURLs still finds assets/a.png in undo history.
	if urls := e.ImageURLs(); len(urls) != 1 || urls[0] != "assets/a.png" {
		t.Fatalf("ImageURLs missed inline image in undo history: %v", urls)
	}
	// RelocateImages rewrites inline images in both live doc and undo stack.
	e.RelocateImages(map[string]string{"assets/a.png": "../assets/a.png"})
	e.Undo()
	if got := e.Doc.Blocks[0].Runs[1]; !got.IsImage() || got.Image.URL != "../assets/a.png" || got.Image.Alt != "NewAlt" {
		t.Fatalf("undo after RelocateImages did not preserve relocated inline image: %+v", got)
	}

	// Pressing Enter after the inline image preserves it on the first paragraph.
	e.SetSelection(4, 4)
	e.Enter(false)
	if len(e.Doc.Blocks) != 2 || !e.Doc.Blocks[0].Runs[1].IsImage() || e.Doc.Blocks[1].Text() != "! end" {
		t.Fatalf("Enter split dropped inline image: %+v", e.Doc.Blocks)
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatalf("doc invalid after Enter: %v", err)
	}

	// Switching kind to code strips inline images into alt text cleanly so Validate succeeds.
	e.SetSelection(0, 0)
	e.SetKind("code", 0)
	if err := e.Doc.Validate(); err != nil {
		t.Fatalf("doc invalid after SetKind(code): %v", err)
	}
	if e.Doc.Blocks[0].Text() != "Hi NewAlt" {
		t.Fatalf("SetKind(code) alt fallback unexpected: %q", e.Doc.Blocks[0].Text())
	}
}
