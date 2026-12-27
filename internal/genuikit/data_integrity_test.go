package genuikit

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestAggregationsRejectSilentDataLossAndZeroing(t *testing.T) {
	env := fixedEnv(0)

	badExprs := []struct {
		name string
		expr string
	}{
		{"groupby_missing_key", `@GroupBy([{team: "a", n: 1}, {n: 2}], "team", "n")`},
		{"groupby_wrong_field_typo", `@GroupBy([{team: "a", n: 1}], "team", "amt")`},
		{"groupby_null_metric", `@GroupBy([{team: "a", n: 1}, {team: "a", n: null}], "team", "n")`},
		{"groupby_unparseable_metric", `@GroupBy([{team: "a", n: 1}, {team: "a", n: "N/A"}], "team", "n", "avg")`},
		{"groupby_object_key", `@GroupBy([{k: {a: 1}, n: 1}, {k: {b: 2}, n: 2}], "k", "n")`},
		{"groupby_array_key", `@GroupBy([{k: [1, 2], n: 1}], "k", "n")`},
		{"groupby_literal_unknown_conflict", `@GroupBy([{k: "Unknown", n: 1}, {k: null, n: 2}], "k", "n")`},
		{"pivot_missing_value", `@Pivot([{d: "Mon", who: "x", n: 1}, {d: "Mon", who: "y"}], "d", "who", "n")`},
		{"pivot_unparseable_value", `@Pivot([{d: "Mon", who: "x", n: "bad"}], "d", "who", "n")`},
		{"bucket_unparseable_date", `@Bucket([{on: "2026-10-05", n: 1}, {on: "TBD", n: 2}], "on", "day", "n")`},
		{"bucket_null_date", `@Bucket([{on: "2026-10-05", n: 1}, {on: null, n: 2}], "on", "day", "n")`},
		{"bucket_missing_date_field", `@Bucket([{on: "2026-10-05", n: 1}], "date", "day", "n")`},
		{"bucket_unparseable_metric", `@Bucket([{on: "2026-10-05", n: "bad"}], "on", "day", "n")`},
		{"cumulative_null_value", `@Cumulative([{n: 1}, {n: null}, {n: 3}], "n")`},
		{"cumulative_unparseable_value", `@Cumulative([{n: 1}, {n: "bad"}], "n")`},
		{"cumulative_missing_field", `@Cumulative([{n: 1}, {}], "n")`},
		{"movingavg_null_value", `@MovingAvg([10, null, 20], "", 2)`},
		{"movingavg_unparseable_value", `@MovingAvg([{n: 10}, {n: "10px"}], "n", 2)`},
		{"movingavg_fractional_window", `@MovingAvg([1, 2, 3], "", 1.5)`},
		{"stats_null_element", `@Stats([1, null, 3])`},
		{"histogram_null_element", `@Histogram([1, null, 3], 2)`},
		{"histogram_fractional_bins", `@Histogram([1, 2, 3], 2.5)`},
		{"histogram_inverted_bounds", `@Histogram([1, 2, 3], 2, 10, 5)`},
		{"histogram_equal_explicit_bounds", `@Histogram([1, 2, 3], 2, 5, 5)`},
		{"top_unparseable_value", `@Top([{n: 10}, {n: "N/A"}], "n", 2)`},
		{"top_missing_field", `@Top([{n: 10}, {}], "n", 2)`},
		{"top_negative_n", `@Top([{n: 10}], "n", -1)`},
		{"top_fractional_n", `@Top([{n: 10}], "n", 1.5)`},
	}

	for _, tc := range badExprs {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != "null" || len(problems) == 0 {
			t.Errorf("%s: got %s, problems %v, want null with diagnostic error", tc.name, got, problems)
		}
	}
}

