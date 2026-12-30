package nativegenui_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

func hasText(tt *ui.Tester, want string) bool {
	return slices.Contains(tt.Texts(), want)
}

func clickFirst(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %q failed: %v (texts: %q)", name, err, texts(tt))
	}
}

func checkReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("unexpected owned writes: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
}

func TestDatePickerLocalizedDisplayAndOptionalEmptySubmit(t *testing.T) {
	view := statementView(t,
		`$chosen = "2026-08-19"`,
		`$optional = ""`,
		`$saved = false`,
		`root = Form([DatePicker($chosen, "Chosen date"), DatePicker($optional, "Optional date", "2026-05-10", "2026-05-20"), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
	)
	tt, _ := shown(t, view, 640, nil)

	want := i18n.FormatDate("en-US", time.Date(2026, 8, 19, 0, 0, 0, 0, time.UTC), i18n.DateOptions{Skeleton: "yMd"})
	chosenInfo, ok := tt.AccessByRole(ui.RolePopUpButton, "Chosen date")
	if !ok {
		t.Fatalf("missing Chosen date trigger")
	}
	if chosenInfo.Value != want {
		t.Fatalf("localized date value = %q, want %q", chosenInfo.Value, want)
	}
	optInfo, ok := tt.AccessByRole(ui.RolePopUpButton, "Optional date")
	if !ok {
		t.Fatalf("missing Optional date trigger")
	}
	if optInfo.Value != "" {
		t.Fatalf("optional empty date value = %q, want empty", optInfo.Value)
	}
	if !hasText(tt, "Choose date") {
		t.Fatalf("expected placeholder Choose date, got %q", texts(tt))
	}

	clickFirst(t, tt, "Save")
	if !hasText(tt, "SAVED") {
		t.Fatalf("expected optional empty date form to submit, got %q", texts(tt))
	}
	checkReactiveClean(t, tt)
}

func TestDatePickerSubmitRejectsEmptyRequiredAndInvalidNonEmpty(t *testing.T) {
	t.Run("empty required", func(t *testing.T) {
		view := statementView(t,
			`$due = ""`,
			`$saved = false`,
			`$note = "init"`,
			`$cancelled = false`,
			`root = Form([DatePicker($due, "Target date", "2026-05-01", "2026-05-31", {required: true}), Button("Save", @Submit(@Set($saved, true))), Button("Note", @Set($note, "edited")), Button("Cancel", @Set($cancelled, true)), Text($saved ? "SAVED" : "PENDING"), Text("NOTE:" + $note), Text($cancelled ? "CANCELLED" : "OPEN")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("empty required date should not submit")
		}
		if !hasText(tt, "This field is required") {
			t.Fatalf("expected required error text, got %q", texts(tt))
		}
		info, ok := tt.AccessByRole(ui.RolePopUpButton, "Target date, required")
		if !ok || !info.Invalid {
			t.Fatalf("expected required date trigger invalid, got ok=%v invalid=%v", ok, info.Invalid)
		}

		clickFirst(t, tt, "Note")
		clickFirst(t, tt, "Cancel")
		if !hasText(tt, "NOTE:edited") || !hasText(tt, "CANCELLED") {
			t.Fatalf("unrelated edit and cancel should remain working, got %q", texts(tt))
		}

		clickFirst(t, tt, "Target date, required")
		clickFirst(t, tt, "May 14, 2026")
		if hasText(tt, "This field is required") {
			t.Fatalf("expected required error to clear after picking valid date, got %q", texts(tt))
		}

		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected form to submit after choosing valid date, got %q", texts(tt))
		}
	})

	t.Run("required non-empty invalid string cannot bypass submit", func(t *testing.T) {
		view := statementView(t,
			`$due = "not-a-date"`,
			`$saved = false`,
			`$note = "init"`,
			`$cancelled = false`,
			`root = Form([DatePicker($due, "Target date", "2026-05-01", "2026-05-31", {required: true}), Button("Save", @Submit(@Set($saved, true))), Button("Note", @Set($note, "edited")), Button("Cancel", @Set($cancelled, true)), Text($saved ? "SAVED" : "PENDING"), Text("NOTE:" + $note), Text($cancelled ? "CANCELLED" : "OPEN")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		if !hasText(tt, "Choose date") || hasText(tt, "not-a-date") {
			t.Fatalf("invalid raw string should display placeholder, got %q", texts(tt))
		}

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("invalid non-empty date must not bypass explicit @Submit")
		}
		if !hasText(tt, "Choose a valid date") {
			t.Fatalf("expected visible invalid date error, got %q", texts(tt))
		}
		info, ok := tt.AccessByRole(ui.RolePopUpButton, "Target date, required")
		if !ok || !info.Invalid {
			t.Fatalf("expected trigger invalid, got ok=%v invalid=%v", ok, info.Invalid)
		}

		clickFirst(t, tt, "Note")
		clickFirst(t, tt, "Cancel")
		if !hasText(tt, "NOTE:edited") || !hasText(tt, "CANCELLED") {
			t.Fatalf("unrelated edit and cancel should remain working, got %q", texts(tt))
		}

		clickFirst(t, tt, "Target date, required")
		clickFirst(t, tt, "May 15, 2026")
		if hasText(tt, "Choose a valid date") {
			t.Fatalf("expected invalid date error to clear after fix, got %q", texts(tt))
		}

		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected submit to succeed after fixing invalid date, got %q", texts(tt))
		}
	})

	t.Run("optional non-empty invalid calendar day blocked on submit", func(t *testing.T) {
		view := statementView(t,
			`$due = "2026-02-30"`,
			`$saved = false`,
			`root = Form([DatePicker($due, "Optional date", "2026-05-01", "2026-05-31"), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("optional non-empty invalid date must not submit")
		}
		if !hasText(tt, "Choose a valid date") {
			t.Fatalf("expected visible invalid date error, got %q", texts(tt))
		}

		clickFirst(t, tt, "Optional date")
		clickFirst(t, tt, "May 12, 2026")
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected submit to succeed after picking valid date, got %q", texts(tt))
		}
		checkReactiveClean(t, tt)
	})

	t.Run("whitespace and non-string bound values cannot bypass submit", func(t *testing.T) {
		view := statementView(t,
			`$ws = "   "`,
			`$num = 20260515`,
			`$saved = false`,
			`root = Form([DatePicker($ws, "Space date", "2026-05-01", "2026-05-31", {required: true}), DatePicker($num, "Numeric date", "2026-05-01", "2026-05-31"), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("whitespace/non-string dates must not submit")
		}
		wsInfo, ok1 := tt.AccessByRole(ui.RolePopUpButton, "Space date, required")
		numInfo, ok2 := tt.AccessByRole(ui.RolePopUpButton, "Numeric date")
		if !ok1 || !ok2 || !wsInfo.Invalid || !numInfo.Invalid {
			t.Fatalf("expected both invalid triggers, got ws=%v num=%v", wsInfo.Invalid, numInfo.Invalid)
		}

		clickFirst(t, tt, "Space date, required")
		clickFirst(t, tt, "May 14, 2026")
		clickFirst(t, tt, "Numeric date")
		clickFirst(t, tt, "May 16, 2026")
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected submit after fixing both fields, got %q", texts(tt))
		}
		checkReactiveClean(t, tt)
	})
}

func TestDatePickerSubmitRejectsOutOfRangeBoundDate(t *testing.T) {
	t.Run("bound date below min without rules", func(t *testing.T) {
		view := statementView(t,
			`$due = "2026-05-04"`,
			`$saved = false`,
			`$cancelled = false`,
			`root = Form([DatePicker($due, "Window date", "2026-05-10", "2026-05-20"), Button("Save", @Submit(@Set($saved, true))), Button("Cancel", @Set($cancelled, true)), Text($saved ? "SAVED" : "PENDING"), Text($cancelled ? "CANCELLED" : "OPEN")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("bound date below min must not submit")
		}
		if !hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected min range error, got %q", texts(tt))
		}
		info, ok := tt.AccessByRole(ui.RolePopUpButton, "Window date")
		if !ok || !info.Invalid {
			t.Fatalf("expected out-of-range trigger invalid, got ok=%v invalid=%v", ok, info.Invalid)
		}

		clickFirst(t, tt, "Cancel")
		if !hasText(tt, "CANCELLED") {
			t.Fatalf("cancel should still work while date is out of range")
		}

		clickFirst(t, tt, "Window date")
		clickFirst(t, tt, "May 15, 2026")
		if hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected range error to clear after picking valid date, got %q", texts(tt))
		}
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected submit to succeed after fixing range, got %q", texts(tt))
		}
	})

	t.Run("dynamic min shift invalidates previously valid bound date", func(t *testing.T) {
		view := statementView(t,
			`$floor = "2026-05-05"`,
			`$due = "2026-05-12"`,
			`$saved = false`,
			`root = Form([DatePicker($due, "End date", $floor, "2026-05-25", {required: true}), Button("Raise floor", @Set($floor, "2026-05-18")), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Raise floor")
		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("date below updated dynamic min must not submit")
		}
		if !hasText(tt, "Choose May 18, 2026 or later") {
			t.Fatalf("expected dynamic min range error, got %q", texts(tt))
		}

		clickFirst(t, tt, "End date, required")
		clickFirst(t, tt, "May 20, 2026")
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected submit to succeed after updating date inside dynamic range, got %q", texts(tt))
		}
	})

	t.Run("invalid min ignored while valid max enforced", func(t *testing.T) {
		view := statementView(t,
			`$due = "2026-05-25"`,
			`$saved = false`,
			`root = Form([DatePicker($due, "Capped date", "invalid-min", "2026-05-20"), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if hasText(tt, "SAVED") {
			t.Fatalf("date above valid max must not submit")
		}
		if !hasText(tt, "Choose May 20, 2026 or earlier") {
			t.Fatalf("expected max range error, got %q", texts(tt))
		}

		clickFirst(t, tt, "Capped date")
		clickFirst(t, tt, "May 12, 2026")
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected valid date under max with bogus min to submit, got %q", texts(tt))
		}
	})
}

func TestDatePickerResetClearsErrorsAndRangeHintsForTargetOnly(t *testing.T) {
	t.Run("reset unchanged value clears submit error without clearing sibling", func(t *testing.T) {
		view := statementView(t,
			`$d1 = ""`,
			`$d2 = ""`,
			`$saved = false`,
			`root = Form([DatePicker($d1, "First date", "", "", {required: true}), DatePicker($d2, "Second date", "", "", {required: true}), Button("Save", @Submit(@Set($saved, true))), Button("Reset first", @Reset($d1)), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		first, ok1 := tt.AccessByRole(ui.RolePopUpButton, "First date, required")
		second, ok2 := tt.AccessByRole(ui.RolePopUpButton, "Second date, required")
		if !ok1 || !ok2 || !first.Invalid || !second.Invalid {
			t.Fatalf("expected both triggers invalid after submit, got first=%v second=%v", first.Invalid, second.Invalid)
		}

		clickFirst(t, tt, "Reset first")
		first, _ = tt.AccessByRole(ui.RolePopUpButton, "First date, required")
		second, _ = tt.AccessByRole(ui.RolePopUpButton, "Second date, required")
		if first.Invalid {
			t.Fatalf("expected First date error cleared after @Reset even though value did not change")
		}
		if !second.Invalid {
			t.Fatalf("expected Second date error preserved when resetting First date")
		}
	})

	t.Run("reset unchanged value clears range hint without clearing sibling range hint", func(t *testing.T) {
		view := statementView(t,
			`$d1 = "2026-05-15"`,
			`$d2 = "2026-05-15"`,
			`root = Form([DatePicker($d1, "First date", "2026-05-10", "2026-05-20"), DatePicker($d2, "Second date", "2026-05-10", "2026-05-20"), Button("Reset first", @Reset($d1))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "First date")
		clickFirst(t, tt, "May 5, 2026")
		if !hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected first range hint, got %q", texts(tt))
		}

		clickFirst(t, tt, "Second date")
		clickFirst(t, tt, "May 25, 2026")
		if !hasText(tt, "Choose May 20, 2026 or earlier") {
			t.Fatalf("expected second range hint, got %q", texts(tt))
		}

		clickFirst(t, tt, "Reset first")
		if hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected first range hint cleared after @Reset even when value unchanged, got %q", texts(tt))
		}
		if !hasText(tt, "Choose May 20, 2026 or earlier") {
			t.Fatalf("expected second range hint preserved after resetting first field, got %q", texts(tt))
		}
		first, _ := tt.AccessByRole(ui.RolePopUpButton, "First date")
		second, _ := tt.AccessByRole(ui.RolePopUpButton, "Second date")
		if first.Invalid {
			t.Fatalf("expected first trigger valid after reset")
		}
		if !second.Invalid {
			t.Fatalf("expected second trigger still invalid after resetting first")
		}
		checkReactiveClean(t, tt)
	})

	t.Run("reset unchanged value clears range hint inside static list item", func(t *testing.T) {
		view := statementView(t,
			`$d1 = "2026-05-15"`,
			`$d2 = "2026-05-15"`,
			`root = Form([List([ListItem("One", "", "", [DatePicker($d1, "List first", "2026-05-10", "2026-05-20")]), ListItem("Two", "", "", [DatePicker($d2, "List second", "2026-05-10", "2026-05-20")])]), Button("Reset first", @Reset($d1))])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "List first")
		clickFirst(t, tt, "May 5, 2026")
		clickFirst(t, tt, "List second")
		clickFirst(t, tt, "May 25, 2026")
		if !hasText(tt, "Choose May 10, 2026 or later") || !hasText(tt, "Choose May 20, 2026 or earlier") {
			t.Fatalf("expected both range hints, got %q", texts(tt))
		}

		clickFirst(t, tt, "Reset first")
		if hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected first static-list range hint cleared after @Reset, got %q", texts(tt))
		}
		if !hasText(tt, "Choose May 20, 2026 or earlier") {
			t.Fatalf("expected second static-list range hint preserved, got %q", texts(tt))
		}
		checkReactiveClean(t, tt)
	})

	t.Run("resubmit supersedes stale range hint and valid submit clears stale range hint", func(t *testing.T) {
		view := statementView(t,
			`$due = ""`,
			`$saved = false`,
			`root = Form([DatePicker($due, "Target date", "2026-05-10", "2026-05-20", {required: true}), Button("Save", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save")
		if !hasText(tt, "This field is required") {
			t.Fatalf("expected required error, got %q", texts(tt))
		}
		clickFirst(t, tt, "Target date, required")
		clickFirst(t, tt, "May 5, 2026")
		if !hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected range hint, got %q", texts(tt))
		}
		clickFirst(t, tt, "Save")
		if hasText(tt, "Choose May 10, 2026 or later") || !hasText(tt, "This field is required") {
			t.Fatalf("expected resubmit to show required error instead of stale range hint, got %q", texts(tt))
		}

		clickFirst(t, tt, "Target date, required")
		clickFirst(t, tt, "May 15, 2026")
		clickFirst(t, tt, "Target date, required")
		clickFirst(t, tt, "May 5, 2026")
		if !hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected range hint after rejected out-of-range click, got %q", texts(tt))
		}
		clickFirst(t, tt, "Save")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected valid bound date to submit, got %q", texts(tt))
		}
		if hasText(tt, "Choose May 10, 2026 or later") {
			t.Fatalf("expected stale range hint cleared on valid submit, got %q", texts(tt))
		}
		checkReactiveClean(t, tt)
	})
}

func sharedChainStatements(leaf string, levels int) []string {
	stmts := make([]string, 0, levels+1)
	stmts = append(stmts, "n0 = "+leaf)
	for i := 1; i <= levels; i++ {
		stmts = append(stmts, fmt.Sprintf("n%d = Col([n%d, n%d])", i, i-1, i-1))
	}
	return stmts
}

func TestFormValidationBoundariesWithRealControls(t *testing.T) {
	t.Run("rule-free form submits normally", func(t *testing.T) {
		view := statementView(t,
			`$memo = ""`,
			`$saved = false`,
			`root = Form([Input($memo, "Memo"), Button("Submit", @Submit(@Set($saved, true))), Text($saved ? "SAVED" : "PENDING")])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Submit")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected legitimate rule-free form to submit, got %q", texts(tt))
		}
	})

	t.Run("shared field-free decorative DAG inside form still validates required field", func(t *testing.T) {
		stmts := []string{
			`$code = ""`,
			`$saved = false`,
		}
		stmts = append(stmts, sharedChainStatements(`Text("decor")`, 14)...)
		stmts = append(stmts,
			`root = Form([Input($code, "Code", "text", "", {required: true}), Button("Submit", @Submit(@Set($saved, true))), Button("Fill", @Set($code, "OK")), Text($saved ? "SAVED" : "PENDING"), n14])`,
		)
		view := statementView(t, stmts...)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Submit")
		if hasText(tt, "SAVED") {
			t.Fatalf("required field should block submit even with shared decorative subtree")
		}
		if !hasText(tt, "This field is required") {
			t.Fatalf("expected required error, got %q", texts(tt))
		}

		clickFirst(t, tt, "Fill")
		clickFirst(t, tt, "Submit")
		if !hasText(tt, "SAVED") {
			t.Fatalf("expected form to submit after filling required field, got %q", texts(tt))
		}
	})

	t.Run("over-budget shared field DAG aborts explicit submit conservatively while ordinary edit works", func(t *testing.T) {
		stmts := []string{
			`$val = "filled"`,
			`$saved = false`,
			`$other = "before"`,
		}
		stmts = append(stmts, sharedChainStatements(`Input($val, "Item", "text", "", {required: true})`, 14)...)
		stmts = append(stmts,
			`root = Form([Button("Submit", @Submit(@Set($saved, true))), Button("Edit", @Set($other, "after")), Text($saved ? "SAVED" : "PENDING"), Text("OTHER:" + $other), n14])`,
		)
		view := statementView(t, stmts...)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Edit")
		if !hasText(tt, "OTHER:after") {
			t.Fatalf("ordinary edit should still work in large form, got %q", texts(tt))
		}

		start := time.Now()
		clickFirst(t, tt, "Submit")
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("over-budget submit took too long: %v", elapsed)
		}
		if hasText(tt, "SAVED") {
			t.Fatalf("explicit @Submit must conservatively abort when form verification exceeds budget")
		}
		if texts(tt) == "" {
			t.Fatalf("expected rendered content")
		}
	})

	t.Run("nested forms and conditional form swap preserve distinct scopes", func(t *testing.T) {
		view := statementView(t,
			`$step = 1`,
			`$outer = "ready"`,
			`$inner = ""`,
			`$innerSaved = false`,
			`$due = ""`,
			`$done = false`,
			`fInner = Form([Input($inner, "Inner field", "text", "", {required: true}), Button("Save inner", @Submit(@Set($innerSaved, true)))])`,
			`fStep1 = Form([Input($outer, "Outer field", "text", "", {required: true}), fInner, Button("Next step", @Submit(@Set($step, 2)))])`,
			`fStep2 = Form([DatePicker($due, "Step two date", "2026-05-10", "2026-05-20", {required: true}), Button("Finish", @Submit(@Set($done, true)))])`,
			`root = Col([$step == 1 ? fStep1 : fStep2, Text($innerSaved ? "INNER_SAVED" : "INNER_PENDING"), Text($done ? "DONE" : "STEP" + $step)])`,
		)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Save inner")
		if hasText(tt, "INNER_SAVED") || !hasText(tt, "This field is required") {
			t.Fatalf("inner form submit should validate only inner form, got %q", texts(tt))
		}

		clickFirst(t, tt, "Next step")
		if !hasText(tt, "STEP2") {
			t.Fatalf("outer form submit should ignore nested inner form and advance to step 2, got %q", texts(tt))
		}

		clickFirst(t, tt, "Finish")
		if hasText(tt, "DONE") || !hasText(tt, "This field is required") {
			t.Fatalf("swapped form at same path must validate its own fields, got %q", texts(tt))
		}

		clickFirst(t, tt, "Step two date, required")
		clickFirst(t, tt, "May 16, 2026")
		clickFirst(t, tt, "Finish")
		if !hasText(tt, "DONE") {
			t.Fatalf("swapped form should submit after fixing date, got %q", texts(tt))
		}
		checkReactiveClean(t, tt)
	})

	t.Run("no-form view with shared DAG supports ordinary edits", func(t *testing.T) {
		stmts := []string{`$count = 0`}
		stmts = append(stmts, sharedChainStatements(`Text("plain")`, 14)...)
		stmts = append(stmts, `root = Col([Button("Increment", @Set($count, $count + 1)), Text("COUNT:" + $count), n14])`)
		view := statementView(t, stmts...)
		tt, _ := shown(t, view, 640, nil)

		clickFirst(t, tt, "Increment")
		clickFirst(t, tt, "Increment")
		if !hasText(tt, "COUNT:2") {
			t.Fatalf("expected ordinary edits in no-form view to work, got %q", texts(tt))
		}
	})
}
