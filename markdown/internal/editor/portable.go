package editor

import (
	"errors"
	"strings"

	"github.com/Annouimo/Folio/markdown/internal/document"
)

// ExportChecked runs on the snapshot, never on live editor state. Preserve
// opaque source lines as units. If a parser or an edit would drop one,
// leave the dirty buffer available for recovery instead of overwriting it.
func ExportChecked(d *document.Document) (string, error) {
	var check func([]*document.Block) bool
	check = func(bs []*document.Block) bool {
		for _, b := range bs {
			if b.Kind == "table" && !isSimpleMarkdownTable(b) {
				return false
			}
			if !check(b.Children) {
				return false
			}
		}
		return true
	}
	if !check(d.Blocks) {
		return "", errors.New("表格含无法用 Markdown 保存的合并或对齐方式。请撤销相关修改或统一列对齐，原文件未改动")
	}
	out := ExportMarkdown(d)
	src := d.ImportSource
	if src != "" && out == src+"\n" {
		return src, nil
	}
	if src == "" || out == src {
		return out, nil
	}
	_, fm := splitFrontmatter(src)
	if !strings.HasPrefix(out, fm) {
		return "", errors.New("文档头无法原样保存，已停止写入。编辑内容仍在内存中")
	}
	// Compare occurrences, not just presence. Never rewrite user markup.
	protected := map[string]int{}
	var fence byte
	var width int
	for line := range strings.SplitSeq(src[len(fm):], "\n") {
		if width != 0 {
			if isExtractClosingFence(line, fence, width) {
				width = 0
			}
			continue
		}
		if ch, n, ok := isExtractOpeningFence(line); ok {
			fence, width = ch, n
			continue
		}
		if opaqueLine(line) {
			protected[line]++
		}
	}
	if len(protected) > 0 {
		for line := range strings.SplitSeq(out[len(fm):], "\n") {
			if protected[line] > 0 {
				protected[line]--
			}
		}
		for _, n := range protected {
			if n > 0 {
				return "", errors.New("原始 HTML 或扩展语法无法原样保留，已停止写入。请撤销相关修改，编辑内容仍在内存中")
			}
		}
	}
	return out, nil
}

// Ignore literal code spans and ordinary pipe-table breaks when identifying
// legacy source. A single equality operator is not highlight markup.
func opaqueLine(line string) bool {
	if strings.HasPrefix(strings.TrimSpace(line), "> [!") {
		return true
	}
	for len(line) > 0 {
		i := strings.IndexAny(line, "<=[`")
		if i < 0 {
			break
		}
		line = line[i:]
		switch line[0] {
		case '`':
			n := len(line) - len(strings.TrimLeft(line, "`"))
			if _, rest, ok := strings.Cut(line[n:], line[:n]); ok {
				line = rest
				continue
			}
			line = line[n:]
			continue
		case '<':
			if tag, rest, ok := strings.Cut(line, ">"); ok {
				switch strings.ToLower(tag) {
				case "<br", "<br/", "<br /":
					line = rest
					continue
				}
				if len(tag) > 1 && !strings.ContainsAny(tag[1:2], " \t") {
					return true
				}
			}
		case '[':
			if strings.HasPrefix(line, "[[") {
				return true
			}
		case '=':
			if strings.HasPrefix(line, "==") && strings.Contains(line[2:], "==") {
				return true
			}
		}
		line = line[1:]
	}
	return false
}
