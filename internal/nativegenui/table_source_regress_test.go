package nativegenui

import (
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func cloneTreeValue(v any) any {
	switch x := v.(type) {
	case *openuilang.Element:
		if x == nil {
			return (*openuilang.Element)(nil)
		}
		c := *x
		if x.Props != nil {
			c.Props = cloneTreeValue(x.Props).(*openuilang.Object)
		}
		return &c
	case *openuilang.Object:
		if x == nil {
			return (*openuilang.Object)(nil)
		}
		c := &openuilang.Object{Keys: slices.Clone(x.Keys), Values: make(map[string]any, len(x.Values))}
		for k, val := range x.Values {
			c.Values[k] = cloneTreeValue(val)
		}
		return c
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneTreeValue(item)
		}
		return out
	default:
		return v
	}
}

func countSnapshotElements(el *openuilang.Element, seen map[*openuilang.Element]bool) int {
	if el == nil || seen[el] {
		return 0
	}
	seen[el] = true
	return 1 + countValueElements(el.Props, seen)
}

func countValueElements(v any, seen map[*openuilang.Element]bool) int {
	switch x := v.(type) {
	case *openuilang.Element:
		return countSnapshotElements(x, seen)
	case *openuilang.Object:
		if x == nil {
			return 0
		}
		n := 0
		for _, k := range x.Keys {
			n += countValueElements(x.Values[k], seen)
		}
		return n
	case []any:
		n := 0
		for _, item := range x {
			n += countValueElements(item, seen)
		}
		return n
	default:
		return 0
	}
}

func TestTableCellSourceLeavesTreeAndSharedRowsUntouched(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([pricing, List([Row(shared)])])`,
		`pricing = Table(["K", "V"], [shared, shared])`,
		`shared = ["Cable", cell]`,
		`cell = Source(["s"], [Text("6,000 shared text")])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	beforeTree := cloneTreeValue(view.tree)
	nodesBefore := len(view.Nodes)
	var probe Reading
	probe.Load(view)
	snapBefore, _ := probe.exportSnapshot()
	snapCountBefore := countSnapshotElements(snapBefore, map[*openuilang.Element]bool{})
	sharedBefore := view.sharedStatement("cell")

	var reader Reading
	reader.Load(view)
	var footerPaths []string
	reader.Sources = func(n Node) { footerPaths = append(footerPaths, n.ID); ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 1000, 900)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	if !reflect.DeepEqual(view.tree, beforeTree) {
		t.Fatal("rendering a Table mutated the shared openuilang view tree")
	}
	if len(view.Nodes) != nodesBefore {
		t.Fatalf("len(view.Nodes) changed from %d to %d after render", nodesBefore, len(view.Nodes))
	}
	snapAfter, _ := reader.exportSnapshot()
	if got := countSnapshotElements(snapAfter, map[*openuilang.Element]bool{}); got != snapCountBefore || got == 0 {
		t.Fatalf("exportSnapshot element count changed from %d to %d", snapCountBefore, got)
	}
	if view.sharedStatement("cell") != sharedBefore || !sharedBefore {
		t.Fatalf("sharedStatement = %v, want sharedBefore %v", view.sharedStatement("cell"), sharedBefore)
	}
	cellSrc := elementAtPath(view.tree, "root/0/0/1")
	if cellSrc == nil || cellSrc.Type != "Source" {
		t.Fatalf("cell Source at expected tree path is %#v, want Source", cellSrc)
	}
	hasOutsideFooter := false
	for _, id := range footerPaths {
		el := elementAtPath(view.tree, id)
		if el == nil || el.Type != "Source" {
			t.Fatalf("footer Node path %q resolved to %#v, want Source", id, el)
		}
		if strings.HasPrefix(id, "root/1/") {
			hasOutsideFooter = true
		}
	}
	if !hasOutsideFooter {
		t.Fatalf("outside shared row Source did not draw a footer (footer paths %v)", footerPaths)
	}
	view.refresh()
	if len(view.Nodes) != nodesBefore {
		t.Fatalf("after refresh len(view.Nodes) = %d, want %d", len(view.Nodes), nodesBefore)
	}
}

