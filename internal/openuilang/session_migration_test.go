package openuilang

import "testing"

func TestSessionMigrateKeepsCompatibleEditsUpdatesPristineAndResetsTypeChanges(t *testing.T) {
	lib := fixtureLibrary(t)
	initial := lib.Parse("$unit = \"pct\"\n$budget = \"15000\"\n$untouched = 10\n$ephemeral = true\nroot = Text($unit)\n")
	session := NewSession()
	session.Load(initial)
	session.Set("$unit", "sec")
	session.Set("$budget", "17000")
	session.Set("$ephemeral", false)
	session.SetField("f", "Checkbox", "reviewed", true)

	snapshot := session.Clone()
	session.Set("$unit", "mutated_after_clone")
	if got, _ := snapshot.Get("$unit"); got != "sec" {
		t.Fatalf("cloned session mutated with original: got %v, want sec", got)
	}
	session.Set("$unit", "sec")

	next := lib.Parse("$unit = \"pct\"\n$budget = 15000\n$untouched = 25\n$added = \"fresh\"\nroot = Text($unit)\n")
	invalidated := session.Migrate(next)

	if got, _ := session.Get("$unit"); got != "sec" || session.IsPristine("$unit") {
		t.Fatalf("compatible user edit lost: val=%v pristine=%v", got, session.IsPristine("$unit"))
	}
	if got, _ := session.Get("$untouched"); got != float64(25) || !session.IsPristine("$untouched") {
		t.Fatalf("untouched default did not update to 25: val=%v pristine=%v", got, session.IsPristine("$untouched"))
	}
	if got, _ := session.Get("$added"); got != "fresh" || !session.IsPristine("$added") {
		t.Fatalf("new variable default missing: val=%v pristine=%v", got, session.IsPristine("$added"))
	}
	if _, exists := session.Get("$ephemeral"); exists {
		t.Fatal("removed declaration $ephemeral lingered in session store")
	}
	if got, _ := session.Get("$budget"); got != float64(15000) || !session.IsPristine("$budget") {
		t.Fatalf("type-mismatched variable did not reset to 15000: val=%v pristine=%v", got, session.IsPristine("$budget"))
	}
	if len(invalidated) != 1 || invalidated[0].Name != "$budget" || invalidated[0].Previous != "17000" || invalidated[0].Reason != "type" {
		t.Fatalf("unexpected invalidation report: %+v", invalidated)
	}
	if session.Field("f", "reviewed") != true {
		t.Fatal("unbound form field lost during session migration")
	}
	session.DeleteField("f", "reviewed")
	if session.Field("f", "reviewed") != nil {
		t.Fatal("DeleteField did not clear unbound form field")
	}
}

func TestSessionMigrateKeepsRuntimeEditsWhenDeclaredTypeIsUnchanged(t *testing.T) {
	lib := fixtureLibrary(t)
	session := NewSession()
	session.Load(lib.Parse("$budget = 15000\n$ready = false\nroot = Text($budget)\n"))
	session.Set("$budget", "17000")
	session.Set("$ready", true)

	invalidated := session.Migrate(lib.Parse("$budget = 15000\n$ready = false\nroot = Text($budget)\n"))
	if len(invalidated) != 0 {
		t.Fatalf("unchanged declarations invalidated runtime edits: %+v", invalidated)
	}
	if got, _ := session.Get("$budget"); got != "17000" || session.IsPristine("$budget") {
		t.Fatalf("numeric declaration lost text edit: val=%v pristine=%v", got, session.IsPristine("$budget"))
	}
	if got, _ := session.Get("$ready"); got != true || session.IsPristine("$ready") {
		t.Fatalf("boolean declaration lost edit: val=%v pristine=%v", got, session.IsPristine("$ready"))
	}

	cloned := session.Clone()
	if got, _ := cloned.Get("$budget"); got != "17000" {
		t.Fatalf("clone lost edited budget: %v", got)
	}
	cloned.Set("$budget", float64(18000))
	again := cloned.Migrate(lib.Parse("$budget = 20000\n$ready = false\nroot = Text($budget)\n"))
	if len(again) != 0 {
		t.Fatalf("cloned session treated same declared number type as a change: %+v", again)
	}
	if got, _ := cloned.Get("$budget"); got != float64(18000) {
		t.Fatalf("cloned session lost numeric edit: %v", got)
	}
}
