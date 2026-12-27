package genuikit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestDiagnosticsRedactRawValuesPreserveUTF8AndKeepCauseVisible(t *testing.T) {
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

	longUTF8Field := strings.Repeat("销售额指标", 80)
	collector := newIssues("GroupBy")
	collector.add(longUTF8Field, "unparseable numeric value", 0, "string")
	utf8Msg := collector.err().Error()
	if !utf8.ValidString(utf8Msg) {
		t.Fatalf("truncated diagnostic is invalid UTF-8: %q", utf8Msg)
	}
	if !strings.Contains(utf8Msg, "unparseable numeric value") {
		t.Fatalf("long field path crowded out root cause: %q", utf8Msg)
	}

	many := newIssues("TestOp")
	for i := 0; i < 40; i++ {
		many.add(fmt.Sprintf("中文路径_%02d_长字段", i), "unparseable numeric value", i, "string")
	}
	bounded := many.err().Error()
	if !utf8.ValidString(bounded) {
		t.Fatalf("multi-issue diagnostic is invalid UTF-8: %q", bounded)
	}
	if utf8.RuneCountInString(bounded) > maxErrorRunes {
		t.Fatalf("error rune count %d exceeded cap %d: %q", utf8.RuneCountInString(bounded), maxErrorRunes, bounded)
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
	_, err := dataFunctions["Pivot"](arguments{object("rows", sparse, "rowKey", "r", "colKey", "c", "field", "v")})
	if err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("sparse 400x400 Pivot: err = %v, want cell limit error", err)
	}
}

