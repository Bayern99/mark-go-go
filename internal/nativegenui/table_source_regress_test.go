package nativegenui

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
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
}

func TestFormInTableCellValidatesRequiredFields(t *testing.T) {
	view, err := Open(statementJSON(t,
		`$sent = 0`,
		`root = Col([Table(["A"], [[Form([Input($val, "Email", "text", null, {required: true}), Button("Send", Action([@Set($sent, $sent + 1), @ToAssistant("go")]))])]])], Text("Sent " + $sent))`,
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
}

func TestStaticGridUsesMinChildWidthAndAdaptiveColumns(t *testing.T) {
	view, err := Open(statementJSON(t,
		`root = Col([Grid([Card([Text("GC1")]), Card([Text("GC2")]), Card([Text("GC3")])], 3, 200, 2)])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(view)
	tt := ui.NewTester(reader.View, 340, 900)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	g1, ok1 := tt.Find("GC1")
	g2, ok2 := tt.Find("GC2")
	g3, ok3 := tt.Find("GC3")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("static Grid cards missing: %v", tt.Texts())
	}
	if !(g1.Y < g2.Y && g2.Y < g3.Y) {
		t.Fatalf("static Grid ignored minChildWidth/adaptive columns at width 340: Y positions %v, %v, %v", g1.Y, g2.Y, g3.Y)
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
