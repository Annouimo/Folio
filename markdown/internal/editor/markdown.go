package editor

import (
	"fmt"
	"math"

	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Annouimo/Folio/markdown/internal/document"

	"github.com/egoist/mygo/ui/markdown/parser"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type importedChunk struct {
	from, to    int
	raw         string
	sepBefore   string
	isEmptyPara bool
}

type parsedMarkdown struct {
	doc            *document.Document
	rawFrontmatter string
	bodyOffset     int
	chunks         []importedChunk
	blockSpans     map[*document.Block][2]int
}

// ImportMarkdown adapts Markdown (with GFM, TeX math, YAML frontmatter and
// semantic HTML extensions) to the native document tree. The original text is
// retained in ImportSource so unedited blocks preserve their author formatting.
func ImportMarkdown(source string) *document.Document {
	doc := parseMarkdownSource(source).doc
	doc.RestoreLegacyChapterHeadings()
	return doc
}

// ExtractMarkdownText extracts plain block text and the page icon for search
// indexing without building a Markdown AST, allocating unique block IDs, or
// retaining ImportSource.
func ExtractMarkdownText(source string) (text, icon string) {
	text, icon, _ = extractMarkdownPlainWithSpans(source)
	return text, icon
}

// ExtractMarkdownTextAndCodeSpans extracts plain block text, the page icon, and
// sorted [start, end) byte intervals covering code blocks, math blocks, inline
// code spans, and <pre>/<code>/<kbd> elements.
func ExtractMarkdownTextAndCodeSpans(source string) (text, icon string, codeSpans [][2]int) {
	return extractMarkdownPlainWithSpans(source)
}

type rawSpan struct {
	block *document.Block
	start int
	end   int
}

const arcmdMarkdownExtensions = (parser.Default &^ (parser.ExtAlerts | parser.ExtMentions | parser.ExtReferences)) | parser.ExtDollarMath

// maxExplicitBlankLines caps synthesized blank-line paragraphs per contiguous
// whitespace run so untrusted Markdown or HTML with megabytes of line breaks
// cannot exhaust memory or stall 120 Hz layout.
const maxExplicitBlankLines = 1024

func clampBlankCount(n int) int {
	return min(max(0, n), maxExplicitBlankLines)
}

func parseMarkdownSource(source string) parsedMarkdown {
	return parseMarkdownSourceMode(source, false, false)
}

func parseMarkdownWithSpans(source string) parsedMarkdown {
	parsed := parseMarkdownSourceMode(source, false, true)
	parsed.doc.RestoreLegacyChapterHeadings()
	return parsed
}

func parseMarkdownSourceMode(source string, forSearch, captureSpans bool) parsedMarkdown {
	result := document.New()
	result.Blocks = nil
	if !forSearch {
		result.ImportSource = source
	}

	text, rawFM := splitFrontmatter(source)
	bodyOffset := len(source) - len(text)
	result.Frontmatter = rawFM
	parsed := parser.New(arcmdMarkdownExtensions)
	parsed.Set(text)

	nextID := func() string {
		if forSearch {
			return ""
		}
		return document.NewID()
	}

	var topSpans []rawSpan
	var blockSpans map[*document.Block][2]int
	if captureSpans {
		blockSpans = make(map[*document.Block][2]int)
	}
	recordSpan := func(blk *document.Block, start, end int) {
		if blockSpans == nil || blk == nil || start < 0 {
			return
		}
		start = min(start, len(text))
		end = min(max(end, start), len(text))
		blockSpans[blk] = [2]int{start, end}
	}

	explicitLeft := make(map[*document.Block]bool)

	var blocks func(int, string, int) []*document.Block
	blocks = func(parent int, context string, indent int) []*document.Block {
		var out []*document.Block

		for index := range parsed.Children(parent) {
			node := parsed.Block(index)
			endOff := node.End
			startCount := len(out)

			b := &document.Block{ID: nextID(), Kind: "paragraph", Indent: indent}
			switch node.Kind {
			case parser.Paragraph, parser.Heading:

				in, raw := rescuedBlockInlines(parsed, index)
				if node.Kind == parser.Paragraph && context == "" {
					if img, ok := tryImportInlineImageBlock(in, explicitLeft); ok && indent == 0 {
						out = append(out, img)
						recordSpan(img, node.Start, node.End)
						if !forSearch && parent == 0 {
							topSpans = append(topSpans, rawSpan{img, node.Start, node.End})
						}
						continue
					}
				}
				b.Runs, b.Comments = importResolvedInlines(in, raw, document.Style{}, "\u2028")
				// ATX content omits trailing whitespace and optional closing hashes.
				// Keep the full source span, and restore only editable whitespace.
				if node.Kind == parser.Heading && text[node.Start] == '#' && parsed.LineCount(index) == 1 {
					line, offset := parsed.Line(index, 0)
					contentEnd := offset + len(line)
					endOff = contentEnd
					for endOff < len(text) && text[endOff] != '\r' && text[endOff] != '\n' {
						endOff++
					}
					suffix := text[contentEnd:endOff]
					if line != "" && strings.Trim(suffix, " \t") == "" {
						raw += suffix
					}
				}
				// The inline parser trims a block's last line. Interior hard and
				// soft breaks have already been interpreted in the runs above.
				if tail := raw[len(strings.TrimRight(raw, " \t")):]; tail != "" {
					b.Runs = document.Compact(append(b.Runs, document.Run{Text: tail}))
				}
				if context != "" && (parsed.Block(parent).Kind != parser.Item || index == parent+1) {
					b.Kind = context
				}
				if node.Kind == parser.Heading {
					b.Kind, b.Level = "heading", node.Level
				}
				if len(in) > 0 && in[0].Kind == parser.Image && in[0].Next == len(in) && validImportedImageSrc(in[0].Dest) {

					b.Kind, b.URL = "image", strings.TrimSpace(in[0].Dest)

					b.Runs = []document.Run{{Text: parser.PlainText(in[1:])}}
					b.Comments = nil
				}
			case parser.Quote:
				children := blocks(index, "paragraph", indent)
				{
					children = quotedBlocks(children, b.ID, indent)
				}
				resolvedEnd, spanOK := resolveContainerSpanEnd(parsed, index, node.End)
				if blockSpans != nil {
					for _, child := range children {
						if sp, ok := blockSpans[child]; ok {
							sp[0] = expandQuoteLineStart(text, node.Start, sp[0])
							blockSpans[child] = sp
						} else if spanOK {
							recordSpan(child, node.Start, resolvedEnd)
						}
					}
				}
				out = append(out, children...)
				if !forSearch && parent == 0 && spanOK {
					for k := startCount; k < len(out); k++ {
						s, e := -1, -1
						if k == startCount {
							s = node.Start
						}
						if k == len(out)-1 {
							e = resolvedEnd
						}
						topSpans = append(topSpans, rawSpan{out[k], s, e})
					}
				}
				continue
			case parser.List:
				kind := "bullet"
				if node.Ordered {
					kind = "numbered"
				}
				listResolvedEnd, listSpanOK := resolveContainerSpanEnd(parsed, index, node.End)
				segStartIdx := startCount
				segStartOff := node.Start
				prevItemEnd := -1
				emitListSeg := func(endOff int) {
					if forSearch || parent != 0 || !listSpanOK || len(out) <= segStartIdx || endOff < segStartOff {
						return
					}
					for k := segStartIdx; k < len(out); k++ {
						s, e := -1, -1
						if k == segStartIdx {
							s = segStartOff
						}
						if k == len(out)-1 {
							e = endOff
						}
						topSpans = append(topSpans, rawSpan{out[k], s, e})
					}
				}
				firstItem := true
				for item := range parsed.Children(index) {
					it := parsed.Block(item)
					itemEnd, itemSpanOK := resolveContainerSpanEnd(parsed, item, it.End)
					if !forSearch && parent == 0 && listSpanOK && prevItemEnd >= 0 && it.Start >= prevItemEnd && len(out) > segStartIdx {
						gap := text[prevItemEnd:it.Start]
						if nl, ok := countWhitespaceNewlines(gap); ok && nl >= 3 {
							emitListSeg(prevItemEnd)
							count := clampBlankCount(nl - 2)
							var blankOffs []int
							if blockSpans != nil {
								blankOffs = blankLineByteOffsets(text, prevItemEnd, it.Start, 2, count)
							}
							for bi := range count {
								blank := &document.Block{ID: nextID(), Kind: "paragraph", Runs: []document.Run{{Text: ""}}}
								out = append(out, blank)
								if bi < len(blankOffs) {
									recordSpan(blank, blankOffs[bi], blankOffs[bi])
								}
							}
							segStartIdx = len(out)
							segStartOff = it.Start
						}
					}
					itemKind := kind
					if it.Task != parser.NoTask {
						itemKind = "task"
					}
					depth := indent
					if parsed.Block(parent).Kind == parser.Item {
						depth++
					}
					d := min(12, depth)

					children := blocks(item, itemKind, d)
					if len(children) == 0 {
						marker := &document.Block{ID: nextID(), Kind: itemKind, Indent: d}
						recordSpan(marker, it.Start, itemEnd)
						children = []*document.Block{marker}
					}
					if len(children) > 0 && children[0].Kind == "blockquote" {
						// A quote opening an item still needs the outer list marker.
						marker := &document.Block{ID: nextID(), Kind: itemKind, Indent: d}
						recordSpan(marker, it.Start, parsed.Block(item+1).Start)
						children = slices.Insert(children, 0, marker)
					}
					if blockSpans != nil && len(children) > 0 {
						if sp, ok := blockSpans[children[0]]; ok {
							if it.Start <= sp[0] && it.Start >= 0 && sp[0] <= len(text) && !strings.ContainsRune(text[it.Start:sp[0]], '\n') {
								sp[0] = it.Start
								blockSpans[children[0]] = sp
							}
						} else {
							recordSpan(children[0], it.Start, itemEnd)
						}
					}
					if len(children) > 0 {
						for _, child := range children[1:] {
							if child.Indent != d {
								continue
							}
							if child.Kind == "math" || child.Kind == "paragraph" || child.Kind == "blockquote" {
								child.Indent = min(12, d+1)
							}
						}
					}
					// The parser treats a task without a label as a plain bullet.
					if itemKind == "bullet" && children[0].Kind == "bullet" && itemEnd >= it.Start && itemEnd <= len(text) {
						raw := strings.TrimSpace(text[it.Start:itemEnd])
						if len(raw) == 5 && strings.ContainsAny(raw[:1], "-+*") && raw[1] == ' ' && (raw[2:] == "[ ]" || strings.EqualFold(raw[2:], "[x]")) {
							children[0].Kind = "task"
							children[0].Runs = nil
							children[0].Checked = raw[3] != ' '
						}
					}
					for _, child := range children {
						if it.Task != parser.NoTask && child.Kind == "task" && child.Indent == d {
							child.Checked = it.Task == parser.Checked
						}
					}
					if node.Ordered && len(children) > 0 && children[0].Kind == "numbered" && children[0].Indent == d {
						switch {
						case it.Number > 1 && (firstItem || !hasAdjacentNumberedItem(out, d)):
							// Keep the written start when the flattened list has a break.
							children[0].Start = min(it.Number, 999999)
						case firstItem && hasAdjacentNumberedItem(out, d):
							children[0].Start = 1
						}
					}
					firstItem = false
					out = append(out, children...)
					if !forSearch && parent == 0 && itemSpanOK && len(children) > 0 && itemEnd >= it.Start && itemEnd <= len(text) {
						rawItem := strings.TrimRight(text[it.Start:itemEnd], "\r\n")
						if rawItem != "" {
							prevItemEnd = it.Start + len(rawItem)
						} else {
							prevItemEnd = -1
						}
					} else {
						prevItemEnd = -1
					}
				}

				emitListSeg(listResolvedEnd)
				continue
			case parser.FootnoteDefinition:
				b.Kind, b.NoteLabel = "footnote", node.Label()
				u16Len := 0
				for i, child := range blocks(index, "", 0) {
					if i > 0 {
						b.Runs = append(b.Runs, document.Run{Text: "\u2028"})
						u16Len++
					}
					if len(child.Comments) > 0 {
						b.Comments = document.MergeComments(b.Comments, u16Len, child.Comments)
					}
					b.Runs = append(b.Runs, child.Runs...)
					u16Len += runsU16Len(child.Runs)
				}
			case parser.CodeBlock:
				b.Kind, b.Language = "code", node.Language()
				b.Runs = []document.Run{{Text: strings.TrimSuffix(parsed.Lines(index), "\n")}}
			case parser.ThematicBreak:
				b.Kind = "rule"
				b.Runs = []document.Run{{Text: ""}}
			case parser.Table:
				b.Kind, b.Runs = "table", nil
				for row := range parsed.Children(index) {
					tr := &document.Block{ID: nextID(), Kind: "row"}
					if blockSpans != nil {
						rn := parsed.Block(row)
						rEnd := rn.End
						if rEnd > rn.Start && rEnd <= len(text) && text[rEnd-1] != '\n' {
							for rEnd < len(text) && text[rEnd] != '\n' && text[rEnd] != '\r' {
								rEnd++
							}
						}
						recordSpan(tr, rn.Start, rEnd)
					}
					col := 0
					for cell := range parsed.Children(row) {
						runs, comments := importBlockInlines(parsed, cell, document.Style{}, "\n")
						td := &document.Block{
							ID:       nextID(),
							Kind:     "cell",
							Runs:     runs,
							Comments: comments,
						}
						if col < len(node.Align) {
							switch node.Align[col] {
							case parser.AlignCenter:
								td.Align = "center"
							case parser.AlignRight:
								td.Align = "right"
							}
						}
						if blockSpans != nil {
							cn := parsed.Block(cell)
							recordSpan(td, cn.Start, cn.End)
						}
						tr.Children = append(tr.Children, td)
						col++
					}
					b.Children = append(b.Children, tr)
				}
			case parser.MathBlock:
				if parsed.Block(parent).Kind == parser.Item && index == parent+1 {
					// The marker needs its own block when the formula opens the item.
					marker := &document.Block{ID: nextID(), Kind: context, Indent: indent}
					out = append(out, marker)
					recordSpan(marker, parsed.Block(parent).Start, node.Start)
				}
				b.Kind = "math"
				b.Runs = []document.Run{{Text: strings.TrimSpace(parsed.Lines(index))}}
			default:
				raw := NormalizeLineEndings(text[node.Start:node.End], LineEndingLF)
				if para, ok := tryImportLeadingCommentParagraph(strings.TrimSpace(raw), indent); ok {
					// CommonMark splits a line-leading comment into an HTML block.
					// Rejoin it only across an explicit hard break in this paragraph.
					if parent == 0 && len(out) > 0 && (strings.HasSuffix(text[:node.Start], "  \r\n") || strings.HasSuffix(text[:node.Start], "  \n")) {
						prev := out[len(out)-1]
						if prev.Kind == "paragraph" {
							if strings.HasSuffix(prev.Text(), "  ") {
								prev.Runs = document.SliceRuns(prev.Runs, 0, document.Len(prev.Text())-2)
							}
							prev.Comments = document.MergeComments(prev.Comments, document.Len(prev.Text())+1, para.Comments)
							prev.Runs = document.Compact(append(append(prev.Runs, document.Run{Text: "\u2028"}), para.Runs...))
							if n := len(topSpans); n > 0 && topSpans[n-1].block == prev {
								topSpans[n-1].end = node.End
							}
							if sp, ok := blockSpans[prev]; ok {
								recordSpan(prev, sp[0], node.End)
							}
							continue
						}
					}
					b = para
					if context != "" {
						b.Kind = context
					}
					break
				}
				switch strings.ToLower(strings.TrimSpace(raw)) {
				case "<br>", "<br/>", "<br />":
					b.Kind = "paragraph"
					b.RawSpacer = true
				default:
					b.Kind = "raw"
					b.Runs = []document.Run{{Text: raw}}
				}
			}
			out = append(out, b)
			if (!forSearch && parent == 0) || blockSpans != nil {
				includeSpan := true
				switch node.Kind {
				case parser.Heading:
					if node.Start < len(text) && text[node.Start] != '#' {
						endOff = extendSetextUnderline(text, endOff)
					}
				case parser.MathBlock:
					includeSpan = !node.Open
				case parser.CodeBlock:
					if node.Fenced && node.Open {
						includeSpan = false
					}
				case parser.Table:
					// mygo's parser.Table End can stop before the trailing " |" on the last row.
					if endOff > node.Start && endOff <= len(text) && text[endOff-1] != '\n' {
						for endOff < len(text) && text[endOff] != '\n' && text[endOff] != '\r' {
							endOff++
						}
					}
				}
				if blockSpans != nil {
					recordSpan(b, node.Start, endOff)
				}
				if !forSearch && parent == 0 && includeSpan {
					topSpans = append(topSpans, rawSpan{b, node.Start, endOff})
				}
			}
		}
		return out
	}

	rawBlocks := blocks(0, "", 0)
	structured, chunks := buildStructuredBlocks(rawBlocks, topSpans, text, forSearch, explicitLeft, blockSpans)
	result.Blocks = structured
	if len(result.Blocks) == 0 {
		if !forSearch {
			if nl, ok := countWhitespaceNewlines(text); ok && nl >= 3 {
				count := clampBlankCount(nl - 1)
				var blankOffs []int
				if blockSpans != nil {
					blankOffs = blankLineByteOffsets(text, 0, len(text), 0, count)
				}
				result.Blocks = make([]*document.Block, count)
				for i := range count {
					result.Blocks[i] = document.NewBlock("paragraph", "")
					if i < len(blankOffs) {
						recordSpan(result.Blocks[i], blankOffs[i], blankOffs[i])
					}
				}
			}
		}
		if len(result.Blocks) == 0 {
			fallback := document.NewBlock("paragraph", NormalizeLineEndings(strings.TrimRight(text, "\r\n"), LineEndingLF))
			result.Blocks = []*document.Block{fallback}
			recordSpan(fallback, 0, len(text))
		}
		chunks = nil
	}
	if blockSpans != nil && bodyOffset > 0 {
		for blk, sp := range blockSpans {
			blockSpans[blk] = [2]int{sp[0] + bodyOffset, sp[1] + bodyOffset}
		}
	}
	return parsedMarkdown{doc: result, rawFrontmatter: rawFM, bodyOffset: bodyOffset, chunks: chunks, blockSpans: blockSpans}
}

// countWhitespaceNewlines reports whether s consists exclusively of ASCII
// spaces, tabs, and line breaks, returning the number of line breaks (\n or
// \r\n counted as one).
func countWhitespaceNewlines(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r':
		case '\n':
			n++
		default:
			return 0, false
		}
	}
	return n, true
}

