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
			"View": {"type": "object", "properties": {"items": {"type": "array"}}, "required": ["items"]},
			"Badge": {"type": "object", "properties": {"label": {"type": "string"}}, "required": ["label"]},
			"Rack": {"type": "object", "properties": {"children": {"type": "array", "items": {"$ref": "#/$defs/Badge"}}}, "required": ["children"]},
			"Action": {"type": "object", "properties": {"steps": {"type": "array"}}, "required": ["steps"]},
			"Trigger": {"type": "object", "properties": {"label": {"type": "string"}, "action": {"$ref": "#/$defs/Action"}}, "required": ["label", "action"]}
		},
		"properties": {
			"View": {"$ref": "#/$defs/View"},
			"Badge": {"$ref": "#/$defs/Badge"},
			"Rack": {"$ref": "#/$defs/Rack"},
			"Trigger": {"$ref": "#/$defs/Trigger"}
		},
		"functions": {
			"FailNum": {"params": {"type": "object", "properties": {"x": {"type": "number"}}}},
			"FailList": {"params": {"type": "object", "properties": {}}},
			"NonFinite": {"params": {"type": "object", "properties": {"kind": {"type": "string"}}}},
			"NeedArg": {"params": {"type": "object", "properties": {"x": {"type": "number"}}, "required": ["x"]}},
			"ReqDefault": {"params": {"type": "object", "properties": {"x": {"type": "number", "default": 42}}, "required": ["x"]}},
			"NumStat": {"params": {"type": "object", "properties": {
				"values": {"type": "array", "items": {"type": "number"}},
				"extra": {"type": "array", "items": {"type": "number"}},
				"fallback": {"type": "array", "items": {"type": "number"}, "default": [5]}
			}, "required": ["values"]}},
			"RowStat": {"params": {"type": "object", "properties": {
				"rows": {"type": "array", "items": {"type": "object", "properties": {"n": {"type": "number"}}, "required": ["n"]}}
			}, "required": ["rows"]}},
			"SlotCount": {"params": {"type": "object", "properties": {
				"nodes": {"type": "array", "items": {"$ref": "#/$defs/Badge"}}
			}, "required": ["nodes"]}},
			"PickMode": {"params": {"type": "object", "properties": {
				"mode": {"enum": ["fast", "slow"]}
			}, "required": ["mode"]}},
			"BadReturn": {"params": {"type": "object", "properties": {}}, "returns": {"type": "number"}},
			"Unimpl": {"params": {"type": "object", "properties": {}}},
			"ActionOnly": {"params": {"type": "object", "properties": {}}}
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
	lib.RegisterFunction("ReqDefault", func(args *Object) (any, error) {
		v, _ := args.Get("x")
		n, _ := v.(float64)
		return n, nil
	})
	lib.RegisterFunction("RowStat", func(args *Object) (any, error) {
		rows, _ := args.Values["rows"].([]any)
		return float64(len(rows)), nil
	})
	lib.RegisterFunction("SlotCount", func(args *Object) (any, error) {
		nodes, _ := args.Values["nodes"].([]any)
		return float64(len(nodes)), nil
	})
	lib.RegisterFunction("PickMode", func(args *Object) (any, error) {
		return args.Values["mode"], nil
	})
	lib.RegisterFunction("BadReturn", func(*Object) (any, error) {
		return "not-a-number", nil
	})
	lib.RegisterActionFunction("ActionOnly", func(*Object) (any, error) {
		return 7.0, nil
	})
	return lib
}

func stateMap(values map[string]any) StateReader {
	if values == nil {
		return nil
	}
	return func(name string) (any, bool) {
		v, ok := values[name]
		return v, ok
	}
}