func TestTableCellSourceB1NodesAndSnapshotMatchBeforeAndAfterRefresh(t *testing.T) {
	data, err := os.ReadFile("../genui/testdata/table-cell-source-b1.genui.json")
	if err != nil {
		t.Fatal(err)
	}
	view, err := Open(string(data))
	if err != nil {
		t.Fatal(err)
	}
	nodesBefore := len(view.Nodes)
	if nodesBefore == 0 {
		t.Fatal("fixture has no source nodes")
	}
	var reader Reading
	reader.Load(view)
	snapBefore, _ := reader.exportSnapshot()
	countBefore := countSnapshotElements(snapBefore, map[*openuilang.Element]bool{})

	tt := ui.NewTester(reader.View, 1200, 1400)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	if len(view.Nodes) != nodesBefore {
		t.Fatalf("b1 len(view.Nodes) after render = %d, want %d", len(view.Nodes), nodesBefore)
	}
	view.refresh()
	reader.syncSlots()
	for range 3 {
		tt.Frame()
	}
	if len(view.Nodes) != nodesBefore {
		t.Fatalf("b1 len(view.Nodes) after refresh = %d, want %d (main count)", len(view.Nodes), nodesBefore)
	}
	snapAfter, _ := reader.exportSnapshot()
	if got := countSnapshotElements(snapAfter, map[*openuilang.Element]bool{}); got != countBefore {
		t.Fatalf("b1 exportSnapshot node count = %d, want %d", got, countBefore)
	}
}

func TestNamedTableCellSourceReplacingShowsPlaceholder(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Table(["K", "V"], [["a", cell]])])`,
		`cell = Source(["s"], [Text("6,000")])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Replacing = []string{"cell"}
	reader.Sources = func(n Node) { ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 800, 600)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	text := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(text, "Updating card…") || strings.Contains(text, "6,000") {
		t.Fatalf("named cell Source Replacing did not show placeholder instead of old text: %s", text)
	}
}