func trimmedSpanEnd(text string, start, end int) int {
	if end < 0 || end > len(text) {
		return -1
	}
	if start < 0 {
		start = 0
	}
	if end < start {
		return -1
	}
	raw := strings.TrimRight(text[start:end], "\r\n")
	return start + len(raw)
}

func insertBlankParagraphsBetween(blocks []*document.Block, spanStart, spanEnd map[*document.Block]int, text string, indent int, blockSpans map[*document.Block][2]int) []*document.Block {
	if spanStart == nil || len(blocks) < 2 {
		return blocks
	}
	var out []*document.Block
	prevEnd := -1
	prevGroupEndOut := -1
	for i := 0; i < len(blocks); {
		s, hasStart := spanStart[blocks[i]]
		if !hasStart || s < 0 {
			out = append(out, blocks[i])
			i++
			continue
		}
		j := i
		e := spanEnd[blocks[i]]
		for e < 0 && j+1 < len(blocks) {
			j++
			e = spanEnd[blocks[j]]
		}

		if e >= s && e <= len(text) {
			raw := strings.TrimRight(text[s:e], "\r\n")
			if raw != "" {
				if prevEnd >= 0 && prevGroupEndOut == len(out) && s >= prevEnd {
					gap := text[prevEnd:s]
					if nl, ok := countWhitespaceNewlines(gap); ok && nl >= 3 {
						count := clampBlankCount(nl - 2)
						var blankOffs []int
						if blockSpans != nil {
							blankOffs = blankLineByteOffsets(text, prevEnd, s, 2, count)
						}
						for bi := range count {
							p := document.NewBlock("paragraph", "")
							p.Indent = indent
							out = append(out, p)
							if bi < len(blankOffs) {
								blockSpans[p] = [2]int{blankOffs[bi], blankOffs[bi]}
							}
						}
					}
				}
				out = append(out, blocks[i:j+1]...)
				prevEnd = s + len(raw)
				prevGroupEndOut = len(out)
				i = j + 1
				continue
			}
		}
		out = append(out, blocks[i:j+1]...)
		i = j + 1
	}
	return out
}

// buildStructuredBlocks resolves multi-block HTML wrappers (columns, details,
// aligned containers), restores explicit extra blank lines (N >= 3 newlines ->
// N - 2 empty paragraphs), and tracks source byte ranges for top-level chunks.
func buildStructuredBlocks(blocks []*document.Block, spans []rawSpan, text string, forSearch bool, explicitLeft map[*document.Block]bool, blockSpans map[*document.Block][2]int) ([]*document.Block, []importedChunk) {
	var spanStart, spanEnd map[*document.Block]int
	if !forSearch {
		spanStart = make(map[*document.Block]int, len(spans))
		spanEnd = make(map[*document.Block]int, len(spans))
		for _, s := range spans {
			spanStart[s.block] = s.start
			spanEnd[s.block] = s.end
		}
	}

	if forSearch {
		return blocks, nil
	}
	var outBlocks []*document.Block
	var chunks []importedChunk
	prevEnd, prevChunkEndOut := -1, -1
	sawFirstChunk := false
	for i := 0; i < len(blocks); {
		s, ok := spanStart[blocks[i]]
		if !ok || s < 0 {
			outBlocks = append(outBlocks, blocks[i])
			i++
			continue
		}
		j := i
		e := spanEnd[blocks[i]]
		for e < 0 && j+1 < len(blocks) {
			j++
			e = spanEnd[blocks[j]]
		}

		if e >= s && e <= len(text) {
			raw := strings.TrimRight(text[s:e], "\r\n")
			if raw != "" {
				var sepBefore string
				if !sawFirstChunk {
					sawFirstChunk = true
					if len(outBlocks) == 0 && s > 0 {
						if nl, ok := countWhitespaceNewlines(text[:s]); ok && nl > 0 {
							count := clampBlankCount(nl)
							var blankOffs []int
							if blockSpans != nil {
								blankOffs = blankLineByteOffsets(text, 0, s, 0, count)
							}
							for bi := range count {
								idx := len(outBlocks)
								p := document.NewBlock("paragraph", "")
								outBlocks = append(outBlocks, p)
								if bi < len(blankOffs) {
									blockSpans[p] = [2]int{blankOffs[bi], blankOffs[bi]}
								}
								chunks = append(chunks, importedChunk{from: idx, to: idx + 1, isEmptyPara: true})
							}
						}
					}
				} else if prevEnd >= 0 && prevChunkEndOut == len(outBlocks) && s >= prevEnd {
					gap := text[prevEnd:s]
					if nl, ok := countWhitespaceNewlines(gap); ok && nl > 0 {
						if nl >= 3 {
							count := clampBlankCount(nl - 2)
							var blankOffs []int
							if blockSpans != nil {
								blankOffs = blankLineByteOffsets(text, prevEnd, s, 2, count)
							}
							for bi := range count {
								idx := len(outBlocks)
								p := document.NewBlock("paragraph", "")
								outBlocks = append(outBlocks, p)
								if bi < len(blankOffs) {
									blockSpans[p] = [2]int{blankOffs[bi], blankOffs[bi]}
								}
								chunks = append(chunks, importedChunk{from: idx, to: idx + 1, isEmptyPara: true})
							}
						} else {
							sepBefore = NormalizeLineEndings(gap, LineEndingLF)
						}
					}
				}
				fromIdx := len(outBlocks)
				outBlocks = append(outBlocks, blocks[i:j+1]...)
				toIdx := len(outBlocks)
				if toIdx-fromIdx == 1 && isPlainEmptyParagraph(outBlocks[fromIdx]) {
					outBlocks[fromIdx].RawSpacer = true
				}
				chunks = append(chunks, importedChunk{from: fromIdx, to: toIdx, raw: raw, sepBefore: sepBefore})
				prevEnd = s + len(raw)
				prevChunkEndOut = toIdx
				i = j + 1
				continue
			}
		}
		outBlocks = append(outBlocks, blocks[i:j+1]...)
		i = j + 1
	}
	// Preserve explicit extra trailing blank lines at EOF (N >= 3 -> N - 2),
	// leaving standard single \n and \n\n (including "# Title\n\n") untouched.
	if prevEnd >= 0 && prevEnd < len(text) && prevChunkEndOut == len(outBlocks) {
		if nl, ok := countWhitespaceNewlines(text[prevEnd:]); ok && nl >= 3 {
			count := clampBlankCount(nl - 2)
			var blankOffs []int
			if blockSpans != nil {
				blankOffs = blankLineByteOffsets(text, prevEnd, len(text), 2, count)
			}
			for bi := range count {
				p := document.NewBlock("paragraph", "")
				outBlocks = append(outBlocks, p)
				if bi < len(blankOffs) {
					blockSpans[p] = [2]int{blankOffs[bi], blankOffs[bi]}
				}
			}
		}
	}
	return outBlocks, chunks
}

