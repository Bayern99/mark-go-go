package openuilang

import (
	"reflect"
	"strings"
	"testing"
)

func loadTemplatesTestLibrary(t *testing.T, enableNamed, enableTemplates bool) *Library {
	t.Helper()
	lib := loadNamedArgsTestLibrary(t, enableNamed)
	lib.RegisterFunction("Toggle", func(args *Object) (any, error) {
		list, _ := args.Values["list"].([]any)
		item := args.Values["item"]
		found := false
		out := make([]any, 0, len(list)+1)
		for _, v := range list {
			if strictEqual(v, item) {
				found = true
				continue
			}
			out = append(out, v)
		}
		if !found {
			out = append(out, item)
		}
		return out, nil
	})
	lib.RegisterFunction("Includes", func(args *Object) (any, error) {
		list, _ := args.Values["list"].([]any)
		item := args.Values["item"]
		for _, v := range list {
			if strictEqual(v, item) {
				return true, nil
			}
		}
		return false, nil
	})
	lib.RegisterFunction("Append", func(args *Object) (any, error) {
		list, _ := args.Values["list"].([]any)
		item := args.Values["item"]
		out := make([]any, 0, len(list)+1)
		out = append(out, list...)
		out = append(out, item)
		return out, nil
	})
	lib.calls["Toggle"] = &callDef{kind: "function", params: []paramDef{{name: "list", required: true}, {name: "item", required: true}}}
	lib.calls["Includes"] = &callDef{kind: "function", params: []paramDef{{name: "list", required: true}, {name: "item", required: true}}}
	lib.calls["Append"] = &callDef{kind: "function", params: []paramDef{{name: "list", required: true}, {name: "item", required: true}}}
	lib.components["Row"] = []paramDef{
		{name: "children", required: true},
		{name: "gap"},
	}
	lib.components["Slider"] = []paramDef{
		{name: "value", required: true},
		{name: "min"},
		{name: "max"},
		{name: "step"},
	}
	lib.bindable["Slider"] = map[string]bool{"value": true}
	if enableTemplates {
		lib.EnableTemplates()
	}
	return lib
}

func hasParseErrorCode(errs []Error, code string) bool {
	for _, e := range errs {
		if e.Code == code {
			return true
		}
	}
	return false
}

func TestTemplatesOptInIsolation(t *testing.T) {
	src := `badge(label) = Card([Text(label)])
root = Col([badge("Hello")])`

	libOff := loadTemplatesTestLibrary(t, true, false)
	pOff := libOff.Parse(src)
	if !reflect.DeepEqual(pOff.Unresolved, []string{"badge"}) {
		t.Fatalf("templates OFF: expected unresolved [badge], got unresolved=%v errors=%+v", pOff.Unresolved, pOff.Errors)
	}
	for _, e := range pOff.Errors {
		if strings.Contains(e.Code, "template") {
			t.Fatalf("templates OFF must not emit template errors: %+v", pOff.Errors)
		}
	}

	libOn := loadTemplatesTestLibrary(t, true, true)
	pOn := libOn.Parse(src)
	if len(pOn.Errors) != 0 || len(pOn.Unresolved) != 0 || len(pOn.Orphans) != 0 {
		t.Fatalf("templates ON: unexpected diagnostics errs=%+v unres=%v orphans=%v", pOn.Errors, pOn.Unresolved, pOn.Orphans)
	}
	tree, runErrs := pOn.Evaluate(nil)
	if len(runErrs) != 0 || tree == nil {
		t.Fatalf("templates ON eval failed: tree=%v errs=%+v", tree, runErrs)
	}
	children := tree.Props.Values["children"].([]any)
	if len(children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(children))
	}
	card := children[0].(*Element)
	if card.Type != "Card" {
		t.Fatalf("expected Card, got %s", card.Type)
	}
	text := card.Props.Values["children"].([]any)[0].(*Element)
	if text.Type != "Text" || text.Props.Values["text"] != "Hello" {
		t.Fatalf("unexpected inner text: %+v", text)
	}
}

func TestTemplatesBasicParamsNamedArgsNestedAndUppercase(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)
	src := `sep() = Divider()
tag(label) = Text(label, size: "sm")
pair(first, second, third) = Box([tag(first), second != null ? tag(second) : null, third != null ? tag(third) : null], direction: "row", gap: 2)
InfoCard(title, body) = Card([Text(title, size: "lg"), body], padding: 4)
wrap(child) = Card([child])
helper = wrap(Text("FromHelper"))
root = Col([
	sep(),
	pair("A", "B"),
	pair(second: "Second", first: "First"),
	InfoCard(body: Text("Details"), title: "Summary"),
	wrap(wrap(Text("NestedSelfArg"))),
	wrap(helper)
])`

	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
		t.Fatalf("unexpected diagnostics errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
	}
	tree, runErrs := prog.Evaluate(nil)
	if len(runErrs) != 0 || tree == nil {
		t.Fatalf("eval failed: tree=%v errs=%+v", tree, runErrs)
	}
	children := tree.Props.Values["children"].([]any)
	if len(children) != 6 {
		t.Fatalf("expected 6 children, got %d", len(children))
	}
	if children[0].(*Element).Type != "Divider" {
		t.Fatalf("child 0 = %s, want Divider", children[0].(*Element).Type)
	}

	pairPos := children[1].(*Element)
	pairPosKids := pairPos.Props.Values["children"].([]any)
	if pairPosKids[0].(*Element).Props.Values["text"] != "A" || pairPosKids[1].(*Element).Props.Values["text"] != "B" || pairPosKids[2] != nil {
		t.Fatalf("unexpected positional pair kids: %#v", pairPosKids)
	}

	pairNamed := children[2].(*Element)
	pairNamedKids := pairNamed.Props.Values["children"].([]any)
	if pairNamedKids[0].(*Element).Props.Values["text"] != "First" || pairNamedKids[1].(*Element).Props.Values["text"] != "Second" {
		t.Fatalf("unexpected named pair kids: %#v", pairNamedKids)
	}

	info := children[3].(*Element)
	infoKids := info.Props.Values["children"].([]any)
	if info.Type != "Card" || info.Props.Values["padding"] != 4.0 ||
		infoKids[0].(*Element).Props.Values["text"] != "Summary" ||
		infoKids[1].(*Element).Props.Values["text"] != "Details" {
		t.Fatalf("unexpected InfoCard: %+v", info)
	}

	nested := children[4].(*Element)
	inner := nested.Props.Values["children"].([]any)[0].(*Element)
	leaf := inner.Props.Values["children"].([]any)[0].(*Element)
	if nested.Type != "Card" || inner.Type != "Card" || leaf.Props.Values["text"] != "NestedSelfArg" {
		t.Fatalf("unexpected nested wrap: %+v", nested)
	}

	wrappedHelper := children[5].(*Element)
	innerHelper := wrappedHelper.Props.Values["children"].([]any)[0].(*Element)
	leafHelper := innerHelper.Props.Values["children"].([]any)[0].(*Element)
	if leafHelper.Props.Values["text"] != "FromHelper" {
		t.Fatalf("unexpected wrap(helper): %+v", leafHelper)
	}

	libPosOnly := loadTemplatesTestLibrary(t, false, true)
	posOnlySrc := `$show = true
page(t) = $show ? Col([Text(t)]) : Col([])
root = page("DynamicRoot")`
	posProg := libPosOnly.Parse(posOnlySrc)
	if len(posProg.Errors) != 0 || len(posProg.Unresolved) != 0 {
		t.Fatalf("templates-only dynamic root failed: errs=%+v unres=%v", posProg.Errors, posProg.Unresolved)
	}
	posTree, posErrs := posProg.Evaluate(nil)
	if len(posErrs) != 0 || posTree == nil {
		t.Fatalf("templates-only eval failed: tree=%v errs=%+v", posTree, posErrs)
	}
	if got := posTree.Props.Values["children"].([]any)[0].(*Element).Props.Values["text"]; got != "DynamicRoot" {
		t.Fatalf("dynamic root text = %v, want DynamicRoot", got)
	}
}

