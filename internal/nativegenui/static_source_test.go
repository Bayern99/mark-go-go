package nativegenui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/egoist/mygo/ui"
)

func statementJSON(t *testing.T, statements ...string) string {
	t.Helper()
	components, err := json.Marshal(statements)
	if err != nil {
		t.Fatal(err)
	}
	return `{"version":3,"language":"openui-lang/1.0","sources":{"s":{"heading":"Report"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`
}

func openTableCellPopover(t *testing.T, statements ...string) (*ui.Tester, *Reading, string) {
	t.Helper()
	view, err := Open(statementJSON(t, statements...))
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
	if err := tt.Click("1.89"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	return tt, &reader, strings.Join(tt.Texts(), "\n")
}

func TestATableCellPopoverShowsSourceContentAndFooter(t *testing.T) {
	_, _, text := openTableCellPopover(t, `root = Col([Table(["Item", "Saved"], [["Cable", Popover(Text("1.89"), [Source(["s"], [Text("19.67 minus 17.78")])])]])])`)
	if strings.Contains(text, "“Source” is not a component this app can show.") {
		t.Fatalf("a Source inside a cell Popover was not drawn:\n%s", text)
	}
	if !strings.Contains(text, "19.67 minus 17.78") {
		t.Fatalf("the Popover omitted the Source text:\n%s", text)
	}
	if !strings.Contains(text, "From Report") {
		t.Fatalf("the Popover omitted the Source footer:\n%s", text)
	}
}

func TestATableCellPopoverClickRecordsEachOperandSource(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["Item", "Saved"], [["Cable", pop]])])`,
		`pop = Popover(Text("1.89"), [first, second])`,
		`first = Source(["s"], [Text("First operand 11.11")])`,
		`second = Source(["s"], [Text("Second operand 22.22")])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	var nodes []Node
	reader.Sources = func(n Node) {
		nodes = append(nodes, n)
		ui.Text("From " + n.ComponentID)
	}
	tt := ui.NewTester(reader.View, 640, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("1.89"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("First operand 11.11") || !tt.HasText("Second operand 22.22") {
		t.Fatalf("clicking the trigger did not open the Popover: %v", tt.Texts())
	}
	var first, second Node
	for _, n := range nodes {
		switch n.ComponentID {
		case "first":
			first = n
		case "second":
			second = n
		}
	}
	if first.ID == "" || second.ID == "" || first.ID == second.ID {
		t.Fatalf("operand Sources were not recorded with their own IDs: %+v %+v", first, second)
	}
	if first.ComponentID != "first" || second.ComponentID != "second" {
		t.Fatalf("operand Sources lost their ComponentID: %+v %+v", first, second)
	}
	if elementAtPath(reader.surface.tree, second.ID) == nil {
		t.Fatalf("the second operand path %q did not resolve", second.ID)
	}
}

func TestATableCellPopoverSourceCanOpenItsMarkdownJump(t *testing.T) {
	first := "First operand 11.11 is the cable length."
	second := "Second operand 22.22 is the saved amount."
	gap := strings.Repeat("padding sentence. ", 40)
	raw := "# Report\n\nEarlier 99.99 value sits above the table.\n\n" + gap + "\n\n" + first + "\n\n" + gap + "\n\n" + second + "\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"s": {Heading: "Report"},
	}, []string{
		`root = Col([early, Table(["Item", "Saved"], [["Cable", pop]])])`,
		`early = Source(["s"], [Text("Earlier 99.99 value sits above the table.")])`,
		`pop = Popover(Text("1.89"), [one, two])`,
		`one = Source(["s"], [Text("` + first + `")])`,
		`two = Source(["s"], [Text("` + second + `")])`,
	})
	app := ui.NewTesterWith(func() { p.draw() }, 760, 1100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	t.Cleanup(app.Close)
	app.Frame()
	app.Frame()
	if err := app.Click("1.89"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText(second) {
		t.Fatalf("clicking the cell Popover did not show the Source text: %v", app.Texts())
	}
	var marks []ui.Rect
	for _, el := range app.AccessAll() {
		if el.Name == "Report" {
			marks = append(marks, el.Bounds)
		}
	}
	if len(marks) < 3 {
		t.Fatalf("expected a source mark for the earlier Source and both operands, got %d in %v", len(marks), app.Texts())
	}
	mark := marks[len(marks)-1]
	app.ClickAt(ui.Point{X: mark.X + mark.W/2, Y: mark.Y + mark.H/2})
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: Report"); !ok {
		t.Fatalf("clicking the second operand did not pin its preview: %v", app.Texts())
	}
	excerpt := ""
	for _, text := range app.Texts() {
		if strings.Contains(text, "…") && (strings.Contains(text, first) || strings.Contains(text, second) || strings.Contains(text, "Earlier 99.99")) {
			excerpt = text
		}
	}
	if excerpt == "" {
		t.Fatalf("the preview excerpt is missing: %v", app.Texts())
	}
	if strings.Contains(strings.Join(app.Texts(), "\n"), "Section only") {
		t.Fatalf("the second operand was treated as section-only: %v", app.Texts())
	}
	if !strings.Contains(excerpt, second) {
		t.Fatalf("excerpt omitted the second operand: %q", excerpt)
	}
	if strings.Contains(excerpt, first) || strings.Contains(excerpt, "Earlier 99.99") {
		t.Fatalf("excerpt pointed at another Source that shares the same id: %q", excerpt)
	}
	if err := app.Focus("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Frame()
	start, end := utf16Index(raw, second)
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("jump selection = %d..%d, want second operand %d..%d", anchor, head, start, end)
	}
	if p.win.Active().ViewMode != "markdown" || !p.win.GenUIOpen("doc") {
		t.Fatalf("Open in Markdown did not jump from the Popover Source: mode=%s open=%v", p.win.Active().ViewMode, p.win.GenUIOpen("doc"))
	}
}

