package openuilang_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func testLibraryWithSubmit(t *testing.T) *openuilang.Library {
	t.Helper()
	spec := []byte(`{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Form": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Text": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]},
				"Button": {"type": "object", "properties": {"label": {"type": "string"}, "action": {"$ref": "#/$defs/ActionExpression"}}, "required": ["label"]},
				"ActionExpression": {"type": "object"}
			},
			"actions": {
				"Submit": {
					"params": {
						"type": "object",
						"properties": {"action": {"$ref": "#/$defs/ActionExpression"}},
						"required": ["action"]
					}
				}
			}
		}
	}`)
	lib, err := openuilang.LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterSubmitAction("Submit")
	return lib
}

func TestLocalSubmitCatalogIsolation(t *testing.T) {
	compSpec := []byte(`{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Submit": {"type": "object", "properties": {"label": {"type": "string"}}, "required": ["label"]}
			}
		}
	}`)
	compLib, err := openuilang.LoadLibrary(compSpec)
	if err != nil {
		t.Fatalf("LoadLibrary component spec: %v", err)
	}
	prog := compLib.Parse(`root = Col([Submit("Go")])`)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected errors for catalog with Submit component: %+v", prog.Errors)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, problems := sess.Render()
	if len(problems) != 0 || root == nil {
		t.Fatalf("unexpected render result: root=%v problems=%+v", root, problems)
	}
	children, _ := root.Props.Values["children"].([]any)
	if len(children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(children))
	}
	child, _ := children[0].(*openuilang.Element)
	if child == nil || child.Type != "Submit" || child.Props.Values["label"] != "Go" {
		t.Fatalf("expected Submit component element, got %+v", child)
	}

	customSpec := []byte(`{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Button": {"type": "object", "properties": {"label": {"type": "string"}, "action": {"$ref": "#/$defs/ActionExpression"}}, "required": ["label"]},
				"ActionExpression": {"type": "object"}
			},
			"actions": {
				"Submit": {
					"params": {
						"type": "object",
						"properties": {"note": {"type": "string"}},
						"required": ["note"]
					}
				}
			}
		}
	}`)
	customLib, err := openuilang.LoadLibrary(customSpec)
	if err != nil {
		t.Fatalf("LoadLibrary custom action spec: %v", err)
	}
	customProg := customLib.Parse(`root = Col([Button("Send", @Submit("ok"))])`)
	if len(customProg.Errors) != 0 {
		t.Fatalf("unexpected errors for custom Submit action: %+v", customProg.Errors)
	}
	customSess := openuilang.NewSession()
	customSess.Load(customProg)
	customRoot, problems := customSess.Render()
	if len(problems) != 0 || customRoot == nil {
		t.Fatalf("unexpected render problems: %+v", problems)
	}
	btn := customRoot.Props.Values["children"].([]any)[0].(*openuilang.Element)
	plan, _ := btn.Props.Values["action"].(*openuilang.ActionPlan)
	if plan == nil || plan.Submit || plan.Invalid || len(plan.Steps) != 1 || plan.Steps[0].Type != "custom_action" || plan.Steps[0].Name != "Submit" {
		t.Fatalf("expected normal custom_action plan, got %+v", plan)
	}

	plainSpec := []byte(`{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Button": {"type": "object", "properties": {"label": {"type": "string"}, "action": {"$ref": "#/$defs/ActionExpression"}}, "required": ["label"]},
				"ActionExpression": {"type": "object"}
			}
		}
	}`)
	plainLib, err := openuilang.LoadLibrary(plainSpec)
	if err != nil {
		t.Fatalf("LoadLibrary plain spec: %v", err)
	}
	plainProg := plainLib.Parse(`$x = 0
root = Col([Button("Save", @Submit(@Set($x, 1)))])`)
	foundUnknown := false
	for _, e := range plainProg.Errors {
		if e.Code == "unknown-function" && e.Component == "Submit" {
			foundUnknown = true
		}
	}
	if !foundUnknown {
		t.Fatalf("expected unknown-function error for undeclared @Submit, got %+v", plainProg.Errors)
	}
}

