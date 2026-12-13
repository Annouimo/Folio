package editor

import (
	"fmt"
	"math"

	"unicode"

	"github.com/Annouimo/Folio/markdown/internal/document"
	"github.com/Annouimo/Folio/markdown/internal/i18n"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (e *Editor) blockByID(id string) *document.Block {
	return e.Engine.BlockByID(id)
}

// wordCount counts the document as Chinese writers do: each Han
// character, kana or hangul is a word, as is each run of other letters and
// digits. It streams over leaf blocks without flattening the full document text.
func (e *Editor) wordCount() int {
	if e.wordsReady && e.wordsRevision == e.Revision() {
		return e.words
	}
	if change, ok := e.TextChangeSince(e.wordsRevision); ok && e.wordsReady && !isHTMLCommentBlock(change.Before) && !isHTMLCommentBlock(change.After) {
		if leaf, exists := e.Engine.LeafByID(change.ID); !exists || leaf.Block.Kind != "raw" {
			e.words += countWords(change.After) - countWords(change.Before)
			e.wordsRevision, e.wordsReady = e.Revision(), true
			return e.words
		}
	}
	e.sync()
	han, words := e.countEngineWordStats()
	e.words = han + words
	e.wordsRevision, e.wordsReady = e.Revision(), true
	return e.words
}

type cachedWordCount struct {
	stamp runsStamp
	han   int
	words int
}

func (e *Editor) countEngineWordStats() (han, words int) {
	n := e.Engine.LeafCount()
	if e.wordCache == nil {
		e.wordCache = make(map[string]cachedWordCount, n)
	}
	for i := 0; i < n; i++ {
		leaf := e.Engine.LeafAtIndex(i)
		b := leaf.Block
		if b.Kind == "raw" && isHTMLCommentBlock(b.Text()) {
			continue
		}
		stamp := makeRunsStamp(b.Runs)
		if c, ok := e.wordCache[b.ID]; ok && c.stamp == stamp {
			han += c.han
			words += c.words
			continue
		}
		inWord := false
		bh, bw := 0, 0
		for j := range b.Runs {
			scanWordStats(b.Runs[j].Text, &bh, &bw, &inWord)
		}
		e.wordCache[b.ID] = cachedWordCount{stamp: stamp, han: bh, words: bw}
		han += bh
		words += bw
	}
	if len(e.wordCache) > n+cacheTrimHysteresis {
		for id := range e.wordCache {
			if !e.Engine.HasLeaf(id) {
				delete(e.wordCache, id)
			}
		}
	}
	return han, words
}

func scanWordStats(text string, han, words *int, inWord *bool) {
	for _, r := range text {
		switch {
		case r < 0x80:
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				if !*inWord {
					*words++
				}
				*inWord = true
			} else {
				*inWord = false
			}
		case (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) || (r >= 0x3040 && r <= 0x30FF) || (r >= 0xAC00 && r <= 0xD7A3):
			*han++
			*inWord = false
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			*han++
			*inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !*inWord {
				*words++
			}
			*inWord = true
		default:
			*inWord = false
		}
	}
}

func countWords(text string) int {
	han, words, inWord := 0, 0, false
	scanWordStats(text, &han, &words, &inWord)
	return han + words
}

// toolButton is a square icon button; on marks a format
// the selection already has.
func toolButton(key string, icon *ui.SVG, tip string, on bool) ui.Element {
	return styleToolButton(ui.ButtonBase(), key, icon, tip, on)
}

func styleToolButton(button ui.Element, key string, icon *ui.SVG, tip string, on bool) ui.Element {
	b := button.Key(key).Style(mygostyle.Width(30), mygostyle.Height(30)).Style(mygostyle.Radius(7), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Cursor(mygostyle.CursorPointer)).Label(tip).Tooltip(tip).KeepFocus()

	color := func() mygostyle.Color {
		if on {
			return mygostyle.Palette.Accent
		}

		return mygostyle.Palette.Text.Alpha(.68)
	}
	if on {
		b.Style(mygostyle.Background(mygostyle.Palette.Accent.Alpha(.12)))
	} else {
		b.Style(mygostyle.Hover(mygostyle.Background(mygostyle.Palette.Text.Alpha(.06))))
	}
	b.Children(func() {
		ui.Icon(icon).Style(mygostyle.FontSize(16), mygostyle.TextColor(color))
	})
	return b
}

// toolSeparator parts groups of a bar of tools.
func toolSeparator() {
	ui.Box().Style(mygostyle.Width(1), mygostyle.Height(16), mygostyle.Margin(0, 6), mygostyle.Background(mygostyle.Palette.Border))
}

func (e *Editor) dismissInlineMenusOnPaste(startID string) {

	if e.complete.open {
		e.complete.open, e.complete.dismissed = false, e.complete.start
	}
}
func (e *Editor) cellTab(back bool) bool {
	leaf := e.Engine.LeafAt(e.Caret)
	if leaf.Block.Kind != "cell" {
		return false
	}
	cells := e.Doc.Leaves()
	for i, cell := range cells {
		if cell.Block.ID != leaf.Block.ID {
			continue
		}
		next := i + 1
		if back {
			next = i - 1
		}
		if next >= 0 && next < len(cells) && cells[next].Owner == leaf.Owner {
			e.SetSelection(cells[next].Start, cells[next].Start)
			e.reveal = true
			return true
		}
		if !back {
			e.Engine.ResizeTable(true, 1)
			cells = e.Doc.Leaves()
			if i+1 < len(cells) {
				e.SetSelection(cells[i+1].Start, cells[i+1].Start)
			}
		}
		return true
	}
	return true
}

func menuAction(m *ui.Menu, label string, run func()) {
	m.Item(label).OnClick(func() {
		run()
	})
}

// goalPresets are the word goals the count's menu offers.
var goalPresets = []int{500, 1000, 2000, 3000, 5000}

// readingMinutes is how long the page takes to read: 400 Chinese
// characters or 200 other words a minute, at least one.
func readingMinutes(text string) int {
	han, words, inWord := 0, 0, false
	scanWordStats(text, &han, &words, &inWord)
	return minutesFromStats(han, words)
}

func minutesFromStats(han, words int) int {
	return max(1, int(math.Ceil(float64(han)/400+float64(words)/200)))
}

func (e *Editor) readingMinutes() int {
	han, words := e.countEngineWordStats()
	return minutesFromStats(han, words)
}

func (e *Editor) wordCornerBadge(rightOffset float32) {
	words := e.wordCount()
	count := fmt.Sprintf(i18n.T("%d 字"), words)
	if sel := e.Selection().Range; sel.Start != sel.End {
		text, _ := e.TextForRange(sel)
		count = fmt.Sprintf(i18n.T("已选 %d / %d 字"), countWords(text), words)
	}
	ui.Text(count).Key("word-count").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(22+rightOffset), mygostyle.Bottom(14), mygostyle.FontSize(12), mygostyle.TextColor(e.page.Placeholder))
}
