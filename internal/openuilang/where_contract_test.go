package openuilang

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func loadWhereTestLibrary(t *testing.T, registerWhere bool) *Library {
	t.Helper()
	spec := `{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {
					"type": "object",
					"properties": {"children": {"type": "array"}},
					"required": ["children"]
				},
				"Form": {
					"type": "object",
					"properties": {"children": {"type": "array"}},
					"required": ["children"]
				},
				"Box": {
					"type": "object",
					"properties": {"value": {}},
					"required": ["value"]
				},
				"Button": {
					"type": "object",
					"properties": {
						"label": {"type": "string"},
						"action": {"$ref": "#/$defs/ActionExpression"}
					},
					"required": ["label"]
				},
				"Text": {
					"type": "object",
					"properties": {"text": {"type": "string"}},
					"required": ["text"]
				},
				"Where": {
					"type": "object",
					"properties": {"label": {"type": "string"}},
					"required": ["label"]
				},
				"ActionExpression": {"type": "object"}
			},
			"functions": {
				"TakeNum": {
					"params": {
						"type": "object",
						"properties": {"n": {"type": "number"}},
						"required": ["n"]
					},
					"returns": {"type": "number"}
				},
				"Lower": {
					"params": {
						"type": "object",
						"properties": {"text": {"type": "string"}},
						"required": ["text"]
					},
					"returns": {"type": "string"}
				},
				"Boom": {
					"params": {"type": "object", "properties": {}, "required": []}
				},
				"Fallback": {
					"params": {
						"type": "object",
						"properties": {"value": {}, "fallback": {}},
						"required": ["fallback"]
					}
				}
			}
		}
	}`
	lib, err := LoadLibrary([]byte(spec))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("TakeNum", func(args *Object) (any, error) {
		n, _ := args.Get("n")
		return n, nil
	})
	lib.RegisterFunction("Lower", func(args *Object) (any, error) {
		s, _ := args.Get("text")
		return strings.ToLower(stringOrEmpty(s)), nil
	})
	lib.RegisterFunction("Boom", func(*Object) (any, error) {
		return nil, errors.New("boom")
	})
	lib.RegisterFunction("Fallback", func(args *Object) (any, error) {
		if v, _ := args.Get("value"); v != nil {
			return v, nil
		}
		fb, _ := args.Get("fallback")
		return fb, nil
	})
	lib.RegisterSubmitAction("Submit")
	if registerWhere {
		lib.RegisterWhereFunction("Where")
	}
	return lib
}

func evalFirstBox(t *testing.T, lib *Library, src string, state map[string]any) (any, *Program, []Error, []CallFailure) {
	t.Helper()
	prog := lib.Parse(src)
	var reader StateReader
	if state != nil {
		reader = func(name string) (any, bool) {
			v, ok := state[name]
			return v, ok
		}
	}
	root, runErrs, failures := prog.EvaluateWithDiagnostics(reader)
	if root == nil {
		return nil, prog, runErrs, failures
	}
	children, _ := root.Props.Get("children")
	list, _ := children.([]any)
	if len(list) == 0 {
		return nil, prog, runErrs, failures
	}
	box, ok := list[0].(*Element)
	if !ok || box == nil {
		return list[0], prog, runErrs, failures
	}
	val, _ := box.Props.Get("value")
	return val, prog, runErrs, failures
}

