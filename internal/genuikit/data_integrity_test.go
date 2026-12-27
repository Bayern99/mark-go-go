package genuikit

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestAggregationsRejectSilentDataLossAndZeroing(t *testing.T) {
	env := fixedEnv(0)

	for _, expr := range []string{
		`@GroupBy([{team: "a", n: 1}, {n: 2}], "team", "n")`,
		`@GroupBy([{team: "a", n: 1}], "team", "amt")`,
		`@GroupBy([{team: "a", n: 1}, {team: "a", n: null}], "team", "n")`,
		`@GroupBy([{team: "a", n: 1}, {team: "a", n: "N/A"}], "team", "n", "avg")`,
		`@GroupBy([{k: {a: 1}, n: 1}], "k", "n")`,
		`@GroupBy([{k: [1, 2], n: 1}], "k", "n")`,
		`@GroupBy([{k: "Unknown", n: 1}, {k: null, n: 2}], "k", "n")`,
		`@Pivot([{d: "Mon", who: "x", n: 1}, {d: "Mon", who: "y"}], "d", "who", "n")`,
		`@Pivot([{d: "Mon", who: "x", n: "bad"}], "d", "who", "n")`,
		`@Bucket([{on: "2026-10-05", n: 1}, {on: "TBD", n: 2}], "on", "day", "n")`,
		`@Bucket([{on: "2026-10-05", n: 1}, {on: null, n: 2}], "on", "day", "n")`,
		`@Bucket([{on: "2026-10-05", n: "bad"}], "on", "day", "n")`,
		`@Cumulative([{n: 1}, {n: null}, {n: 3}], "n")`,
		`@Cumulative([{n: 1}, {n: "bad"}], "n")`,
		`@MovingAvg([10, null, 20], "", 2)`,
		`@MovingAvg([1, 2, 3], "", 1.5)`,
		`@Stats([1, null, 3])`,
		`@Histogram([1, null, 3], 2)`,
		`@Histogram([1, 2, 3], 2.5)`,
		`@Histogram([1, 2, 3], 2, 10, 5)`,
		`@Histogram([1, 2, 3], 2, 5, 5)`,
		`@Top([{n: 10}, {n: "N/A"}], "n", 2)`,
		`@Top([{n: 10}, {}], "n", 2)`,
		`@Top([{n: 10}], "n", -1)`,
	} {
		got, problems := evalWithProblems(t, env, expr)
		if got != "null" || len(problems) == 0 {
			t.Errorf("%s: got %s, problems %v, want null with error", expr, got, problems)
		}
	}
}

func TestDiagnosticsRedactRawValuesAndBoundLength(t *testing.T) {
	secret := "SECRET_PATIENT_TOKEN_99481"
	_, err := dataFunctions["GroupBy"](arguments{object(
		"rows", []any{
			object("team", "a", "n", secret),
			object("team", "a", "n", "OTHER_SECRET_771"),
		},
		"key", "team",
		"field", "n",
	)})
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if strings.Contains(msg, secret) || strings.Contains(msg, "OTHER_SECRET_771") {
		t.Fatalf("error echoed raw row content: %q", msg)
	}
	if !strings.Contains(msg, "2 rows") || !strings.Contains(msg, "string") {
		t.Fatalf("expected row count and type in %q", msg)
	}

	env := fixedEnv(0)
	_, err = env.dateFunctions()["FormatDate"](arguments{object("date", secret)})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("date error echoed raw content: %v", err)
	}

	_, err = dataFunctions["Pivot"](arguments{object(
		"rows", []any{
			object("d", "Mon", "who", secret, "n", 1.0),
			object("d", "Mon", "who", "key", "n", 2.0),
		},
		"rowKey", "d",
		"colKey", "who",
		"field", "n",
	)})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("Pivot error leaked dynamic category: %v", err)
	}

	collector := newIssues("TestOp")
	for i := 0; i < 40; i++ {
		collector.add(fmt.Sprintf("field_%02d_long_name", i), "unparseable numeric value", i, "string")
	}
	bounded := collector.err().Error()
	if len(bounded) > maxErrorLen {
		t.Fatalf("error length %d exceeded cap %d: %q", len(bounded), maxErrorLen, bounded)
	}
}

