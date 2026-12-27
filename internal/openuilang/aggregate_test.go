package openuilang

import (
	"errors"
	"math"
	"strings"
	"testing"
)

const aggregateTestCatalog = `{
	"root": "View",
	"schema": {
		"$defs": {
			"View": {
				"type": "object",
				"properties": {
					"items": {"type": "array"}
				},
				"required": ["items"]
			},
			"Badge": {
				"type": "object",
				"properties": {
					"label": {"type": "string"}
				},
				"required": ["label"]
			},
			"Action": {
				"type": "object",
				"properties": {
					"steps": {"type": "array"}
				},
				"required": ["steps"]
			},
			"Trigger": {
				"type": "object",
				"properties": {
					"label": {"type": "string"},
					"action": {"$ref": "#/$defs/Action"}
				},
				"required": ["label", "action"]
			}
		},
		"properties": {
			"View": {"$ref": "#/$defs/View"},
			"Badge": {"$ref": "#/$defs/Badge"},
			"Trigger": {"$ref": "#/$defs/Trigger"}
		},
		"functions": {
			"FailNum": {
				"params": {
					"type": "object",
					"properties": {"x": {"type": "number"}}
				}
			},
			"FailList": {
				"params": {
					"type": "object",
					"properties": {}
				}
			},
			"NonFinite": {
				"params": {
					"type": "object",
					"properties": {"kind": {"type": "string"}}
				}
			},
			"NeedArg": {
				"params": {
					"type": "object",
					"properties": {"x": {"type": "number"}},
					"required": ["x"]
				}
			},
			"Scale": {
				"params": {
					"type": "object",
					"properties": {"x": {"type": "number"}},
					"required": ["x"]
				}
			},
			"BadReturn": {
				"params": {
					"type": "object",
					"properties": {}
				},
				"returns": {"type": "number"}
			},
			"Unimpl": {
				"params": {
					"type": "object",
					"properties": {}
				}
			},
			"ActionOnly": {
				"params": {
					"type": "object",
					"properties": {}
				}
			}
		}
	}
}`

func newAggregateTestLibrary(t *testing.T) *Library {
	t.Helper()
	lib, err := LoadLibrary([]byte(aggregateTestCatalog))
	if err != nil {
		t.Fatal(err)
	}
	lib.RegisterFunction("FailNum", func(*Object) (any, error) {
		return nil, errors.New("upstream numeric computation failed")
	})
	lib.RegisterFunction("FailList", func(*Object) (any, error) {
		return nil, errors.New("upstream series failed")
	})
	lib.RegisterFunction("NonFinite", func(args *Object) (any, error) {
		kind, _ := args.Get("kind")
		switch kind {
		case "nan":
			return math.NaN(), nil
		case "posinf":
			return math.Inf(1), nil
		case "neginf":
			return math.Inf(-1), nil
		}
		return 0.0, nil
	})
	lib.RegisterFunction("NeedArg", func(args *Object) (any, error) {
		v, _ := args.Get("x")
		n, _ := v.(float64)
		return n * 2, nil
	})
	lib.RegisterFunction("Scale", func(args *Object) (any, error) {
		v, _ := args.Get("x")
		n, _ := v.(float64)
		return n * 10, nil
	})
	lib.RegisterFunction("BadReturn", func(*Object) (any, error) {
		return "not-a-number", nil
	})
	lib.RegisterActionFunction("ActionOnly", func(*Object) (any, error) {
		return 7.0, nil
	})
	return lib
}

func evalAggregateExpr(t *testing.T, lib *Library, body string, state StateReader) (any, []Error) {
	t.Helper()
	program := lib.Parse("root = View([value])\n" + body)
	if len(program.Errors) > 0 {
		t.Fatalf("parse errors for %q: %+v", body, program.Errors)
	}
	tree, errs := program.Evaluate(state)
	if tree == nil {
		t.Fatalf("nil tree for %q: %+v", body, errs)
	}
	items, _ := tree.Props.Get("items")
	return items.([]any)[0], errs
}

