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
						"selected": {"type": "boolean"},
						"padding": {"type": "number"},
						"background": {"type": "string"}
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
				"Append": {
					"params": {
						"type": "object",
						"properties": {"list": {"type": "array"}, "item": {}},
						"required": ["list", "item"]
					},
					"returns": {"type": "array"}
				},
				"Includes": {
					"params": {
						"type": "object",
						"properties": {"list": {"type": "array"}, "item": {}},
						"required": ["list", "item"]
					},
					"returns": {"type": "boolean"}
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
	lib.RegisterFunction("Append", func(args *Object) (any, error) { return []any{}, nil })
	lib.RegisterFunction("Includes", func(args *Object) (any, error) { return false, nil })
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

func TestAnalyzeWiringStateFlowPropagationAndPressableBackground(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$tags = ["x"]
	$count = 0
	$open = false
	$tOpen = false
	$draft = ""
	$items = []
	$deadDraft = ""
	$deadItems = []
	$extReady = true
	$extUrl = "https://example.com"
	$askMsg = "help"
	$tab = "a"
	$condLive = true
	$liveOut = 0
	$condDead = true
	$deadOut = 0
	root = Col([
		Button("Urgent", @Set($tags, @Toggle($tags, "x")), @Includes($tags, "x") ? "solid" : "ghost"),
		Button("Inc", @Set($count, $count + 1)),
		Button("Flip", @Set($open, !$open)),
		Button("TernaryFlip", $tOpen ? @Set($tOpen, false) : @Set($tOpen, true), $tOpen ? "solid" : "outline"),
		Input($draft, "Draft"),
		Button("Add", @Set($items, @Append($items, $draft))),
		Text(@Count($items)),
		Input($deadDraft, "DeadDraft"),
		Button("AddDead", @Set($deadItems, @Append($deadItems, $deadDraft))),
		Button("OpenExt", $extReady ? @OpenUrl($extUrl) : null),
		Button("Ask", @ToAssistant($askMsg)),
		Pressable([Text("Tab A")], @Set($tab, "a"), $tab == "a", 2, $tab == "a" ? "surface" : "transparent"),
		Button("LiveCond", $condLive ? @Set($liveOut, 1) : null),
		Text($liveOut),
		Button("DeadCond", $condDead ? @Set($deadOut, 1) : null),
		Text("Static")
	])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()
	if report.BudgetExceeded || report.ActionBudgetExceeded {
		t.Fatalf("unexpected budget exceeded: general=%v action=%v", report.BudgetExceeded, report.ActionBudgetExceeded)
	}

	assertUsage := func(name string, wantContent, wantSelfStyle bool) {
		t.Helper()
		u := report.StateVars[name]
		if u.ReadInContent != wantContent || u.ReadInSelfStyleOnly != wantSelfStyle {
			t.Fatalf("%s = {ReadInContent:%v ReadInSelfStyleOnly:%v}, want {%v %v}", name, u.ReadInContent, u.ReadInSelfStyleOnly, wantContent, wantSelfStyle)
		}
	}

	assertUsage("$tags", false, true)
	assertUsage("$count", false, false)
	assertUsage("$open", false, false)
	assertUsage("$tOpen", false, true)
	assertUsage("$items", true, false)
	assertUsage("$draft", true, false)
	assertUsage("$deadItems", false, false)
	assertUsage("$deadDraft", false, false)
	assertUsage("$extReady", true, false)
	assertUsage("$extUrl", true, false)
	assertUsage("$askMsg", true, false)
	assertUsage("$tab", false, true)
	assertUsage("$liveOut", true, false)
	assertUsage("$condLive", true, false)
	assertUsage("$deadOut", false, false)
	assertUsage("$condDead", false, false)
}

func TestAnalyzeWiringUntakenTernaryMalformedBuiltinActionsAndRun(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$cond = true
	$a = 0
	saveMut = Mutation("save", {})
	root = Col([
		Button("BadSetTarget", $cond ? @Set($a, 1) : @Set(notState, 1)),
		Button("BadSetArity", $cond ? @Set($a, 1) : @Set($a)),
		Button("BadResetArity", $cond ? @Set($a, 1) : @Reset()),
		Button("BadOpenUrlArity", $cond ? @Set($a, 1) : @OpenUrl()),
		Button("ValidRun", $cond ? @Set($a, 1) : @Run(saveMut)),
		Text($a)
	])`
	prog := lib.Parse(src)
	report := prog.AnalyzeWiring()

	var badLabels []string
	for _, issue := range report.NonActionProps {
		badLabels = append(badLabels, issue.Label)
	}
	wantLabels := []string{"BadSetTarget", "BadSetArity", "BadResetArity", "BadOpenUrlArity"}
	if !reflect.DeepEqual(badLabels, wantLabels) {
		t.Fatalf("NonActionProps labels = %v, want %v (full: %+v)", badLabels, wantLabels, report.NonActionProps)
	}
}

func TestAnalyzeWiringUnresolvedRefsPerStatementAndSeparateBudgets(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	t.Run("unresolved_refs_preserve_owning_statement", func(t *testing.T) {
		src := `legacyMissing = Text("" + nopeIdent)
		root = Col([legacyMissing, Text("" + rootMiss)])`
		prog := lib.Parse(src)
		report := prog.AnalyzeWiring()
		want := []UnresolvedRef{
			{StatementID: "legacyMissing", Name: "nopeIdent"},
			{StatementID: "root", Name: "rootMiss"},
		}
		if !reflect.DeepEqual(report.UnresolvedRefs, want) {
			t.Fatalf("UnresolvedRefs = %+v, want %+v", report.UnresolvedRefs, want)
		}
	})

	t.Run("general_budget_exceeded_does_not_exhaust_action_budget", func(t *testing.T) {
		var b strings.Builder
		const n = 500
		for i := range n {
			fmt.Fprintf(&b, "$v%d = %d\n", i, i)
		}
		b.WriteString("allSum = $v0")
		for i := 1; i < n; i++ {
			fmt.Fprintf(&b, " + $v%d", i)
		}
		b.WriteByte('\n')
		b.WriteString("root = Col([Button(\"Apply\", Action([")
		for i := range n {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "@Set($v%d, allSum)", i)
		}
		b.WriteString("])), Text($v0)])\n")

		prog := lib.Parse(b.String())
		report := prog.AnalyzeWiring()
		if !report.BudgetExceeded {
			t.Fatalf("expected general BudgetExceeded=true for %d x %d flow edges", n, n)
		}
		if report.ActionBudgetExceeded {
			t.Fatalf("expected ActionBudgetExceeded=false when action AST is small")
		}
		if len(report.NonActionProps) != 0 {
			t.Fatalf("expected 0 NonActionProps, got %+v", report.NonActionProps)
		}
	})
}