func evalAggregateExpr(t *testing.T, lib *Library, body string, state map[string]any) (any, []Error) {
	t.Helper()
	program := lib.Parse("root = View([value])\n" + body)
	if len(program.Errors) > 0 {
		t.Fatalf("parse errors for %q: %+v", body, program.Errors)
	}
	tree, errs := program.Evaluate(stateMap(state))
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
		{name: "sum_avg_min_max", body: `value = @Sum([1, 2.5, -0.5]) + @Avg([2, 4, 6]) + @Min([-9, -2, -5]) + @Max([-9, -2, -5])`, want: -4},
		{name: "real_zeros", body: `value = @Sum([0, 0]) + @Avg([0]) + @Min([0, 5]) + @Max([-5, 0]) + @Sum([-5, 5])`, want: 0},
		{name: "truly_empty_arrays", body: `value = @Sum([]) + @Avg([]) + @Min([]) + @Max([]) + @Sum(@Filter([1, 2], "", ">", 9))`, want: 0},
		{name: "empty_rows_member", body: "rows = []\nvalue = @Sum(rows.amount)", want: 0},
		{name: "numeric_strings_and_bools", body: "value = @Sum([\"2\", \"-3.5\", \"+4.25\", \".5\", \"5.\", \" 10 \", \"\t2.5\n\", \"\u00a012\", \"1e2\", \"0x10\", true, false])", want: 149.75},
		{name: "valid_state_and_empty_state", body: "value = @Sum($nums) + @Avg($empty)\n$nums = []\n$empty = [1]", state: map[string]any{"$nums": []any{1.5, "2.5", 6.0}, "$empty": []any{}}, want: 10},
		{name: "nested_valid_and_round", body: `value = @Round(@Sum([@Min([5, 2]), @Max([1, 4]), @Avg([2, 6]), @Sum([]), 0.126]), 2)`, want: 10.13},
		{name: "ordinary_arithmetic_and_count", body: `value = (1 + 2 * 3) + (7 / 0) + (7 % 0) + (-"3") + (null + 5) + @Count("x")`, want: 9},
		{name: "short_circuit_skips_failure", body: "$ok = true\nvalue = @Sum($ok ? [1, 2] : [@FailNum(1)]) + @Sum([1, 2] || [@FailNum(1)])", want: 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, tc.state)
			if len(errs) > 0 {
				t.Fatalf("unexpected diagnostics: %+v", errs)
			}
			num, ok := got.(float64)
			if !ok || num != tc.want {
				t.Fatalf("got %#v, want %v", got, tc.want)
			}
		})
	}
}

