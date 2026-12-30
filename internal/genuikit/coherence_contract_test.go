package genuikit_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestFormatIncludesWhereActionWrappingCoherenceAndPreservesSyntaxRule5(t *testing.T) {
	format := genuikit.Format()

	const wantRule5 = "5. `$name = default` declares a variable the reader can change. Defaults are literals (strings, signed finite numbers, booleans, null, or lists/objects of literals), never expressions, references or @calls; write derived expressions as regular statements without `$` (e.g. `total = $price * $qty`) so they update reactively. A property typed $binding<...> takes a variable and writes to it."
	if !strings.Contains(format, wantRule5) {
		t.Fatalf("genuikit.Format() altered Syntax rule 5")
	}

	for _, want := range []string{
		`8. The loop variable of @Each or @Where exists only inside that call:`,
		`- @Where(list, "name", condition): items of list where condition is true, with each item as name`,
		`@Set($var, ...)`,
		`never directly as action`,
		`Derive one dataset (@Where/@Sort/@Each) from $state`,
		`never hardcode parallel totals`,
		`A styled container; use flex only inside horizontal rows`,
		`set wrap true for multi-control toolbars`,
		`pass plural or use plain text for non-English nouns`,
		`Match each selection control's state type to option.value, and keep each Slider's initial value selectable by its step.`,
	} {
		if !strings.Contains(format, want) {
			t.Errorf("genuikit.Format() missing %q", want)
		}
	}
}

