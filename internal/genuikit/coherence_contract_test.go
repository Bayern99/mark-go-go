package genuikit_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestFormatIncludesWhereActionWrappingCoherenceAndPreservesSyntaxRule5(t *testing.T) {
	format := genuikit.Format()

	const maxFormatBytes = 27533
	if len(format) > maxFormatBytes {
		t.Fatalf("len(genuikit.Format()) = %d, exceeds baseline budget %d", len(format), maxFormatBytes)
	}
	_, syntaxRest, hasSyntax := strings.Cut(format, "## Syntax")
	syntaxToLayout, _, hasLayout := strings.Cut(syntaxRest, "## Layout")
	if !hasSyntax || !hasLayout {
		t.Fatalf("genuikit.Format() missing ## Syntax or ## Layout boundaries")
	}
	syntaxThroughActionsBytes := len("## Syntax") + len(strings.TrimRight(syntaxToLayout, "\n")) + 1
	const maxSyntaxThroughActionsBytes = 19710
	if syntaxThroughActionsBytes > maxSyntaxThroughActionsBytes {
		t.Fatalf("len(Syntax..Actions) = %d, exceeds baseline budget %d", syntaxThroughActionsBytes, maxSyntaxThroughActionsBytes)
	}

	const wantRule5 = "5. `$name = default` declares a variable the reader can change. Defaults are literals (strings, signed finite numbers, booleans, null, or lists/objects of literals), never expressions, references or @calls; write derived expressions as regular statements without `$` (e.g. `total = $price * $qty`) so they update reactively. A property typed $binding<...> takes a variable and writes to it."
	if !strings.Contains(format, wantRule5) {
		t.Fatalf("genuikit.Format() altered Syntax rule 5")
	}

	if strings.Contains(format, `never Title(text: "Plan")`) {
		t.Fatalf("genuikit.Format() still contains legacy named-argument prohibition")
	}

	for _, want := range []string{
		"prop: value",
		`Title("Plan", size: "xl")`,
		`Box([...], direction: "row", gap: 3, wrap: true)`,
		`Card([...], padding: 4)`,
		`Button("Save", @Submit(act), color: "primary", size: "sm")`,
		`never place positional arguments after a named argument`,
		`For repeated UI blocks, you may define non-recursive templates`,
		`never call undefined helpers or invent components.`,
		`8. The loop variable of @Each or @Where exists only inside that call:`,
		`- @Where(list, "name", condition): items of list where condition is true, with each item as name`,
		`cond ? act : null`,
		`disabled: cond`,
		`Every create/edit/login/booking Form puts ` + "`rules`" + ` (e.g. ` + "`{required: true}`" + `) on required fields and submits with @Submit(action)`,
		`@Set($var, ...)`,
		`wrap every result-writing button in its own @Submit(action)`,
		`bare @Set only for cancel, back, edit, draft or reset`,
		`ListItem(title: string, description?: string, marker?: string, children?: Node[])`,
		`never directly as action`,
		`Action([...]) runs sequentially: later steps read values written by earlier steps`,
		`pre-toggle notice or nextId`,
		`Derive one dataset (@Where/@Sort/@Each) from $state`,
		`never hardcode parallel totals`,
		`A styled container; use flex only inside horizontal rows`,
		`pass wrap: true for multi-control toolbars`,
		`pass plural or use plain text for non-English nouns`,
		`Match each selection control's state type to option.value, and keep each Slider's initial value selectable by its step.`,
	} {
		if !strings.Contains(format, want) {
			t.Errorf("genuikit.Format() missing %q", want)
		}
	}
}

