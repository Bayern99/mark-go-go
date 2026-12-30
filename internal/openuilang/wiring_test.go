package openuilang

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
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
						"label": {"type": "string"},
						"type": {"type": "string"},
						"placeholder": {"type": "string"},
						"rules": {"type": "object"}
					},
					"required": ["value"]
				},
				"TextArea": {
					"type": "object",
					"properties": {
						"value": {},
						"label": {"type": "string"},
						"placeholder": {"type": "string"},
						"rows": {"type": "number"},
						"rules": {"type": "object"}
					},
					"required": ["value"]
				},
				"Checkbox": {
					"type": "object",
					"properties": {
						"checked": {},
						"label": {"type": "string"},
						"rules": {"type": "object"}
					},
					"required": ["checked", "label"]
				},
				"Select": {
					"type": "object",
					"properties": {
						"value": {},
						"options": {"type": "array"},
						"label": {"type": "string"},
						"rules": {"type": "object"}
					},
					"required": ["value", "options"]
				},
				"Slider": {
					"type": "object",
					"properties": {
						"value": {},
						"min": {"type": "number"},
						"max": {"type": "number"},
						"label": {"type": "string"}
					},
					"required": ["value", "min", "max"]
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
				"Prepend": {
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
			},
			"actions": {
				"SaveItem": {
					"params": {
						"type": "object",
						"properties": {"title": {"type": "string"}},
						"required": ["title"]
					}
				}
			}
		},
		"components": {
			"Input": {"signature": "Input(value: $binding<string>, label?: string, type?: string, placeholder?: string, rules?: Rules)"},
			"TextArea": {"signature": "TextArea(value: $binding<string>, label?: string, placeholder?: string, rows?: number, rules?: Rules)"},
			"Checkbox": {"signature": "Checkbox(checked: $binding<boolean>, label: string, rules?: Rules)"},
			"Select": {"signature": "Select(value: $binding<string>, options: Option[], label?: string, rules?: Rules)"},
			"Slider": {"signature": "Slider(value: $binding<number>, min: number, max: number, label?: string)"}
		}
	}`
	lib, err := LoadLibrary([]byte(spec))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("Toggle", func(args *Object) (any, error) { return []any{}, nil })
	lib.RegisterFunction("Append", func(args *Object) (any, error) { return []any{}, nil })
	lib.RegisterFunction("Prepend", func(args *Object) (any, error) { return []any{}, nil })
	lib.RegisterFunction("Includes", func(args *Object) (any, error) { return false, nil })
	lib.RegisterFunction("Trim", func(args *Object) (any, error) {
		s, _ := args.Get("text")
		return strings.TrimSpace(stringOrEmpty(s)), nil
	})
	lib.RegisterSubmitAction("Submit")
	lib.RegisterWhereFunction("Where")
	lib.EnableNamedArgs()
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

func TestAnalyzeWiringBoundInSubmittedFormAndUnruledSubmitForms(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$loginEmail = ""
$loginPass = ""
$remember = false
$signedIn = false
$deadEmail = ""
$deadFlag = false
$outsideInput = ""
$unruledName = ""
$unruledBio = ""
$unruledDone = false
$ruledNote = ""
$ruledDone = false
loginForm = Form([
	Input($loginEmail, "Email", rules: {required: true, email: true}),
	Input($loginPass, "Password", rules: {required: true}),
	Checkbox($remember, "Remember me"),
	Button("Sign in", @Submit(@Set($signedIn, true)))
])
deadForm = Form([
	Input($deadEmail, "Dead Email", rules: {required: true}),
	Button("Dead Submit", @Submit(@Set($deadFlag, true)))
])
unruledForm = Form([
	Input($unruledName, "Name"),
	TextArea($unruledBio, "Bio", rules: {}),
	Button("Save", @Submit(@Set($unruledDone, true)))
])
noSubmitForm = Form([
	Input($ruledNote, "Note"),
	Button("Draft", @Set($ruledDone, true))
])
root = Col([
	loginForm,
	deadForm,
	unruledForm,
	noSubmitForm,
	Input($outsideInput, "Outside"),
	Text($signedIn ? "Welcome" : "Sign in"),
	Text($unruledDone ? "Saved" : "Idle"),
	Text($ruledDone ? "Drafted" : "None")
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()

	if !report.StateVars["$loginEmail"].BoundInSubmittedForm || report.StateVars["$loginEmail"].ReadInContent {
		t.Fatalf("$loginEmail = %+v, want BoundInSubmittedForm=true ReadInContent=false", report.StateVars["$loginEmail"])
	}
	if !report.StateVars["$loginPass"].BoundInSubmittedForm || report.StateVars["$loginPass"].ReadInContent {
		t.Fatalf("$loginPass = %+v, want BoundInSubmittedForm=true ReadInContent=false", report.StateVars["$loginPass"])
	}
	if !report.StateVars["$remember"].BoundInSubmittedForm {
		t.Fatalf("$remember must be BoundInSubmittedForm=true: %+v", report.StateVars["$remember"])
	}
	if report.StateVars["$deadEmail"].BoundInSubmittedForm {
		t.Fatalf("$deadEmail in form with non-live submit must have BoundInSubmittedForm=false: %+v", report.StateVars["$deadEmail"])
	}
	if report.StateVars["$outsideInput"].BoundInSubmittedForm {
		t.Fatalf("$outsideInput outside form must have BoundInSubmittedForm=false: %+v", report.StateVars["$outsideInput"])
	}
	if report.StateVars["$ruledNote"].BoundInSubmittedForm {
		t.Fatalf("$ruledNote in form without @Submit must have BoundInSubmittedForm=false: %+v", report.StateVars["$ruledNote"])
	}

	wantUnruled := []UnruledSubmitForm{{StatementID: "unruledForm", InputCount: 2}}
	if !reflect.DeepEqual(report.UnruledSubmitForms, wantUnruled) {
		t.Fatalf("UnruledSubmitForms = %+v, want %+v", report.UnruledSubmitForms, wantUnruled)
	}
}

func TestAnalyzeWiringSubmittedFormWithExternalOrCustomAction(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$mutTitle = ""
$urlTitle = ""
$customTitle = ""
$comboTitle = ""
$deadFlag = false
$deadOnlyField = ""
saveMutation = Mutation("save", {})
mutForm = Form([
	Input($mutTitle, "Mutation Title", rules: {required: true}),
	Button("Save Mutation", @Submit(@Run(saveMutation)))
])
urlForm = Form([
	Input($urlTitle, "URL Title", rules: {required: true}),
	Button("Open", @Submit(@OpenUrl("https://example.com")))
])
customForm = Form([
	Input($customTitle, "Custom Title", rules: {required: true}),
	Button("Custom", @Submit(@SaveItem(title: "ok")))
])
comboForm = Form([
	Input($comboTitle, "Combo Title", rules: {required: true}),
	Button("Combo", @Submit(Action([@Set($deadFlag, true), @Run(saveMutation)])))
])
deadForm = Form([
	Input($deadOnlyField, "Dead Field", rules: {required: true}),
	Button("Dead", @Submit(@Set($deadFlag, true)))
])
root = Col([mutForm, urlForm, customForm, comboForm, deadForm])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()
	for _, v := range []string{"$mutTitle", "$urlTitle", "$customTitle", "$comboTitle"} {
		if !report.StateVars[v].BoundInSubmittedForm {
			t.Fatalf("%s expected BoundInSubmittedForm=true, got %+v", v, report.StateVars[v])
		}
	}
	if report.StateVars["$deadOnlyField"].BoundInSubmittedForm {
		t.Fatalf("$deadOnlyField expected BoundInSubmittedForm=false, got %+v", report.StateVars["$deadOnlyField"])
	}
}

func TestAnalyzeWiringActionHazards(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$pinned = []
$notice = ""
$flags = []
$flagMsg = ""
$tasks = [{id: "t1", title: "One"}]
$selectedId = "t1"
$prepList = []
$prepSel = ""
$goodList = []
$goodSel = ""
badToggleBtn = Button("Pin", Action([
	@Set($pinned, @Toggle($pinned, "item1")),
	@Set($notice, @Includes($pinned, "item1") ? "Unpinned item1" : "Pinned item1")
]))
goodToggleBtn = Button("Alerts", Action([
	@Set($flags, @Toggle($flags, "alerts")),
	@Set($flagMsg, @Includes($flags, "alerts") ? "Alerts enabled" : "Alerts disabled")
]))
badAppendBtn = Button("Add Task", Action([
	@Set($tasks, @Append($tasks, {id: "t" + (@Count($tasks) + 1), title: "New"})),
	@Set($selectedId, "t" + (@Count($tasks) + 1))
]))
badPrependBtn = Button("Prepend", Action([
	@Set($prepList, @Prepend($prepList, {id: 1 + @Count($prepList)})),
	@Set($prepSel, "p" + (@Count($prepList) + 1))
]))
goodAppendBtn = Button("Good Add", Action([
	@Set($goodList, @Append($goodList, {id: "g" + (@Count($goodList) + 1)})),
	@Set($goodSel, "g" + @Count($goodList))
]))
root = Col([
	badToggleBtn,
	goodToggleBtn,
	badAppendBtn,
	badPrependBtn,
	goodAppendBtn,
	Text($notice),
	Text($flagMsg),
	Text($selectedId),
	Text($prepSel),
	Text($goodSel)
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()

	type hazardKey struct {
		kind ActionHazardKind
		stmt string
		v    string
	}
	var got []hazardKey
	for _, h := range report.ActionHazards {
		got = append(got, hazardKey{h.Kind, h.StatementID, h.StateVar})
	}
	want := []hazardKey{
		{ActionHazardToggleNoticeInversion, "badToggleBtn", "$pinned"},
		{ActionHazardPostMutateCountPlusOne, "badAppendBtn", "$tasks"},
		{ActionHazardPostMutateCountPlusOne, "badPrependBtn", "$prepList"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ActionHazards = %+v, want %+v (full: %+v)", got, want, report.ActionHazards)
	}
}

func TestAnalyzeWiringToggleHazardExemptsNegativeSemanticsLists(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	t.Run("muted_list_toggle_has_zero_hazards", func(t *testing.T) {
		src := `$muted = []
