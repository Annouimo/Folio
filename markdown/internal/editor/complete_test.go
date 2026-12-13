package editor

import (
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown/internal/i18n"
)

func TestReadingMinutes(t *testing.T) {
	if readingMinutes("") != 1 || readingMinutes(strings.Repeat("字", 800)) != 2 || readingMinutes(strings.Repeat("word ", 400)+strings.Repeat("字", 400)) != 3 {
		t.Fatal(readingMinutes(strings.Repeat("字", 800)))
	}
}

func TestSlashMenuInEnglish(t *testing.T) {
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	e, tt := newTester("")
	focus(e, tt)
	tt.Type("/")
	tt.Frame()
	if !tt.HasText("Table") || tt.HasText("Toggle") || tt.HasText("Columns") || !tt.HasText("Formula") || !tt.HasText("Chart") {
		t.Fatal(tt.Texts())
	}
	// Opening the Chart submenu exposes Flowchart & Whiteboard in English.
	if err := tt.Click("Chart"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Flowchart") || tt.HasText("Whiteboard") {
		t.Fatal(tt.Texts())
	}
	tt.Type("tab")
	tt.Frame()
	if len(e.slashEntries()) == 0 || e.slashEntries()[0].item.kind != "table" {
		t.Fatal("English names are searched")
	}
}