func TestAggregatePartialMissingReportsWarningWithoutSilence(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	cases := []struct {
		name        string
		body        string
		state       map[string]any
		want        float64
		wantSnippet string
	}{
		{name: "upstream_mixed_sum", body: `value = @Sum([1, "2", true, null])`, want: 4, wantSnippet: "@Sum skipped 1 missing item out of 4"},
		{name: "rows_missing_sum", body: "rows = [{price: 10}, {other: 1}, {price: 20}]\nvalue = @Sum(rows.price)", want: 30, wantSnippet: "@Sum skipped 1 missing item out of 3"},
		{name: "rows_missing_avg", body: "rows = [{price: 10}, {other: 1}, {other: 2}, {price: 20}]\nvalue = @Avg(rows.price)", want: 15, wantSnippet: "@Avg skipped 2 missing items out of 4"},
		{name: "rows_missing_min", body: "rows = [{price: 10}, {other: 1}, {price: 20}]\nvalue = @Min(rows.price)", want: 10, wantSnippet: "@Min skipped 1 missing item out of 3"},
		{name: "rows_missing_max_negative", body: "rows = [{t: -10}, {other: 1}, {t: -20}]\nvalue = @Max(rows.t)", want: -10, wantSnippet: "@Max skipped 1 missing item out of 3"},
		{name: "nested_round_keeps_result_and_warning", body: `value = @Round(@Sum([1.234, null, 5.678]), 2)`, want: 6.91, wantSnippet: "@Sum skipped 1 missing item out of 3"},
		{name: "nested_outer_sum_keeps_result_and_warning", body: `value = @Sum([@Sum([1, null]), 10])`, want: 11, wantSnippet: "@Sum skipped 1 missing item out of 2"},
		{name: "large_avg_with_missing_item", body: `value = @Avg($vals)`, state: map[string]any{"$vals": []any{math.Ldexp(1, 1023), math.Ldexp(1, 1023), nil, math.Ldexp(1, 1021)}}, want: math.Ldexp(3, 1021), wantSnippet: "@Avg skipped 1 missing item out of 4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, tc.state)
			num, ok := got.(float64)
			if !ok || num != tc.want {
				t.Fatalf("got %#v, want %v", got, tc.want)
			}
			if len(errs) != 1 {
				t.Fatalf("expected 1 warning, got %+v", errs)
			}
			if errs[0].Severity != "warning" || errs[0].Code != "missing-values" || !strings.Contains(errs[0].Message, tc.wantSnippet) {
				t.Fatalf("unexpected diagnostic: %+v", errs[0])
			}
		})
	}

	got, errs := evalAggregateExpr(t, lib, `value = @Each([1, 2, 3], "x", @Sum([1, null]))`, nil)
	list, ok := got.([]any)
	if !ok || len(list) != 3 || list[0] != 1.0 || list[1] != 1.0 || list[2] != 1.0 {
		t.Fatalf("got %#v, want [1 1 1]", got)
	}
	if len(errs) != 1 || errs[0].Severity != "warning" {
		t.Fatalf("expected 1 deduplicated warning, got %+v", errs)
	}

	got, errs = evalAggregateExpr(t, lib, `value = @Sum([@Sum([1, null]), @NeedArg($missing)])`, nil)
	if got != nil {
		t.Fatalf("got %#v, want nil when sibling fails", got)
	}
	hasFatal := false
	for _, e := range errs {
		if e.Severity == "" && e.Code == "runtime-error" {
			hasFatal = true
		}
	}
	if !hasFatal {
		t.Fatalf("expected fatal runtime error alongside warning, got %+v", errs)
	}

	rootCond := lib.Parse(`root = @Sum([1, null]) > 0 ? View([1]) : View([2])`)
	tree, errs := rootCond.Evaluate(nil)
	if tree == nil || len(errs) != 1 || errs[0].Severity != "warning" || errs[0].Code != "missing-values" {
		t.Fatalf("rootExpr partial missing: tree=%v errs=%+v", tree, errs)
	}
}

