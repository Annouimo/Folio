package document

import (
	"fmt"
	"math/rand"
	"reflect"

	"testing"
)

func textEngine(text string) *Engine {
	d := New()
	d.Blocks[0].Runs = []Run{{Text: text}}
	return NewEngine(d)
}

func TestRichTransactionsAndRoundTrip(t *testing.T) {
	e := textEngine("Hello 世界😀")
	e.SetSelection(6, 10)
	e.Toggle("bold")
	e.Toggle("underline")
	e.SetLink("https://example.com")
	if e.Doc.PlainText() != "Hello 世界😀" {
		t.Fatal("formatting inserted markup")
	}
	encoded, err := e.Doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.Doc, loaded) {
		t.Fatal("native round trip changed the model")
	}
	e.Undo()
	if e.CurrentStyle().Link != "" {
		t.Fatal("undo link")
	}
	e.Redo()
	if e.CurrentStyle().Link == "" {
		t.Fatal("redo link")
	}
}

func TestSplitJoinPreservesRuns(t *testing.T) {
	e := textEngine("hello world")
	e.SetSelection(0, 5)
	e.Toggle("bold")
	e.SetSelection(5, 5)
	e.Enter(false)
	if len(e.Doc.Blocks) != 2 || e.Doc.PlainText() != "hello\n world" {
		t.Fatal(e.Doc.PlainText())
	}
	if !e.Doc.Blocks[0].Runs[0].Style.Bold {
		t.Fatal("lost marks")
	}
	e.Replace(5, 6, "")
	if len(e.Doc.Blocks) != 1 || e.Doc.PlainText() != "hello world" {
		t.Fatal("join", e.Doc.PlainText())
	}
	e.Undo()
	e.Undo()
	if e.Doc.PlainText() != "hello world" || !e.Doc.Blocks[0].Runs[0].Style.Bold {
		t.Fatal("undo structural edit")
	}
}

func TestRejectUnsupportedOrCorruptFormat(t *testing.T) {
	for _, text := range []string{fmt.Sprintf(`{"format":"folio","version":%d,"blocks":[{"id":"a","kind":"paragraph"}]}`, CurrentVersion+1), `{"format":"folio","version":4,"icon":"🚀","blocks":[{"id":"a","kind":"paragraph"}]}`, `{"format":"folio","version":5,"cover":"../x.png","blocks":[{"id":"a","kind":"paragraph"}]}`, `{"format":"folio","version":5,"cover":"gradient:nope","blocks":[{"id":"a","kind":"paragraph"}]}`, `{"format":"folio","version":1,"blocks":[]}`, `{"format":"folio","version":1,"blocks":[{"id":"a","kind":"future"}]}`, `{"format":"folio","version":1,"blocks":[{"id":"a","kind":"paragraph","future":true}]}`, `{"format":"folio","version":1,"blocks":[{"id":"a","kind":"paragraph"},{"id":"a","kind":"paragraph"}]}`} {
		if _, err := Decode(text); err == nil {
			t.Fatal("accepted unsupported document", text)
		}
	}
}

func TestParagraphAutoformatAndSoftBreak(t *testing.T) {
	e := textEngine("")
	e.Replace(0, 0, "##")
	e.Replace(2, 2, " ")
	if e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Level != 2 || e.Doc.PlainText() != "" {
		t.Fatal("heading input rule")
	}
	e.Replace(0, 0, "Title")
	e.Enter(false)
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "paragraph" {
		t.Fatal("heading Enter")
	}
	e.Replace(e.Caret, e.Caret, "One")
	e.Enter(true)
	e.Replace(e.Caret, e.Caret, "Two")
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Text() != "One\u2028Two" {
		t.Fatal("soft break")
	}
}