$notice = ""
btn = Button("Alerts", Action([
	@Set($muted, @Toggle($muted, "alerts")),
	@Set($notice, @Includes($muted, "alerts") ? "Alerts disabled" : "Alerts enabled")
]))
root = Col([btn, Text($notice), Text(@Count($muted))])`
		prog := lib.Parse(src)
		if len(prog.Errors) != 0 {
			t.Fatalf("unexpected parse errors: %+v", prog.Errors)
		}
		report := prog.AnalyzeWiring()
		if len(report.ActionHazards) != 0 {
			t.Fatalf("expected 0 ActionHazards for $muted, got %+v", report.ActionHazards)
		}
	})

	t.Run("negative_semantics_list_variants_exempted", func(t *testing.T) {
		negVars := []string{
			"$muted", "$hiddenSections", "$disabledFlags", "$closedPanels", "$collapsedRows",
			"$excludedIds", "$blockedUsers", "$archivedItems", "$dismissedBanners", "$ignoredWarnings",
			"$removedTags", "$deletedIds", "$inactiveNodes", "$suppressedAlerts", "$snoozedTasks",
			"$pausedJobs", "$silencedRules", "$alertsOff", "$unsubscribedTopics",
		}
		for _, v := range negVars {
			src := fmt.Sprintf(`%s = []
