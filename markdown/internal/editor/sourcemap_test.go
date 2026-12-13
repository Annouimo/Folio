package editor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Annouimo/Folio/markdown/internal/document"
)

func lineColAtRuneOffset(s string, runeOff int) (line, col int) {
	line, col = 1, 1
	i := 0
	for _, r := range s {
		if i >= runeOff {
			break
		}
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
		i++
	}
	return line, col
}

func lineNumberContaining(t *testing.T, md, needle string) int {
	t.Helper()
	idx := strings.Index(md, needle)
	if idx < 0 {
		t.Fatalf("needle %q not found in markdown", needle)
	}
	return 1 + strings.Count(md[:idx], "\n")
}

func TestSourceClickMapsToVisibleProseOffset(t *testing.T) {
	for _, md := range []string{
		"## 前🌿缀 **加粗** [链接](https://example.org/a/long/destination) target here",
		"> [!NOTE]\n> 中文🌿 first line\n> 前缀 target here",
	} {
		doc := ImportMarkdown(md)
		block := doc.Blocks[0]
		plain := block.Text()
		target := strings.Index(plain, "target")
		if target < 0 {
			t.Fatal("missing target text in rendered block")
		}
		sourceOff := utf8.RuneCountInString(md[:strings.Index(md, "target")])
		m := BuildMarkdownSourceMap(md)
		anchor, _, _ := m.AnchorAtRuneOffset(doc, sourceOff)
		if !anchor.FromCaret || anchor.LeafID != block.ID || anchor.UTF16Off != document.Len(plain[:target]) {
			t.Errorf("%s: source click mapped to %+v, want UTF-16 offset %d", block.Kind, anchor, document.Len(plain[:target]))
		}
	}
}