func TestReactivePressableAndFormWithInitiallyEmptyChildrenUpdate(t *testing.T) {
	renderStatements := func(t *testing.T, statements ...string) (*Reading, *ui.Tester) {
		t.Helper()
		view, err := Open(statementJSON(t, statements...))
		if err != nil {
			t.Fatal(err)
		}
		var reader Reading
		reader.Load(view)
		tt := ui.NewTester(reader.View, 800, 600)
		t.Cleanup(tt.Close)
		for range 3 {
			tt.Frame()
		}
		return &reader, tt
	}
	t.Run("Pressable", func(t *testing.T) {
		_, tt := renderStatements(t,
			`$show = false`,
			`root = Col([Pressable($show ? [Text("REVEALED_PRESS")] : [], @Set($show, false)), Button("Reveal", @Set($show, true))])`,
		)
		if strings.Contains(strings.Join(tt.Texts(), "\n"), "REVEALED_PRESS") {
			t.Fatal("Pressable content shown while condition is false")
		}
		if err := tt.Click("Reveal"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if !tt.HasText("REVEALED_PRESS") {
			t.Fatalf("Pressable with initially empty reactive children did not render after @Set: %v", tt.Texts())
		}
	})
	t.Run("Form", func(t *testing.T) {
		_, tt := renderStatements(t,
			`$items = []`,
			`root = Col([Form(@Each($items, "it", Text("FIELD:" + it))), Button("AddField", @Set($items, @Append($items, "Email")))])`,
		)
		if strings.Contains(strings.Join(tt.Texts(), "\n"), "FIELD:Email") {
			t.Fatal("Form item shown before items appended")
		}
		if err := tt.Click("AddField"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if !tt.HasText("FIELD:Email") {
			t.Fatalf("Form @Each with initially empty reactive items did not render after append: %v", tt.Texts())
		}
	})
}

func TestDynamicSwitchTableFlashcardDoesNotReuseOutsideSlots(t *testing.T) {
	view, err := Open(statementJSON(t,
		`$show = false`,
		`root = Col([Button("FlipMode", @Set($show, true)), $show ? Table(["A"], [[Flashcard([Source(["s"], [Text("INSIDE_TABLE_FC")])], "back")]]) : Col([Row([Flashcard([Source(["s"], [Text("OUTSIDE_FC")])], "back")])])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	var footerPaths []string
	reader.Sources = func(n Node) { footerPaths = append(footerPaths, n.ID); ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 1000, 900)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "OUTSIDE_FC") {
		t.Fatalf("initial outside Flashcard not shown: %v", tt.Texts())
	}
	footerPaths = nil
	if err := tt.Click("FlipMode"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "INSIDE_TABLE_FC") || strings.Contains(texts, "OUTSIDE_FC") {
		t.Fatalf("after switching to table Flashcard texts = %v, want only INSIDE_TABLE_FC", texts)
	}
	cellSources := map[*openuilang.Element]bool{}
	collectTableCellSources(view.tree, cellSources)
	for _, id := range footerPaths {
		el := elementAtPath(view.tree, id)
		if el != nil && cellSources[el] {
			t.Fatalf("table cell Flashcard Source %s drew a footer after dynamic switch", id)
		}
	}
}

func TestSourceSlotRespectsTableCellPlace(t *testing.T) {
	t.Run("single child", func(t *testing.T) {
		view, err := Open(statementJSON(t, `root = Source(["s"], [Text("SLOT_SRC_BODY")])`))
		if err != nil {
			t.Fatal(err)
		}
		var reader Reading
		reader.Load(view)
		reader.initSlots()
		slot := reader.slots["root"]
		if slot == nil {
			t.Fatal("root slot not initialized")
		}
		footerCalls := 0
		reader.Sources = func(n Node) { footerCalls++; ui.Text("Footer " + n.ID) }
		tt := ui.NewTester(func() {
			reader.sourceSlot(slotKey{path: "root"}, slot, 0, place{tableCell: true}, treatment{})
		}, 640, 400)
		t.Cleanup(tt.Close)
		for range 3 {
			tt.Frame()
		}
		if !strings.Contains(strings.Join(tt.Texts(), "\n"), "SLOT_SRC_BODY") {
			t.Fatalf("sourceSlot with tableCell did not draw children: %v", tt.Texts())
		}
		if footerCalls != 0 {
			t.Fatalf("sourceSlot with tableCell drew %d footers, want 0", footerCalls)
		}
	})
	t.Run("row reactive one to two children", func(t *testing.T) {
		view, err := Open(statementJSON(t, `$more = false`, `root = Source(["s"], $more ? [Text("AAA"), Text("BBB")] : [Text("AAA")])`))
		if err != nil {
			t.Fatal(err)
		}
		var reader Reading
		reader.Load(view)
		reader.initSlots()
		slot := reader.slots["root"]
		if slot == nil {
			t.Fatal("root slot not initialized")
		}
		footerCalls := 0
		reader.Sources = func(n Node) { footerCalls++; ui.Text("Footer " + n.ID) }
		tt := ui.NewTester(func() {
			ui.Row().Key("hostRow").Style(mygostyle.Gap(innerGap)).Children(func() {
				reader.sourceSlot(slotKey{path: "root"}, slot, 0, place{tableCell: true, row: true}, treatment{})
			})
		}, 800, 400)
		t.Cleanup(tt.Close)
		for range 3 {
			tt.Frame()
		}
		if !tt.HasText("AAA") || tt.HasText("BBB") || footerCalls != 0 {
			t.Fatalf("initial single child state wrong: texts=%v footers=%d", tt.Texts(), footerCalls)
		}
		reader.surface.Session.Set("$more", true)
		view.refresh()
		reader.syncSlots()
		for range 4 {
			tt.Frame()
		}
		a, okA := tt.Find("AAA")
		b, okB := tt.Find("BBB")
		if !okA || !okB {
			t.Fatalf("both AAA and BBB should render after reactive update: %v", tt.Texts())
		}
		diffX := b.X - a.X
		if b.Y < a.Y+a.H-1 || diffX < -1 || diffX > 1 {
			t.Fatalf("reactive Source in row did not switch to vertical stack after growing to 2 children: AAA=%+v BBB=%+v", a, b)
		}
		if footerCalls != 0 {
			t.Fatalf("row sourceSlot with tableCell drew %d footers, want 0", footerCalls)
		}
	})
}

func TestFormInTableCellValidatesRequiredFields(t *testing.T) {
	view, err := Open(statementJSON(t,
		`$val = ""`,
		`$sent = 0`,
		`root = Col([Table(["A"], [[Form([Input($val, "Email", "text", null, {required: true}), Button("Send", Action([@Set($sent, $sent + 1), @ToAssistant("go")]))])]]), Text("Sent " + $sent)])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 900, 700)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	sentBefore, _ := reader.surface.Session.Get("$sent")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	sentAfter, _ := reader.surface.Session.Get("$sent")
	text := strings.Join(tt.Texts(), "\n")
	if !reflect.DeepEqual(sentBefore, sentAfter) {
		t.Fatalf("Form inside Table cell submitted with empty required field: $sent %v -> %v", sentBefore, sentAfter)
	}
	if !strings.Contains(text, "This field is required") && len(reader.problems) == 0 {
		t.Fatalf("no required-field validation problem shown for Form inside Table: %s", text)
	}
	reader.surface.Session.Set("$val", "a@example.com")
	view.refresh()
	reader.syncSlots()
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	sentFinal, _ := reader.surface.Session.Get("$sent")
	if reflect.DeepEqual(sentAfter, sentFinal) {
		t.Fatalf("Form inside Table cell did not submit after filling required field: $sent stayed %v", sentFinal)
	}
}

func TestStaticPressableFlowsMatchReactive(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Pressable([Title("RT", "sm"), Text("RB")]), Table(["A"], [[Pressable([Title("ST", "sm"), Text("SB")])]])])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	reader.Sources = func(n Node) { ui.Text("Footer " + n.ID) }
	tt := ui.NewTester(reader.View, 900, 700)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	rt, ok1 := tt.Find("RT")
	rb, ok2 := tt.Find("RB")
	st, ok3 := tt.Find("ST")
	sb, ok4 := tt.Find("SB")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("Pressable Title/Text missing: %v", tt.Texts())
	}
	gapReactive := rb.Y - (rt.Y + rt.H)
	gapStatic := sb.Y - (st.Y + st.H)
	if diff := gapStatic - gapReactive; diff < -1.5 || diff > 1.5 || gapStatic >= groupGap-1 {
		t.Fatalf("static Pressable Title->Text gap = %v, reactive = %v, want flow gap innerGap=%v (not groupGap=%v)", gapStatic, gapReactive, innerGap, groupGap)
	}
}

