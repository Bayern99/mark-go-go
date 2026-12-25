package nativeeditor

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestTableGridAssignsEachSharedEdgeOnce(t *testing.T) {
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			top, right, bottom, left := tableCellEdges(r, c)
			if !right || !bottom || top != (r == 0) || left != (c == 0) {
				t.Errorf("cell %d,%d edges = top %v right %v bottom %v left %v", r, c, top, right, bottom, left)
			}
		}
	}
}

func TestTableCellPaddingAndMetricsUseOuterColumnWidth(t *testing.T) {
	d := New("| A | B |\n|---|---|\n| x | y |\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 300)
	tt.Frame()
	for _, table := range d.tables {
		el, ok := table.cellEls[cellPosition{0, 0}]
		if !ok || !el.Valid() {
			t.Fatal("missing table field")
		}
		field := el.Bounds()
		want := table.widths[0] - 2*defaultEditorTokens.TableCellPadX
		if field.W != want {
			t.Errorf("field width = %v, want outer column %v less horizontal padding = %v", field.W, table.widths[0], want)
		}
		text := "abcd"
		outer := textAdvance(text, portrait.Type.Small.Size) + 2*defaultEditorTokens.TableCellPadX
		if got := cellLines(text, outer, defaultEditorTokens.TableCellPadX); got != 1 {
			t.Errorf("text exactly filling the padded content width wraps to %d lines", got)
		}
		if got, want := table.rowHeight([]string{"A", "B"}, defaultEditorTokens), defaultEditorTokens.TableRowMin; got != want {
			t.Errorf("one-line row height = %v, want %v", got, want)
		}
		uitest.AssertReactiveClean(t, tt)
		return
	}
	t.Fatal("no table was laid out")
}

func TestTableHeaderAndOuterCornersPaintPortraitTokens(t *testing.T) {
	d := New("| A | B |\n|---|---|\n| x | y |\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 300)
	tt.Frame()
	tt.Frame()
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for _, table := range d.tables {
		field := table.cellEls[cellPosition{0, 0}].Bounds()
		x, y := field.X-defaultEditorTokens.TableCellPadX, field.Y-defaultEditorTokens.TableCellPadY
		topRight := table.cellEls[cellPosition{0, 1}].Bounds()
		rightEdge := topRight.X + topRight.W + defaultEditorTokens.TableCellPadX - 1
		img := tt.Image()
		assert := func(name string, x, y float32, want s.Color) {
			t.Helper()
			r, g, b, _ := img.At(int(x), int(y)).RGBA()
			got := []int{int(r >> 8), int(g >> 8), int(b >> 8)}
			expected := []int{int(want.R), int(want.G), int(want.B)}
			for channel := range got {
				if diff := got[channel] - expected[channel]; diff < -3 || diff > 3 {
					t.Errorf("%s pixel = %v, want %v", name, got, expected)
					return
				}
			}
		}
		assert("rounded top-left corner", x, y, tok.Colors.Paper)
		assert("rounded top-right corner", rightEdge, y, tok.Colors.Paper)
		fill, paper := tok.Colors.AccentSoft, tok.Colors.Paper
		alpha := float32(fill.A) / 255
		header := s.RGBA(
			uint8(float32(fill.R)*alpha+float32(paper.R)*(1-alpha)+0.5),
			uint8(float32(fill.G)*alpha+float32(paper.G)*(1-alpha)+0.5),
			uint8(float32(fill.B)*alpha+float32(paper.B)*(1-alpha)+0.5),
			1,
		)
		assert("table header", x+defaultEditorTokens.TableRadius+2, field.Y+field.H/2, header)
		uitest.AssertReactiveClean(t, tt)
		return
	}
	t.Fatal("no table was laid out")
}

func TestTableAlignmentReachesSingleAndWrappedCJKCells(t *testing.T) {
	body := "中文 alignment 混合内容 " + strings.Repeat("五行", 12)
	src := "| 同 | 同 | 同 |\n| :--- | :---: | ---: |\n| " + body + " | " + body + " | " + body + " |\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 420)
	tt.Frame()
	for _, table := range d.tables {
		for col := range table.widths {
			table.widths[col] = 208
		}
		table.manual = true
		table.bump()
	}
	tt.Frame()
	tt.Frame()
	for _, table := range d.tables {
		want := []editor.TextAlign{editor.AlignLeft, editor.AlignCenter, editor.AlignRight}
		var first, last [3]ui.Rect
		for col, align := range want {
			header, bodyCell := table.cells[0][col], table.cells[1][col]
			if header.state.TextAlign() != align || bodyCell.state.TextAlign() != align {
				t.Errorf("column %d alignment = header %v body %v, want %v", col, header.state.TextAlign(), bodyCell.state.TextAlign(), align)
			}
			first[col], _ = header.state.Rect(0)
			last[col], _ = bodyCell.state.Rect(len(body))
		}
		if !(first[0].X < first[1].X && first[1].X < first[2].X) {
			t.Errorf("single-line left / center / right starts = %v / %v / %v", first[0].X, first[1].X, first[2].X)
		}
		if !(last[0].X < last[1].X && last[1].X < last[2].X) {
			t.Errorf("last wrapped-row left / center / right ends = %v / %v / %v", last[0].X, last[1].X, last[2].X)
		}

		field := table.cellEls[cellPosition{1, 2}].Bounds()
		tt.ClickAt(ui.Point{X: field.X + last[2].X + 0.1, Y: field.Y + last[2].Y + last[2].H/2})
		if got := table.cells[1][2].state.Selection().Head; got != len(body) {
			t.Errorf("click at the aligned last row selected byte %d, want %d (field %v, caret %v, click %v,%v)", got, len(body), field, last[2], field.X+last[2].X+0.1, field.Y+last[2].Y+last[2].H/2)
		}

		center := table.cells[1][1]
		start, _ := center.state.Rect(0)
		field = table.cellEls[cellPosition{1, 1}].Bounds()
		tt.Press(ui.Point{X: field.X + start.X + 0.1, Y: field.Y + start.Y + start.H/2}, 0)
		tt.MoveTo(ui.Point{X: field.X + last[1].X + 0.1, Y: field.Y + last[1].Y + last[1].H/2})
		tt.Release(ui.Point{X: field.X + last[1].X + 0.1, Y: field.Y + last[1].Y + last[1].H/2})
		if sel := center.state.Selection(); sel.Anchor != 0 || sel.Head != len(body) {
			t.Errorf("drag across aligned wrapped rows selected %d..%d, want 0..%d", sel.Anchor, sel.Head, len(body))
		}
		return
	}
	t.Fatal("no table was laid out")
}

func TestTableEdgeFadesFollowActualHorizontalOverflow(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		wide      bool
	}{
		{name: "ordinary", src: "| A | B |\n|---|---|\n| x | y |\n"},
		{name: "wide", src: "| A | B | C | D | E | F | G | H |\n|---|---|---|---|---|---|---|---|\n| a | b | c | d | e | f | g | h |\n", wide: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := New(tc.src)
			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 480, 300)
			tt.Frame()
			tt.Frame()
			tok := portrait.Resolve(portrait.DefaultSpace, false)
			for _, table := range d.tables {
				if overflow := table.scroll.MaxX() > 0; overflow != tc.wide {
					t.Fatalf("horizontal overflow = %v (MaxX %v), want %v", overflow, table.scroll.MaxX(), tc.wide)
				}
				_, left := portrait.ScrollEdgeMaskX(tok, table.scroll, true)
				_, right := portrait.ScrollEdgeMaskX(tok, table.scroll, false)
				if left || right != tc.wide {
					t.Fatalf("at start left / right fades = %v / %v", left, right)
				}
				if tc.wide {
					table.scroll.ScrollTo(table.scroll.MaxX()/2, 0)
					tt.Frame()
					_, left = portrait.ScrollEdgeMaskX(tok, table.scroll, true)
					_, right = portrait.ScrollEdgeMaskX(tok, table.scroll, false)
					if !left || !right {
						t.Fatalf("mid-scroll left / right fades = %v / %v", left, right)
					}
					table.scroll.ScrollTo(table.scroll.MaxX(), 0)
					tt.Frame()
					_, left = portrait.ScrollEdgeMaskX(tok, table.scroll, true)
					_, right = portrait.ScrollEdgeMaskX(tok, table.scroll, false)
					if !left || right {
						t.Fatalf("at end left / right fades = %v / %v", left, right)
					}
				}
				return
			}
			t.Fatal("no table was laid out")
		})
	}
}

