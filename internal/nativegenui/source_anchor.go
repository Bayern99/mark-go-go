package nativegenui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func anchorHits(raw string, section workspace.Section, a genui.SourceAnchor) []sourceHit {
	if a.Quote == "" && a.Table == 0 {
		return nil
	}
	from, to := byteAt(raw, section.Start), byteAt(raw, section.End)
	doc := parser.New(parser.Default &^ (parser.ExtMentions | parser.ExtReferences))
	doc.Set(raw)
	var hits []sourceHit
	cursor, offset := from, section.Start
	add := func(start, end int) {
		offset += utf16Length(raw[cursor:start])
		cursor = start
		text := raw[start:end]
		hits = append(hits, sourceHit{start: offset, end: offset + utf16Length(text), text: text, section: section})
	}
	table, row, col := 0, 0, 0
	for i := 0; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Start < from || b.Start >= to {
			continue
		}
		switch b.Kind {
		case parser.Heading:
			if b.Parent == 0 && b.Level <= section.Level && strings.TrimSpace(raw[from:b.Start]) != "" {
				return hits
			}
			continue
		case parser.Table:
			table++
			row = 0
			continue
		case parser.TableRow:
			col = 0
			if !b.Header {
				row++
			}
			continue
		case parser.TableCell:
			col++
			if a.Table != 0 {
				if table == a.Table && row == a.Row && col == a.Col && b.End <= to && cellHasText(doc.Inlines(i)) {
					add(b.Start, b.End)
					return hits
				}
				continue
			}
		case parser.Paragraph:
			if a.Quote == "" {
				continue
			}
		default:
			continue
		}
		inlines := doc.Inlines(i)
		var text strings.Builder
		var starts, ends []int
		flush := func() {
			s := text.String()
			if a.Quote != "" {
				for pos := 0; pos < len(s); {
					index := strings.Index(s[pos:], a.Quote)
					if index < 0 {
						break
					}
					at := pos + index
					if anchorBoundedHit(s, a.Quote, at) {
						add(starts[at], ends[at+len(a.Quote)-1])
					}
					pos = at + 1
				}
			}
			text.Reset()
			starts, ends = starts[:0], ends[:0]
		}
		htmlDepth := 0
		for j := 0; j < len(inlines); j++ {
			in := inlines[j]
			if in.Kind == parser.Strikethrough || in.Kind == parser.Image || (in.Kind == parser.Link && in.Auto) {
				flush()
				j = in.Next - 1
				continue
			}
			if in.Kind == parser.HTML {
				flush()
				htmlDepth = max(htmlDepth+anchorHTMLSkip(raw[in.Start:in.End]), 0)
				continue
			}
			if htmlDepth > 0 {
				continue
			}
			switch in.Kind {
			case parser.Strong, parser.Emphasis:
				continue
			case parser.Link:
				continue
			case parser.Text:
			default:
				flush()
				continue
			}
			if in.End > to || in.End <= in.Start {
				continue
			}
			text.WriteString(raw[in.Start:in.End])
			for k := in.Start; k < in.End; k++ {
				starts = append(starts, k)
				ends = append(ends, k+1)
			}
		}
		flush()
	}
	return hits
}

func anchorBoundedHit(body, quote string, at int) bool {
	if !boundedHit(body, quote, at) {
		return false
	}
	startRune, _ := utf8.DecodeRuneInString(quote)
	endRune, _ := utf8.DecodeLastRuneInString(quote)
	if at > 0 {
		prev, _ := utf8.DecodeLastRuneInString(body[:at])
		if strings.ContainsRune("$¥€£￥", startRune) && (prev == '-' || prev == '−') {
			return false
		}
	}
	end := at + len(quote)
	if end < len(body) {
		next, _ := utf8.DecodeRuneInString(body[end:])
		if unicode.IsDigit(endRune) && next == '％' {
			return false
		}
	}
	return true
}

func anchorHTMLSkip(tag string) int {
	if !strings.HasPrefix(tag, "<") {
		return 0
	}
	rest := tag[1:]
	closing := strings.HasPrefix(rest, "/")
	if closing {
		rest = rest[1:]
	}
	n := 0
	for n < len(rest) && (rest[n] >= 'a' && rest[n] <= 'z' || rest[n] >= 'A' && rest[n] <= 'Z' || rest[n] >= '0' && rest[n] <= '9') {
		n++
	}
	switch strings.ToLower(rest[:n]) {
	case "code", "pre", "del", "s", "strike", "script", "style":
	default:
		return 0
	}
	if closing {
		return -1
	}
	if strings.HasSuffix(tag, "/>") {
		return 0
	}
	return 1
}

func cellHasText(inlines []parser.Inline) bool {
	found := false
	for _, in := range inlines {
		switch in.Kind {
		case parser.Code, parser.HTML, parser.Strikethrough, parser.Image:
			return false
		case parser.Text:
			found = true
		}
	}
	return found
}
