package genuikit_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestLocalSubmitContractAndLibrary(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	prog := lib.Parse(`$name = ""
$saved = false
root = Col([
	Form([
		Input($name, "Name", null, null, {required: true}),
		Button("Save", @Submit(Action([@Set($saved, true), @Reset($name)])))
	])
])`)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parser errors: %+v", prog.Errors)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, problems := sess.Render()
	if len(problems) != 0 || root == nil {
		t.Fatalf("unexpected render problems: %+v", problems)
	}
	form := root.Props.Values["children"].([]any)[0].(*openuilang.Element)
	btn := form.Props.Values["children"].([]any)[1].(*openuilang.Element)
	plan, ok := btn.Props.Values["action"].(*openuilang.ActionPlan)
	if !ok || plan == nil || !plan.Submit || plan.Invalid || len(plan.Steps) != 2 {
		t.Fatalf("unexpected submit plan: %+v", plan)
	}

	format := genuikit.Format()
	for _, want := range []string{
		"@Submit(action)",
		"5. `$name = default` declares a variable the reader can change.",
		"use plain @Set or @Reset without @Submit",
		"@Submit(action) inside checks each field's rules before running action",
	} {
		if !strings.Contains(format, want) {
			t.Fatalf("genuikit.Format() missing %q", want)
		}
	}
}
