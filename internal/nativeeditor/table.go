package nativeeditor

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type readingTable struct {
	owner                        *Document
	signature, preferenceKey     string
	seen, version, widthStateID  uint64
	scroll                       *ui.ScrollState
	tableRev                     *ui.Signal[uint64]
	focus                        *Document
	cells                        [][]*Document
	spans                        [][]tableCell
	composing                    map[*Document]tableCell
	pending                      *pendingCellMove
	widths                       []float32
	minimum                      []float32
	manual                       bool
	aligns                       []parser.Align
	numeric                      []bool
	rawStart, rawEnd             int
	target                       cellPosition
	hasTarget                    bool
	pendingEdit                  *tableEdit
	resave                       bool
	cellEls                      map[cellPosition]ui.Element
	cellMenus                    map[cellPosition]*ui.Signal[bool]
	kind                         tableSelectionKind
	anchor, head                 cellPosition
	dragging, selected           bool
	dragX, leftWidth, rightWidth float32
	dragCol, hoverCol            int
}

type tableCell struct {
	start, end int
	raw        string
}

func (m *readingTable) bump() {
	if m.tableRev != nil {
		m.tableRev.Set(m.tableRev.Peek() + 1)
	}
	if m.owner != nil {
		m.owner.state.Refresh()
	}
}

func tableCellEdges(row, col int) (top, right, bottom, left bool) {
	return row == 0, true, true, col == 0
}

func tableTextAlign(align parser.Align) editor.TextAlign {
	switch align {
	case parser.AlignCenter:
		return editor.AlignCenter
	case parser.AlignRight:
		return editor.AlignRight
	default:
		return editor.AlignLeft
	}
}

func (p *previewLayout) standIn(snap previewText, start, end int, visible string, block editor.Block) {
	block.Interactive = true
	p.hideLines(snap, start, end, visible, block)
}

