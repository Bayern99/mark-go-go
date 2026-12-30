package openuilang

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func loadNamedArgsTestLibrary(t *testing.T, enableNamed bool) *Library {
	t.Helper()
	spec := `{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}, "gap": {"type": "number"}}, "required": ["children"]},
				"Box": {
					"type": "object",
					"properties": {
						"children": {"type": "array"},
						"direction": {"type": "string", "enum": ["row", "col"]},
						"gap": {"type": "number"},
						"padding": {"type": "number"},
						"flex": {"type": "number"},
						"wrap": {"type": "boolean"}
					}
				},
				"Card": {
					"type": "object",
					"properties": {
						"children": {"type": "array"},
						"variant": {"type": "string", "enum": ["outline", "soft"]},
						"gap": {"type": "number"},
						"padding": {"type": "number"}
					},
					"required": ["children"]
				},
				"Divider": {"type": "object", "properties": {}},
				"Text": {"type": "object", "properties": {"text": {}, "size": {"type": "string", "enum": ["xs", "sm", "md", "lg"]}}, "required": ["text"]},
				"Button": {
					"type": "object",
					"properties": {
						"label": {"type": "string"},
						"action": {"$ref": "#/$defs/ActionExpression"},
						"variant": {"type": "string", "enum": ["solid", "outline", "soft", "ghost"]},
						"color": {"type": "string"},
						"size": {"type": "string", "enum": ["sm", "md", "lg"]},
						"disabled": {"type": "boolean"}
					},
					"required": ["label"]
				},
				"Form": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Input": {
					"type": "object",
					"properties": {
						"value": {},
						"label": {"type": "string"},
						"type": {"type": "string", "enum": ["text", "number"]},
						"placeholder": {"type": "string"},
						"rules": {"type": "object"}
					},
					"required": ["value"]
				},
				"ActionExpression": {"type": "object"}
			},
			"functions": {
				"Format": {
					"params": {
						"type": "object",
						"properties": {
							"value": {"type": "number"},
							"style": {"type": "string", "enum": ["number", "currency", "percent"]},
							"decimals": {"type": "number"}
						},
						"required": ["value"]
					},
					"returns": {"type": "string"}
				},
				"Concat": {
					"params": {
						"type": "object",
						"properties": {
							"list": {"type": "array"},
							"more": {"type": "array"}
						},
						"required": ["list", "more"]
					},
					"returns": {"type": "array"}
				}
			}
		},
		"components": {
			"Input": {"signature": "Input(value: $binding<string>, label?: string, type?: string, placeholder?: string, rules?: Rules)"}
		}
	}`
	lib, err := LoadLibrary([]byte(spec))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("Format", func(args *Object) (any, error) {
		v, _ := args.Get("value")
		style, _ := args.Get("style")
		dec, _ := args.Get("decimals")
		return fmt.Sprintf("%v:%v:%v", v, style, dec), nil
	})
	lib.RegisterFunction("Concat", func(args *Object) (any, error) {
		a, _ := args.Values["list"].([]any)
		b, _ := args.Values["more"].([]any)
		out := make([]any, 0, len(a)+len(b))
		out = append(out, a...)
		out = append(out, b...)
		return out, nil
	})
	lib.RegisterSubmitAction("Submit")
	lib.RegisterWhereFunction("Where")
	if enableNamed {
		lib.EnableNamedArgs()
	}
	return lib
}

func TestNamedArgsPositionalMixingAndOutOfOrderEquivalence(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)
	positional := lib.Parse(`$busy = false
$q = "abc"
$saved = false
root = Col([
	Box([Text("hi")], "row", 3, 4, null, true),
	Card([Text("body")], null, null, 4),
	Button("Save", @Submit(@Set($saved, true)), null, null, "sm", $busy),
	Input($q, null, null, "Search...", {required: true}),
	Text(@Format(42, "currency", 2))
])`)
	named := lib.Parse(`$busy = false
$q = "abc"
$saved = false
root = Col([
	Box([Text("hi")], wrap: true, padding: 4, gap: 3, direction: "row"),
	Card([Text("body")], padding: 4),
	Button("Save", @Submit(action: @Set(value: true, variable: $saved)), disabled: $busy, size: "sm"),
	Input($q, rules: {required: true}, placeholder: "Search..."),
	Text(@Format(decimals: 2, value: 42, style: "currency"))
])`)

	if len(positional.Errors) != 0 {
		t.Fatalf("positional errors: %+v", positional.Errors)
	}
	if len(named.Errors) != 0 {
		t.Fatalf("named errors: %+v", named.Errors)
	}

	posTree, posErrs := positional.Evaluate(nil)
	namedTree, namedErrs := named.Evaluate(nil)
	if len(posErrs) != 0 || len(namedErrs) != 0 {
		t.Fatalf("eval errors: pos=%+v named=%+v", posErrs, namedErrs)
	}
	if !same(summarize(posTree, positional), summarize(namedTree, named)) {
		t.Fatalf("named tree mismatch:\n got %+v\nwant %+v", summarize(namedTree, named), summarize(posTree, positional))
	}
}