func TestStaticGridInContainersRendersStableNonZero(t *testing.T) {
	grid := `Grid([Card([Text("GRID_ITEM_1")]), Card([Text("GRID_ITEM_2")]), Card([Text("GRID_ITEM_3")])], 3, 200, 2)`
	for name, tc := range map[string]struct {
		statements []string
		click      string
		labels     []string
	}{
		"List": {
			statements: []string{`root = Col([List([Text("BEFORE_GRID"), ` + grid + `, Text("AFTER_GRID")])])`},
			labels:     []string{"BEFORE_GRID", "GRID_ITEM_1", "GRID_ITEM_2", "GRID_ITEM_3", "AFTER_GRID"},
		},
		"Table cell": {
			statements: []string{`root = Col([Table(["Item", "Value"], [["row", ` + grid + `], ["plain", Text("PLAIN_CELL")]])])`},
			labels:     []string{"Item", "PLAIN_CELL", "GRID_ITEM_1", "GRID_ITEM_2", "GRID_ITEM_3"},
		},
		"List > Flashcard": {
			statements: []string{`root = Col([List([Flashcard([` + grid + `], "back side")])])`},
			labels:     []string{"GRID_ITEM_1", "GRID_ITEM_2", "GRID_ITEM_3"},
		},
		"cell Popover content": {
			statements: []string{`root = Col([Table(["Item", "Value"], [["row", Popover(Text("GRID_POP_TRIGGER"), [` + grid + `])]])])`},
			click:      "GRID_POP_TRIGGER",
			labels:     []string{"GRID_POP_TRIGGER", "GRID_ITEM_1", "GRID_ITEM_2", "GRID_ITEM_3"},
		},
	} {
		for _, width := range []int{340, 420} {
			t.Run(name+"/"+strconv.Itoa(width), func(t *testing.T) {
				view, err := Open(statementJSON(t, tc.statements...))
				if err != nil {
					t.Fatal(err)
				}
				var reader Reading
				reader.Load(view)
				tt := ui.NewTester(reader.View, float32(width), 1100)
				t.Cleanup(tt.Close)
				for range 6 {
					tt.Frame()
				}
				if tc.click != "" {
					if err := tt.Click(tc.click); err != nil {
						t.Fatal(err)
					}
				}
				for range 20 {
					tt.Frame()
				}
				remBefore := reader.remaining
				for range 8 {
					tt.Frame()
				}
				remAfter := reader.remaining
				if remAfter != remBefore || remAfter < 1000 {
					t.Fatalf("remaining budget unstable or exhausted: before=%d after=%d", remBefore, remAfter)
				}
				joined := strings.Join(tt.Texts(), "\n")
				if strings.Contains(joined, "is not a component this app can show") || strings.Contains(joined, "repeats too many components") {
					t.Fatalf("Grid static path degraded to notice: %s", joined)
				}
				for _, label := range tc.labels {
					box, ok := tt.Find(label)
					if !ok || box.W <= 0 || box.H <= 0 {
						t.Errorf("label %q has non-positive size or missing: ok=%v box=%+v (all texts %v)", label, ok, box, tt.Texts())
					}
				}
			})
		}
	}
}

