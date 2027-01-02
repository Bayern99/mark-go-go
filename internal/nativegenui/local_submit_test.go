package nativegenui_test

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func clickOrFail(t *testing.T, tt *ui.Tester, target string) {
	t.Helper()
	if err := tt.Click(target); err != nil {
		t.Fatalf("Click(%q): %v", target, err)
	}
}

func typeField(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("Focus(%q): %v", label, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if value != "" {
		tt.Type(value)
	}
}

func TestLocalSubmitBlocksInvalidAndSucceedsAfterFix(t *testing.T) {
	view := statementView(t,
		`$email = ""`,
		`$agree = false`,
		`$saved = false`,
		`$record = ""`,
		`root = Col([Form([Input($email, "Email", null, null, {required: true, email: true}), Checkbox($agree, "Agree to terms", false, {required: true}), Button("Save", @Submit(Action([@Set($saved, true), @Set($record, $email)]))) ]), Text($saved ? "SAVED:" + $record : "DRAFT")])`,
	)
	tt, initial := shown(t, view, 640, nil)
	if !strings.Contains(initial, "DRAFT") {
		t.Fatalf("expected DRAFT initially, got %q", initial)
	}

	clickOrFail(t, tt, "Save")
	got := texts(tt)
	if !strings.Contains(got, "DRAFT") || strings.Contains(got, "SAVED:") {
		t.Fatalf("invalid submit must block state change, got %q", got)
	}
	if !strings.Contains(got, "This field is required") {
		t.Fatalf("expected required field error, got %q", got)
	}

	typeField(t, tt, "Email, required", "not-an-email")
	clickOrFail(t, tt, "Save")
	got = texts(tt)
	if !strings.Contains(got, "DRAFT") || strings.Contains(got, "SAVED:") {
		t.Fatalf("invalid email must block submit, got %q", got)
	}
	if !strings.Contains(got, "Please enter a valid email") {
		t.Fatalf("expected email error, got %q", got)
	}

	typeField(t, tt, "Email, required", "ada@example.com")
	clickOrFail(t, tt, "Save")
	got = texts(tt)
	if !strings.Contains(got, "DRAFT") || strings.Contains(got, "SAVED:") {
		t.Fatalf("unchecked required checkbox must block submit, got %q", got)
	}
	if strings.Contains(got, "Please enter a valid email") {
		t.Fatalf("email error should clear after fix, got %q", got)
	}
	if !strings.Contains(got, "This field is required") {
		t.Fatalf("checkbox required error should show, got %q", got)
	}

	clickOrFail(t, tt, "Agree to terms, required")
	clickOrFail(t, tt, "Save")
	got = texts(tt)
	if !strings.Contains(got, "SAVED:ada@example.com") {
		t.Fatalf("valid submit should succeed, got %q", got)
	}
	if strings.Contains(got, "This field is required") {
		t.Fatalf("errors should clear on successful submit, got %q", got)
	}
}

func TestLocalSubmitPreservesNonSubmitActionsAndDisabled(t *testing.T) {
	view := statementView(t,
		`$name = ""`,
		`$mode = "edit"`,
		`$saved = false`,
		`root = Col([Form([Input($name, "Name", null, null, {required: true}), Row([Button("Cancel", @Set($mode, "cancelled")), Button("Reset", @Reset($name)), Button("Docs", @OpenUrl("https://example.com/docs")), Button("DisabledSave", @Submit(@Set($saved, true)), null, null, null, null, true), Button("SendLegacy", @ToAssistant("go")), Button("BareLegacy")])]), Text("MODE:" + $mode + "|SAVED:" + ($saved ? "yes" : "no"))])`,
	)
	tt, _ := shown(t, view, 720, nil)

	clickOrFail(t, tt, "DisabledSave")
	got := texts(tt)
	if strings.Contains(got, "This field is required") || strings.Contains(got, "SAVED:yes") {
		t.Fatalf("disabled submit button must do nothing, got %q", got)
	}

	clickOrFail(t, tt, "Cancel")
	got = texts(tt)
	if !strings.Contains(got, "MODE:cancelled") {
		t.Fatalf("plain @Set must work inside Form without validation, got %q", got)
	}
	if strings.Contains(got, "This field is required") {
		t.Fatalf("plain @Set must not trigger Form validation errors, got %q", got)
	}

	typeField(t, tt, "Name, required", "temp")
	clickOrFail(t, tt, "Reset")
	got = texts(tt)
	if strings.Contains(got, "This field is required") {
		t.Fatalf("plain @Reset must not trigger Form validation errors, got %q", got)
	}

	clickOrFail(t, tt, "Docs")
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://example.com/docs" {
		t.Fatalf("plain @OpenUrl must open without Form validation, got %v", urls)
	}
	if strings.Contains(texts(tt), "This field is required") {
		t.Fatalf("plain @OpenUrl must not trigger Form validation errors, got %q", texts(tt))
	}

	clickOrFail(t, tt, "SendLegacy")
	if !strings.Contains(texts(tt), "This field is required") {
		t.Fatalf("legacy @ToAssistant inside Form must keep validating, got %q", texts(tt))
	}

	typeField(t, tt, "Name, required", "ok")
	typeField(t, tt, "Name, required", "")
	clickOrFail(t, tt, "BareLegacy")
	if !strings.Contains(texts(tt), "This field is required") {
		t.Fatalf("legacy bare Button inside Form must keep validating, got %q", texts(tt))
	}
}