func (p *previewLayout) table(snap previewText, idx, ordinal int) {
	doc := p.owner
	edTok := p.activeEditorTokens()
	if doc.tables == nil {
		doc.tables = map[int]*readingTable{}
	}
	b := p.document.Block(idx)
	if pending := doc.tables[b.Start]; pending != nil {
		pending.settle(doc, edTok)
	}
	ncols := len(b.Align)
	if ncols == 0 {
		return
	}
	rows := [][]tableCell{}
	var visible []string
	var labels [][]string
	for row := range p.document.Children(idx) {
		var cells []tableCell
		var text []string
		for col := range p.document.Children(row) {
			cell := p.document.Block(col)
			from, end := cell.Start, cell.End
			if p.document.LineCount(col) > 0 {
				content, at := p.document.Line(col, 0)
				from, end = at, at+len(content)
			}
			if from < 0 || end > snap.Len() || end < from {
				continue
			}
			raw := snap.Slice(from, end)
			cells = append(cells, tableCell{from, end, raw})
			text = append(text, inlineText(p.document, col))
		}
		rows = append(rows, cells)
		labels = append(labels, text)
		visible = append(visible, strings.Join(text, "\t"))
	}
	sig := tableSignature(ncols, labels)
	preferenceKey := tablePreferenceKey(ordinal, ncols, firstTableRow(labels))
	model := doc.tables[b.Start]
	if model == nil {
		for old, t := range doc.tables {
			if (t.signature == sig || t.preferenceKey == preferenceKey) && t.seen != p.version {
				model = t
				delete(doc.tables, old)
				doc.tables[b.Start] = model
				break
			}
		}
	}
	curStateID := doc.state.Buffer.UndoStateID()
	if model == nil || len(model.widths) != ncols {
		model = &readingTable{
			scroll:    ui.NewScrollState(),
			tableRev:  ui.NewSignal(uint64(0)),
			cellEls:   map[cellPosition]ui.Element{},
			cellMenus: map[cellPosition]*ui.Signal[bool]{},
			widths:    make([]float32, ncols),
			minimum:   make([]float32, ncols),
			dragCol:   -1,
			hoverCol:  -1,
		}
		for i := range model.widths {
			model.minimum[i] = edTok.TableColumnMin
			for _, text := range labels {
				if i < len(text) {
					model.minimum[i] = max(model.minimum[i], min(edTok.TableColumnMax, 2*edTok.TableCellPadX+textAdvance(text[i], portrait.Type.Small.Size)))
				}
			}
		}
		model.owner = doc
		model.signature = sig
		model.preferenceKey = preferenceKey
		model.fit(edTok.Column)
		if !doc.restoreTableHistory(curStateID, model, edTok.TableColumnResizeMin) {
			doc.preferences.restoreTable(model, edTok.TableColumnResizeMin)
		}
		doc.tables[b.Start] = model
	} else if curStateID != model.widthStateID && !model.resave {
		model.owner = doc
		model.signature = sig
		model.preferenceKey = preferenceKey
		doc.restoreTableHistoryExact(curStateID, model, edTok.TableColumnResizeMin)
	}
	if model.scroll == nil {
		model.scroll = ui.NewScrollState()
	}
	if model.tableRev == nil {
		model.tableRev = ui.NewSignal(uint64(0))
	}
	if model.cellEls == nil {
		model.cellEls = map[cellPosition]ui.Element{}
	}
	if model.cellMenus == nil {
		model.cellMenus = map[cellPosition]*ui.Signal[bool]{}
	}
	model.owner = doc
	model.signature = sig
	model.preferenceKey = preferenceKey
	model.widthStateID = curStateID
	model.aligns = append(model.aligns[:0], b.Align...)
	model.numeric = numericColumns(labels, ncols)
	model.rawStart, model.rawEnd = b.Start, snap.LineEnd(snap.LineOf(b.End))
	if model.manual {
		doc.recordTableWidths(curStateID, preferenceKey, model.widths)
	}
	model.seen, model.version = p.version, p.version
	if !model.shaped(len(rows), ncols) {
		model.resize(doc, len(rows), ncols)
	}
	model.spans = rows
	for r, cells := range rows {
		for k, cell := range cells {
			if k >= ncols {
				break
			}
			child := model.cells[r][k]
			if child == nil {
				child = newTableCell(cell.raw)
				model.cells[r][k] = child
			} else if !cellMatches(child.Source(), cell.raw) {
				child.Reload(cell.raw)
			}
		}
		for k := len(cells); k < ncols; k++ {
			model.retire(doc, model.cells[r][k])
			model.cells[r][k] = nil
		}
	}
	gutter := edTok.TableGutter
	width := float32(0)
	for _, w := range model.widths {
		width += w
	}
	aligns := append([]parser.Align(nil), b.Align...)
	p.standIn(snap, b.Start, snap.LineEnd(snap.LineOf(b.End)), strings.Join(visible, "\n"), editor.Block{
		Label:  "Markdown table",
		Width:  width,
		Height: model.height(labels, edTok) + gutter,
		Content: func(e ui.Element, _ editor.Block) {
			c := ui.Current()
			size := c.Size()
			blockHovered := ui.NewSignal(false)
			viewportHovered := ui.NewSignal(false)
			focusedCount := ui.NewSignal(0)
			e.OnHover(func(in bool) { blockHovered.Set(in) })
			availWidth := func() float32 {
				winW := size.Get().Width
				if winW > 0 {
					room := max(0, winW-edTok.GutterLeft-edTok.GutterRight)
					if room < edTok.Column {
						return room
					}
					return edTok.Column
				}
				if avail := e.LayoutBounds().W; avail > 0 {
					return avail
				}
				return edTok.Column
			}
			if avail := ui.Untrack(availWidth); !model.manual && model.dragCol < 0 && avail > 0 {
				model.fit(avail)
			}
			cellHeights := map[cellPosition]*ui.Signal[float32]{}
			syncCellHeights := func() {
				changed := false
				for pos, sig := range cellHeights {
					child := model.cellAt(pos)
					if child == nil {
						continue
					}
					if r, ok := child.state.Rect(child.state.Buffer.Len()); ok {
						wantH := r.Y + r.H
						if wantH > 0 && sig.Peek() != wantH {
							sig.Set(wantH)
							changed = true
						}
					}
				}
				if changed {
					doc.state.Refresh()
				}
			}
			refitFrames := 1
			refitLoop := ui.OnFrame(func(ui.Frame) bool {
				syncCellHeights()
				refitFrames--
				return refitFrames > 0
			})
			scheduleRefit := func() {
				refitFrames = 2
				refitLoop.Start()
			}
			ui.Watch(model.tableRev.Get, func(cur, prev uint64) {
				if cur != prev {
					scheduleRefit()
				}
			})
			ui.Watch(func() float32 { return size.Get().Width }, func(_, _ float32) {
				avail := availWidth()
				if !model.manual && model.dragCol < 0 && avail > 0 {
					model.fit(avail)
					model.bump()
				}
			})
			gridWidthFn := func() float32 {
				_ = model.tableRev.Get()
				gw := gutter
				for _, w := range model.widths {
					gw += w
				}
				return gw
			}
			viewWidthFn := func() float32 {
				gw := gridWidthFn()
				avail := availWidth()
				if avail > 0 && avail+gutter < gw {
					return avail + gutter
				}
				return gw
			}
			handlesFn := func() bool {
				return model.showingHandles(c, func() bool {
					return blockHovered.Get() || viewportHovered.Get()
				}, func() bool {
					return focusedCount.Get() > 0
				})
			}
			ui.Watch(handlesFn, func(_, _ bool) {
				doc.state.Refresh()
			})
			e.Children(func() {
				viewport := ui.Column().Style(
					style.Width(viewWidthFn),
					style.Margin(0, 0, 0, -gutter),
				)
				viewport.OnHover(func(in bool) { viewportHovered.Set(in) })
				viewport.Children(func() {
					ui.ScrollView().Style(
						style.Direction(style.Horizontal),
						style.Overflow(style.ScrollX),
						style.Width(style.Fill),
					).TrackScroll(model.scroll).Children(func() {
						ui.Column().Style(style.Width(gridWidthFn), style.NoShrink(true)).Role(ui.RoleTable).Children(func() {
							ui.Row().Key("column handles").Style(style.Height(gutter), style.Align(style.Stretch)).Children(func() {
								ui.Box().Key("corner").Style(style.Width(gutter), style.NoShrink(true), style.Position(style.Sticky), style.Left(0))
								for k := range model.widths {
									model.columnSlot(doc, k, handlesFn, edTok)
								}
							})
							lastRow := len(rows) - 1
							rad := edTok.TableRadius
							for r, cells := range rows {
								r := r
								ui.Row().Key(r).Style(style.MinHeight(edTok.TableRowMin), style.Align(style.Stretch)).Role(ui.RoleRow).Children(func() {
									model.rowSlot(doc, r, handlesFn, edTok)
									for k, cell := range cells {
										if k >= ncols {
											break
										}
										k, cell := k, cell
										child := model.cells[r][k]
										pos := cellPosition{r, k}
										var tl, tr, br, bl float32
										if r == 0 && k == 0 {
											tl = rad
										}
										if r == 0 && k == ncols-1 {
											tr = rad
										}
										if r == lastRow && k == ncols-1 {
											br = rad
										}
										if r == lastRow && k == 0 {
											bl = rad
										}
										top, right, bottom, left := tableCellEdges(r, k)
										hairline := edTok.Hairline / 2
										boxAttrs := []style.Attr{
											style.Width(func() float32 {
												_ = model.tableRev.Get()
												if k < len(model.widths) {
													return model.widths[k]
												}
												return edTok.TableColumnMin
											}),
											style.NoShrink(true),
											style.Padding(edTok.TableCellPadY, edTok.TableCellPadX),
											style.Justify(style.Center),
											style.Dynamic(func() style.Attr {
												_ = model.tableRev.Get()
												tok := portrait.TokensOf(c)
												line := tok.Colors.Line
												bottomLine := line
												if r == 0 {
													bottomLine = tok.Colors.Focus
												}
												var shadows []style.BoxShadow
												if top {
													shadows = append(shadows, style.BoxShadow{X: 0, Y: hairline, Color: line, Inset: true})
												}
												if right {
													shadows = append(shadows, style.BoxShadow{X: -hairline, Y: 0, Color: line, Inset: true})
												}
												if bottom {
													shadows = append(shadows, style.BoxShadow{X: 0, Y: -hairline, Color: bottomLine, Inset: true})
												}
												if left {
													shadows = append(shadows, style.BoxShadow{X: hairline, Y: 0, Color: line, Inset: true})
												}
												bg := style.Transparent
												if r == 0 {
													bg = tok.Colors.AccentSoft
												}
												if model.chosen(pos) {
													bg = style.Palette.Selection
												}
												return style.Of(style.Background(bg), style.Shadow(shadows))
											}),
										}
										if tl != 0 || tr != 0 || br != 0 || bl != 0 {
											boxAttrs = append(boxAttrs, style.Radius(tl, tr, br, bl), style.Overflow(style.Clip))
										}
										box := ui.Column().Key(k).Style(boxAttrs...)
										if r == 0 {
											box.Role(ui.RoleColumnHeader)
										} else {
											box.Role(ui.RoleCell)
										}
										boxMenuOpen := ui.NewSignal(false)
										cellMenuOpen := ui.NewSignal(false)
										model.cellMenus[pos] = cellMenuOpen
										portrait.ContextMenu(box, boxMenuOpen, func(menu *portrait.MenuBuilder) {
											if len(model.composing) != 0 || child.state.Composing() {
												return
											}
											model.menuItems(doc, menu, pos)
										})
										watchMenu := func(sig *ui.Signal[bool]) {
											ui.Watch(sig.Get, func(open, was bool) {
												if open && !was {
													if len(model.composing) != 0 || child.state.Composing() {
														sig.Set(false)
														return
													}
													if !model.chosen(pos) {
														model.selected = false
														model.anchor, model.head = pos, pos
														model.kind = tableRange
													}
													return
												}
												if was && !open {
													if target := model.cellAt(pos); target != nil {
														model.focus = target
														model.bump()
													}
												}
											})
										}
										watchMenu(boxMenuOpen)
										watchMenu(cellMenuOpen)
										box.Children(func() {
											configureCell := func(theme *ui.Theme) bool {
												tok := portrait.TokensForTheme(theme)
												cellTheme := documentTheme(theme, Preview)
												cellTheme.Background = portrait.Clear
												child.state.ReadOnly = doc.state.ReadOnly
												changed := child.prepareViewFor(c, tok, edTok)
												child.state.Label = fmt.Sprintf("Table row %d column %d", r+1, k+1)
												child.state.Theme = cellTheme
												if r == 0 {
													child.state.Font.Weight = 600
												} else if model.numericColumn(k) {
													child.state.Font.Features = tabularFigures
												}
												child.state.FitContent = true
												child.state.SetTextAlign(tableTextAlign(aligns[k]))
												child.state.OnInput = model.cellInput(child, pos, doc, c)
												return changed
											}
											ui.Untrack(func() struct{} {
												configureCell(c.Theme())
												return struct{}{}
											})
											cellH := ui.NewSignal[float32](0)
											cellHeights[pos] = cellH
											field := editor.View(&child.state).Style(
												style.Width(func() float32 {
													_ = model.tableRev.Get()
													if k < len(model.widths) {
														return tableContentWidth(model.widths[k], edTok.TableCellPadX)
													}
													return tableContentWidth(edTok.TableColumnMin, edTok.TableCellPadX)
												}),
												style.MinHeight(cellH.Get),
											)
											portrait.ContextMenu(field, cellMenuOpen, func(menu *portrait.MenuBuilder) {
												if len(model.composing) != 0 || child.state.Composing() {
													return
												}
												model.menuItems(doc, menu, pos)
											})
											model.cellEls[pos] = field
											cellFocused := ui.NewSignal(false)
											field.OnFocus(func(in bool) {
												prev := cellFocused.Peek()
												if prev == in {
													return
												}
												cellFocused.Set(in)
												if in {
													focusedCount.Set(focusedCount.Peek() + 1)
												} else {
													focusedCount.Set(max(0, focusedCount.Peek()-1))
												}
											})
											field.ObserveInput(func(ev ui.InputEvent) {
												if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
													model.focus = child
													model.kind = tableRange
													model.pending = nil
													model.anchor, model.head, model.dragging, model.selected = pos, pos, true, false
													model.bump()
												}
											})
											if model.hasTarget && model.target == pos {
												model.hasTarget = false
												model.focus = child
											}
											if _, composing := model.composing[child]; composing {
												model.focus = child
											}
											if model.focus == child {
												field.AutoFocus()
												model.focus = nil
											}
											type cellKey struct {
												ver      uint64
												sel      editor.Selection
												focused  bool
												tableRev uint64
												theme    *ui.Theme
											}
											lastTheme := ui.Untrack(c.Theme)
											ui.Watch(func() cellKey {
												return cellKey{
													ver:      child.state.Version(),
													sel:      child.state.Selection(),
													focused:  cellFocused.Get(),
													tableRev: model.tableRev.Get(),
													theme:    c.Theme(),
												}
											}, func(cur, prev cellKey) {
												themeChanged := cur.theme != lastTheme
												if themeChanged {
													lastTheme = cur.theme
												}
												if configureCell(cur.theme) || themeChanged || cur.tableRev != prev.tableRev {
													child.state.Refresh()
													if cur.tableRev != prev.tableRev {
														c.Post(func() {
															child.state.Refresh()
															if model.owner != nil {
																model.owner.state.Refresh()
															}
														})
													}
												}
												if model.hasTarget && model.target == pos {
													model.hasTarget = false
													model.focus = child
												}
												if model.focus == child {
													model.focus = nil
													if field.Valid() {
														field.Focus(ui.FocusOptions{PreventScroll: true})
													}
												}
												_, wasComposing := model.composing[child]
												composing := child.state.Composing()
												var owner any
												if composing || wasComposing {
													owner = &child.state
												}
												curCell := cell
												if r < len(model.spans) && k < len(model.spans[r]) {
													curCell = model.spans[r][k]
												}
												if composing {
													if model.composing == nil {
														model.composing = make(map[*Document]tableCell)
													}
													model.composing[child] = curCell
												}
												if next := child.Source(); next != curCell.raw && model.version == doc.Version() {
													replacement := escapeCell(next)
													if replacement != curCell.raw {
														if cur.focused || field.Focused() {
															model.focus = child
														}
														idx := doc.sourceIndex()
														a, z := idx.rawAtEditor(curCell.start), idx.rawAtEditor(curCell.end)
														if err := doc.apply(model.version, a, z, idx.raw[a:z], replacement, owner); err != nil {
															child.Reload(curCell.raw)
														}
													}
												}
												if wasComposing && !composing {
													doc.state.Buffer.EndComposition(owner)
													delete(model.composing, child)
													if pending := model.pending; pending != nil && pending.child == child {
														model.pending = nil
														model.move(doc, pending.from, pending.step)
														model.bump()
													}
												}
												if (cur.focused || field.Focused()) && !model.selected {
													sel := child.state.Selection()
													source := child.Source()
													a, z := curCell.start+cellRawOffset(source, sel.Anchor), curCell.start+cellRawOffset(source, sel.Head)
													if prior := doc.state.Selection(); prior.Anchor != a || prior.Head != z {
														doc.state.SelectSilent(a, z)
													}
												}
											})
										})
									}
								})
							}
							for k := 0; k+1 < len(model.widths); k++ {
								model.resizeHandle(k, doc, edTok)
							}
							ui.Show(func() bool {
								_ = model.tableRev.Get()
								_, ok := model.guide(edTok)
								return ok
							}, func() {
								ui.Box().Key("resize guide").Style(
									style.Position(style.Absolute),
									style.Left(func() float32 {
										_ = model.tableRev.Get()
										at, _ := model.guide(edTok)
										return at - 1
									}),
									style.Top(0),
									style.Bottom(0),
									style.Width(2),
									portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
										return style.Of(
											style.Background(tok.Colors.Accent),
											style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: tok.Colors.AccentSoft}),
										)
									}),
								).IgnoreInput(true).AccessHidden(true)
							})
						})
					})
					fade := func(left bool) {
						name := "right scroll fade"
						if left {
							name = "left scroll fade"
						}
						edgePos := style.Right(0)
						if left {
							edgePos = style.Left(gutter)
						}
						ui.Show(func() bool {
							_, ok := portrait.ScrollEdgeMaskX(portrait.TokensOf(c), model.scroll, left)
							return ok
						}, func() {
							ui.Box().Key(name).Style(
								style.Position(style.Absolute),
								style.Top(gutter),
								style.Bottom(0),
								style.Width(edTok.TableEdgeFade),
								edgePos,
								style.Dynamic(func() style.Attr {
									mask, ok := portrait.ScrollEdgeMaskX(portrait.TokensOf(c), model.scroll, left)
									if !ok {
										return ui.GradientFill(nil)
									}
									return ui.GradientFill(mask)
								}),
							).IgnoreInput(true).AccessHidden(true)
						})
					}
					fade(true)
					fade(false)
				})
			})
		},
	})
}