func TestAggregateValidInputsAndConventions(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	cases := []struct {
		name  string
		body  string
		state map[string]any
		want  float64
	}{
		{name: "sum_numbers", body: `value = @Sum([1, 2.5, -0.5])`, want: 3},
		{name: "avg_numbers", body: `value = @Avg([2, 4, 6])`, want: 4},
		{name: "min_negative", body: `value = @Min([-9, -2, -5])`, want: -9},
		{name: "max_negative", body: `value = @Max([-9, -2, -5])`, want: -2},
		{name: "sum_real_zero", body: `value = @Sum([0, 0])`, want: 0},
		{name: "avg_real_zero", body: `value = @Avg([0])`, want: 0},
		{name: "min_real_zero", body: `value = @Min([0, 5])`, want: 0},
		{name: "max_real_zero", body: `value = @Max([-5, 0])`, want: 0},
		{name: "sum_cancels_to_zero", body: `value = @Sum([-5, 5])`, want: 0},
		{name: "sum_empty_array", body: `value = @Sum([])`, want: 0},
		{name: "avg_empty_array", body: `value = @Avg([])`, want: 0},
		{name: "min_empty_array", body: `value = @Min([])`, want: 0},
		{name: "max_empty_array", body: `value = @Max([])`, want: 0},
		{name: "sum_filtered_empty_array", body: `value = @Sum(@Filter([1, 2], "", ">", 9))`, want: 0},
		{name: "sum_empty_rows_member", body: "rows = []\nvalue = @Sum(rows.amount)", want: 0},
		{name: "numeric_strings", body: `value = @Sum(["2", "-3.5", "+4.25", ".5", "5.", " 10 ", "\t2.5\n", "1e2", "0x10"])`, want: 136.75},
		{name: "nbsp_numeric_string", body: "value = @Sum([\"\u00a012\", \"3\"])", want: 15},
		{name: "upstream_mixed_types", body: `value = @Sum([1, "2", true, false, null])`, want: 4},
		{name: "partial_null_sum", body: "rows = [{price: 10}, {other: 1}, {price: 20}]\nvalue = @Sum(rows.price)", want: 30},
		{name: "partial_null_avg", body: "rows = [{price: 10}, {other: 1}, {price: 20}]\nvalue = @Avg(rows.price)", want: 15},
		{name: "partial_null_min", body: "rows = [{price: 10}, {other: 1}, {price: 20}]\nvalue = @Min(rows.price)", want: 10},
		{name: "partial_null_max_negative", body: "rows = [{t: -10}, {other: 1}, {t: -20}]\nvalue = @Max(rows.t)", want: -10},
		{name: "valid_state_list", body: "value = @Sum($nums)\n$nums = []", state: map[string]any{"$nums": []any{1.5, "2.5", 6.0}}, want: 10},
		{name: "valid_empty_state_list", body: "value = @Avg($nums)\n$nums = [1]", state: map[string]any{"$nums": []any{}}, want: 0},
		{name: "nested_valid_aggregates", body: `value = @Sum([@Min([5, 2]), @Max([1, 4]), @Avg([2, 6]), @Sum([])])`, want: 10},
		{name: "round_valid_aggregate", body: `value = @Round(@Sum([1.234, 5.678]), 2)`, want: 6.91},
		{name: "ordinary_arithmetic_preserved", body: `value = (1 + 2 * 3) + (7 / 0) + (7 % 0) + (-"3") + (null + 5)`, want: 9},
		{name: "count_non_list_preserved", body: `value = @Count("x")`, want: 0},
		{name: "short_circuit_ternary_skips_failure", body: "$ok = true\nvalue = @Sum($ok ? [1, 2] : [@FailNum(1)])", want: 3},
		{name: "short_circuit_or_skips_failure", body: `value = @Sum([1, 2] || [@FailNum(1)])`, want: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reader StateReader
			if tc.state != nil {
				reader = func(name string) (any, bool) {
					v, ok := tc.state[name]
					return v, ok
				}
			}
			got, errs := evalAggregateExpr(t, lib, tc.body, reader)
			if len(errs) > 0 {
				t.Fatalf("unexpected runtime errors: %+v", errs)
			}
			num, ok := got.(float64)
			if !ok || num != tc.want {
				t.Fatalf("got %#v, want %v", got, tc.want)
			}
		})
	}
}