func splitFrontmatter(source string) (string, string) {
	if strings.HasPrefix(source, "---\n") || strings.HasPrefix(source, "---\r\n") {
		end := strings.IndexByte(source, '\n') + 1
		for _, line := range strings.SplitAfter(source[end:], "\n") {
			end += len(line)
			if s := strings.TrimSpace(line); s == "---" || s == "..." {
				if strings.HasPrefix(source[end:], "\r\n") {
					end += 2
				} else if strings.HasPrefix(source[end:], "\n") {
					end++
				}
				return source[end:], source[:end]
			}
		}
	}
	return source, ""
}
func exportFrontmatter(doc *document.Document) string { return doc.Frontmatter }
func tryImportInlineImageBlock(in []parser.Inline, explicitLeft map[*document.Block]bool) (*document.Block, bool) {
	if len(in) == 0 {
		return nil, false
	}
	if in[0].Kind == parser.HTML && in[0].Next == len(in) {
		if b, ok := parseSingleImgTag(in[0].Text, ""); ok {
			if b.Align == "left" && explicitLeft != nil {
				explicitLeft[b] = true
			}
			return b, true
		}
	}
	if img, align, end, ok := matchInlinePictureSequence(in, 0, len(in)); ok && end == len(in) {
		b := inlineImageToBlock(img, align, "")
		if b.Align == "left" && explicitLeft != nil {
			explicitLeft[b] = true
		}
		return b, true
	}
	return nil, false
}

func inlineImageToBlock(img document.InlineImage, imgAlign, containerAlign string) *document.Block {
	b := document.NewBlock("image", img.Alt)
	b.URL = img.URL

	if containerAlign != "" {
		b.Align = containerAlign
	} else if imgAlign != "" {
		b.Align = imgAlign
	}
	return b
}

func overlapsProtectedInline(in []parser.Inline, start, end int) bool {
	for _, item := range in {
		switch item.Kind {
		case parser.Code, parser.Math, parser.HTML:
			if item.End > start && item.Start < end {
				return true
			}
		}
	}
	return false
}

// hasHTMLTagPrefix skips parsing only for non-matches. Even a matching prefix
// (e.g. "<picture-frame>" for "<picture") still needs full HTML validation.
func hasHTMLTagPrefix(raw, prefix string) bool {
	return len(raw) >= len(prefix) && strings.EqualFold(raw[:len(prefix)], prefix)
}

func parseSingleImgTag(raw, align string) (*document.Block, bool) {
	img, imgAlign, ok := parseInlineImgHTMLToken(raw)
	if !ok {
		return nil, false
	}
	return inlineImageToBlock(img, imgAlign, align), true
}

func parseInlineImgHTMLToken(raw string) (document.InlineImage, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !hasHTMLTagPrefix(trimmed, "<img") {
		return document.InlineImage{}, "", false
	}
	ctx := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(trimmed), ctx)
	if err != nil || len(nodes) != 1 || nodes[0].Type != xhtml.ElementNode || nodes[0].DataAtom != atom.Img {
		return document.InlineImage{}, "", false
	}
	return parseHTMLInlineImage(nodes[0])
}

func parseSinglePictureTag(raw, align string) (*document.Block, bool) {
	trimmed := strings.TrimSpace(raw)
	if !hasHTMLTagPrefix(trimmed, "<picture") {
		return nil, false
	}
	ctx := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(trimmed), ctx)
	if err != nil || len(nodes) != 1 || nodes[0].Type != xhtml.ElementNode || nodes[0].DataAtom != atom.Picture {
		return nil, false
	}
	img, imgAlign, ok := parsePictureInlineImage(nodes[0])
	if !ok {
		return nil, false
	}
	return inlineImageToBlock(img, imgAlign, align), true
}

func hasInlineImageDescendant(n *xhtml.Node) bool {
	if n == nil {
		return false
	}
	if n.Type == xhtml.ElementNode && (n.DataAtom == atom.Img || n.DataAtom == atom.Picture) {
		return true
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if hasInlineImageDescendant(c) {
			return true
		}
	}
	return false
}

// tryImportLeadingImgHTMLBlock handles CommonMark type-7 HTML blocks opened by
// a single <img> tag on line 1 followed immediately (no blank line) by prose or
// more images, such as MDZip's floated `<img align="right">\nParagraph` or
// consecutive `<img ...>\n<img ...>` lines.
type runAccumulator struct {
	runs   []document.Run
	has    bool
	style  document.Style
	buf    strings.Builder
	u16Len int
}

func (a *runAccumulator) add(text string, style document.Style) {
	if text == "" {
		return
	}
	a.u16Len += document.Len(text)
	if !a.has {
		a.has = true
		a.style = style
		a.buf.WriteString(text)
		return
	}
	if a.style == style {
		a.buf.WriteString(text)
		return
	}
	a.runs = append(a.runs, document.Run{Text: a.buf.String(), Style: a.style})
	a.buf.Reset()
	a.style = style
	a.buf.WriteString(text)
}

func (a *runAccumulator) addImage(img document.InlineImage, style document.Style) {
	if img.URL == "" {
		return
	}
	if a.has {
		a.runs = append(a.runs, document.Run{Text: a.buf.String(), Style: a.style})
		a.has = false
		a.buf.Reset()
	}
	a.runs = append(a.runs, document.InlineImageRun(img, style))
	a.u16Len += document.Len(document.InlineImagePlaceholder)
}

func (a *runAccumulator) lastIsImage() bool {
	return !a.has && len(a.runs) > 0 && a.runs[len(a.runs)-1].IsImage()
}

func (a *runAccumulator) finish() []document.Run {
	if a.has {
		a.runs = append(a.runs, document.Run{Text: a.buf.String(), Style: a.style})
		a.has = false
		a.buf.Reset()
	}
	if len(a.runs) == 0 {
		return nil
	}
	return slices.Clip(a.runs)
}

func importRuns(in []parser.Inline, base document.Style) []document.Run {
	runs, _ := importRunsAndComments(in, base)
	return runs
}

func importRunsAndComments(in []parser.Inline, base document.Style) ([]document.Run, []document.InlineComment) {
	return importRunsAndCommentsWithBreak(in, base, "\u2028")
}

func needsDollarMathRescue(in []parser.Inline) bool {
	for _, node := range in {
		if node.Kind == parser.Text && strings.ContainsRune(node.Text, '$') {
			return true
		}
		if node.Kind == parser.Math && strings.ContainsRune(node.Text, '\n') {
			return true
		}
	}
	return false
}

func countLinksAndImages(in []parser.Inline) int {
	n := 0
	for _, node := range in {
		if node.Kind == parser.Link || node.Kind == parser.Image {
			n++
		}
	}
	return n
}

func blockInlineSource(parsed *parser.Document, index int) string {
	var raw string
	if parsed.LineCount(index) == 1 {
		raw, _ = parsed.Line(index, 0)
	} else {
		raw = strings.TrimSuffix(parsed.Lines(index), "\n")
	}
	if parsed.Block(index).Kind == parser.TableCell && strings.Contains(raw, `\|`) {
		raw = strings.ReplaceAll(raw, `\|`, "|")
	}
	return raw
}

func stripSyntheticSpanPrefix(in []parser.Inline) []parser.Inline {
	if len(in) >= 2 &&
		in[0].Kind == parser.HTML && in[0].Text == "<span>" && in[0].Next == 1 &&
		in[1].Kind == parser.HTML && in[1].Text == "</span>" && in[1].Next == 2 {
		out := make([]parser.Inline, len(in)-2)
		for i := range out {
			item := in[i+2]
			if item.Next >= 2 {
				item.Next -= 2
			}
			out[i] = item
		}
		return out
	}
	return in
}

func reparseBlockInlineSource(raw string, baseline []parser.Inline) ([]parser.Inline, bool) {
	sub := parser.New(arcmdMarkdownExtensions)
	sub.Set("<span></span>" + raw)
	paraIdx := -1
	count := 0
	for idx := range sub.Children(0) {
		count++
		if sub.Block(idx).Kind == parser.Paragraph {
			paraIdx = idx
		}
	}
	if count != 1 || paraIdx < 0 {
		return nil, false
	}
	subIn := stripSyntheticSpanPrefix(slices.Clone(sub.Inlines(paraIdx)))
	if countLinksAndImages(subIn) < countLinksAndImages(baseline) {
		return nil, false
	}
	return subIn, true
}

// rescuedBlockInlines returns the block's inline AST, rescuing local Markdown
// image destinations containing unescaped spaces or Windows backslash paths
// before CommonMark's strict link-destination rules drop or unescape them.
func rescuedBlockInlines(parsed *parser.Document, index int) ([]parser.Inline, string) {
	in := parsed.Inlines(index)
	raw, changed := rewriteImageDestinations(blockInlineSource(parsed, index))
	if changed {
		if subIn, ok := reparseBlockInlineSource(raw, in); ok {
			return subIn, raw
		}
	}
	return in, raw
}

func isRescuableLocalMediaDest(dest string) bool {
	trimmed := strings.TrimSpace(dest)
	if trimmed == "" || strings.ContainsAny(trimmed, "<>\r\n\x00") || strings.Contains(trimmed, "](") {
		return false
	}
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, `\\`) {
		return false
	}
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return false
	}
	if !validImportedImageSrc(trimmed) {
		return false
	}
	if strings.HasPrefix(trimmed, "/") || isWindowsDrivePath(trimmed) || strings.HasPrefix(low, "file:") {
		return isImageFileExt(trimmed)
	}
	return isImageFileExt(trimmed)
}

func scanMarkdownBracketSpan(s string, start int) (int, bool) {
	if start >= len(s) || s[start] != '[' {
		return 0, false
	}
	depth := 1
	for i := start + 1; i < len(s); {
		switch s[i] {
		case '\\':
			if i+1 < len(s) && isMarkdownASCIIPunct(s[i+1]) {
				i += 2
				continue
			}
			i++
		case '`':
			end, _ := scanMarkdownBackticks(s, i)
			i = end
		case '<':
			if end, ok := scanMarkdownAngleSpan(s, i); ok {
				i = end
				continue
			}
			i++
		case '[':
			depth++
			i++
		case ']':
			depth--
			if depth == 0 {
				return i, true
			}
			i++
		case '\n':
			if i+1 < len(s) && s[i+1] == '\n' {
				return 0, false
			}
			i++
		default:
			i++
		}
	}
	return 0, false
}

