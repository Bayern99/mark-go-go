package nativegenui

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

func TestTableCellSourceConsistencyWithValidatorDegraded(t *testing.T) {
	src := func(text string) string { return `Source(["s"], [Text("` + text + `")])` }
	cases := []struct {
		key        string
		statements []string
		click      string
		flashcard  bool
		revealText string
	}{
		{key: "Col.children", statements: inCellStatements(`Col([` + src("C_COL") + `])`), revealText: "C_COL"},
		{key: "Row.children", statements: inCellStatements(`Row([` + src("C_ROW") + `])`), revealText: "C_ROW"},
		{key: "Box.children", statements: inCellStatements(`Box([` + src("C_BOX") + `])`), revealText: "C_BOX"},
		{key: "Grid.children", statements: inCellStatements(`Grid([` + src("C_GRID") + `])`), revealText: "C_GRID"},
		{key: "Card.children", statements: inCellStatements(`Card([` + src("C_CARD") + `])`), revealText: "C_CARD"},
		{key: "List.items", statements: inCellStatements(`List([` + src("C_LIST") + `])`), revealText: "C_LIST"},
		{key: "ListItem.children", statements: inCellStatements(`ListItem("LiTitle", null, null, [` + src("C_LI") + `])`), revealText: "C_LI"},
		{key: "List item ListItem.children", statements: inCellStatements(`List([ListItem("LiTitle", null, null, [` + src("C_LIST_LI") + `])])`), revealText: "C_LIST_LI"},
		{key: "Carousel.children", statements: inCellStatements(`Carousel([` + src("C_CAR") + `])`), revealText: "C_CAR"},
		{key: "Flashcard.front", statements: inCellStatements(`Flashcard([` + src("C_FC_FRONT") + `], "back plain")`), revealText: "C_FC_FRONT"},
		{key: "Flashcard.back", statements: inCellStatements(`Flashcard("front plain", [` + src("C_FC_BACK") + `])`), flashcard: true, revealText: "C_FC_BACK"},
		{key: "Pressable.children", statements: inCellStatements(`Pressable([` + src("C_PRESS") + `])`), revealText: "C_PRESS"},
		{key: "Form.children", statements: inCellStatements(`Form([` + src("C_FORM") + `])`), revealText: "C_FORM"},
		{key: "Popover.trigger", statements: inCellStatements(`Popover(` + src("C_POP_TRIG") + `, [Text("pop detail")])`), revealText: "C_POP_TRIG"},
		{key: "Popover.content", statements: inCellStatements(`Popover(Text("POP_OPEN_BTN"), [` + src("C_POP_CONTENT") + `])`), click: "POP_OPEN_BTN", revealText: "C_POP_CONTENT"},
		{key: "Text.text", statements: inCellStatements(`Text(["Label ", ` + src("C_INLINE_TEXT") + `])`), revealText: "C_INLINE_TEXT"},
		{key: "Source.children", statements: inCellStatements(`Source(["s"], [` + src("C_NESTED_SRC") + `])`), revealText: "C_NESTED_SRC"},
		{key: "direct cell", statements: inCellStatements(src("C_DIRECT")), revealText: "C_DIRECT"},
		{key: "variable cell", statements: append(inCellStatements(`cellVar`), `cellVar = `+src("C_VAR")), revealText: "C_VAR"},
		{key: "each row cell", statements: []string{
			`root = Col([Table(["Item", "Value"], @Each(["alpha"], "name", [name, ` + src("C_EACH") + `]]))`,
		}, revealText: "C_EACH"},
		{key: "nested Table cell", statements: inCellStatements(`Table(["Sub"], [[Row([` + src("C_INNER_TBL") + `])]])`), revealText: "C_INNER_TBL"},
		{key: "nested Table cell inside Popover content", statements: inCellStatements(`Popover(Text("POP_NEST_OPEN"), [Table(["Sub"], [[` + src("C_INNER_POP_TBL") + `]])])`), click: "POP_NEST_OPEN", revealText: "C_INNER_POP_TBL"},

		{key: "outside Col", statements: []string{`root = Col([` + src("O_COL") + `])`}, revealText: "O_COL"},
		{key: "outside Row", statements: []string{`root = Col([Row([` + src("O_ROW") + `])])`}, revealText: "O_ROW"},
		{key: "outside Box", statements: []string{`root = Col([Box([` + src("O_BOX") + `])])`}, revealText: "O_BOX"},
		{key: "outside Carousel", statements: []string{`root = Col([Carousel([` + src("O_CAR") + `])])`}, revealText: "O_CAR"},
		{key: "outside Flashcard front", statements: []string{`root = Col([Flashcard([` + src("O_FC_FRONT") + `], "back plain")])`}, revealText: "O_FC_FRONT"},
		{key: "outside Flashcard back", statements: []string{`root = Col([Flashcard("front plain", [` + src("O_FC_BACK") + `])])`}, flashcard: true, revealText: "O_FC_BACK"},
		{key: "outside List", statements: []string{`root = Col([List([` + src("O_LIST") + `])])`}, revealText: "O_LIST"},
		{key: "outside Popover trigger", statements: []string{`root = Col([Popover(` + src("O_POP_TRIG") + `, [Text("d")])])`}, revealText: "O_POP_TRIG"},
		{key: "outside Popover content", statements: []string{`root = Col([Popover(Text("O_POP_OPEN"), [` + src("O_POP_CONTENT") + `])])`}, click: "O_POP_OPEN", revealText: "O_POP_CONTENT"},
		{key: "outside inline Text", statements: []string{`root = Col([Text(["Hi ", ` + src("O_INLINE") + `])])`}, revealText: "O_INLINE"},
		{key: "outside Grid", statements: []string{`root = Col([Grid([` + src("O_GRID") + `])])`}, revealText: "O_GRID"},
		{key: "outside Card", statements: []string{`root = Col([Card([` + src("O_CARD") + `])])`}, revealText: "O_CARD"},
		{key: "outside Pressable", statements: []string{`root = Col([Pressable([` + src("O_PRESS") + `])])`}, revealText: "O_PRESS"},
		{key: "outside Form", statements: []string{`root = Col([Form([` + src("O_FORM") + `])])`}, revealText: "O_FORM"},
		{key: "outside ListItem", statements: []string{`root = Col([ListItem("T", null, null, [` + src("O_LI") + `])])`}, revealText: "O_LI"},
		{key: "outside List wrapping Card/Pressable/Form/Grid", statements: []string{`root = Col([List([ListItem("A", null, null, [Grid([` + src("O_LG") + `]), Card([` + src("O_LCARD") + `])])])])`}, revealText: "O_LG"},
	}

	covered := map[string]bool{}
	for _, tc := range cases {
		covered[tc.key] = true
	}
	discovered := discoverCellContainers(t)
	var pairs []string
	for comp, params := range discovered {
		for _, param := range params {
			pairs = append(pairs, comp+"."+param)
		}
	}
	if len(pairs) != 16 {
		t.Errorf("catalog Node/ListItem child props count = %d, want 16 (%v); update the consistency table for new containers", len(pairs), pairs)
	}
	for _, pair := range pairs {
		if !covered[pair] {
			t.Errorf("catalog container child %q has no case in the consistency table", pair)
		}
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			raw := statementJSON(t, tc.statements...)
			report, err := genui.CheckCandidate(context.Background(), []byte(raw))
			if err != nil {
				t.Fatalf("CheckCandidate rejected: %v", err)
			}
			isDegraded := false
			for _, d := range report.Degraded {
				if d.Component == "Source" {
					isDegraded = true
				}
			}

			view, err := Open(raw)
			if err != nil {
				t.Fatal(err)
			}
			var reader Reading
			reader.Load(view)
			footerCalls := 0
			reader.Sources = func(n Node) { footerCalls++; ui.Text("Footer " + n.ID) }
			tt := ui.NewTester(reader.View, 1200, 1400)
			t.Cleanup(tt.Close)
			for range 3 {
				tt.Frame()
			}
			if tc.click != "" {
				if err := tt.Click(tc.click); err != nil {
					t.Fatalf("click %q: %v", tc.click, err)
				}
				for range 3 {
					tt.Frame()
				}
			}
			if tc.flashcard {
				clicked := false
				for _, el := range tt.AccessAll() {
					if el.Role == ui.RoleButton && strings.Contains(el.Name, "Flashcard") {
						tt.ClickAt(ui.Point{X: el.Bounds.X + el.Bounds.W/2, Y: el.Bounds.Y + el.Bounds.H/2})
						clicked = true
						break
					}
				}
				if !clicked {
					t.Fatalf("Flashcard button not found in %+v", tt.Texts())
				}
				for range 3 {
					tt.Frame()
				}
			}
			drewFooter := footerCalls > 0
			if !strings.Contains(strings.Join(tt.Texts(), "\n"), tc.revealText) {
				t.Fatalf("Source child text %q was not drawn: %v", tc.revealText, tt.Texts())
			}
			if isDegraded == drewFooter {
				t.Fatalf("inconsistent: validator Degraded=%v, renderer drew footer=%v (Sources calls=%d)", isDegraded, drewFooter, footerCalls)
			}
		})
	}
}