func TestValidInputsMixedNumbersEmptyCollectionsAndOptionalValues(t *testing.T) {
	env := fixedEnv(0)

	for _, tc := range []struct{ expr, want string }{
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
		{`@Top([{n: "10", id: 1}, {n: 5, id: 2}, {n: null, id: 3}], "n", 3)`, `[{"n":"10","id":1},{"n":5,"id":2},{"n":null,"id":3}]`},
		{`@GroupBy([{k: 1, n: 2}, {k: "1", n: 3}, {k: true, n: 4}, {k: "true", n: 5}], "k", "n")`, `[{"key":1,"value":2},{"key":"1","value":3},{"key":true,"value":4},{"key":"true","value":5}]`},
		{`@Change(50, 0)`, `null`},
	} {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s\n got %s (problems: %v)\nwant %s", tc.expr, got, problems, tc.want)
		}
	}
}

func TestPivotConflictsAndSparseOutputBound(t *testing.T) {
	for _, rows := range [][]any{
		{object("d", "Mon", "who", "key", "n", 5.0)},
		{object("d", "Mon", "who", 1.0, "n", 2.0), object("d", "Mon", "who", "1", "n", 3.0)},
		{object("d", "Mon", "who", true, "n", 2.0), object("d", "Mon", "who", "true", "n", 3.0)},
		{object("d", "Mon", "who", "Unknown", "n", 2.0), object("d", "Mon", "who", nil, "n", 3.0)},
		{object("d", "Unknown", "who", "x", "n", 2.0), object("d", "", "who", "x", "n", 3.0)},
	} {
		if _, err := dataFunctions["Pivot"](arguments{object("rows", rows, "rowKey", "d", "colKey", "who", "field", "n")}); err == nil {
			t.Errorf("expected Pivot conflict error for %s", encoded(rows))
		}
	}

	sparse := make([]any, 400)
	for i := range sparse {
		sparse[i] = object("r", fmt.Sprintf("r%d", i), "c", fmt.Sprintf("c%d", i), "v", 1.0)
	}
	start := time.Now()
	_, err := dataFunctions["Pivot"](arguments{object("rows", sparse, "rowKey", "r", "colKey", "c", "field", "v")})
	if err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("sparse 400x400 Pivot: err = %v, want cell limit error", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("sparse Pivot check took too long: %v", time.Since(start))
	}
}

func TestPathsArrayLengthDepthBoundsAndSafeSet(t *testing.T) {
	env := fixedEnv(0)

	for _, tc := range []struct{ expr, want string }{
		{`@GroupBy([{meta: {dept: "eng"}, vals: [10, 20]}, {meta: {dept: "eng"}, vals: [5, 30]}], "meta.dept", "vals[0]")`, `[{"key":"eng","value":15}]`},
		{`@GroupBy([{items: [1, 2]}, {items: [3, 4, 5]}], "items.length")`, `[{"key":2,"value":1},{"key":3,"value":1}]`},
		{`@GroupBy([[1, 2], [3]], "length")`, `[{"key":2,"value":1},{"key":1,"value":1}]`},
		{`@Top([{id: 1, items: [1]}, {id: 2, items: [1, 2, 3]}], "items.length", 1)`, `[{"id":2,"items":[1,2,3]}]`},
		{`@Cumulative([{m: {v: 1, tag: "a"}}, {m: {v: 2, tag: "b"}}], "m.v")`, `[{"m":{"v":1,"tag":"a"}},{"m":{"v":3,"tag":"b"}}]`},
		{`@MovingAvg([{pts: [2, 100]}, {pts: [4, 200]}, {pts: [6, 300]}], "pts[0]", 2)`, `[{"pts":[2,100]},{"pts":[3,200]},{"pts":[5,300]}]`},
		{`@Cumulative([[1, 10], [2, 20]], "0")`, `[[1,10],[3,20]]`},
	} {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s\n got %s (problems: %v)\nwant %s", tc.expr, got, problems, tc.want)
		}
	}

	if _, err := dataFunctions["Cumulative"](arguments{object("rows", []any{object("items", []any{1.0, 2.0})}, "field", "items.length")}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("Cumulative on array length: err = %v, want read-only error", err)
	}
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("items", []any{10.0, 20.0})}, "key", "items.01")}); err == nil {
		t.Fatal("non-canonical numeric key items.01 on array should fail")
	}
	if got := read(object("01", "ok"), "01"); got != "ok" {
		t.Fatalf("object key 01 = %v, want ok", got)
	}

	orig := object("items", []any{1.0, 2.0}, "a", 42.0)
	for _, badTarget := range []string{"items.length", "items[5]", "a.b", "items..0"} {
		updated := withField(orig, badTarget, 99.0)
		if encoded(updated) != encoded(orig) {
			t.Fatalf("withField(%q) mutated or fabricated column: got %s, want %s", badTarget, encoded(updated), encoded(orig))
		}
	}

	deep := strings.Repeat("a.", maxPathDepth+1) + "b"
	if _, err := compilePath(deep); err == nil || !strings.Contains(err.Error(), "maximum depth") {
		t.Fatalf("excessive path depth: err = %v", err)
	}

	nested := []any{object("m", object("v", 1.0, "keep", "x"))}
	if _, err := dataFunctions["Cumulative"](arguments{object("rows", nested, "field", "m.v")}); err != nil {
		t.Fatal(err)
	}
	if encoded(nested) != `[{"m":{"v":1,"keep":"x"}}]` {
		t.Fatalf("Cumulative mutated input: %s", encoded(nested))
	}
}

