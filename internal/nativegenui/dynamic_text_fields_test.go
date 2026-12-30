package nativegenui_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func textFieldInfo(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, name)
	if !ok {
		var names []string
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleTextField {
				names = append(names, a.Name)
			}
		}
		t.Fatalf("missing text field %q; got fields %q, texts %q", name, names, texts(tt))
	}
	return info
}

func focusTextField(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	info := textFieldInfo(t, tt, name)
	tt.ClickAt(info.Bounds.Center())
}

func assertDynamicFieldReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("unexpected owned signal writes: %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
}

func TestDynamicInputMetadataAndContinuousEdit(t *testing.T) {
	t.Run("conditional metadata on same binding", func(t *testing.T) {
		view := statementView(t,
			`$mode = "a"`,
			`$val = ""`,
			`$saved = ""`,
			`label = $mode == "a" ? "Primary label" : ($mode == "b" ? "Alternate label" : "")`,
			`hint = $mode == "a" ? "Hint A" : ($mode == "b" ? "Hint B" : "Fallback hint")`,
			`rules = $mode == "b" ? {required: false} : {required: true}`,
			`root = Col([Form([Input($val, label, "text", hint, rules), Button("Submit", @Submit(@Set($saved, $val)))]), Button("ModeB", @Set($mode, "b")), Button("ModeC", @Set($mode, "c")), Text("saved:" + $saved), Text("val:" + $val)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		got := tt.Texts()
		if !slices.Contains(got, "Primary label") || !slices.Contains(got, "*") {
			t.Fatalf("expected Primary label and *, got %q", texts(tt))
		}
		info := textFieldInfo(t, tt, "Primary label, required")
		if info.Placeholder != "Hint A" {
			t.Fatalf("placeholder = %q, want Hint A", info.Placeholder)
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("expected required validation error, got %q", texts(tt))
		}

		if err := tt.Click("ModeB"); err != nil {
			t.Fatal(err)
		}
		got = tt.Texts()
		if !slices.Contains(got, "Alternate label") || slices.Contains(got, "Primary label") || slices.Contains(got, "*") {
			t.Fatalf("unexpected labels in mode b: %q", texts(tt))
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("relaxed rules in mode b should clear stale error immediately, got %q", texts(tt))
		}
		info = textFieldInfo(t, tt, "Alternate label")
		if info.Placeholder != "Hint B" {
			t.Fatalf("placeholder = %q, want Hint B", info.Placeholder)
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("mode b should not require field, got %q", texts(tt))
		}

		if err := tt.Click("ModeC"); err != nil {
			t.Fatal(err)
		}
		got = tt.Texts()
		if slices.Contains(got, "Alternate label") || slices.Contains(got, "*") {
			t.Fatalf("empty label should hide label row and *, got %q", texts(tt))
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("stale error should not resurrect in mode c, got %q", texts(tt))
		}
		info = textFieldInfo(t, tt, "Fallback hint, required")
		if info.Placeholder != "Fallback hint" {
			t.Fatalf("placeholder = %q, want Fallback hint", info.Placeholder)
		}

		focusTextField(t, tt, "Fallback hint, required")
		tt.Type("ok")
		if !slices.Contains(tt.Texts(), "val:ok") {
			t.Fatalf("expected bound value ok, got %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})

	t.Run("live input-dependent label and numeric intermediate state", func(t *testing.T) {
		view := statementView(t,
			`$text = ""`,
			`$num = 10`,
			`tLabel = $text == "" ? "Draft" : "Draft (" + $text + ")"`,
			`nLabel = $num >= 100 ? "High: " + $num : "Low: " + $num`,
			`root = Col([Input($text, tLabel, "text", "Write"), Input($num, nLabel, "number", "0"), Text("out:" + $text + "|" + $num)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		focusTextField(t, tt, "Draft")
		tt.Type("ac")
		tt.Key(0, ui.KeyLeft)
		madeBefore := tt.Stats().Made
		tt.Type("b")
		if got := tt.Stats().Made; got != madeBefore {
			t.Fatalf("expected zero nodes rebuilt during live-label typing, got +%d", got-madeBefore)
		}
		info := textFieldInfo(t, tt, "Draft (abc)")
		if !info.Focused || info.Value != "abc" {
			t.Fatalf("text field after mid-string insert = %+v, want focused value abc", info)
		}
		if !slices.Contains(tt.Texts(), "Draft (abc)") {
			t.Fatalf("expected visible live label Draft (abc), got %q", texts(tt))
		}

		focusTextField(t, tt, "Low: 10")
		tt.Command("selectAll")
		madeBefore = tt.Stats().Made
		tt.Type("120.")
		if got := tt.Stats().Made; got != madeBefore {
			t.Fatalf("expected zero nodes rebuilt during numeric intermediate typing, got +%d", got-madeBefore)
		}
		info = textFieldInfo(t, tt, "High: 120")
		if !info.Focused || info.Value != "120." {
			t.Fatalf("numeric field after 120. = %+v, want focused value 120.", info)
		}
		tt.Type("5")
		info = textFieldInfo(t, tt, "High: 120.5")
		if !info.Focused || info.Value != "120.5" {
			t.Fatalf("numeric field after 5 = %+v, want focused value 120.5", info)
		}

		tt.Command("selectAll")
		tt.Type("-")
		info = textFieldInfo(t, tt, "High: 120.5")
		if !info.Focused || info.Value != "-" {
			t.Fatalf("numeric field after - = %+v, want focused value -", info)
		}
		tt.Type("7")
		info = textFieldInfo(t, tt, "Low: -7")
		if !info.Focused || info.Value != "-7" {
			t.Fatalf("numeric field after 7 = %+v, want focused value -7", info)
		}
		tt.Type(".")
		tt.ClickAt(ui.Point{X: 1, Y: 1})
		info = textFieldInfo(t, tt, "Low: -7")
		if info.Value != "-7" {
			t.Fatalf("numeric field after blur = %q, want -7", info.Value)
		}
		assertDynamicFieldReactiveClean(t, tt)
	})
}

func TestDynamicTextAreaMetadataRowsAndContinuousEdit(t *testing.T) {
	view := statementView(t,
		`$mode = "compact"`,
		`$body = ""`,
		`$live = ""`,
		`$saved = ""`,
		`label = $mode == "compact" ? "Brief" : "Details"`,
		`hint = $mode == "compact" ? "Short note" : "Full note"`,
		`rows = $mode == "compact" ? 3 : 8`,
		`rules = $mode == "compact" ? {required: false} : {required: true}`,
		`liveRows = $live == "grow" ? 8 : 3`,
		`root = Col([Form([TextArea($body, label, hint, rows, rules), Button("Submit", @Submit(@Set($saved, $body)))]), TextArea($live, "Live: " + $live, "Type grow", liveRows), Button("Toggle", @Set($mode, $mode == "compact" ? "expanded" : "compact")), Text("body:" + $body), Text("live:" + $live)])`,
	)
	tt, _ := shown(t, view, 640, nil)
	t.Cleanup(tt.Close)

	compact := textFieldInfo(t, tt, "Brief")
	if !compact.Multiline || compact.Placeholder != "Short note" {
		t.Fatalf("unexpected compact textarea info: %+v", compact)
	}
	if slices.Contains(tt.Texts(), "*") {
		t.Fatalf("compact mode should not show *, got %q", texts(tt))
	}

	if err := tt.Click("Toggle"); err != nil {
		t.Fatal(err)
	}
	got := tt.Texts()
	if !slices.Contains(got, "Details") || slices.Contains(got, "Brief") || !slices.Contains(got, "*") {
		t.Fatalf("unexpected labels in expanded mode: %q", texts(tt))
	}
	expanded := textFieldInfo(t, tt, "Details, required")
	if expanded.Placeholder != "Full note" {
		t.Fatalf("placeholder = %q, want Full note", expanded.Placeholder)
	}
	if expanded.Bounds.H <= compact.Bounds.H+40 {
		t.Fatalf("expanded height %v did not grow substantially over compact height %v", expanded.Bounds.H, compact.Bounds.H)
	}
	if err := tt.Click("Submit"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(texts(tt), "This field is required") {
		t.Fatalf("expected required error in expanded mode, got %q", texts(tt))
	}

	focusTextField(t, tt, "Details, required")
	lines := strings.Join([]string{"L1", "L2", "L3", "L4", "L5", "L6", "L7", "L8"}, "\n")
	tt.Type(lines)
	visibleLines := func(name string) int {
		for _, n := range tt.Access().Nodes {
			if n.Role == ui.RoleTextField && n.Label == name {
				return len(n.LineBoxes)
			}
		}
		t.Fatalf("missing access node %q", name)
		return 0
	}
	expandedLines := visibleLines("Details, required")
	if err := tt.Click("Toggle"); err != nil {
		t.Fatal(err)
	}
	compactAgain := textFieldInfo(t, tt, "Brief")
	if compactAgain.Bounds.H >= expanded.Bounds.H-40 {
		t.Fatalf("height did not shrink back: compactAgain=%v expanded=%v", compactAgain.Bounds.H, expanded.Bounds.H)
	}
	compactLines := visibleLines("Brief")
	if expandedLines <= compactLines {
		t.Fatalf("usable visible lines did not increase with rows: expanded=%d compact=%d", expandedLines, compactLines)
	}
	if !slices.Contains(tt.Texts(), "body:"+lines) {
		t.Fatalf("bound textarea body mismatch in %q", texts(tt))
	}

	liveBefore := textFieldInfo(t, tt, "Live: ")
	focusTextField(t, tt, "Live: ")
	tt.Type("grow")
	liveGrown := textFieldInfo(t, tt, "Live: grow")
	if !liveGrown.Focused || liveGrown.Bounds.H <= liveBefore.Bounds.H+40 {
		t.Fatalf("live rows growth failed: focused=%v beforeH=%v afterH=%v", liveGrown.Focused, liveBefore.Bounds.H, liveGrown.Bounds.H)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Type("!")
	liveAfter := textFieldInfo(t, tt, "Live: gro!w")
	if !liveAfter.Focused || liveAfter.Value != "gro!w" {
		t.Fatalf("continuous editing broken across live rows change: %+v", liveAfter)
	}
	assertDynamicFieldReactiveClean(t, tt)
}

func TestFieldSwitchResetsStagedEditWithoutOwnedWrites(t *testing.T) {
	t.Run("binding type and control kind switches while focused", func(t *testing.T) {
		view := statementView(t,
			`$mode = "numA"`,
			`$a = 10`,
			`$b = 20`,
			`slot = $mode == "numA" ? Input($a, "Alpha", "number") : ($mode == "numB" ? Input($b, "Beta", "number") : ($mode == "txtB" ? Input($b, "BetaText", "text") : TextArea($b, "BetaArea", "Notes", 5)))`,
			`root = Col([slot, Button("ToNumB", @Set($mode, "numB")), Button("ToTxtB", @Set($mode, "txtB")), Button("ToArea", @Set($mode, "area")), Button("BumpB", @Set($b, 99)), Text("state:" + $a + "|" + $b)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		focusTextField(t, tt, "Alpha")
		tt.Command("selectAll")
		tt.Type("abc")
		if got := textFieldInfo(t, tt, "Alpha").Value; got != "abc" {
			t.Fatalf("expected staged invalid numeric abc, got %q", got)
		}

		if !tt.AccessPress("ToNumB", false) {
			t.Fatal("failed to press ToNumB")
		}
		beta := textFieldInfo(t, tt, "Beta")
		if beta.Value != "20" {
			t.Fatalf("switched field reused stale staged value: got %q, want 20", beta.Value)
		}
		if !tt.AccessPress("BumpB", false) {
			t.Fatal("failed to press BumpB")
		}
		if got := textFieldInfo(t, tt, "Beta").Value; got != "99" {
			t.Fatalf("switched numeric field did not track external update (editing stuck?): got %q, want 99", got)
		}

		focusTextField(t, tt, "Beta")
		tt.Command("selectAll")
		tt.Type("bad")
		if !tt.AccessPress("ToTxtB", false) {
			t.Fatal("failed to press ToTxtB")
		}
		if got := textFieldInfo(t, tt, "BetaText").Value; got != "99" {
			t.Fatalf("number->text switch reused staged value: got %q, want 99", got)
		}

		focusTextField(t, tt, "BetaText")
		tt.Type("-x")
		if !tt.AccessPress("ToArea", false) {
			t.Fatal("failed to press ToArea")
		}
		area := textFieldInfo(t, tt, "BetaArea")
		if !area.Multiline || area.Value != "99-x" {
			t.Fatalf("input->textarea switch unexpected state: %+v", area)
		}
		if !tt.AccessPress("BumpB", false) {
			t.Fatal("failed to press BumpB for textarea")
		}
		if got := textFieldInfo(t, tt, "BetaArea").Value; got != "99" {
			t.Fatalf("textarea did not track external update: got %q, want 99", got)
		}
		if !slices.Contains(tt.Texts(), "state:10|99") {
			t.Fatalf("expected $a untouched at 10 and $b at 99, got %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})

	t.Run("onchange triggered switch and unbound field switch", func(t *testing.T) {
		view := statementView(t,
			`$a = ""`,
			`$b = "ready"`,
			`$tab = "u1"`,
			`$show = true`,
			`$n = 10`,
			`$ta = "first"`,
			`$tb = "second"`,
			`$tmode = "a"`,
			`namedUnbound = Input("seed", $tab == "u1" ? "Named A" : "Named B", "text", $tab == "u1" ? "PH1" : "PH2")`,
			`root = Col([$a == "go" ? Input($b, "Step B") : Input($a, "Step A"), $tab == "u1" ? Input("init1", "First") : Input("init2", "Second"), namedUnbound, $show ? Input($n, "Hideable", "number") : Text("hidden"), $tmode == "a" ? TextArea($ta, "Area A", "", 3) : TextArea($tb, "Area B", "", 5), Button("ToU2", @Set($tab, "u2")), Button("ToggleShow", @Set($show, !$show)), Button("ToAreaB", @Set($tmode, "b"))])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		focusTextField(t, tt, "Step A")
		tt.Type("go")
		if got := textFieldInfo(t, tt, "Step B").Value; got != "ready" {
			t.Fatalf("onchange-triggered switch reused old value: got %q, want ready", got)
		}

		focusTextField(t, tt, "Named A")
		tt.Type("-keep")
		focusTextField(t, tt, "First")
		tt.Type("-mod")
		if err := tt.Click("ToU2"); err != nil {
			t.Fatal(err)
		}
		if got := textFieldInfo(t, tt, "Second").Value; got != "init2" {
			t.Fatalf("unbound field switch reused old value: got %q, want init2", got)
		}
		namedAfter := textFieldInfo(t, tt, "Named B")
		if namedAfter.Value != "seed-keep" || namedAfter.Placeholder != "PH2" {
			t.Fatalf("statement-bound unbound field after label toggle = %+v, want value seed-keep placeholder PH2", namedAfter)
		}

		focusTextField(t, tt, "Hideable")
		tt.Command("selectAll")
		tt.Type("bad")
		if !tt.AccessPress("ToggleShow", false) || !tt.AccessPress("ToggleShow", false) {
			t.Fatal("failed to toggle hideable field")
		}
		if got := textFieldInfo(t, tt, "Hideable").Value; got != "10" {
			t.Fatalf("remounted numeric field reused stale staged value: got %q, want 10", got)
		}

		if err := tt.Click("ToAreaB"); err != nil {
			t.Fatal(err)
		}
		if got := textFieldInfo(t, tt, "Area B").Value; got != "second" {
			t.Fatalf("textarea switch after blur = %q, want second", got)
		}
		assertDynamicFieldReactiveClean(t, tt)
	})
}

func TestListStaticInputPreservesEditingAndResetsOnSwitch(t *testing.T) {
	view := statementView(t,
		`$mode = "a"`,
		`$num = 10`,
		`$other = 50`,
		`row = $mode == "a" ? Input($num, "Row Num", "number") : Input($other, "Row Other", "number")`,
		`root = Col([List([ListItem("Entry", "", "", [row])]), Button("Switch", @Set($mode, "b")), Text("vals:" + $num + "|" + $other)])`,
	)
	tt, _ := shown(t, view, 640, nil)
	t.Cleanup(tt.Close)

	focusTextField(t, tt, "Row Num")
	tt.Command("selectAll")
	tt.Type("12.")
	info := textFieldInfo(t, tt, "Row Num")
	if !info.Focused || info.Value != "12." {
		t.Fatalf("static list input lost focus or intermediate state: %+v", info)
	}
	tt.Type("5")
	info = textFieldInfo(t, tt, "Row Num")
	if !info.Focused || info.Value != "12.5" {
		t.Fatalf("static list input after 5 = %+v, want focused 12.5", info)
	}

	tt.Command("selectAll")
	tt.Type("abc")
	if !tt.AccessPress("Switch", false) {
		t.Fatal("failed to press Switch")
	}
	other := textFieldInfo(t, tt, "Row Other")
	if other.Value != "50" {
		t.Fatalf("static list field switch reused staged value: got %q, want 50", other.Value)
	}
	assertDynamicFieldReactiveClean(t, tt)
}

func TestConditionalFormErrorContract(t *testing.T) {
	t.Run("hidden field does not block or leak and restores under current rules", func(t *testing.T) {
		view := statementView(t,
			`$step = "a"`,
			`$a = ""`,
			`$b = "ready"`,
			`$strict = true`,
			`$done = 0`,
			`rulesA = $strict ? {required: true, minLength: 5} : {required: true, minLength: 3}`,
			`root = Col([Form([$step == "a" ? Input($a, "Field A", "text", "", rulesA) : Input($b, "Field B", "text", "", {required: true}), Button("Submit", @Submit(@Set($done, $done + 1)))]), Button("ToB", @Set($step, "b")), Button("ToA", @Set($step, "a")), Button("Min3", @Set($strict, false)), Text("done:" + $done)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("step a submit should fail with required error, got %q", texts(tt))
		}

		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("hidden field a error leaked onto field b: %q", texts(tt))
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "done:1") {
			t.Fatalf("hidden field a blocked valid step b submit: %q", texts(tt))
		}

		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("field a should re-present its error on return, got %q", texts(tt))
		}

		focusTextField(t, tt, "Field A, required")
		tt.Type("ab")
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("editing field a should clear prior error, got %q", texts(tt))
		}
		tt.ClickAt(ui.Point{X: 1, Y: 1})
		if !strings.Contains(texts(tt), "Must be at least 5 characters") {
			t.Fatalf("blur should report minLength 5 error, got %q", texts(tt))
		}

		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "done:2") {
			t.Fatalf("step b submit after field a blur should succeed, got %q", texts(tt))
		}
		if err := tt.Click("Min3"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "Must be at least 3 characters") || strings.Contains(texts(tt), "Must be at least 5 characters") {
			t.Fatalf("returning field a should evaluate current rules (minLength 3), got %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})

	t.Run("stale errors do not resurrect after set reset external edit or rule relaxation", func(t *testing.T) {
		view := statementView(t,
			`$step = "a"`,
			`$a = ""`,
			`$b = "ok"`,
			`$req = true`,
			`$done = 0`,
			`rulesA = $req ? {required: true} : {required: false}`,
			`root = Col([Form([$step == "a" ? Input($a, "Field A", "text", "", rulesA) : Input($b, "Field B", "text", "", {required: true}), Button("Submit", @Submit(@Set($done, $done + 1)))]), Input($a, "Mirror A"), Button("ToB", @Set($step, "b")), Button("ToA", @Set($step, "a")), Button("SetA", @Set($a, "fixed")), Button("EmptyA", @Set($a, "")), Button("ResetA", @Reset($a)), Button("Relax", @Set($req, false)), Button("Tighten", @Set($req, true))])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("expected initial error, got %q", texts(tt))
		}
		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("SetA"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("EmptyA"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("stale error resurrected after @Set value change: %q", texts(tt))
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("expected error before reset test, got %q", texts(tt))
		}
		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ResetA"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("stale error resurrected after @Reset: %q", texts(tt))
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		focusTextField(t, tt, "Mirror A")
		tt.Type("x")
		tt.Command("selectAll")
		tt.Key(0, ui.KeyBackspace)
		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("stale error resurrected after external control edit: %q", texts(tt))
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("expected error before rule relaxation test, got %q", texts(tt))
		}
		if err := tt.Click("Relax"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("error did not clear after rule relaxation: %q", texts(tt))
		}
		if err := tt.Click("Tighten"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("stale error resurrected after rules tightened back: %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})

	t.Run("binding type and kind switches isolate errors while metadata and sibling shifts preserve own error", func(t *testing.T) {
		view := statementView(t,
			`$mode = "txtA"`,
			`$banner = false`,
			`$labelVer = 0`,
			`$a = ""`,
			`$b = ""`,
			`$done = 0`,
			`slot = $mode == "txtA" ? Input($a, "Alpha " + $labelVer, "text", "", {required: true}) : ($mode == "txtB" ? Input($b, "Beta", "text", "", {required: true}) : ($mode == "numA" ? Input($a, "NumA", "number", "", {required: true}) : TextArea($a, "AreaA", "", 3, {required: true})))`,
			`root = Col([Form([$banner ? Text("Notice") : null, slot, Button("Submit", @Submit(@Set($done, $done + 1)))]), Button("BumpLabel", @Set($labelVer, $labelVer + 1)), Button("ToggleBanner", @Set($banner, !$banner)), Button("ToTxtB", @Set($mode, "txtB")), Button("ToNumA", @Set($mode, "numA")), Button("ToAreaA", @Set($mode, "areaA")), Button("ToTxtA", @Set($mode, "txtA"))])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("expected error on txtA, got %q", texts(tt))
		}

		if err := tt.Click("BumpLabel"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "Alpha 1") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("dynamic label update should keep error on same binding, got %q", texts(tt))
		}

		if err := tt.Click("ToggleBanner"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "Notice") || !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("sibling index shift should keep error on same binding, got %q", texts(tt))
		}

		for _, btn := range []string{"ToTxtB", "ToNumA", "ToAreaA"} {
			if err := tt.Click(btn); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(texts(tt), "This field is required") {
				t.Fatalf("old error leaked after %s: %q", btn, texts(tt))
			}
		}

		if err := tt.Click("ToTxtA"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(texts(tt), "This field is required") {
			t.Fatalf("txtA should restore its own error on return, got %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})

	t.Run("unbound literal change clears stale error and multi-control conditional form restores cleanly", func(t *testing.T) {
		view := statementView(t,
			`$step = "a"`,
			`$flag = true`,
			`$agree = false`,
			`$notes = ""`,
			`$day = "2026-05-01"`,
			`$minDay = "2026-06-01"`,
			`$other = "ok"`,
			`$done = 0`,
			`stepA = [Input($flag ? "a" : "ab", "Code", "text", "", {minLength: 5}), Checkbox($agree, "Agree", {required: true}), TextArea($notes, "Notes", "", 3, {required: true}), DatePicker($day, "Start", $minDay, "", {required: true})]`,
			`root = Col([Row([Button("ToB", @Set($step, "b")), Button("ToA", @Set($step, "a")), Button("FlipCode", @Set($flag, !$flag)), Button("MinMid", @Set($minDay, "2026-05-15")), Button("MinLow", @Set($minDay, "2026-01-01")), Button("MinHigh", @Set($minDay, "2026-06-01"))]), Form([$step == "a" ? stepA : Input($other, "Other", "text", "", {required: true}), Button("Submit", @Submit(@Set($done, $done + 1)))]), Text("done:" + $done)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		t.Cleanup(tt.Close)

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		got := texts(tt)
		if !strings.Contains(got, "Must be at least 5 characters") || !strings.Contains(got, "This field is required") || !strings.Contains(got, "Choose Jun 1, 2026 or later") {
			t.Fatalf("expected step a errors, got %q", got)
		}

		if err := tt.Click("FlipCode"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "Must be at least 5 characters") {
			t.Fatalf("unbound literal value change should clear error, got %q", texts(tt))
		}
		if err := tt.Click("FlipCode"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "Must be at least 5 characters") {
			t.Fatalf("unbound literal error should not resurrect, got %q", texts(tt))
		}

		if err := tt.Click("ToB"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "This field is required") || strings.Contains(texts(tt), "Choose Jun 1, 2026 or later") {
			t.Fatalf("step a errors leaked onto step b: %q", texts(tt))
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "done:1") {
			t.Fatalf("step b submit should succeed while step a hidden: %q", texts(tt))
		}

		if err := tt.Click("MinMid"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("ToA"); err != nil {
			t.Fatal(err)
		}
		got = texts(tt)
		if !strings.Contains(got, "This field is required") || !strings.Contains(got, "Choose May 15, 2026 or later") || strings.Contains(got, "Choose Jun 1, 2026 or later") {
			t.Fatalf("returning step a should present updated date range error and required errors, got %q", got)
		}

		if err := tt.Click("MinLow"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "Choose May 15, 2026 or later") {
			t.Fatalf("date error should clear once within min bound, got %q", texts(tt))
		}
		if err := tt.Click("MinHigh"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(texts(tt), "Choose Jun 1, 2026 or later") {
			t.Fatalf("date error should not resurrect when min bound tightens again, got %q", texts(tt))
		}
		assertDynamicFieldReactiveClean(t, tt)
	})
}