func scanMarkdownImageParen(s string, openParen int) (int, bool) {
	if openParen >= len(s) || s[openParen] != '(' {
		return 0, false
	}
	depth := 1
	var quote byte
	for i := openParen + 1; i < len(s); {
		ch := s[i]
		if ch == '\n' || ch == '\r' {
			return 0, false
		}
		if quote != 0 {
			if ch == '\\' && i+1 < len(s) && isMarkdownASCIIPunct(s[i+1]) {
				i += 2
				continue
			}
			if ch == quote {
				quote = 0
			}
			i++
			continue
		}
		switch ch {
		case '"', '\'':
			if i > openParen+1 && (s[i-1] == ' ' || s[i-1] == '\t') {
				quote = ch
			}
		case '(':
			depth++
			if depth > 32 {
				return 0, false
			}
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
		i++
	}
	return 0, false
}

func splitTrailingMarkdownImageTitle(inner string) (dest, title string) {
	n := len(inner)
	if n < 3 {
		return inner, ""
	}
	q := inner[n-1]
	if q != '"' && q != '\'' {
		return inner, ""
	}
	for i := n - 2; i >= 1; i-- {
		if inner[i] != q {
			continue
		}
		// Ensure this quote is not backslash-escaped.
		bs := 0
		for k := i - 1; k >= 0 && inner[k] == '\\'; k-- {
			bs++
		}
		if bs%2 == 1 {
			continue
		}
		if inner[i-1] != ' ' && inner[i-1] != '\t' {
			return inner, ""
		}
		cand := strings.TrimRight(inner[:i], " \t")
		if cand != "" && isRescuableLocalMediaDest(cand) {
			return cand, " " + inner[i:]
		}
		return inner, ""
	}
	return inner, ""
}

// rewriteImageDestinations wraps local Markdown image destinations containing
// unescaped spaces (e.g. ![alt](/Users/x/中文 - 图.png)) or Windows backslash
// paths (e.g. ![alt](C:\dir\-图.png)) in CommonMark <...> syntax for re-parsing
// without altering the stored ImportSource.
func rewriteImageDestinations(raw string) (string, bool) {
	if !strings.Contains(raw, "![") || !strings.Contains(raw, "](") {
		return raw, false
	}
	var out strings.Builder
	changed := false
	last := 0
	for i := 0; i < len(raw); {
		switch raw[i] {
		case '\\':
			if i+1 < len(raw) && (raw[i+1] == '(' || raw[i+1] == '[') {
				endDelim := `\)`
				if raw[i+1] == '[' {
					endDelim = `\]`
				}
				if k := strings.Index(raw[i+2:], endDelim); k > 0 {
					i = i + 2 + k + 2
					continue
				}
			}
			if i+1 < len(raw) && isMarkdownASCIIPunct(raw[i+1]) {
				i += 2
				continue
			}
			i++
		case '`':
			end, _ := scanMarkdownBackticks(raw, i)
			i = end
		case '<':
			if end, ok := scanMarkdownAngleSpan(raw, i); ok {
				i = end
				continue
			}
			i++
		case '$':
			if strings.HasPrefix(raw[i:], "$$") {
				if k := strings.Index(raw[i+2:], "$$"); k >= 0 && strings.Trim(raw[i+2:i+2+k], " \t\n") != "" {
					i = i + 2 + k + 2
					continue
				}
			} else if z, ok := scanMarkdownInlineDollar(raw, i); ok {
				i = z + 1
				continue
			}
			i++
		case '!':
			if i+1 < len(raw) && raw[i+1] == '[' {
				if closeBracket, ok := scanMarkdownBracketSpan(raw, i+1); ok && closeBracket+1 < len(raw) && raw[closeBracket+1] == '(' {
					openParen := closeBracket + 1
					j := openParen + 1
					for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t') {
						j++
					}
					if j < len(raw) && raw[j] == '<' {
						// Preserve backslashes in angle-bracketed Windows drive paths (e.g. <C:\dir\-图.png>).
						if closeAngle := strings.IndexByte(raw[j+1:], '>'); closeAngle > 0 {
							angleEnd := j + 1 + closeAngle
							inner := raw[j+1 : angleEnd]
							if !strings.ContainsAny(inner, "<\r\n") && isWindowsImagePath(inner) && strings.ContainsRune(inner, '\\') {
								if !changed {
									out.Grow(len(raw) + 16)
									changed = true
								}
								out.WriteString(raw[last : j+1])
								out.WriteString(strings.ReplaceAll(inner, `\`, `\\`))
								out.WriteByte('>')
								last = angleEnd + 1
								i = angleEnd + 1
								continue
							}
						}
					} else if closeParen, ok := scanMarkdownImageParen(raw, openParen); ok {
						rawInner := strings.TrimRight(raw[j:closeParen], " \t")
						destPart, titlePart := splitTrailingMarkdownImageTitle(rawInner)
						needsSpaceWrap := strings.ContainsAny(destPart, " \t")
						needsWinEscape := isWindowsDrivePath(destPart) && strings.ContainsRune(destPart, '\\')
						if (needsSpaceWrap || needsWinEscape) && isRescuableLocalMediaDest(destPart) {
							escaped := destPart
							if isWindowsDrivePath(destPart) {
								escaped = strings.ReplaceAll(destPart, `\`, `\\`)
							}
							if !changed {
								out.Grow(len(raw) + 16)
								changed = true
							}
							out.WriteString(raw[last : openParen+1])
							out.WriteByte('<')
							out.WriteString(escaped)
							out.WriteByte('>')
							out.WriteString(titlePart)
							out.WriteByte(')')
							last = closeParen + 1
							i = closeParen + 1
							continue
						}
					}
				}
			}
			i++
		default:
			i++
		}
	}
	if !changed {
		return raw, false
	}
	out.WriteString(raw[last:])
	return out.String(), true
}

// importBlockInlines imports a block's inline AST after local image and math rescue.
func importBlockInlines(parsed *parser.Document, index int, base document.Style, hardBreak string) ([]document.Run, []document.InlineComment) {
	in, raw := rescuedBlockInlines(parsed, index)
	return importResolvedInlines(in, raw, base, hardBreak)
}

// importResolvedInlines reconciles the already rescued AST and source with
// ArcMD's single-dollar math rules, including digit-starting formulas.
func importResolvedInlines(in []parser.Inline, raw string, base document.Style, hardBreak string) ([]document.Run, []document.InlineComment) {
	if !needsDollarMathRescue(in) || !strings.ContainsRune(raw, '$') {
		return importRunsAndCommentsWithBreak(in, base, hardBreak)
	}
	rewritten, tag, formulas := rewriteInlineDollarMath(raw)
	if rewritten == raw {
		return importRunsAndCommentsWithBreak(in, base, hardBreak)
	}
	subIn, ok := reparseBlockInlineSource(rewritten, in)
	if !ok {
		return importRunsAndCommentsWithBreak(in, base, hardBreak)
	}
	for i := range subIn {
		if subIn[i].Kind == parser.Math && strings.HasPrefix(subIn[i].Text, tag) && strings.HasSuffix(subIn[i].Text, "X") {
			idStr := subIn[i].Text[len(tag) : len(subIn[i].Text)-1]
			if id, err := strconv.Atoi(idStr); err == nil && id >= 0 && id < len(formulas) {
				subIn[i].Text = formulas[id]
			}
		}
	}
	return importRunsAndCommentsWithBreak(subIn, base, hardBreak)
}

func isMarkdownASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

func scanMarkdownBackticks(s string, start int) (int, bool) {
	n := 0
	for start+n < len(s) && s[start+n] == '`' {
		n++
	}
	for j := start + n; j < len(s); {
		if s[j] != '`' {
			j++
			continue
		}
		m := 0
		for j+m < len(s) && s[j+m] == '`' {
			m++
		}
		if m == n {
			return j + m, true
		}
		j += m
	}
	return start + n, false
}

func scanMarkdownAngleSpan(s string, start int) (int, bool) {
	if start+2 >= len(s) || s[start] != '<' {
		return 0, false
	}
	if strings.HasPrefix(s[start:], "<!--") {
		if end := strings.Index(s[start+4:], "-->"); end >= 0 {
			return start + 4 + end + 3, true
		}
		return 0, false
	}
	c := s[start+1]
	isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	if !isAlpha && c != '/' && c != '?' && c != '!' {
		return 0, false
	}
	// Autolink: <scheme:...> or <user@host> without whitespace or nested '<'.
	if isAlpha {
		hasColonOrAt := false
		for j := start + 1; j < len(s); j++ {
			ch := s[j]
			if ch == '>' {
				if hasColonOrAt && j > start+2 {
					return j + 1, true
				}
				break
			}
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '<' {
				break
			}
			if ch == ':' || ch == '@' {
				hasColonOrAt = true
			}
		}
	}
	// HTML tag: <tag ...> or </tag>, disallowing unquoted '$' or '<'.
	var quote byte
	for j := start + 1; j < len(s); j++ {
		ch := s[j]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '>', '\n':
			if ch == '>' {
				return j + 1, true
			}
			return 0, false
		case '<', '$':
			return 0, false
		}
	}
	return 0, false
}

func scanMarkdownLinkDest(s string, start int) (int, bool) {
	if start+2 >= len(s) || s[start] != ']' || s[start+1] != '(' {
		return 0, false
	}
	j := start + 2
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) && s[j] == '\n' {
		j++
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
	}
	if j >= len(s) {
		return 0, false
	}
	if s[j] == '<' {
		j++
		for j < len(s) && s[j] != '>' {
			if s[j] == '\n' || s[j] == '<' {
				return 0, false
			}
			if s[j] == '\\' && j+1 < len(s) {
				j += 2
				continue
			}
			j++
		}
		if j >= len(s) {
			return 0, false
		}
		j++
	}
	depth := 1
	var quote byte
	for j < len(s) {
		ch := s[j]
		if ch == '\\' && j+1 < len(s) && isMarkdownASCIIPunct(s[j+1]) {
			j += 2
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else if ch == '\n' && j+1 < len(s) && s[j+1] == '\n' {
				return 0, false
			}
			j++
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j + 1, true
			}
		case '\n':
			if j+1 < len(s) && s[j+1] == '\n' {
				return 0, false
			}
		}
		j++
	}
	return 0, false
}

func scanMarkdownBareURL(s string, start int) (int, bool) {
	if start > 0 {
		pr, _ := utf8.DecodeLastRuneInString(s[:start])
		if unicode.IsLetter(pr) || unicode.IsDigit(pr) {
			return 0, false
		}
	}
	if !strings.HasPrefix(s[start:], "https://") && !strings.HasPrefix(s[start:], "http://") && !strings.HasPrefix(s[start:], "www.") {
		return 0, false
	}
	j := start
	for j < len(s) {
		r, n := utf8.DecodeRuneInString(s[j:])
		if unicode.IsSpace(r) || r == '<' || r == '>' || r == '"' || r == '\'' || r == ')' {
			break
		}
		j += n
	}
	return j, j > start
}

func scanMarkdownInlineDollar(s string, open int) (int, bool) {
	if open < 0 || open+1 >= len(s) || s[open] != '$' || s[open+1] == '$' || (open > 0 && s[open-1] == '$') {
		return 0, false
	}
	first, _ := utf8.DecodeRuneInString(s[open+1:])
	if unicode.IsSpace(first) {
		return 0, false
	}
	z := open + 1
	for z < len(s) && s[z] != '\n' {
		if s[z] == '\\' {
			_, rn := utf8.DecodeRuneInString(s[min(z+1, len(s)):])
			z += 1 + rn
			continue
		}
		if s[z] == '$' {
			break
		}
		z++
	}
	if z >= len(s) || s[z] != '$' || z == open+1 {
		return 0, false
	}
	last, _ := utf8.DecodeLastRuneInString(s[open+1 : z])
	if unicode.IsSpace(last) || z+1 < len(s) && (s[z+1] >= '0' && s[z+1] <= '9' || s[z+1] == '$') {
		return 0, false
	}
	return z, true
}

func rewriteInlineDollarMath(raw string) (rewritten, tag string, formulas []string) {
	tag = "ARCMDMATH"
	for strings.Contains(raw, tag) {
		tag += "X"
	}
	var out strings.Builder
	out.Grow(len(raw) + 16)
	for i := 0; i < len(raw); {
		switch raw[i] {
		case '\\':
			if i+1 < len(raw) && (raw[i+1] == '(' || raw[i+1] == '[') {
				endDelim := `\)`
				if raw[i+1] == '[' {
					endDelim = `\]`
				}
				if k := strings.Index(raw[i+2:], endDelim); k > 0 {
					end := i + 2 + k + 2
					out.WriteString(raw[i:end])
					i = end
					continue
				}
			}
			if i+1 < len(raw) && isMarkdownASCIIPunct(raw[i+1]) {
				out.WriteString(raw[i : i+2])
				i += 2
				continue
			}
			out.WriteByte('\\')
			i++
		case '`':
			end, _ := scanMarkdownBackticks(raw, i)
			out.WriteString(raw[i:end])
			i = end
		case '<':
			if end, ok := scanMarkdownAngleSpan(raw, i); ok {
				out.WriteString(raw[i:end])
				i = end
				continue
			}
			out.WriteByte('<')
			i++
		case ']':
			if end, ok := scanMarkdownLinkDest(raw, i); ok {
				out.WriteString(raw[i:end])
				i = end
				continue
			}
			out.WriteByte(']')
			i++
		case 'h', 'w':
			if end, ok := scanMarkdownBareURL(raw, i); ok {
				out.WriteString(raw[i:end])
				i = end
				continue
			}
			out.WriteByte(raw[i])
			i++
		case '$':
			if strings.HasPrefix(raw[i:], "$$") {
				if k := strings.Index(raw[i+2:], "$$"); k >= 0 && strings.Trim(raw[i+2:i+2+k], " \t\n") != "" {
					end := i + 2 + k + 2
					out.WriteString(raw[i:end])
					i = end
					continue
				}
				// Unmatched run of multiple '$': escape so mygo keeps them literal.
				for i < len(raw) && raw[i] == '$' {
					out.WriteString(`\$`)
					i++
				}
				continue
			}
			if z, ok := scanMarkdownInlineDollar(raw, i); ok {
				id := len(formulas)
				formulas = append(formulas, raw[i+1:z])
				out.WriteByte('$')
				out.WriteString(tag)
				out.WriteString(strconv.Itoa(id))
				out.WriteString("X$")
				i = z + 1
				continue
			}
			out.WriteString(`\$`)
			i++
		default:
			out.WriteByte(raw[i])
			i++
		}
	}
	return out.String(), tag, formulas
}

func addNoMathText(acc *runAccumulator, s string, style document.Style) {
	if !strings.ContainsRune(s, '$') {
		style.NoMath = false
		acc.add(s, style)
		return
	}
	plain := style
	plain.NoMath = false
	noMath := style
	noMath.NoMath = true
	pos := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '$' {
			if i > pos {
				acc.add(s[pos:i], plain)
			}
			acc.add("$", noMath)
			pos = i + 1
		}
	}
	if pos < len(s) {
		acc.add(s[pos:], plain)
	}
}

func isPictureOpenTag(raw string) bool {
	raw = strings.TrimSpace(raw)
	if !hasHTMLTagPrefix(raw, "<picture") {
		return false
	}
	z := xhtml.NewTokenizer(strings.NewReader(raw))
	return z.Next() == xhtml.StartTagToken && z.Token().DataAtom == atom.Picture
}

func isPictureCloseTag(raw string) bool {
	raw = strings.TrimSpace(raw)
	if !hasHTMLTagPrefix(raw, "</picture") {
		return false
	}
	z := xhtml.NewTokenizer(strings.NewReader(raw))
	return z.Next() == xhtml.EndTagToken && z.Token().DataAtom == atom.Picture
}

// matchInlinePictureSequence matches <picture>...</picture> spanning one or more
// inline parser nodes starting at in[start] and returns the resolved image and
// the exclusive end index.
func matchInlinePictureSequence(in []parser.Inline, start, stop int) (document.InlineImage, string, int, bool) {
	if start >= stop || in[start].Kind != parser.HTML || !isPictureOpenTag(in[start].Text) {
		return document.InlineImage{}, "", 0, false
	}
	var raw strings.Builder
	raw.WriteString(in[start].Text)
	for j := max(start+1, in[start].Next); j < stop; {
		n := in[j]
		next := min(stop, max(j+1, n.Next))
		switch n.Kind {
		case parser.HTML:
			raw.WriteString(n.Text)
			if isPictureCloseTag(n.Text) {
				ctx := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
				nodes, err := xhtml.ParseFragment(strings.NewReader(raw.String()), ctx)
				if err == nil && len(nodes) == 1 && nodes[0].Type == xhtml.ElementNode && nodes[0].DataAtom == atom.Picture {
					if img, align, ok := parsePictureInlineImage(nodes[0]); ok {
						return img, align, next, true
					}
				}
				return document.InlineImage{}, "", 0, false
			}
		case parser.SoftBreak:
			raw.WriteByte('\n')
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return document.InlineImage{}, "", 0, false
			}
			raw.WriteString(n.Text)
		default:
			return document.InlineImage{}, "", 0, false
		}
		j = next
	}
	return document.InlineImage{}, "", 0, false
}

// nextInlineIsImage reports whether the next meaningful inline token starting
// at in[start:stop] is an inline image (directly or wrapped in a link / HTML
// inline tag), used to collapse soft breaks between stacked badge lines into a
// horizontal space like CommonMark/GitHub rendering.
func nextInlineIsImage(in []parser.Inline, start, stop int) bool {
	for j := start; j < stop; {
		n := in[j]
		next := min(stop, max(j+1, n.Next))
		switch n.Kind {
		case parser.Image:
			return validImportedImageSrc(n.Dest)
		case parser.Link:
			return nextInlineIsImage(in, j+1, next)
		case parser.HTML:
			if _, _, ok := parseInlineImgHTMLToken(n.Text); ok {
				return true
			}
			if _, _, _, ok := matchInlinePictureSequence(in, j, stop); ok {
				return true
			}
			z := xhtml.NewTokenizer(strings.NewReader(strings.TrimSpace(n.Text)))
			tt := z.Next()
			if tt == xhtml.StartTagToken {
				switch z.Token().DataAtom {
				case atom.A, atom.Span, atom.Strong, atom.B, atom.Em, atom.I, atom.Sub, atom.Sup:
					j = next
					continue
				}
			}
			return false
		case parser.Text:
			if strings.TrimSpace(n.Text) == "" {
				j = next
				continue
			}
			return false
		default:
			return false
		}
	}
	return false
}

func importRunsAndCommentsWithBreak(in []parser.Inline, base document.Style, hardBreak string) ([]document.Run, []document.InlineComment) {
	if len(in) == 0 {
		return nil, nil
	}
	var acc runAccumulator
	acc.runs = make([]document.Run, 0, min(len(in), 8))
	var comments []document.InlineComment
	var walk func(int, int, document.Style)
	walk = func(start, stop int, initial document.Style) {
		style := initial
		var stack []htmlStyleFrame
		for i := start; i < stop; {
			node := in[i]
			end := min(stop, max(i+1, node.Next))
			if node.Kind == parser.HTML {
				if img, _, ok := parseInlineImgHTMLToken(node.Text); ok {
					acc.addImage(img, style)
					i = end
					continue
				}
				if img, _, picEnd, ok := matchInlinePictureSequence(in, i, stop); ok {
					acc.addImage(img, style)
					i = picEnd
					continue
				}
				if handled, emit, comment := applyInlineHTMLToken(node.Text, &stack, &style, hardBreak); handled {
					if comment != "" {
						comments = append(comments, document.InlineComment{Offset: acc.u16Len, Text: comment})
					}
					acc.add(emit, style)
					i = end
					continue
				}
				acc.add(node.Text, style)
				i = end
				continue
			}
			next := style
			switch node.Kind {
			case parser.Strong:
				next.Bold = true
			case parser.Emphasis:
				next.Italic = true
			case parser.Strikethrough:
				next.Strike = true
			case parser.Link:
				if safeLinkURL(node.Dest) {
					next.Link = strings.TrimSpace(node.Dest)
				}
			case parser.Code:
				next.Code = true

			}
			if end > i+1 && node.Kind != parser.Image {
				walk(i+1, end, next)
			} else if node.Kind == parser.Text && !next.Code {
				addNoMathText(&acc, node.Text, next)
			} else {
				text := node.Text
				switch node.Kind {
				case parser.LineBreak:
					text = hardBreak
				case parser.SoftBreak:
					if acc.lastIsImage() && nextInlineIsImage(in, end, stop) {
						text = " "
					} else {
						text = "\n"
					}
				case parser.FootnoteRef:
					text = "[^" + node.Text + "]"
				case parser.Math:
					body := strings.TrimSpace(strings.ReplaceAll(node.Text, "\n", " "))
					if body == "" {
						body = node.Text
					}
					text = "$" + body + "$"
				case parser.Image:
					if validImportedImageSrc(node.Dest) {
						alt := parser.PlainText(in[i+1 : end])
						acc.addImage(document.InlineImage{URL: node.Dest, Alt: alt}, next)
						i = end
						continue
					}
					text = "![" + parser.PlainText(in[i+1:end]) + "](" + node.Dest + ")"
				}
				acc.add(text, next)
			}
			i = end
		}
	}
	walk(0, len(in), base)
	return acc.finish(), comments
}

const maxCachedSourceBytes = 16 << 20

type cachedSourceParse struct {
	source  string
	parsed  parsedMarkdown
	buckets map[uint64][]int
}

var (
	parsedSourceMu    sync.Mutex
	parsedSourceCache [2]cachedSourceParse
)

func parseMarkdownForExport(source string) (parsedMarkdown, map[uint64][]int) {
	if len(source) <= maxCachedSourceBytes {
		parsedSourceMu.Lock()
		for i := range parsedSourceCache {
			if parsedSourceCache[i].source == source && parsedSourceCache[i].parsed.doc != nil {
				entry := parsedSourceCache[i]
				if i == 1 {
					parsedSourceCache[0], parsedSourceCache[1] = parsedSourceCache[1], parsedSourceCache[0]
				}
				parsedSourceMu.Unlock()
				return entry.parsed, entry.buckets
			}
		}
		parsedSourceMu.Unlock()
	}

	orig := parseMarkdownSource(source)
	buckets := buildChunkBuckets(orig)

	if len(source) <= maxCachedSourceBytes {
		parsedSourceMu.Lock()
		parsedSourceCache[1] = parsedSourceCache[0]
		parsedSourceCache[0] = cachedSourceParse{source: source, parsed: orig, buckets: buckets}
		parsedSourceMu.Unlock()
	}
	return orig, buckets
}

func buildChunkBuckets(orig parsedMarkdown) map[uint64][]int {
	buckets := make(map[uint64][]int, len(orig.chunks))
	for ci, ch := range orig.chunks {
		if ch.to <= ch.from || ch.from < 0 || ch.from >= len(orig.doc.Blocks) {
			continue
		}
		h := blockSemanticHash(orig.doc.Blocks[ch.from])
		buckets[h] = append(buckets[h], ci)
	}
	return buckets
}

// ExportMarkdown serializes a rich Document to standard Markdown, preserving
// custom ArcMD features via GFM extensions, YAML frontmatter and semantic HTML,
// while keeping unedited blocks from ImportSource intact with uniform line
// endings matching ImportSource (or LF for fresh documents).
func ExportMarkdown(doc *document.Document) string {
	return ExportMarkdownWithLineEnding(doc, LineEndingAuto)
}

// ExportMarkdownWithLineEnding serializes a rich Document to standard Markdown
// and normalizes every line break according to pref (LineEndingAuto,
// LineEndingLF, or LineEndingCRLF), guaranteeing uniform line endings across
// frontmatter, untouched source chunks, and newly serialized blocks.
func ExportMarkdownWithLineEnding(doc *document.Document, pref LineEnding) string {
	target := ResolveLineEnding(pref, doc.ImportSource)
	var out string
	if doc.ImportSource != "" {
		orig, buckets := parseMarkdownForExport(doc.ImportSource)
		if sameDocumentSemantics(doc, orig.doc) {
			out = ensureTrailingNewline(doc.ImportSource)
		} else {
			out = exportWithSourceChunks(doc, orig, buckets)
		}
	} else {
		out = exportFreshMarkdown(doc)
	}
	return NormalizeLineEndings(out, target)
}

func ensureTrailingNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

func hasInlineImageRun(runs []document.Run) bool {
	for _, r := range runs {
		if r.IsImage() {
			return true
		}
	}
	return false
}

func isPlainEmptyParagraph(b *document.Block) bool {
	return b != nil &&
		b.Kind == "paragraph" &&
		b.Text() == "" &&
		!hasInlineImageRun(b.Runs) &&
		len(b.Comments) == 0 &&
		normCellAlign(b.Align) == "" &&
		b.Indent == 0 &&
		len(b.Children) == 0
}

func isTrimmedEmptyParagraph(b *document.Block, keepRawSpacer bool) bool {
	return isPlainEmptyParagraph(b) && (!keepRawSpacer || !b.RawSpacer)
}

func hasTrailingBlankBody(blocks []*document.Block, keepRawSpacer bool) bool {
	if len(blocks) < 2 {
		return false
	}
	last := blocks[len(blocks)-1]
	prev := blocks[len(blocks)-2]
	return prev.Kind == "heading" && isTrimmedEmptyParagraph(last, keepRawSpacer)
}

func trimTrailingEmptyParagraphs(blocks []*document.Block, keepRawSpacer bool) (trimmed []*document.Block, trailingBlankHeading bool, trailingEmpty, allEmpty int) {
	if len(blocks) == 0 {
		return nil, false, 0, 0
	}
	onlyEmpty := true
	for _, b := range blocks {
		if !isTrimmedEmptyParagraph(b, keepRawSpacer) {
			onlyEmpty = false
			break
		}
	}
	if onlyEmpty {
		return nil, false, 0, len(blocks)
	}
	if hasTrailingBlankBody(blocks, keepRawSpacer) {
		return blocks[:len(blocks)-1], true, 0, 0
	}
	trimmed = blocks
	for len(trimmed) > 0 && isTrimmedEmptyParagraph(trimmed[len(trimmed)-1], keepRawSpacer) {
		trimmed = trimmed[:len(trimmed)-1]
		trailingEmpty++
	}
	return trimmed, false, trailingEmpty, 0
}

func formatExportedMarkdown(fm, body string, trailingBlankHeading bool, trailingEmpty, allEmpty int) string {
	if fm != "" {
		if !strings.HasSuffix(fm, "\n") {
			fm += "\n"
		}
		if allEmpty == 1 {
			return fm
		}
		return fm + formatExportedMarkdown("", body, trailingBlankHeading, trailingEmpty, allEmpty)
	}
	if allEmpty > 0 {
		if allEmpty == 1 {
			return "\n"
		}
		return strings.Repeat("\n", allEmpty+1)
	}
	bodyStr := strings.TrimRight(body, "\r\n")
	tail := "\n"
	switch {
	case trailingBlankHeading:
		tail = "\n\n"
	case trailingEmpty > 0:
		tail = strings.Repeat("\n", 2+trailingEmpty)
	}
	return bodyStr + tail
}

func exportFreshMarkdown(doc *document.Document) string {
	fm := exportFrontmatter(doc)
	blocks, trailingBlank, trailingEmpty, allEmpty := trimTrailingEmptyParagraphs(doc.Blocks, false)
	if allEmpty > 0 {
		return formatExportedMarkdown(fm, "", false, 0, allEmpty)
	}
	body := renderMarkdownBlockList(blocks)
	return formatExportedMarkdown(fm, body, trailingBlank, trailingEmpty, 0)
}

func exportWithSourceChunks(doc *document.Document, orig parsedMarkdown, buckets map[uint64][]int) string {
	fm := orig.rawFrontmatter
	blocks, trailingBlank, trailingEmpty, allEmpty := trimTrailingEmptyParagraphs(doc.Blocks, true)
	if allEmpty > 0 {
		return formatExportedMarkdown(fm, "", false, 0, allEmpty)
	}

	used := make([]bool, len(orig.chunks))
	cursors := make(map[uint64]int, len(buckets))
	type emittedItem struct {
		text        string
		isList      bool
		isEmptyPara bool
		chunkIdx    int
	}
	items := make([]emittedItem, 0, len(blocks))
	numberedSeq := map[int]int{}
	numberedDelim := map[int]byte{}
	listCols := map[int]int{}
	lastMatchedChunk := -1

	for i := 0; i < len(blocks); {
		plainEmpty := isPlainEmptyParagraph(blocks[i])
		matched := -1
		h := blockSemanticHash(blocks[i])
		bucket := buckets[h]
		start := cursors[h]
		for start < len(bucket) && used[bucket[start]] {
			start++
		}
		cursors[h] = start
		searchStart := start
		if plainEmpty && lastMatchedChunk >= 0 && searchStart < len(bucket) && bucket[searchStart] <= lastMatchedChunk {
			pos, found := slices.BinarySearch(bucket[searchStart:], lastMatchedChunk)
			if found {
				searchStart += pos + 1
			} else {
				searchStart += pos
			}
		}
		for k := searchStart; k < len(bucket); k++ {
			ci := bucket[k]
			if used[ci] {
				continue
			}
			ch := orig.chunks[ci]
			spanLen := ch.to - ch.from
			if spanLen <= 0 || i+spanLen > len(blocks) {
				continue
			}
			// A plain empty paragraph only matches an original chunk (such as
			// a standalone <br> or imported blank line) when provenance agrees
			// and, for non-RawSpacer chunks, it is anchored to its immediate
			// predecessor or successor chunk, preventing newly typed blank
			// lines from stealing or reordering a <br> chunk.
			if plainEmpty {
				if ci <= lastMatchedChunk {
					continue
				}
				if ch.isEmptyPara {
					if blocks[i].RawSpacer {
						continue
					}
				} else {
					if orig.doc.Blocks[ch.from].RawSpacer != blocks[i].RawSpacer {
						continue
					}
					if !blocks[i].RawSpacer {
						anchoredPrev := ci == lastMatchedChunk+1
						anchoredNext := false
						if !anchoredPrev && ci+1 < len(orig.chunks) && i+1 < len(blocks) {
							nextCh := orig.chunks[ci+1]
							nextLen := nextCh.to - nextCh.from
							if !nextCh.isEmptyPara && nextLen > 0 && i+1+nextLen <= len(blocks) &&
								sameBlockSliceSemantics(blocks[i+1:i+1+nextLen], orig.doc.Blocks[nextCh.from:nextCh.to]) {
								anchoredNext = true
							}
						}
						if !anchoredPrev && !anchoredNext {
							continue
						}
					}
				}
			}
			if sameBlockSliceSemantics(blocks[i:i+spanLen], orig.doc.Blocks[ch.from:ch.to]) {
				// Extending a list changes the source chunk. Its original markers
				// may use a different delimiter or content column than fresh ones.
				if isMarkdownListKind(blocks[i].Kind) && !strings.HasPrefix(strings.TrimSpace(ch.raw), "<") {
					grewBefore := joinsListAt(blocks, i) && !joinsListAt(orig.doc.Blocks, ch.from)
					grewAfter := joinsListAt(blocks, i+spanLen) && !joinsListAt(orig.doc.Blocks, ch.to)
					if grewBefore || grewAfter {
						break
					}
				}
				matched = ci
				break
			}
		}
		if matched >= 0 {
			used[matched] = true
			lastMatchedChunk = matched
			ch := orig.chunks[matched]
			spanLen := ch.to - ch.from
			if ch.isEmptyPara {
				clear(listCols)
				clear(numberedSeq)
				clear(numberedDelim)
				items = append(items, emittedItem{isEmptyPara: true, chunkIdx: -1})
				i += spanLen
				continue
			}
			firstKind := blocks[i].Kind
			lastBlk := blocks[i+spanLen-1]
			trimmedRaw := strings.TrimSpace(ch.raw)
			isList := isMarkdownListKind(firstKind) && blocks[i].Align == "" &&
				(isMarkdownListKind(lastBlk.Kind) || lastBlk.ListNesting() > 0) && lastBlk.Align == "" &&
				!strings.HasPrefix(trimmedRaw, "<") && !strings.HasSuffix(trimmedRaw, ">")
			if !isList {
				clear(listCols)
				if !isMarkdownListKind(firstKind) {
					clear(numberedSeq)
					clear(numberedDelim)
				} else {
					for bi := i; bi < i+spanLen; bi++ {
						advanceListState(blocks[bi], numberedSeq, listCols, numberedDelim)
					}
					clear(listCols)
				}
			} else {
				for bi := i; bi < i+spanLen; bi++ {
					advanceListState(blocks[bi], numberedSeq, listCols, numberedDelim)
				}
			}
			items = append(items, emittedItem{text: ch.raw, isList: isList, chunkIdx: matched})
			i += spanLen
			continue
		}
		if plainEmpty {
			clear(listCols)
			clear(numberedSeq)
			clear(numberedDelim)
			items = append(items, emittedItem{isEmptyPara: true, chunkIdx: -1})
			i++
			continue
		}
		text, consumed, isList := renderSingleMarkdownItem(blocks, i, numberedSeq, listCols, numberedDelim)
		items = append(items, emittedItem{text: text, isList: isList, chunkIdx: -1})
		i += consumed
	}

	var body strings.Builder
	seenContent := false
	for idx, it := range items {
		if idx > 0 {
			switch {
			case it.isEmptyPara:
				body.WriteByte('\n')
			case items[idx-1].isEmptyPara:
				if seenContent {
					body.WriteString("\n\n")
				} else {
					body.WriteByte('\n')
				}
			case it.chunkIdx >= 0 && items[idx-1].chunkIdx >= 0 && it.chunkIdx == items[idx-1].chunkIdx+1 && orig.chunks[it.chunkIdx].sepBefore != "":
				body.WriteString(orig.chunks[it.chunkIdx].sepBefore)
			case items[idx-1].isList && it.isList:
				body.WriteByte('\n')
			default:
				body.WriteString("\n\n")
			}
		}
		if !it.isEmptyPara {
			seenContent = true
		}
		body.WriteString(it.text)
	}
	return formatExportedMarkdown(fm, body.String(), trailingBlank, trailingEmpty, 0)
}

// MarkdownPart is the Markdown of one top-level block, a toggle's with the
// blocks folded under it, and the block's ID: ExportMarkdownParts joins them
// with blank lines, so a reader of the Markdown can tell which block a
// line came from.
type MarkdownPart struct {
	Block string
	Text  string
}

// ExportMarkdownParts is ExportMarkdown cut at its top-level blocks.
func ExportMarkdownParts(doc *document.Document) []MarkdownPart {
	var top []MarkdownPart
	numberedSeq := map[int]int{}
	numberedDelim := map[int]byte{}
	listCols := map[int]int{}
	for i := 0; i < len(doc.Blocks); {
		b := doc.Blocks[i]
		if isPlainEmptyParagraph(b) {
			clear(listCols)
			clear(numberedSeq)
			clear(numberedDelim)
			top = append(top, MarkdownPart{Block: b.ID, Text: ""})
			i++
			continue
		}
		text, consumed, _ := renderSingleMarkdownItem(doc.Blocks, i, numberedSeq, listCols, numberedDelim)
		top = append(top, MarkdownPart{Block: b.ID, Text: text})
		i += consumed
	}
	return top
}

func isMarkdownListKind(kind string) bool {
	return kind == "bullet" || kind == "numbered" || kind == "task"
}

// joinsListAt reports whether the next block needs the preceding list's
// marker width or ordered sequence to write its Markdown.
func joinsListAt(blocks []*document.Block, i int) bool {
	if i == 0 || i == len(blocks) {
		return false
	}
	b := blocks[i]
	if b.ListNesting() > 0 {
		prev := blocks[i-1]
		return isMarkdownListKind(prev.Kind) || prev.ListNesting() > 0
	}
	return b.Kind == "numbered" && b.Start == 0 && hasAdjacentNumberedItem(blocks[:i], b.Indent)
}

func renderMarkdownBlockList(blocks []*document.Block) string {
	numberedSeq := map[int]int{}
	numberedDelim := map[int]byte{}
	listCols := map[int]int{}
	type item struct {
		text        string
		isList      bool
		isEmptyPara bool
	}
	var items []item
	for i := 0; i < len(blocks); {
		if isPlainEmptyParagraph(blocks[i]) {
			clear(listCols)
			clear(numberedSeq)
			clear(numberedDelim)
			items = append(items, item{isEmptyPara: true})
			i++
			continue
		}
		text, consumed, isList := renderSingleMarkdownItem(blocks, i, numberedSeq, listCols, numberedDelim)
		items = append(items, item{text: text, isList: isList})
		i += consumed
	}
	var out strings.Builder
	seenContent := false
	for idx, it := range items {
		if idx > 0 {
			switch {
			case it.isEmptyPara:
				out.WriteByte('\n')
			case items[idx-1].isEmptyPara:
				if seenContent {
					out.WriteString("\n\n")
				} else {
					out.WriteByte('\n')
				}
			case items[idx-1].isList && it.isList:
				out.WriteByte('\n')
			default:
				out.WriteString("\n\n")
			}
		}
		if !it.isEmptyPara {
			seenContent = true
		}
		out.WriteString(it.text)
	}
	return out.String() + "\n"
}

func advanceListState(b *document.Block, numberedSeq, listCols map[int]int, numberedDelim map[int]byte) (padCols, num int, delim byte) {
	depth := b.ListNesting()
	for d := range numberedSeq {
		if d > depth || d == depth && b.Kind != "numbered" {
			delete(numberedSeq, d)
			delete(numberedDelim, d)
		}
	}
	for d, col := range listCols {
		if d >= depth {
			delete(listCols, d)
		} else {
			padCols = max(padCols, col)
		}
	}
	if !isMarkdownListKind(b.Kind) {
		return padCols, 0, '.'
	}
	padCols = 2 * b.Indent
	if b.Indent > 0 {
		if parentCol, ok := listCols[b.Indent-1]; ok {
			padCols = max(padCols, parentCol)
		}
	}
	markerW := 2
	delim = '.'
	if b.Kind == "numbered" {
		prevNum, hadPrev := numberedSeq[b.Indent]
		if !hadPrev {
			numberedDelim[b.Indent] = '.'
		}
		if b.Start > 0 {
			if hadPrev && b.Start != prevNum+1 {
				if numberedDelim[b.Indent] == ')' {
					numberedDelim[b.Indent] = '.'
				} else {
					numberedDelim[b.Indent] = ')'
				}
			}
			numberedSeq[b.Indent] = b.Start
		} else {
			numberedSeq[b.Indent]++
		}
		num = numberedSeq[b.Indent]
		if d := numberedDelim[b.Indent]; d != 0 {
			delim = d
		}
		markerW = len(fmt.Sprintf("%d%c ", num, delim))
	}
	listCols[b.Indent] = padCols + markerW
	return padCols, num, delim
}

func renderSingleMarkdownItem(blocks []*document.Block, i int, numberedSeq, listCols map[int]int, numberedDelim map[int]byte) (text string, consumed int, isList bool) {
	b := blocks[i]
	consumed = 1
	padCols, num, delim := advanceListState(b, numberedSeq, listCols, numberedDelim)
	pad := strings.Repeat(" ", padCols)

	inline := exportRunsWithComments(b.Runs, b.Comments)
	switch b.Kind {
	case "footnote":
		text = "[^" + b.NoteLabel + "]: " + strings.ReplaceAll(inline, "\n", "\n    ")

	case "paragraph":
		text = inline
	case "heading":
		text = strings.Repeat("#", max(1, min(6, b.Level))) + " " + inline
	case "bullet":
		{
			cont := strings.Repeat(" ", listCols[b.Indent])
			text = pad + "- " + strings.ReplaceAll(inline, "\n", "\n"+cont)
			isList = true
		}
	case "numbered":
		{
			cont := strings.Repeat(" ", listCols[b.Indent])
			text = fmt.Sprintf("%s%d%c %s", pad, num, delim, strings.ReplaceAll(inline, "\n", "\n"+cont))
			isList = true
		}
	case "task":
		check := " "
		if b.Checked {
			check = "x"
		}
		{
			cont := strings.Repeat(" ", listCols[b.Indent])
			text = pad + "- [" + check + "] " + strings.ReplaceAll(inline, "\n", "\n"+cont)
			isList = true
		}
	case "quote":
		text = "> " + strings.ReplaceAll(inline, "\n", "\n> ")

	case "blockquote":
		body := strings.TrimSuffix(renderMarkdownBlockList(b.Children), "\n")
		text = "> " + strings.ReplaceAll(body, "\n", "\n> ")
		isList = padCols > 0
	case "code":
		fence := "```"
		for strings.Contains(b.Text(), fence) {
			fence += "`"
		}
		text = fence + b.Language + "\n" + b.Text() + "\n" + fence
	case "image":
		text = exportImageMarkdown(b, b.Align)
	case "rule":
		text = "---"
	case "raw":
		text = b.Text()
	case "math":
		text = "$$\n" + b.Text() + "\n$$"
		isList = padCols > 0
	case "table":
		text = exportPipeTable(b)
	default:
		text = inline
	}
	if padCols > 0 && !isMarkdownListKind(b.Kind) {
		text = pad + strings.ReplaceAll(text, "\n", "\n"+pad)
	}
	return text, consumed, isList
}

func formatMarkdownDest(dest string) string {
	if strings.ContainsAny(dest, " ()\t") && !strings.ContainsAny(dest, "<>\r\n") {
		return "<" + dest + ">"
	}
	return dest
}

func exportImageMarkdown(b *document.Block, align string) string {
	return "![" + escapeMarkdownPlain(b.Text()) + "](" + formatMarkdownDest(b.URL) + ")"
}
func normCellAlign(a string) string {
	if a == "center" || a == "right" {
		return a
	}
	return ""
}

func isSimpleMarkdownTable(b *document.Block) bool {
	if len(b.Children) == 0 {
		return false
	}
	head := b.Children[0].Children
	for r, row := range b.Children {
		for c, cell := range row.Children {
			if cell.ColSpan > 1 || cell.RowSpan > 1 {
				return false
			}
			for _, cm := range cell.Comments {
				if strings.ContainsAny(cm.Text, "|\r\n") {
					return false
				}
			}
			if r > 0 && c < len(head) && normCellAlign(cell.Align) != normCellAlign(head[c].Align) {
				return false
			}
		}
	}
	return true
}

func exportPipeTable(b *document.Block) string {
	var rows []string
	for i, row := range b.Children {
		var cells []string
		for _, cell := range row.Children {
			cells = append(cells, strings.ReplaceAll(strings.ReplaceAll(exportRunsWithComments(cell.Runs, cell.Comments), "|", "\\|"), "\n", "<br>"))
		}
		rows = append(rows, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			var bars []string
			for _, cell := range row.Children {
				bar := "---"
				switch cell.Align {
				case "center":
					bar = ":---:"
				case "right":
					bar = "---:"
				}
				bars = append(bars, bar)
			}
			rows = append(rows, "| "+strings.Join(bars, " | ")+" |")
		}
	}
	return strings.Join(rows, "\n")
}

func exportRuns(runs []document.Run) string {
	runs = document.Compact(runs)
	return renderMarkdownRuns(runs)
}

func sortedInlineComments(comments []document.InlineComment, totalLen int) []document.InlineComment {
	sorted := make([]document.InlineComment, len(comments))
	for i, c := range comments {
		c.Offset = max(0, min(totalLen, c.Offset))
		sorted[i] = c
	}
	slices.SortStableFunc(sorted, func(a, b document.InlineComment) int {
		return a.Offset - b.Offset
	})
	return sorted
}

// atMarkdownLineStart reports whether writing "<!--" at the end of s would
// trigger a CommonMark type-2 HTML block (0-3 spaces at the start of a line).
func exportRunsWithComments(runs []document.Run, comments []document.InlineComment) string {
	runs = document.Compact(runs)
	if len(comments) == 0 {
		return renderMarkdownRuns(runs)
	}
	totalLen := runsU16Len(runs)
	sorted := sortedInlineComments(comments, totalLen)
	var out strings.Builder
	prevOff := 0

	for _, c := range sorted {
		if c.Offset > prevOff {
			seg := document.Compact(document.SliceRuns(runs, prevOff, c.Offset))
			out.WriteString(renderMarkdownRuns(seg))
			prevOff = c.Offset
		}
		out.WriteString(c.Text)

	}
	if prevOff < totalLen {
		seg := document.Compact(document.SliceRuns(runs, prevOff, totalLen))
		out.WriteString(renderMarkdownRuns(seg))
	}
	return out.String()
}

var markdownMarkOrder = []string{"link", "strike", "italic", "bold"}

func chooseOuterMarkdownMark(runs []document.Run, i int) (kind, val string, end int) {
	for _, k := range markdownMarkOrder {
		ok, v := hasHTMLMark(runs[i].Style, k)
		if !ok {
			continue
		}
		j := i + 1
		for j < len(runs) {
			ok2, v2 := hasHTMLMark(runs[j].Style, k)
			if !ok2 || v2 != v {
				break
			}
			j++
		}
		if j > end {
			kind, val, end = k, v, j
		}
	}
	return kind, val, end
}

func renderMarkdownRuns(runs []document.Run) string {
	var out strings.Builder

	for i := 0; i < len(runs); {
		r := runs[i]
		kind, val, j := chooseOuterMarkdownMark(runs, i)
		if kind == "" {
			leaf := formatMarkdownLeafRun(r)
			out.WriteString(leaf)
			i++
			continue
		}
		sub := make([]document.Run, j-i)
		for k := i; k < j; k++ {
			sub[k-i] = clearHTMLMark(runs[k], kind)
		}
		inner := renderMarkdownRuns(sub)
		var chunk string
		switch kind {
		case "link":
			if !safeLinkURL(val) {
				chunk = inner
			} else {
				chunk = "[" + inner + "](" + formatMarkdownDest(val) + ")"
			}
		case "bold", "italic", "strike":
			delim := map[string]string{"bold": "**", "italic": "*", "strike": "~~"}[kind]
			// Keep flanking whitespace outside the emphasis delimiters.
			core := strings.TrimSpace(inner)
			chunk = inner
			if core != "" {
				chunk = strings.Replace(inner, core, delim+core+delim, 1)
			}
		}
		out.WriteString(chunk)
		i = j
	}
	return out.String()
}

func formatMarkdownLeafRun(run document.Run) string {
	if run.IsImage() {
		if !validImportedImageSrc(run.Image.URL) {
			return escapePlainSegment(run.Image.Alt)
		}
		alt := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(run.Image.Alt)
		return "![" + alt + "](" + formatMarkdownDest(run.Image.URL) + ")"
	}
	if run.Style.Code {
		fence := "`"
		for strings.Contains(run.Text, fence) {
			fence += "`"
		}
		if strings.HasPrefix(run.Text, "`") || strings.HasSuffix(run.Text, "`") || strings.HasPrefix(run.Text, " ") && strings.HasSuffix(run.Text, " ") {
			return fence + " " + run.Text + " " + fence
		}
		return fence + run.Text + fence
	}
	source := strings.ReplaceAll(run.Text, "\u2028", "  \n")
	var escaped strings.Builder
	pos := 0
	for _, token := range inlineTokens(source) {
		if run.Style.NoMath && token.note == "" {
			continue
		}
		escaped.WriteString(escapePlainSegment(source[pos:token.start]))
		escaped.WriteString(source[token.start:token.end])
		pos = token.end
	}
	escaped.WriteString(escapePlainSegment(source[pos:]))
	text := escaped.String()
	if run.Style.NoMath {
		text = strings.ReplaceAll(text, "$", `\$`)
	}
	return text
}

func escapePlainSegment(s string) string {
	// Preserve paired literal brackets unless followed by a Markdown link destination.
	var out strings.Builder
	for {
		i := strings.Index(s, "[[")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+2:], "]]")
		if j < 0 {
			break
		}
		j += i + 4
		if j < len(s) && s[j] == '(' {
			out.WriteString(escapeMarkdownPlain(s[:j]))
		} else {
			out.WriteString(escapeMarkdownPlain(s[:i]))
			out.WriteString(s[i:j])
		}
		s = s[j:]
	}
	return out.String() + escapeMarkdownPlain(s)
}
func escapeMarkdownPlain(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '*':
			b.WriteString(`\*`)
		case '[':
			b.WriteString(`\[`)
		case '`':
			b.WriteString("\\`")
		case '<':
			b.WriteString("&lt;")
		case '_':
			prevAlnum := false
			if i > 0 {
				pr, _ := utf8.DecodeLastRuneInString(s[:i])
				prevAlnum = unicode.IsLetter(pr) || unicode.IsDigit(pr)
			}
			nextAlnum := false
			if i+n < len(s) {
				nr, _ := utf8.DecodeRuneInString(s[i+n:])
				nextAlnum = unicode.IsLetter(nr) || unicode.IsDigit(nr)
			}
			if prevAlnum && nextAlnum {
				b.WriteByte('_')
			} else {
				b.WriteString(`\_`)
			}
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	out := b.String()
	return out
}

// A quoted list needs a shared parent so its markers, nested items and
// continuation paragraphs stay editable and serialize inside the same quote.
func quotedBlocks(children []*document.Block, id string, indent int) []*document.Block {
	if slices.ContainsFunc(children, func(b *document.Block) bool { return isList(b.Kind) || b.Kind == "blockquote" }) {
		for _, child := range children {
			child.Indent = max(0, child.Indent-indent)
		}
		return []*document.Block{{ID: id, Kind: "blockquote", Indent: indent, Children: children}}
	}
	for _, child := range children {
		if child.Kind == "paragraph" {
			child.Kind = "quote"
		}
	}
	return children
}

func isHTMLCommentBlock(s string) bool {

	rest := strings.TrimSpace(s)
	if rest == "" {
		return false
	}
	found := false
	for rest != "" {
		if !strings.HasPrefix(rest, "<!--") {
			return false
		}
		end := strings.Index(rest[4:], "-->")
		if end < 0 {
			return false
		}
		found = true
		rest = strings.TrimSpace(rest[4+end+3:])
	}
	return found
}

func hasBlockElementChild(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		switch c.DataAtom {
		case atom.Div, atom.P, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
			atom.Ul, atom.Ol, atom.Blockquote, atom.Pre, atom.Table, atom.Hr, atom.Details, atom.Center:
			return true
		}
		if hasBlockElementChild(c) {
			return true
		}
	}
	return false
}