func TestValidInputsMixedNumbersEmptyCollectionsAndOptionalValues(t *testing.T) {
	env := fixedEnv(0)

	cases := []struct {
		expr string
		want string
	}{
		{`@GroupBy([], "team", "n")`, `[]`},
		{`@Pivot([], "d", "who", "n")`, `[]`},
		{`@Bucket([], "on", "day", "n")`, `[]`},
		{`@Top([], "n", 3)`, `[]`},
		{`@Between([], "n", 1, 10)`, `[]`},
		{`@Cumulative([], "n")`, `[]`},
		{`@MovingAvg([], "n", 2)`, `[]`},
		{`@Histogram([], 2)`, `[{"key":"0","value":0},{"key":"0.5","value":0}]`},
		{`@Stats([])`, `{"count":0,"min":0,"max":0,"mean":0,"median":0,"stdev":0}`},
		{`@GroupBy([{team: "a", n: 2}, {team: "a", n: " 3.5 "}, {team: "b", n: "-1"}], "team", "n")`, `[{"key":"a","value":5.5},{"key":"b","value":-1}]`},
		{`@Pivot([{d: "Mon", who: "x", n: "2"}, {d: "Mon", who: "y", n: 4}, {d: "Tue", who: "x", n: 6}], "d", "who", "n", "avg")`, `[{"key":"Mon","x":2,"y":4},{"key":"Tue","x":6,"y":null}]`},
		{`@Bucket([{on: "2026-10-05", n: "2"}, {on: "2026-10-05", n: 3}], "on", "day", "n")`, `[{"key":"2026-10-05","value":5}]`},
		{`@Top([{n: "10", id: 1}, {n: 5, id: 2}, {n: null, id: 3}], "n", 3)`, `[{"n":"10","id":1},{"n":5,"id":2},{"n":null,"id":3}]`},
		{`@Cumulative([{n: "1.5"}, {n: 2.5}], "n")`, `[{"n":1.5},{"n":4}]`},
		{`@MovingAvg([{n: "2"}, {n: 6}], "n", 2)`, `[{"n":2},{"n":4}]`},
		{`@GroupBy([{k: 1, n: 2}, {k: "1", n: 3}, {k: true, n: 4}, {k: "true", n: 5}], "k", "n")`, `[{"key":1,"value":2},{"key":"1","value":3},{"key":true,"value":4},{"key":"true","value":5}]`},
		{`@Change(50, 0)`, `null`},
	}
	for _, tc := range cases {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s\n got %s (problems: %v)\nwant %s", tc.expr, got, problems, tc.want)
		}
	}
}

func TestPivotPreventsRowIDAndColumnCollisions(t *testing.T) {
	conflicts := []struct {
		name string
		rows []any
	}{
		{
			name: "col_named_key",
			rows: []any{object("d", "Mon", "who", "key", "n", 5.0)},
		},
		{
			name: "number_and_string_same_col",
			rows: []any{
				object("d", "Mon", "who", 1.0, "n", 2.0),
				object("d", "Mon", "who", "1", "n", 3.0),
			},
		},
		{
			name: "bool_and_string_same_col",
			rows: []any{
				object("d", "Mon", "who", true, "n", 2.0),
				object("d", "Mon", "who", "true", "n", 3.0),
			},
		},
		{
			name: "literal_unknown_and_null_col",
			rows: []any{
				object("d", "Mon", "who", "Unknown", "n", 2.0),
				object("d", "Mon", "who", nil, "n", 3.0),
			},
		},
		{
			name: "literal_unknown_and_empty_row",
			rows: []any{
				object("d", "Unknown", "who", "x", "n", 2.0),
				object("d", "", "who", "x", "n", 3.0),
			},
		},
	}

	for _, tc := range conflicts {
		_, err := dataFunctions["Pivot"](arguments{object(
			"rows", tc.rows,
			"rowKey", "d",
			"colKey", "who",
			"field", "n",
		)})
		if !HasIssueCode(err, IssueKeyConflict) {
			t.Errorf("%s: err = %v, want %s", tc.name, err, IssueKeyConflict)
		}
	}

	out, err := dataFunctions["Pivot"](arguments{object(
		"rows", []any{
			object("d", 1.0, "who", "x", "n", 2.0),
			object("d", "1", "who", "x", "n", 3.0),
		},
		"rowKey", "d",
		"colKey", "who",
		"field", "n",
	)})
	if err != nil || encoded(out) != `[{"key":1,"x":2},{"key":"1","x":3}]` {
		t.Fatalf("Pivot distinct rowKey types = (%s, %v)", encoded(out), err)
	}
}