func TestTableWidthsSurviveCellEditsAcrossReopen(t *testing.T) {
	const src = "| Name | Value |\n|---|---|\n| before | x |\n"
	for _, tc := range []struct{ name, from, to string }{
		{name: "body", from: "before", to: "after"},
		{name: "header", from: "Name", to: "Renamed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := New(src)
			var saved string
			d.SetReadingPreferences("", "", func(key, value string) {
				if key == "table-widths" {
					saved = value
				}
			})
			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 300)
			tt.Frame()
			for _, table := range d.tables {
				table.widths[0], table.widths[1] = 260, 180
				table.manual = true
				d.saveTables()
			}
			if saved == "" {
				t.Fatal("column widths were not saved")
			}

			reopened := New(strings.Replace(src, tc.from, tc.to, 1))
			reopened.SetReadingPreferences("", saved, nil)
			reopenedTester := ui.NewTester(func() { reopened.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 300)
			reopenedTester.Frame()
			for _, table := range reopened.tables {
				if table.widths[0] != 260 || table.widths[1] != 180 || !table.manual {
					t.Fatalf("restored outer widths = %v, manual %v; want [260 180], true", table.widths, table.manual)
				}
				return
			}
			t.Fatal("no reopened table was laid out")
		})
	}
}

func TestLegacyTableWidthFallbackRequiresAUniqueContentSignature(t *testing.T) {
	model := readingTable{signature: "2:shared", preferenceKey: "v2:0:2:header", widths: []float32{112, 112}}
	preferences := readingPreferences{widths: map[string][]float32{
		"4:2:shared": {260, 180},
		"8:2:shared": {300, 200},
	}}
	preferences.restoreTable(&model, defaultEditorTokens.TableColumnResizeMin)
	if model.manual || model.widths[0] != 112 || model.widths[1] != 112 {
		t.Fatalf("ambiguous duplicate legacy tables restored widths %v", model.widths)
	}
}