func hasUnsupportedInlineMedia(n *xhtml.Node) bool {
	if n == nil {
		return false
	}
	if n.Type == xhtml.ElementNode {
		switch n.DataAtom {
		case atom.Img:
			return !validImportedImageSrc(attr(n, "src"))
		case atom.Picture:
			_, _, ok := parsePictureInlineImage(n)
			return !ok
		case atom.Svg, atom.Video, atom.Audio, atom.Iframe,
			atom.Canvas, atom.Input, atom.Button,
			atom.Object, atom.Embed, atom.Form, atom.Select,
			atom.Textarea, atom.Script, atom.Style:
			return true
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		if hasUnsupportedInlineMedia(c) {
			return true
		}
	}
	return false
}

func divTagDelta(s string) int {
	z := xhtml.NewTokenizer(strings.NewReader(s))
	delta := 0
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return delta
		case xhtml.StartTagToken:
			if z.Token().DataAtom == atom.Div {
				delta++
			}
		case xhtml.EndTagToken:
			if z.Token().DataAtom == atom.Div {
				delta--
			}
		}
	}
}

func isHTMLOpenTag(raw string, want atom.Atom) (*xhtml.Node, bool) {
	trimmed := strings.TrimSpace(raw)
	if !hasHTMLTagPrefix(trimmed, "<"+want.String()) {
		return nil, false
	}
	z := xhtml.NewTokenizer(strings.NewReader(trimmed))
	if z.Next() != xhtml.StartTagToken {
		return nil, false
	}
	tok := z.Token()
	if tok.DataAtom != want {
		return nil, false
	}
	for {
		next := z.Next()
		if next == xhtml.ErrorToken {
			break
		}
		if next == xhtml.TextToken && strings.TrimSpace(z.Token().Data) == "" {
			continue
		}
		return nil, false
	}
	return &xhtml.Node{Type: xhtml.ElementNode, DataAtom: tok.DataAtom, Data: tok.Data, Attr: tok.Attr}, true
}