func TestEnterFromBoldHeading(t *testing.T) {
	for _, tc := range []struct {
		name, tail string
		tailBold   bool
	}{
		{name: "empty paragraph"},
		{name: "regular suffix", tail: "后半段"},
		{name: "bold suffix", tail: "后半段", tailBold: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewBlock("heading", "标题")
			h.Level = 2
			h.Runs[0].Style.Bold = true
			if tc.tail != "" {
				h.Runs = append(h.Runs, Run{Text: tc.tail, Style: Style{Bold: tc.tailBold}})
			}
			e := blocks(h)
			e.SetSelection(2, 2)
			e.Enter(false)
			if b := e.Doc.Blocks[1]; b.Kind != "paragraph" || b.Text() != tc.tail || e.CurrentStyle().Bold != tc.tailBold {
				t.Fatalf("after Enter: block = %+v, typing = %+v", b, e.CurrentStyle())
			}
			e.Undo()
			if len(e.Doc.Blocks) != 1 || e.Caret != 2 || !e.CurrentStyle().Bold {
				t.Fatal("undo did not restore the bold heading at the split")
			}
			e.Redo()
			e.Replace(e.Caret, e.Caret, "正文")
			if runs := e.Doc.Blocks[1].Runs; len(runs) != 1 || runs[0].Text != "正文"+tc.tail || runs[0].Style.Bold != tc.tailBold {
				t.Fatalf("body after redo and typing = %+v", runs)
			}
		})
	}
}

// blocks builds a document of top-level blocks for structural tests.
func blocks(bs ...*Block) *Engine {
	d := New()
	d.Blocks = bs
	return NewEngine(d)
}

func kinds(e *Engine) []string {
	var out []string
	for _, b := range e.Doc.Blocks {
		out = append(out, b.Kind+":"+b.Text())
	}
	return out
}