func TestNestedTablesWithSameHeaderGetDistinctPreferenceKeys(t *testing.T) {
	const src = "> | Name | Value |\n> | --- | --- |\n> | first | 1 |\n\n> | Name | Value |\n> | --- | --- |\n> | second | 2 |\n"
	d := New(src)
	var saved string
	d.SetReadingPreferences("", "", func(key, value string) {
		if key == "table-widths" {
			saved = value
		}
	})
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 480)
	tt.Frame()
	if len(d.tables) != 2 {
		t.Fatalf("laid out %d tables, want 2", len(d.tables))
	}
	keys := map[string]bool{}
	firstStart, secondStart := -1, -1
	for at := range d.tables {
		if firstStart < 0 || at < firstStart {
			secondStart = firstStart
			firstStart = at
		} else {
			secondStart = at
		}
	}
	for _, table := range d.tables {
		keys[table.preferenceKey] = true
	}
	if len(keys) != 2 {
		t.Fatalf("nested tables collided on preference keys: %v", keys)
	}
	d.tables[firstStart].widths[0], d.tables[firstStart].widths[1], d.tables[firstStart].manual = 260, 180, true
	d.tables[secondStart].widths[0], d.tables[secondStart].widths[1], d.tables[secondStart].manual = 190, 250, true
	d.saveTables()

	reopened := New(src)
	reopened.SetReadingPreferences("", saved, nil)
	reopenedTester := ui.NewTester(func() { reopened.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 480)
	reopenedTester.Frame()
	if got := reopened.tables[firstStart].widths; got[0] != 260 || got[1] != 180 {
		t.Fatalf("first nested table widths = %v, want [260 180]", got)
	}
	if got := reopened.tables[secondStart].widths; got[0] != 190 || got[1] != 250 {
		t.Fatalf("second nested table widths = %v, want [190 250]", got)
	}
}

