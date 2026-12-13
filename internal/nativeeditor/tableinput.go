package nativeeditor

import (
	"math"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type tableSelectionKind uint8

const (
	tableRange tableSelectionKind = iota
	tableRows
	tableCols
)

type cellStep struct{ row, col int }

var (
	stepForward  = cellStep{col: 1}
	stepBackward = cellStep{col: -1}
	stepUp       = cellStep{row: -1}
	stepDown     = cellStep{row: 1}
)

type pendingCellMove struct {
	child *Document
	from  cellPosition
	step  cellStep
}

func cellStepForKey(ev editor.InputEvent) (cellStep, bool) {
	switch ev.Key {
	case ui.KeyTab:
		switch ev.Mods {
		case 0:
			return stepForward, true
		case ui.Shift:
			return stepBackward, true
		}
	case ui.KeyUp:
		if ev.Mods == 0 {
			return stepUp, true
		}
	case ui.KeyDown:
		if ev.Mods == 0 {
			return stepDown, true
		}
	}
	return cellStep{}, false
}

func (m *readingTable) selectCells(from, to cellPosition) {
	m.kind, m.anchor, m.head = tableRange, from, to
	m.selected = from != to
	m.bump()
}

func (m *readingTable) selectRows(from, to int) {
	m.kind = tableRows
	m.anchor = cellPosition{row: from, col: 0}
	m.head = cellPosition{row: to, col: max(0, m.columns()-1)}
	m.selected = true
	m.bump()
}

func (m *readingTable) selectColumns(from, to int) {
	m.kind = tableCols
	m.anchor = cellPosition{row: 0, col: from}
	m.head = cellPosition{row: max(0, len(m.cells)-1), col: to}
	m.selected = true
	m.bump()
}

func (m *readingTable) columns() int { return len(m.widths) }

func (m *readingTable) cellAt(pos cellPosition) *Document {
	if pos.row < 0 || pos.col < 0 || pos.row >= len(m.cells) || pos.col >= len(m.cells[pos.row]) {
		return nil
	}
	return m.cells[pos.row][pos.col]
}

func (m *readingTable) selectedBounds() (top, bottom, left, right int, ok bool) {
	if !m.selected || len(m.cells) == 0 || m.columns() == 0 {
		return 0, 0, 0, 0, false
	}
	top, bottom = min(m.anchor.row, m.head.row), max(m.anchor.row, m.head.row)
	left, right = min(m.anchor.col, m.head.col), max(m.anchor.col, m.head.col)
	switch m.kind {
	case tableRows:
		left, right = 0, m.columns()-1
	case tableCols:
		top, bottom = 0, len(m.cells)-1
	}
	top, bottom = clamp(top, 0, len(m.cells)-1), clamp(bottom, 0, len(m.cells)-1)
	left, right = clamp(left, 0, m.columns()-1), clamp(right, 0, m.columns()-1)
	return top, bottom, left, right, top <= bottom && left <= right
}

func (m *readingTable) chosen(pos cellPosition) bool {
	top, bottom, left, right, ok := m.selectedBounds()
	return ok && pos.row >= top && pos.row <= bottom && pos.col >= left && pos.col <= right
}

func (m *readingTable) navigate(doc *Document, child *Document, from cellPosition, step cellStep) bool {
	if step == stepUp || step == stepDown {
		row, rows, ok := cellVisualRow(child)
		if !ok || step == stepUp && row > 0 || step == stepDown && row < rows-1 {
			return false
		}
	}
	return m.move(doc, from, step)
}

func (m *readingTable) move(doc *Document, from cellPosition, step cellStep) bool {
	if step.row != 0 {
		if target, ok := m.vertical(from, step.row); ok {
			m.focusCell(target)
		}
		return true
	}
	if target, ok := m.neighbour(from, step.col > 0); ok {
		m.focusCell(target)
	} else if step.col > 0 && from.row+1 >= len(m.cells) {
		m.appendRow(doc)
	}
	return true
}

func (m *readingTable) appendRow(doc *Document) bool {
	rows := len(m.cells)
	if rows == 0 {
		return false
	}
	return m.editTable(doc, tableOp{kind: tableInsertRowBelow, row: rows - 1, col: m.anchor.col})
}

func (m *readingTable) vertical(from cellPosition, delta int) (cellPosition, bool) {
	for row := from.row + delta; row >= 0 && row < len(m.cells); row += delta {
		pos := cellPosition{row, from.col}
		if m.cellAt(pos) != nil {
			return pos, true
		}
	}
	return from, false
}

func (m *readingTable) neighbour(from cellPosition, forward bool) (cellPosition, bool) {
	columns := m.columns()
	if columns == 0 {
		return from, false
	}
	at := from.row*columns + from.col
	for {
		if forward {
			at++
		} else {
			at--
		}
		if at < 0 || at >= len(m.cells)*columns {
			return from, false
		}
		pos := cellPosition{row: at / columns, col: at % columns}
		if m.cellAt(pos) != nil {
			return pos, true
		}
	}
}

func (m *readingTable) focusCell(pos cellPosition) {
	child := m.cellAt(pos)
	if child == nil {
		return
	}
	m.kind = tableRange
	m.anchor, m.head = pos, pos
	m.selected, m.dragging = false, false
	m.focus = child
	m.bump()
}

func (m *readingTable) focusSelectionAnchor(pos cellPosition) {
	if child := m.cellAt(pos); child != nil {
		m.focus = child
		m.bump()
		return
	}
	top, bottom, left, right, ok := m.selectedBounds()
	if !ok {
		return
	}
	for r := top; r <= bottom; r++ {
		for k := left; k <= right; k++ {
			if child := m.cellAt(cellPosition{r, k}); child != nil {
				m.focus = child
				m.bump()
				return
			}
		}
	}
}

func cellVisualRow(child *Document) (row, rows int, ok bool) {
	sel := child.state.Selection()
	if sel.Anchor != sel.Head || child.state.Composing() {
		return 0, 0, false
	}
	caret, ok := child.state.Rect(sel.Head)
	if !ok || caret.H <= 0 {
		return 0, 0, false
	}
	line := child.state.Buffer.Pos(sel.Head).Line
	top := float32(child.state.LineTop(line))
	height := float32(child.state.LineTop(line+1)) - top
	rows = max(1, int(math.Round(float64(height/caret.H))))
	row = clamp(int(math.Round(float64((caret.Y-top)/caret.H))), 0, rows-1)
	return row, rows, true
}

func (m *readingTable) clearCells(doc *Document) bool {
	if doc.state.ReadOnly || doc.Version() != m.version {
		return true
	}
	top, bottom, left, right, ok := m.selectedBounds()
	if !ok {
		return false
	}
	snap := doc.state.Buffer.Snapshot()
	idx := doc.sourceIndex()
	type rowReplacement struct {
		start, end int
		old, next  string
	}
	var edits []rowReplacement
	for row := max(top, 0); row <= bottom && row < len(m.spans); row++ {
		if len(m.spans[row]) == 0 {
			continue
		}
		lineNum := snap.LineOf(m.spans[row][0].start)
		lineStart := idx.rawAtEditor(snap.LineStart(lineNum))
		lineEnd := idx.rawAtEditor(snap.LineEnd(lineNum))
		if lineEnd < lineStart || lineEnd > len(idx.raw) {
			continue
		}
		rawLine := idx.raw[lineStart:lineEnd]
		origPrefix, origBody := splitTableLinePrefix(rawLine)
		want := tableRowCellTexts(origBody)
		updated := rawLine
		changed := false
		for col := min(right, len(m.spans[row])-1); col >= max(left, 0); col-- {
			cell := m.spans[row][col]
			if cell.end <= cell.start {
				continue
			}
			a, z := idx.rawAtEditor(cell.start)-lineStart, idx.rawAtEditor(cell.end)-lineStart
			if a < 0 || z > len(updated) || z <= a || !validByteBoundary(updated, a) || !validByteBoundary(updated, z) {
				continue
			}
			updated = updated[:a] + updated[z:]
			if col < len(want) {
				want[col] = ""
			}
			changed = true
		}
		if !changed {
			continue
		}
		if row == 0 {
			for len(want) < m.columns() {
				want = append(want, "")
			}
		}
		updatedBody := updated
		if len(origPrefix) <= len(updated) {
			updatedBody = updated[len(origPrefix):]
		}
		updated = origPrefix + ensureTableRowCells(updatedBody, want, row == 0)
		if updated == rawLine {
			continue
		}
		prefixLen := tableCommonPrefix(rawLine, updated)
		for prefixLen > 0 && ((prefixLen < len(rawLine) && !utf8.RuneStart(rawLine[prefixLen])) || (prefixLen < len(updated) && !utf8.RuneStart(updated[prefixLen]))) {
			prefixLen--
		}
		suffixLen := tableCommonSuffix(rawLine[prefixLen:], updated[prefixLen:])
		for suffixLen > 0 && (!utf8.RuneStart(rawLine[len(rawLine)-suffixLen]) || !utf8.RuneStart(updated[len(updated)-suffixLen])) {
			suffixLen--
		}
		a, z := lineStart+prefixLen, lineEnd-suffixLen
		edits = append(edits, rowReplacement{
			start: a,
			end:   z,
			old:   idx.raw[a:z],
			next:  updated[prefixLen : len(updated)-suffixLen],
		})
	}
	if len(edits) == 0 {
		return true
	}
	doc.state.Buffer.Transact(func() {
		for i := len(edits) - 1; i >= 0; i-- {
			e := edits[i]
			_ = doc.Apply(doc.Version(), e.start, e.end, e.old, e.next)
		}
	})
	return true
}

func (m *readingTable) shaped(rows, columns int) bool {
	if len(m.cells) != rows {
		return false
	}
	for _, row := range m.cells {
		if len(row) != columns {
			return false
		}
	}
	return true
}

func (m *readingTable) resize(doc *Document, rows, columns int) {
	lost := m.selected && (m.anchor.row >= rows || m.anchor.col >= columns || m.head.row >= rows || m.head.col >= columns)
	for row := rows; row < len(m.cells); row++ {
		for _, child := range m.cells[row] {
			m.retire(doc, child)
		}
		clear(m.cells[row])
	}
	for row := range min(rows, len(m.cells)) {
		keep := min(columns, len(m.cells[row]))
		for _, child := range m.cells[row][keep:] {
			m.retire(doc, child)
		}
		clear(m.cells[row][keep:])
		m.cells[row] = m.cells[row][:keep]
		for len(m.cells[row]) < columns {
			m.cells[row] = append(m.cells[row], nil)
		}
	}
	for len(m.cells) < rows {
		m.cells = append(m.cells, make([]*Document, columns))
	}
	clear(m.cells[rows:])
	m.cells = m.cells[:rows]
	for pos := range m.cellEls {
		if pos.row >= rows || pos.col >= columns {
			delete(m.cellEls, pos)
		}
	}
	for pos := range m.cellMenus {
		if pos.row >= rows || pos.col >= columns {
			delete(m.cellMenus, pos)
		}
	}
	if rows <= 0 || columns <= 0 {
		m.anchor, m.head = cellPosition{}, cellPosition{}
		m.selected, m.dragging = false, false
		return
	}
	if lost {
		m.selected, m.dragging = false, false
	}
	m.anchor = cellPosition{row: clamp(m.anchor.row, 0, rows-1), col: clamp(m.anchor.col, 0, columns-1)}
	m.head = cellPosition{row: clamp(m.head.row, 0, rows-1), col: clamp(m.head.col, 0, columns-1)}
	if m.selected && m.kind == tableRange && m.anchor == m.head {
		m.selected = false
	}
}

func (m *readingTable) retire(doc *Document, child *Document) {
	if child == nil {
		return
	}
	if _, ok := m.composing[child]; ok {
		doc.state.Buffer.EndComposition(&child.state)
		delete(m.composing, child)
	}
	if m.focus == child {
		m.focus = nil
	}
	if pending := m.pending; pending != nil && pending.child == child {
		m.pending = nil
	}
}

func clamp(v, low, high int) int {
	if high < low {
		return low
	}
	return max(low, min(v, high))
}
