package editor

import (
	"strings"

	"github.com/Annouimo/Folio/markdown/internal/document"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Palette hex values mirror internal/app/theme.go's light document theme so
// Markdown files opened in Typora, Obsidian, VS Code or browsers show the
// same colors ArcMD draws natively.
func parseCSSProps(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := map[string]string{}
	for _, decl := range strings.Split(raw, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func hasHTMLMark(s document.Style, kind string) (bool, string) {
	switch kind {
	case "link":
		return s.Link != "", s.Link

	case "bold":
		return s.Bold, "1"
	case "italic":
		return s.Italic, "1"
	case "strike":
	}
	return s.Strike, "1"
}

func clearHTMLMark(r document.Run, kind string) document.Run {
	switch kind {
	case "link":
		r.Style.Link = ""
	case "kbd":

	case "bold":
		r.Style.Bold = false
	case "italic":
		r.Style.Italic = false
	case "strike":
		r.Style.Strike = false
	case "script":

	case "span":

	}
	return r
}

// parseInlineHTMLNodesExact converts children of an exact-whitespace HTML cell
// (such as an ArcMD-exported <td>) into document.Runs and preserved inline
// comments without collapsing or trimming spaces, keeping <br> as '\n'.
func parseInlineHTMLNodesExact(parent *xhtml.Node, base document.Style) ([]document.Run, []document.InlineComment) {
	var children []*xhtml.Node
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		children = append(children, c)
	}
	return parseInlineHTMLNodeSlice(children, base, "\n", true)
}

// parseInlineHTMLNodesWithBreak converts children of an HTML block container
// into document.Runs and preserved inline comments, normalizing HTML source
// newlines/whitespace and emitting softBreak for <br> elements.
func parseInlineHTMLNodesWithBreak(parent *xhtml.Node, base document.Style, softBreak string) ([]document.Run, []document.InlineComment) {
	var children []*xhtml.Node
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		children = append(children, c)
	}
	return parseInlineHTMLNodeSlice(children, base, softBreak, false)
}

func parseInlineHTMLNodeSlice(nodes []*xhtml.Node, base document.Style, softBreak string, exactWhitespace bool) ([]document.Run, []document.InlineComment) {
	var runs []document.Run
	var comments []document.InlineComment
	u16Len := 0
	appendRun := func(text string, style document.Style) {
		if text == "" {
			return
		}
		runs = append(runs, document.Run{Text: text, Style: style})
		u16Len += document.Len(text)
	}
	appendImage := func(img document.InlineImage, style document.Style) {
		runs = append(runs, document.InlineImageRun(img, style))
		u16Len += document.Len(document.InlineImagePlaceholder)
	}
	var walk func(*xhtml.Node, document.Style)
	walk = func(c *xhtml.Node, style document.Style) {
		switch c.Type {
		case xhtml.TextNode:
			if c.Data == "" {
				return
			}
			txt := c.Data
			if !exactWhitespace {
				txt = collapseInlineHTMLSpace(c.Data, style.Code)
			}
			appendRun(txt, style)
		case xhtml.CommentNode:
			raw := "<!--" + c.Data + "-->"
			if document.ValidInlineComment(raw) {
				comments = append(comments, document.InlineComment{Offset: u16Len, Text: raw})
			}
		case xhtml.ElementNode:
			next := styled(c, style)
			next = applyElementTagStyle(c, next)
			switch c.DataAtom {
			case atom.Br:
				appendRun(softBreak, style)
			case atom.Img:
				if img, _, ok := parseHTMLInlineImage(c); ok {
					appendImage(img, style)
				}
			case atom.Picture:
				if img, _, ok := parsePictureInlineImage(c); ok {
					appendImage(img, style)
				}
			case atom.Script, atom.Style:
			case atom.Q:
				appendRun("“", next)
				for child := c.FirstChild; child != nil; child = child.NextSibling {
					walk(child, next)
				}
				appendRun("”", next)
			default:
				for child := c.FirstChild; child != nil; child = child.NextSibling {
					walk(child, next)
				}
			}
		}
	}
	for _, n := range nodes {
		walk(n, base)
	}
	runs = document.Compact(runs)
	if exactWhitespace {
		return runs, comments
	}
	return trimInlineHTMLRuns(runs, comments, softBreak)
}

func collapseInlineHTMLSpace(s string, keepCodeSpaces bool) string {
	if keepCodeSpaces {
		return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func runsU16Len(runs []document.Run) int {
	n := 0
	for _, r := range runs {
		n += document.Len(r.Text)
	}
	return n
}

func trimInlineHTMLRuns(runs []document.Run, comments []document.InlineComment, softBreak string) ([]document.Run, []document.InlineComment) {
	if len(runs) == 0 {
		return nil, document.ShiftComments(comments, 0, 0, 0, 0)
	}
	// Strip whitespace immediately touching a soft break emitted from <br>\n  next.
	if softBreak != "" {
		sbLen := document.Len(softBreak)
		pos := 0
		for i := range runs {
			for {
				idx := strings.Index(runs[i].Text, " "+softBreak)
				if idx < 0 {
					break
				}
				at := pos + document.Len(runs[i].Text[:idx])
				runs[i].Text = runs[i].Text[:idx] + runs[i].Text[idx+1:]
				comments = document.ShiftComments(comments, at, at+1, 0, runsU16Len(runs))
			}
			for {
				idx := strings.Index(runs[i].Text, softBreak+" ")
				if idx < 0 {
					break
				}
				at := pos + document.Len(runs[i].Text[:idx]) + sbLen
				runs[i].Text = runs[i].Text[:idx+len(softBreak)] + runs[i].Text[idx+len(softBreak)+1:]
				comments = document.ShiftComments(comments, at, at+1, 0, runsU16Len(runs))
			}
			pos += document.Len(runs[i].Text)
		}
		pos = 0
		for i := 0; i < len(runs)-1; i++ {
			runEnd := pos + document.Len(runs[i].Text)
			if strings.HasSuffix(runs[i].Text, softBreak) {
				trimmed := strings.TrimLeft(runs[i+1].Text, " ")
				if diff := document.Len(runs[i+1].Text) - document.Len(trimmed); diff > 0 {
					runs[i+1].Text = trimmed
					comments = document.ShiftComments(comments, runEnd, runEnd+diff, 0, runsU16Len(runs))
				}
			}
			if strings.HasPrefix(runs[i+1].Text, softBreak) {
				trimmed := strings.TrimRight(runs[i].Text, " ")
				if diff := document.Len(runs[i].Text) - document.Len(trimmed); diff > 0 {
					runs[i].Text = trimmed
					newEnd := pos + document.Len(trimmed)
					comments = document.ShiftComments(comments, newEnd, runEnd, 0, runsU16Len(runs))
					runEnd = newEnd
				}
			}
			pos = runEnd
		}
		runs = document.Compact(runs)
	}
	for len(runs) > 0 {
		trimmed := strings.TrimLeft(runs[0].Text, " ")
		if diff := document.Len(runs[0].Text) - document.Len(trimmed); diff > 0 {
			runs[0].Text = trimmed
			comments = document.ShiftComments(comments, 0, diff, 0, runsU16Len(runs))
		}
		if runs[0].Text == "" {
			runs = runs[1:]
			continue
		}
		break
	}
	for len(runs) > 0 {
		last := len(runs) - 1
		trimmed := strings.TrimRight(runs[last].Text, " ")
		if diff := document.Len(runs[last].Text) - document.Len(trimmed); diff > 0 {
			totalBefore := runsU16Len(runs)
			runs[last].Text = trimmed
			comments = document.ShiftComments(comments, totalBefore-diff, totalBefore, 0, totalBefore-diff)
		}
		if runs[last].Text == "" {
			runs = runs[:last]
			continue
		}
		break
	}
	runs = document.Compact(runs)
	total := runsU16Len(runs)
	for i := range comments {
		comments[i].Offset = max(0, min(total, comments[i].Offset))
	}
	return runs, comments
}

func applyElementTagStyle(n *xhtml.Node, style document.Style) document.Style {
	switch n.DataAtom {
	case atom.B, atom.Strong:
		style.Bold = true
	case atom.I, atom.Em, atom.Cite, atom.Var, atom.Dfn:
		style.Italic = true
	case atom.U, atom.Ins:

	case atom.S, atom.Del, atom.Strike:
		style.Strike = true
	case atom.Sup:

	case atom.Sub:

	case atom.Kbd:

		style.Code = false
	case atom.Code, atom.Samp, atom.Tt:
		style.Code = true

	case atom.A:
		if href := strings.TrimSpace(attr(n, "href")); safeLinkURL(href) {
			style.Link = href
		}
	}
	return style
}

func parseInlineHTMLFragment(fragment string) ([]document.Run, []document.InlineComment) {
	ctx := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Span, Data: "span"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), ctx)
	if err != nil {
		return document.Compact([]document.Run{{}}), nil
	}
	runs, comments := parseInlineHTMLNodeSlice(nodes, document.Style{}, "\u2028", false)
	if len(runs) == 0 {
		return []document.Run{{Text: ""}}, comments
	}
	return runs, comments
}

type htmlStyleFrame struct {
	tag   string
	style document.Style
}

// applyInlineHTMLToken handles an inline HTML tag inside Markdown text,
// maintaining a tag stack so nested <span>, <mark>, <strong>, <u>, <sup>, <a>
// open and close cleanly. It reports whether raw was consumed as markup (with
// optional replacement text such as hardBreak for <br>, or preserved comment text).
func applyInlineHTMLToken(raw string, stack *[]htmlStyleFrame, style *document.Style, hardBreak string) (handled bool, emit, comment string) {
	z := xhtml.NewTokenizer(strings.NewReader(raw))
	tt := z.Next()
	switch tt {
	case xhtml.CommentToken:
		trimmed := strings.TrimSpace(raw)
		if document.ValidInlineComment(trimmed) {
			return true, "", trimmed
		}
	case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
		tok := z.Token()
		name := strings.ToLower(tok.Data)
		if tok.DataAtom == atom.Br {
			return true, hardBreak, ""
		}
		node := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: tok.DataAtom, Data: name, Attr: tok.Attr}
		if tok.DataAtom == atom.Span && (attr(node, "data-emoji") != "" || attr(node, "data-align") != "") {
			return false, "", ""
		}
		switch tok.DataAtom {
		case atom.Span, atom.Mark, atom.Font,
			atom.B, atom.Strong, atom.I, atom.Em, atom.Cite, atom.Var, atom.Dfn,
			atom.U, atom.Ins, atom.S, atom.Del, atom.Strike,
			atom.Sup, atom.Sub, atom.Code, atom.Kbd, atom.Samp, atom.Tt, atom.A,
			atom.Small, atom.Abbr, atom.Q:
			if tt == xhtml.StartTagToken {
				*stack = append(*stack, htmlStyleFrame{tag: name, style: *style})
				next := styled(node, *style)
				next = applyElementTagStyle(node, next)
				*style = next
				if tok.DataAtom == atom.Q {
					return true, "“", ""
				}
			}
			return true, "", ""
		}
	case xhtml.EndTagToken:
		tok := z.Token()
		name := strings.ToLower(tok.Data)
		switch tok.DataAtom {
		case atom.Span, atom.Mark, atom.Font,
			atom.B, atom.Strong, atom.I, atom.Em, atom.Cite, atom.Var, atom.Dfn,
			atom.U, atom.Ins, atom.S, atom.Del, atom.Strike,
			atom.Sup, atom.Sub, atom.Code, atom.Kbd, atom.Samp, atom.Tt, atom.A,
			atom.Small, atom.Abbr, atom.Q:
			for idx := len(*stack) - 1; idx >= 0; idx-- {
				if (*stack)[idx].tag == name {
					*style = (*stack)[idx].style
					*stack = (*stack)[:idx]
					if tok.DataAtom == atom.Q {
						return true, "”", ""
					}
					return true, "", ""
				}
			}
			// Unmatched closing tag still clears its own mark rather than leaking markup.
			switch tok.DataAtom {
			case atom.Sup, atom.Sub:

			case atom.U, atom.Ins:

			case atom.B, atom.Strong:
				style.Bold = false
			case atom.I, atom.Em, atom.Cite, atom.Var, atom.Dfn:
				style.Italic = false
			case atom.S, atom.Del, atom.Strike:
				style.Strike = false
			case atom.Mark:

			case atom.Span, atom.Font:

			case atom.A:
				style.Link = ""
			case atom.Kbd:

			case atom.Code, atom.Samp, atom.Tt:
				style.Code = false
			case atom.Small, atom.Abbr, atom.Q:
			}
			return true, "", ""
		}
	}
	return false, "", ""
}