func TestFoldedTableKeepsLaterTableWidthsWhenReopened(t *testing.T) {
	const source = "## First\n\n| Name | Value |\n| --- | --- |\n| Alpha | 1 |\n\n" +
		"## Second\n\n| Name | Value |\n| --- | --- |\n| Beta | 2 |\n"
	saved := map[string]string{}
	open := func() *ui.Tester {
		doc := New(source)
		doc.SetReadingPreferences(saved["folds"], saved["table-widths"], func(key, value string) { saved[key] = value })
		return ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 840, 720)
	}
	cell := func(tt *ui.Tester, value string) ui.Rect {
		for _, item := range tt.AccessAll() {
			if item.Name == "Table row 2 column 1" && item.Value == value {
				return item.Bounds
			}
		}
		return ui.Rect{}
	}
	resize := func(tt *ui.Tester, value string, delta float32) float32 {
		t.Helper()
		before := cell(tt, value)
		if before.W <= 0 {
			t.Fatalf("missing %q cell before resizing", value)
		}
		y := before.Y + before.H/2
		for _, item := range tt.AccessAll() {
			r := item.Bounds
			if item.Name == "Resize table column 1" && y >= r.Y && y < r.Y+r.H {
				x := r.X + r.W/2
				tt.Press(ui.Point{X: x, Y: y}, 0)
				tt.MoveTo(ui.Point{X: x + delta, Y: y})
				tt.Release(ui.Point{X: x + delta, Y: y})
				after := cell(tt, value).W
				if after != before.W+delta {
					t.Fatalf("resizing %s changed width from %v to %v, want %v", value, before.W, after, before.W+delta)
				}
				return after
			}
		}
		t.Fatalf("missing resize handle for %q", value)
		return 0
	}
	app := open()
	alpha := resize(app, "Alpha", 28)
	beta := resize(app, "Beta", -32)
	if err := app.Click("Fold First"); err != nil {
		t.Fatal(err)
	}
	app = open()
	if a, b := cell(app, "Alpha").W, cell(app, "Beta").W; a != 0 || b != beta {
		t.Fatalf("reopened folded document has cell widths %v, %v, want hidden, %v", a, b, beta)
	}
	beta = resize(app, "Beta", 12)
	app = open()
	if err := app.Click("Expand First"); err != nil {
		t.Fatal(err)
	}
	if a, b := cell(app, "Alpha").W, cell(app, "Beta").W; a != alpha || b != beta {
		t.Fatalf("saving visible widths lost one of the tables' settings: got %v, %v, want %v, %v", a, b, alpha, beta)
	}
}

func TestMarkdownViewDoesNotInheritTableComposition(t *testing.T) {
	const src = "| Name | Tag |\n| --- | --- |\n| cat | x |"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 420)
	tt.Frame()
	if err := tt.Click("Table row 2 column 1"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Compose("n", 1)
	tt.Frame()
	tt.Compose("ni", 2)
	tt.Frame()
	d.SetMode(Markdown)
	tt.Frame()
	if want := strings.Replace(src, "cat", "ni", 1); d.Source() != want {
		t.Fatalf("source = %q, want %q", d.Source(), want)
	}
	if d.state.Composing() {
		t.Fatal("Markdown editor inherited marked text")
	}
	for _, table := range d.tables {
		if len(table.composing) != 0 {
			t.Fatal("table composition group survived mode switch")
		}
	}
}