func TestC1R2CellPressablesRenderBadgesAndLinkPosition(t *testing.T) {
	data, err := os.ReadFile("testdata/c1-r2-pressable-table.genui.json")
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
	tt := ui.NewTester(reader.View, 1100, 700)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	for _, label := range []string{"早一格 · 第 3 格", "原位置 · 第 4 格", "晚一格 · 第 5 格"} {
		box, ok := tt.Find(label)
		if !ok || box.H < 15 {
			t.Fatalf("Pressable Badge %q missing or collapsed to bar: ok=%v box=%+v", label, ok, box)
		}
	}
	if !tt.HasText("当前位置：3") {
		t.Fatalf("initial position label missing: %v", tt.Texts())
	}
	if err := tt.Click("原位置 · 第 4 格"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("当前位置：4") {
		t.Fatalf("clicking second Pressable Badge did not update $pos: %v", tt.Texts())
	}
	if err := tt.Click("晚一格 · 第 5 格"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("当前位置：5") {
		t.Fatalf("clicking third Pressable Badge did not update $pos: %v", tt.Texts())
	}
}

func TestStaticGridAdaptsColumnsWithoutRebuilding(t *testing.T) {
	grid := `Grid([Card([Text("GA_1")]), Card([Text("GA_2")]), Card([Text("GA_3")])], 3, 160, 2)`
	popGrid := `Grid([Card([Text("GA_1 a longer card body that wraps")]), Card([Text("GA_2 a longer card body that wraps")]), Card([Text("GA_3 a longer card body that wraps")])], 3, 132, 2)`
	for _, tc := range []struct {
		name      string
		statement string
		click     string
		columns   map[int]int
		minTextW  map[int]float32
	}{
		{"List", `root = Col([List([Input($q, "Query"), ` + grid + `])])`, "", map[int]int{340: 1, 420: 2, 800: 3}, nil},
		{"Table cell", `root = Col([Table(["Item", "Value"], [[Input($q, "Query"), ` + grid + `]])])`, "", map[int]int{340: 1, 420: 1, 800: 2}, nil},
		{"List > Flashcard", `root = Col([List([Input($q, "Query"), Flashcard([` + grid + `], "back side")])])`, "", map[int]int{340: 1, 420: 1, 800: 3}, nil},
		{"cell Popover content", `root = Col([Table(["Item", "Value"], [["row", Popover(Text("GA_TRIGGER"), [Input($q, "Query"), ` + popGrid + `])]])])`, "GA_TRIGGER", map[int]int{340: 2, 420: 2, 800: 2}, nil},
		{"List > Row > Grid", `root = Col([List([Input($q, "Query"), Row([` + grid + `])])])`, "", map[int]int{340: 1, 420: 2, 800: 3}, map[int]float32{340: 200, 420: 120, 800: 190}},
		{"List > Row > Grid with sibling", `root = Col([List([Input($q, "Query"), Row([` + grid + `, Card([Text("SIDE")])])])])`, "", map[int]int{340: 1, 420: 2, 800: 2}, map[int]float32{340: 200, 420: 120, 800: 130}},
		{"Table cell > Row > Grid", `root = Col([Table(["Item", "Value"], [[Input($q, "Query"), Row([` + grid + `])]])])`, "", map[int]int{340: 1, 420: 1, 800: 2}, map[int]float32{340: 80, 420: 100, 800: 130}},
	} {
		for _, width := range []int{340, 420, 800} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				view, err := Open(statementJSON(t, `$q = ""`, tc.statement))
				if err != nil {
					t.Fatal(err)
				}
				var reader Reading
				reader.Load(view)
				tt := ui.NewTester(reader.View, float32(width), 1100)
				t.Cleanup(tt.Close)
				if tc.name != "cell Popover content" {
					t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
				}
				for range 6 {
					tt.Frame()
				}
				if tc.click != "" {
					if err := tt.Click(tc.click); err != nil {
						t.Fatal(err)
					}
				}
				if err := tt.Click("Query"); err != nil {
					t.Fatal(err)
				}
				for range 20 {
					tt.Frame()
				}
				floor := reader.remaining
				for frame := range 400 {
					tt.Frame()
					if frame%50 == 49 {
						if reader.remaining < floor || reader.remaining < 1000 {
							t.Fatalf("remaining budget fell after %d frames: %d -> %d", frame+1, floor, reader.remaining)
						}
						floor = reader.remaining
					}
				}
				if !tt.Focused("Query") {
					t.Fatalf("sibling Input lost focus during %d frames", 400)
				}
				tt.Type("abc")
				for range 4 {
					tt.Frame()
				}
				if got, _ := reader.surface.Session.Get("$q"); got != "abc" {
					t.Fatalf("typing into sibling Input gave $q = %v, want abc", got)
				}
				var boxes [3]ui.Rect
				for i := range boxes {
					label := ""
					for _, s := range tt.Texts() {
						if strings.HasPrefix(s, "GA_"+strconv.Itoa(i+1)) {
							label = s
						}
					}
					if label == "" {
						t.Fatalf("grid item %d missing: %v", i+1, tt.Texts())
					}
					box, ok := tt.Find(label)
					if !ok || box.W <= 0 || box.H <= 0 {
						t.Fatalf("grid item %d missing or empty: ok=%v box=%+v texts=%v", i+1, ok, box, tt.Texts())
					}
					boxes[i] = box
				}
				columns := 0
				for _, box := range boxes {
					if box.Y == boxes[0].Y {
						columns++
					}
				}
				if want := tc.columns[width]; columns != want {
					t.Fatalf("grid shows %d columns at width %d, want %d: %+v", columns, width, want, boxes)
				}
				if columns == 2 {
					right := boxes[1].X + boxes[1].W
					if boxes[2].X != boxes[0].X || boxes[2].X+boxes[2].W < right-1 {
						t.Fatalf("lone last card does not span the grid: %+v", boxes)
					}
				}
				if minW := tc.minTextW[width]; minW > 0 && boxes[0].W < minW {
					t.Fatalf("grid item 0 is %v wide at width %d, want at least %v: %+v", boxes[0].W, width, minW, boxes)
				}
			})
		}
	}
}