func TestNamedArgsDynamicComponentsBindingsAndSubstitutions(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)
	src := `$email = "a@b.com"
$show = true
$picked = ""
rows = [{id: "r1", active: true, name: "Alpha"}, {id: "r2", active: false, name: "Beta"}, {id: "r3", active: true, name: "Gamma"}]
shown = @Where(predicate: r.active, varName: "r", list: rows)
cards = @Each(template: Box([Button(action: @Set(variable: $picked, value: it.id), label: it.name, size: "sm")], direction: "row", gap: 2), varName: "it", array: shown)
root = Col([
	$show ? Input(label: "Email", value: $email, placeholder: "you@example.com") : null,
	Box(children: cards, direction: "col")
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	if len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected unresolved refs: %+v", prog.Unresolved)
	}
	sess := NewSession()
	sess.Load(prog)
	tree, errs := sess.Render()
	if len(errs) != 0 || tree == nil {
		t.Fatalf("render failed: tree=%v errs=%+v", tree, errs)
	}

	children := tree.Props.Values["children"].([]any)
	inp := children[0].(*Element)
	if inp.Type != "Input" {
		t.Fatalf("expected Input, got %s", inp.Type)
	}
	binding, ok := inp.Props.Values["value"].(*Binding)
	if !ok || binding.Target != "$email" {
		t.Fatalf("expected $email binding, got %#v", inp.Props.Values["value"])
	}
	if inp.Props.Values["label"] != "Email" || inp.Props.Values["placeholder"] != "you@example.com" {
		t.Fatalf("unexpected Input props: %+v", inp.Props.Values)
	}

	outerBox := children[1].(*Element)
	cardList := outerBox.Props.Values["children"].([]any)
	if len(cardList) != 2 {
		t.Fatalf("expected 2 filtered cards, got %d", len(cardList))
	}
	firstBtn := cardList[0].(*Element).Props.Values["children"].([]any)[0].(*Element)
	if firstBtn.Props.Values["label"] != "Alpha" || firstBtn.Props.Values["size"] != "sm" {
		t.Fatalf("unexpected first button props: %+v", firstBtn.Props.Values)
	}
	sess.Trigger("Alpha", "", firstBtn.Props.Values["action"])
	gotPicked, _ := sess.Get("$picked")
	if gotPicked != "r1" {
		t.Fatalf("$picked = %v, want r1", gotPicked)
	}
}

func TestNamedArgsTernaryAndObjectInsideCallsUnchanged(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)
	src := `flag = true