func TestEndToEndReactiveCoherenceAcrossWhereSortChartTableKPIAndSubmit(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}

	src := `$items = [
		{id: "i1", name: "Alpha", category: "core", score: 30},
		{id: "i2", name: "Beta", category: "ops", score: 50},
		{id: "i3", name: "Alpha Ops", category: "ops", score: 20}
	]
	$query = ""
	$category = "all"
	$pinned = ["i1", "i3"]
	$onlyPinned = false
	$nextId = 4
	$newName = ""
	$newCategory = "core"
	$newScore = 10

	filtered = @Where($items, "it",
		($category == "all" || it.category == $category) &&
		(!$onlyPinned || @Includes($pinned, it.id)) &&
		($query == "" || @Includes(@Lower(it.name), @Lower($query)) || @Includes(@Lower(it.category), @Lower($query)))
	)
	ordered = @Sort(filtered, "score", "desc")
	shownCount = @Count(ordered)
	shownSum = @Sum(ordered.score)
	chartRows = @Each(ordered, "it", {label: it.name, score: it.score})
	tableRows = @Each(ordered, "it", [it.name, it.category, @Format(it.score, "number")])

	controls = Row([
		Input($query, "Search"),
		SegmentedControl($category, [{value: "all", label: "All"}, {value: "core", label: "Core"}, {value: "ops", label: "Ops"}]),
		Checkbox($onlyPinned, "Pinned only"),
		Button("Toggle i2", @Set($pinned, @Toggle($pinned, "i2")))
	], 2, "center", "start", true)

	kpis = Row([
		Box([Caption("Items"), Title(@Format(shownCount, "number"), "xl")], "col", 1, 2, "surface", "md", true, null, null, 1),
		Box([Caption("Score total"), Title(@Format(shownSum, "number"), "xl")], "col", 1, 2, "surface", "md", true, null, null, 1)
	], 2)

	chart = Chart("bar", chartRows, "label", ["score"])
	table = Table(["Name", "Category", "Score"], tableRows)

	addForm = Form([
		Input($newName, "Name", "text", null, {required: true}),
		Select($newCategory, [{value: "core", label: "Core"}, {value: "ops", label: "Ops"}], "Category"),
		Input($newScore, "Score", "number", null, {required: true, min: 1}),
		Button("Add", @Submit(Action([
			@Set($items, @Append($items, {id: "i" + $nextId, name: $newName, category: $newCategory, score: $newScore})),
			@Set($pinned, @Append($pinned, "i" + $nextId)),
			@Set($nextId, $nextId + 1),
			@Reset($newName, $newScore)
		])))
	])

	root = Col([controls, kpis, chart, table, addForm])`

	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}

	wiring := prog.AnalyzeWiring()
	if len(wiring.NonActionProps) != 0 {
		t.Fatalf("unexpected non-action props: %+v", wiring.NonActionProps)
	}
	if len(wiring.VerticalFlexBoxes) != 0 {
		t.Fatalf("unexpected vertical flex boxes: %+v", wiring.VerticalFlexBoxes)
	}
	for _, name := range []string{"$query", "$category", "$onlyPinned", "$pinned"} {
		usage := wiring.StateVars[name]
		if !usage.ReadInContent || usage.ReadInSelfStyleOnly {
			t.Fatalf("state %s must affect displayed content: %+v", name, usage)
		}
	}

	sess := openuilang.NewSession()
	sess.Load(prog)

	checkCoherent := func(step string, wantCount int, wantSum string, wantFirst string) *openuilang.Element {
		t.Helper()
		root, errs, failures := sess.RenderWithDiagnostics()
		if len(errs) != 0 || len(failures) != 0 || root == nil {
			t.Fatalf("%s: render diagnostics errs=%+v failures=%+v", step, errs, failures)
		}
		children := root.Props.Values["children"].([]any)
		kpisEl := children[1].(*openuilang.Element)
		kpiBoxes := kpisEl.Props.Values["children"].([]any)
		countText, _ := kpiBoxes[0].(*openuilang.Element).Props.Values["children"].([]any)[1].(*openuilang.Element).Props.Values["text"].(string)
		sumText, _ := kpiBoxes[1].(*openuilang.Element).Props.Values["children"].([]any)[1].(*openuilang.Element).Props.Values["text"].(string)

		chartEl := children[2].(*openuilang.Element)
		chartData := chartEl.Props.Values["data"].([]any)

		tableEl := children[3].(*openuilang.Element)
		tableRows := tableEl.Props.Values["rows"].([]any)

		if len(chartData) != wantCount || len(tableRows) != wantCount {
			t.Fatalf("%s: count mismatch kpi=%s chart=%d table=%d want=%d", step, countText, len(chartData), len(tableRows), wantCount)
		}
		if countText != string(rune('0'+wantCount)) {
			t.Fatalf("%s: kpi count = %q, want %d", step, countText, wantCount)
		}
		if sumText != wantSum {
			t.Fatalf("%s: kpi sum = %q, want %q", step, sumText, wantSum)
		}
		if wantFirst != "" {
			firstTableCell := tableRows[0].([]any)[0]
			firstChartLabel := chartData[0].(*openuilang.Object).Values["label"]
			if firstTableCell != wantFirst || firstChartLabel != wantFirst {
				t.Fatalf("%s: first row table=%v chart=%v, want %q", step, firstTableCell, firstChartLabel, wantFirst)
			}
		}
		return root
	}

	root := checkCoherent("initial", 3, "100", "Beta")

	sess.Set("$query", "alpha")
	checkCoherent("query=alpha", 2, "50", "Alpha")

	sess.Set("$category", "ops")
	checkCoherent("query=alpha&category=ops", 1, "20", "Alpha Ops")

	sess.Set("$query", "")
	sess.Set("$category", "all")
	sess.Set("$onlyPinned", true)
	root = checkCoherent("onlyPinned", 2, "50", "Alpha")

	controlsEl := root.Props.Values["children"].([]any)[0].(*openuilang.Element)
	toggleBtn := controlsEl.Props.Values["children"].([]any)[3].(*openuilang.Element)
	sess.Trigger("Toggle i2", "", toggleBtn.Props.Values["action"])
	checkCoherent("after-toggle-i2", 3, "100", "Beta")

	sess.Set("$newName", "Gamma")
	sess.Set("$newCategory", "core")
	sess.Set("$newScore", 60.0)
	root = checkCoherent("before-submit", 3, "100", "Beta")

	formEl := root.Props.Values["children"].([]any)[4].(*openuilang.Element)
	addBtn := formEl.Props.Values["children"].([]any)[3].(*openuilang.Element)
	sess.Trigger("Add", "form", addBtn.Props.Values["action"])
	checkCoherent("after-submit", 4, "160", "Gamma")

	if nextID, _ := sess.Get("$nextId"); nextID != 5.0 {
		t.Fatalf("after submit $nextId = %v, want 5", nextID)
	}
	if newName, _ := sess.Get("$newName"); newName != "" {
		t.Fatalf("after submit $newName = %v, want empty reset", newName)
	}
	pinnedVal, _ := sess.Get("$pinned")
	pinnedList, _ := pinnedVal.([]any)
	if len(pinnedList) != 4 || pinnedList[3] != "i4" {
		t.Fatalf("after submit $pinned = %v, want consistent appended id i4", pinnedList)
	}
}
