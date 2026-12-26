package nativegenui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func anchorHits(raw string, section workspace.Section, a genui.SourceAnchor) []sourceHit {
	if a.Quote == "" && a.Table == 0 {
		return nil
	}
	from, to := byteAt(raw, section.Start), byteAt(raw, section.End)
	doc := parser.Parse(raw)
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
		for j := 0; j < len(inlines); j++ {
			in := inlines[j]
			if in.Kind == parser.Strikethrough || in.Kind == parser.Image {
				j = in.Next - 1
				continue
			}
			if in.Kind != parser.Text || in.End > to {
				continue
			}
			for pos := in.Start; pos < in.End; {
				index := strings.Index(raw[pos:in.End], a.Quote)
				if index < 0 {
					break
				}
				pos += index
				add(pos, pos+len(a.Quote))
				pos++
			}
		}
	}
	return hits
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
