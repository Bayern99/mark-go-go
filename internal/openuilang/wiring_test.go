package openuilang

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func loadWiringTestLibrary(t *testing.T) *Library {
	t.Helper()
	spec := `{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Row": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Card": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Form": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Source": {"type": "object", "properties": {"sources": {"type": "array"}, "children": {"type": "array"}}, "required": ["sources", "children"]},
				"Box": {
					"type": "object",
					"properties": {
						"children": {"type": "array"},
						"direction": {"type": "string", "enum": ["row", "col"]},
						"flex": {"type": "number"}
					}
				},
				"Text": {"type": "object", "properties": {"text": {}}, "required": ["text"]},
				"Button": {
					"type": "object",
					"properties": {
						"label": {"type": "string"},
						"action": {"$ref": "#/$defs/ActionExpression"},
						"variant": {"type": "string"},
						"color": {"type": "string"},
						"disabled": {"type": "boolean"}
					},
					"required": ["label"]
				},
				"IconButton": {
					"type": "object",
					"properties": {
						"icon": {"type": "string"},
						"action": {"$ref": "#/$defs/ActionExpression"},
						"label": {"type": "string"},
						"variant": {"type": "string"}
					},
					"required": ["icon"]
				},
				"Pressable": {
					"type": "object",
					"properties": {
						"children": {"type": "array"},
						"action": {"$ref": "#/$defs/ActionExpression"},
						"selected": {"type": "boolean"}
					},
					"required": ["children"]
				},
				"Input": {
					"type": "object",
					"properties": {
						"value": {},
						"label": {"type": "string"}
					},
					"required": ["value"]
				},
				"Checkbox": {
					"type": "object",
					"properties": {
						"checked": {},
						"label": {"type": "string"}
					},
					"required": ["checked", "label"]
				},
				"Select": {
					"type": "object",
					"properties": {
						"value": {},
						"options": {"type": "array"},
						"label": {"type": "string"}
					},
					"required": ["value", "options"]
				},
				"ActionExpression": {"type": "object"}
			},
			"functions": {
				"Toggle": {
					"params": {
						"type": "object",
						"properties": {"list": {"type": "array"}, "item": {}},
						"required": ["list", "item"]
					},
					"returns": {"type": "array"}
				},
				"Trim": {
					"params": {
						"type": "object",
						"properties": {"text": {"type": "string"}},
						"required": ["text"]
					},
					"returns": {"type": "string"}
				}
			}
		},
		"components": {
			"Input": {"signature": "Input(value: $binding<string>, label?: string)"},
			"Checkbox": {"signature": "Checkbox(checked: $binding<boolean>, label: string)"},
			"Select": {"signature": "Select(value: $binding<string>, options: Option[], label?: string)"}
		}
	}`
	lib, err := LoadLibrary([]byte(spec))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("Toggle", func(args *Object) (any, error) { return []any{}, nil })
	lib.RegisterFunction("Trim", func(args *Object) (any, error) {
		s, _ := args.Get("text")
		return strings.TrimSpace(stringOrEmpty(s)), nil
	})
	lib.RegisterSubmitAction("Submit")
	lib.RegisterWhereFunction("Where")
	return lib
}