func TestStaticGridResizeAcrossBreakpointsKeepsColumnsAndBudget(t *testing.T) {
	grid := `Grid([Card([Text("GA_1")]), Card([Text("GA_2")]), Card([Text("GA_3")])], 3, 160, 2)`
	view, err := Open(statementJSON(t, `root = Col([List([`+grid+`])])`))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	tt := ui.NewTester(reader.View, 420, 1100)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
	for range 10 {
		tt.Frame()
	}
	budget := reader.remaining
	steps := []struct {
		width   float32
		columns int
	}{
		{420, 2}, {800, 3}, {420, 2}, {340, 1}, {420, 2},
	}
	for _, step := range steps {
		tt.Resize(step.width, 1100)
		for range 15 {
			tt.Frame()
		}
		settled := reader.remaining
		for range 30 {
			tt.Frame()
		}
		if reader.remaining != settled || reader.remaining < budget-64 {
			t.Fatalf("grid kept rebuilding after resize to %v: budget %d -> %d -> %d", step.width, budget, settled, reader.remaining)
		}
		budget = reader.remaining
		first, ok1 := tt.Find("GA_1")
		second, ok2 := tt.Find("GA_2")
		third, ok3 := tt.Find("GA_3")
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("grid items missing after resize to %v: %v", step.width, tt.Texts())
		}
		columns := 0
		for _, box := range []ui.Rect{first, second, third} {
			if box.Y == first.Y {
				columns++
			}
		}
		if columns != step.columns {
			t.Fatalf("grid shows %d columns after resize to %v, want %d: %+v %+v %+v", columns, step.width, step.columns, first, second, third)
		}
		if step.columns == 2 && (third.X != first.X || third.X+third.W < second.X+second.W-1) {
			t.Fatalf("lone last card does not span after resize to %v: %+v %+v %+v", step.width, first, second, third)
		}
		if step.columns == 3 && third.X <= second.X {
			t.Fatalf("three cards should share one row after resize to %v: %+v %+v %+v", step.width, first, second, third)
		}
	}
}