func TestEscapeCellPreservesRawBytes(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "a|b", want: `a\|b`},
		{in: `a\|b`, want: `a\|b`},
		{in: `a\\|b`, want: `a\\\|b`},
		{in: "one\r\ntwo\rthree\nfour", want: "one<br>two<br>three<br>four"},
		{in: "中文🙂|cell", want: `中文🙂\|cell`},
		{in: "raw\xff|x\xfe\r\ny\rz\n", want: "raw\xff\\|x\xfe<br>y<br>z<br>"},
	}
	for _, tc := range cases {
		if got := escapeCell(tc.in); got != tc.want {
			t.Errorf("escapeCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWideRunesMeasureAFullEm(t *testing.T) {
	size := float32(14)
	if got := textAdvance("五行", size); got != 2*size {
		t.Errorf("two Han runes advance %v, want %v", got, 2*size)
	}
	if latin, han := textAdvance("abcd", size), textAdvance("金木水火", size); han <= latin*1.5 {
		t.Errorf("four Han runes %v are not much wider than four Latin %v", han, latin)
	}
	if got := textAdvance("，。：", size); got != 3*size {
		t.Errorf("fullwidth punctuation advance %v, want %v", got, 3*size)
	}
}

func TestTextAdvanceUsesWidestLine(t *testing.T) {
	size := portrait.Type.Small.Size
	if got, want := textAdvance("abcdefghijkl\nabcdefghijklmnopqrs\n短", size), textAdvance("abcdefghijklmnopqrs", size); got != want {
		t.Errorf("multiline textAdvance = %v, want widest line %v", got, want)
	}
	if got, want := textAdvance("abcd\r\nef", size), textAdvance("abcd", size); got != want {
		t.Errorf("CRLF textAdvance = %v, want %v", got, want)
	}
	if got, want := textAdvance("abcd", size), 4*size*narrowAdvance; got != want {
		t.Errorf("single-line textAdvance = %v, want %v", got, want)
	}
}

func TestTableColumnMinimumUsesWidestLineOfBreaks(t *testing.T) {
	src := "| 换行 | 单行 |\n| --- | --- |\n| abcdefghijkl<br>abcdefghijklmnopqrs | abcdefghijkl |\n| 短 | 备注文字 |\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
	tt.Frame()
	table := firstTable(t, d)
	tok := defaultEditorTokens
	size := portrait.Type.Small.Size
	wantBreak := max(tok.TableColumnMin, min(tok.TableColumnMax, 2*tok.TableCellPadX+textAdvance("abcdefghijklmnopqrs", size)))
	wantPlain := max(tok.TableColumnMin, min(tok.TableColumnMax, 2*tok.TableCellPadX+textAdvance("abcdefghijkl", size)))
	if table.minimum[0] != wantBreak {
		t.Errorf("column with <br> minimum = %v, want widest line width %v", table.minimum[0], wantBreak)
	}
	if table.minimum[1] != wantPlain {
		t.Errorf("plain column minimum = %v, want %v", table.minimum[1], wantPlain)
	}
	if table.minimum[0] >= 2*tok.TableCellPadX+textAdvance("abcdefghijklabcdefghijklmnopqrs", size) {
		t.Errorf("multiline minimum %v was not narrowed from summed line widths", table.minimum[0])
	}
}

func TestCJKColumnsAreWiderThanLatinColumnsOfTheSameLength(t *testing.T) {
	d := New("| 名称 | Name |\n| --- | --- |\n| 素白与霜华适合阅读 | abcdefghi |\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
	tt.Frame()
	for _, table := range d.tables {
		if table.minimum[0] <= table.minimum[1] {
			t.Fatalf("CJK column minimum %v is not wider than the Latin one %v", table.minimum[0], table.minimum[1])
		}
		return
	}
	t.Fatal("no table was laid out")
}

func TestCJKTableRowsGrowToTheirWrappedLines(t *testing.T) {
	long := strings.Repeat("中文长句应自动换行而不被裁切", 4)
	src := "| 五行 | 说明 |\n| --- | --- |\n| 木 | " + long + " |\n| 火 | 短 |\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 720, 600)
	tt.Frame()
	tt.Frame()
	cell, ok := tt.AccessNamed("Table row 2 column 2")
	if !ok {
		t.Fatal("missing the wrapped cell")
	}
	next, ok := tt.AccessNamed("Table row 3 column 2")
	if !ok {
		t.Fatal("missing the row below")
	}
	if lines := cell.Bounds.H / portrait.Type.Small.Leading; lines < 2.5 {
		t.Fatalf("wrapped cell is %v tall (%.1f lines), want the three or more lines it wraps to", cell.Bounds.H, lines)
	}
	if cell.Bounds.Y+cell.Bounds.H > next.Bounds.Y {
		t.Fatalf("wrapped cell %v runs into the row below at %v", cell.Bounds, next.Bounds)
	}
	short, _ := tt.AccessNamed("Table row 3 column 1")
	if short.Bounds.H > 2*portrait.Type.Small.Leading {
		t.Errorf("a one-line cell is %v tall, want one line", short.Bounds.H)
	}
	for _, table := range d.tables {
		labels := [][]string{{"五行", "说明"}, {"木", long}, {"火", "短"}}
		if est := table.height(labels, defaultEditorTokens); est < 3*defaultEditorTokens.TableRowMin {
			t.Errorf("block height estimate %v, want room for the wrapped row", est)
		}
	}
}