func TestNestedFieldsArrayPathsLiteralKeysAndImmutability(t *testing.T) {
	env := fixedEnv(0)

	cases := []struct {
		expr string
		want string
	}{
		{
			`@GroupBy([{meta: {dept: "eng"}, vals: [10, 20]}, {meta: {dept: "eng"}, vals: [5, 30]}], "meta.dept", "vals[0]")`,
			`[{"key":"eng","value":15}]`,
		},
		{
			`@Pivot([{meta: {day: "Mon", who: "x"}, metrics: [1, 2]}, {meta: {day: "Mon", who: "y"}, metrics: [3, 4]}], "meta.day", "meta.who", "metrics.1")`,
			`[{"key":"Mon","x":2,"y":4}]`,
		},
		{
			`@Cumulative([{m: {v: 1, tag: "a"}}, {m: {v: 2, tag: "b"}}], "m.v")`,
			`[{"m":{"v":1,"tag":"a"}},{"m":{"v":3,"tag":"b"}}]`,
		},
		{
			`@MovingAvg([{pts: [2, 100]}, {pts: [4, 200]}, {pts: [6, 300]}], "pts[0]", 2)`,
			`[{"pts":[2,100]},{"pts":[3,200]},{"pts":[5,300]}]`,
		},
		{
			`@Cumulative([[1, 10], [2, 20]], "0")`,
			`[[1,10],[3,20]]`,
		},
		{
			`@Between([{meta: {at: "2026-10-10"}}, {meta: {at: "2026-10-20"}}], "meta.at", "2026-10-01", "2026-10-15")`,
			`[{"meta":{"at":"2026-10-10"}}]`,
		},
	}
	for _, tc := range cases {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s\n got %s (problems: %v)\nwant %s", tc.expr, got, problems, tc.want)
		}
	}

	nestedInput := []any{
		object("m", object("v", 1.0, "keep", "x"), "arr", []any{10.0, 20.0}),
		object("m", object("v", 2.0, "keep", "y"), "arr", []any{30.0, 40.0}),
	}
	if _, err := dataFunctions["Cumulative"](arguments{object("rows", nestedInput, "field", "m.v")}); err != nil {
		t.Fatal(err)
	}
	if _, err := dataFunctions["MovingAvg"](arguments{object("rows", nestedInput, "field", "arr[0]", "window", 2.0)}); err != nil {
		t.Fatal(err)
	}
	if encoded(nestedInput) != `[{"m":{"v":1,"keep":"x"},"arr":[10,20]},{"m":{"v":2,"keep":"y"},"arr":[30,40]}]` {
		t.Fatalf("input mutated by Cumulative/MovingAvg: %s", encoded(nestedInput))
	}

	literalRows := []any{
		object("a.b", "g1", "c.d", 2.0),
		object("a.b", "g1", "c.d", 3.0),
	}
	litOut, err := dataFunctions["GroupBy"](arguments{object("rows", literalRows, "key", "a.b", "field", "c.d")})
	if err != nil || encoded(litOut) != `[{"key":"g1","value":5}]` {
		t.Fatalf("literal dotted keys = (%s, %v)", encoded(litOut), err)
	}

	for _, badPath := range []string{".a", "a.", "a..b", "a[]", "a[-1]", "a[0", "a[0]b", "a[01]"} {
		if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{}, "key", badPath)}); !HasIssueCode(err, IssueInvalidPath) {
			t.Errorf("bad path %q: err = %v, want %s", badPath, err, IssueInvalidPath)
		}
	}
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("items", []any{1.0})}, "key", "items.name")}); !HasIssueCode(err, IssueInvalidPath) {
		t.Errorf("non-index on array: err = %v, want %s", err, IssueInvalidPath)
	}
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("items", object("0", 1.0))}, "key", "items[0]")}); !HasIssueCode(err, IssueInvalidPath) {
		t.Errorf("bracket index on object: err = %v, want %s", err, IssueInvalidPath)
	}
}

