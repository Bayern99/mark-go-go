package nativegenui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

func countAccessName(tt *ui.Tester, name string) int {
	n := 0
	for _, el := range tt.AccessAll() {
		if el.Name == name {
			n++
		}
	}
	return n
}

func TestTableCellSourceDrawsChildrenWithoutFooterOrUnknownComponent(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([outside, Table(["Item", "Value"], [["direct", Source(["s"], [Text("Direct cell value")])], ["variable", cellVar], ["row", Row([Source(["s"], [Text("In Row source")])])], ["col", Col([Source(["s"], [Text("In Col source")])])], ["card", Card([Source(["s"], [Text("In Card source")])])], ["pop", Popover(Text("1.89"), [Source(["s"], [Text("Popover operand source")])])]]), eachTable])`,
		`cellVar = Source(["s"], [Text("Variable cell value")])`,
		`eachTable = Table(["Each", "Value"], @Each(["alpha"], "name", [name, Source(["s"], [Text("Each cell value")])]))`,
		`outside = Source(["s"], [Text("Outside source body")])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From Report") }
	tt := ui.NewTester(reader.View, 900, 1200)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	text := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Direct cell value", "Variable cell value", "In Row source", "In Col source", "In Card source", "Each cell value", "Outside source body"} {
		if !tt.HasText(want) {
			t.Errorf("missing cell text %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "is not a component this app can show.") {
		t.Fatalf("cell Source rendered as unknown component:\n%s", text)
	}
	if got := countAccessName(tt, "From Report"); got != 1 {
		t.Fatalf("initial footers = %d, want only the outside Source footer:\n%s", got, text)
	}
	if err := tt.Click("1.89"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Popover operand source") {
		t.Fatalf("popover content Source body missing: %v", tt.Texts())
	}
	if got := countAccessName(tt, "From Report"); got != 2 {
		t.Fatalf("footers after opening Popover = %d, want outside Source plus Popover content Source footers", got)
	}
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
		`root = Col([Table(["Item", "Amount"], [["p16", Source(["s"], [Text("16,000")])], ["p9", Source(["s"], [Text("9,000")])], ["p14", Source(["s"], [Text("14,000")])]])])`,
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
		t.Errorf("Source Text amounts not right-aligned: short ends %v, long ends %v", short.X+short.W, long.X+long.W)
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

func TestTableCellSourceLabelAndSortKeyScope(t *testing.T) {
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
	if text, ok := tableCellLabel(cell(0)); !ok || text != "6,000" {
		t.Errorf("Source(Text) label = %q, %v, want 6,000", text, ok)
	}
	if _, ok := tableCellSourceText(cell(0)); !ok {
		t.Error("Source(Text) should provide a sort value")
	}
	if _, ok := tableCellSourceText(cell(1)); ok {
		t.Error("Source with two Texts should not provide a sort value")
	}
	if _, ok := tableCellSourceText(cell(2)); ok {
		t.Error("Source(Badge) should not provide a sort value")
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

func TestMinimalCellSourceCandidatesRenderWithoutCellFooters(t *testing.T) {
	for _, test := range []struct {
		file        string
		wantText    string
		openTrigger string
		popoverText string
	}{
		{"table-cell-source-b2.genui.json", "甲方案", "14,000 元", "6,000 + 5,000 + 3,000 = 14,000 元（按范围仅计布线、安装和调试，不含设备 88,000 元）。"},
		{"table-cell-source-b1.genui.json", "6,000 元", "14,000 元", "布线 6,000 元 + 安装 5,000 元 + 调试 3,000 元 = 14,000 元"},
	} {
		t.Run(test.file, func(t *testing.T) {
			data, err := os.ReadFile("../genui/testdata/" + test.file)
			if err != nil {
				t.Fatal(err)
			}
			var file map[string]any
			if err := json.Unmarshal(data, &file); err != nil {
				t.Fatal(err)
			}
			msgs := file["a2ui"].([]any)
			batch := msgs[0].(map[string]any)["createSurface"].(map[string]any)
			comps := batch["components"].([]any)
			comps[0] = `root = Col([comparison])`
			data, err = json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			view, err := Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			var reader Reading
			reader.Load(view)
			reader.Sources = func(n Node) { ui.Text("Footer " + n.ID) }
			tt := ui.NewTester(reader.View, 1280, 1600)
			t.Cleanup(tt.Close)
			tt.Frame()
			tt.Frame()
			text := strings.Join(tt.Texts(), "\n")
			if strings.Contains(text, "is not a component this app can show.") {
				t.Fatalf("unknown component in view:\n%s", text)
			}
			if !tt.HasText(test.wantText) {
				t.Fatalf("expected cell text %q missing:\n%s", test.wantText, text)
			}
			if got := countPrefixAccess(tt, "Footer "); got != 0 {
				t.Fatalf("initial footer count = %d, want 0 for cell Sources:\n%s", got, strings.Join(footerNames(tt), "\n"))
			}
			if err := tt.Click(test.openTrigger); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			if !tt.HasText(test.popoverText) {
				t.Errorf("popover Source content %q missing after click:\n%s", test.popoverText, strings.Join(tt.Texts(), "\n"))
			}
			if got := countPrefixAccess(tt, "Footer "); got == 0 {
				t.Errorf("Popover content Source did not draw a footer: count = %d", got)
			}
		})
	}
}

func countPrefixAccess(tt *ui.Tester, prefix string) int {
	n := 0
	for _, el := range tt.AccessAll() {
		if strings.HasPrefix(el.Name, prefix) {
			n++
		}
	}
	return n
}

func footerNames(tt *ui.Tester) []string {
	var out []string
	for _, el := range tt.AccessAll() {
		if strings.HasPrefix(el.Name, "Footer ") {
			out = append(out, el.Name)
		}
	}
	return out
}