func TestMovingAvgLinearScalePrecisionAndNumericalSafety(t *testing.T) {
	n := 10000
	large := make([]any, n)
	for i := range large {
		large[i] = float64(i + 1)
	}
	start := time.Now()
	out, err := dataFunctions["MovingAvg"](arguments{object("rows", large, "field", "", "window", 5000.0)})
	if err != nil {
		t.Fatalf("MovingAvg large workload failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("MovingAvg N=10000 window=5000 took %v, expected linear time", elapsed)
	}
	list := out.([]any)
	wantLast := 7500.5
	if got := list[n-1].(float64); math.Abs(got-wantLast) > 1e-9 {
		t.Fatalf("MovingAvg last = %v, want %v", got, wantLast)
	}

	cancelOut, err := dataFunctions["MovingAvg"](arguments{object("rows", []any{1e16, 1.0, 1.0, 1.0}, "field", "", "window", 2.0)})
	if err != nil {
		t.Fatalf("MovingAvg cancellation check failed: %v", err)
	}
	cancelList := cancelOut.([]any)
	if cancelList[2].(float64) != 1.0 || cancelList[3].(float64) != 1.0 {
		t.Fatalf("MovingAvg suffered cancellation drift: %v", cancelList)
	}

	extremeOut, err := dataFunctions["MovingAvg"](arguments{object("rows", []any{1e308, 1e308}, "field", "", "window", 2.0)})
	if err != nil || extremeOut.([]any)[1].(float64) != 1e308 {
		t.Fatalf("MovingAvg extreme = (%v, %v)", extremeOut, err)
	}

	if _, err := dataFunctions["Cumulative"](arguments{object("rows", []any{1e308, 1e308}, "field", "")}); err == nil {
		t.Error("Cumulative overflow should fail")
	}
	if got, err := dataFunctions["Change"](arguments{object("current", 1e308, "previous", -1e308)}); err != nil || got != 200.0 {
		t.Errorf("Change(1e308, -1e308) = (%v, %v), want 200", got, err)
	}
	if _, err := dataFunctions["Change"](arguments{object("current", math.NaN(), "previous", 0.0)}); err == nil {
		t.Error("Change(NaN, 0) should fail")
	}

	for _, tc := range []struct {
		values []any
		mean   float64
		stdev  float64
		tol    float64
	}{
		{[]any{1e308, 1e308}, 1e308, 0, 1e295},
		{[]any{-1e308, 1e308}, 0, 1e308, 1e295},
		{[]any{1e200, 2e200}, 1.5e200, 5e199, 1e187},
		{[]any{1e-200, 2e-200}, 1.5e-200, 5e-201, 1e-213},
		{[]any{1e9 + 1, 1e9 + 2, 1e9 + 3}, 1e9 + 2, math.Sqrt(2.0 / 3.0), 1e-9},
	} {
		statsOut, err := dataFunctions["Stats"](arguments{object("values", tc.values)})
		if err != nil {
			t.Fatalf("Stats(%v): %v", tc.values, err)
		}
		obj := statsOut.(*openuilang.Object)
		if math.Abs(obj.Values["mean"].(float64)-tc.mean) > tc.tol || math.Abs(obj.Values["stdev"].(float64)-tc.stdev) > tc.tol {
			t.Errorf("Stats(%v) = %s", tc.values, encoded(statsOut))
		}
	}

	wideHist, err := dataFunctions["Histogram"](arguments{object("values", []any{-1e308, 1e308}, "bins", 4.0)})
	if err != nil || len(wideHist.([]any)) != 4 {
		t.Fatalf("Histogram wide = (%v, %v)", wideHist, err)
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{math.MaxFloat64, math.MaxFloat64}, "bins", 3.0)}); err == nil {
		t.Error("Histogram MaxFloat64 singleton should fail")
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{0.0, 5e-324}, "bins", 3.0)}); err == nil {
		t.Error("Histogram subnormal zero-width should fail")
	}
}