func TestLocalSubmitMixedAndCompoundActionsAndControls(t *testing.T) {
	view := statementView(t,
		`$name = ""`,
		`$pre = "idle"`,
		`$count = 0`,
		`$summary = ""`,
		`$iconSaved = false`,
		`$tileSaved = false`,
		`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Mixed", Action([@Set($pre, "ran"), @OpenUrl("https://example.com/after"), @Submit(Action([@Set($count, $count + 1), @Set($summary, "N=" + $count + ":" + $name), @Reset($name)]))])), IconButton("check", @Submit(@Set($iconSaved, true)), "IconSubmit"), Pressable([Text("TileSubmit")], @Submit(@Set($tileSaved, true)))]), Text("PRE:" + $pre + "|SUM:" + $summary + "|ICON:" + ($iconSaved ? "y" : "n") + "|TILE:" + ($tileSaved ? "y" : "n"))])`,
	)
	tt, _ := shown(t, view, 640, nil)

	clickOrFail(t, tt, "Mixed")
	got := texts(tt)
	if !strings.Contains(got, "PRE:idle|SUM:|ICON:n|TILE:n") {
		t.Fatalf("failed mixed submit must block ALL earlier and later steps, got %q", got)
	}
	if len(tt.OpenedURLs()) != 0 {
		t.Fatalf("failed mixed submit must block @OpenUrl too, got %v", tt.OpenedURLs())
	}
	if !strings.Contains(got, "This field is required") {
		t.Fatalf("expected required error after failed mixed submit, got %q", got)
	}

	clickOrFail(t, tt, "IconSubmit")
	clickOrFail(t, tt, "TileSubmit")
	if !strings.Contains(texts(tt), "ICON:n|TILE:n") {
		t.Fatalf("IconButton and Pressable @Submit must block while invalid, got %q", texts(tt))
	}

	typeField(t, tt, "Name, required", "Ada")
	clickOrFail(t, tt, "Mixed")
	got = texts(tt)
	if !strings.Contains(got, "PRE:ran|SUM:N=1:Ada|") {
		t.Fatalf("valid mixed submit must run all steps in order, got %q", got)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://example.com/after" {
		t.Fatalf("expected OpenURL on valid submit, got %v", urls)
	}

	clickOrFail(t, tt, "Mixed")
	got = texts(tt)
	if !strings.Contains(got, "SUM:N=1:Ada") {
		t.Fatalf("second submit after @Reset($name) must fail validation, got %q", got)
	}

	typeField(t, tt, "Name, required", "Lin")
	clickOrFail(t, tt, "IconSubmit")
	clickOrFail(t, tt, "TileSubmit")
	got = texts(tt)
	if !strings.Contains(got, "ICON:y|TILE:y") {
		t.Fatalf("valid IconButton and Pressable @Submit should succeed, got %q", got)
	}
}