func TestAggregateRejectsMissingDataAndInvalidInputs(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	fns := []string{"Sum", "Avg", "Min", "Max"}
	badArgs := []struct {
		name  string
		expr  string
		state map[string]any
	}{
		{name: "missing_arg", expr: ""},
		{name: "null_arg", expr: "null"},
		{name: "missing_state", expr: "$missing"},
		{name: "number_arg", expr: "42"},
		{name: "string_arg", expr: `"123"`},
		{name: "bool_arg", expr: "true"},
		{name: "object_arg", expr: `{a: 1}`},
		{name: "component_arg", expr: `Badge("x")`},
		{name: "all_null_single", expr: `[null]`},
		{name: "all_null_multi", expr: `[null, null]`},
		{name: "missing_field_on_rows", expr: `[{a: 1}, {a: 2}].missing`},
		{name: "invalid_word_string", expr: `[1, "abc"]`},
		{name: "empty_string", expr: `[1, ""]`},
		{name: "blank_string", expr: `[1, "   \t\n"]`},
		{name: "nbsp_only_string", expr: "[1, \"\u00a0\"]"},
		{name: "currency_string", expr: `[1, "$10"]`},
		{name: "unit_string", expr: `[1, "12px"]`},
		{name: "comma_string", expr: `[1, "1,000"]`},
		{name: "underscore_string", expr: `[1, "1_000"]`},
		{name: "null_after_valid_before_bad", expr: `[null, "bad"]`},
		{name: "object_element", expr: `[1, {a: 2}]`},
		{name: "nested_array_element", expr: `[1, [2, 3]]`},
		{name: "component_element", expr: `[1, Badge("x")]`},
		{name: "nan_string", expr: `[1, "NaN"]`},
		{name: "pos_inf_string", expr: `[1, "Infinity"]`},
		{name: "neg_inf_string", expr: `[1, "-Infinity"]`},
		{name: "overflow_string", expr: `[1, "1e400"]`},
		{name: "arithmetic_pos_inf", expr: `[1, 1e308 * 2]`},
		{name: "arithmetic_neg_inf", expr: `[1, -1e308 * 2]`},
		{name: "arithmetic_nan", expr: `[1, (1e308 * 2) - (1e308 * 2)]`},
		{name: "round_nan", expr: `[1, @Round(1.5, 400)]`},
		{name: "state_nan", expr: "$vals", state: map[string]any{"$vals": []any{1.0, math.NaN()}}},
		{name: "state_pos_inf", expr: "$vals", state: map[string]any{"$vals": []any{1.0, math.Inf(1)}}},
		{name: "state_neg_inf", expr: "$vals", state: map[string]any{"$vals": []any{1.0, math.Inf(-1)}}},
		{name: "custom_fn_nan", expr: `[1, @NonFinite("nan")]`},
		{name: "custom_fn_pos_inf", expr: `[1, @NonFinite("posinf")]`},
		{name: "custom_fn_neg_inf", expr: `[1, @NonFinite("neginf")]`},
	}
	for _, fn := range fns {
		for _, tc := range badArgs {
			t.Run(fn+"_"+tc.name, func(t *testing.T) {
				var reader StateReader
				if tc.state != nil {
					reader = func(name string) (any, bool) {
						v, ok := tc.state[name]
						return v, ok
					}
				}
				body := "value = @" + fn + "(" + tc.expr + ")"
				got, errs := evalAggregateExpr(t, lib, body, reader)
				if got != nil {
					t.Fatalf("%s = %#v, want nil", body, got)
				}
				if len(errs) == 0 {
					t.Fatalf("%s reported no runtime errors", body)
				}
			})
		}
	}
}

func TestAggregateOverflowProtection(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	for _, body := range []string{
		`value = @Sum([1e308, 1e308])`,
		`value = @Sum([-1e308, -1e308])`,
		`value = @Sum([1e308, 1e308, -1e308])`,
	} {
		got, errs := evalAggregateExpr(t, lib, body, nil)
		if got != nil {
			t.Fatalf("%s = %#v, want nil", body, got)
		}
		if len(errs) == 0 {
			t.Fatalf("%s expected overflow error", body)
		}
	}

	avgCases := []struct {
		name  string
		body  string
		state map[string]any
		want  float64
	}{
		{name: "large_positive_avg", body: `value = @Avg([1e308, 1e308])`, want: 1e308},
		{name: "large_negative_avg", body: `value = @Avg([-1e308, -1e308])`, want: -1e308},
		{name: "large_cancelling_avg", body: `value = @Avg([1e308, -1e308])`, want: 0},
		{name: "max_float64_avg", body: `value = @Avg([$hi, $hi])`, state: map[string]any{"$hi": math.MaxFloat64}, want: math.MaxFloat64},
	}
	for _, tc := range avgCases {
		t.Run(tc.name, func(t *testing.T) {
			var reader StateReader
			if tc.state != nil {
				reader = func(name string) (any, bool) {
					v, ok := tc.state[name]
					return v, ok
				}
			}
			got, errs := evalAggregateExpr(t, lib, tc.body, reader)
			if len(errs) > 0 {
				t.Fatalf("unexpected errors: %+v", errs)
			}
			num, ok := got.(float64)
			if !ok || !isFiniteNumber(num) || num != tc.want {
				t.Fatalf("got %#v, want %v", got, tc.want)
			}
		})
	}
}