func escapeCell(s string) string {
	var out strings.Builder
	slashes := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '|':
			if slashes%2 == 0 {
				out.WriteByte('\\')
			}
		case '\r':
			if i < len(s) && s[i] == '\n' {
				i++
			}
			out.WriteString("<br>")
			slashes = 0
			continue
		case '\n':
			out.WriteString("<br>")
			slashes = 0
			continue
		}
		out.WriteString(s[i-size : i])
		if r == '\\' {
			slashes++
		} else {
			slashes = 0
		}
	}
	return out.String()
}

func cellMatches(source, raw string) bool {
	return source == raw || escapeCell(source) == raw
}

func cellRawOffset(source string, off int) int {
	return len(escapeCell(source[:max(0, min(off, len(source)))]))
}

type cellPosition struct{ row, col int }

func (m *readingTable) copyCells() string {
	top, bottom, left, right, ok := m.selectedBounds()
	if !ok {
		return ""
	}
	lines := make([]string, 0)
	for r := top; r <= bottom; r++ {
		var cells []string
		for k := left; k <= right; k++ {
			content := ""
			if r < len(m.cells) && k < len(m.cells[r]) && m.cells[r][k] != nil {
				content = m.cells[r][k].preview.display
			}
			cells = append(cells, content)
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return strings.Join(lines, "\n")
}

func (m *readingTable) cellInput(child *Document, pos cellPosition, doc *Document, c *ui.Context) func(editor.InputEvent) bool {
	return func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputKeyDown && ev.Mods == (ui.Cmd|ui.Shift) && ev.Key == ui.KeyZ {
			m.focus = child
			doc.Redo()
			return true
		}
		switch ev.Kind {
		case editor.InputPointerMove, editor.InputPointerUp:
			if !m.dragging {
				return false
			}
			el, ok := m.cellEls[pos]
			if ok && el.Valid() {
				rect := el.Bounds()
				x, y := rect.X+ev.X, rect.Y+ev.Y
				for target, targetEl := range m.cellEls {
					if !targetEl.Valid() {
						continue
					}
					b := targetEl.Bounds()
					if x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
						m.kind, m.head = tableRange, target
						m.selected = target != m.anchor
						m.bump()
						break
					}
				}
			}
			if ev.Kind == editor.InputPointerUp {
				m.dragging = false
			}
			return m.selected
		case editor.InputPointerDown:
			if ev.Button == 0 {
				m.focus = child
				m.kind = tableRange
				m.pending = nil
				m.anchor, m.head, m.dragging, m.selected = pos, pos, true, false
				m.bump()
			}
			return false
		case editor.InputCommand:
			switch ev.Text {
			case "copy":
				if m.selected {
					c.WriteClipboard(m.copyCells())
					return true
				}
			case "undo":
				m.focus = child
				doc.Undo()
				return true
			case "redo":
				m.focus = child
				doc.Redo()
				return true
			}
		case editor.InputKeyDown:
			if step, ok := cellStepForKey(ev); ok {
				if child.state.Composing() {
					m.pending = &pendingCellMove{child: child, from: pos, step: step}
					return true
				}
				return m.navigate(doc, child, pos, step)
			}
			if ev.Mods == 0 && m.selected && ev.Key == ui.KeyBackspace {
				return m.clearCells(doc)
			}
			if ev.Mods == ui.Cmd {
				switch ev.Key {
				case ui.KeyC:
					if m.selected {
						c.WriteClipboard(m.copyCells())
						return true
					}
				case ui.KeyZ:
					m.focus = child
					doc.Undo()
					return true
				}
			}
		}
		return false
	}
}