func TestFormatExampleAndNamedArgumentIdiomsParseAndRenderCleanly(t *testing.T) {
	format := genuikit.Format()
	_, example, found := strings.Cut(format, "## Example")
	if !found {
		t.Fatalf("genuikit.Format() missing ## Example")
	}
	_, body, _ := strings.Cut(example, "\n\n")
	_, program, _ := strings.Cut(body, "\n\n")

	for _, want := range []string{
		`seriesLabels: {disk: "Disk", object: "Object storage"}`,
		`timeline: true`,
		`weight: "semibold"`,
		`gap: 2`,
		`size: "lg"`,
	} {
		if !strings.Contains(program, want) {
			t.Errorf("## Example missing named-argument idiom %q", want)
		}
	}
	if strings.Contains(program, "null,") {
		t.Errorf("## Example still chains positional null arguments:\n%s", program)
	}

	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	if issues := openuilang.CheckSyntax(program); len(issues) != 0 {
		t.Fatalf("## Example syntax issues: %+v", issues)
	}
	prog := lib.Parse(program)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("## Example parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if root == nil || len(errs) != 0 || len(failures) != 0 {
		t.Fatalf("## Example render diagnostics: root=%v errs=%+v failures=%+v", root != nil, errs, failures)
	}

	idiomSrc := `$name = ""
$busy = false
$saved = false
root = Col([
	Title("Plan", size: "xl"),
	Box([Text("Row", size: "sm")], direction: "row", gap: 3, wrap: true),
	Card([
		Form([
			Input($name, label: "Name", rules: {required: true}),
			Button("Save", @Submit(@Set($saved, true)), color: "primary", size: "sm", disabled: $busy)
		])
	], padding: 4),
	Text($saved ? "Saved" : "Draft")
])`
	if issues := openuilang.CheckSyntax(idiomSrc); len(issues) != 0 {
		t.Fatalf("named-arg idiom CheckSyntax issues: %+v", issues)
	}
	idiomProg := lib.Parse(idiomSrc)
	if len(idiomProg.Errors) != 0 || len(idiomProg.Unresolved) != 0 {
		t.Fatalf("named-arg idiom parse diagnostics: errs=%+v unres=%+v", idiomProg.Errors, idiomProg.Unresolved)
	}
	if issues := idiomProg.SyntaxIssues(); len(issues) != 0 {
		t.Fatalf("named-arg idiom syntax issues: %+v", issues)
	}
	wiring := idiomProg.AnalyzeWiring()
	if len(wiring.UnruledSubmitForms) != 0 || len(wiring.ConditionalNullActionButtons) != 0 || len(wiring.ActionHazards) != 0 || len(wiring.NonActionProps) != 0 || len(wiring.VerticalFlexBoxes) != 0 {
		t.Fatalf("unexpected wiring issues on named-arg idioms: %+v", wiring)
	}
	if !wiring.StateVars["$name"].BoundInSubmittedForm {
		t.Fatalf("expected $name BoundInSubmittedForm=true, got %+v", wiring.StateVars["$name"])
	}
	idiomSess := openuilang.NewSession()
	idiomSess.Load(idiomProg)
	idiomRoot, idiomErrs, idiomFailures := idiomSess.RenderWithDiagnostics()
	if idiomRoot == nil || len(idiomErrs) != 0 || len(idiomFailures) != 0 {
		t.Fatalf("named-arg idiom render diagnostics: root=%v errs=%+v failures=%+v", idiomRoot != nil, idiomErrs, idiomFailures)
	}
	idiomChildren := idiomRoot.Props.Values["children"].([]any)
	idiomBox := idiomChildren[1].(*openuilang.Element)
	if idiomBox.Props.Values["direction"] != "row" || idiomBox.Props.Values["gap"] != 3.0 || idiomBox.Props.Values["wrap"] != true {
		t.Fatalf("unexpected Box props: %+v", idiomBox.Props.Values)
	}
	idiomCard := idiomChildren[2].(*openuilang.Element)
	if idiomCard.Props.Values["padding"] != 4.0 {
		t.Fatalf("unexpected Card props: %+v", idiomCard.Props.Values)
	}
	idiomForm := idiomCard.Props.Values["children"].([]any)[0].(*openuilang.Element)
	idiomBtn := idiomForm.Props.Values["children"].([]any)[1].(*openuilang.Element)
	if idiomBtn.Props.Values["size"] != "sm" || idiomBtn.Props.Values["disabled"] != false {
		t.Fatalf("unexpected Button props: %+v", idiomBtn.Props.Values)
	}
	idiomPlan, ok := idiomBtn.Props.Values["action"].(*openuilang.ActionPlan)
	if !ok || !idiomPlan.Submit || idiomPlan.Invalid {
		t.Fatalf("unexpected submit plan: %+v", idiomPlan)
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

	checkCoherent("initial", 3, "100", "Beta")

	sess.Set("$query", "alpha")
	checkCoherent("query=alpha", 2, "50", "Alpha")

	sess.Set("$category", "ops")
	checkCoherent("query=alpha&category=ops", 1, "20", "Alpha Ops")

	sess.Set("$query", "")
	sess.Set("$category", "all")
	sess.Set("$onlyPinned", true)
	root := checkCoherent("onlyPinned", 2, "50", "Alpha")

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

func TestWhereListMembershipGroupByAndFirstComposition(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	prog := lib.Parse(`$query = "alpha"
	$saved = ["a1", "b2"]
	items = [
		{id: "a1", name: "Alpha Launch", team: "Core", val: 30},
		{id: "a2", name: "Alpha Review", team: "Core", val: 20},
		{id: "b2", name: "Beta Sync", team: "Ops", val: 50},
		{id: "c3", name: "Gamma Prep", team: "Ops", val: 15}
	]
	byQuery = @Where(items, "x", @Includes(@Lower(x.name), @Lower($query)))
	bySaved = @Where(items, "x", @Includes($saved, x.id))
	sorted = @Sort(@Where(items, "x", x.val >= 20), "val", "desc")
	grouped = @GroupBy(@Where(items, "x", x.val >= 20), "team", "val", "sum")
	root = Col([
		Text(@Format(@Count(byQuery), "number")),
		Text(@Format(@Sum(bySaved.val), "number")),
		Text(@First(sorted).id),
		Text(@Format(@Count(grouped), "number")),
		Text(@Format(@Sum(@Where(items, "x", x.team == "Core").val), "number"))
	])`)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	renderTexts := func() []string {
		t.Helper()
		root, errs, failures := sess.RenderWithDiagnostics()
		if len(errs) != 0 || len(failures) != 0 || root == nil {
			t.Fatalf("unexpected render diagnostics: errs=%+v failures=%+v", errs, failures)
		}
		children := root.Props.Values["children"].([]any)
		got := make([]string, len(children))
		for i, child := range children {
			got[i], _ = child.(*openuilang.Element).Props.Values["text"].(string)
		}
		return got
	}
	if got, want := renderTexts(), []string{"2", "80", "b2", "2", "50"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rendered texts = %v, want %v", got, want)
	}
	sess.Set("$query", "BETA")
	sess.Set("$saved", []any{"c3"})
	if got, want := renderTexts(), []string{"1", "15", "b2", "2", "50"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reactive rendered texts = %v, want %v", got, want)
	}
}

func TestOrthogonalContainerLayoutIconButtonDisabledAndSvgTextOpacityContract(t *testing.T) {
	format := genuikit.Format()
	for _, want := range []string{
		`Containers Col, Row, Card, Form, Box share optional layout props (gap, padding, background, radius, border, width, height, flex, align).`,
		`Align: "start" | "center" | "end" | "stretch" | "baseline"; Justify: "start" | "center" | "end" | "between" | "around" | "evenly"; Radius: number | "sm" | "md" | "lg" | "full".`,
		`- Col(children: Node[], gap?: number, align?: Align, padding?: number, background?: Color, radius?: Radius, border?: boolean, width?: number, height?: number, flex?: number, justify?: Justify)`,
		`- Row(children: Node[], gap?: number, align?: Align, justify?: Justify, wrap?: boolean, padding?: number, background?: Color, radius?: Radius, border?: boolean, width?: number, height?: number, flex?: number)`,
		`- Card(children: Node[], variant?: "outline" | "soft", gap?: number, padding?: number, background?: Color, radius?: Radius, border?: boolean, width?: number, height?: number, flex?: number, align?: Align, justify?: Justify)`,
		`- Form(children: Node[], gap?: number, padding?: number, background?: Color, radius?: Radius, border?: boolean, width?: number, height?: number, flex?: number, align?: Align)`,
		`- IconButton(icon: string, action?: ActionExpression, label?: string, variant?: "outline" | "ghost" | "solid", disabled?: boolean)`,
		`- SvgText(text: string, x: number, y: number, size?: number, fill?: Color, anchor?: "start" | "middle" | "end", weight?: "normal" | "medium" | "semibold", opacity?: number)`,
	} {
		if !strings.Contains(format, want) {
			t.Errorf("genuikit.Format() missing %q", want)
		}
	}

	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	src := `$x = 0
$name = ""
root = Col([
	Row([
		Col([Text("Left")], gap: 2, align: "start", padding: 3, background: "surface", radius: "md", border: true, width: 300, height: 120, flex: 1, justify: "between"),
		Card([Text("Right")], variant: "soft", gap: 2, padding: 3, background: "surface-strong", radius: "lg", border: false, width: 320, height: 120, flex: 2, align: "center", justify: "center")
	], gap: 2, align: "stretch", justify: "start", wrap: true, padding: 2, background: "surface", radius: "sm", border: true, width: 700, height: 200, flex: 1),
	Form([
		Input($name, label: "Name", rules: {required: true}),
		IconButton("trash", @Set($x, 1), label: "Delete", variant: "ghost", disabled: true),
		Button("Save", @Submit(@Set($x, 2)))
	], gap: 3, padding: 4, background: "surface", radius: "md", border: true, width: 420, align: "stretch"),
	Svg([SvgText("A", 10, 20, size: 12, fill: "info", anchor: "middle", weight: "semibold", opacity: 0.5)], "0 0 100 40", label: "Diagram")
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if root == nil || len(errs) != 0 || len(failures) != 0 {
		t.Fatalf("render diagnostics: root=%v errs=%+v failures=%+v", root != nil, errs, failures)
	}

	posSrc := `$x = 0
root = Col([
	Col([Text("P")], 2, "center", 3, "surface", "md", true, 240, 80, 1, "center"),
	Row([Text("R")], 2, "center", "between", true, 2, "surface", "sm", true, 400, 60, 1),
	Card([Text("C")], "outline", 2, 3, "surface", "lg", false, 300, 90, 2, "start", "start"),
	Form([Text("F")], 3, 4, "surface", "md", true, 360, 100, 1, "stretch"),
	IconButton("check", @Set($x, 1), "OK", "solid", true),
	Svg([SvgText("T", 10, 20, 12, "ink", "start", "medium", 0.4)], "0 0 100 40", "Pos")
])`
	posProg := lib.Parse(posSrc)
	if len(posProg.Errors) != 0 || len(posProg.Unresolved) != 0 {
		t.Fatalf("positional parse diagnostics: errs=%+v unres=%+v", posProg.Errors, posProg.Unresolved)
	}
	posSess := openuilang.NewSession()
	posSess.Load(posProg)
	posRoot, posErrs, posFailures := posSess.RenderWithDiagnostics()
	if posRoot == nil || len(posErrs) != 0 || len(posFailures) != 0 {
		t.Fatalf("positional render diagnostics: root=%v errs=%+v failures=%+v", posRoot != nil, posErrs, posFailures)
	}
}