func TestTableInsertAndDeleteLines(t *testing.T) {
	table := Table(2, 2)
	table.Widths = []float32{1, 3}
	e := blocks(NewBlock("paragraph", "A"), table)
	id := table.ID
	e.TableInsert(id, false, 1)
	tb := e.Doc.Blocks[1]
	if len(tb.Children[0].Children) != 3 || len(tb.Widths) != 3 || tb.Widths[1] != 2 {
		t.Fatal("insert column", len(tb.Children[0].Children), tb.Widths)
	}
	if leaf := e.LeafAt(e.Caret); leaf.Block != tb.Children[0].Children[1] {
		t.Fatal("caret not in the new column")
	}
	e.TableInsert(id, true, 0)
	if len(tb.Children) != 3 || e.LeafAt(e.Caret).Block != tb.Children[0].Children[0] {
		t.Fatal("insert row")
	}
	e.TableDelete(id, false, 0)
	if len(tb.Children[0].Children) != 2 || len(tb.Widths) != 2 || tb.Widths[0] != 2 {
		t.Fatal("delete column", tb.Widths)
	}
	e.TableDelete(id, true, 2)
	if len(tb.Children) != 2 {
		t.Fatal("delete row")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	// Deleting the only row removes the table.
	e = blocks(NewBlock("paragraph", "A"), Table(1, 2))
	e.TableDelete(e.Doc.Blocks[1].ID, true, 0)
	if len(e.Doc.Blocks) != 1 || e.Caret != 1 {
		t.Fatal("last row", kinds(e), e.Caret)
	}
	e.Undo()
	if e.Doc.Blocks[1].Kind != "table" {
		t.Fatal("undo")
	}
}

func TestFoldHeadingsAndListsOutsideHistory(t *testing.T) {
	h1, p1, h2, p2, h1b := NewBlock("heading", "A"), NewBlock("paragraph", "a"), NewBlock("heading", "B"), NewBlock("paragraph", "b"), NewBlock("heading", "C")
	h1.Level, h2.Level, h1b.Level = 1, 2, 1
	item, child, next := NewBlock("bullet", "x"), NewBlock("bullet", "y"), NewBlock("bullet", "z")
	child.Indent = 1
	e := blocks(h1, p1, h2, p2, h1b, item, child, next)
	if !e.Doc.CanFold(h1.ID) || !e.Doc.CanFold(item.ID) || e.Doc.CanFold(next.ID) || e.Doc.CanFold(p1.ID) {
		t.Fatal("can fold")
	}
	e.ToggleFold(h1.ID)
	e.ToggleFold(item.ID)
	hidden := e.Doc.HiddenBlocks()
	for _, b := range []*Block{p1, h2, p2, child} {
		if hidden[b.ID] == "" {
			t.Fatal("not hidden", b.Text())
		}
	}
	if hidden[h1b.ID] != "" || hidden[next.ID] != "" {
		t.Fatal("hid too much")
	}
	// Folds are saved, but undo neither folds nor unfolds.
	e.SetSelection(0, 0)
	e.Replace(0, 0, "!")
	e.ToggleFold(item.ID)
	e.Undo()
	if !e.Doc.Blocks[0].Folded || e.Doc.Blocks[5].Folded {
		t.Fatal("undo changed folds")
	}
	encoded, err := e.Doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := Decode(encoded); !again.Blocks[0].Folded {
		t.Fatal("fold not saved")
	}
	// Reveal opens what hides a block, as the caret moving in does.
	if !e.Reveal(p2.ID) || e.Doc.Blocks[0].Folded {
		t.Fatal("reveal")
	}
	// Turning a folded heading into a paragraph drops the fold.
	e.ToggleFold(h1.ID)
	e.SetSelection(1, 1)
	e.SetKind("paragraph", 0)
	if e.Doc.Blocks[0].Folded {
		t.Fatal("stray fold")
	}
}

func mustEncode(t *testing.T, d *Document) string {
	t.Helper()
	text, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestInsertAt(t *testing.T) {
	kinds := func(e *Engine) []string {
		var out []string
		for _, b := range e.Doc.Blocks {
			out = append(out, b.Kind+":"+b.Text())
		}
		return out
	}
	// An empty document's paragraph gives way.
	e := NewEngine(New())
	e.InsertAt(0, NewBlock("image", "a"))
	if got := kinds(e); !reflect.DeepEqual(got, []string{"image:a"}) {
		t.Fatalf("empty document: %v", got)
	}
	e = textEngine("one")
	e.InsertAt(0, NewBlock("image", "a"), NewBlock("image", "b"))
	e.InsertAt(99, NewBlock("image", "c"))
	if got := kinds(e); !reflect.DeepEqual(got, []string{"image:a", "image:b", "paragraph:one", "image:c"}) {
		t.Fatalf("blocks = %v", got)
	}
	if leaf := e.LeafAt(e.Caret); leaf.Block.Text() != "c" {
		t.Errorf("caret on %q, want the last inserted", leaf.Block.Text())
	}
	e.Undo()
	e.Undo()
	if got := kinds(e); !reflect.DeepEqual(got, []string{"paragraph:one"}) {
		t.Errorf("undo: %v", got)
	}
	if err := e.Doc.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPrependMarkdownPrefixPreservesExistingContent(t *testing.T) {
	prepend := func(e *Engine, prefix string) {
		for _, r := range prefix {
			e.Replace(e.Caret, e.Caret, string(r))
		}
	}
	roundTrip := func(t *testing.T, e *Engine) {
		t.Helper()
		encoded := mustEncode(t, e.Doc)
		decoded, err := Decode(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(e.Doc, decoded) {
			t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", decoded.Blocks, e.Doc.Blocks)
		}
	}

	// Heading "## " before styled text preserves inline runs and undoes/redoes cleanly.
	e := textEngine("我要变二级标题")
	e.SetSelection(3, 7)
	e.Toggle("bold")
	e.SetSelection(0, 0)
	prepend(e, "## ")
	b := e.Doc.Blocks[0]
	if b.Kind != "heading" || b.Level != 2 || b.Text() != "我要变二级标题" || e.Caret != 0 {
		t.Fatalf("prepend ## failed: kind=%s level=%d text=%q caret=%d", b.Kind, b.Level, b.Text(), e.Caret)
	}
	if len(b.Runs) != 2 || b.Runs[0].Text != "我要变" || !b.Runs[1].Style.Bold || b.Runs[1].Text != "二级标题" {
		t.Fatalf("prepend ## lost inline runs: %+v", b.Runs)
	}
	roundTrip(t, e)
	e.Undo()
	if e.Doc.Blocks[0].Kind != "paragraph" || e.Doc.Blocks[0].Text() != "##我要变二级标题" {
		t.Fatalf("undo heading autoformat: %+v", e.Doc.Blocks[0])
	}
	e.Redo()
	if e.Doc.Blocks[0].Kind != "heading" || e.Doc.Blocks[0].Level != 2 || e.Doc.Blocks[0].Text() != "我要变二级标题" {
		t.Fatalf("redo heading autoformat: %+v", e.Doc.Blocks[0])
	}

	// Quote with 1-3 CommonMark leading spaces.
	q := textEngine("我要变引用")
	q.SetSelection(0, 0)
	prepend(q, " > ")
	if q.Doc.Blocks[0].Kind != "quote" || q.Doc.Blocks[0].Text() != "我要变引用" {
		t.Fatalf("prepend leading-space > failed: %+v", q.Doc.Blocks[0])
	}
	roundTrip(t, q)

	// Bullet "- " then "[ ] " into unchecked task, and "- [x] " into checked task.
	task := textEngine("待办事项")
	task.SetSelection(0, 0)
	prepend(task, "- ")
	if task.Doc.Blocks[0].Kind != "bullet" || task.Doc.Blocks[0].Text() != "待办事项" {
		t.Fatalf("prepend - failed: %+v", task.Doc.Blocks[0])
	}
	prepend(task, "[ ] ")
	if task.Doc.Blocks[0].Kind != "task" || task.Doc.Blocks[0].Checked || task.Doc.Blocks[0].Text() != "待办事项" {
		t.Fatalf("prepend [ ] in bullet failed: %+v", task.Doc.Blocks[0])
	}
	roundTrip(t, task)

	doneTask := textEngine("已完成")
	doneTask.SetSelection(0, 0)
	prepend(doneTask, "- [x] ")
	if doneTask.Doc.Blocks[0].Kind != "task" || !doneTask.Doc.Blocks[0].Checked || doneTask.Doc.Blocks[0].Text() != "已完成" {
		t.Fatalf("prepend - [x] failed: %+v", doneTask.Doc.Blocks[0])
	}
	roundTrip(t, doneTask)

	// Ordered list with non-1 number "2. ".
	ord := textEngine("第二条")
	ord.SetSelection(0, 0)
	prepend(ord, "2. ")
	if ord.Doc.Blocks[0].Kind != "numbered" || ord.Doc.Blocks[0].Text() != "第二条" {
		t.Fatalf("prepend 2. failed: %+v", ord.Doc.Blocks[0])
	}
	roundTrip(t, ord)

	// Verbatim code "``` " and math "$$ " strip inline marks from trailing text.
	code := textEngine("fmt.Println(1)")
	code.SetSelection(0, 3)
	code.Toggle("bold")
	code.SetSelection(0, 0)
	prepend(code, "``` ")
	cb := code.Doc.Blocks[0]
	if cb.Kind != "code" || cb.Text() != "fmt.Println(1)" || len(cb.Runs) != 1 || cb.Runs[0].Style != (Style{}) {
		t.Fatalf("prepend ``` failed: %+v", cb)
	}
	roundTrip(t, code)

	math := textEngine("a_x=b_y")
	math.SetSelection(0, 3)
	math.Toggle("italic")
	math.SetSelection(0, 0)
	prepend(math, "$$ ")
	mb := math.Doc.Blocks[0]
	if mb.Kind != "math" || mb.Text() != "a_x=b_y" || len(mb.Runs) != 1 || mb.Runs[0].Style != (Style{}) {
		t.Fatalf("prepend $$ failed: %+v", mb)
	}
	roundTrip(t, math)

	// 4 leading spaces must NOT autoformat.
	indented := textEngine("保持正文")
	indented.SetSelection(0, 0)
	prepend(indented, "    ## ")
	if indented.Doc.Blocks[0].Kind != "paragraph" || indented.Doc.Blocks[0].Text() != "    ## 保持正文" {
		t.Fatalf("4 leading spaces should not autoformat: %+v", indented.Doc.Blocks[0])
	}
}

func TestTypingAndEnterAfterLinkDoNotExtendLink(t *testing.T) {
	url := "https://github.com/Ciao1019/ArcMD/issues/20"
	d := New()
	d.Blocks = []*Block{{
		ID:   NewID(),
		Kind: "bullet",
		Runs: []Run{{Text: url, Style: Style{Link: url}}},
	}}
	e := NewEngine(d)

	// Collapsed caret at trailing edge of link types plain unlinked text.
	n := Len(url)
	e.SetSelection(n, n)
	if e.CurrentStyle().Link != "" {
		t.Fatalf("expected non-inclusive link at trailing boundary, got %q", e.CurrentStyle().Link)
	}
	e.Replace(n, n, " 已完成")
	runs := e.Doc.Blocks[0].Runs
	if len(runs) != 2 || runs[0].Style.Link != url || runs[1].Text != " 已完成" || runs[1].Style.Link != "" {
		t.Fatalf("typing after link extended link: %+v", runs)
	}

	// Undo back to pure link bullet, then press Enter at trailing edge: next bullet must be unlinked.
	e.Undo()
	e.SetSelection(n, n)
	e.Enter(false)
	e.Replace(e.Caret, e.Caret, "下一条")
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Runs[0].Style.Link != "" {
		t.Fatalf("Enter after link leaked link onto next block: %+v", e.Doc.Blocks)
	}

	// Typing strictly inside the link preserves Style.Link.
	e.SetSelection(8, 8)
	if e.CurrentStyle().Link != url {
		t.Fatalf("expected interior caret to keep link, got %q", e.CurrentStyle().Link)
	}
}

func TestListNumbersAcrossMathIndentEdits(t *testing.T) {
	first, next := NewBlock("numbered", "first"), NewBlock("numbered", "next")
	first.Indent, next.Indent, first.Start = 2, 2, 7
	e := blocks(first, NewBlock("math", "x"), next)
	pos := e.Doc.Leaves()[1].End
	e.SetSelection(pos, pos)
	rng := rand.New(rand.NewSource(223))
	for range 32 {
		depth := rng.Intn(6)
		e.Doc.Blocks[1].Indent = depth
		want := 1
		if depth > first.Indent {
			want = 8
		}
		prev, adjacent := PreviousListNumber(e.Doc.Blocks, 2)
		if got := ListNumbers(e.Doc.Blocks)[2]; got != want || prev != 7 || adjacent != (want == 8) {
			t.Fatalf("math at depth %d: next = %d, previous = %d, adjacent = %t", depth, got, prev, adjacent)
		}
	}
}

func TestOrderedListStartAndNumbering(t *testing.T) {
	bValid := NewBlock("numbered", "five")
	bValid.Start = 5
	doc := New()
	doc.Blocks = []*Block{bValid}
	if err := doc.Validate(); err != nil {
		t.Fatalf("valid Start rejected: %v", err)
	}
	encoded, err := doc.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.Blocks[0].Start != 5 {
		t.Fatalf("decoded Start = %d, want 5", decoded.Blocks[0].Start)
	}

	for _, bad := range []struct {
		name string
		blk  *Block
	}{
		{"negative start", func() *Block { b := NewBlock("numbered", "x"); b.Start = -1; return b }()},
		{"over max start", func() *Block { b := NewBlock("numbered", "x"); b.Start = 1000000; return b }()},
		{"non-numbered paragraph", func() *Block { b := NewBlock("paragraph", "x"); b.Start = 3; return b }()},
		{"non-numbered bullet", func() *Block { b := NewBlock("bullet", "x"); b.Start = 2; return b }()},
	} {
		d := New()
		d.Blocks = []*Block{bad.blk}
		if err := d.Validate(); err == nil {
			t.Fatalf("%s: expected Validate error, got nil", bad.name)
		}
	}

	v9WithStart := `{"format":"folio","version":9,"blocks":[{"id":"1","kind":"numbered","start":3,"runs":[{"text":"hi"}]}]}`
	if _, err := Decode(v9WithStart); err == nil {
		t.Fatalf("expected v9 document with block start to be rejected")
	}

	n1 := NewBlock("numbered", "a")
	n1.Start = 3
	n2 := NewBlock("numbered", "b")
	n3 := NewBlock("numbered", "c")
	n3.Indent = 1
	n4 := NewBlock("numbered", "d")
	n4.Indent = 1
	n5 := NewBlock("numbered", "e")
	p := NewBlock("paragraph", "gap")
	n6 := NewBlock("numbered", "f")
	n7 := NewBlock("numbered", "g")
	n7.Start = 10
	slice := []*Block{n1, n2, n3, n4, n5, p, n6, n7}
	wantNums := []int{3, 4, 1, 2, 5, 0, 1, 10}
	if got := ListNumbers(slice); !reflect.DeepEqual(got, wantNums) {
		t.Fatalf("ListNumbers = %v, want %v", got, wantNums)
	}
	if prev, adj := PreviousListNumber(slice, 1); prev != 3 || !adj {
		t.Fatalf("PreviousListNumber(1) = (%d, %v), want (3, true)", prev, adj)
	}
	if prev, adj := PreviousListNumber(slice, 4); prev != 4 || !adj {
		t.Fatalf("PreviousListNumber(4) = (%d, %v), want (4, true)", prev, adj)
	}
	if prev, adj := PreviousListNumber(slice, 6); prev != 5 || adj {
		t.Fatalf("PreviousListNumber(6) = (%d, %v), want (5, false)", prev, adj)
	}

	// Sub-item scoping: an intervening indent-0 block breaks preceding indent-1 history.
	s0 := NewBlock("numbered", "p1")
	s1 := NewBlock("numbered", "c1")
	s1.Indent = 1
	s2 := NewBlock("bullet", "p2")
	s3 := NewBlock("numbered", "c2")
	s3.Indent = 1
	if prev, adj := PreviousListNumber([]*Block{s0, s1, s2, s3}, 3); prev != 0 || adj {
		t.Fatalf("PreviousListNumber scoped child = (%d, %v), want (0, false)", prev, adj)
	}

	// SetListStart / ContinueListNumbering / Undo / Redo / ReadOnly.
	e := blocks(
		NewBlock("numbered", "one"),
		NewBlock("numbered", "two"),
		NewBlock("paragraph", "mid"),
		NewBlock("numbered", "three"),
		NewBlock("numbered", "four"),
	)
	secondID := e.Doc.Blocks[1].ID
	thirdID := e.Doc.Blocks[3].ID

	e.SetListStart(thirdID, 8)
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 2, 0, 8, 9}) {
		t.Fatalf("after SetListStart(8): %v", got)
	}
	e.Undo()
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 2, 0, 1, 2}) {
		t.Fatalf("after Undo: %v", got)
	}
	e.Redo()
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 2, 0, 8, 9}) {
		t.Fatalf("after Redo: %v", got)
	}
	e.ContinueListNumbering(thirdID)
	if e.Doc.Blocks[3].Start != 3 {
		t.Fatalf("ContinueListNumbering across gap Start = %d, want 3", e.Doc.Blocks[3].Start)
	}
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 2, 0, 3, 4}) {
		t.Fatalf("after ContinueListNumbering across gap: %v", got)
	}

	e.SetListStart(secondID, 1)
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 1, 0, 3, 4}) {
		t.Fatalf("mid-list restart: %v", got)
	}
	e.ContinueListNumbering(secondID)
	if e.Doc.Blocks[1].Start != 0 {
		t.Fatalf("ContinueListNumbering adjacent did not clear Start: %d", e.Doc.Blocks[1].Start)
	}
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{1, 2, 0, 3, 4}) {
		t.Fatalf("after restoring dynamic continuation: %v", got)
	}

	e.ReadOnly = true
	e.SetListStart(thirdID, 42)
	e.ContinueListNumbering(thirdID)
	if e.Doc.Blocks[3].Start != 3 {
		t.Fatalf("ReadOnly mutated Start = %d", e.Doc.Blocks[3].Start)
	}
	e.ReadOnly = false

	// Typing "5. " autoformats to numbered with Start=5; Enter clears Start on new item.
	e = textEngine("5.")
	e.Replace(2, 2, " ")
	if e.Doc.Blocks[0].Kind != "numbered" || e.Doc.Blocks[0].Start != 5 {
		t.Fatalf("autoformat 5.: %+v", e.Doc.Blocks[0])
	}
	e.Replace(0, 0, "first")
	e.Enter(false)
	if len(e.Doc.Blocks) != 2 || e.Doc.Blocks[1].Kind != "numbered" || e.Doc.Blocks[1].Start != 0 {
		t.Fatalf("Enter after Start=5 block: %+v", e.Doc.Blocks)
	}
	if got := ListNumbers(e.Doc.Blocks); !reflect.DeepEqual(got, []int{5, 6}) {
		t.Fatalf("numbers after 5. + Enter: %v", got)
	}

	// Typing "6. " after item #5 stays dynamic (Start=0); typing "1. " immediately after sets Start=1.
	b5 := NewBlock("numbered", "five")
	b5.Start = 5
	e = blocks(b5, NewBlock("paragraph", "6."))
	leaf1 := e.Doc.Leaves()[1]
	e.Replace(leaf1.End, leaf1.End, " ")
	if e.Doc.Blocks[1].Kind != "numbered" || e.Doc.Blocks[1].Start != 0 {
		t.Fatalf("autoformat 6. after 5.: Start=%d kind=%s", e.Doc.Blocks[1].Start, e.Doc.Blocks[1].Kind)
	}
	b1 := NewBlock("numbered", "one")
	e = blocks(b1, NewBlock("paragraph", "1."))
	leaf1 = e.Doc.Leaves()[1]
	e.Replace(leaf1.End, leaf1.End, " ")
	if e.Doc.Blocks[1].Kind != "numbered" || e.Doc.Blocks[1].Start != 1 {
		t.Fatalf("autoformat 1. after 1.: Start=%d kind=%s", e.Doc.Blocks[1].Start, e.Doc.Blocks[1].Kind)
	}

	// Leaving numbered kind via SetKind or SetBlocksKind clears Start.
	e.FocusBlock(e.Doc.Blocks[1].ID)
	e.SetKind("paragraph", 0)
	if e.Doc.Blocks[1].Kind != "paragraph" || e.Doc.Blocks[1].Start != 0 {
		t.Fatalf("SetKind did not clear Start: %+v", e.Doc.Blocks[1])
	}
	bStart := NewBlock("numbered", "custom")
	bStart.Start = 9
	e = blocks(bStart)
	e.SetBlocksKind([]string{bStart.ID}, "bullet", 0)
	if e.Doc.Blocks[0].Kind != "bullet" || e.Doc.Blocks[0].Start != 0 {
		t.Fatalf("SetBlocksKind did not clear Start: %+v", e.Doc.Blocks[0])
	}
}