func TestStaticGridInsideCardKeepsSourceUnframed(t *testing.T) {
	inner := `Card([Title("Outer", "md"), Grid([Source(["s"], [Card([Text("S1")]), Card([Text("S2")])])])])`
	offsets := make(map[string]float32, 2)
	for name, stmt := range map[string]string{
		"static":   `root = Col([List([` + inner + `])])`,
		"reactive": `root = Col([` + inner + `])`,
	} {
		view, err := Open(statementJSON(t, stmt))
		if err != nil {
			t.Fatal(err)
		}
		var reader Reading
		reader.Sources = func(n Node) { ui.Text("From " + n.ID) }
		reader.Load(view)
		tt := ui.NewTester(reader.View, 900, 1100)
		for range 10 {
			tt.Frame()
		}
		outer, ok1 := tt.Find("Outer")
		s1, ok2 := tt.Find("S1")
		tt.Close()
		if !ok1 || !ok2 {
			t.Fatalf("%s: Outer or S1 missing", name)
		}
		offsets[name] = s1.X - outer.X
	}
	if offsets["static"] > 14 || offsets["static"]-offsets["reactive"] > 0.5 || offsets["reactive"]-offsets["static"] > 0.5 {
		t.Fatalf("nested Source inside Card>Grid is framed differently: static offset %v, reactive offset %v", offsets["static"], offsets["reactive"])
	}
}