func hasAdjacentNumberedItem(blocks []*document.Block, indent int) bool {
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		if b.ListNesting() <= indent {
			return b.Kind == "numbered" && b.Indent == indent
		}
	}
	return false
}

// normalizeWrappedNumberedStarts clears redundant explicit Start numbers on
// ordered list items that were split into separate CommonMark lists solely
// because an aligned/background <div> wrapper interrupted the list run.
func sameDocumentSemantics(a, b *document.Document) bool {
	if a.Frontmatter != b.Frontmatter {
		return false
	}
	return sameBlockSliceSemantics(a.Blocks, b.Blocks)
}

func sameBlockSliceSemantics(a, b []*document.Block) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameBlockSemantics(a[i], b[i]) {
			return false
		}
	}
	return true
}

func normBlockAlignForCompare(kind, align string) string {
	if kind == "image" {
		if align == "left" || align == "center" || align == "right" {
			return align
		}
		return ""
	}
	return normCellAlign(align)
}

func sameBlockSemantics(a, b *document.Block) bool {
	if a.Kind != b.Kind || a.Level != b.Level || a.Indent != b.Indent || a.Start != b.Start ||
		a.Checked != b.Checked || a.Language != b.Language || a.URL != b.URL ||
		normBlockAlignForCompare(a.Kind, a.Align) != normBlockAlignForCompare(b.Kind, b.Align) || a.ColSpan != b.ColSpan || a.RowSpan != b.RowSpan || a.NoteLabel != b.NoteLabel {
		return false
	}
	if !slices.Equal(a.Widths, b.Widths) {
		return false
	}
	if !sameRunsSemantics(a.Runs, b.Runs) {
		return false
	}
	if !slices.Equal(a.Comments, b.Comments) {
		return false
	}
	return sameBlockSliceSemantics(a.Children, b.Children)
}