func TestPoppedHistoryReleasesReferences(t *testing.T) {
	e := NewEngine(&Document{Blocks: []*Block{NewBlock("paragraph", "a")}})
	e.Replace(0, 1, "b")
	undo := e.undo
	e.Undo()
	if len(undo) != 1 || !reflect.DeepEqual(undo[0], historyEntry{}) || !e.CanRedo() {
		t.Fatal("undo retained popped entry or lost redo")
	}
	redo := e.redo
	e.Redo()
	if len(redo) != 1 || !reflect.DeepEqual(redo[0], historyEntry{}) || !e.CanUndo() {
		t.Fatal("redo retained popped entry or lost undo")
	}
}

func TestHistoryObserverSeesCommittedVersion(t *testing.T) {
	for _, structure := range []bool{false, true} {
		e := textEngine("原文")
		e.SetSelection(1, 1)
		if structure {
			e.Enter(false)
		} else {
			e.Replace(1, 1, "字")
		}
		for _, undo := range []bool{true, false} {
			calls, version := 0, e.Version()
			var observed Snapshot
			e.OnChange = func() {
				calls++
				if e.Version() != version+1 || e.CanUndo() == undo || e.CanRedo() != undo {
					t.Fatal("observer saw unfinished history", structure, undo, e.Version())
				}
				observed = e.Capture()
			}
			if undo {
				e.Undo()
			} else {
				e.Redo()
			}
			if calls != 1 || !reflect.DeepEqual(observed, e.Capture()) {
				t.Fatal("expected one fully restored snapshot", structure, undo, calls)
			}
		}
	}
}