func (m *readingTable) guide(edTok portrait.EditorTokens) (float32, bool) {
	col := m.dragCol
	if col < 0 {
		col = m.hoverCol
	}
	if col < 0 || col+1 >= len(m.widths) {
		return 0, false
	}
	at := edTok.TableGutter
	for k := 0; k <= col; k++ {
		at += m.widths[k]
	}
	return at, true
}

func (m *readingTable) resizeHandle(col int, doc *Document, edTok portrait.EditorTokens) {
	var handle ui.Element
	h := ui.Box().Key("resize "+fmt.Sprint(col)).Ref(&handle).Style(
		style.Position(style.Absolute),
		style.Left(func() float32 {
			_ = m.tableRev.Get()
			boundary := edTok.TableGutter
			for k := 0; k <= col && k < len(m.widths); k++ {
				boundary += m.widths[k]
			}
			return boundary - 4
		}),
		style.Top(edTok.TableGutter),
		style.Bottom(0),
		style.Width(8),
		style.Cursor(style.CursorResizeColumn),
	).KeepFocus().Label(fmt.Sprintf("Resize table column %d", col+1))
	h.OnHover(func(in bool) {
		if in && !m.dragging && m.dragCol < 0 {
			m.hoverCol = col
			m.bump()
		} else if !in && m.hoverCol == col {
			m.hoverCol = -1
			m.bump()
		}
	})
	h.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			m.dragCol = col
			m.dragX = handle.Bounds().X + ev.X
			m.leftWidth, m.rightWidth = m.widths[col], m.widths[col+1]
			m.bump()
		case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
			if m.dragCol != col {
				return
			}
			dx := max(edTok.TableColumnResizeMin-m.leftWidth, min(m.rightWidth-edTok.TableColumnResizeMin, handle.Bounds().X+ev.X-m.dragX))
			if ev.Kind == ui.PointerCancel {
				dx = 0
			}
			m.widths[col], m.widths[col+1] = m.leftWidth+dx, m.rightWidth-dx
			if ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel {
				m.dragCol = -1
				if dx != 0 {
					m.manual = true
					m.widthStateID = doc.state.Buffer.UndoStateID()
					doc.recordTableWidths(m.widthStateID, m.preferenceKey, m.widths)
					doc.saveTables()
				}
			}
			m.bump()
		}
	})
}

func (m *readingTable) fit(width float32) {
	total := float32(0)
	for _, v := range m.minimum {
		total += v
	}
	extra := max(0, width-total) / float32(len(m.widths))
	for k, minW := range m.minimum {
		m.widths[k] = minW + extra
	}
}