$x = 0
$y = 0
root = Col([
	Button("Go", flag ? @Set($x, 1) : @Set($y, 2), variant: flag ? "solid" : "outline"),
	Input($x, rules: {required: true, min: 1}),
	Text($x + $y)
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	tree, errs := prog.Evaluate(nil)
	if len(errs) != 0 || tree == nil {
		t.Fatalf("eval failed: %+v", errs)
	}
	children := tree.Props.Values["children"].([]any)
	btn := children[0].(*Element)
	if btn.Props.Values["variant"] != "solid" {
		t.Fatalf("variant = %v, want solid", btn.Props.Values["variant"])
	}
	plan := btn.Props.Values["action"].(*ActionPlan)
	if len(plan.Steps) != 1 || plan.Steps[0].Target != "$x" {
		t.Fatalf("unexpected action plan: %+v", plan)
	}
}

func TestNamedArgsErrorsRejectedCleanly(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)

	cases := []struct {
		name     string
		src      string
		wantCode string
		wantSub  string
	}{
		{
			name:     "positional_after_named_component",
			src:      `root = Box([Text("a")], gap: 2, "row")`,
			wantCode: "positional-after-named",
		},
		{
			name:     "duplicate_by_position_and_name",
			src:      `root = Box([Text("a")], "row", direction: "col")`,
			wantCode: "duplicate-prop",
			wantSub:  "direction",
		},
		{
			name:     "duplicate_repeated_name",
			src:      `root = Card([Text("a")], padding: 2, padding: 4)`,
			wantCode: "duplicate-prop",
			wantSub:  "padding",
		},
		{
			name:     "unknown_prop_with_suggestion",
			src:      `root = Box([Text("a")], directon: "row")`,
			wantCode: "unknown-prop",
			wantSub:  "did you mean \"direction\"",
		},
		{
			name:     "unknown_prop_on_zero_arg_component",
			src:      `root = Col([Divider(size: 1)])`,
			wantCode: "unknown-prop",
			wantSub:  "takes no arguments",
		},
		{
			name:     "unknown_prop_on_function",
			src:      `root = Col([Text(@Format(value: 10, bogus: 1))])`,
			wantCode: "unknown-prop",
			wantSub:  "bogus",
		},
		{
			name:     "duplicate_prop_on_function",
			src:      `root = Col([Text(@Format(10, value: 20))])`,
			wantCode: "duplicate-prop",
			wantSub:  "value",
		},
		{
			name:     "positional_after_named_on_function",
			src:      `root = Col([Text(@Format(value: 10, "currency"))])`,
			wantCode: "positional-after-named",
		},
		{
			name:     "unknown_prop_on_where",
			src:      `rows = [{a: 1}]` + "\n" + `root = Col([Text(@Count(@Where(list: rows, varName: "r", bogus: true)))])`,
			wantCode: "unknown-prop",
			wantSub:  "bogus",
		},
		{
			name:     "missing_required_on_named_where",
			src:      `rows = [{a: 1}]` + "\n" + `root = Col([Text(@Count(@Where(list: rows, varName: "r")))])`,
			wantCode: "missing-required",
			wantSub:  "/predicate",
		},
		{
			name:     "unknown_prop_on_submit",
			src:      `$x = 0` + "\n" + `root = Form([Button("Go", @Submit(act: @Set($x, 1)))])`,
			wantCode: "unknown-prop",
			wantSub:  "act",
		},
		{
			name:     "unknown_prop_on_dynamic_component",
			src:      `$on = true` + "\n" + `root = Col([$on ? Card([Text("x")], bogus: 1) : null])`,
			wantCode: "unknown-prop",
			wantSub:  "bogus",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			found := false
			for _, e := range prog.Errors {
				if e.Code == tc.wantCode {
					if tc.wantSub == "" || strings.Contains(e.Message, tc.wantSub) {
						found = true
						break
					}
				}
			}
			if !found {
				t.Fatalf("expected error code=%q containing %q, got %+v", tc.wantCode, tc.wantSub, prog.Errors)
			}
		})
	}
}

func TestNamedArgsWiringAndStreamAndMergeSupport(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)
	src := `$email = ""
$x = 0
box = Box([Text("a")], flex: 1)
root = Col([
	Input(value: $email, label: "Email"),
	Button("Go", action: @Set(variable: $x, value: 1)),
	Text($x),
	box
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	report := prog.AnalyzeWiring()
	if !reflect.DeepEqual(report.VerticalFlexBoxes, []string{"box"}) {
		t.Fatalf("VerticalFlexBoxes = %v, want [box]", report.VerticalFlexBoxes)
	}
	if len(report.StateVars["$email"].BoundControls) != 1 || report.StateVars["$email"].BoundControls[0].Label != "Email" {
		t.Fatalf("unexpected $email BoundControls: %+v", report.StateVars["$email"].BoundControls)
	}
	if !report.StateVars["$x"].WrittenByAction || !report.StateVars["$x"].ReadInContent {
		t.Fatalf("unexpected $x usage: %+v", report.StateVars["$x"])
	}

	stream := lib.NewStream()
	for i := 0; i < len(src); i++ {
		p := stream.Push(src[i : i+1])
		for _, e := range p.Errors {
			if e.Code == "parse-exception" {
				t.Fatalf("stream parse exception at prefix %d", i)
			}
		}
	}
	fin := stream.Finish()
	if len(fin.Errors) != 0 {
		t.Fatalf("stream finish errors: %+v", fin.Errors)
	}

	refs := StatementRefs("root = Col(children: [sec])\nsec = Text(text: \"ok\")")
	if !reflect.DeepEqual(refs["root"], []string{"sec"}) {
		t.Fatalf("StatementRefs with named args = %v, want [sec]", refs["root"])
	}
	merged := Merge("root = Col(children: [a, b])\na = Text(\"A\")\nb = Text(\"B\")", "root = Col(children: [a])")
	if strings.Contains(merged, "b = Text") || !strings.Contains(merged, "a = Text") {
		t.Fatalf("Merge with named args unexpected: %q", merged)
	}
}

func TestNamedArgsUnregisteredLibraryInvariance(t *testing.T) {
	unregistered := loadNamedArgsTestLibrary(t, false)
	enabled := loadNamedArgsTestLibrary(t, true)

	src := `root = Card([Text("hi")], padding: 4)`
	pOff := unregistered.Parse(src)
	pOn := enabled.Parse(src)

	if len(pOn.Errors) != 0 {
		t.Fatalf("enabled library should parse named args without error, got %+v", pOn.Errors)
	}
	hasPaddingUnresolved := false
	for _, u := range pOff.Unresolved {
		if u == "padding" {
			hasPaddingUnresolved = true
		}
	}
	if !hasPaddingUnresolved {
		t.Fatalf("unregistered library must preserve legacy positional parsing where 'padding' is an unresolved identifier ref, got unresolved=%v errors=%+v", pOff.Unresolved, pOff.Errors)
	}
	for _, e := range pOff.Errors {
		if e.Code == "unknown-prop" || e.Code == "duplicate-prop" || e.Code == "positional-after-named" {
			t.Fatalf("unregistered library must not emit named-arg error codes: %+v", pOff.Errors)
		}
	}
}

func TestFirstArgumentStringsNamedArgsAware(t *testing.T) {
	t.Run("source_with_reordered_named_args", func(t *testing.T) {
		src := `sec = Source(children: [Text("Body")], sources: ["overview"])