func TestAggregateRejectsMissingInvalidAndNonFiniteInputs(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	allFour := []string{"Sum", "Avg", "Min", "Max"}
	for _, fn := range allFour {
		for _, tc := range []struct {
			name string
			expr string
		}{
			{name: "missing_arg", expr: ""},
			{name: "null_arg", expr: "null"},
			{name: "all_null_rows", expr: `[{a: 1}, {a: 2}].missing`},
			{name: "invalid_string", expr: `[1, "abc"]`},
			{name: "blank_string", expr: `[1, "   "]`},
			{name: "non_finite_inf", expr: `[1, 1e308 * 2]`},
		} {
			t.Run(fn+"_"+tc.name, func(t *testing.T) {
				body := "value = @" + fn + "(" + tc.expr + ")"
				got, errs := evalAggregateExpr(t, lib, body, nil)
				if got != nil || len(errs) == 0 || errs[0].Severity == "warning" {
					t.Fatalf("%s gave %#v, errs=%+v", body, got, errs)
				}
			})
		}
	}

	edgeCases := []struct {
		name  string
		body  string
		state map[string]any
	}{
		{name: "missing_state", body: `value = @Sum($missing)`},
		{name: "number_arg", body: `value = @Sum(42)`},
		{name: "string_arg", body: `value = @Avg("123")`},
		{name: "bool_arg", body: `value = @Min(true)`},
		{name: "object_arg", body: `value = @Max({a: 1})`},
		{name: "component_arg", body: `value = @Sum(Badge("x"))`},
		{name: "empty_string_item", body: `value = @Sum([1, ""])`},
		{name: "nbsp_only_item", body: "value = @Sum([1, \"\u00a0\"])"},
		{name: "formatted_string_item", body: `value = @Avg([1, "$10"])`},
		{name: "unit_string_item", body: `value = @Min([1, "12px"])`},
		{name: "underscore_string_item", body: `value = @Max([1, "1_000"])`},
		{name: "null_before_bad_item", body: `value = @Sum([null, "bad"])`},
		{name: "object_item", body: `value = @Sum([1, {a: 2}])`},
		{name: "nested_array_item", body: `value = @Avg([1, [2, 3]])`},
		{name: "component_item", body: `value = @Min([1, Badge("x")])`},
		{name: "nan_string", body: `value = @Sum([1, "NaN"])`},
		{name: "inf_string", body: `value = @Avg([1, "Infinity"])`},
		{name: "neg_inf_string", body: `value = @Min([1, "-Infinity"])`},
		{name: "overflow_string", body: `value = @Max([1, "1e400"])`},
		{name: "arithmetic_nan", body: `value = @Sum([1, (1e308 * 2) - (1e308 * 2)])`},
		{name: "round_nan", body: `value = @Sum([1, @Round(1.5, 400)])`},
		{name: "state_nan", body: `value = @Sum($vals)`, state: map[string]any{"$vals": []any{1.0, math.NaN()}}},
		{name: "state_pos_inf", body: `value = @Min($vals)`, state: map[string]any{"$vals": []any{1.0, math.Inf(1)}}},
		{name: "state_neg_inf", body: `value = @Max($vals)`, state: map[string]any{"$vals": []any{1.0, math.Inf(-1)}}},
		{name: "custom_fn_nan", body: `value = @Sum([1, @NonFinite("nan")])`},
		{name: "custom_fn_pos_inf", body: `value = @Min([1, @NonFinite("posinf")])`},
		{name: "custom_fn_neg_inf", body: `value = @Max([1, @NonFinite("neginf")])`},
	}
	for _, tc := range edgeCases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, tc.state)
			if got != nil {
				t.Fatalf("%s = %#v, want nil", tc.body, got)
			}
			if len(errs) != 1 || errs[0].Severity == "warning" {
				t.Fatalf("%s expected 1 fatal error, got %+v", tc.body, errs)
			}
		})
	}
}