func TestMarkdownSourceOffsetNonCanonicalAndBrokenMarkdown(t *testing.T) {
	md := strings.Join([]string{
		"---",                  // L1
		"title: Non-canonical", // L2
		"---",                  // L3
		"",                     // L4
		"# First Heading ##",   // L5
		"",                     // L6
		"* star bullet",        // L7
		"+ plus bullet",        // L8
		"  * nested bullet",    // L9
		"",                     // L10
		"1. numbered one",      // L11
		"1. numbered two",      // L12
		"",                     // L13
		"- [X] upper task",     // L14
		"",                     // L15
		"***",                  // L16
		"",                     // L17
		"|Name|Val|",           // L18
		"|---|---|",            // L19
		"|Alpha|100|",          // L20
		"|Beta|200|",           // L21
		"",                     // L22
		"Paragraph with _italic_ and __bold__ and [ArcMD](https://arcmd.app) tail.", // L23
		"",                       // L24
		">no-space quote line 1", // L25
		">no-space quote line 2", // L26
		"",                       // L27
		"> [!WARNING]",           // L28
		"> Callout first line",   // L29
		"> Callout second line",  // L30
		"",                       // L31
		"~~~go",                  // L32
		"func demo() {",          // L33
		"    return 42",          // L34
		"}",                      // L35
		"~~~",                    // L36
		"",                       // L37
		"<details open><summary>Toggle Title</summary>", // L38
		"",                        // L39
		"Toggle child one",        // L40
		"",                        // L41
		"Toggle child target",     // L42
		"",                        // L43
		"</details>",              // L44
		"",                        // L45
		"```python",               // L46 (intentionally unclosed fence!)
		"x = 1",                   // L47
		"y = 2 # unclosed target", // L48
	}, "\n") + "\n"

	doc := ImportMarkdown(md)
	sm := BuildMarkdownSourceMap(md)

	findBlock := func(sub string) *document.Block {
		t.Helper()
		for _, b := range doc.Blocks {
			if strings.Contains(b.Text(), sub) {
				return b
			}
		}
		t.Fatalf("block containing %q not found", sub)
		return nil
	}

	// Block 0 after YAML frontmatter must land on L5, not L1.
	h0 := doc.Blocks[0]
	got := sm.SourceOffset(doc, SourceAnchor{BlockID: h0.ID, LeafID: h0.ID, UTF16Off: 0, FromCaret: true})
	if line, _ := lineColAtRuneOffset(md, got); line != 5 {
		t.Fatalf("first heading after frontmatter landed on line %d (off=%d), want 5", line, got)
	}

	// Non-canonical list items, tasks, rule, quote, toggle child.
	cases := []struct {
		needle   string
		wantLine int
	}{
		{"star bullet", 7},
		{"plus bullet", 8},
		{"nested bullet", 9},
		{"numbered two", 12},
		{"upper task", 14},
		{"Toggle Title", 38},
		{"Toggle child one", 40},
		{"Toggle child target", 42},
	}
	for _, tc := range cases {
		blk := findBlock(tc.needle)
		off := sm.SourceOffset(doc, SourceAnchor{BlockID: blk.ID, LeafID: blk.ID, FromCaret: true})
		line, _ := lineColAtRuneOffset(md, off)
		if line != tc.wantLine {
			t.Errorf("%q -> line %d (off=%d), want %d", tc.needle, line, off, tc.wantLine)
		}
		// Reverse mapping must return the exact same block.
		backID, beforeFirst := sm.BlockAtRuneOffset(doc, off)
		if beforeFirst || backID != blk.ID {
			t.Errorf("BlockAtRuneOffset(%q off=%d) = (%q, %v), want (%q, false)", tc.needle, off, backID, beforeFirst, blk.ID)
		}
	}

	// Horizontal rule (***).
	var ruleBlk *document.Block
	for _, b := range doc.Blocks {
		if b.Kind == "rule" {
			ruleBlk = b
			break
		}
	}
	if ruleBlk == nil {
		t.Fatal("missing rule block")
	}
	if line, _ := lineColAtRuneOffset(md, sm.SourceOffset(doc, SourceAnchor{BlockID: ruleBlk.ID})); line != 16 {
		t.Fatalf("rule *** -> line %d, want 16", line)
	}

	// Compact pipe table: caret inside row 2, cell 1 ("200") must land on L21 right in "200".
	var tbl *document.Block
	for _, b := range doc.Blocks {
		if b.Kind == "table" {
			tbl = b
			break
		}
	}
	if tbl == nil || len(tbl.Children) < 3 || len(tbl.Children[2].Children) < 2 {
		t.Fatalf("unexpected table structure: %+v", tbl)
	}
	cell200 := tbl.Children[2].Children[1]
	tblOff := sm.SourceOffset(doc, SourceAnchor{BlockID: tbl.ID, LeafID: cell200.ID, UTF16Off: 2, FromCaret: true})
	tblLine, _ := lineColAtRuneOffset(md, tblOff)
	if tblLine != 21 {
		t.Fatalf("table cell 200 -> line %d (off=%d), want 21", tblLine, tblOff)
	}
	if gotPrefix := string([]rune(md)[:tblOff]); !strings.HasSuffix(gotPrefix, "20") {
		t.Fatalf("table cell 200 caret prefix = %q, want suffix %q", gotPrefix[max(0, len(gotPrefix)-12):], "20")
	}

	// Inline markup paragraph: caret before "tail" must skip _italic_, __bold__, and ](https://arcmd.app).
	para := findBlock("ArcMD")
	tailIdx := strings.Index(para.Text(), "tail")
	paraOff := sm.SourceOffset(doc, SourceAnchor{
		BlockID:   para.ID,
		LeafID:    para.ID,
		UTF16Off:  document.Len(para.Text()[:tailIdx]),
		FromCaret: true,
	})
	paraLine, _ := lineColAtRuneOffset(md, paraOff)
	if paraLine != 23 {
		t.Fatalf("inline markup paragraph -> line %d, want 23", paraLine)
	}
	if tailRest := string([]rune(md)[paraOff:]); !strings.HasPrefix(tailRest, "tail.") {
		t.Fatalf("inline markup caret rest = %q, want prefix %q", tailRest[:min(20, len(tailRest))], "tail.")
	}

	// Multi-line quote without space after '>': caret on line 2 lands on L26.
	qBlk := findBlock("no-space quote line 2")
	q2Idx := strings.Index(qBlk.Text(), "no-space quote line 2")
	qOff := sm.SourceOffset(doc, SourceAnchor{
		BlockID:   qBlk.ID,
		LeafID:    qBlk.ID,
		UTF16Off:  document.Len(qBlk.Text()[:q2Idx]),
		FromCaret: true,
	})
	if line, _ := lineColAtRuneOffset(md, qOff); line != 26 {
		t.Fatalf("quote line 2 -> line %d, want 26", line)
	}

	// Callout (> [!WARNING]): caret at line 0 lands on L29, caret on line 2 lands on L30.
	// Tilde code block: caret on "return 42" lands on L34 at exact column.
	codeBlk := findBlock("return 42")
	retIdx := strings.Index(codeBlk.Text(), "return 42")
	codeOff := sm.SourceOffset(doc, SourceAnchor{
		BlockID:   codeBlk.ID,
		LeafID:    codeBlk.ID,
		UTF16Off:  document.Len(codeBlk.Text()[:retIdx]),
		FromCaret: true,
	})
	if line, col := lineColAtRuneOffset(md, codeOff); line != 34 || col != 5 {
		t.Fatalf("tilde code block -> line %d col %d, want line 34 col 5", line, col)
	}

	// Unclosed fenced code block (broken Markdown): caret on line 2 lands on L48!
	brokenCode := findBlock("unclosed target")
	unclosedIdx := strings.Index(brokenCode.Text(), "y = 2")
	unclosedOff := sm.SourceOffset(doc, SourceAnchor{
		BlockID:   brokenCode.ID,
		LeafID:    brokenCode.ID,
		UTF16Off:  document.Len(brokenCode.Text()[:unclosedIdx]),
		FromCaret: true,
	})
	if line, col := lineColAtRuneOffset(md, unclosedOff); line != 48 || col != 1 {
		t.Fatalf("unclosed code fence -> line %d col %d, want line 48 col 1", line, col)
	}
}