func TestTemplatesWithStateActionsSubmitAndLoops(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)
	src := `$picked = ""
$email = "ada@example.com"
$submitted = false
items = [
	{id: "i1", name: "Alpha", active: true},
	{id: "i2", name: "Beta", active: false},
	{id: "i3", name: "Gamma", active: true}
]
isActive(row) = row.active
pickRow(row) = Box([
	Text(row.name),
	Button("Pick " + row.name, @Set($picked, row.id))
], direction: "row", gap: 2)
submitForm(lbl, binding) = Form([
	Input(value: binding, label: lbl, rules: {required: true}),
	Button("Send", @Submit(@Set($submitted, true)))
])
active = @Where(items, "r", isActive(r))
root = Col([
	Col(@Each(active, "r", pickRow(r))),
	Text($picked),
	submitForm("Email", $email),
	Text($submitted ? "Done" : "Pending")
])`

	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
		t.Fatalf("unexpected diagnostics errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
	}
	if !prog.hasSubmit {
		t.Fatalf("expected prog.hasSubmit to be true")
	}

	sess := NewSession()
	sess.Load(prog)
	tree, runErrs := sess.Render()
	if len(runErrs) != 0 || tree == nil {
		t.Fatalf("render failed: tree=%v errs=%+v", tree, runErrs)
	}
	top := tree.Props.Values["children"].([]any)
	rows := top[0].(*Element).Props.Values["children"].([]any)
	if len(rows) != 2 {
		t.Fatalf("expected 2 active rows, got %d", len(rows))
	}
	secondBtn := rows[1].(*Element).Props.Values["children"].([]any)[1].(*Element)
	if secondBtn.Props.Values["label"] != "Pick Gamma" {
		t.Fatalf("secondBtn label = %v, want Pick Gamma", secondBtn.Props.Values["label"])
	}
	sess.Trigger("Pick Gamma", "", secondBtn.Props.Values["action"])
	if got, _ := sess.Get("$picked"); got != "i3" {
		t.Fatalf("$picked = %v, want i3", got)
	}

	form := top[2].(*Element)
	formKids := form.Props.Values["children"].([]any)
	inp := formKids[0].(*Element)
	binding, ok := inp.Props.Values["value"].(*Binding)
	if !ok || binding.Target != "$email" {
		t.Fatalf("expected $email binding, got %#v", inp.Props.Values["value"])
	}
	submitBtn := formKids[1].(*Element)
	submitPlan := submitBtn.Props.Values["action"].(*ActionPlan)
	if !submitPlan.Submit || submitPlan.Invalid || submitPlan.Malformed() {
		t.Fatalf("unexpected submit plan: %+v", submitPlan)
	}
	sess.Trigger("Send", "form", submitPlan)
	if got, _ := sess.Get("$submitted"); got != true {
		t.Fatalf("$submitted = %v, want true", got)
	}
}