func TestNumericalSafetyOverflowUnderflowAndNonFinite(t *testing.T) {
	if _, err := dataFunctions["Cumulative"](arguments{object("rows", []any{1e308, 1e308}, "field", "")}); !HasIssueCode(err, IssueNumericOverflow) {
		t.Errorf("Cumulative overflow: err = %v, want %s", err, IssueNumericOverflow)
	}

	avgOut, err := dataFunctions["MovingAvg"](arguments{object("rows", []any{1e308, 1e308}, "field", "", "window", 2.0)})
	if err != nil {
		t.Fatalf("MovingAvg large finite values failed: %v", err)
	}
	avgList := avgOut.([]any)
	if avgList[1].(float64) != 1e308 {
		t.Fatalf("MovingAvg([1e308, 1e308], 2) = %v, want 1e308", avgList)
	}

	if got, err := dataFunctions["Change"](arguments{object("current", 1e308, "previous", -1e308)}); err != nil || got != 200.0 {
		t.Errorf("Change(1e308, -1e308) = (%v, %v), want 200", got, err)
	}
	if _, err := dataFunctions["Change"](arguments{object("current", 1e308, "previous", 1e-10)}); !HasIssueCode(err, IssueNumericOverflow) {
		t.Errorf("Change(1e308, 1e-10): err = %v, want %s", err, IssueNumericOverflow)
	}
	if _, err := dataFunctions["Change"](arguments{object("current", math.NaN(), "previous", 0.0)}); !HasIssueCode(err, IssueNonFiniteNumber) {
		t.Errorf("Change(NaN, 0): err = %v, want %s", err, IssueNonFiniteNumber)
	}

	for _, tc := range []struct {
		name   string
		values []any
		mean   float64
		median float64
		stdev  float64
		tol    float64
	}{
		{"large_equal", []any{1e308, 1e308}, 1e308, 1e308, 0, 1e295},
		{"large_opposite", []any{-1e308, 1e308}, 0, 0, 1e308, 1e295},
		{"large_variance", []any{1e200, 2e200}, 1.5e200, 1.5e200, 5e199, 1e187},
		{"tiny_variance", []any{1e-200, 2e-200}, 1.5e-200, 1.5e-200, 5e-201, 1e-213},
		{"shifted_precision", []any{1e9 + 1, 1e9 + 2, 1e9 + 3}, 1e9 + 2, 1e9 + 2, math.Sqrt(2.0 / 3.0), 1e-9},
	} {
		out, err := dataFunctions["Stats"](arguments{object("values", tc.values)})
		if err != nil {
			t.Fatalf("Stats %s failed: %v", tc.name, err)
		}
		obj := out.(*openuilang.Object)
		meanVal, _ := obj.Get("mean")
		medianVal, _ := obj.Get("median")
		stdevVal, _ := obj.Get("stdev")
		if math.Abs(meanVal.(float64)-tc.mean) > tc.tol {
			t.Errorf("Stats %s mean = %v, want %v", tc.name, meanVal, tc.mean)
		}
		if math.Abs(medianVal.(float64)-tc.median) > tc.tol {
			t.Errorf("Stats %s median = %v, want %v", tc.name, medianVal, tc.median)
		}
		if math.Abs(stdevVal.(float64)-tc.stdev) > tc.tol {
			t.Errorf("Stats %s stdev = %v, want %v", tc.name, stdevVal, tc.stdev)
		}
	}

	if _, err := dataFunctions["Stats"](arguments{object("values", []any{1.0, math.NaN()})}); !HasIssueCode(err, IssueNonFiniteNumber) {
		t.Errorf("Stats with NaN: err = %v, want %s", err, IssueNonFiniteNumber)
	}
	if _, err := dataFunctions["Stats"](arguments{object("values", []any{1.0, math.Inf(1)})}); !HasIssueCode(err, IssueNonFiniteNumber) {
		t.Errorf("Stats with Inf: err = %v, want %s", err, IssueNonFiniteNumber)
	}

	wideHist, err := dataFunctions["Histogram"](arguments{object("values", []any{-1e308, 1e308}, "bins", 4.0)})
	if err != nil {
		t.Fatalf("Histogram wide range failed: %v", err)
	}
	bins := wideHist.([]any)
	if len(bins) != 4 {
		t.Fatalf("Histogram wide range len = %d, want 4", len(bins))
	}
	totalCount := 0.0
	for _, b := range bins {
		obj := b.(*openuilang.Object)
		key, _ := obj.Get("key")
		val, _ := obj.Get("value")
		if strings.Contains(key.(string), "Inf") || strings.Contains(key.(string), "NaN") {
			t.Fatalf("Histogram produced non-finite bin key %q", key)
		}
		totalCount += val.(float64)
	}
	if totalCount != 2 {
		t.Fatalf("Histogram wide range count sum = %v, want 2", totalCount)
	}

	singletonHist, err := dataFunctions["Histogram"](arguments{object("values", []any{1e200, 1e200}, "bins", 3.0)})
	if err != nil || len(singletonHist.([]any)) != 3 {
		t.Fatalf("Histogram large singleton = (%v, %v)", singletonHist, err)
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{math.MaxFloat64, math.MaxFloat64}, "bins", 3.0)}); !HasIssueCode(err, IssueNumericOverflow) {
		t.Errorf("Histogram MaxFloat64 singleton: err = %v, want %s", err, IssueNumericOverflow)
	}

	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{0.0, 5e-324}, "bins", 3.0)}); !HasIssueCode(err, IssueNumericOverflow) {
		t.Errorf("Histogram subnormal underflow width: err = %v, want %s", err, IssueNumericOverflow)
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{1.0, 2.0}, "bins", 2.0, "min", math.NaN())}); !HasIssueCode(err, IssueNonFiniteNumber) {
		t.Errorf("Histogram NaN min: err = %v, want %s", err, IssueNonFiniteNumber)
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{5.0, 10.0}, "bins", 2.0, "min", 20.0)}); !HasIssueCode(err, IssueInvalidArgument) {
		t.Errorf("Histogram min > dataMax: err = %v, want %s", err, IssueInvalidArgument)
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{5.0, 10.0}, "bins", 2.0, "max", 1.0)}); !HasIssueCode(err, IssueInvalidArgument) {
		t.Errorf("Histogram max < dataMin: err = %v, want %s", err, IssueInvalidArgument)
	}
}

