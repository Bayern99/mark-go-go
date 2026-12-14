package nativeeditor

import (
	"strconv"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func (m *readingTable) showingHandles(c *ui.Context, hovered func() bool, cellFocused func() bool) bool {
	_ = m.tableRev.Get()
	return hovered() || m.selected || cellFocused() || m.focusedCell() || !c.Preferences().Hover()
}

func (m *readingTable) focusedCell() bool {
	for _, row := range m.cells {
		for _, child := range row {
			if child != nil && child.state.Focused() {
				return true
			}
		}
	}
	return false
}

func (m *readingTable) rowSlot(doc *Document, row int, visible func() bool, edTok portrait.EditorTokens) ui.Element {
	slot := ui.Column().Key("row slot "+strconv.Itoa(row)).Style(
		s.Width(edTok.TableGutter), s.NoShrink(true), s.Position(s.Sticky), s.Left(0),
		s.Justify(s.Center), s.Align(s.Center),
	)
	slot.Children(func() {
		ui.Show(visible, func() {
			pinHot := m.rowPin(doc, row, edTok)
			m.tableGrip(doc, tableGripSpec{
				key:      "row grip",
				label:    "Select table row " + strconv.Itoa(row+1),
				selected: func() bool { _ = m.tableRev.Get(); return m.kind == tableRows && m.chosen(cellPosition{row, 0}) },
				shown:    func() bool { return !pinHot.Get() },
				menuPos:  func() cellPosition { return cellPosition{row: row, col: m.anchor.col} },
				focusPos: cellPosition{row: row, col: 0},
				onSelect: func() { m.selectRows(row, row) },
				onExtend: func() { m.extendRows(row) },
			}, edTok)
		})
	})
	return slot
}

func (m *readingTable) rowPin(doc *Document, row int, edTok portrait.EditorTokens) *ui.Signal[bool] {
	label := "Insert table row below row " + strconv.Itoa(row+1)
	zone := ui.Box().Key("row pin").Style(
		s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Width(s.Fill), s.Height(edTok.TableInsertZone),
	).Label(label).Role(ui.RoleButton).KeepFocus()
	return m.insertPin(doc, zone, true, func() tableOp {
		return tableOp{kind: tableInsertRowBelow, row: row, col: m.anchor.col}
	}, edTok)
}

func (m *readingTable) columnSlot(doc *Document, col int, visible func() bool, edTok portrait.EditorTokens) ui.Element {
	slot := ui.Column().Key("column slot "+strconv.Itoa(col)).Style(
		s.Width(func() float32 {
			_ = m.tableRev.Get()
			if col < len(m.widths) {
				return m.widths[col]
			}
			return edTok.TableColumnMin
		}),
		s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
	)
	slot.Children(func() {
		ui.Show(visible, func() {
			pinHot := m.columnPin(doc, col, edTok)
			m.tableGrip(doc, tableGripSpec{
				key:      "column grip",
				label:    "Select table column " + strconv.Itoa(col+1),
				selected: func() bool { _ = m.tableRev.Get(); return m.kind == tableCols && m.chosen(cellPosition{0, col}) },
				shown:    func() bool { return !pinHot.Get() },
				menuPos:  func() cellPosition { return cellPosition{row: m.anchor.row, col: col} },
				focusPos: cellPosition{row: 0, col: col},
				onSelect: func() { m.selectColumns(col, col) },
				onExtend: func() { m.extendColumns(col) },
			}, edTok)
		})
	})
	return slot
}

type tableGripSpec struct {
	key      string
	label    string
	selected func() bool
	shown    func() bool
	menuPos  func() cellPosition
	focusPos cellPosition
	onSelect func()
	onExtend func()
}

func (m *readingTable) tableGrip(doc *Document, spec tableGripSpec, edTok portrait.EditorTokens) {
	c := ui.Current()
	grip := ui.Box().Key(spec.key).Style(
		s.Width(edTok.TableHandle),
		s.Height(edTok.TableHandle),
		s.Radius(portrait.Radii.XS),
		s.Background(func() s.Color {
			tok := portrait.TokensOf(c)
			if spec.selected() {
				return tok.Colors.Accent
			}
			return tok.Colors.LineStrong
		}),
		s.Opacity(func() float32 {
			if spec.shown() {
				return 1
			}
			return 0
		}),
	).Label(spec.label).Role(ui.RoleButton).KeepFocus().IgnoreInput(func() bool { return !spec.shown() }).AccessHidden(func() bool { return !spec.shown() })
	m.bindTableContextMenu(doc, grip, spec.menuPos)
	grip.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		if ev.Mods&ui.Shift != 0 {
			spec.onExtend()
		} else {
			spec.onSelect()
		}
		if len(m.composing) == 0 {
			m.focusSelectionAnchor(spec.focusPos)
		}
		m.bump()
	})
}

func (m *readingTable) bindTableContextMenu(doc *Document, target ui.Element, pos func() cellPosition) {
	open := ui.NewSignal(false)
	portrait.ContextMenu(target, open, func(menu *portrait.MenuBuilder) {
		if len(m.composing) != 0 {
			return
		}
		m.menuItems(doc, menu, pos())
	})
}