func TestTemplatesLexicalShadowingAndImmutability(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)
	src := `items = [{name: "One"}, {name: "Two"}]
top = "TopVal"
section(r) = Col([
	Text(r),
	Col(@Each(items, "r", Text(r.name)))
])
renderList(r) = Col(@Each(array: r, varName: "r", template: Text(r.name)))
filterList(r) = @Count(@Where(list: r, varName: "r", predicate: r.name == "One"))
shadowTop(top) = Text(top)
nestedOuter(x, y) = nestedInner(b: x, a: y)
nestedInner(a, b) = Text(a + "-" + b)
root = Col([
	section("Header"),
	section("SecondHeader"),
	renderList(items),
	Text(filterList(items)),
	shadowTop("Override"),
	Text(top),
	nestedOuter("X", "Y")
])`

	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
		t.Fatalf("unexpected diagnostics errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
	}
	tree, runErrs := prog.Evaluate(nil)
	if len(runErrs) != 0 || tree == nil {
		t.Fatalf("eval failed: tree=%v errs=%+v", tree, runErrs)
	}
	kids := tree.Props.Values["children"].([]any)

	sec1 := kids[0].(*Element).Props.Values["children"].([]any)
	if sec1[0].(*Element).Props.Values["text"] != "Header" {
		t.Fatalf("sec1 header = %v, want Header", sec1[0].(*Element).Props.Values["text"])
	}
	sec1Items := sec1[1].(*Element).Props.Values["children"].([]any)
	if sec1Items[0].(*Element).Props.Values["text"] != "One" || sec1Items[1].(*Element).Props.Values["text"] != "Two" {
		t.Fatalf("sec1 loop items shadowed wrongly: %#v", sec1Items)
	}

	sec2 := kids[1].(*Element).Props.Values["children"].([]any)
	if sec2[0].(*Element).Props.Values["text"] != "SecondHeader" {
		t.Fatalf("sec2 header mutated by earlier call: got %v", sec2[0].(*Element).Props.Values["text"])
	}

	rendered := kids[2].(*Element).Props.Values["children"].([]any)
	if len(rendered) != 2 || rendered[0].(*Element).Props.Values["text"] != "One" || rendered[1].(*Element).Props.Values["text"] != "Two" {
		t.Fatalf("renderList(items) = %#v", rendered)
	}

	if kids[3].(*Element).Props.Values["text"] != 1.0 {
		t.Fatalf("filterList = %v, want 1", kids[3].(*Element).Props.Values["text"])
	}
	if kids[4].(*Element).Props.Values["text"] != "Override" {
		t.Fatalf("shadowTop = %v, want Override", kids[4].(*Element).Props.Values["text"])
	}
	if kids[5].(*Element).Props.Values["text"] != "TopVal" {
		t.Fatalf("top = %v, want TopVal", kids[5].(*Element).Props.Values["text"])
	}
	if kids[6].(*Element).Props.Values["text"] != "Y-X" {
		t.Fatalf("nestedOuter = %v, want Y-X", kids[6].(*Element).Props.Values["text"])
	}
}

func TestTemplatesErrorCasesRecursionAndCaps(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)

	cases := []struct {
		name     string
		src      string
		wantCode string
	}{
		{
			name:     "unknown_template_call",
			src:      `root = Col([missing("hi")])`,
			wantCode: "unknown-template",
		},
		{
			name:     "unknown_template_in_each",
			src:      `items = ["a"]` + "\n" + `root = Col(@Each(items, "x", missing(x)))`,
			wantCode: "unknown-template",
		},
		{
			name:     "unknown_named_param",
			src:      `card(title) = Card([Text(title)])` + "\n" + `root = Col([card(titel: "hi")])`,
			wantCode: "unknown-prop",
		},
		{
			name:     "duplicate_param_at_call",
			src:      `card(title) = Card([Text(title)])` + "\n" + `root = Col([card("a", title: "b")])`,
			wantCode: "duplicate-prop",
		},
		{
			name:     "positional_after_named_at_call",
			src:      `card(a, b) = Card([Text(a), Text(b)])` + "\n" + `root = Col([card(a: "x", "y")])`,
			wantCode: "positional-after-named",
		},
		{
			name:     "excess_positional_args",
			src:      `card(a) = Card([Text(a)])` + "\n" + `root = Col([card("x", "y")])`,
			wantCode: "excess-args",
		},
		{
			name:     "duplicate_formal_param",
			src:      `bad(a, a) = Text(a)` + "\n" + `root = Col([Text("ok")])`,
			wantCode: "invalid-template",
		},
		{
			name:     "shadow_catalog_component",
			src:      `Card(x) = Text(x)` + "\n" + `root = Col([Card([Text("ok")])])`,
			wantCode: "invalid-template",
		},
		{
			name:     "shadow_builtin",
			src:      `Each(x) = Text(x)` + "\n" + `root = Col([Text("ok")])`,
			wantCode: "invalid-template",
		},
		{
			name:     "shadow_reserved_query",
			src:      `Query(x) = Text(x)` + "\n" + `root = Col([Text("ok")])`,
			wantCode: "invalid-template",
		},
		{
			name:     "shadow_reserved_mutation",
			src:      `Mutation(x) = Text(x)` + "\n" + `root = Col([Text("ok")])`,
			wantCode: "invalid-template",
		},
		{
			name:     "bare_template_ref_without_parens",
			src:      `card(x) = Card([Text(x)])` + "\n" + `root = Col([card])`,
			wantCode: "invalid-template-ref",
		},
		{
			name:     "direct_recursion",
			src:      `loop(x) = loop(x)` + "\n" + `root = Col([loop("a")])`,
			wantCode: "template-recursion",
		},
		{
			name:     "mutual_recursion",
			src:      `a(x) = b(x)` + "\n" + `b(x) = a(x)` + "\n" + `root = Col([a("hi")])`,
			wantCode: "template-recursion",
		},
		{
			name:     "indirect_recursion_through_value_statement",
			src:      `a(x) = h` + "\n" + `h = a("loop")` + "\n" + `root = Col([a("start")])`,
			wantCode: "template-recursion",
		},
		{
			name:     "indirect_recursion_through_arg_wrapper",
			src:      `apply(x) = x` + "\n" + `bad(x) = apply(bad(x))` + "\n" + `root = Col([bad("hi")])`,
			wantCode: "template-recursion",
		},
		{
			name: "depth_cap_exceeded",
			src: `t0(x) = t1(x)
t1(x) = t2(x)
t2(x) = t3(x)
t3(x) = t4(x)
t4(x) = t5(x)
t5(x) = t6(x)
t6(x) = t7(x)
t7(x) = t8(x)
t8(x) = Text(x)
root = Col([t0("deep")])`,
			wantCode: "template-depth",
		},
		{
			name: "expansion_budget_cap_exceeded",
			src: `t0(x) = Box([t1(x), t1(x), t1(x), t1(x)])
t1(x) = Box([t2(x), t2(x), t2(x), t2(x)])
t2(x) = Box([t3(x), t3(x), t3(x), t3(x)])
t3(x) = Box([t4(x), t4(x), t4(x), t4(x)])
t4(x) = Box([t5(x), t5(x), t5(x), t5(x)])
t5(x) = Text(x)
root = Col([t0("wide")])`,
			wantCode: "template-budget",
		},
		{
			name: "macro_node_bomb_bounded",
			src: `b1(x) = [x, x, x, x, x, x, x, x, x, x]
b2(x) = b1(b1(x))
b3(x) = b2(b2(x))
b4(x) = b3(b3(x))
root = Col([Text(@Count(b4("x")))])`,
			wantCode: "template-budget",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			if !hasParseErrorCode(prog.Errors, tc.wantCode) {
				t.Fatalf("expected error code %q, got %+v", tc.wantCode, prog.Errors)
			}
			_ = prog.AnalyzeWiring()
			_, _ = prog.Evaluate(nil)
		})
	}
}