func TestWhereCompoundPredicateAndProjection(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	src := `rows = [
		{id: 1, status: "open", amount: 10, urgent: true},
		{id: 2, status: "closed", amount: 40, urgent: true},
		{id: 3, status: "open", amount: 25, urgent: false},
		{id: 4, status: "open", amount: 15, urgent: true}
	]
	$minAmount = 12
	matched = @Where(rows, "r", r.status == "open" && (r.amount >= $minAmount || r.urgent))
	urgentOpen = @Where(rows, r, r.status == "open" && r.urgent)
	emptyMatch = @Where(rows, "r", r.amount > 100)
	root = Col([
		Box(@Sum(matched.amount)),
		Box(@Count(urgentOpen)),
		Box(@Count(emptyMatch)),
		Box(emptyMatch.amount)
	])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if len(errs) != 0 || len(failures) != 0 || root == nil {
		t.Fatalf("unexpected eval diagnostics: errs=%+v failures=%+v", errs, failures)
	}
	children := root.Props.Values["children"].([]any)
	gotSum := children[0].(*Element).Props.Values["value"]
	if gotSum != 50.0 {
		t.Fatalf("matched sum = %#v, want 50", gotSum)
	}
	gotUrgent := children[1].(*Element).Props.Values["value"]
	if gotUrgent != 2.0 {
		t.Fatalf("urgentOpen count = %#v, want 2", gotUrgent)
	}
	gotEmptyCount := children[2].(*Element).Props.Values["value"]
	if gotEmptyCount != 0.0 {
		t.Fatalf("emptyMatch count = %#v, want 0", gotEmptyCount)
	}
	gotEmptyProj := children[3].(*Element).Props.Values["value"]
	if !reflect.DeepEqual(gotEmptyProj, []any{}) {
		t.Fatalf("emptyMatch.amount = %#v, want []any{}", gotEmptyProj)
	}
}

func TestWhereNestedWithEachAndShadowing(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	src := `x = [
		{name: "alpha", min: 5, items: [{v: 3}, {v: 7}, {v: 9}]},
		{name: "beta", min: 8, items: [{v: 4}, {v: 10}]}
	]
	counts = @Each(x, "g", @Count(@Where(g.items, "item", item.v >= g.min)))
	shadowed = @Each(x, "x", @Count(@Where(x.items, "x", x.v >= 7)))
	outerNested = @Count(@Where(x, "g", @Count(@Where(g.items, "i", i.v >= 9)) > 0))
	topShadow = @Count(@Where(x, "x", x.min >= 8))
	root = Col([Box(counts), Box(shadowed), Box(outerNested), Box(topShadow)])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	root, errs, failures := prog.EvaluateWithDiagnostics(nil)
	if len(errs) != 0 || len(failures) != 0 {
		t.Fatalf("unexpected eval diagnostics: errs=%+v failures=%+v", errs, failures)
	}
	children := root.Props.Values["children"].([]any)
	if got := children[0].(*Element).Props.Values["value"]; !reflect.DeepEqual(got, []any{2.0, 1.0}) {
		t.Fatalf("counts = %#v, want [2, 1]", got)
	}
	if got := children[1].(*Element).Props.Values["value"]; !reflect.DeepEqual(got, []any{2.0, 1.0}) {
		t.Fatalf("shadowed = %#v, want [2, 1]", got)
	}
	if got := children[2].(*Element).Props.Values["value"]; got != 2.0 {
		t.Fatalf("outerNested = %#v, want 2", got)
	}
	if got := children[3].(*Element).Props.Values["value"]; got != 1.0 {
		t.Fatalf("topShadow = %#v, want 1", got)
	}

	leakProg := lib.Parse(`items = [1, 2, 3]
	filtered = @Where(items, "scopedVar", scopedVar > 1)
	root = Col([Box(filtered), Box(scopedVar)])`)
	if !reflect.DeepEqual(leakProg.Unresolved, []string{"scopedVar"}) {
		t.Fatalf("expected scopedVar to be unresolved outside @Where, got %+v", leakProg.Unresolved)
	}
}