func TestAnalyzeWiringStateReadsWritesAndSelfStyle(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$writeOnlyInput = ""
	$writeOnlyAction = 0
	$normalRead = "hi"
	$rhsReadOnly = 10
	$rhsTarget = 0
	$selfStyleTab = "overview"
	$selfStyleCard = "a"
	$buttonDisabledRead = false
	$otherBtnStyle = "a"
	$assignTrimmed = ""
	searchInput = Input($writeOnlyInput, "Search")
	trimInput = Input($assignTrimmed = @Trim($value), "Trimmed")
	tabBtnVariant = $selfStyleTab == "overview" ? "solid" : "outline"
	root = Col([
		searchInput,
		trimInput,
		Text($assignTrimmed),
		Button("Bump", @Set($writeOnlyAction, 1)),
		Text($normalRead),
		Button("Copy", @Set($rhsTarget, $rhsReadOnly + 1)),
		Text($rhsTarget),
		Button("Overview", @Set($selfStyleTab, "overview"), tabBtnVariant, $selfStyleTab == "overview" ? "primary" : "danger"),
		Button("Details", @Set($selfStyleTab, "details"), $selfStyleTab == "details" ? "solid" : "outline"),
		Pressable([Text("Card A")], @Set($selfStyleCard, "a"), $selfStyleCard == "a"),
		Button("Lock", @Set($buttonDisabledRead, true), null, null, $buttonDisabledRead),
		Button("NoWriteStyle", @OpenUrl("https://example.com"), $otherBtnStyle == "a" ? "solid" : "outline")
	])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()
	if report.BudgetExceeded {
		t.Fatalf("unexpected BudgetExceeded")
	}
	wantDeclared := []string{
		"$writeOnlyInput", "$writeOnlyAction", "$normalRead", "$rhsReadOnly",
		"$rhsTarget", "$selfStyleTab", "$selfStyleCard", "$buttonDisabledRead",
		"$otherBtnStyle", "$assignTrimmed",
	}
	if !reflect.DeepEqual(report.DeclaredState, wantDeclared) {
		t.Fatalf("DeclaredState = %v, want %v", report.DeclaredState, wantDeclared)
	}

	woInput := report.StateVars["$writeOnlyInput"]
	if woInput.ReadInContent || woInput.ReadInSelfStyleOnly || woInput.WrittenByAction {
		t.Fatalf("unexpected $writeOnlyInput flags: %+v", woInput)
	}
	wantBound := []BoundControlSite{{StatementID: "searchInput", Component: "Input", Label: "Search", Prop: "value"}}
	if !reflect.DeepEqual(woInput.BoundControls, wantBound) {
		t.Fatalf("$writeOnlyInput BoundControls = %+v, want %+v", woInput.BoundControls, wantBound)
	}
	if !reflect.DeepEqual(woInput.WriteSites, []string{"searchInput"}) {
		t.Fatalf("$writeOnlyInput WriteSites = %+v, want [searchInput]", woInput.WriteSites)
	}

	woAction := report.StateVars["$writeOnlyAction"]
	if !woAction.WrittenByAction || woAction.ReadInContent || woAction.ReadInSelfStyleOnly {
		t.Fatalf("unexpected $writeOnlyAction usage: %+v", woAction)
	}

	normal := report.StateVars["$normalRead"]
	if !normal.ReadInContent || normal.ReadInSelfStyleOnly {
		t.Fatalf("unexpected $normalRead usage: %+v", normal)
	}

	rhsOnly := report.StateVars["$rhsReadOnly"]
	if !rhsOnly.ReadInContent || rhsOnly.ReadInSelfStyleOnly {
		t.Fatalf("$rhsReadOnly read in @Set RHS must set ReadInContent=true: %+v", rhsOnly)
	}

	tab := report.StateVars["$selfStyleTab"]
	if !tab.WrittenByAction || tab.ReadInContent || !tab.ReadInSelfStyleOnly {
		t.Fatalf("$selfStyleTab must be ReadInSelfStyleOnly=true and ReadInContent=false: %+v", tab)
	}

	card := report.StateVars["$selfStyleCard"]
	if !card.WrittenByAction || card.ReadInContent || !card.ReadInSelfStyleOnly {
		t.Fatalf("$selfStyleCard must be ReadInSelfStyleOnly=true and ReadInContent=false: %+v", card)
	}

	disabled := report.StateVars["$buttonDisabledRead"]
	if !disabled.ReadInContent || disabled.ReadInSelfStyleOnly {
		t.Fatalf("$buttonDisabledRead read in disabled prop must set ReadInContent=true: %+v", disabled)
	}

	otherStyle := report.StateVars["$otherBtnStyle"]
	if !otherStyle.ReadInContent || otherStyle.ReadInSelfStyleOnly {
		t.Fatalf("$otherBtnStyle on button not writing it must set ReadInContent=true: %+v", otherStyle)
	}

	if _, hasSynthValue := report.StateVars["$value"]; hasSynthValue {
		t.Fatalf("synthetic $value inside kAssign should not appear in StateVars")
	}
	trimmed := report.StateVars["$assignTrimmed"]
	if !trimmed.ReadInContent || len(trimmed.BoundControls) != 1 || trimmed.BoundControls[0].Label != "Trimmed" {
		t.Fatalf("unexpected $assignTrimmed usage: %+v", trimmed)
	}
}

func TestAnalyzeWiringOrphanComponentsVsDataHelpers(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `rows = [{name: "A"}, {name: "B"}]
	firstItem = @First(rows)
	label = "unused text"
	derived = @Each(rows, "r", {n: r.name})
	unusedAct = @Set($x, 1)
	unusedCard = Card([Text("Orphan card")])
	unusedEachCards = @Each(rows, "r", Text(r.name))
	unusedCond = true ? Source(["s1"], [Text("Orphan source")]) : null
	$x = 0
	root = Col([Text("Only root")])`
	prog := lib.Parse(src)
	report := prog.AnalyzeWiring()
	want := []OrphanComponent{
		{StatementID: "unusedCard", Component: "Card"},
		{StatementID: "unusedEachCards", Component: "Text"},
		{StatementID: "unusedCond", Component: "Source"},
	}
	if !reflect.DeepEqual(report.OrphanComponents, want) {
		t.Fatalf("OrphanComponents = %+v, want %+v", report.OrphanComponents, want)
	}
}