func TestAggregatePropagatesNestedFailures(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	cases := []struct {
		name string
		body string
	}{
		{name: "sum_direct_fail_list", body: `value = @Sum(@FailList())`},
		{name: "avg_direct_fail_list", body: `value = @Avg(@FailList())`},
		{name: "min_direct_fail_list", body: `value = @Min(@FailList())`},
		{name: "max_direct_fail_list", body: `value = @Max(@FailList())`},
		{name: "sum_element_fail", body: `value = @Sum([10, @FailNum(1), 20])`},
		{name: "avg_element_fail", body: `value = @Avg([10, @FailNum(1)])`},
		{name: "min_element_fail", body: `value = @Min([10, @FailNum(1)])`},
		{name: "max_element_fail", body: `value = @Max([-10, @FailNum(1)])`},
		{name: "sum_fail_in_arithmetic", body: `value = @Sum([10, 1 + @FailNum(1)])`},
		{name: "sum_fail_before_or_fallback", body: `value = @Sum(@FailList() || [1, 2])`},
		{name: "sum_filter_over_fail_list", body: `value = @Sum(@Filter(@FailList(), "", ">", 0))`},
		{name: "sum_each_over_fail_list", body: `value = @Sum(@Each(@FailList(), "x", x * 2))`},
		{name: "sum_each_body_fail", body: `value = @Sum(@Each([1, 2], "x", @FailNum(x)))`},
		{name: "sum_filter_want_fail", body: `value = @Sum(@Filter([1, 2], "", ">", @FailNum(1)))`},
		{name: "nested_aggregate_bad_item", body: `value = @Sum([10, @Avg(["bad"])])`},
		{name: "nested_aggregate_all_null", body: `value = @Sum([10, @Min([null])])`},
		{name: "nested_aggregate_overflow", body: `value = @Max([10, @Sum([1e308, 1e308])])`},
		{name: "unimplemented_fn_in_sum", body: `value = @Sum([10, @Unimpl()])`},
		{name: "action_only_fn_in_sum", body: `value = @Sum([10, @ActionOnly()])`},
		{name: "schema_mismatch_fn_in_sum", body: "$text = \"text\"\nvalue = @Sum([10, @Scale($text)])"},
		{name: "bad_return_schema_fn_in_sum", body: `value = @Sum([10, @BadReturn()])`},
		{name: "missing_required_arg_in_sum", body: `value = @Sum([10, @NeedArg($missing)])`},
		{name: "round_wraps_failed_sum", body: `value = @Round(@Sum(["bad"]), 2)`},
		{name: "abs_wraps_failed_min", body: `value = @Abs(@Min(@FailList()))`},
		{name: "floor_wraps_failed_avg", body: `value = @Floor(@Avg([null]))`},
		{name: "ceil_wraps_failed_max", body: `value = @Ceil(@Max([1, "x"]))`},
		{name: "count_wraps_fail_list", body: `value = @Count(@FailList())`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, nil)
			if got != nil {
				t.Fatalf("%s = %#v, want nil", tc.body, got)
			}
			if len(errs) == 0 {
				t.Fatalf("%s expected runtime error", tc.body)
			}
		})
	}
}