func TestAggregateOverflowAndLargeMeanStability(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	for _, body := range []string{
		`value = @Sum([1e308, 1e308])`,
		`value = @Sum([-1e308, -1e308])`,
		`value = @Sum([1e308, 1e308, -1e308])`,
	} {
		got, errs := evalAggregateExpr(t, lib, body, nil)
		if got != nil || len(errs) == 0 {
			t.Fatalf("%s = %#v, errs=%+v", body, got, errs)
		}
	}

	repeatMax := func(n int, v float64) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = v
		}
		return out
	}
	nearMax := math.Nextafter(math.MaxFloat64, 0)
	avgCases := []struct {
		name  string
		body  string
		state map[string]any
		want  float64
	}{
		{name: "two_1e308", body: `value = @Avg([1e308, 1e308])`, want: 1e308},
		{name: "unequal_large_avg", body: `value = @Avg($vals)`, state: map[string]any{"$vals": []any{math.Ldexp(1, 1023), math.Ldexp(1, 1023), math.Ldexp(1, 1021)}}, want: math.Ldexp(3, 1021)},
		{name: "two_neg_1e308", body: `value = @Avg([-1e308, -1e308])`, want: -1e308},
		{name: "cancelling_1e308", body: `value = @Avg([1e308, -1e308])`, want: 0},
		{name: "compensated_residual", body: `value = @Avg([1e308, 1, 1e308, -1e308, -1e308])`, want: 0.2},
		{name: "three_max_float64", body: `value = @Avg($vals)`, state: map[string]any{"$vals": repeatMax(3, math.MaxFloat64)}, want: math.MaxFloat64},
		{name: "seven_max_float64", body: `value = @Avg($vals)`, state: map[string]any{"$vals": repeatMax(7, math.MaxFloat64)}, want: math.MaxFloat64},
		{name: "five_neg_max_float64", body: `value = @Avg($vals)`, state: map[string]any{"$vals": repeatMax(5, -math.MaxFloat64)}, want: -math.MaxFloat64},
		{name: "near_max_mixed", body: `value = @Avg($vals)`, state: map[string]any{"$vals": []any{math.MaxFloat64, math.MaxFloat64, nearMax}}, want: math.MaxFloat64},
	}
	for _, tc := range avgCases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, tc.state)
			if len(errs) > 0 {
				t.Fatalf("unexpected errors: %+v", errs)
			}
			num, ok := got.(float64)
			if !ok || !isFiniteNumber(num) {
				t.Fatalf("got non-finite %#v", got)
			}
			if tc.name == "near_max_mixed" {
				if num < nearMax || num > math.MaxFloat64 {
					t.Fatalf("got %g outside [%g, %g]", num, nearMax, math.MaxFloat64)
				}
				return
			}
			if num != tc.want {
				t.Fatalf("got %g, want %g", num, tc.want)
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
		{name: "direct_fail_list_sum", body: `value = @Sum(@FailList())`},
		{name: "direct_fail_list_avg", body: `value = @Avg(@FailList())`},
		{name: "direct_fail_list_min", body: `value = @Min(@FailList())`},
		{name: "direct_fail_list_max", body: `value = @Max(@FailList())`},
		{name: "element_fail_sum", body: `value = @Sum([10, @FailNum(1), 20])`},
		{name: "element_fail_min", body: `value = @Min([10, @FailNum(1)])`},
		{name: "element_fail_in_arithmetic", body: `value = @Sum([10, 1 + @FailNum(1)])`},
		{name: "fail_before_or_fallback", body: `value = @Sum(@FailList() || [1, 2])`},
		{name: "filter_over_fail_list", body: `value = @Sum(@Filter(@FailList(), "", ">", 0))`},
		{name: "each_over_fail_list", body: `value = @Sum(@Each(@FailList(), "x", x * 2))`},
		{name: "each_body_fail", body: `value = @Sum(@Each([1, 2], "x", @FailNum(x)))`},
		{name: "filter_want_fail", body: `value = @Sum(@Filter([1, 2], "", ">", @FailNum(1)))`},
		{name: "nested_aggregate_bad_item", body: `value = @Sum([10, @Avg(["bad"])])`},
		{name: "nested_aggregate_all_null", body: `value = @Sum([10, @Min([null])])`},
		{name: "nested_aggregate_overflow", body: `value = @Max([10, @Sum([1e308, 1e308])])`},
		{name: "unimplemented_fn", body: `value = @Sum([10, @Unimpl()])`},
		{name: "action_only_fn", body: `value = @Sum([10, @ActionOnly()])`},
		{name: "runtime_schema_mismatch", body: "$text = \"text\"\nvalue = @Sum([10, @NeedArg($text)])"},
		{name: "bad_return_schema", body: `value = @Sum([10, @BadReturn()])`},
		{name: "missing_required_arg", body: `value = @Sum([10, @NeedArg($missing)])`},
		{name: "round_wraps_failed_sum", body: `value = @Round(@Sum(["bad"]), 2)`},
		{name: "abs_wraps_failed_min", body: `value = @Abs(@Min(@FailList()))`},
		{name: "floor_wraps_failed_avg", body: `value = @Floor(@Avg([null]))`},
		{name: "ceil_wraps_failed_max", body: `value = @Ceil(@Max([1, "x"]))`},
		{name: "count_wraps_fail_list", body: `value = @Count(@FailList())`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := evalAggregateExpr(t, lib, tc.body, nil)
			if got != nil || len(errs) == 0 {
				t.Fatalf("%s = %#v, errs=%+v", tc.body, got, errs)
			}
		})
	}
}

