package nativeeditor

import (
	"math"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/markdown"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"golang.org/x/text/width"
)

const narrowAdvance float32 = 0.56

const tabularFigures = "tnum"

func numericColumns(rows [][]string, columns int) []bool {
	numeric := make([]bool, columns)
	column := make([]string, 0, len(rows))
	for k := range numeric {
		column = column[:0]
		for _, cells := range rows[min(1, len(rows)):] {
			if k < len(cells) {
				column = append(column, cells[k])
			}
		}
		numeric[k] = markdown.NumericColumn(column)
	}
	return numeric
}

func (m *readingTable) numericColumn(k int) bool {
	return k < len(m.numeric) && m.numeric[k]
}

func textAdvance(s string, size float32) float32 {
	best := float32(0)
	for _, line := range strings.Split(s, "\n") {
		w := float32(0)
		for _, r := range line {
			if r == '\r' || r == '\n' {
				continue
			}
			switch width.LookupRune(r).Kind() {
			case width.EastAsianWide, width.EastAsianFullwidth:
				w += size
			default:
				w += size * narrowAdvance
			}
		}
		best = max(best, w)
	}
	return best
}

func tableContentWidth(columnWidth, padX float32) float32 {
	return max(1, columnWidth-2*padX)
}

func cellLines(text string, columnWidth, padX float32) int {
	room := tableContentWidth(columnWidth, padX)
	lines := 0
	for _, line := range strings.Split(text, "\n") {
		lines += max(1, int(math.Ceil(float64(textAdvance(line, portrait.Type.Small.Size)/room))))
	}
	return max(1, lines)
}

func (m *readingTable) rowHeight(cells []string, edTok portrait.EditorTokens) float32 {
	lines := 1
	for k, text := range cells {
		if k < len(m.widths) {
			lines = max(lines, cellLines(text, m.widths[k], edTok.TableCellPadX))
		}
	}
	content := float32(lines)*portrait.Type.Small.Leading + 2*edTok.TableCellPadY
	return max(edTok.TableRowMin, content)
}

func (m *readingTable) height(rows [][]string, edTok portrait.EditorTokens) float32 {
	h := float32(0)
	for _, cells := range rows {
		h += m.rowHeight(cells, edTok)
	}
	return h
}