func sameRunsSemantics(a, b []document.Run) bool {
	if slices.Equal(a, b) {
		return true
	}
	ca, cb := normalizeRunsForCompare(a), normalizeRunsForCompare(b)
	return slices.Equal(ca, cb)
}

func fnvMixByte(h uint64, b byte) uint64 {
	return (h ^ uint64(b)) * 1099511628211
}

func fnvMixUint32(h uint64, v uint32) uint64 {
	h = fnvMixByte(h, byte(v))
	h = fnvMixByte(h, byte(v>>8))
	h = fnvMixByte(h, byte(v>>16))
	return fnvMixByte(h, byte(v>>24))
}

func fnvMixUint64(h uint64, v uint64) uint64 {
	h = fnvMixUint32(h, uint32(v))
	return fnvMixUint32(h, uint32(v>>32))
}

func fnvMixString(h uint64, s string) uint64 {
	h = fnvMixUint64(h, uint64(len(s)))
	for i := 0; i < len(s); i++ {
		h = fnvMixByte(h, s[i])
	}
	return h
}

func fnvMixStyle(h uint64, st document.Style) uint64 {
	var flags byte
	if st.NoMath {
		flags |= 1
	}
	if st.Bold {
		flags |= 2
	}
	if st.Italic {
		flags |= 4
	}

	if st.Strike {
		flags |= 16
	}
	if st.Code {
		flags |= 32
	}

	h = fnvMixByte(h, flags)

	h = fnvMixString(h, st.Link)

	return h
}

