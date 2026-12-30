package genuikit_test

import (
	"reflect"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestGenuikitWhereIntegrations(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	src := `$query = "alpha"
	$saved = ["a1", "b2"]
	items = [
		{id: "a1", name: "Alpha Launch", team: "Core", val: 30},
		{id: "a2", name: "Alpha Review", team: "Core", val: 20},
		{id: "b2", name: "Beta Sync", team: "Ops", val: 50},
		{id: "c3", name: "Gamma Prep", team: "Ops", val: 15}
	]
	byQuery = @Where(items, "x", @Includes(@Lower(x.name), @Lower($query)))
	bySaved = @Where(items, "x", @Includes($saved, x.id))
	sorted = @Sort(@Where(items, "x", x.val >= 20), "val", "desc")
	grouped = @GroupBy(@Where(items, "x", x.val >= 20), "team", "val", "sum")
	root = Col([
		Text(@Format(@Count(byQuery), "number")),
		Text(@Format(@Sum(bySaved.val), "number")),
		Text(@First(sorted).id),
		Text(@Format(@Count(grouped), "number")),
		Text(@Format(@Sum(@Where(items, "x", x.team == "Core").val), "number"))
	])`
	prog := lib.Parse(src)
	if len(prog.Errors) != 0 || len(prog.Unresolved) != 0 {
		t.Fatalf("unexpected parse diagnostics: errs=%+v unres=%+v", prog.Errors, prog.Unresolved)
	}
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, errs, failures := sess.RenderWithDiagnostics()
	if len(errs) != 0 || len(failures) != 0 || root == nil {
		t.Fatalf("unexpected render diagnostics: errs=%+v failures=%+v", errs, failures)
	}
	children := root.Props.Values["children"].([]any)
	got := make([]string, len(children))
	for i, child := range children {
		got[i], _ = child.(*openuilang.Element).Props.Values["text"].(string)
	}
	want := []string{"2", "80", "b2", "2", "50"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rendered texts = %v, want %v", got, want)
	}

	sess.Set("$query", "BETA")
	sess.Set("$saved", []any{"c3"})
	root2, errs2, failures2 := sess.RenderWithDiagnostics()
	if len(errs2) != 0 || len(failures2) != 0 || root2 == nil {
		t.Fatalf("unexpected reactive render diagnostics: errs=%+v failures=%+v", errs2, failures2)
	}
	children2 := root2.Props.Values["children"].([]any)
	if text0 := children2[0].(*openuilang.Element).Props.Values["text"]; text0 != "1" {
		t.Fatalf("reactive byQuery count = %v, want 1", text0)
	}
	if text1 := children2[1].(*openuilang.Element).Props.Values["text"]; text1 != "15" {
		t.Fatalf("reactive bySaved sum = %v, want 15", text1)
	}
}