func TestAnalyzeWiringNonActionPropsAndVerticalFlexBoxes(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$tags = ["a"]
	$flag = false
	badActRef = @Toggle($tags, "a")
	flexInCol = Box([Text("bad")], null, 1)
	flexInBoxCol = Box([Text("bad2")], "col", 2)
	flexInRow = Box([Text("ok")], null, 1)
	zeroFlexInCol = Box([Text("ok0")], null, 0)
	root = Col([
		Button("ToggleBroken", @Toggle($tags, "a")),
		Button("ArrayBroken", [@Set($flag, true), @Reset($tags)]),
		Button("RefBroken", badActRef),
		Button("ActionStepBroken", Action([@Set($flag, true), @Toggle($tags, "a")])),
		Button("CondBroken", $flag ? @Toggle($tags, "a") : null),
		Button("CondOk", $flag ? @Set($flag, false) : null),
		Button("ActionAndOk", Action([@Set($flag, true), $flag && @Reset($tags)])),
		Button("NullOk", null),
		Button("OmittedOk"),
		flexInCol,
		Box([flexInBoxCol], "col"),
		Row([flexInRow]),
		Box([flexInRow], "row"),
		zeroFlexInCol
	])`
	prog := lib.Parse(src)
	report := prog.AnalyzeWiring()

	var badLabels []string
	for _, issue := range report.NonActionProps {
		badLabels = append(badLabels, issue.Label)
	}
	wantLabels := []string{"ToggleBroken", "ArrayBroken", "RefBroken", "ActionStepBroken", "CondBroken"}
	if !reflect.DeepEqual(badLabels, wantLabels) {
		t.Fatalf("NonActionProps labels = %v, want %v (full: %+v)", badLabels, wantLabels, report.NonActionProps)
	}

	wantFlex := []string{"flexInCol", "flexInBoxCol"}
	if !reflect.DeepEqual(report.VerticalFlexBoxes, wantFlex) {
		t.Fatalf("VerticalFlexBoxes = %v, want %v", report.VerticalFlexBoxes, wantFlex)
	}
}

func TestAnalyzeWiringSharedDAGWithinBudget(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	var b strings.Builder
	b.WriteString("$v = 1\n")
	b.WriteString("s0 = Text($v)\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "s%d = Col([s%d, s%d])\n", i, i-1, i-1)
	}
	b.WriteString("root = Col([s30, s30])\n")
	prog := lib.Parse(b.String())
	report := prog.AnalyzeWiring()
	if report.BudgetExceeded {
		t.Fatalf("shared DAG should complete without exceeding budget")
	}
	if !report.StateVars["$v"].ReadInContent {
		t.Fatalf("expected $v ReadInContent=true across shared DAG")
	}
}

func TestActionPlanInspectionHelpers(t *testing.T) {
	var nilPlan *ActionPlan
	if nilPlan.Malformed() || nilPlan.Empty() || nilPlan.HasToAssistant() {
		t.Fatalf("nil ActionPlan helpers must all return false")
	}

	lib := loadWiringTestLibrary(t)
	prog := lib.Parse(`$x = 0
	root = Col([
		Button("Ask", @ToAssistant("Help me")),
		Button("Combo", Action([@Set($x, 1), @ToAssistant("Then ask")])),
		Button("Empty", Action([])),
		Button("Broken", Action([@Set($x, 1), "not-an-action"])),
		Button("Ok", @Set($x, 2))
	])`)
	root, _ := prog.Evaluate(nil)
	btns := root.Props.Values["children"].([]any)
	planAt := func(i int) *ActionPlan {
		return btns[i].(*Element).Props.Values["action"].(*ActionPlan)
	}

	if !planAt(0).HasToAssistant() || planAt(0).Malformed() || planAt(0).Empty() {
		t.Fatalf("Ask plan unexpected: %+v", planAt(0))
	}
	if !planAt(1).HasToAssistant() || planAt(1).Malformed() || planAt(1).Empty() {
		t.Fatalf("Combo plan unexpected: %+v", planAt(1))
	}
	if !planAt(2).Empty() || planAt(2).Malformed() || planAt(2).HasToAssistant() {
		t.Fatalf("Empty plan unexpected: %+v", planAt(2))
	}
	if !planAt(3).Malformed() || planAt(3).Empty() || planAt(3).HasToAssistant() {
		t.Fatalf("Broken plan unexpected: %+v", planAt(3))
	}
	if planAt(4).Malformed() || planAt(4).Empty() || planAt(4).HasToAssistant() {
		t.Fatalf("Ok plan unexpected: %+v", planAt(4))
	}
}