func TestCellSourceInsideCellDropsOuterFooterButKeepsInnerPopoverFooter(t *testing.T) {
	statements := []string{
		`root = Col([Table(["A"], [[Source(["s"], [Popover(Text("POP_IN_SRC"), [Source(["s"], [Text("Inner popover source body")])])]])]])`,
	}
	raw := statementJSON(t, statements...)
	report, err := genui.CheckCandidate(context.Background(), []byte(raw))
	if err != nil || len(report.Degraded) != 1 {
		t.Fatalf("report = %+v, err = %v, want exactly one degraded Source (the outer cell Source)", report, err)
	}
	view, err := Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	footerCalls := 0
	reader.Sources = func(n Node) { footerCalls++; ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 1000, 900)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	if footerCalls != 0 {
		t.Fatalf("outer cell Source drew a footer before opening Popover: %d calls", footerCalls)
	}
	if err := tt.Click("POP_IN_SRC"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "Inner popover source body") || footerCalls == 0 {
		t.Fatalf("inner Popover content Source did not draw its body and footer: calls=%d texts=%v", footerCalls, tt.Texts())
	}
}

func inCellStatements(cellExpr string) []string {
	return []string{`root = Col([Table(["Item", "Value"], [["row", ` + cellExpr + `]])])`}
}