func TestAggregateErrorsDoNotLeakRawData(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	secrets := []string{"SECRET_TOKEN_98765", "PII_USER_EMAIL@example.com", "123-45-6789", "TOP_SECRET_KEY"}
	bodies := []string{
		`value = @Sum("SECRET_TOKEN_98765")`,
		`value = @Avg([1, "PII_USER_EMAIL@example.com"])`,
		`value = @Min([1, {TOP_SECRET_KEY: "123-45-6789"}])`,
		`value = @Max({TOP_SECRET_KEY: "SECRET_TOKEN_98765"})`,
		`value = @Sum([1, Badge("SECRET_TOKEN_98765")])`,
		`value = @Sum([{TOP_SECRET_KEY: "SECRET_TOKEN_98765"}, {price: 10}].price)`,
	}
	for _, body := range bodies {
		_, errs := evalAggregateExpr(t, lib, body, nil)
		if len(errs) == 0 {
			t.Fatalf("%s expected diagnostic", body)
		}
		for _, err := range errs {
			for _, secret := range secrets {
				if strings.Contains(err.Message, secret) {
					t.Errorf("%s leaked %q in %q", body, secret, err.Message)
				}
			}
		}
	}
}

func TestAggregateSiblingIsolationAndContexts(t *testing.T) {
	lib := newAggregateTestLibrary(t)

	program := lib.Parse(`root = View([@Sum(["bad"]), @Sum([1, 2, 3])])`)
	tree, errs := program.Evaluate(nil)
	if tree == nil || len(errs) != 1 {
		t.Fatalf("tree=%v errs=%+v", tree, errs)
	}
	items := tree.Props.Values["items"].([]any)
	if items[0] != nil || items[1] != 6.0 {
		t.Fatalf("sibling isolation failed: %#v", items)
	}

	rootCond := lib.Parse(`root = @Sum(["bad"]) > 0 ? View([1]) : View([2])`)
	if tree, errs = rootCond.Evaluate(nil); tree == nil || len(errs) == 0 {
		t.Fatalf("rootExpr failure: tree=%v errs=%+v", tree, errs)
	}

	stateProg := lib.Parse("root = View([$ok, $bad, $nested, $empty, $missing])\n$ok = @Sum([1, 2])\n$bad = @Sum([1, \"bad\"])\n$nested = @Sum([1, @Sum([\"bad\"])])\n$empty = @Sum([])\n$missing = @Sum(null)")
	for key, want := range map[string]any{"$ok": 3.0, "$bad": nil, "$nested": nil, "$empty": 0.0, "$missing": nil} {
		if got, _ := stateProg.State.Get(key); got != want {
			t.Fatalf("%s = %#v, want %#v", key, got, want)
		}
	}

	actionProg := lib.Parse(`root = View([Trigger("Go", @Action([@Set($failed, @Sum([10, @FailNum(1)])), @Set($bad, @Sum([10, "x"])), @Set($empty, @Sum([])), @Set($ok, @Sum([10, "5"]))]))])
$failed = 99
$bad = 99
$empty = 99
$ok = 0`)
	session := NewSession()
	session.Load(actionProg)
	tree, _ = session.Render()
	action, _ := tree.Props.Values["items"].([]any)[0].(*Element).Props.Get("action")
	session.Trigger("Go", "", action)
	for key, want := range map[string]any{"$failed": nil, "$bad": nil, "$empty": 0.0, "$ok": 15.0} {
		if got, _ := session.Get(key); got != want {
			t.Fatalf("%s = %#v, want %#v", key, got, want)
		}
	}

	budgetProg := lib.Parse(`root = View([@Sum([1, 2, 3])])`)
	var budgetErrs []Error
	budget := 1
	ctx := budgetProg.context(nil, &budgetErrs)
	ctx.budget = &budget
	sumNode := budgetProg.Root.Props.Values["items"].([]any)[0].(*node)
	if got := ctx.evaluate(sumNode, false); got != nil || len(budgetErrs) == 0 {
		t.Fatalf("budget exhaustion gave %#v, errs=%+v", got, budgetErrs)
	}
}