func TestLocalSubmitUnscopedAndInvalidArgsBlockedAtRuntime(t *testing.T) {
	view := statementView(t,
		`$name = "valid"`,
		`$okMode = true`,
		`$leak = 0`,
		`$done = 0`,
		`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("BadStr", Action([@Set($leak, $leak + 1), @Submit("bad")])), Button("BadEmpty", Action([@Set($leak, $leak + 1), @Submit()])), Button("BadExcess", Action([@Set($leak, $leak + 1), @Submit(@Set($done, 1), @Set($done, 2))])), Button("BreakMode", @Set($okMode, false)), Button("DynBad", Action([@Set($leak, $leak + 1), @Submit($okMode ? @Set($done, 9) : "bad")]))]), Button("Outside", @Submit(@Set($done, 1))), Button("OutsideMixed", Action([@Set($leak, $leak + 1), @Submit(@Set($done, 2))])), Text("LEAK:" + $leak + "|DONE:" + $done)])`,
	)
	tt, _ := shown(t, view, 720, nil)

	clickOrFail(t, tt, "Outside")
	clickOrFail(t, tt, "OutsideMixed")
	clickOrFail(t, tt, "BadStr")
	clickOrFail(t, tt, "BadEmpty")
	clickOrFail(t, tt, "BadExcess")
	clickOrFail(t, tt, "BreakMode")
	clickOrFail(t, tt, "DynBad")

	got := texts(tt)
	if !strings.Contains(got, "LEAK:0|DONE:0") {
		t.Fatalf("unscoped and invalid @Submit must block all steps without leaks, got %q", got)
	}
}

func TestLocalSubmitNestedFormsNearestScope(t *testing.T) {
	view := statementView(t,
		`$outer = ""`,
		`$inner = ""`,
		`$outerSaved = false`,
		`$innerSaved = false`,
		`innerForm = Form([Input($inner, "InnerField", null, null, {required: true}), Button("SubmitInner", @Submit(@Set($innerSaved, true)))])`,
		`outerForm = Form([Input($outer, "OuterField", null, null, {required: true}), innerForm, Button("SubmitOuter", @Submit(@Set($outerSaved, true)))])`,
		`root = Col([outerForm, Text("OUTER:" + ($outerSaved ? "y" : "n") + "|INNER:" + ($innerSaved ? "y" : "n"))])`,
	)
	tt, _ := shown(t, view, 640, nil)

	clickOrFail(t, tt, "SubmitInner")
	got := texts(tt)
	if !strings.Contains(got, "OUTER:n|INNER:n") || !strings.Contains(got, "This field is required") {
		t.Fatalf("inner submit should fail on empty inner field, got %q", got)
	}

	typeField(t, tt, "InnerField, required", "ok-inner")
	clickOrFail(t, tt, "SubmitInner")
	got = texts(tt)
	if !strings.Contains(got, "OUTER:n|INNER:y") {
		t.Fatalf("inner submit should succeed despite empty outer field, got %q", got)
	}

	clickOrFail(t, tt, "SubmitOuter")
	got = texts(tt)
	if !strings.Contains(got, "OUTER:n|INNER:y") || !strings.Contains(got, "This field is required") {
		t.Fatalf("outer submit should block when outer field is empty, got %q", got)
	}

	typeField(t, tt, "InnerField, required", "")
	typeField(t, tt, "OuterField, required", "ok-outer")
	clickOrFail(t, tt, "SubmitOuter")
	got = texts(tt)
	if !strings.Contains(got, "OUTER:y|INNER:y") {
		t.Fatalf("outer submit should validate only outer Form, ignoring empty inner Form, got %q", got)
	}
}