func TestAStaticCardOwnsItsInnerSource(t *testing.T) {
	for name, statements := range map[string][]string{
		"reactive": {`root = Col([Card([Title("Calc", "md"), Source(["s"], [Text("19.67")])])])`},
		"static":   {`root = Col([List([ListItem("Item", null, null, [Card([Title("Calc", "md"), Source(["s"], [Text("19.67")])])])])])`},
	} {
		t.Run(name, func(t *testing.T) {
			view, err := Open(statementJSON(t, statements...))
			if err != nil {
				t.Fatal(err)
			}
			var reader Reading
			reader.Load(view)
			var owner ui.Element
			var framed bool
			reader.Sources = func(n Node) {
				owner = reader.owners.owner()
				framed = n.Framed
				ui.Text("From Report")
			}
			tt := ui.NewTester(reader.View, 640, 600)
			t.Cleanup(tt.Close)
			tt.Frame()
			tt.Frame()
			if !framed {
				t.Fatal("the Source inside the Card was not framed")
			}
			if !owner.Valid() {
				t.Fatal("the Source footer had no owner")
			}
			title, ok := tt.Find("Calc")
			if !ok {
				t.Fatalf("the Card title is missing: %v", tt.Texts())
			}
			box := owner.LayoutBounds()
			if box.H < title.H+20 || box.Y > title.Y {
				t.Fatalf("owner box %v does not cover the Card title %v", box, title)
			}
		})
	}
}

func TestStaticSourcesSideBySideAreEquallyHigh(t *testing.T) {
	short := `Source(["s"], [Card([Title("Trade-offs", "md")])])`
	tall := `Source(["s"], [Card([Title("Recommendation", "md"), Text("The search team recommends Qdrant 1.12. It is the only option that meets both targets with a single new service.", "sm")])])`
	view, err := Open(statementJSON(t, `root = Col([List([ListItem("Compare", null, null, [Row([`+short+`, `+tall+`], 4)])])])`))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("From " + n.ID) }
	tt := ui.NewTester(reader.View, 800, 600)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	var entries []ui.Rect
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "From ") {
			box, ok := tt.Find(text)
			if !ok {
				t.Fatalf("%q is not shown", text)
			}
			entries = append(entries, box)
		}
	}
	if len(entries) != 2 || entries[0].X >= entries[1].X {
		t.Fatalf("the source entries are at %v", entries)
	}
	if entries[0].Y-entries[1].Y > 0.5 || entries[1].Y-entries[0].Y > 0.5 {
		t.Errorf("the source entry under the short card is at %v, under the tall card at %v", entries[0], entries[1])
	}
}

