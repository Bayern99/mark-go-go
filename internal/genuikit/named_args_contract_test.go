package genuikit_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestGenuikitNamedArgsAndWiringV3Integration(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	src := `$q = ""
$busy = false
$email = ""
$submitted = false
root = Col([
	Box([Text("Row item", size: "sm", weight: "semibold")], direction: "row", gap: 3, wrap: true),
	Card([Text("Padded")], padding: 4),
	Form([
		Input($email, placeholder: "you@example.com", rules: {required: true, email: true}),
		Button("Save", @Submit(@Set($submitted, true)), size: "sm", disabled: $busy)
	]),
	Input($q, placeholder: "Search..."),
	Text($submitted ? "Submitted" : "Draft"),
	Text($q)
])`
	if issues := openuilang.CheckSyntax(src); len(issues) != 0 {
		t.Fatalf("unexpected syntax issues: %+v", issues)
	}
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	if issues := prog.SyntaxIssues(); len(issues) != 0 {
		t.Fatalf("unexpected Program.SyntaxIssues: %+v", issues)
	}
	report := prog.AnalyzeWiring()
	if !report.StateVars["$email"].BoundInSubmittedForm {
		t.Fatalf("expected $email BoundInSubmittedForm=true, got %+v", report.StateVars["$email"])
	}
	if len(report.UnruledSubmitForms) != 0 {
		t.Fatalf("expected 0 UnruledSubmitForms, got %+v", report.UnruledSubmitForms)
	}

	sess := openuilang.NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if len(errs) != 0 || len(failures) != 0 || root == nil {
		t.Fatalf("unexpected render diagnostics: errs=%+v failures=%+v", errs, failures)
	}
	children := root.Props.Values["children"].([]any)
	box := children[0].(*openuilang.Element)
	if box.Props.Values["direction"] != "row" || box.Props.Values["gap"] != 3.0 || box.Props.Values["wrap"] != true {
		t.Fatalf("unexpected Box props: %+v", box.Props.Values)
	}
	card := children[1].(*openuilang.Element)
	if card.Props.Values["padding"] != 4.0 {
		t.Fatalf("unexpected Card props: %+v", card.Props.Values)
	}
	form := children[2].(*openuilang.Element)
	formChildren := form.Props.Values["children"].([]any)
	btn := formChildren[1].(*openuilang.Element)
	if btn.Props.Values["size"] != "sm" || btn.Props.Values["disabled"] != false {
		t.Fatalf("unexpected Button props: %+v", btn.Props.Values)
	}
	plan, ok := btn.Props.Values["action"].(*openuilang.ActionPlan)
	if !ok || !plan.Submit || plan.Invalid {
		t.Fatalf("unexpected submit plan: %+v", plan)
	}
}