func TestPathsLiteralSpecialColumnsArrayLengthAndSafeSet(t *testing.T) {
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

	specialRows := []any{
		object("team.name", "a", "rate[%]", 2.0, "v1.0.", 10.0),
		object("team.name", "a", "rate[%]", 3.0, "v1.0.", 20.0),
	}
	if out, err := dataFunctions["GroupBy"](arguments{object("rows", specialRows, "key", "team.name", "field", "rate[%]")}); err != nil || encoded(out) != `[{"key":"a","value":5}]` {
		t.Fatalf("GroupBy literal bracket column = (%s, %v)", encoded(out), err)
	}
	if out, err := dataFunctions["Cumulative"](arguments{object("rows", specialRows, "field", "rate[%]")}); err != nil || encoded(out) != `[{"team.name":"a","rate[%]":2,"v1.0.":10},{"team.name":"a","rate[%]":5,"v1.0.":20}]` {
		t.Fatalf("Cumulative literal bracket column = (%s, %v)", encoded(out), err)
	}
	if out, err := dataFunctions["Top"](arguments{object("rows", specialRows, "field", "v1.0.", "n", 1.0)}); err != nil || encoded(out) != `[{"team.name":"a","rate[%]":3,"v1.0.":20}]` {
		t.Fatalf("Top literal trailing-dot column = (%s, %v)", encoded(out), err)
	}
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("team", "a")}, "key", "rate[%]")}); err == nil {
		t.Fatal("missing non-existent bracket path should still fail")
	}

	if _, err := dataFunctions["Cumulative"](arguments{object("rows", []any{object("items", []any{1.0, 2.0})}, "field", "items.length")}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("Cumulative on array length: err = %v, want read-only error", err)
	}
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("items", []any{10.0, 20.0})}, "key", "items.01")}); err == nil {
		t.Fatal("non-canonical numeric key items.01 on array should fail")
	}
	if got, ok, reason := compilePath("01").read(object("01", "ok")); !ok || reason != "" || got != "ok" {
		t.Fatalf("object key 01 = (%v, %v, %q), want ok", got, ok, reason)
	}

	orig := object("id", 1.0, "items", []any{1.0, 2.0}, "a", 42.0, "meta", object("note", "hi"), "rate[%]", 5.0)
	for _, badTarget := range []string{"", "items.length", "items[5]", "items.01", "a.b", "items..0"} {
		if _, err := listFunctions["Update"](arguments{object(
			"list", []any{orig}, "field", "id", "value", 1.0, "setField", badTarget, "setValue", 99.0,
		)}); err == nil {
			t.Errorf("Update with bad setField %q unexpectedly succeeded", badTarget)
		}
	}
	if got, err := listFunctions["Update"](arguments{object(
		"list", []any{orig}, "field", "id", "value", 1.0, "setField", "rate[%]", "setValue", nil,
	)}); err != nil || encoded(got) != `[{"id":1,"items":[1,2],"a":42,"meta":{"note":"hi"},"rate[%]":null}]` {
		t.Fatalf("Update existing literal key to null = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Update"](arguments{object(
		"list", []any{orig}, "field", "id", "value", 1.0, "setField", "meta.note", "setValue", nil,
	)}); err != nil || encoded(got) != `[{"id":1,"items":[1,2],"a":42,"meta":{"note":null},"rate[%]":5}]` {
		t.Fatalf("Update nested field to null = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Update"](arguments{object(
		"list", []any{orig}, "field", "id", "value", 1.0, "setField", "items[0]", "setValue", nil,
	)}); err != nil || encoded(got) != `[{"id":1,"items":[null,2],"a":42,"meta":{"note":"hi"},"rate[%]":5}]` {
		t.Fatalf("Update array element to null = (%s, %v)", encoded(got), err)
	}
	withEmptyKey := object("id", 1.0, "", "old")
	if got, err := listFunctions["Update"](arguments{object(
		"list", []any{withEmptyKey}, "field", "id", "value", 1.0, "setField", "", "setValue", "new",
	)}); err != nil || encoded(got) != `[{"id":1,"":"new"}]` {
		t.Fatalf("Update existing empty literal key = (%s, %v)", encoded(got), err)
	}
	if encoded(orig) != `{"id":1,"items":[1,2],"a":42,"meta":{"note":"hi"},"rate[%]":5}` {
		t.Fatalf("Update mutated original input: %s", encoded(orig))
	}

	deep := strings.Repeat("a.", maxPathDepth+1) + "b"
	if _, err := dataFunctions["GroupBy"](arguments{object("rows", []any{object("a", object("b", 1.0))}, "key", deep)}); err == nil || !strings.Contains(err.Error(), "maximum depth") {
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

func TestRemoveUpdateFindExplicitNullAndPathSemantics(t *testing.T) {
	hetero := []any{
		42.0,
		object("id", 1.0),
		object("id", 2.0, "tag", nil),
		object("id", 3.0, "tag", "x"),
		object("id", 4.0, "items", []any{nil, 2.0}),
		object("id", 5.0, "rate[%]", nil),
	}

	if got, err := listFunctions["Remove"](arguments{object("list", hetero, "field", "tag", "value", nil)}); err != nil || len(got.([]any)) != 5 || strings.Contains(encoded(got), `"id":2`) {
		t.Fatalf("Remove explicit null tag = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Remove"](arguments{object("list", hetero, "field", "a..b", "value", nil)}); err != nil || len(got.([]any)) != len(hetero) {
		t.Fatalf("Remove invalid path should not match null: (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Remove"](arguments{object("list", hetero, "field", "items[5]", "value", nil)}); err != nil || len(got.([]any)) != len(hetero) {
		t.Fatalf("Remove out-of-bounds index should not match null: (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Remove"](arguments{object("list", hetero, "field", "items[0]", "value", nil)}); err != nil || len(got.([]any)) != 5 || strings.Contains(encoded(got), `"id":4`) {
		t.Fatalf("Remove explicit array element null = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Remove"](arguments{object("list", []any{1.0, nil, "a"}, "field", "", "value", nil)}); err != nil || encoded(got) != `[1,"a"]` {
		t.Fatalf("Remove empty path element null = (%s, %v)", encoded(got), err)
	}

	if got, err := listFunctions["Find"](arguments{object("list", hetero, "field", "tag", "value", nil)}); err != nil || encoded(got) != `{"id":2,"tag":null}` {
		t.Fatalf("Find explicit null tag = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Find"](arguments{object("list", hetero, "field", "a..b", "value", nil)}); err != nil || got != nil {
		t.Fatalf("Find invalid path should return nil: (%v, %v)", got, err)
	}
	if got, err := listFunctions["Find"](arguments{object("list", hetero, "field", "rate[%]", "value", nil)}); err != nil || encoded(got) != `{"id":5,"rate[%]":null}` {
		t.Fatalf("Find literal bracket key null in hetero list = (%s, %v)", encoded(got), err)
	}
	if got, err := listFunctions["Find"](arguments{object("list", hetero, "field", "items.length", "value", 2.0)}); err != nil || encoded(got) != `{"id":4,"items":[null,2]}` {
		t.Fatalf("Find array length = (%s, %v)", encoded(got), err)
	}

	before := encoded(hetero)
	updated, err := listFunctions["Update"](arguments{object("list", hetero, "field", "tag", "value", nil, "setField", "tag", "setValue", "none")})
	if err != nil {
		t.Fatalf("Update explicit null tag: %v", err)
	}
	if got := encoded(updated); !strings.Contains(got, `{"id":2,"tag":"none"}`) || !strings.Contains(got, `{"id":1}`) || !strings.Contains(got, `{"id":3,"tag":"x"}`) {
		t.Fatalf("Update explicit null tag changed wrong rows: %s", got)
	}
	if got, err := listFunctions["Update"](arguments{object("list", hetero, "field", "a..b", "value", nil, "setField", "tag", "setValue", "bad")}); err != nil || encoded(got) != before {
		t.Fatalf("Update invalid match path changed rows: (%s, %v)", encoded(got), err)
	}
	if encoded(hetero) != before {
		t.Fatalf("operations mutated original input: %s", encoded(hetero))
	}
}

func TestWindowLocalityConstantInvariantsCancellationAndHistogramKeys(t *testing.T) {
	localOut, err := dataFunctions["MovingAvg"](arguments{object(
		"rows", []any{1e308, 1e-300, 1e-300},
		"field", "",
		"window", 2.0,
	)})
	if err != nil {
		t.Fatalf("MovingAvg window locality failed: %v", err)
	}
	localList := localOut.([]any)
	if localList[0].(float64) != 1e308 || localList[2].(float64) != 1e-300 {
		t.Fatalf("disjoint window affected by distant 1e308: %v", localList)
	}

	w1Out, err := dataFunctions["MovingAvg"](arguments{object(
		"rows", []any{1e308, 5e-324},
		"field", "",
		"window", 1.0,
	)})
	if err != nil {
		t.Fatalf("MovingAvg window=1 failed: %v", err)
	}
	w1List := w1Out.([]any)
	if w1List[0].(float64) != 1e308 || w1List[1].(float64) != 5e-324 {
		t.Fatalf("MovingAvg window=1 altered values: %v", w1List)
	}

	for _, c := range []float64{5e-324, 1e-300, 0.1, 1.0, 1e308, math.MaxFloat64} {
		constSeq := []any{c, c, c, c}
		mOut, err := dataFunctions["MovingAvg"](arguments{object("rows", constSeq, "field", "", "window", 3.0)})
		if err != nil {
			t.Fatalf("MovingAvg constant %v: %v", c, err)
		}
		for i, item := range mOut.([]any) {
			if item.(float64) != c {
				t.Errorf("MovingAvg constant %v at %d = %v", c, i, item)
			}
		}
		sOut, err := dataFunctions["Stats"](arguments{object("values", constSeq)})
		if err != nil {
			t.Fatalf("Stats constant %v: %v", c, err)
		}
		obj := sOut.(*openuilang.Object)
		if obj.Values["mean"].(float64) != c || obj.Values["median"].(float64) != c || obj.Values["stdev"].(float64) != 0 {
			t.Errorf("Stats constant %v = %s", c, encoded(sOut))
		}
	}

	cancelOut, err := dataFunctions["MovingAvg"](arguments{object("rows", []any{1e16, 1.0, 1.0, 1.0}, "field", "", "window", 2.0)})
	if err != nil || cancelOut.([]any)[2].(float64) != 1.0 || cancelOut.([]any)[3].(float64) != 1.0 {
		t.Fatalf("MovingAvg cancellation = (%v, %v)", cancelOut, err)
	}

	cancelAvg, err := dataFunctions["GroupBy"](arguments{object(
		"rows", []any{object("k", "a", "v", 1e308), object("k", "a", "v", 1.0), object("k", "a", "v", -1e308)},
		"key", "k", "field", "v", "agg", "avg",
	)})
	if err != nil {
		t.Fatalf("GroupBy cancellation avg failed: %v", err)
	}
	gotCancelAvg := cancelAvg.([]any)[0].(*openuilang.Object).Values["value"].(float64)
	if math.Abs(gotCancelAvg-1.0/3.0) > 1e-12 {
		t.Fatalf("GroupBy cancellation avg = %v, want %v", gotCancelAvg, 1.0/3.0)
	}

	n := 10000
	large := make([]any, n)
	for i := range large {
		large[i] = float64(i + 1)
	}
	largeOut, err := dataFunctions["MovingAvg"](arguments{object("rows", large, "field", "", "window", 5000.0)})
	if err != nil {
		t.Fatalf("MovingAvg large series failed: %v", err)
	}
	largeList := largeOut.([]any)
	if math.Abs(largeList[0].(float64)-1.0) > 1e-9 ||
		math.Abs(largeList[4999].(float64)-2500.5) > 1e-9 ||
		math.Abs(largeList[n-1].(float64)-7500.5) > 1e-9 {
		t.Fatalf("MovingAvg large invariants failed: first=%v mid=%v last=%v", largeList[0], largeList[4999], largeList[n-1])
	}

	for _, tc := range []struct {
		values []any
		mean   float64
		stdev  float64
		tol    float64
	}{
		{[]any{-1e308, 1e308}, 0, 1e308, 1e295},
		{[]any{1e308, 1.0, -1e308}, 1.0 / 3.0, math.Sqrt(2.0/3.0) * 1e308, 1e295},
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

	for _, tc := range []struct {
		name   string
		values []any
		bins   float64
	}{
		{"tiny_sub_1e100", []any{1e-120, 2e-120}, 3},
		{"narrow_around_one", []any{1.0, 1.0 + 1e-14}, 4},
		{"large_finite_span", []any{0.0, 1e308}, 4},
		{"wide_extreme", []any{-1e308, 1e308}, 4},
		{"single_bin_overflow_span", []any{-1e308, 1e308}, 1},
		{"single_bin_subnormal", []any{0.0, 5e-324}, 1},
		{"large_singleton", []any{1e200, 1e200}, 3},
	} {
		histOut, err := dataFunctions["Histogram"](arguments{object("values", tc.values, "bins", tc.bins)})
		if err != nil {
			t.Fatalf("Histogram %s failed: %v", tc.name, err)
		}
		bins := histOut.([]any)
		seen := map[string]bool{}
		var prev float64
		total := 0.0
		for i, b := range bins {
			obj := b.(*openuilang.Object)
			key := obj.Values["key"].(string)
			val := obj.Values["value"].(float64)
			total += val
			if seen[key] {
				t.Fatalf("Histogram %s duplicate key %q in %s", tc.name, key, encoded(histOut))
			}
			seen[key] = true
			parsed, err := strconv.ParseFloat(key, 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
				t.Fatalf("Histogram %s non-finite key %q", tc.name, key)
			}
			if i > 0 && !(parsed > prev) {
				t.Fatalf("Histogram %s keys not strictly increasing: %v then %v (%s)", tc.name, prev, parsed, encoded(histOut))
			}
			prev = parsed
		}
		if total != float64(len(tc.values)) {
			t.Fatalf("Histogram %s count conservation = %v, want %d", tc.name, total, len(tc.values))
		}
	}

	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{1e16, 1e16 + 2}, "bins", 5.0)}); err == nil {
		t.Error("Histogram unresolvable float64 range should fail instead of producing duplicate keys")
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{math.MaxFloat64, math.MaxFloat64}, "bins", 3.0)}); err == nil {
		t.Error("Histogram MaxFloat64 singleton should fail")
	}
	if _, err := dataFunctions["Histogram"](arguments{object("values", []any{0.0, 5e-324}, "bins", 3.0)}); err == nil {
		t.Error("Histogram subnormal zero-width should fail")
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
}

func TestJoinEncodingAndScalarIntegrity(t *testing.T) {
	shared := object("b", 2.0, "a", 1.0)
	for _, tc := range []struct {
		name string
		args *openuilang.Object
		want string
	}{
		{"empty_list", object("list", []any{}), ""},
		{"all_nulls_and_typed_nil", object("list", []any{nil, (*openuilang.Object)(nil)}), ""},
		{"ordinary_strings_and_empty_string", object("list", []any{"", "x", true, 42.0}, "sep", "|"), "|x|true|42"},
		{"object_key_order_and_nested_null", object("list", []any{object("b", 2.0, "a", nil)}), `{"b":2,"a":null}`},
		{"shared_non_cyclic_object", object("list", []any{shared, shared}), `{"b":2,"a":1}, {"b":2,"a":1}`},
		{"field_path_read", object("list", []any{object("m", object("n", "a")), object("m", object("n", nil)), object("m", object("n", "b"))}, "sep", "/", "field", "m.n"), "a/b"},
	} {
		got, err := textFunctions["Join"](arguments{tc.args})
		if err != nil || got != tc.want {
			t.Errorf("%s: got (%v, %v), want %q", tc.name, got, err, tc.want)
		}
	}

	secret := "SECRET_JOIN_VALUE_8842"
	cyclicObj := object("label", secret)
	cyclicObj.Set("self", cyclicObj)
	cyclicSlice := []any{nil}
	cyclicSlice[0] = cyclicSlice
	dag := object("v", secret)
	for i := 0; i < 25; i++ {
		dag = object("l", dag, "r", dag)
	}
	bigStr := strings.Repeat("x", maxJoinBytes/2+1)

	for _, tc := range []struct {
		name string
		list []any
	}{
		{"scalar_nan", []any{"a", math.NaN(), "b"}},
		{"scalar_pos_inf", []any{math.Inf(1)}},
		{"scalar_neg_inf", []any{math.Inf(-1)}},
		{"object_nested_nan", []any{"a", object("label", secret, "bad", math.NaN())}},
		{"array_nested_inf", []any{[]any{1.0, math.Inf(1)}}},
		{"scalar_unsupported", []any{&openuilang.Element{Type: "Text"}}},
		{"nested_unsupported", []any{object("el", &openuilang.Element{Type: "Text"})}},
		{"cyclic_object", []any{cyclicObj}},
		{"cyclic_slice", []any{cyclicSlice}},
		{"shared_dag_blowup", []any{dag}},
		{"scalar_total_limit", []any{bigStr, bigStr}},
	} {
		got, err := textFunctions["Join"](arguments{object("list", tc.list)})
		if err == nil || got != nil {
			t.Errorf("%s: got (%v, %v), want nil with diagnostic error", tc.name, got, err)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("%s: error leaked raw value: %q", tc.name, err.Error())
		}
		if !utf8.ValidString(err.Error()) || utf8.RuneCountInString(err.Error()) > maxErrorRunes {
			t.Errorf("%s: error invalid UTF-8 or unbounded: %q", tc.name, err.Error())
		}
	}
}

func BenchmarkMovingAvgLargeWindow(b *testing.B) {
	values := make([]float64, 10000)
	for i := range values {
		values[i] = float64(i + 1)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := slidingWindowAvg(values, 5000); !ok {
			b.Fatal("slidingWindowAvg failed")
		}
	}
}