func TestFunctionTypedArrayParamsBlockPruningOnBothPaths(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	calls := 0
	var lastExtraPresent bool
	var lastFallback []any
	lib.RegisterFunction("NumStat", func(args *Object) (any, error) {
		calls++
		vals, _ := args.Values["values"].([]any)
		_, lastExtraPresent = args.Get("extra")
		lastFallback, _ = args.Values["fallback"].([]any)
		total := 0.0
		for _, v := range vals {
			total += v.(float64)
		}
		return total, nil
	})

	for _, expr := range []string{
		`@NumStat([1, "bad", 3])`,
		`@NumStat([1, null, 3])`,
		`@RowStat([{n: 1}, {n: "bad"}])`,
		`@RowStat([{n: 1}, null])`,
	} {
		calls = 0
		prog := lib.Parse("root = View([" + expr + "])")
		if len(prog.Errors) == 0 {
			t.Fatalf("%s expected parse error", expr)
		}
		tree, _ := prog.Evaluate(nil)
		if calls != 0 {
			t.Fatalf("%s invoked function despite invalid literal array", expr)
		}
		if got := tree.Props.Values["items"].([]any)[0]; got != nil {
			t.Fatalf("%s = %#v, want nil", expr, got)
		}
	}

	runtimeBad := []struct {
		name  string
		body  string
		state map[string]any
	}{
		{name: "runtime_string_item", body: `value = @NumStat($vals)`, state: map[string]any{"$vals": []any{1.0, "bad", 3.0}}},
		{name: "runtime_null_item", body: `value = @NumStat($vals)`, state: map[string]any{"$vals": []any{1.0, nil, 3.0}}},
		{name: "runtime_nan_item", body: `value = @NumStat($vals)`, state: map[string]any{"$vals": []any{1.0, math.NaN(), 3.0}}},
		{name: "runtime_inf_item", body: `value = @NumStat($vals)`, state: map[string]any{"$vals": []any{1.0, math.Inf(1), 3.0}}},
		{name: "runtime_row_bad_item", body: `value = @RowStat($rows)`, state: map[string]any{"$rows": []any{func() *Object { o := NewObject(); o.Set("n", 1.0); return o }(), func() *Object { o := NewObject(); o.Set("n", "bad"); return o }()}}},
		{name: "runtime_nested_fail_in_array", body: `value = @NumStat([1, @FailNum(1), 3])`},
		{name: "runtime_bad_wrapped_by_sum", body: `value = @Sum([10, @NumStat($vals)])`, state: map[string]any{"$vals": []any{1.0, "bad", 3.0}}},
	}
	for _, tc := range runtimeBad {
		t.Run(tc.name, func(t *testing.T) {
			calls = 0
			got, errs := evalAggregateExpr(t, lib, tc.body, tc.state)
			if calls != 0 {
				t.Fatalf("%s invoked function despite invalid runtime array", tc.body)
			}
			if got != nil || len(errs) == 0 {
				t.Fatalf("%s = %#v, errs=%+v", tc.body, got, errs)
			}
		})
	}

	calls = 0
	if got, errs := evalAggregateExpr(t, lib, `value = @NumStat([])`, nil); got != 0.0 || len(errs) != 0 || calls != 1 {
		t.Fatalf("literal empty array: got=%#v errs=%+v calls=%d", got, errs, calls)
	}
	calls = 0
	if got, errs := evalAggregateExpr(t, lib, `value = @NumStat($vals)`, map[string]any{"$vals": []any{}}); got != 0.0 || len(errs) != 0 || calls != 1 {
		t.Fatalf("runtime empty array: got=%#v errs=%+v calls=%d", got, errs, calls)
	}

	calls = 0
	optLit := lib.Parse(`root = View([@NumStat([2, 3], [1, "bad"], [1, "bad"])])`)
	tree, _ := optLit.Evaluate(nil)
	if got := tree.Props.Values["items"].([]any)[0]; got != 5.0 || calls != 1 || lastExtraPresent || len(lastFallback) != 1 || lastFallback[0] != 5.0 {
		t.Fatalf("literal optional/default: got=%#v calls=%d extra=%v fallback=%#v", got, calls, lastExtraPresent, lastFallback)
	}
	calls = 0
	got, errs := evalAggregateExpr(t, lib, `value = @NumStat([2, 3], $bad, $bad)`, map[string]any{"$bad": []any{1.0, "bad"}})
	if got != 5.0 || calls != 1 || lastExtraPresent || len(lastFallback) != 1 || lastFallback[0] != 5.0 || len(errs) == 0 {
		t.Fatalf("runtime optional/default: got=%#v calls=%d extra=%v fallback=%#v errs=%+v", got, calls, lastExtraPresent, lastFallback, errs)
	}

	rackProg := lib.Parse(`root = View([Rack([Badge("a"), "not-a-badge", Badge("b")])])`)
	tree, _ = rackProg.Evaluate(nil)
	rack := tree.Props.Values["items"].([]any)[0].(*Element)
	if children := rack.Props.Values["children"].([]any); len(children) != 2 {
		t.Fatalf("component soft-degradation broken: got %d children", len(children))
	}
	slotProg := lib.Parse(`root = View([@SlotCount([Badge("a"), "not-a-badge", Badge("b")])])`)
	tree, _ = slotProg.Evaluate(nil)
	if got := tree.Props.Values["items"].([]any)[0]; got != 2.0 {
		t.Fatalf("component-slot function soft-degradation broken: got %#v", got)
	}
}