root = Col([sec])`
		got := FirstArgumentStrings(src, "Source")
		want := []CallStrings{{Statement: "sec", Strings: []string{"overview"}, Literal: true}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("FirstArgumentStrings = %+v, want %+v", got, want)
		}
	})

	t.Run("source_mixed_named_omitted_and_dynamic", func(t *testing.T) {
		src := `$dyn = ["x"]
a = Source(["p1", "p2"], children: [Text("Body")])
b = Source(sources: ["n1"], children: [Text("Body")])
c = Source(children: [Text("Body")], sources: $dyn)
d = Source(children: [Text("Body")])
root = Col([a, b, c, d])`
		got := FirstArgumentStrings(src, "Source")
		want := []CallStrings{
			{Statement: "a", Strings: []string{"p1", "p2"}, Literal: true},
			{Statement: "b", Strings: []string{"n1"}, Literal: true},
			{Statement: "c", Strings: nil, Literal: false},
			{Statement: "d", Strings: nil, Literal: true},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("FirstArgumentStrings = %+v, want %+v", got, want)
		}
	})
}

func TestNamedArgConcatInActionProbeRecognizedAsNonEmpty(t *testing.T) {
	lib := loadNamedArgsTestLibrary(t, true)
	src := `$empty = true
$x = 0
$y = 0
root = Col([
	Button("NamedConcat", Action($empty ? [] : @Concat(list: [@Set($x, 1)], more: [@Set($y, 2)]))),
	Button("ReversedConcat", Action($empty ? [] : @Concat(more: [@Set($y, 2)], list: []))),
	Button("EmptyConcat", Action($empty ? [] : @Concat(list: [], more: []))),
	Button("SubmitNamedConcat", @Submit(Action($empty ? [] : @Concat(list: [@Set($x, 1)], more: [@Set($y, 2)])))),
	Text($x + $y)
])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	sess := NewSession()
	sess.Load(prog)
	tree, errs := sess.Render()
	if len(errs) != 0 || tree == nil {
		t.Fatalf("render failed: tree=%v errs=%+v", tree, errs)
	}
	children := tree.Props.Values["children"].([]any)
	planAt := func(i int) *ActionPlan {
		return children[i].(*Element).Props.Values["action"].(*ActionPlan)
	}

	namedPlan := planAt(0)
	if namedPlan.Empty() || namedPlan.Malformed() || namedPlan.Invalid {
		t.Fatalf("NamedConcat with $empty=true must be non-empty valid action path, got %+v", namedPlan)
	}
	revPlan := planAt(1)
	if revPlan.Empty() || revPlan.Malformed() || revPlan.Invalid {
		t.Fatalf("ReversedConcat with $empty=true must be non-empty valid action path, got %+v", revPlan)
	}
	emptyPlan := planAt(2)
	if !emptyPlan.Empty() {
		t.Fatalf("EmptyConcat with $empty=true must remain Empty=true, got %+v", emptyPlan)
	}
	subPlan := planAt(3)
	if subPlan.Empty() || subPlan.Malformed() || subPlan.Invalid || !subPlan.Submit {
		t.Fatalf("SubmitNamedConcat with $empty=true must be valid Submit plan, got %+v", subPlan)
	}

	sess.Set("$empty", false)
	tree, errs = sess.Render()
	if len(errs) != 0 || tree == nil {
		t.Fatalf("render($empty=false) failed: tree=%v errs=%+v", tree, errs)
	}
	children = tree.Props.Values["children"].([]any)
	activePlan := children[0].(*Element).Props.Values["action"].(*ActionPlan)
	if activePlan.Empty() || activePlan.Malformed() || len(activePlan.Steps) != 2 {
		t.Fatalf("NamedConcat with $empty=false unexpected plan: %+v", activePlan)
	}
	sess.Trigger("NamedConcat", "", activePlan)
	gotX, _ := sess.Get("$x")
	gotY, _ := sess.Get("$y")
	if gotX != float64(1) || gotY != float64(2) {
		t.Fatalf("triggered NamedConcat got $x=%v $y=%v, want 1 and 2", gotX, gotY)
	}
}