func TestTemplatesSyntaxCheckAndSourceHelpers(t *testing.T) {
	t.Run("defined_templates_suppress_lowercase_call_while_undefined_still_flags", func(t *testing.T) {
		validSrc := `root = Col([
	header(),
	card(subtitle: "Sub", title: "Main"),
	InfoCard("Up")
])
header() = Text("Top")
card(title, subtitle) = Card([
	Text(title),
	Text(subtitle)
])
InfoCard(x) = Card([Text(x)])`
		if issues := CheckSyntax(validSrc); len(issues) != 0 {
			t.Fatalf("expected 0 syntax issues for valid templates, got %+v", issues)
		}

		mixedSrc := `badge(x) = Text(x)
root = Col([badge("ok"), portrait("bad")])`
		issues := CheckSyntax(mixedSrc)
		if len(issues) != 1 || issues[0].Kind != SyntaxLowercaseCall || issues[0].Token != "portrait" {
			t.Fatalf("expected only SyntaxLowercaseCall for portrait, got %+v", issues)
		}

		valNotTplSrc := `portrait = Text("val")
root = Col([portrait("bad")])`
		issuesVal := CheckSyntax(valNotTplSrc)
		if !hasIssueKind(issuesVal, SyntaxLowercaseCall) {
			t.Fatalf("value statement must not suppress SyntaxLowercaseCall, got %+v", issuesVal)
		}

		badParamSrc := `dup(a, a) = Text(a)
root = Col([dup("x", "y")])`
		issuesBad := CheckSyntax(badParamSrc)
		if !hasIssueKind(issuesBad, SyntaxUnexpectedToken) || !hasIssueKind(issuesBad, SyntaxLowercaseCall) {
			t.Fatalf("invalid template params should flag SyntaxUnexpectedToken and not register template: %+v", issuesBad)
		}

		missCommaParam := `bad(a b) = Text(a)
root = Col([Text("ok")])`
		if issues := CheckSyntax(missCommaParam); !hasIssueKind(issues, SyntaxMissingComma) {
			t.Fatalf("expected SyntaxMissingComma in template params, got %+v", issues)
		}

		swallowedTpl := "a = Col([Text(\"hi\")\ncard(x) = Card([Text(x)])\nroot = Col([a, card(\"ok\")])"
		swallowedIssues := CheckSyntax(swallowedTpl)
		if !hasIssueKind(swallowedIssues, SyntaxSwallowedStatement) {
			t.Fatalf("expected SyntaxSwallowedStatement before template def, got %+v", swallowedIssues)
		}
		if hasIssueKind(swallowedIssues, SyntaxLowercaseCall) {
			t.Fatalf("recovered template def should still suppress SyntaxLowercaseCall, got %+v", swallowedIssues)
		}
	})

	t.Run("split_names_raw_overlay_merge_and_stream", func(t *testing.T) {
		src := `badge(label) = Text(label)
unused(x) = Card([Text(x)])
InfoCard(t) = Card([
	badge(t)
])
root = Col([InfoCard("Hi")])`

		top := SplitTopLevelLines(src)
		wantIDs := []string{"badge", "unused", "InfoCard", "root"}
		var gotIDs []string
		for _, st := range top {
			gotIDs = append(gotIDs, st.ID)
		}
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Fatalf("SplitTopLevelLines IDs = %v, want %v", gotIDs, wantIDs)
		}

		if names := Names(src); !reflect.DeepEqual(names, wantIDs) {
			t.Fatalf("Names = %v, want %v", names, wantIDs)
		}
		raws := RawStatements(src)
		if raws["badge"] != "badge(label) = Text(label)" {
			t.Fatalf("RawStatements[badge] = %q", raws["badge"])
		}
		refs := StatementRefs(src)
		if !reflect.DeepEqual(refs["root"], []string{"InfoCard"}) {
			t.Fatalf("StatementRefs[root] = %v, want [InfoCard]", refs["root"])
		}
		if !reflect.DeepEqual(refs["InfoCard"], []string{"badge"}) {
			t.Fatalf("StatementRefs[InfoCard] = %v, want [badge]", refs["InfoCard"])
		}
		if len(refs["badge"]) != 0 {
			t.Fatalf("StatementRefs[badge] should exclude formal param label, got %v", refs["badge"])
		}

		overlaid := Overlay(src, `badge(label) = Text("Updated: " + label)`)
		if !strings.Contains(overlaid, `badge(label) = Text("Updated: " + label)`) || !strings.Contains(overlaid, "unused(x)") {
			t.Fatalf("Overlay unexpected: %q", overlaid)
		}

		merged := Merge(src, `badge(label) = Text("Merged: " + label)`)
		if strings.Contains(merged, "unused(x)") {
			t.Fatalf("Merge should prune unused template: %q", merged)
		}
		if !strings.Contains(merged, `badge(label) = Text("Merged: " + label)`) || !strings.Contains(merged, "InfoCard(t)") {
			t.Fatalf("Merge must preserve transitively called templates: %q", merged)
		}

		deleted := Merge(src, "badge = null\nInfoCard(t) = Card([Text(t)])")
		if strings.Contains(deleted, "badge(") || !strings.Contains(deleted, "InfoCard(t) = Card([Text(t)])") {
			t.Fatalf("Merge delete template unexpected: %q", deleted)
		}

		fenced := "Here is the UI:\n```openui\ncard(t) = Card([Text(t)])\nroot = Col([card(\"Fenced\")])\n```"
		lib := loadTemplatesTestLibrary(t, true, true)
		fencedProg := lib.Parse(fenced)
		if len(fencedProg.Errors) != 0 || fencedProg.Root == nil {
			t.Fatalf("fenced template parse failed: errs=%+v root=%v", fencedProg.Errors, fencedProg.Root)
		}

		streamSrc := "badge(t) = Card([Text(t)])\nroot = Col([badge(\"Streamed\")])\n"
		stream := lib.NewStream()
		for i := 0; i < len(streamSrc); i++ {
			p := stream.Push(streamSrc[i : i+1])
			for _, e := range p.Errors {
				if e.Code == "parse-exception" {
					t.Fatalf("stream parse exception at %d", i)
				}
			}
		}
		fin := stream.Finish()
		if len(fin.Errors) != 0 || fin.Root == nil {
			t.Fatalf("stream finish failed: errs=%+v", fin.Errors)
		}
	})
}