func TestFunctionMissingRequiredAndExtremeInputs(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	lib.RegisterFunction("NumStat", func(args *Object) (any, error) {
		vals, _ := args.Values["values"].([]any)
		return float64(len(vals)), nil
	})

	if got, errs := evalAggregateExpr(t, lib, `value = @ReqDefault($missing)`, nil); got != 42.0 || len(errs) != 0 {
		t.Fatalf("required with default: got=%#v errs=%+v", got, errs)
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @NumStat([1, 2], $missing)`, nil); got != 2.0 || len(errs) != 0 {
		t.Fatalf("optional null param: got=%#v errs=%+v", got, errs)
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @NeedArg($missing)`, nil); got != nil || len(errs) != 0 {
		t.Fatalf("standalone runtime null required param: got=%#v errs=%+v", got, errs)
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @NumStat([10, @NeedArg($missing)])`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("nested runtime null required param in function: got=%#v errs=%+v", got, errs)
	}

	secret := strings.Repeat("SECRET_PAYLOAD_", 64)
	litEnum := lib.Parse(`root = View([@PickMode("` + secret + `")])`)
	if len(litEnum.Errors) == 0 {
		t.Fatal("expected literal enum error")
	}
	for _, err := range litEnum.Errors {
		if strings.Contains(err.Message, "SECRET_PAYLOAD_") {
			t.Fatalf("literal enum error echoed secret: %q", err.Message)
		}
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @PickMode($secret)`, map[string]any{"$secret": secret}); got != nil || len(errs) == 0 {
		t.Fatalf("runtime enum: got=%#v errs=%+v", got, errs)
	} else {
		for _, err := range errs {
			if strings.Contains(err.Message, "SECRET_PAYLOAD_") {
				t.Fatalf("runtime enum error echoed secret: %q", err.Message)
			}
		}
	}

	huge := make([]any, 2000)
	for i := range huge {
		huge[i] = secret
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @NumStat($huge)`, map[string]any{"$huge": huge}); got != nil || len(errs) != 1 {
		t.Fatalf("huge invalid array: got=%#v errs=%d", got, len(errs))
	} else if strings.Contains(errs[0].Message, "SECRET_PAYLOAD_") {
		t.Fatalf("huge array error echoed secret: %q", errs[0].Message)
	}

	many := make([]any, 500)
	for i := range many {
		many[i] = float64(i)
	}
	if got, errs := evalAggregateExpr(t, lib, `value = @Each($many, "x", @Sum([x, null]))`, map[string]any{"$many": many}); len(got.([]any)) != 500 || len(errs) != 1 || errs[0].Severity != "warning" {
		t.Fatalf("warning dedup over large set: len=%d errs=%+v", len(got.([]any)), errs)
	}
}