func discoverCellContainers(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("../genuikit/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Components map[string]struct {
			Signature string `json:"signature"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for name, spec := range catalog.Components {
		sig := spec.Signature
		open, closeIdx := strings.Index(sig, "("), strings.LastIndex(sig, ")")
		if open < 0 || closeIdx <= open {
			continue
		}
		for _, param := range splitCatalogParams(sig[open+1 : closeIdx]) {
			idx := strings.Index(param, ":")
			if idx < 0 {
				continue
			}
			pname := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(param[:idx]), "?"))
			ptype := strings.TrimSpace(param[idx+1:])
			if strings.Contains(ptype, "Node") || strings.Contains(ptype, "ListItem") {
				out[name] = append(out[name], pname)
			}
		}
	}
	return out
}

func splitCatalogParams(s string) []string {
	var parts []string
	depth := 0
	inStr := false
	start := 0
	for i, r := range s {
		if r == '"' {
			inStr = !inStr
		}
		if inStr {
			continue
		}
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if strings.TrimSpace(s[start:]) != "" {
		parts = append(parts, s[start:])
	}
	return parts
}

func TestTableCellSourceAddsNoExtraRowHeight(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["Item", "Value"], [["plain", Text("Plain size text", "sm")], ["wrapped", Source(["s"], [Text("Wrapped size text", "sm")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 640, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	var heights []float32
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleCell {
			heights = append(heights, el.Bounds.H)
		}
	}
	if len(heights) != 4 {
		t.Fatalf("expected 4 body cells, got %d (%+v)", len(heights), heights)
	}
	if diff := heights[1] - heights[3]; diff < -1 || diff > 1 {
		t.Errorf("plain Text cell height %v vs Source Text cell height %v (extra row height)", heights[1], heights[3])
	}
}

func TestTableCellSourceTextStaysRightAlignedAndSortable(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["Item", "Amount"], [["p16", Source(["s"], [Text("16,000")])], ["p9", "9,000"], ["p14", Source(["s"], [Text("14,000")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 640, 600)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	requireCellSortHeader(t, tt, "Amount", ui.SortNone)
	short, ok := tt.Find("9,000")
	if !ok {
		t.Fatal("missing 9,000")
	}
	long, ok := tt.Find("16,000")
	if !ok {
		t.Fatal("missing 16,000")
	}
	if diff := (short.X + short.W) - (long.X + long.W); diff < -2 || diff > 2 {
		t.Errorf("mixed Source Text and string amounts not right-aligned: short ends %v, long ends %v", short.X+short.W, long.X+long.W)
	}
	requireCellRowOrder(t, tt, "p16", "p9", "p14")
	if err := tt.Click("Amount"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
	}
	requireCellRowOrder(t, tt, "p9", "p14", "p16")
	requireCellSortHeader(t, tt, "Amount", ui.SortAscending)
	if err := tt.Click("Amount"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
	}
	requireCellRowOrder(t, tt, "p16", "p14", "p9")
	requireCellSortHeader(t, tt, "Amount", ui.SortDescending)
}

func TestTableCellSourceBadgeMatchesDirectBadgeInNumericColumn(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["Item", "Amount"], [["a", "-21,800"], ["b", Badge("+12,400", "danger")], ["c", Source(["s"], [Badge("-45,100", "success")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 700, 600)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	b, okB := tt.Find("+12,400")
	c, okC := tt.Find("-45,100")
	if !okB || !okC {
		t.Fatalf("badges missing: %v", tt.Texts())
	}
	if diff := (b.X + b.W) - (c.X + c.W); diff < -2 || diff > 2 {
		t.Errorf("Source(Badge) right edge %v differs from direct Badge right edge %v", c.X+c.W, b.X+b.W)
	}
}

func TestNestedDegradedSourceInHorizontalRowKeepsSingleGap(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["Item", "Value"], [["r", Row([Text("Before"), Source(["s"], [Text("AAA"), Text("BBB")]), Text("After")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 900, 600)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	before, ok1 := tt.Find("Before")
	aaa, ok2 := tt.Find("AAA")
	bbb, ok3 := tt.Find("BBB")
	after, ok4 := tt.Find("After")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("missing row texts: %v", tt.Texts())
	}
	if leadGap := aaa.X - (before.X + before.W); leadGap < innerGap-1 || leadGap > innerGap+1 {
		t.Errorf("gap before degraded Source = %v, want Row gap %v without extra spacer gap", leadGap, innerGap)
	}
	if tailGap := after.X - (bbb.X + bbb.W); tailGap < innerGap-1 || tailGap > innerGap+1 {
		t.Errorf("gap after degraded Source = %v, want Row gap %v without extra spacer gap", tailGap, innerGap)
	}
	diffX := bbb.X - aaa.X
	if bbb.Y < aaa.Y+aaa.H-1 || diffX < -1 || diffX > 1 {
		t.Errorf("multi-child Source in horizontal Row did not stack vertically: AAA=%+v BBB=%+v", aaa, bbb)
	}
}

func requireCellSortHeader(t *testing.T, tt *ui.Tester, name string, want ui.SortDirection) {
	t.Helper()
	header, ok := tt.AccessByRole(ui.RoleColumnHeader, name)
	if !ok || header.Sort != want || !header.Focusable || !strings.Contains(header.Description, "Sort by "+name) {
		t.Fatalf("header %q = %+v, want focusable sortable header with direction %v", name, header, want)
	}
}

func requireCellRowOrder(t *testing.T, tt *ui.Tester, want ...string) {
	t.Helper()
	tt.Frame()
	lastY := float32(-1)
	for _, name := range want {
		cell, ok := tt.Find(name)
		if !ok || cell.W == 0 {
			t.Fatalf("%q is not shown", name)
		}
		if cell.Y <= lastY {
			t.Fatalf("rows not in order %v: %q at %v after %v", want, name, cell.Y, lastY)
		}
		lastY = cell.Y
	}
}

func TestTableCellSourceLabelAndUnwrapScope(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["A"], [[Source(["s"], [Text("6,000")])], [Source(["s"], [Text("a"), Text("b")])], [Source(["s"], [Badge("未知")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	table := firstTableOf(view.tree)
	if table == nil {
		t.Fatal("no Table in rendered tree")
	}
	list, _ := props{table.Props}.value("rows").([]any)
	if len(list) != 3 {
		t.Fatalf("rows = %d, want 3", len(list))
	}
	cell := func(i int) any { return list[i].([]any)[0] }
	if unwrapped := unwrapTableCellSource(cell(0)); kind(unwrapped) != "Text" {
		t.Errorf("unwrap of Source(Text) gave %T %s", unwrapped, kind(unwrapped))
	}
	if unwrapped := unwrapTableCellSource(cell(2)); kind(unwrapped) != "Badge" {
		t.Errorf("unwrap of Source(Badge) gave %s", kind(unwrapped))
	}
	if unwrapped := unwrapTableCellSource(cell(1)); unwrapped == nil {
		t.Error("multi-child Source should stay wrapped for bare rendering")
	}
	if text, ok := tableCellLabel(cell(0)); !ok || text != "6,000" {
		t.Errorf("Source(Text) label = %q, %v, want 6,000", text, ok)
	}
}

func firstTableOf(el *openuilang.Element) *openuilang.Element {
	if el == nil {
		return nil
	}
	if el.Type == "Table" {
		return el
	}
	for _, item := range flatten(props{el.Props}.value("children"), nil) {
		if child, ok := item.(*openuilang.Element); ok {
			if found := firstTableOf(child); found != nil {
				return found
			}
		}
	}
	return nil
}

func TestFullCellSourceCandidatesRenderWithoutCellFooters(t *testing.T) {
	for _, file := range []string{"table-cell-source-b2.genui.json", "table-cell-source-b1.genui.json"} {
		t.Run(file, func(t *testing.T) {
			data, err := os.ReadFile("../genui/testdata/" + file)
			if err != nil {
				t.Fatal(err)
			}
			view, err := Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			cellSources := map[*openuilang.Element]bool{}
			collectTableCellSources(view.tree, cellSources)
			if len(cellSources) == 0 {
				t.Fatal("fixture has no cell Source elements")
			}
			var reader Reading
			reader.Load(view)
			var footerNodes []Node
			reader.Sources = func(n Node) { footerNodes = append(footerNodes, n); ui.Text("Footer " + n.ID) }
			tt := ui.NewTester(reader.View, 1400, 1800)
			t.Cleanup(tt.Close)
			for range 3 {
				tt.Frame()
			}
			if strings.Contains(strings.Join(tt.Texts(), "\n"), "is not a component this app can show.") {
				t.Fatal("unknown component in rendered candidate view")
			}
			beforeOpen := len(footerNodes)
			if err := tt.Click("14,000 元"); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				tt.Frame()
			}
			if len(footerNodes) == beforeOpen {
				t.Fatal("opening a cell Popover drew no Source footer, so footer detection is vacuous")
			}
			for _, n := range footerNodes {
				el := elementAtPath(reader.surface.tree, n.ID)
				if el == nil || el.Type != "Source" {
					t.Fatalf("footer Node path %q resolved to %#v, want Source element", n.ID, el)
				}
				if cellSources[el] {
					t.Errorf("cell Source %s drew a footer (%+v)", n.ID, n)
				}
			}
		})
	}
}

func collectTableCellSources(value any, out map[*openuilang.Element]bool) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			collectTableCellSources(item, out)
		}
	case *openuilang.Object:
		for _, k := range v.Keys {
			collectTableCellSources(v.Values[k], out)
		}
	case *openuilang.Element:
		if v == nil {
			return
		}
		if v.Type == "Table" {
			rows, _ := props{v.Props}.value("rows").([]any)
			var mark func(any)
			mark = func(item any) {
				switch x := item.(type) {
				case []any:
					for _, e := range x {
						mark(e)
					}
				case *openuilang.Object:
					for _, k := range x.Keys {
						mark(x.Values[k])
					}
				case *openuilang.Element:
					if x == nil {
						return
					}
					if x.Type == "Source" {
						out[x] = true
					}
					if x.Type == "Popover" {
						mark(props{x.Props}.value("trigger"))
						return
					}
					mark(x.Props)
				}
			}
			mark(rows)
			return
		}
		collectTableCellSources(v.Props, out)
	}
}