func TestWhereInsideSetAndEachActionsAndSubmit(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	src := `$items = [{id: 1, name: "A", keep: true}, {id: 2, name: "B", keep: false}, {id: 3, name: "C", keep: true}]
	$toDrop = [{id: 1}, {id: 3}]
	root = Col([
		Col(@Each($items, "r", Button("Del " + r.name, @Set($items, @Where($items, "x", x.id != r.id))))),
		Form([
			Button("KeepOnly", @Submit(@Set($items, @Where($items, "x", x.keep))))
		]),
		Button("BatchDrop", Action(@Each($toDrop, "d", @Set($items, @Where($items, "x", x.id != d.id)))))
	])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if len(errs) != 0 || len(failures) != 0 || root == nil {
		t.Fatalf("unexpected render diagnostics: errs=%+v failures=%+v", errs, failures)
	}
	top := root.Props.Values["children"].([]any)
	delBtns := top[0].(*Element).Props.Values["children"].([]any)
	delBPlan := delBtns[1].(*Element).Props.Values["action"].(*ActionPlan)
	if delBPlan.Malformed() || delBPlan.Invalid {
		t.Fatalf("unexpected malformed delete plan: %+v", delBPlan)
	}
	sess.Trigger("Del B", "", delBPlan)
	afterDel, _ := sess.Get("$items")
	if got := len(afterDel.([]any)); got != 2 {
		t.Fatalf("after deleting B got %d items, want 2: %#v", got, afterDel)
	}
	if firstID := afterDel.([]any)[0].(*Object).Values["id"]; firstID != 1.0 {
		t.Fatalf("first remaining id = %#v, want 1", firstID)
	}
	if secondID := afterDel.([]any)[1].(*Object).Values["id"]; secondID != 3.0 {
		t.Fatalf("second remaining id = %#v, want 3", secondID)
	}

	sess2 := NewSession()
	sess2.Load(prog)
	root2, _ := sess2.Render()
	form := root2.Props.Values["children"].([]any)[1].(*Element)
	submitPlan := form.Props.Values["children"].([]any)[0].(*Element).Props.Values["action"].(*ActionPlan)
	if !submitPlan.Submit || submitPlan.Invalid || submitPlan.Malformed() {
		t.Fatalf("unexpected submit plan: %+v", submitPlan)
	}
	sess2.Trigger("KeepOnly", "form", submitPlan)
	kept, _ := sess2.Get("$items")
	if len(kept.([]any)) != 2 {
		t.Fatalf("after submit keep got %d items, want 2", len(kept.([]any)))
	}

	sess3 := NewSession()
	sess3.Load(prog)
	root3, _ := sess3.Render()
	batchPlan := root3.Props.Values["children"].([]any)[2].(*Element).Props.Values["action"].(*ActionPlan)
	if batchPlan.Malformed() || len(batchPlan.Steps) != 2 {
		t.Fatalf("unexpected batch plan: %+v", batchPlan)
	}
	sess3.Trigger("BatchDrop", "", batchPlan)
	rem, _ := sess3.Get("$items")
	if len(rem.([]any)) != 1 || rem.([]any)[0].(*Object).Values["id"] != 2.0 {
		t.Fatalf("after batch drop got %#v, want only id=2", rem)
	}
}

func TestWhereNullAndNonListErrors(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	val, prog, runErrs, failures := evalFirstBox(t, lib, `$items = null
	root = Col([Box(@Where($items, "x", x > 0))])`, nil)
	if len(prog.Errors) != 0 || len(runErrs) != 0 || len(failures) != 0 {
		t.Fatalf("null list should succeed cleanly: parse=%+v run=%+v fail=%+v", prog.Errors, runErrs, failures)
	}
	if !reflect.DeepEqual(val, []any{}) {
		t.Fatalf("null list returned %#v, want []any{}", val)
	}

	const secret = "PRIVATE_SECRET_773311"
	val, prog, runErrs, failures = evalFirstBox(t, lib, `root = Col([Box(@Where($items, "x", x > 0))])`, map[string]any{"$items": secret})
	if val != nil || len(runErrs) == 0 || len(failures) == 0 {
		t.Fatalf("non-list should fail: val=%#v runErrs=%+v failures=%+v", val, runErrs, failures)
	}
	if failures[0].Kind != CallFailureTypeMismatch || !strings.Contains(failures[0].Detail, "expects an array") {
		t.Fatalf("unexpected call failure: %+v", failures[0])
	}
	for _, e := range runErrs {
		if strings.Contains(e.Message, secret) {
			t.Fatalf("error leaked user data: %q", e.Message)
		}
	}
}

func TestWherePredicateFaultPropagation(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	cases := []struct {
		name string
		src  string
	}{
		{"throwInPredicate", `root = Col([Box(@Fallback(@Where([1, 2], "x", @Boom()), [9]))])`},
		{"typeMismatchInPredicate", `root = Col([Box(@Fallback(@Where(["a"], "x", @TakeNum(x) > 0), [9]))])`},
		{"staticInvalidInPredicate", `root = Col([Box(@Fallback(@Where([1], "x", @TakeNum("bad") > 0), [9]))])`},
		{"unknownFnInPredicate", `root = Col([Box(@Fallback(@Where([1], "x", @Missing(x)), [9]))])`},
		{"listArgFailure", `root = Col([Box(@Fallback(@Where(@TakeNum("bad"), "x", x > 0), [9]))])`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, _, runErrs, failures := evalFirstBox(t, lib, tc.src, nil)
			if val != nil || len(runErrs) == 0 {
				t.Fatalf("predicate/list error was swallowed: val=%#v runErrs=%+v failures=%+v", val, runErrs, failures)
			}
		})
	}
}

func TestWhereArityAndVarNameValidation(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	cases := []struct {
		name      string
		src       string
		parseCode string
		failKind  CallFailureKind
	}{
		{"zeroArgs", `root = Col([Box(@Where())])`, "missing-required", CallFailureMissingRequired},
		{"oneArg", `root = Col([Box(@Where([1, 2]))])`, "missing-required", CallFailureMissingRequired},
		{"twoArgs", `root = Col([Box(@Where([1, 2], "x"))])`, "missing-required", CallFailureMissingRequired},
		{"fourArgs", `root = Col([Box(@Where([1, 2], "x", x > 0, "extra"))])`, "excess-args", CallFailureTypeMismatch},
		{"emptyVarName", `root = Col([Box(@Where([1, 2], "", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"blankVarName", `root = Col([Box(@Where([1, 2], "   ", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"paddedVarName", `root = Col([Box(@Where([1, 2], " r ", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"dollarVarName", `root = Col([Box(@Where([1, 2], "$r", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"digitStartVarName", `root = Col([Box(@Where([1, 2], "1x", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"hyphenVarName", `root = Col([Box(@Where([1, 2], "a-b", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"keywordVarName", `root = Col([Box(@Where([1, 2], "true", true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"numberVarName", `root = Col([Box(@Where([1, 2], 123, true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"nullVarName", `root = Col([Box(@Where([1, 2], null, true))])`, "type-mismatch", CallFailureTypeMismatch},
		{"stateVarName", `$v = "x"` + "\n" + `root = Col([Box(@Where([1, 2], $v, true))])`, "type-mismatch", CallFailureTypeMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, prog, _, failures := evalFirstBox(t, lib, tc.src, nil)
			if val != nil {
				t.Fatalf("expected nil value for malformed @Where, got %#v", val)
			}
			if !hasErrorCode(prog.Errors, tc.parseCode) {
				t.Fatalf("expected parse code %q, got %+v", tc.parseCode, prog.Errors)
			}
			if len(failures) == 0 || failures[0].Function != "Where" || failures[0].Kind != tc.failKind {
				t.Fatalf("expected CallFailure kind=%q for Where, got %+v", tc.failKind, failures)
			}
		})
	}
}

func TestWhereBudgetAndMaxItemsSafety(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	oversized := make([]any, maxWhereItems+1)
	for i := range oversized {
		oversized[i] = float64(i)
	}
	val, _, runErrs, failures := evalFirstBox(t, lib, `root = Col([Box(@Where($big, "x", x >= 0))])`, map[string]any{"$big": oversized})
	if val != nil || len(runErrs) == 0 || len(failures) == 0 || failures[0].Kind != CallFailureEvalError {
		t.Fatalf("expected maxWhereItems failure, got val=%#v runErrs=%+v failures=%+v", val, runErrs, failures)
	}

	prog := lib.Parse(`root = Col([Box(@Where($items, "x", x > 0))])`)
	medium := make([]any, 50)
	for i := range medium {
		medium[i] = float64(i)
	}
	smallBudget := 10
	var errs []Error
	ctx := prog.context(func(name string) (any, bool) {
		if name == "$items" {
			return medium, true
		}
		return nil, false
	}, &errs)
	ctx.faults.collectCallFailures = true
	ctx.budget = &smallBudget
	root := ctx.element(prog.Root, false)
	gotVal := root.Props.Values["children"].([]any)[0].(*Element).Props.Values["value"]
	if gotVal != nil || ctx.faults.aborted == 0 {
		t.Fatalf("expected budget abort to return nil, got val=%#v aborted=%d", gotVal, ctx.faults.aborted)
	}
	if len(ctx.faults.callFailures) == 0 || ctx.faults.callFailures[0].Function != "Where" || ctx.faults.callFailures[0].Kind != CallFailureEvalError || ctx.faults.callFailures[0].Path != "/predicate" {
		t.Fatalf("expected CallFailureEvalError at /predicate on budget abort, got %+v", ctx.faults.callFailures)
	}
}

func TestWherePredicateDynamicNullRecordsCallFailure(t *testing.T) {
	lib := loadWhereTestLibrary(t, true)
	badSrc := `rows = [{note: "OK"}, {note: null}]
	root = Col([Box(@Where(rows, "r", @Lower(r.note) == "ok"))])`
	val, prog, runErrs, failures := evalFirstBox(t, lib, badSrc, nil)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	if val != nil || len(runErrs) == 0 || len(failures) == 0 {
		t.Fatalf("dynamic null predicate failure must record CallFailure: val=%#v runErrs=%+v failures=%+v", val, runErrs, failures)
	}
	if failures[0].Function != "Where" || failures[0].Kind != CallFailureEvalError || failures[0].Path != "/predicate" {
		t.Fatalf("unexpected CallFailure: %+v", failures[0])
	}

	safeSrc := `rows = [{note: "OK"}, {note: null}]
	root = Col([Box(@Count(@Where(rows, "r", @Lower("" + r.note) == "ok")))])`
	val, prog, runErrs, failures = evalFirstBox(t, lib, safeSrc, nil)
	if len(prog.Errors) != 0 || len(runErrs) != 0 || len(failures) != 0 {
		t.Fatalf("guarded null predicate must succeed cleanly: parse=%+v run=%+v fail=%+v", prog.Errors, runErrs, failures)
	}
	if val != 1.0 {
		t.Fatalf("guarded @Where count = %#v, want 1", val)
	}
}

func TestWhereUnregisteredLibraryIsolation(t *testing.T) {
	lib := loadWhereTestLibrary(t, false)
	prog := lib.Parse(`root = Col([Box(@Where([1, 2], "x", x > 0))])`)
	if !hasErrorCode(prog.Errors, "unknown-function") {
		t.Fatalf("unregistered @Where must report unknown-function, got %+v", prog.Errors)
	}

	compProg := lib.Parse(`root = Col([Where("still a component")])`)
	if len(compProg.Errors) != 0 {
		t.Fatalf("unregistered Where component must still parse cleanly: %+v", compProg.Errors)
	}
	root, errs := compProg.Evaluate(nil)
	if len(errs) != 0 || root == nil {
		t.Fatalf("unexpected eval errs: %+v", errs)
	}
	child := root.Props.Values["children"].([]any)[0].(*Element)
	if child.Type != "Where" || child.Props.Values["label"] != "still a component" {
		t.Fatalf("expected Where component element, got %+v", child)
	}
}
