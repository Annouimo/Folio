package editor

import (
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/document"
	"github.com/egoist/mygo/ui"
)

func TestTypedMarkdownImage(t *testing.T) {
	const src = "![示意图](assets/图.png)"
	for _, tc := range []struct {
		name, prefix, suffix string
		finish               func(*ui.Tester)
	}{
		{"typed", "", "", func(tt *ui.Tester) { typeKeys(tt, src) }},
		{"inline", "前😀 ", " 后", func(tt *ui.Tester) { typeKeys(tt, src) }},
		{"tab", "", "", func(tt *ui.Tester) {
			typeKeys(tt, strings.TrimSuffix(src, ")"))
			tt.Key(0, ui.KeyTab)
		}},
		{"text-commit", "", "", func(tt *ui.Tester) { tt.Type(src) }},
		{"input-method", "", "", func(tt *ui.Tester) {
			typeKeys(tt, "![")
			tt.Compose("示意图", 3)
			tt.Type("示意图")
			typeKeys(tt, "](assets/")
			tt.Compose("图", 1)
			tt.Type("图")
			typeKeys(tt, ".png)")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, tt := newTester(tc.prefix + tc.suffix)
			focus(e, tt)
			pos := document.Len(tc.prefix)
			e.SetSelection(pos, pos)
			tc.finish(tt)
			want := tc.prefix + src + tc.suffix
			if got := strings.TrimSuffix(ExportMarkdown(e.Committed()), "\n"); got != want {
				t.Fatalf("saved %q, want %q", got, want)
			}
			if err := e.Doc.Validate(); err != nil {
				t.Fatal(err)
			}
			for _, doc := range []*document.Document{e.Doc, ImportMarkdown(want)} {
				b := doc.Blocks[0]
				if b.Kind == "image" && b.URL == "assets/图.png" && b.Text() == "示意图" {
					continue
				}
				found := false
				for _, r := range b.Runs {
					found = found || r.Image.URL == "assets/图.png" && r.Image.Alt == "示意图"
				}
				if !found {
					t.Fatalf("missing image in %+v", b)
				}
			}
		})
	}
}

func TestTypedImagePasteURLAndUndo(t *testing.T) {
	e, tt := newTester("")
	focus(e, tt)
	typeKeys(tt, "![](")
	const url = "https://example.org/a--b.png"
	tt.SetClipboard(url)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Type(")")
	md := "![](" + url + ")"
	if got := ExportMarkdown(e.Doc); got != md+"\n" {
		t.Fatalf("pasted URL: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != md || hasInlineImageRun(e.Doc.Blocks[0].Runs) {
		t.Fatalf("undo conversion: %+v", e.Doc.Blocks[0])
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := ExportMarkdown(e.Doc); got != md+"\n" {
		t.Fatalf("redo conversion: %q", got)
	}
}

func TestTypedImageLiterals(t *testing.T) {
	for _, src := range []string{`\![alt](a.png)`, `!\[alt](a.png)`, "`![alt](a.png)`", "![alt]()", "![alt](javascript:x)"} {
		e, tt := newTester("")
		focus(e, tt)
		typeKeys(tt, src)
		md := ExportMarkdown(e.Doc)
		block := ImportMarkdown(md).Blocks[0]
		if block.Kind == "image" || hasInlineImageRun(block.Runs) || hasInlineImageRun(e.Doc.Blocks[0].Runs) {
			t.Errorf("%q became an image: %q", src, md)
		}
	}
}