func TestStaticGridItemsRefreshThemeInsideShowBranches(t *testing.T) {
	jia, ok := portrait.SpaceNamed("JiaWood")
	if !ok {
		t.Fatal("missing JiaWood space")
	}
	purpleCard := `Card([Text("Purple ink", "md", "purple")])`
	purpleGrid := `Grid([` + purpleCard + `], 2, 160, 2)`
	plainCard := `Card([Text("GA_plain")])`
	for _, tc := range []struct {
		name      string
		statement string
		width     float32
	}{
		{"single card orphan then branch", `root = Col([List([Grid([` + purpleCard + `], 2, 160, 2)])])`, 800},
		{"tail card orphan then branch", `root = Col([List([Grid([` + plainCard + `, ` + plainCard + `, ` + purpleCard + `], 3, 160, 2)])])`, 420},
		{"tail card otherwise branch at one column", `root = Col([List([Grid([` + plainCard + `, ` + plainCard + `, ` + purpleCard + `], 3, 160, 2)])])`, 340},
		{"table cell orphan then branch", `root = Col([Table(["Item"], [[` + purpleGrid + `]])])`, 800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view, err := Open(statementJSON(t, tc.statement))
			if err != nil {
				t.Fatal(err)
			}
			var reader Reading
			reader.Load(view)
			spaceSig := ui.NewSignal(portrait.DefaultSpace)
			darkSig := ui.NewSignal(false)
			tt := ui.NewTester(func() {
				c := ui.Current()
				ui.Effect(func() {
					c.SetTheme(portrait.Resolve(spaceSig.Get(), darkSig.Get()).Theme)
				})
				ui.Column().Style(
					mygostyle.Width(mygostyle.Fill),
					mygostyle.Height(mygostyle.Fill),
					portrait.BackgroundStyle(func(tok *portrait.Tokens) mygostyle.Color { return tok.Colors.Paper }),
				).Children(reader.View)
			}, tc.width, 900)
			t.Cleanup(tt.Close)
			t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
			for range 10 {
				tt.Frame()
			}
			budget := reader.remaining
			inkPeak := func(bg mygostyle.Color) (int, int, int) {
				rect, ok := tt.Find("Purple ink")
				if !ok {
					t.Fatalf("Purple ink missing: %v", tt.Texts())
				}
				img := tt.Image()
				best := -1
				var r, g, b uint8
				diff := func(a, c uint8) int {
					if a > c {
						return int(a - c)
					}
					return int(c - a)
				}
				for y := int(rect.Y); y < int(rect.Y+rect.H); y++ {
					for x := int(rect.X); x < int(rect.X+rect.W); x++ {
						px := img.RGBAAt(x, y)
						d := diff(px.R, bg.R) + diff(px.G, bg.G) + diff(px.B, bg.B)
						if d > best {
							best, r, g, b = d, px.R, px.G, px.B
						}
					}
				}
				return int(r), int(g), int(b)
			}
			lightTok := portrait.Resolve(portrait.DefaultSpace, false)
			lr, lg, lb := inkPeak(lightTok.Colors.Paper)
			spaceSig.Set(jia)
			darkSig.Set(true)
			for range 20 {
				tt.Frame()
			}
			settled := reader.remaining
			for range 30 {
				tt.Frame()
			}
			darkTok := portrait.Resolve(jia, true)
			dr, dg, db := inkPeak(darkTok.Colors.Paper)
			if dr+dg+db <= lr+lg+lb+60 {
				t.Fatalf("purple ink did not brighten for dark mode: light=(%d,%d,%d) dark=(%d,%d,%d)", lr, lg, lb, dr, dg, db)
			}
			if reader.remaining != settled || reader.remaining < budget-64 {
				t.Fatalf("grid kept rebuilding after theme switch: budget %d -> %d -> %d", budget, settled, reader.remaining)
			}
		})
	}
}
