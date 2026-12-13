package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 标签只影响显示，切分后必须覆盖原文全部字节，包括没有标签的方括号和脚注。
func (e *Editor) tagSpans(out []ui.Span, span ui.Span, size float32, t *ui.Theme) []ui.Span {
	text := span.Text
	last := 0
	piece := func(v string, tag bool) {
		if v == "" {
			return
		}
		p := span
		p.Text = v
		if tag {
			b := e.page.TagBadge(v[1:], t)
			p.Style = s.Of(p.Style, s.FontSize(size*.86), s.TextColor(b.Text), s.Background(b.Fill), s.Radius(5), s.FontWeight(s.Weight(max(500, int(s.Resolve(p.Style).FontWeight())))), s.PaddingRight(3), s.PaddingLeft(3))
		}
		out = append(out, p)
	}
	for start, r := range text {
		if r != '#' {
			continue
		}
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if start > 0 && (unicode.IsLetter(prev) || unicode.IsDigit(prev) || strings.ContainsRune("_/\\", prev)) {
			continue
		}
		end := start + 1
		letter := false
		for _, ch := range text[end:] {
			if !unicode.IsLetter(ch) && !unicode.IsDigit(ch) && !strings.ContainsRune("_/-", ch) {
				break
			}
			letter = letter || unicode.IsLetter(ch)
			end += utf8.RuneLen(ch)
		}
		if !letter {
			continue
		}
		end = start + len(strings.TrimRight(text[start:end], "/-"))
		piece(text[last:start], false)
		piece(text[start:end], true)
		last = end
	}
	piece(text[last:], false)
	return out
}
