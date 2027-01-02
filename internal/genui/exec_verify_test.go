package genui

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func runExecVerify(t *testing.T, stmts ...string) ([]DegradedProperty, ExecVerifyStats) {
	t.Helper()
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	prog := lib.Parse(strings.Join(stmts, "\n"))
	return VerifyProgramExecutionContext(context.Background(), prog)
}

func TestVerifyProgramExecutionDetectsRealRuntimeDefects(t *testing.T) {
	t.Run("hidden_tab_runtime_calculation_error", func(t *testing.T) {
		diags, stats := runExecVerify(t,
			`$tab = "summary"`,
			`rows = [{note: "ok"}, {note: null}]`,
			`panel = $tab == "summary" ? Text("Overview") : Text(@Count(@Where(rows, "r", @Lower(r.note) == "ok")))`,
			`root = Col([SegmentedControl($tab, ["summary", "details"]), panel])`,
		)
		if stats.ProbesRun == 0 {
			t.Fatalf("expected probes to run, got stats %+v", stats)
		}
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Component == "Runtime" && d.Property == "branch_error"
		})
		if !found {
			t.Fatalf("expected Runtime.branch_error on hidden tab crash, got %+v", diags)
		}
	})

	t.Run("initial_and_branch_corrupt_text_nan_infinity_and_pointer_leaks", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`badNan = Text("Ratio: " + ((1e308 * 10) - (1e308 * 10)))`,
			`badNanMod = Text("Mod: " + ((1e308 * 10) % 1))`,
			`badInf = Text("Rate: " + (1e308 * 10))`,
			`badPtr = Text("Leaked &{[foo 1]}")`,
			`root = Col([badNan, badNanMod, badInf, badPtr])`,
		)
		for _, stmt := range []string{"badNan", "badNanMod", "badInf", "badPtr"} {
			found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
				return d.Statement == stmt && d.Component == "Runtime" && d.Property == "corrupt_text"
			})
			if !found {
				t.Fatalf("missing Runtime.corrupt_text for %s in %+v", stmt, diags)
			}
		}

		props := openuilang.NewObject()
		props.Set("value", math.NaN())
		props.Set("max", math.Inf(1))
		snap := snapshotTree(&openuilang.Element{Type: "Slider", StatementID: "numEl", Props: props}, sourceCorruptLiterals{})
		if len(snap.corrupt) != 2 {
			t.Fatalf("expected 2 float64 NaN/Inf corrupt findings, got %+v", snap.corrupt)
		}
	})

	t.Run("branch_overflow_renders_infinity", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$scale = 1`,
			`calc = Text("Scaled: " + ($scale * 1e308))`,
			`root = Col([Select($scale, [1, 10]), calc])`,
		)
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Component == "Runtime" && d.Property == "corrupt_text" && strings.Contains(d.Message, "Infinity")
		})
		if !found {
			t.Fatalf("expected Runtime.corrupt_text for Infinity on branch, got %+v", diags)
		}
	})

	t.Run("dead_non_form_filter_and_toggle_detected", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$cat = "all"`,
			`$showAll = false`,
			`filterCtrl = Select($cat, ["all", "work", "home"])`,
			`checkCtrl = Checkbox($showAll, "Include archived")`,
			`root = Col([filterCtrl, checkCtrl, Text("Static content only")])`,
		)
		hasFilter := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "filterCtrl" && d.Component == "Runtime" && d.Property == "no_effect"
		})
		hasCheck := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "checkCtrl" && d.Component == "Runtime" && d.Property == "no_effect"
		})
		if !hasFilter || !hasCheck {
			t.Fatalf("expected Runtime.no_effect for dead filter and checkbox, got %+v", diags)
		}
	})

	t.Run("button_action_empty_and_action_branch_crash", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$tab = "a"`,
			`rows = [{v: null}]`,
			`emptyBtn = Button("Noop", Action([]))`,
			`crashBtn = Button("Crash", @Set($tab, "b"))`,
			`body = $tab == "a" ? Text("OK") : Text(@Count(@Where(rows, "r", @Lower(r.v) == "x")))`,
			`root = Col([emptyBtn, crashBtn, body])`,
		)
		hasNoop := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "emptyBtn" && d.Component == "Runtime" && d.Property == "no_effect"
		})
		hasCrash := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Component == "Runtime" && d.Property == "action_error"
		})
		if !hasNoop || !hasCrash {
			t.Fatalf("expected Runtime.no_effect and Runtime.action_error, got %+v", diags)
		}
	})

	t.Run("button_set_eval_failure_detected", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$x = 1`,
			`badBtn = Button("Overflow", @Set($x, 1e308 * 10))`,
			`root = Col([badBtn, Text($x)])`,
		)
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "badBtn" && d.Component == "Runtime" && d.Property == "action_error"
		})
		if !found {
			t.Fatalf("expected Runtime.action_error for failing @Set, got %+v", diags)
		}
	})

	t.Run("second_failing_set_on_already_touched_var_detected", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$x = 0`,
			`badMulti = Button("Run", Action([@Set($x, 1), @Set($x, 1e308 * 10)]))`,
			`root = Col([badMulti, Text($x)])`,
		)
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "badMulti" && d.Component == "Runtime" && d.Property == "action_error"
		})
		if !found {
			t.Fatalf("expected Runtime.action_error for failing second @Set on $x, got %+v", diags)
		}
	})

	t.Run("unsafe_submit_when_required_checkbox_false_bypasses_validation", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$agree = true`,
			`$submitted = false`,
			`form = Form([$agree == false ? Input("bypass", "Name", null, null, {required: true}) : Checkbox($agree, "Agree", false, {required: true}), Button("Save", @Submit(@Set($submitted, true)))])`,
			`root = Col([form, Text($submitted)])`,
		)
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Component == "Runtime" && d.Property == "unsafe_submit"
		})
		if !found {
			t.Fatalf("expected Runtime.unsafe_submit when Checkbox false triggers bypass, got %+v", diags)
		}
	})

	t.Run("submit_valid_fill_triggers_hidden_crash", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$name = ""`,
			`$items = []`,
			`form = Form([Input($name, "Name", null, null, {required: true}), Button("Add", @Submit(@Set($items, @Append($items, {label: $name, bad: null}))))])`,
			`summary = @Count($items) == 0 ? Text("Empty") : Text(@Count(@Where($items, "it", @Lower(it.bad) == "x")))`,
			`root = Col([form, summary])`,
		)
		found := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Component == "Runtime" && d.Property == "action_error"
		})
		if !found {
			t.Fatalf("expected Runtime.action_error after valid form submit, got %+v", diags)
		}
	})
}

func TestVerifyProgramExecutionZeroFalsePositives(t *testing.T) {
	t.Run("form_payload_inputs_in_submitted_form_skipped", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$name = ""`,
			`$role = "user"`,
			`$notify = false`,
			`$priority = 2`,
			`$items = []`,
			`form = Form([Input($name, "Name", null, null, {required: true}), Select($role, ["user", "admin"], "Role"), Checkbox($notify, "Notify"), Slider($priority, 1, 5, 1, "Priority"), Button("Submit", @Submit(Action([@Set($items, @Append($items, {name: $name, role: $role, notify: $notify, priority: $priority})), @Reset($name)])))])`,
			`root = Col([form, Text("Count: " + @Count($items))])`,
		)
		if len(diags) != 0 {
			t.Fatalf("form payload inputs must not produce false positives, got %+v", diags)
		}
	})

	t.Run("reset_clear_previous_selected_tab_popover_and_disabled_buttons_zero_fp", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$tab = "overview"`,
			`$page = 0`,
			`$query = ""`,
			`$flag = false`,
			`tabs = Row([Button("Overview", @Set($tab, "overview"), $tab == "overview" ? "solid" : "outline"), Button("Detail", @Set($tab, "detail"), $tab == "detail" ? "solid" : "outline")])`,
			`pager = Row([Button("Previous", @Set($page, @Max([0, $page - 1]))), Button("Next", @Set($page, $page + 1))])`,
			`controls = Row([Button("Clear", @Set($query, "")), Button("Reset", @Reset($tab, $page, $query)), Button("Disabled", @Set($page, 99), "outline", null, null, null, true), Button("Guarded", Action([$flag && @Set($page, 5)])), Popover(Button("Help"), [Text("Guide")]), Button("Docs", @OpenUrl("https://example.com"))])`,
			`body = $tab == "overview" ? Text("Overview page " + $page + " q=" + $query) : Text("Detail page " + $page)`,
			`root = Col([tabs, pager, controls, body])`,
		)
		if len(diags) != 0 {
			t.Fatalf("legitimate buttons must produce 0 exec diagnostics, got %+v", diags)
		}
	})

	t.Run("threshold_slider_and_subset_matching_select_zero_fp", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$score = 10`,
			`$cat = "all"`,
			`rows = [{name: "A", cat: "work"}, {name: "B", cat: "work"}]`,
			`filtered = $cat == "all" ? rows : @Filter(rows, "cat", "==", $cat)`,
			`root = Col([Slider($score, 0, 100, 1), Text($score >= 50 ? "Pass" : "Fail"), Select($cat, ["all", "work", "home"]), Text("Rows: " + @Count(filtered))])`,
		)
		if len(diags) != 0 {
			t.Fatalf("threshold slider and subset-matching select must produce 0 diagnostics, got %+v", diags)
		}
	})

	t.Run("code_block_go_map_and_normal_words_zero_fp", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`root = Col([Text("Banana financial nanosecond overview"), Text("Limits Approaching Infinity"), Text("Use map[string]int and filter out NaN cells."), Code("m := map[string]int{}; p := &{[1]}", "go")])`,
		)
		if len(diags) != 0 {
			t.Fatalf("normal prose and Go Code block must produce 0 diagnostics, got %+v", diags)
		}
	})

	t.Run("prose_infinity_does_not_mask_computed_infinity_in_another_statement", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`prose = Text("Limits Approaching Infinity")`,
			`calc = Text("Val: " + (1e308 * 10))`,
			`root = Col([prose, calc])`,
		)
		hasCalc := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "calc" && d.Component == "Runtime" && d.Property == "corrupt_text"
		})
		hasProse := slices.ContainsFunc(diags, func(d DegradedProperty) bool {
			return d.Statement == "prose"
		})
		if !hasCalc || hasProse {
			t.Fatalf("expected corrupt_text on calc only, got %+v", diags)
		}
	})

	t.Run("read_in_content_controls_with_zero_initial_diff_produce_zero_no_effect_fp", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$tab = "overview"`,
			`$priority = "normal"`,
			`$studentView = "summary"`,
			`$viewMode = "compact"`,
			`$log = []`,
			`prioCtrl = Select($priority, ["low", "normal", "high"], "Priority")`,
			`addBtn = Button("Add", @Set($log, @Append($log, $priority)))`,
			`studentCtrl = SegmentedControl($studentView, ["summary", "rubric"])`,
			`modeCtrl = Checkbox($viewMode, "Compact")`,
			`tab1 = Col([Text("Overview"), Text("Logged: " + @Count($log))])`,
			`tab2 = Col([Text($studentView == "summary" ? "Student summary" : "Student rubric")])`,
			`root = Col([SegmentedControl($tab, ["overview", "students"]), prioCtrl, addBtn, studentCtrl, modeCtrl, $tab == "overview" ? tab1 : tab2, Box([Text("Mode")], $viewMode ? 1 : 2)])`,
		)
		if len(diags) != 0 {
			t.Fatalf("wired controls with ReadInContent == true must produce 0 diagnostics, got %+v", diags)
		}
	})

	t.Run("required_checkbox_in_valid_form_checks_true_and_zero_fp", func(t *testing.T) {
		diags, _ := runExecVerify(t,
			`$agree = false`,
			`$saved = false`,
			`form = Form([Checkbox($agree, "I agree", false, {required: true}), Button("Submit", @Submit(@Set($saved, $agree)))])`,
			`root = Col([form, Text($saved ? "Done" : "Pending")])`,
		)
		if len(diags) != 0 {
			t.Fatalf("required Checkbox in valid Form must produce 0 diagnostics, got %+v", diags)
		}
	})

	t.Run("cancelled_context_aborts_cleanly", func(t *testing.T) {
		lib, err := genuikit.Library()
		if err != nil {
			t.Fatalf("Library: %v", err)
		}
		prog := lib.Parse(realisticMultiTabDashboardProgram())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		diags, stats := VerifyProgramExecutionContext(ctx, prog)
		if len(diags) != 0 || stats.ProbesRun != 0 {
			t.Fatalf("expected immediate abort on cancelled ctx, got diags=%+v stats=%+v", diags, stats)
		}
	})

	t.Run("shared_dag_completes_quickly_within_budget", func(t *testing.T) {
		stmts := append([]string{
			`$n = 1`,
			`s0 = Col([Text("static")])`,
			`root = Col([Slider($n, 0, 10, 1), Text("n=" + $n), s24])`,
		}, doubling(24)...)
		start := time.Now()
		diags, stats := runExecVerify(t, stmts...)
		if len(diags) != 0 {
			t.Fatalf("shared valid DAG produced diagnostics: %+v", diags)
		}
		if stats.ElapsedUS <= 0 {
			t.Fatalf("expected ElapsedUS > 0, got %+v", stats)
		}
		if time.Since(start) > 500*time.Millisecond {
			t.Fatalf("shared DAG took too long: %s (stats=%+v)", time.Since(start), stats)
		}
	})
}

func realisticMultiTabDashboardProgram() string {
	var rows []string
	for i := range 24 {
		cat := []string{"compute", "storage", "network", "security"}[i%4]
		region := []string{"us-east", "eu-west", "ap-south"}[i%3]
		rows = append(rows, fmt.Sprintf(`{id: %d, name: "Service %d", cat: %q, region: %q, cost: %d, latency: %d}`, i+1, i+1, cat, region, 100+i*25, 10+i*2))
	}
	return strings.Join([]string{
		`$tab = "overview"`,
		`$cat = "all"`,
		`$region = "all"`,
		`$budget = 500`,
		`$onlySlow = false`,
		`$note = ""`,
		`$notes = []`,
		`items = [` + strings.Join(rows, ", ") + `]`,
		`filtered = @Where(items, "it", ($cat == "all" || it.cat == $cat) && ($region == "all" || it.region == $region) && it.cost <= $budget && (!$onlySlow || it.latency >= 30))`,
		`totalCost = @Sum(filtered.cost)`,
		`avgLatency = @Count(filtered) > 0 ? @Avg(filtered.latency) : 0`,
		`nav = Row([SegmentedControl($tab, ["overview", "table", "notes"]), Select($cat, ["all", "compute", "storage", "network", "security"]), Select($region, ["all", "us-east", "eu-west", "ap-south"]), Checkbox($onlySlow, "High latency"), Slider($budget, 100, 800, 50, "Max Cost"), Button("Reset", @Reset($cat, $region, $onlySlow, $budget))])`,
		`overviewPanel = Col([Row([Card([Title("Total Cost", "md"), Title(@Format(totalCost, "currency", 0), "xl")]), Card([Title("Avg Latency", "md"), Title(@Format(avgLatency, "number", 1) + " ms", "xl")]), Card([Title("Services", "md"), Title("" + @Count(filtered), "xl")])]), Chart("bar", filtered, "name", ["cost"])])`,
		`tablePanel = Table(["Name", "Category", "Region", "Cost"], @Each(filtered, "r", [r.name, r.cat, r.region, @Format(r.cost, "currency", 0)]))`,
		`notesPanel = Col([Form([Input($note, "Incident note", "text", "Add note", {required: true}), Button("Save Note", @Submit(Action([@Set($notes, @Append($notes, $note)), @Reset($note)])))]), Text("Saved notes: " + @Count($notes))])`,
		`body = $tab == "overview" ? overviewPanel : ($tab == "table" ? tablePanel : notesPanel)`,
		`root = Col([Title("Operations Dashboard", "xl"), nav, body])`,
	}, "\n")
}

func BenchmarkVerifyProgramExecution(b *testing.B) {
	lib, err := genuikit.Library()
	if err != nil {
		b.Fatalf("Library: %v", err)
	}
	prog := lib.Parse(realisticMultiTabDashboardProgram())
	b.ResetTimer()
	for b.Loop() {
		diags, _ := VerifyProgramExecutionContext(context.Background(), prog)
		if len(diags) != 0 {
			b.Fatalf("unexpected diagnostics: %+v", diags)
		}
	}
}

func execVerifyRenderedFormFields(t *testing.T, stmts ...string) ([]execFormField, *openuilang.Session) {
	t.Helper()
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	prog := lib.Parse(strings.Join(stmts, "\n"))
	sess := openuilang.NewSession()
	sess.Load(prog)
	root, _, failures := sess.RenderWithDiagnostics()
	if len(failures) != 0 {
		t.Fatalf("render failures: %+v", failures)
	}
	var form *openuilang.Element
	var walk func(any)
	walk = func(v any) {
		switch val := v.(type) {
		case []any:
			for _, item := range val {
				walk(item)
			}
		case *openuilang.Element:
			if val == nil {
				return
			}
			if val.Type == "Form" && form == nil {
				form = val
				return
			}
			if val.Props != nil {
				for _, k := range val.Props.Keys {
					child, _ := val.Props.Get(k)
					walk(child)
				}
			}
		}
	}
	walk(root)
	if form == nil {
		t.Fatal("expected a Form element in rendered tree")
	}
	return collectDirectFormFields(form), sess
}

func TestExecVerifySubmitFieldValidationSeams(t *testing.T) {
	t.Run("non-string DatePicker state rejected under submit validation", func(t *testing.T) {
		for _, stateStmt := range []string{`$due = 12345`, `$due = false`} {
			fields, sess := execVerifyRenderedFormFields(t,
				stateStmt,
				`$saved = false`,
				`form = Form([DatePicker($due, "Due", "2026-05-01", "2026-05-31", {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
				`root = Col([form, Text($saved)])`,
			)
			if len(fields) != 1 || fields[0].compType != "DatePicker" {
				t.Fatalf("unexpected collected fields: %+v", fields)
			}
			if msg := validateExecFormField(fields[0], sess); msg == "" {
				t.Fatalf("expected DatePicker field from %q to fail validation", stateStmt)
			}
			filled := sess.Clone()
			filled.Set(fields[0].bindingVar, synthesizeValidFieldValue(fields[0], nil))
			if msg := validateExecFormField(fields[0], filled); msg != "" {
				t.Fatalf("synthesized DatePicker value must pass validation, got %q", msg)
			}
		}
	})

	t.Run("impossible calendar date rejected under submit validation", func(t *testing.T) {
		fields, sess := execVerifyRenderedFormFields(t,
			`$due = "2026-02-31"`,
			`$saved = false`,
			`form = Form([DatePicker($due, "Due", "2026-02-01", "2026-02-28", {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([form, Text($saved)])`,
		)
		if msg := validateExecFormField(fields[0], sess); msg == "" {
			t.Fatal("expected impossible date 2026-02-31 to be rejected")
		}
		sess.Set("$due", "2026-02-28")
		if msg := validateExecFormField(fields[0], sess); msg != "" {
			t.Fatalf("expected valid leap-adjacent date to pass, got %q", msg)
		}
	})

	t.Run("synthesize DatePicker ignores impossible min and max bounds", func(t *testing.T) {
		field := execFormField{compType: "DatePicker", minStr: "2026-02-31", maxStr: "2026-04-31"}
		val := synthesizeValidFieldValue(field, nil)
		got, isStr := val.(string)
		if !isStr {
			t.Fatalf("expected string date, got %T", val)
		}
		if _, valid := openuilang.ParseISODate(got); !valid {
			t.Fatalf("synthesized invalid calendar date %q", got)
		}
		if got != "2026-06-15" {
			t.Fatalf("expected fallback date when both bounds impossible, got %q", got)
		}
		fieldWithMax := execFormField{compType: "DatePicker", minStr: "2026-02-31", maxStr: "2026-04-30"}
		if got := synthesizeValidFieldValue(fieldWithMax, nil); got != "2026-04-30" {
			t.Fatalf("expected valid max bound to be chosen over impossible min, got %v", got)
		}
	})

	t.Run("numeric Select option normalized and validated under submit", func(t *testing.T) {
		fields, sess := execVerifyRenderedFormFields(t,
			`$choice = 2`,
			`$saved = false`,
			`form = Form([Select($choice, [1, 2, 3], "Pick", rules: {required: true, minLength: 1, pattern: "^[1-3]$"}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([form, Text($saved)])`,
		)
		if msg := validateExecFormField(fields[0], sess); msg != "" {
			t.Fatalf("expected numeric Select value 2 to normalize and pass rules, got %q", msg)
		}
		diags, _ := runExecVerify(t,
			`$choice = 2`,
			`$saved = false`,
			`form = Form([Select($choice, [1, 2, 3], "Pick", rules: {required: true, minLength: 1, pattern: "^[1-3]$"}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([form, Text($saved)])`,
		)
		for _, d := range diags {
			if d.Property == "unsafe_submit" || d.Property == "action_error" {
				t.Fatalf("unexpected @Submit diagnostic for numeric Select option: %+v", d)
			}
		}
		sess.Set("$choice", float64(12))
		if msg := validateExecFormField(fields[0], sess); msg == "" {
			t.Fatal("expected numeric Select value 12 normalized to string \"12\" to fail pattern")
		}
	})
}
