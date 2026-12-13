package editor

import "testing"
import (
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"strings"
)

func simulatePasteboard(t *testing.T) {
	old := clipboardGeneration
	clipboardGeneration = func() uintptr { return 42 }
	localFragment.generation = 0
	t.Cleanup(func() { clipboardGeneration = old; localFragment.generation = 0 })
}

func TestPortableMarksAndPasteboard(t *testing.T) {
	simulatePasteboard(t)
	d := ImportHTML(`<p><span style="color:red"><b>bold</b></span><i>italic</i><u>plain</u><a href="https://example.org">link</a></p><pre>&lt;u&gt;source&lt;/u&gt;</pre>`)
	out := ExportMarkdown(d)
	if strings.Contains(out, "<strong>") || !strings.Contains(out, "[link](https://example.org)") || !strings.Contains(out, "<u>source</u>") {
		t.Fatal(out)
	}
	runs := ImportMarkdown(out).Blocks[0].Runs
	if len(runs) < 3 || !runs[0].Style.Bold || !runs[1].Style.Italic {
		t.Fatal(out, runs)
	}
	e, tt := newTester("**bold**")
	focus(e, tt)
	e.SetSelection(0, 4)
	tt.Key(ui.Cmd, ui.KeyX)
	if len(tt.ClipboardData().Formats()) != 1 || tt.ClipboardData().Formats()[0] != transfer.Text || e.Text() != "" {
		t.Fatal("cut", tt.ClipboardData().Formats())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "bold" {
		t.Fatal("undo cut")
	}
	if e.localCopy() == nil {
		t.Fatal("local copy lost")
	}
	clipboardGeneration = func() uintptr { return 43 }
	if e.localCopy() != nil {
		t.Fatal("stale copy")
	}
}

func TestPortableFresh(t *testing.T) {
	for _, src := range []string{"- \n- [ ] \n", "| a | b |\n| --- | --- |\n| x<br>y | z |\n"} {
		d := ImportMarkdown(src)
		d.ImportSource = ""
		out, err := ExportChecked(d)
		if err != nil || out != src {
			t.Errorf("%q -> %q %v", src, out, err)
		}
		if !sameDocumentSemantics(d, ImportMarkdown(out)) {
			t.Errorf("reopen %q", out)
		}
	}
}

func TestLiteralCodeEdits(t *testing.T) {
	d := ImportMarkdown("```html\n<b>x</b>\n```\n")
	d.Blocks[0].Runs[0].Text = "if x == 1"
	if out, err := ExportChecked(d); err != nil || !strings.Contains(out, "if x == 1") {
		t.Fatal(out, err)
	}
	for _, line := range []string{"a == b", "| x<br>y |", "`<span>`"} {
		if opaqueLine(line) {
			t.Fatal(line)
		}
	}
}

func TestPastedMergedCellsBecomePipeTable(t *testing.T) {
	d := ImportHTML("<table><tr><th>A</th><th>B</th></tr><tr><td colspan='2'>跨列</td></tr><tr><td rowspan='2'>跨行</td><td>甲</td></tr><tr><td>乙</td></tr></table>")
	portablePastedTables(d.Blocks)
	out, err := ExportChecked(d)
	if err != nil || strings.Contains(out, "<table") {
		t.Fatal(err, out)
	}
	re := ImportMarkdown(out)
	if len(re.Blocks) != 1 || re.Blocks[0].Kind != "table" {
		t.Fatal(out)
	}
	for _, label := range []string{"跨列", "跨行", "甲", "乙"} {
		if strings.Count(re.PlainText(), label) != 1 {
			t.Fatalf("%q lost or duplicated: %s", label, out)
		}
	}
}