func TestTemplatesAnalyzeWiring(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)
	src := `$email = ""
$saved = false
$ids = []
$notice = ""
$rows = []
$countMsg = ""
$ok = false
$flag = 0

unusedTpl(x) = Card([Text(x)])
formField(lbl, field) = Input(value: field, label: lbl)
unruledForm(lbl, field) = Form([
	formField(lbl, field),
	Button("Submit", @Submit(@Set($saved, true)))
])
toggleBtn(key) = Button("Toggle", Action([
	@Set($ids, @Toggle($ids, key)),
	@Set($notice, @Includes($ids, key) ? "Removed" : "Added")
]))
appendBtn(lbl) = Button(lbl, Action([
	@Set($rows, @Append($rows, {id: @Count($rows) + 1})),
	@Set($countMsg, "Total " + (@Count($rows) + 1))
]))
condBtn(lbl, ready) = Button(lbl, ready ? @Set($flag, 1) : null)

root = Col([
	unruledForm("Email", $email),
	toggleBtn("k1"),
	appendBtn("Add"),
	condBtn("Run", $ok),
	Text($saved),
	Text($notice),
	Text($countMsg),
	Text($flag)
])`

	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%v", prog.Errors, prog.Unresolved)
	}
	if !reflect.DeepEqual(prog.Orphans, []string{"unusedTpl"}) {
		t.Fatalf("Orphans = %v, want [unusedTpl]", prog.Orphans)
	}

	report := prog.AnalyzeWiring()
	if len(report.OrphanComponents) != 0 {
		t.Fatalf("unused template should not appear as OrphanComponents: %+v", report.OrphanComponents)
	}

	emailUsage := report.StateVars["$email"]
	if len(emailUsage.BoundControls) != 1 || emailUsage.BoundControls[0].Label != "Email" || !emailUsage.BoundInSubmittedForm {
		t.Fatalf("unexpected $email wiring: %+v", emailUsage)
	}
	if !report.StateVars["$saved"].WrittenByAction || !report.StateVars["$saved"].ReadInContent {
		t.Fatalf("unexpected $saved wiring: %+v", report.StateVars["$saved"])
	}
	if !report.StateVars["$notice"].WrittenByAction || !report.StateVars["$notice"].ReadInContent {
		t.Fatalf("unexpected $notice wiring: %+v", report.StateVars["$notice"])
	}
	if len(report.UnruledSubmitForms) != 1 || report.UnruledSubmitForms[0].InputCount != 1 {
		t.Fatalf("expected 1 UnruledSubmitForm, got %+v", report.UnruledSubmitForms)
	}
	if len(report.ConditionalNullActionButtons) != 1 || report.ConditionalNullActionButtons[0].Label != "Run" {
		t.Fatalf("expected ConditionalNullActionButton Run, got %+v", report.ConditionalNullActionButtons)
	}

	hasToggleHazard, hasCountHazard := false, false
	for _, h := range report.ActionHazards {
		if h.Kind == ActionHazardToggleNoticeInversion && h.StateVar == "$ids" {
			hasToggleHazard = true
		}
		if h.Kind == ActionHazardPostMutateCountPlusOne && h.StateVar == "$rows" {
			hasCountHazard = true
		}
	}
	if !hasToggleHazard || !hasCountHazard {
		t.Fatalf("expected both action hazards through templates, got %+v", report.ActionHazards)
	}
}