$msg = ""
btn = Button("Toggle", Action([
	@Set(%s, @Toggle(%s, "x")),
	@Set($msg, @Includes(%s, "x") ? "Item disabled" : "Item enabled")
]))
root = Col([btn, Text($msg), Text(@Count(%s))])`, v, v, v, v, v)
			prog := lib.Parse(src)
			report := prog.AnalyzeWiring()
			if len(report.ActionHazards) != 0 {
				t.Errorf("%s: expected 0 ActionHazards, got %+v", v, report.ActionHazards)
			}
		}
	})

	t.Run("positive_semantics_alerts_and_office_still_caught", func(t *testing.T) {
		for _, v := range []string{"$alerts", "$officeItems"} {
			src := fmt.Sprintf(`%s = []
$notice = ""
btn = Button("Toggle", Action([
	@Set(%s, @Toggle(%s, "alerts")),
	@Set($notice, @Includes(%s, "alerts") ? "Alerts disabled" : "Alerts enabled")
]))
root = Col([btn, Text($notice), Text(@Count(%s))])`, v, v, v, v, v)
			prog := lib.Parse(src)
			report := prog.AnalyzeWiring()
			if len(report.ActionHazards) != 1 || report.ActionHazards[0].Kind != ActionHazardToggleNoticeInversion || report.ActionHazards[0].StateVar != v {
				t.Errorf("%s: expected ActionHazardToggleNoticeInversion, got %+v", v, report.ActionHazards)
			}
		}
	})
}

func TestAnalyzeWiringPostMutateCountPlusOneExemptsFutureCounters(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$items = [{id: 1}]
$nextId = 2
$counter = 2
$itemSeq = 2
$upcomingId = 2
$ok = true
$posts = [{id: 1}]
$selectedId = 1
$notice = ""
goodNextBtn = Button("Add Item", Action([
	@Set($items, @Append($items, {id: @Count($items) + 1})),
	@Set($nextId, @Count($items) + 1),
	@Set($counter, @Count($items) + 1),
	@Set($itemSeq, @Count($items) + 1),
	$ok && @Set($upcomingId, @Count($items) + 1)
]))
badSelectBtn = Button("Add Post", Action([
	@Set($posts, @Append($posts, {id: @Count($posts) + 1})),
	@Set($selectedId, @Count($posts) + 1)
]))
badNoticeBtn = Button("Add Notice", Action([
	@Set($posts, @Append($posts, {id: @Count($posts) + 1})),
	@Set($notice, "Added #" + (@Count($posts) + 1))
]))
root = Col([
	goodNextBtn,
	badSelectBtn,
	badNoticeBtn,
	Text($nextId + $counter + $itemSeq + $upcomingId + $selectedId),
	Text($notice)
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()
	type hazardKey struct {
		kind ActionHazardKind
		stmt string
		v    string
	}
	var got []hazardKey
	for _, h := range report.ActionHazards {
		got = append(got, hazardKey{h.Kind, h.StatementID, h.StateVar})
	}
	want := []hazardKey{
		{ActionHazardPostMutateCountPlusOne, "badSelectBtn", "$posts"},
		{ActionHazardPostMutateCountPlusOne, "badNoticeBtn", "$posts"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ActionHazards = %+v, want %+v (full: %+v)", got, want, report.ActionHazards)
	}
}

func TestAnalyzeWiringConditionalNullActionButtonsAndUnknownComponents(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	src := `$ready = false
$ok = false
$x = 0
$n = 0
actRef = $ready ? @Set($x, 1) : null
badCard = FakeWidget("boom")
orphanFake = OrphanFake("ignored")
root = Col([
	Button("NoDisabled", $ready ? @Set($x, 1) : null),
	Button("ReversedNull", $ready ? null : @Set($x, 1)),
	Button("FromRef", actRef),
	Button("HasDisabledNamed", $ready ? @Set($x, 1) : null, disabled: !$ready),
	Button("HasDisabledPos", $ready ? @Set($x, 1) : null, null, null, !$ready),
	Button("BothNonNull", $ready ? @Set($x, 1) : @Set($x, 2)),
	IconButton("trash", $ready ? @Set($x, 0) : null, "Delete"),
	IconButton("play", $ok ? @Set($n, 1) : null, label: "Run"),
	badCard,
	Text($x + $n)
])`
	prog := lib.Parse(src)
	report := prog.AnalyzeWiring()

	wantButtons := []ConditionalNullActionButton{
		{StatementID: "root", Component: "Button", Label: "NoDisabled"},
		{StatementID: "root", Component: "Button", Label: "ReversedNull"},
		{StatementID: "root", Component: "Button", Label: "FromRef"},
	}
	if !reflect.DeepEqual(report.ConditionalNullActionButtons, wantButtons) {
		t.Fatalf("ConditionalNullActionButtons = %+v, want %+v", report.ConditionalNullActionButtons, wantButtons)
	}

	wantUnknown := []UnknownComponentRef{
		{StatementID: "badCard", Name: "FakeWidget"},
	}
	if !reflect.DeepEqual(report.UnknownComponents, wantUnknown) {
		t.Fatalf("UnknownComponents = %+v, want %+v", report.UnknownComponents, wantUnknown)
	}
}

func TestAnalyzeWiringV3DAGBlowupResistance(t *testing.T) {
	lib := loadWiringTestLibrary(t)
	var b strings.Builder
	b.WriteString("$field = \"\"\n")
	b.WriteString("$submitted = false\n")
	b.WriteString("$list = []\n")
	b.WriteString("$sel = \"\"\n")
	b.WriteString("f0 = Input($field, \"Field\")\n")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&b, "f%d = Col([f%d, f%d])\n", i, i-1, i-1)
	}
	b.WriteString("e0 = 1\n")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&b, "e%d = e%d + e%d\n", i, i-1, i-1)
	}
	b.WriteString("a0 = @Set($submitted, true)\n")
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&b, "a%d = $submitted ? a%d : a%d\n", i, i-1, i-1)
	}
	b.WriteString(`form = Form([f25, Button("Submit", @Submit(a25))])