func (m *readingTable) columnPin(doc *Document, col int, edTok portrait.EditorTokens) *ui.Signal[bool] {
	label := "Insert table column right of column " + strconv.Itoa(col+1)
	zone := ui.Box().Key("column pin").Style(
		s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(edTok.TableInsertZone),
	).Label(label).Role(ui.RoleButton).KeepFocus()
	return m.insertPin(doc, zone, false, func() tableOp {
		return tableOp{kind: tableInsertColumnRight, col: col, row: m.anchor.row}
	}, edTok)
}

func (m *readingTable) insertPin(doc *Document, zone ui.Element, horizontal bool, op func() tableOp, edTok portrait.EditorTokens) *ui.Signal[bool] {
	hot := ui.NewSignal(false)
	zone.OnHover(func(in bool) {
		hot.Set(in)
		doc.state.Refresh()
	})
	zone.Children(func() {
		ui.Show(hot, func() {
			accentBg := portrait.BackgroundStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Accent })
			var lineStyle, pinStyle s.Attr
			if horizontal {
				lineStyle = s.Of(s.Position(s.Absolute), accentBg, s.Left(0), s.Right(0), s.Bottom(0), s.Height(edTok.TableIndicator))
				pinStyle = s.Of(
					s.Position(s.Absolute), s.Radius(portrait.Radii.Pill), accentBg,
					s.Left((edTok.TableGutter-edTok.TablePin)/2), s.Bottom(edTok.TableIndicator),
					s.Width(edTok.TablePin), s.Height(edTok.TablePin),
				)
			} else {
				lineStyle = s.Of(s.Position(s.Absolute), accentBg, s.Top(0), s.Bottom(0), s.Right(0), s.Width(edTok.TableIndicator))
				pinStyle = s.Of(
					s.Position(s.Absolute), s.Radius(portrait.Radii.Pill), accentBg,
					s.Top((edTok.TableGutter-edTok.TablePin)/2), s.Right(edTok.TableIndicator),
					s.Width(edTok.TablePin), s.Height(edTok.TablePin),
				)
			}
			ui.Box().Key("insert line").Style(lineStyle).IgnoreInput(true).AccessHidden(true)
			pin := ui.Box().Key("insert pin").Style(pinStyle).IgnoreInput(true).AccessHidden(true)
			pin.Children(func() {
				ui.Row().Key("insert glyph").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					portrait.Glyph(portrait.IconPlus, portrait.IconSizes.XS, s.Palette.AccentText)
				})
			})
		})
	})
	m.bindTableContextMenu(doc, zone, func() cellPosition {
		cur := op()
		return cellPosition{row: cur.row, col: cur.col}
	})
	zone.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		m.editTable(doc, op())
		m.bump()
	})
	return hot
}

func (m *readingTable) extendRows(row int) {
	if m.selected && m.kind == tableRows {
		m.selectRows(m.anchor.row, row)
		return
	}
	m.selectRows(row, row)
}

func (m *readingTable) extendColumns(col int) {
	if m.selected && m.kind == tableCols {
		m.selectColumns(m.anchor.col, col)
		return
	}
	m.selectColumns(col, col)
}

func (m *readingTable) menuItems(doc *Document, menu *portrait.MenuBuilder, pos cellPosition) {
	locked := doc.state.ReadOnly || len(m.composing) != 0
	columns := m.columns()
	row, col := pos.row, clamp(pos.col, 0, max(0, columns-1))
	menu.Item(portrait.MenuItemSpec{Label: "Insert Row Above", Icon: portrait.IconPlus, Disabled: locked || row == 0}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableInsertRowAbove, row: row, col: col})
	})
	menu.Item(portrait.MenuItemSpec{Label: "Insert Row Below", Icon: portrait.IconPlus, Disabled: locked}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableInsertRowBelow, row: row, col: col})
	})
	menu.Item(portrait.MenuItemSpec{Label: "Insert Column Left", Icon: portrait.IconPlus, Disabled: locked}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableInsertColumnLeft, row: row, col: col})
	})
	menu.Item(portrait.MenuItemSpec{Label: "Insert Column Right", Icon: portrait.IconPlus, Disabled: locked}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableInsertColumnRight, row: row, col: col})
	})
	menu.Separator()
	for _, align := range []struct {
		label string
		align parser.Align
	}{
		{"Align Left", parser.AlignLeft},
		{"Align Center", parser.AlignCenter},
		{"Align Right", parser.AlignRight},
	} {
		align := align
		current := col < len(m.aligns) && m.aligns[col] == align.align
		menu.Radio(portrait.MenuItemSpec{Label: align.label, Disabled: locked}, current).OnClick(func() {
			m.editTable(doc, tableOp{kind: tableAlignColumn, row: row, col: col, align: align.align})
		})
	}
	menu.Separator()
	menu.Item(portrait.MenuItemSpec{Label: "Clear Cells"}).Disabled(func() bool {
		_ = m.tableRev.Get()
		return doc.state.ReadOnly || len(m.composing) != 0 || !m.selected
	}).OnClick(func() {
		m.clearCells(doc)
	})
	menu.Item(portrait.MenuItemSpec{Label: "Delete Row", Icon: portrait.IconTrash, Danger: true, Disabled: locked || row == 0}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableDeleteRow, row: row, col: col})
	})
	menu.Item(portrait.MenuItemSpec{Label: "Delete Column", Icon: portrait.IconTrash, Danger: true, Disabled: locked || columns <= 1}).OnClick(func() {
		m.editTable(doc, tableOp{kind: tableDeleteColumn, row: row, col: col})
	})
}