func TestLoopScopedStatementRefs(t *testing.T) {
	t.Run("each_and_where_helper_statements_and_wiring", func(t *testing.T) {
		lib := loadTemplatesTestLibrary(t, true, false)
		src := `$minScore = 10
$picked = ""
items = [
	{id: "a1", name: "Ada", score: 15},
	{id: "b2", name: "Bob", score: 5},
	{id: "c3", name: "Cid", score: 20}
]
isQualified = r.score >= $minScore
rowTitle = Text(r.name)
itemCard = Card([
	rowTitle,
	Button("Pick", @Set($picked, r.id))
])
filtered = @Where(items, "r", isQualified)
rows = @Each(filtered, "r", itemCard)
root = Col([Col(rows), Text($picked)])`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
			t.Fatalf("unexpected diagnostics: errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
		}

		sess := NewSession()
		sess.Load(prog)
		tree, runErrs := sess.Render()
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("render failed: tree=%v errs=%+v", tree, runErrs)
		}
		top := tree.Props.Values["children"].([]any)
		cards := top[0].(*Element).Props.Values["children"].([]any)
		if len(cards) != 2 {
			t.Fatalf("expected 2 filtered cards, got %d", len(cards))
		}
		card0Kids := cards[0].(*Element).Props.Values["children"].([]any)
		card1Kids := cards[1].(*Element).Props.Values["children"].([]any)
		if card0Kids[0].(*Element).Props.Values["text"] != "Ada" || card1Kids[0].(*Element).Props.Values["text"] != "Cid" {
			t.Fatalf("unexpected card names: %v, %v", card0Kids[0].(*Element).Props.Values["text"], card1Kids[0].(*Element).Props.Values["text"])
		}
		sess.Trigger("Pick", "", card1Kids[1].(*Element).Props.Values["action"])
		if got, _ := sess.Get("$picked"); got != "c3" {
			t.Fatalf("$picked = %v, want c3", got)
		}

		report := prog.AnalyzeWiring()
		if len(report.UnresolvedRefs) != 0 {
			t.Fatalf("unexpected wiring unresolved refs: %+v", report.UnresolvedRefs)
		}
		if !report.StateVars["$minScore"].ReadInContent {
			t.Fatalf("expected $minScore ReadInContent inside @Where helper statement")
		}
		if !report.StateVars["$picked"].WrittenByAction || !report.StateVars["$picked"].ReadInContent {
			t.Fatalf("unexpected $picked wiring: %+v", report.StateVars["$picked"])
		}
	})

	t.Run("nested_loops_different_scopes_and_shadowing", func(t *testing.T) {
		lib := loadTemplatesTestLibrary(t, true, false)
		src := `$unusedTop = "never"
r = {name: $unusedTop}
groups = [
	{title: "G1", members: [{name: "A"}, {name: "B"}]},
	{title: "G2", members: [{name: "C"}]}
]
leafText = Text(g.title + ":" + r.name)
groupCard = Card(@Each(g.members, "r", leafText))
root = Col(@Each(groups, "g", groupCard))`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
			t.Fatalf("unexpected diagnostics: errs=%+v unres=%v", prog.Errors, prog.Unresolved)
		}
		tree, runErrs := prog.Evaluate(nil)
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("eval failed: tree=%v errs=%+v", tree, runErrs)
		}
		cards := tree.Props.Values["children"].([]any)
		g1 := cards[0].(*Element).Props.Values["children"].([]any)
		g2 := cards[1].(*Element).Props.Values["children"].([]any)
		if g1[0].(*Element).Props.Values["text"] != "G1:A" || g1[1].(*Element).Props.Values["text"] != "G1:B" || g2[0].(*Element).Props.Values["text"] != "G2:C" {
			t.Fatalf("unexpected nested loop texts: g1=%+v g2=%+v", g1, g2)
		}

		report := prog.AnalyzeWiring()
		if report.StateVars["$unusedTop"].ReadInContent {
			t.Fatalf("loop variable r should shadow top-level statement r in AnalyzeWiring so $unusedTop is not marked read")
		}
	})

	t.Run("top_level_out_of_scope_still_unresolved_and_cycles_safe", func(t *testing.T) {
		lib := loadTemplatesTestLibrary(t, true, false)
		outOfScope := `items = [{name: "Ada"}]
itemCard = Card([Text(r.name)])
rows = @Each(items, "r", itemCard)
root = Col([Col(rows), itemCard])`
		pOut := lib.Parse(outOfScope)
		foundR := false
		for _, u := range pOut.Unresolved {
			if u == "r" {
				foundR = true
			}
		}
		if !foundR {
			t.Fatalf("expected top-level out-of-scope use of itemCard to report r unresolved, got %v", pOut.Unresolved)
		}

		cyclic := `items = [{name: "Ada"}]
a = Card([b, Text(r.name)])
b = Card([a])
root = Col(@Each(items, "r", a))`
		pCyc := lib.Parse(cyclic)
		if len(pCyc.Unresolved) == 0 {
			t.Fatalf("expected cycle inside loop-scoped helper to report unresolved ref")
		}
		_ = pCyc.AnalyzeWiring()
		_, _ = pCyc.Evaluate(nil)

		var dag strings.Builder
		dag.WriteString("items = [{name: \"Ada\"}]\n")
		for i := 0; i < 35; i++ {
			dag.WriteString("s" + numberString(float64(i)) + " = [s" + numberString(float64(i+1)) + ", s" + numberString(float64(i+1)) + "]\n")
		}
		dag.WriteString("s35 = r.name\n")
		dag.WriteString("root = Col(@Each(items, \"r\", Text(@Count(s0))))\n")
		pDag := lib.Parse(dag.String())
		if len(pDag.Errors) != 0 || len(pDag.Unresolved) != 0 {
			t.Fatalf("diamond DAG inside loop failed: errs=%+v unres=%v", pDag.Errors, pDag.Unresolved)
		}
		_ = pDag.AnalyzeWiring()
	})

	t.Run("loop_scoped_helpers_combined_with_templates", func(t *testing.T) {
		lib := loadTemplatesTestLibrary(t, true, true)
		src := `$ids = []
$notice = ""
items = [{id: "k1", name: "Ada"}]
tag(t) = Text(t)
rowLabel = tag(r.name)
toggleSteps = [
	@Set($ids, @Toggle($ids, r.id)),
	@Set($notice, @Includes($ids, r.id) ? "Removed" : "Added")
]
rowCard() = Card([
	rowLabel,
	Button("Toggle", Action(toggleSteps))
])
root = Col([Col(@Each(items, "r", rowCard())), Text($notice)])`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
			t.Fatalf("unexpected diagnostics: errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
		}
		tree, runErrs := prog.Evaluate(nil)
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("eval failed: tree=%v errs=%+v", tree, runErrs)
		}
		cards := tree.Props.Values["children"].([]any)[0].(*Element).Props.Values["children"].([]any)
		if got := cards[0].(*Element).Props.Values["children"].([]any)[0].(*Element).Props.Values["text"]; got != "Ada" {
			t.Fatalf("rowCard text = %v, want Ada", got)
		}
		report := prog.AnalyzeWiring()
		foundHazard := false
		for _, h := range report.ActionHazards {
			if h.Kind == ActionHazardToggleNoticeInversion && h.StateVar == "$ids" {
				foundHazard = true
			}
		}
		if !foundHazard {
			t.Fatalf("expected ToggleNoticeInversion hazard inside loop-scoped helper + template, got %+v", report.ActionHazards)
		}
	})
}