act = Button("Add", Action([
	@Set($list, @Append($list, {id: @Count($list) + 1})),
	@Set($sel, e25 + (@Count($list) + 1))
]))
root = Col([form, act, Text($submitted ? $sel : "")])
`)
	prog := lib.Parse(b.String())
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	start := time.Now()
	report := prog.AnalyzeWiring()
	elapsed := time.Since(start)
	if elapsed > 50*time.Millisecond {
		t.Fatalf("AnalyzeWiring took %v on 2^25 DAG, expected fast completion", elapsed)
	}
	if report.BudgetExceeded || report.ActionBudgetExceeded {
		t.Fatalf("2^25 DAG should complete without exceeding budget: general=%v action=%v", report.BudgetExceeded, report.ActionBudgetExceeded)
	}
	if !report.StateVars["$field"].BoundInSubmittedForm {
		t.Fatalf("expected $field BoundInSubmittedForm=true across 2^25 DAG")
	}
	if len(report.UnruledSubmitForms) != 1 || report.UnruledSubmitForms[0].StatementID != "form" {
		t.Fatalf("expected unruled form detected across 2^25 DAG, got %+v", report.UnruledSubmitForms)
	}
	if len(report.ActionHazards) != 1 || report.ActionHazards[0].Kind != ActionHazardPostMutateCountPlusOne {
		t.Fatalf("expected ActionHazardPostMutateCountPlusOne across 2^25 DAG, got %+v", report.ActionHazards)
	}
}