func TestLocalSubmitConditionalFormSwitchingSamePath(t *testing.T) {
	t.Run("namedFormsAtSamePath", func(t *testing.T) {
		view := statementView(t,
			`$tab = "a"`,
			`$a = ""`,
			`$b = ""`,
			`$okA = false`,
			`$okB = false`,
			`formA = Form([Input($a, "Alpha", null, null, {required: true}), Button("SubmitA", @Submit(@Set($okA, true)))])`,
			`formB = Form([Input($b, "Beta", null, null, {required: true}), Button("SubmitB", @Submit(@Set($okB, true)))])`,
			`root = Col([SegmentedControl($tab, ["a", "b"]), $tab == "a" ? formA : formB, Text("A:" + ($okA ? "y" : "n") + "|B:" + ($okB ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "SubmitA")
		if !strings.Contains(texts(tt), "A:n|B:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("formA should block when empty, got %q", texts(tt))
		}

		clickOrFail(t, tt, "b")
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("switching to formB must not show stale formA error, got %q", texts(tt))
		}

		clickOrFail(t, tt, "SubmitB")
		if !strings.Contains(texts(tt), "A:n|B:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("formB at same path must still validate and block when empty, got %q", texts(tt))
		}

		typeField(t, tt, "Beta, required", "ready")
		clickOrFail(t, tt, "SubmitB")
		if !strings.Contains(texts(tt), "A:n|B:y") {
			t.Fatalf("formB should succeed once fixed, got %q", texts(tt))
		}
	})

	t.Run("inlineFormsSamePathSameVar", func(t *testing.T) {
		view := statementView(t,
			`$tab = "a"`,
			`$val = "ab"`,
			`$okA = false`,
			`$okB = false`,
			`root = Col([SegmentedControl($tab, ["a", "b"]), $tab == "a" ? Form([Input($val, "Code", null, null, {required: true, minLength: 5}), Button("SaveA", @Submit(@Set($okA, true)))]) : Form([Input($val, "Code", null, null, {required: true}), Button("SaveB", @Submit(@Set($okB, true)))]), Text("A:" + ($okA ? "y" : "n") + "|B:" + ($okB ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "SaveA")
		got := texts(tt)
		if !strings.Contains(got, "A:n|B:n") || !strings.Contains(got, "Must be at least 5 characters") {
			t.Fatalf("inline formA should fail minLength, got %q", got)
		}

		clickOrFail(t, tt, "b")
		got = texts(tt)
		if strings.Contains(got, "Must be at least 5 characters") {
			t.Fatalf("inline formB at same path must not inherit formA error, got %q", got)
		}

		clickOrFail(t, tt, "SaveB")
		got = texts(tt)
		if !strings.Contains(got, "A:n|B:y") {
			t.Fatalf("inline formB should validate with its own rules and succeed, got %q", got)
		}
	})

	t.Run("conditionalFieldsInsideOneForm", func(t *testing.T) {
		view := statementView(t,
			`$kind = "email"`,
			`$email = ""`,
			`$phone = ""`,
			`$saved = false`,
			`root = Col([Form([SegmentedControl($kind, ["email", "phone"]), $kind == "email" ? Input($email, "Email", null, null, {required: true, email: true}) : Input($phone, "Phone", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))]), Text("SAVED:" + ($saved ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "Save")
		if !strings.Contains(texts(tt), "SAVED:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("email branch should fail validation, got %q", texts(tt))
		}

		clickOrFail(t, tt, "phone")
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("switching to phone field should not show email error, got %q", texts(tt))
		}

		clickOrFail(t, tt, "Save")
		if !strings.Contains(texts(tt), "SAVED:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("phone branch should validate when empty, got %q", texts(tt))
		}

		typeField(t, tt, "Phone, required", "555-0100")
		clickOrFail(t, tt, "Save")
		if !strings.Contains(texts(tt), "SAVED:y") {
			t.Fatalf("submit should validate only current field Phone and ignore hidden empty Email, got %q", texts(tt))
		}
	})

	t.Run("dynamicRulesClearedOnSubmit", func(t *testing.T) {
		view := statementView(t,
			`$need = true`,
			`$note = ""`,
			`$saved = false`,
			`root = Col([Form([Input($note, "Note", null, null, $need ? {required: true} : {}), Button("Optional", @Set($need, false)), Button("Save", @Submit(@Set($saved, true)))]), Text("SAVED:" + ($saved ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "Save")
		if !strings.Contains(texts(tt), "This field is required") || !strings.Contains(texts(tt), "SAVED:n") {
			t.Fatalf("expected required error when rule active, got %q", texts(tt))
		}

		clickOrFail(t, tt, "Optional")
		clickOrFail(t, tt, "Save")
		got := texts(tt)
		if !strings.Contains(got, "SAVED:y") || strings.Contains(got, "This field is required") {
			t.Fatalf("expected stale error cleared and submit succeeded, got %q", got)
		}
	})

	t.Run("namedVsInlineFormSamePath", func(t *testing.T) {
		view := statementView(t,
			`$tab = "a"`,
			`$a = ""`,
			`$b = ""`,
			`$okA = false`,
			`$okB = false`,
			`named = Form([Input($a, "First", null, null, {required: true}), Button("SaveFirst", @Submit(@Set($okA, true)))])`,
			`root = Col([SegmentedControl($tab, ["a", "b"]), $tab == "a" ? named : Form([Input($b, "Second", null, null, {required: true}), Button("SaveSecond", @Submit(@Set($okB, true)))]), Text("A:" + ($okA ? "y" : "n") + "|B:" + ($okB ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "SaveFirst")
		if !strings.Contains(texts(tt), "A:n|B:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("named form should block when empty, got %q", texts(tt))
		}
		clickOrFail(t, tt, "b")
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("inline form after named form must not inherit error, got %q", texts(tt))
		}
		clickOrFail(t, tt, "SaveSecond")
		if !strings.Contains(texts(tt), "A:n|B:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("inline form should validate when empty, got %q", texts(tt))
		}
		typeField(t, tt, "Second, required", "done")
		clickOrFail(t, tt, "SaveSecond")
		if !strings.Contains(texts(tt), "A:n|B:y") {
			t.Fatalf("inline form should succeed after fix, got %q", texts(tt))
		}
	})
}

func TestLocalSubmitFieldTypesContainersAndDuplicateForms(t *testing.T) {
	t.Run("fieldTypesAndCardInsideForm", func(t *testing.T) {
		view := statementView(t,
			`$notes = ""`,
			`$tier = ""`,
			`$due = ""`,
			`$saved = false`,
			`root = Col([Form([Card([TextArea($notes, "Notes", null, 3, {required: true, minLength: 3}), RadioGroup($tier, ["low", "high"], "Priority", "pills", {required: true}), DatePicker($due, "Due", null, null, {required: true}), Row([Button("PickDate", @Set($due, "2026-06-01")), Button("Commit", @Submit(@Set($saved, true)))])])]), Text("SAVED:" + ($saved ? "y" : "n"))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "Commit")
		if !strings.Contains(texts(tt), "SAVED:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("all required controls inside Card inside Form must block submit, got %q", texts(tt))
		}

		typeField(t, tt, "Notes, required", "hi")
		clickOrFail(t, tt, "Commit")
		if !strings.Contains(texts(tt), "SAVED:n") || !strings.Contains(texts(tt), "Must be at least 3 characters") {
			t.Fatalf("short TextArea must block submit, got %q", texts(tt))
		}

		typeField(t, tt, "Notes, required", "hello")
		clickOrFail(t, tt, "high")
		clickOrFail(t, tt, "Commit")
		if !strings.Contains(texts(tt), "SAVED:n") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("empty required DatePicker must still block submit, got %q", texts(tt))
		}

		clickOrFail(t, tt, "PickDate")
		clickOrFail(t, tt, "Commit")
		got := texts(tt)
		if !strings.Contains(got, "SAVED:y") || strings.Contains(got, "This field is required") {
			t.Fatalf("valid Form with TextArea, RadioGroup and DatePicker should succeed and clear errors, got %q", got)
		}
	})

	t.Run("eachFormsIsolatedByPath", func(t *testing.T) {
		view := statementView(t,
			`$rows = [{id: "one", label: "One"}, {id: "two", label: "Two"}]`,
			`$picked = ""`,
			`root = Col([Col(@Each($rows, "r", Form([Input("", r.label, null, null, {required: true}), Button("Save " + r.label, @Submit(@Set($picked, r.id)))]))), Text("PICKED:" + $picked)])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickOrFail(t, tt, "Save One")
		if !strings.Contains(texts(tt), "PICKED:") || strings.Contains(texts(tt), "PICKED:one") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("empty row Form One must block, got %q", texts(tt))
		}

		typeField(t, tt, "Two, required", "filled-two")
		clickOrFail(t, tt, "Save Two")
		if !strings.Contains(texts(tt), "PICKED:two") {
			t.Fatalf("row Form Two must succeed independently of invalid row Form One, got %q", texts(tt))
		}
	})
}
