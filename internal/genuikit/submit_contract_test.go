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
$count = 0
$doubled = 0
root = Col([
	Form([
		Input($name, "Name", null, null, {required: true}),
		Button("Save", @Submit(Action([@Set($count, 2), @Set($doubled, $count * 2), @Reset($name)])))
	])
])`)
	if len(prog.Errors) != 0 {
		t.Fatalf("unexpected parser errors: %+v", prog.Errors)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	sess.Set("$name", "Ada")
	root, problems := sess.Render()
	if len(problems) != 0 || root == nil {
		t.Fatalf("unexpected render problems: %+v", problems)
	}
	form := root.Props.Values["children"].([]any)[0].(*openuilang.Element)
	saveBtn := form.Props.Values["children"].([]any)[1].(*openuilang.Element)
	savePlan, ok := saveBtn.Props.Values["action"].(*openuilang.ActionPlan)
	if !ok || savePlan == nil || !savePlan.Submit || savePlan.Invalid || len(savePlan.Steps) != 3 {
		t.Fatalf("unexpected submit plan: %+v", savePlan)
	}

	sess.Trigger("Save", "", savePlan)
	if v, _ := sess.Get("$count"); v != 0.0 {
		t.Fatalf("unscoped submit must block all steps, got $count=%v", v)
	}
	sess.Trigger("Save", "form", savePlan)
	if v, _ := sess.Get("$count"); v != 2.0 {
		t.Fatalf("expected $count=2, got %v", v)
	}
	if v, _ := sess.Get("$doubled"); v != 4.0 {
		t.Fatalf("expected $doubled=4 from earlier step, got %v", v)
	}
	if v, _ := sess.Get("$name"); v != "" {
		t.Fatalf("expected $name reset to default, got %v", v)
	}

	badProg := lib.Parse(`$count = 0
root = Col([Form([Button("Bad", Action([@Set($count, 9), @Submit("bad")]))])])`)
	if len(badProg.Errors) == 0 {
		t.Fatalf("expected parse error for invalid @Submit argument")
	}
	badSess := openuilang.NewSession()
	badSess.Load(badProg)
	badRoot, _ := badSess.Render()
	badForm := badRoot.Props.Values["children"].([]any)[0].(*openuilang.Element)
	badBtn := badForm.Props.Values["children"].([]any)[0].(*openuilang.Element)
	badPlan, ok := badBtn.Props.Values["action"].(*openuilang.ActionPlan)
	if !ok || badPlan == nil || !badPlan.Submit || !badPlan.Invalid {
		t.Fatalf("expected invalid submit plan, got %+v", badPlan)
	}
	badSess.Trigger("Bad", "form", badPlan)
	if v, _ := badSess.Get("$count"); v != 0.0 {
		t.Fatalf("invalid submit must block mixed action steps, got $count=%v", v)
	}

	format := genuikit.Format()
	for _, token := range []string{
		"@Submit(action)",
		"wrap every result-writing button in its own @Submit(action)",
		"bare @Set only for cancel, back, edit, draft or reset",
		"Form(children: Node[], ",
		"ListItem(title: string, description?: string, marker?: string, children?: Node[])",
	} {
		if !strings.Contains(format, token) {
			t.Fatalf("genuikit.Format() missing syntax %q", token)
		}
	}
}