func TestTemplatesHygienicArgumentEvaluation(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)

	t.Run("where_threshold_not_captured_by_inner_loop_var", func(t *testing.T) {
		src := `$min = 5
$items = [{v: 3}, {v: 8}]
x = $min
above(threshold) = @Where($items, x, x.v > threshold)
root = Col([Slider($min, 0, 10, 1), Text(@Count(above(x)))])`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
			t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
		}

		sess := NewSession()
		sess.Load(prog)
		tree, runErrs := sess.Render()
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("render failed: tree=%v errs=%+v", tree, runErrs)
		}
		kids := tree.Props.Values["children"].([]any)
		if got := kids[1].(*Element).Props.Values["text"]; got != 1.0 {
			t.Fatalf("count = %v, want 1", got)
		}

		sess.Set("$min", 2.0)
		tree2, runErrs2 := sess.Render()
		if len(runErrs2) != 0 || tree2 == nil {
			t.Fatalf("render after $min=2 failed: tree=%v errs=%+v", tree2, runErrs2)
		}
		if got := tree2.Props.Values["children"].([]any)[1].(*Element).Props.Values["text"]; got != 2.0 {
			t.Fatalf("count after $min=2 = %v, want 2", got)
		}

		report := prog.AnalyzeWiring()
		if !report.StateVars["$min"].ReadInContent {
			t.Fatalf("expected $min ReadInContent=true, got %+v", report.StateVars["$min"])
		}
		if len(report.StateVars["$min"].BoundControls) != 1 || report.StateVars["$min"].BoundControls[0].Component != "Slider" {
			t.Fatalf("expected $min bound to Slider, got %+v", report.StateVars["$min"].BoundControls)
		}
		if !report.StateVars["$items"].ReadInContent {
			t.Fatalf("expected $items ReadInContent=true, got %+v", report.StateVars["$items"])
		}
	})

	t.Run("where_threshold_flows_through_set_and_helper_stmt", func(t *testing.T) {
		src := `$min = 5
$res = 0
$items = [{v: 3}, {v: 8}]
x = $min
above(threshold) = @Where($items, x, x.v > threshold)
cnt = @Count(above(x))
root = Col([Slider($min, 0, 10, 1), Button("Calc", @Set($res, cnt)), Text($res)])`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 || len(prog.Orphans) != 0 {
			t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%v orphans=%v", prog.Errors, prog.Unresolved, prog.Orphans)
		}
		sess := NewSession()
		sess.Load(prog)
		tree, runErrs := sess.Render()
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("render failed: tree=%v errs=%+v", tree, runErrs)
		}
		btn := tree.Props.Values["children"].([]any)[1].(*Element)
		sess.Trigger("Calc", "", btn.Props.Values["action"])
		if got, _ := sess.Get("$res"); got != 1.0 {
			t.Fatalf("$res = %v, want 1", got)
		}
		report := prog.AnalyzeWiring()
		if !report.StateVars["$min"].ReadInContent {
			t.Fatalf("expected $min ReadInContent=true via flow dep, got %+v", report.StateVars["$min"])
		}
	})

	t.Run("each_slot_not_captured_by_inner_loop_var", func(t *testing.T) {
		srcLit := `$items = [{name: "A"}, {name: "B"}]
r = "GLOBAL"
listWithSlot(slot) = @Each($items, r, Row([Text(r.name), slot]))
root = Col(listWithSlot(Text(r)))`

		progLit := lib.Parse(srcLit)
		if len(progLit.Errors) != 0 || len(progLit.Unresolved) != 0 || len(progLit.Orphans) != 0 {
			t.Fatalf("literal slot diagnostics: errs=%+v unres=%v orphans=%v", progLit.Errors, progLit.Unresolved, progLit.Orphans)
		}
		treeLit, runErrs := progLit.Evaluate(nil)
		if len(runErrs) != 0 || treeLit == nil {
			t.Fatalf("literal slot eval failed: tree=%v errs=%+v", treeLit, runErrs)
		}
		rowsLit := treeLit.Props.Values["children"].([]any)
		if len(rowsLit) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(rowsLit))
		}
		for i, wantName := range []string{"A", "B"} {
			rowKids := rowsLit[i].(*Element).Props.Values["children"].([]any)
			if rowKids[0].(*Element).Props.Values["text"] != wantName || rowKids[1].(*Element).Props.Values["text"] != "GLOBAL" {
				t.Fatalf("row %d = [%v, %v], want [%s, GLOBAL]", i, rowKids[0].(*Element).Props.Values["text"], rowKids[1].(*Element).Props.Values["text"], wantName)
			}
		}

		srcState := `$items = [{name: "A"}, {name: "B"}]
$globalTag = "GLOBAL"
r = $globalTag
listWithSlot(slot) = Col(@Each($items, r, Row([Text(r.name), slot])))
root = listWithSlot(Text(r))`

		progState := lib.Parse(srcState)
		if len(progState.Errors) != 0 || len(progState.Unresolved) != 0 || len(progState.Orphans) != 0 {
			t.Fatalf("state slot diagnostics: errs=%+v unres=%v orphans=%v", progState.Errors, progState.Unresolved, progState.Orphans)
		}
		treeState, runErrsState := progState.Evaluate(nil)
		if len(runErrsState) != 0 || treeState == nil {
			t.Fatalf("state slot eval failed: tree=%v errs=%+v", treeState, runErrsState)
		}
		rowsState := treeState.Props.Values["children"].([]any)
		if len(rowsState) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(rowsState))
		}
		for i, wantName := range []string{"A", "B"} {
			rowKids := rowsState[i].(*Element).Props.Values["children"].([]any)
			if rowKids[0].(*Element).Props.Values["text"] != wantName || rowKids[1].(*Element).Props.Values["text"] != "GLOBAL" {
				t.Fatalf("state row %d = [%v, %v], want [%s, GLOBAL]", i, rowKids[0].(*Element).Props.Values["text"], rowKids[1].(*Element).Props.Values["text"], wantName)
			}
		}
		report := progState.AnalyzeWiring()
		if !report.StateVars["$globalTag"].ReadInContent {
			t.Fatalf("expected $globalTag ReadInContent=true, got %+v", report.StateVars["$globalTag"])
		}
		if !report.StateVars["$items"].ReadInContent {
			t.Fatalf("expected $items ReadInContent=true, got %+v", report.StateVars["$items"])
		}
	})

	t.Run("nested_templates_and_outer_loop_preserve_caller_scope", func(t *testing.T) {
		src := `$min = 5
$unused = "WRONG"
$items = [{v: 3}, {v: 8}, {v: 12}]
$groups = [{offset: 4, label: "G1"}]
x = $min
g = $unused
inner(p) = @Where($items, x, x.v > p)
outer(q) = @Each($groups, g, Text(g.label + ":" + @Count(inner(g.offset + q))))
root = Col([Slider($min, 0, 10, 1), Col(outer(x))])`

		prog := lib.Parse(src)
		if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
			t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%v", prog.Errors, prog.Unresolved)
		}
		tree, runErrs := prog.Evaluate(nil)
		if len(runErrs) != 0 || tree == nil {
			t.Fatalf("eval failed: tree=%v errs=%+v", tree, runErrs)
		}
		nestedCol := tree.Props.Values["children"].([]any)[1].(*Element)
		got := nestedCol.Props.Values["children"].([]any)[0].(*Element).Props.Values["text"]
		if got != "G1:1" {
			t.Fatalf("nested template text = %v, want G1:1", got)
		}
		report := prog.AnalyzeWiring()
		if !report.StateVars["$min"].ReadInContent {
			t.Fatalf("expected $min ReadInContent=true, got %+v", report.StateVars["$min"])
		}
		if report.StateVars["$unused"].ReadInContent {
			t.Fatalf("outer loop var g must shadow top-level g=$unused in AnalyzeWiring")
		}
	})
}