// blockSemanticHash computes a canonical 64-bit hash guaranteed to be equal
// whenever sameBlockSemantics(a, b) returns true.
func blockSemanticHash(b *document.Block) uint64 {
	h := uint64(14695981039346656037)
	h = fnvMixString(h, b.Kind)
	h = fnvMixUint64(h, uint64(b.Level))
	h = fnvMixUint64(h, uint64(b.Indent))
	h = fnvMixUint64(h, uint64(b.Start))
	if b.Checked {
		h = fnvMixByte(h, 1)
	} else {
		h = fnvMixByte(h, 0)
	}
	h = fnvMixString(h, b.Language)
	h = fnvMixString(h, b.URL)
	h = fnvMixString(h, normBlockAlignForCompare(b.Kind, b.Align))

	h = fnvMixUint64(h, uint64(b.ColSpan))
	h = fnvMixUint64(h, uint64(b.RowSpan))

	h = fnvMixString(h, b.NoteLabel)
	h = fnvMixUint64(h, uint64(len(b.Widths)))
	for _, w := range b.Widths {
		if w == 0 {
			w = 0
		}
		h = fnvMixUint32(h, math.Float32bits(w))
	}
	h = hashNormalizedRuns(h, b.Runs)
	h = fnvMixUint64(h, uint64(len(b.Comments)))
	for _, c := range b.Comments {
		h = fnvMixUint64(h, uint64(c.Offset))
		h = fnvMixString(h, c.Text)
	}
	h = fnvMixUint64(h, uint64(len(b.Children)))
	for _, child := range b.Children {
		h = fnvMixUint64(h, blockSemanticHash(child))
	}
	return h
}

func fnvMixInlineImage(h uint64, img document.InlineImage) uint64 {
	h = fnvMixString(h, img.URL)
	h = fnvMixString(h, img.Alt)
	return h
}
func hashNormalizedRuns(h uint64, rs []document.Run) uint64 {
	hasCur := false
	var curStyle document.Style
	emit := func(txt string, st document.Style) {
		if txt == "" {
			return
		}
		if !hasCur || curStyle != st {
			h = fnvMixByte(h, 0xff)
			h = fnvMixStyle(h, st)
			hasCur = true
			curStyle = st
		}
		for i := 0; i < len(txt); i++ {
			h = fnvMixByte(h, txt[i])
		}
	}
	for i := range rs {
		r := &rs[i]
		if !r.Image.IsZero() {
			hasCur = false
			h = fnvMixByte(h, 0xfd)
			h = fnvMixStyle(h, r.Style)
			h = fnvMixInlineImage(h, r.Image)
			h = fnvMixString(h, r.Text)
			continue
		}
		if !r.Style.NoMath {
			emit(r.Text, r.Style)
			continue
		}
		plain := r.Style
		plain.NoMath = false
		pos := 0
		for j := 0; j < len(r.Text); j++ {
			if r.Text[j] == '$' {
				emit(r.Text[pos:j], plain)
				emit("$", r.Style)
				pos = j + 1
			}
		}
		emit(r.Text[pos:], plain)
	}
	return fnvMixByte(h, 0xfe)
}

func extendSetextUnderline(text string, end int) int {
	if end >= len(text) {
		return end
	}
	rest := text[end:]
	if strings.HasPrefix(rest, "\r\n") {
		rest = rest[2:]
		end += 2
	} else if strings.HasPrefix(rest, "\n") {
		rest = rest[1:]
		end++
	}
	nl := strings.IndexByte(rest, '\n')
	line := rest
	lineLen := len(rest)
	if nl >= 0 {
		line = rest[:nl]
		lineLen = nl + 1
	}
	trimmed := strings.TrimSpace(line)
	if trimmed != "" && (strings.Trim(trimmed, "=") == "" || strings.Trim(trimmed, "-") == "") {
		return end + lineLen
	}
	return end
}

func resolveContainerSpanEnd(parsed *parser.Document, index int, endOff int) (int, bool) {
	node := parsed.Block(index)
	for dIdx := index + 1; dIdx < node.Next; dIdx++ {
		desc := parsed.Block(dIdx)
		if desc.Open && (desc.Kind == parser.MathBlock || (desc.Kind == parser.CodeBlock && desc.Fenced)) {
			return 0, false
		}
		endOff = max(endOff, desc.End)
	}
	return endOff, true
}

func normalizeRunsForCompare(rs []document.Run) []document.Run {
	var out []document.Run
	emit := func(txt string, st document.Style) {
		if txt == "" {
			return
		}
		if len(out) > 0 && out[len(out)-1].Image.IsZero() && out[len(out)-1].Style == st {
			out[len(out)-1].Text += txt
		} else {
			out = append(out, document.Run{Text: txt, Style: st})
		}
	}
	for _, r := range rs {
		if !r.Image.IsZero() {
			out = append(out, r)
			continue
		}
		if !r.Style.NoMath {
			emit(r.Text, r.Style)
			continue
		}
		// NoMath only changes how literal '$' characters are interpreted.
		plain := r.Style
		plain.NoMath = false
		pos := 0
		for i := 0; i < len(r.Text); i++ {
			if r.Text[i] == '$' {
				emit(r.Text[pos:i], plain)
				emit("$", r.Style)
				pos = i + 1
			}
		}
		emit(r.Text[pos:], plain)
	}
	return out
}

func tryImportLeadingCommentParagraph(trimmed string, baseIndent int) (*document.Block, bool) {
	if !strings.HasPrefix(trimmed, "<!--") || isHTMLCommentBlock(trimmed) {
		return nil, false
	}
	rest := trimmed
	for strings.HasPrefix(rest, "<!--") {
		end := strings.Index(rest[4:], "-->")
		if end < 0 {
			return nil, false
		}
		rest = strings.TrimLeft(rest[4+end+3:], " \t")
	}
	if rest == "" || strings.ContainsAny(rest, "\r\n") {
		return nil, false
	}
	ctx := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(rest), ctx)
	if err != nil {
		return nil, false
	}
	wrap := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	for _, n := range nodes {
		wrap.AppendChild(n)
	}
	if hasBlockElementChild(wrap) || hasUnsupportedInlineMedia(wrap) {
		return nil, false
	}
	sub := parser.New(parser.Default | parser.ExtDollarMath)
	sub.Set("<span></span>" + trimmed)
	paraIdx := -1
	count := 0
	for idx := range sub.Children(0) {
		count++
		if sub.Block(idx).Kind == parser.Paragraph {
			paraIdx = idx
		}
	}
	if count != 1 || paraIdx < 0 {
		return nil, false
	}
	runs, comments := importBlockInlines(sub, paraIdx, document.Style{}, "\u2028")
	if len(comments) == 0 {
		return nil, false
	}
	b := document.NewBlock("paragraph", "")
	b.Indent = baseIndent
	b.Runs = runs
	b.Comments = comments
	if len(b.Runs) == 0 {
		b.Runs = []document.Run{{Text: ""}}
	}
	return b, true
}