func TestAnchorAtRuneOffsetAndTableRowSpans(t *testing.T) {
	md := strings.Join([]string{
		"# Top Heading",
		"",
		"> [!NOTE]",
		"> Callout line 1",
		"> Callout line 2",
		"",
		"| K | V |",
		"| --- | --- |",
		"| R1 | 10 |",
		"| R2 | 20 |",
		"| R3 | 30 |",
		"",
		"```go",
		"func demo() {",
		"    x := 1",
		"    println(x)",
		"}",
		"```",
	}, "\n") + "\n"

	doc := ImportMarkdown(md)
	sm := BuildMarkdownSourceMap(md)

	var headingBlk, calloutBlk, tblBlk, codeBlk *document.Block
	for _, b := range doc.Blocks {
		switch b.Kind {
		case "heading":
			headingBlk = b
		case "quote":
			calloutBlk = b
		case "table":
			tblBlk = b
		case "code":
			codeBlk = b
		}
	}
	if headingBlk == nil || calloutBlk == nil || tblBlk == nil || codeBlk == nil {
		t.Fatalf("missing blocks: h=%v c=%v t=%v code=%v", headingBlk, calloutBlk, tblBlk, codeBlk)
	}

	runeAt := func(needle string) int {
		i := strings.Index(md, needle)
		if i < 0 {
			t.Fatalf("missing %q", needle)
		}
		return utf8.RuneCountInString(md[:i])
	}

	// Heading maps to its own leaf.
	hAnchor, _, _ := sm.AnchorAtRuneOffset(doc, runeAt("# Top Heading"))
	if hAnchor.BlockID != headingBlk.ID || hAnchor.LeafID != headingBlk.ID || !hAnchor.FromCaret {
		t.Fatalf("heading anchor = %+v, want LeafID=%q FromCaret=true", hAnchor, headingBlk.ID)
	}

	// Table rows map to exact row/cell leaves.
	r2Anchor, _, _ := sm.AnchorAtRuneOffset(doc, runeAt("20 |"))
	wantR2Cell := tblBlk.Children[2].Children[1].ID
	if r2Anchor.BlockID != tblBlk.ID || r2Anchor.LeafID != wantR2Cell || !r2Anchor.FromCaret {
		t.Fatalf("table R2 col2 anchor = %+v, want BlockID=%q LeafID=%q", r2Anchor, tblBlk.ID, wantR2Cell)
	}
	r3Anchor, _, _ := sm.AnchorAtRuneOffset(doc, runeAt("| R3 |"))
	wantR3Cell := tblBlk.Children[3].Children[0].ID
	if r3Anchor.BlockID != tblBlk.ID || r3Anchor.LeafID != wantR3Cell || !r3Anchor.FromCaret {
		t.Fatalf("table R3 col1 anchor = %+v, want BlockID=%q LeafID=%q", r3Anchor, tblBlk.ID, wantR3Cell)
	}

	// Fenced code opening fence stays at card top; inner code line maps to exact UTF-16 line start.
	fenceAnchor, _, _ := sm.AnchorAtRuneOffset(doc, runeAt("```go"))
	if fenceAnchor.BlockID != codeBlk.ID || fenceAnchor.FromCaret {
		t.Fatalf("opening fence anchor = %+v, want FromCaret=false", fenceAnchor)
	}
	printAnchor, _, _ := sm.AnchorAtRuneOffset(doc, runeAt("println(x)"))
	wantPrintOff := document.Len("func demo() {\n    x := 1\n")
	if printAnchor.BlockID != codeBlk.ID || printAnchor.LeafID != codeBlk.ID || !printAnchor.FromCaret || printAnchor.UTF16Off != wantPrintOff {
		t.Fatalf("code println anchor = %+v, want UTF16Off=%d", printAnchor, wantPrintOff)
	}

	// BlockLineSpans includes per-row anchors for the table (R1=line 8, R2=line 9, R3=line 10).
	spans := sm.BlockLineSpans(doc)
	var tblSpan SourceBlockLineSpan
	for _, sp := range spans {
		if sp.BlockID == tblBlk.ID {
			tblSpan = sp
			break
		}
	}
	if len(tblSpan.Rows) != 3 {
		t.Fatalf("table row spans = %+v, want 3 body rows", tblSpan.Rows)
	}
	if tblSpan.Rows[0].Line != 8 || tblSpan.Rows[1].Line != 9 || tblSpan.Rows[2].Line != 10 {
		t.Fatalf("table row lines = %+v, want 8, 9, 10", tblSpan.Rows)
	}
	if tblSpan.Rows[1].LeafID != tblBlk.Children[2].Children[0].ID {
		t.Fatalf("table row 2 leaf = %q, want %q", tblSpan.Rows[1].LeafID, tblBlk.Children[2].Children[0].ID)
	}
}