func TestTableCellPathsKeepNullAndSliceCells(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["A", "B", "C"], [["Cable", null, Popover(Text("1.89"), [Source(["s"], [Text("Actual 19.67 value.")])])], ["Wire", [Badge("X"), Badge("Y")], Popover(Text("2.00"), [Source(["s"], [Text("Other 18.00 value.")])])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"root/0/0/2/content/0", "root/0/1/2/content/0"} {
		el := elementAtPath(view.tree, path)
		if el == nil || el.Type != "Source" {
			t.Fatalf("%s resolved to %#v, want the cell Source", path, el)
		}
	}
}

func TestAStaticSourceCardPaintsItsJump(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([List([ListItem("Calc", null, null, [src])])])`,
		`src = Source(["s"], [Card([Title("Calc", "md"), Text("19.67")])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	tt := ui.NewTesterWith(reader.View, 640, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Frame()
	reader.Highlight("src")
	tt.Frame()
	tt.Frame()
	if reader.jumpElement == nil || reader.jumpElement.Type != "Card" {
		t.Fatalf("jump target = %#v, want the inner Card", reader.jumpElement)
	}
	if reader.jumpDone != reader.jumpRun {
		t.Fatalf("static Card jump was not painted: done=%d run=%d", reader.jumpDone, reader.jumpRun)
	}
}

func TestReferenceFormulaOperandJumps(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference/A.md")
	if err != nil {
		t.Fatal(err)
	}
	view, err := os.ReadFile("testdata/reference/A2-r2.genui.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ before, after, pct, seconds string }{
		{"19.67", "17.78", "9.6%", "1.89 秒"},
		{"34.16", "20.46", "40.1%", "13.7 秒"},
		{"38.20", "27.64", "27.6%", "10.56 秒"},
	} {
		for _, trigger := range []string{row.before, row.after, row.pct, row.seconds} {
			operands := []string{row.before, row.after}
			if trigger == row.before || trigger == row.after {
				operands = []string{trigger}
			}
			for i, operand := range operands {
				t.Run(trigger+"/"+operand, func(t *testing.T) {
					checkOperandJump(t, string(raw), string(view), trigger, "分项耗时", operands, i, trigger == row.seconds)
				})
			}
		}
	}
	for i, operand := range []string{"30.68 秒", "21.96 秒", "28.4%"} {
		t.Run("overall/"+operand, func(t *testing.T) {
			checkOperandJump(t, string(raw), string(view), "28.4%", "汇总", []string{"30.68 秒", "21.96 秒", "28.4%"}, i, false)
		})
	}
}

func checkOperandJump(t *testing.T, raw, view, trigger, heading string, operands []string, i int, seconds bool) {
	t.Helper()
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: view})
	app := ui.NewTesterWith(p.draw, 1180, 1100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	t.Cleanup(app.Close)
	app.Frame()
	app.Frame()
	click := func(name string) {
		t.Helper()
		if err := app.Click(name); err != nil {
			t.Fatal(err)
		}
		app.Frame()
		app.Frame()
	}
	if seconds {
		click("节省秒数")
	}
	marks := func() []ui.Rect {
		var out []ui.Rect
		for _, el := range app.AccessAll() {
			if el.Name == heading && el.Role == ui.RoleButton {
				out = append(out, el.Bounds)
			}
		}
		return out
	}
	before := len(marks())
	click(trigger)
	if len(operands) == 2 {
		formula := "降幅 =（" + operands[0] + " − " + operands[1] + "）÷ " + operands[0]
		if seconds {
			formula = "节省秒数 = " + operands[0] + " − " + operands[1]
		}
		if !app.HasText(formula) {
			t.Fatalf("missing formula %s", formula)
		}
	}
	buttons := marks()
	if len(buttons) != before+len(operands) {
		t.Fatalf("popup added %d source buttons, want %d", len(buttons)-before, len(operands))
	}
	r := buttons[before+i]
	app.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	app.Frame()
	app.Frame()
	if app.HasText("Section only") {
		t.Fatal("operand fell back to section")
	}
	click("Open in Markdown")
	if p.win.Active().ViewMode != "markdown" || !p.win.GenUIOpen("doc") {
		t.Fatal("lost Markdown round trip")
	}
	a, b := p.win.Source().SelectionUTF16()
	start, end := utf16Index(raw, operands[i])
	if a != start || b != end {
		t.Fatalf("selection %d..%d, want %d..%d", a, b, start, end)
	}
}