func TestComposableDiagnosticsReportCountsAndMultipleIssues(t *testing.T) {
	_, err := dataFunctions["GroupBy"](arguments{object(
		"rows", []any{
			object("n", 1.0),
			object("team", "a", "n", "bad1"),
			object("team", "a", "n", "bad2"),
			object("team", "a", "n", "bad3"),
			object("team", "a", "n", "bad4"),
		},
		"key", "team",
		"field", "n",
	)})
	if err == nil {
		t.Fatal("expected composed diagnostic error")
	}
	var diagErr *DiagnosticError
	if !errors.As(err, &diagErr) {
		t.Fatalf("expected *DiagnosticError, got %T: %v", err, err)
	}
	if !diagErr.HasCode(IssueMissingField) || !diagErr.HasCode(IssueInvalidNumber) {
		t.Fatalf("expected both missing_field and invalid_number, got %+v", diagErr.Issues)
	}
	msg := err.Error()
	if !strings.Contains(msg, "4 rows") || !strings.Contains(msg, "+1 more") {
		t.Fatalf("expected bounded sample count summary in %q", msg)
	}

	env := fixedEnv(0)
	fns := env.dateFunctions()
	_, err = fns["AddDays"](arguments{object("date", "03/04/2026", "days", 1.5)})
	if !HasIssueCode(err, IssueAmbiguousDate) || !HasIssueCode(err, IssueInvalidArgument) {
		t.Fatalf("expected composed date + offset diagnostics, got %v", err)
	}
}

func TestStatsAndHistogramProperties(t *testing.T) {
	datasets := [][]any{
		{1.0},
		{-5.0, -5.0, -5.0},
		{-100.5, 0.0, 12.25, 42.0, 999.75},
		{1e-10, 2e-10, 3e-10, 4e-10},
	}

	for _, values := range datasets {
		out, err := dataFunctions["Stats"](arguments{object("values", values)})
		if err != nil {
			t.Fatalf("Stats(%v): %v", values, err)
		}
		obj := out.(*openuilang.Object)
		minV := obj.Values["min"].(float64)
		maxV := obj.Values["max"].(float64)
		meanV := obj.Values["mean"].(float64)
		medV := obj.Values["median"].(float64)
		stdV := obj.Values["stdev"].(float64)
		if !(minV <= medV && medV <= maxV) {
			t.Errorf("median invariant failed for %v: min=%v med=%v max=%v", values, minV, medV, maxV)
		}
		if !(minV <= meanV && meanV <= maxV) {
			t.Errorf("mean invariant failed for %v: min=%v mean=%v max=%v", values, minV, meanV, maxV)
		}
		if stdV < 0 || math.IsNaN(stdV) || math.IsInf(stdV, 0) {
			t.Errorf("stdev invariant failed for %v: stdev=%v", values, stdV)
		}

		for _, binCount := range []float64{1, 3, 7} {
			hist, err := dataFunctions["Histogram"](arguments{object("values", values, "bins", binCount)})
			if err != nil {
				t.Fatalf("Histogram(%v, %v): %v", values, binCount, err)
			}
			bins := hist.([]any)
			if len(bins) != int(binCount) {
				t.Errorf("Histogram bin count = %d, want %d", len(bins), int(binCount))
			}
			sum := 0.0
			for _, b := range bins {
				sum += b.(*openuilang.Object).Values["value"].(float64)
			}
			if sum != float64(len(values)) {
				t.Errorf("Histogram count conservation failed for %v: got %v, want %d", values, sum, len(values))
			}
		}
	}
}
