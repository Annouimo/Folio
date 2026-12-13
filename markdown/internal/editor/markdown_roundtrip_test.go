package editor

import (
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"
)

func TestLegacyChapterMarkerRoundTrip(t *testing.T) {
	const marker = "<!-- arcmd:chapter {\"id\":\"same\",\"level\":9,\"title\":\"Deep\"} -->"
	const invalid = "<!-- arcmd:chapter {broken} -->"
	const source = marker + "\n\n" + invalid + "\n\n~~~md\n" + marker + "\n~~~\n"
	doc := ImportMarkdown(source)
	if got := doc.Blocks[0]; got.Kind != "heading" || got.Level != 6 || got.Text() != "Deep" {
		t.Fatalf("deep marker: %+v", got)
	}
	want := strings.Replace(source, marker, "###### Deep", 1)
	if got := ExportMarkdown(doc); got != want {
		t.Fatalf("expected only the valid standalone marker to change: %q", got)
	}
	if text, _ := ExtractMarkdownText(source); !strings.HasPrefix(text, "Deep\n") || !strings.Contains(text, marker) {
		t.Fatalf("search text lost the title or the fenced example: %q", text)
	}
}

func TestMarkdownTrailingProseWhitespace(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"line ", "line "},
		{"first  \r\nsecond  \r\n", "first\u2028second  "},
		{"# Heading  \n", "Heading  "},
		{"# Heading ###  \n", "Heading"},
		{"Heading  \n=======  \n", "Heading  "},
		{"- first \t\n- second\n", "first \t\nsecond"},
		{"> **bold**  \n", "bold  "},
	} {
		doc := ImportMarkdown(tc.source)
		if got := doc.PlainText(); got != tc.want {
			t.Errorf("import %q: got %q, want %q", tc.source, got, tc.want)
		}
		if got := ImportMarkdown(ExportMarkdown(doc)).PlainText(); got != tc.want {
			t.Errorf("reopen %q: got %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestPartialEditPreservesUneditedAuthorMarkdown(t *testing.T) {
	original := "---\ntitle: Keep Me\n---\n\nSetext Heading\n==============\n\nFirst paragraph to edit.\n\n* asterisk item one\n* asterisk item two\n\nParagraph with _underscore italic_ kept.\n"
	doc := ImportMarkdown(original)
	if got := ExportMarkdown(doc); got != original {
		t.Fatalf("unedited export changed bytes:\n got: %q\nwant: %q", got, original)
	}
	e := document.NewEngine(doc)
	// Edit only the first paragraph ("First paragraph to edit.").
	leaf := e.Doc.Leaves()[1]
	e.Replace(leaf.Start, leaf.End, "Updated first paragraph.")
	exported := ExportMarkdown(e.Doc)
	for _, want := range []string{
		"title: Keep Me",
		"Setext Heading\n==============",
		"Updated first paragraph.",
		"* asterisk item one\n* asterisk item two",
		"Paragraph with _underscore italic_ kept.",
	} {
		if !strings.Contains(exported, want) {
			t.Fatalf("partial edit lost author formatting %q in:\n%s", want, exported)
		}
	}
}

func TestWikilinksTagsAndBracketsRoundTripCleanly(t *testing.T) {
	doc := document.New()
	text := "See [[Ideas]], [[Ideas|my notes]], [[Journal/2026_11_14#Plan|note_1]], [[Ideas]](ref), #work/2026, and [TODO] array[0]."
	doc.Blocks = []*document.Block{document.NewBlock("paragraph", text)}

	md := ExportMarkdown(doc)
	for _, plain := range []string{
		"[[Ideas]]",
		"[[Ideas|my notes]]",
		"[[Journal/2026_11_14#Plan|note_1]]",
		"#work/2026",
	} {
		if !strings.Contains(md, plain) {
			t.Fatalf("expected unescaped %q in exported Markdown:\n%s", plain, md)
		}
	}

	round := ImportMarkdown(md)
	if got := round.Blocks[0].Text(); got != text {
		t.Fatalf("round-trip text mismatch:\n got: %q\nwant: %q\n  md: %q", got, text, md)
	}
}

func TestBlockSemanticHashMatchesSemanticsAndLargeExport(t *testing.T) {
	pairs := [][2]*document.Block{
		{
			{Kind: "paragraph", Runs: []document.Run{{Text: "hello world", Style: document.Style{NoMath: true}}}},
			{Kind: "paragraph", Runs: []document.Run{{Text: "hello "}, {Text: "world"}}},
		},
		{
			{Kind: "paragraph", Runs: []document.Run{{Text: "price $5 + $6", Style: document.Style{NoMath: true}}}},
			{Kind: "paragraph", Runs: []document.Run{{Text: "price "}, {Text: "$", Style: document.Style{NoMath: true}}, {Text: "5 + "}, {Text: "$", Style: document.Style{NoMath: true}}, {Text: "6"}}},
		},
		{
			{Kind: "paragraph", Align: "left", Folded: true, Runs: []document.Run{{Text: "aligned"}}},
			{Kind: "paragraph", Align: "", Folded: false, Runs: []document.Run{{Text: "aligned"}}},
		},
		{
			func() *document.Block {
				b := document.NewBlock("toggle", "toggle title")
				b.Folded = true
				return b
			}(),
			func() *document.Block {
				b := document.NewBlock("toggle", "toggle title")
				b.Folded = true
				return b
			}(),
		},
		{document.Table(2, 2), document.Table(2, 2)},
	}
	for idx, pair := range pairs {
		if !sameBlockSemantics(pair[0], pair[1]) {
			t.Fatalf("pair %d expected sameBlockSemantics == true", idx)
		}
		if blockSemanticHash(pair[0]) != blockSemanticHash(pair[1]) {
			t.Fatalf("pair %d semantic hash mismatch: %x vs %x", idx, blockSemanticHash(pair[0]), blockSemanticHash(pair[1]))
		}
	}

	var b strings.Builder
	b.Grow(280_000)
	for i := 0; i < 2000; i++ {
		b.WriteString("* duplicate author bullet with _underscore_\n\n")
		b.WriteString("Unedited author paragraph _kept verbatim_ across **many** sections.\n\n")
	}
	src := b.String()
	doc := ImportMarkdown(src)
	if len(doc.Blocks) < 4000 {
		t.Fatalf("expected >= 4000 blocks, got %d", len(doc.Blocks))
	}
	doc.Blocks[1].Runs = []document.Run{{Text: "Edited first paragraph cleanly."}}
	mid := len(doc.Blocks) / 2
	doc.Blocks[mid].Runs = []document.Run{{Text: "Edited middle block cleanly."}}

	out := ExportMarkdown(doc)
	if !strings.Contains(out, "Edited first paragraph cleanly.") || !strings.Contains(out, "Edited middle block cleanly.") {
		t.Fatal("ExportMarkdown dropped edited blocks")
	}
	if !strings.Contains(out, "* duplicate author bullet with _underscore_") || !strings.Contains(out, "Unedited author paragraph _kept verbatim_ across **many** sections.") {
		t.Fatal("ExportMarkdown failed to preserve unedited author-formatted chunks")
	}
}