func TestProgramSyntaxIssuesRespectsTemplatesFlag(t *testing.T) {
	lowerSrc := `foo(x) = Card([Text(x)])
root = Col([foo("A")])`
	upperSrc := `InfoCard(x) = Card([Text(x)])
root = Col([InfoCard("A")])`

	if issues := CheckSyntax(lowerSrc); len(issues) != 0 {
		t.Fatalf("CheckSyntax standalone should allow templates, got %+v", issues)
	}

	libOff := loadTemplatesTestLibrary(t, true, false)
	pOffLower := libOff.Parse(lowerSrc)
	offLowerIssues := pOffLower.SyntaxIssues()
	if !hasIssueKind(offLowerIssues, SyntaxUnexpectedToken) || !hasIssueKind(offLowerIssues, SyntaxLowercaseCall) {
		t.Fatalf("templates OFF Program.SyntaxIssues() should flag unexpected-token and lowercase-call, got %+v", offLowerIssues)
	}

	pOffUpper := libOff.Parse(upperSrc)
	offUpperIssues := pOffUpper.SyntaxIssues()
	if !hasIssueKind(offUpperIssues, SyntaxUnexpectedToken) {
		t.Fatalf("templates OFF Program.SyntaxIssues() should flag uppercase template definition, got %+v", offUpperIssues)
	}

	libOn := loadTemplatesTestLibrary(t, true, true)
	if issues := libOn.Parse(lowerSrc).SyntaxIssues(); len(issues) != 0 {
		t.Fatalf("templates ON Program.SyntaxIssues() expected 0 issues, got %+v", issues)
	}
	if issues := libOn.Parse(upperSrc).SyntaxIssues(); len(issues) != 0 {
		t.Fatalf("templates ON Program.SyntaxIssues() expected 0 issues for uppercase template, got %+v", issues)
	}
}

func TestHasCallFencedTemplateBlocks(t *testing.T) {
	plainFenced := "```openui\nkpi(x) = Card([Text(x)])\nroot = kpi(\"A\")\n```"
	if !HasCall(plainFenced, "Card") || !HasCall(plainFenced, "Text") || HasCall(plainFenced, "Button") {
		t.Fatalf("plain fenced template block HasCall mismatch: Card=%v Text=%v Button=%v", HasCall(plainFenced, "Card"), HasCall(plainFenced, "Text"), HasCall(plainFenced, "Button"))
	}

	withProseAssign := "Assume a = 1 in the model below:\n```openui\nkpi(x) = Card([Text(x)])\nroot = Col([kpi(\"A\")])\n```"
	if !HasCall(withProseAssign, "Card") || !HasCall(withProseAssign, "Col") || !HasCall(withProseAssign, "Text") || HasCall(withProseAssign, "Button") {
		t.Fatalf("fenced template block after prose assignment HasCall mismatch: Card=%v Col=%v Text=%v Button=%v", HasCall(withProseAssign, "Card"), HasCall(withProseAssign, "Col"), HasCall(withProseAssign, "Text"), HasCall(withProseAssign, "Button"))
	}

	inlineFence := "```openui kpi(x) = Card([Text(x)])\nroot = kpi(\"A\")\n```"
	if !HasCall(inlineFence, "Card") || !HasCall(inlineFence, "Text") {
		t.Fatalf("inline fenced template block HasCall mismatch: Card=%v Text=%v", HasCall(inlineFence, "Card"), HasCall(inlineFence, "Text"))
	}
}

func TestLoopVariableReadOnlyInsideTemplateBodyResolvesThroughStatement(t *testing.T) {
	lib := loadTemplatesTestLibrary(t, true, true)
	for _, name := range []string{"info", "Info"} {
		t.Run(name, func(t *testing.T) {
			src := `items = [{name: "Ada"}, {name: "Cid"}]
` + name + `() = Text(r.name)
row = ` + name + `()
root = Col(@Each(items, "r", row))`
			prog := lib.Parse(src)
			if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
				t.Fatalf("unexpected diagnostics: errs=%+v unres=%v", prog.Errors, prog.Unresolved)
			}
			sess := NewSession()
			sess.Load(prog)
			tree, runErrs := sess.Render()
			if len(runErrs) != 0 || tree == nil {
				t.Fatalf("render failed: tree=%v errs=%+v", tree, runErrs)
			}
			rows := tree.Props.Values["children"].([]any)
			var got []any
			for _, row := range rows {
				got = append(got, row.(*Element).Props.Values["text"])
			}
			if len(got) != 2 || got[0] != "Ada" || got[1] != "Cid" {
				t.Fatalf("texts = %v, want [Ada Cid]", got)
			}
		})
	}
}