func TestAggregateErrorsDoNotLeakRawData(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	secrets := []string{
		"SECRET_TOKEN_98765",
		"PII_USER_EMAIL@example.com",
		"123-45-6789",
		"TOP_SECRET_KEY",
	}
	bodies := []string{
		`value = @Sum("SECRET_TOKEN_98765")`,
		`value = @Avg([1, "PII_USER_EMAIL@example.com"])`,
		`value = @Min([1, {TOP_SECRET_KEY: "123-45-6789"}])`,
		`value = @Max({TOP_SECRET_KEY: "SECRET_TOKEN_98765"})`,
		`value = @Sum([1, ["SECRET_TOKEN_98765"]])`,
		`value = @Avg([1, Badge("SECRET_TOKEN_98765")])`,
	}
	for _, body := range bodies {
		got, errs := evalAggregateExpr(t, lib, body, nil)
		if got != nil {
			t.Fatalf("%s = %#v, want nil", body, got)
		}
		if len(errs) == 0 {
			t.Fatalf("%s expected runtime error", body)
		}
		for _, err := range errs {
			for _, secret := range secrets {
				if strings.Contains(err.Message, secret) {
					t.Errorf("%s leaked %q in error message %q", body, secret, err.Message)
				}
			}
		}
	}
}

func TestAggregateSiblingIsolationAndContexts(t *testing.T) {
	lib := newAggregateTestLibrary(t)

	program := lib.Parse("root = View([@Sum([\"bad\"]), @Sum([1, 2, 3])])")
	tree, errs := program.Evaluate(nil)
	if tree == nil {
		t.Fatal("nil tree")
	}
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %+v", errs)
	}
	items := tree.Props.Values["items"].([]any)
	if items[0] != nil || items[1] != 6.0 {
		t.Fatalf("sibling isolation failed: items = %#v", items)
	}

	rootCond := lib.Parse(`root = @Sum(["bad"]) > 0 ? View([1]) : View([2])`)
	tree, errs = rootCond.Evaluate(nil)
	if tree == nil {
		t.Fatal("nil tree for rootExpr")
	}
	if len(errs) == 0 {
		t.Fatal("expected runtime error from failing aggregate in rootExpr")
	}

	stateProg := lib.Parse("root = View([$ok, $bad, $nested, $empty, $missing])\n$ok = @Sum([1, 2])\n$bad = @Sum([1, \"bad\"])\n$nested = @Sum([1, @Sum([\"bad\"])])\n$empty = @Sum([])\n$missing = @Sum(null)")
	if got, _ := stateProg.State.Get("$ok"); got != 3.0 {
		t.Fatalf("$ok = %#v, want 3", got)
	}
	if got, _ := stateProg.State.Get("$bad"); got != nil {
		t.Fatalf("$bad = %#v, want nil", got)
	}
	if got, _ := stateProg.State.Get("$nested"); got != nil {
		t.Fatalf("$nested = %#v, want nil", got)
	}
	if got, _ := stateProg.State.Get("$empty"); got != 0.0 {
		t.Fatalf("$empty = %#v, want 0", got)
	}
	if got, _ := stateProg.State.Get("$missing"); got != nil {
		t.Fatalf("$missing = %#v, want nil", got)
	}

	actionProg := lib.Parse(`root = View([Trigger("Go", @Action([@Set($failed, @Sum([10, @FailNum(1)])), @Set($bad, @Sum([10, "x"])), @Set($empty, @Sum([])), @Set($ok, @Sum([10, "5"]))]))])
$failed = 99
$bad = 99
$empty = 99
$ok = 0`)
	session := NewSession()
	session.Load(actionProg)
	tree, _ = session.Render()
	trigger := tree.Props.Values["items"].([]any)[0].(*Element)
	action, _ := trigger.Props.Get("action")
	session.Trigger("Go", "", action)
	if got, _ := session.Get("$failed"); got != nil {
		t.Fatalf("$failed = %#v, want nil", got)
	}
	if got, _ := session.Get("$bad"); got != nil {
		t.Fatalf("$bad = %#v, want nil", got)
	}
	if got, _ := session.Get("$empty"); got != 0.0 {
		t.Fatalf("$empty = %#v, want 0", got)
	}
	if got, _ := session.Get("$ok"); got != 15.0 {
		t.Fatalf("$ok = %#v, want 15", got)
	}

	budgetProg := lib.Parse(`root = View([@Sum([1, 2, 3])])`)
	var budgetErrs []Error
	budget := 1
	ctx := budgetProg.context(nil, &budgetErrs)
	ctx.budget = &budget
	sumNode := budgetProg.Root.Props.Values["items"].([]any)[0].(*node)
	if got := ctx.evaluate(sumNode, false); got != nil || len(budgetErrs) == 0 {
		t.Fatalf("budget exhaustion gave %#v, errs %+v", got, budgetErrs)
	}
}