func TestLocalSubmitPlanAndTrigger(t *testing.T) {
	lib := testLibraryWithSubmit(t)
	prog := lib.Parse(`$a = 0
$b = 0
$c = "init"
saveSteps = Action([@Set($a, 2), @Set($b, $a * 5)])
root = Col([
	Form([
		Button("Single", @Submit(@Set($a, 1))),
		Button("Compound", @Submit(saveSteps)),
		Button("Mixed", Action([@Set($a, 3), @Submit(@Set($b, $a + 1)), @Reset($c)])),
		Button("Nested", @Submit(@Submit(@Set($c, "done"))))
	])
])`)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %+v", prog.Errors)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, problems := sess.Render()
	if len(problems) != 0 || root == nil {
		t.Fatalf("unexpected render problems: %+v", problems)
	}
	form := root.Props.Values["children"].([]any)[0].(*openuilang.Element)
	buttons := form.Props.Values["children"].([]any)

	singlePlan := buttons[0].(*openuilang.Element).Props.Values["action"].(*openuilang.ActionPlan)
	if !singlePlan.Submit || singlePlan.Invalid || len(singlePlan.Steps) != 1 {
		t.Fatalf("unexpected single submit plan: %+v", singlePlan)
	}
	sess.Trigger("Single", "", singlePlan)
	if v, _ := sess.Get("$a"); v != 0.0 {
		t.Fatalf("unscoped Trigger must block submit, got $a=%v", v)
	}
	sess.Trigger("Single", "form1", singlePlan)
	if v, _ := sess.Get("$a"); v != 1.0 {
		t.Fatalf("scoped Trigger must execute submit, got $a=%v", v)
	}

	compoundPlan := buttons[1].(*openuilang.Element).Props.Values["action"].(*openuilang.ActionPlan)
	if !compoundPlan.Submit || compoundPlan.Invalid || len(compoundPlan.Steps) != 2 {
		t.Fatalf("unexpected compound submit plan: %+v", compoundPlan)
	}
	sess.Trigger("Compound", "form1", compoundPlan)
	if a, _ := sess.Get("$a"); a != 2.0 {
		t.Fatalf("expected $a=2, got %v", a)
	}
	if b, _ := sess.Get("$b"); b != 10.0 {
		t.Fatalf("expected $b=10 from earlier step value, got %v", b)
	}

	mixedPlan := buttons[2].(*openuilang.Element).Props.Values["action"].(*openuilang.ActionPlan)
	if !mixedPlan.Submit || mixedPlan.Invalid || len(mixedPlan.Steps) != 3 {
		t.Fatalf("unexpected mixed submit plan: %+v", mixedPlan)
	}
	sess.Set("$c", "edited")
	sess.Trigger("Mixed", "", mixedPlan)
	if a, _ := sess.Get("$a"); a != 2.0 {
		t.Fatalf("unscoped mixed Trigger must block earlier @Set too, got $a=%v", a)
	}
	sess.Trigger("Mixed", "form1", mixedPlan)
	if a, _ := sess.Get("$a"); a != 3.0 {
		t.Fatalf("expected $a=3, got %v", a)
	}
	if b, _ := sess.Get("$b"); b != 4.0 {
		t.Fatalf("expected $b=4, got %v", b)
	}
	if c, _ := sess.Get("$c"); c != "init" {
		t.Fatalf("expected $c reset to init, got %v", c)
	}

	nestedPlan := buttons[3].(*openuilang.Element).Props.Values["action"].(*openuilang.ActionPlan)
	if !nestedPlan.Submit || nestedPlan.Invalid || len(nestedPlan.Steps) != 1 {
		t.Fatalf("unexpected nested submit plan: %+v", nestedPlan)
	}
	sess.Trigger("Nested", "form1", nestedPlan)
	if c, _ := sess.Get("$c"); c != "done" {
		t.Fatalf("expected $c=done, got %v", c)
	}
}

func TestLocalSubmitInvalidArgsBlocked(t *testing.T) {
	lib := testLibraryWithSubmit(t)
	cases := []struct {
		name string
		src  string
	}{
		{"missing", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit()]))])])`},
		{"null", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit(null)]))])])`},
		{"string", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit("bad")]))])])`},
		{"number", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit(42)]))])])`},
		{"object", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit({k: 1})]))])])`},
		{"array", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit([@Set($a, 2)])]))])])`},
		{"binding", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit($a = 2)]))])])`},
		{"stateRef", `$a = 0
$x = "hello"
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit($x)]))])])`},
		{"component", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit(Text("hi"))]))])])`},
		{"excess", `$a = 0
$b = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit(@Set($b, 2), @Set($a, 3))]))])])`},
		{"unknownFn", `$a = 0
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit(@Missing())]))])])`},
		{"runtimeTernaryBad", `$a = 0
$ok = false
root = Col([Form([Button("Go", Action([@Set($a, 1), @Submit($ok ? @Set($a, 2) : "bad")]))])])`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			sess := openuilang.NewSession()
			sess.Load(prog)
			root, problems := sess.Render()
			if len(prog.Errors) == 0 && len(problems) == 0 {
				t.Fatalf("expected parse or runtime error for %s", tc.name)
			}
			form := root.Props.Values["children"].([]any)[0].(*openuilang.Element)
			btn := form.Props.Values["children"].([]any)[0].(*openuilang.Element)
			plan, ok := btn.Props.Values["action"].(*openuilang.ActionPlan)
			if !ok || plan == nil || !plan.Submit || !plan.Invalid {
				t.Fatalf("expected invalid submit plan, got %+v", plan)
			}
			sess.Trigger("Go", "form1", plan)
			if v, _ := sess.Get("$a"); v != 0.0 {
				t.Fatalf("invalid submit tainted Action must block all steps, got $a=%v", v)
			}
		})
	}
}

func TestLocalSubmitFormSiteIdentity(t *testing.T) {
	lib := testLibraryWithSubmit(t)
	prog := lib.Parse(`$mode = "a"
root = Col([
	$mode == "a" ? Form([Text("A")]) : Form([Text("B")])
])`)
	sess := openuilang.NewSession()
	sess.Load(prog)
	root1, _ := sess.Render()
	siteA1 := root1.Props.Values["children"].([]any)[0].(*openuilang.Element).FormSite()
	root2, _ := sess.Render()
	siteA2 := root2.Props.Values["children"].([]any)[0].(*openuilang.Element).FormSite()
	if siteA1 == 0 || siteA1 != siteA2 {
		t.Fatalf("expected stable non-zero FormSite for branch A, got %d then %d", siteA1, siteA2)
	}
	sess.Set("$mode", "b")
	rootB, _ := sess.Render()
	siteB := rootB.Props.Values["children"].([]any)[0].(*openuilang.Element).FormSite()
	if siteB == 0 || siteB == siteA1 {
		t.Fatalf("expected distinct non-zero FormSite for branch B, got A=%d B=%d", siteA1, siteB)
	}
}
