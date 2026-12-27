package openuilang

import (
	"errors"
	"math"
	"math/rand/v2"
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
			"PickMode": {"params": {"type": "object", "properties": {"mode": {"enum": ["fast", "slow"]}}, "required": ["mode"]}},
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
	lib.RegisterFunction("FailNum", func(*Object) (any, error) { return nil, errors.New("numeric call failed") })
	lib.RegisterFunction("FailList", func(*Object) (any, error) { return nil, errors.New("series call failed") })
	lib.RegisterFunction("NonFinite", func(args *Object) (any, error) {
		switch args.Values["kind"] {
		case "nan":
			return math.NaN(), nil
		case "posinf":
			return math.Inf(1), nil
		default:
			return math.Inf(-1), nil
		}
	})
	lib.RegisterFunction("NeedArg", func(args *Object) (any, error) { return args.Values["x"].(float64) * 2, nil })
	lib.RegisterFunction("ReqDefault", func(args *Object) (any, error) { return args.Values["x"].(float64), nil })
	lib.RegisterFunction("RowStat", func(args *Object) (any, error) { return float64(len(args.Values["rows"].([]any))), nil })
	lib.RegisterFunction("SlotCount", func(args *Object) (any, error) { return float64(len(args.Values["nodes"].([]any))), nil })
	lib.RegisterFunction("PickMode", func(args *Object) (any, error) { return args.Values["mode"], nil })
	lib.RegisterFunction("BadReturn", func(*Object) (any, error) { return "not-a-number", nil })
	lib.RegisterActionFunction("ActionOnly", func(*Object) (any, error) { return 7.0, nil })
	return lib
}

func stateMap(values map[string]any) StateReader {
	if values == nil {
		return nil
	}
	return func(name string) (any, bool) { v, ok := values[name]; return v, ok }
}

func evalExpr(t *testing.T, lib *Library, body string, state map[string]any) (any, []Error) {
	t.Helper()
	program := lib.Parse("root = View([value])\n" + body)
	if len(program.Errors) > 0 {
		t.Fatalf("parse errors for %q: %+v", body, program.Errors)
	}
	tree, errs := program.Evaluate(stateMap(state))
	if tree == nil {
		t.Fatalf("nil tree for %q: %+v", body, errs)
	}
	return tree.Props.Values["items"].([]any)[0], errs
}

func TestAggregateNumericProperties(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	rng := rand.New(rand.NewPCG(7, 42))
	scales := []float64{1, 1e-6, 1e6, 1e150, 1e307, math.MaxFloat64}
	for trial := 0; trial < 40; trial++ {
		n := 1 + rng.IntN(8)
		scale := scales[trial%len(scales)]
		vals := make([]any, n)
		rev := make([]any, n)
		for i := 0; i < n; i++ {
			v := (rng.Float64()*2 - 1) * scale
			vals[i], rev[n-1-i] = v, v
		}
		state := map[string]any{"$a": vals, "$b": rev}
		got, errs := evalExpr(t, lib, `value = [@Min($a), @Avg($a), @Max($a), @Min($b), @Max($b), @Sum($a)]`, state)
		res := got.([]any)
		lo, avg, hi := res[0].(float64), res[1].(float64), res[2].(float64)
		if !isFiniteNumber(lo) || !isFiniteNumber(avg) || !isFiniteNumber(hi) || lo > avg || avg > hi {
			t.Fatalf("trial %d violated Min<=Avg<=Max: %v", trial, res[:3])
		}
		if lo != res[3].(float64) || hi != res[4].(float64) {
			t.Fatalf("trial %d Min/Max not permutation invariant", trial)
		}
		if sumVal, ok := res[5].(float64); ok {
			if !isFiniteNumber(sumVal) {
				t.Fatalf("trial %d non-finite Sum: %v", trial, sumVal)
			}
			if len(errs) != 0 {
				t.Fatalf("trial %d unexpected errs on finite Sum: %+v", trial, errs)
			}
		} else if len(errs) == 0 {
			t.Fatalf("trial %d overflowed Sum without error", trial)
		}
	}

	for _, count := range []int{2, 3, 5, 7} {
		for _, edge := range []float64{math.MaxFloat64, -math.MaxFloat64, math.Ldexp(1, 1023)} {
			rep := make([]any, count)
			for i := range rep {
				rep[i] = edge
			}
			if got, errs := evalExpr(t, lib, `value = @Avg($v)`, map[string]any{"$v": rep}); got != edge || len(errs) != 0 {
				t.Fatalf("Avg(%d x %g) = %#v, errs=%+v", count, edge, got, errs)
			}
		}
	}
	if got, errs := evalExpr(t, lib, `value = @Avg([1e308, 1, 1e308, -1e308, -1e308])`, nil); got != 0.2 || len(errs) != 0 {
		t.Fatalf("compensated residual Avg = %#v, errs=%+v", got, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @Sum([1e308, 1e308])`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("Sum overflow = %#v, errs=%+v", got, errs)
	}
}

func TestRoundAndNumericBuiltinProperties(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	negZero := math.Copysign(0, -1)
	if !math.Signbit(negZero) {
		t.Fatal("expected signed negative zero")
	}
	inputs := []float64{
		0, negZero, 2.5, -2.5, -0.5, math.Nextafter(0.5, 0), math.Nextafter(-0.5, -1),
		1.234, -5.678, float64(1<<52 + 1), -float64(1<<52 + 1),
		math.SmallestNonzeroFloat64, 1e-320, 1e20, 1e308, 1.5e308, math.MaxFloat64, -math.MaxFloat64,
	}
	decimals := []float64{-400, -308, -2, 0, 1, 2, 15, 308, 323, 400}
	for _, x := range inputs {
		for _, d := range decimals {
			got, errs := evalExpr(t, lib, `value = @Round($x, $d)`, map[string]any{"$x": x, "$d": d})
			if got == nil {
				if len(errs) == 0 {
					t.Fatalf("Round(%g, %g) returned nil without error", x, d)
				}
				continue
			}
			num := got.(float64)
			if !isFiniteNumber(num) || len(errs) != 0 {
				t.Fatalf("Round(%g, %g) = %#v errs=%+v", x, d, got, errs)
			}
			if d >= 0 && x == math.Trunc(x) && num != x {
				t.Fatalf("Round(%g, %g) altered exact integer to %g", x, d, num)
			}
		}
	}

	checks := []struct {
		body  string
		state map[string]any
		want  float64
	}{
		{body: `value = @Round(2.5) + @Round(-2.5)`, want: 1},
		{body: `value = @Round($x)`, state: map[string]any{"$x": math.Nextafter(0.5, 0)}, want: 0},
		{body: `value = @Round($x)`, state: map[string]any{"$x": float64(1<<52 + 1)}, want: float64(1<<52 + 1)},
		{body: `value = @Round(1234, -2)`, want: 1200},
		{body: `value = @Round(123, -400)`, want: 0},
		{body: `value = @Round(1e308, 2)`, want: 1e308},
		{body: `value = @Round(1.5, 400)`, want: 1.5},
		{body: `value = @Round(null) + @Abs(null) + @Floor(null) + @Ceil(null)`, want: 0},
		{body: `value = @Floor(1.9) + @Ceil(1.1) + @Abs(-1)`, want: 4},
	}
	for _, tc := range checks {
		if got, errs := evalExpr(t, lib, tc.body, tc.state); got != tc.want || len(errs) != 0 {
			t.Fatalf("%s = %#v (want %v), errs=%+v", tc.body, got, tc.want, errs)
		}
	}
	if got, errs := evalExpr(t, lib, `value = @Round([1.234, [5.678]], 1)`, nil); len(errs) != 0 || got.([]any)[0] != 1.2 || got.([]any)[1].([]any)[0] != 5.7 {
		t.Fatalf("nested Round = %#v errs=%+v", got, errs)
	}
	for _, body := range []string{`value = @Round($z)`, `value = @Round($z, 2)`, `value = @Abs($z)`} {
		got, errs := evalExpr(t, lib, body, map[string]any{"$z": negZero})
		num, ok := got.(float64)
		if !ok || num != 0 || math.Signbit(num) || len(errs) != 0 {
			t.Fatalf("%s on -0 = %#v (signbit=%v) errs=%+v", body, got, math.Signbit(num), errs)
		}
	}

	for _, body := range []string{
		`value = @Round(1.5e308, -308)`,
		`value = @Round(1.5, 1e308 * 2)`,
		`value = @Round(1e308 * 2, 2)`,
		`value = @Round([1.2, "Infinity"], 1)`,
		`value = @Abs(1e308 * 2)`,
		`value = @Floor("Infinity")`,
		`value = @Ceil($nan)`,
	} {
		got, errs := evalExpr(t, lib, body, map[string]any{"$nan": math.NaN()})
		if got != nil || len(errs) == 0 {
			t.Fatalf("%s = %#v, errs=%+v", body, got, errs)
		}
	}
}

func TestFaultPropagationAcrossOperatorsAndIsolation(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	badSources := []string{`@Sum(["bad"])`, `@FailNum(1)`, `@Round(1.5e308, -308)`}
	templates := []string{
		`-X`, `!X`, `X + 1`, `1 + X`, `"n=" + X`, `X + "n"`,
		`10 - X`, `X * 2`, `10 / X`, `10 % X`,
		`X == 0`, `X == null`, `X <= 0`, `X > 0`,
		`X || 42`, `X && 42`, `true && X`, `false || X`,
		`X ? "a" : "b"`, `(X > 0) ? "a" : "b"`, `[1, 2][X]`,
	}
	for _, src := range badSources {
		for _, tmpl := range templates {
			body := "value = " + strings.ReplaceAll(tmpl, "X", src)
			got, errs := evalExpr(t, lib, body, nil)
			if got != nil || len(errs) == 0 {
				t.Fatalf("%s = %#v, errs=%+v", body, got, errs)
			}
		}
	}

	if got, errs := evalExpr(t, lib, `value = @Each(@FailList(), "x", x).length`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("failed Each.length = %#v, errs=%+v", got, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @Round(@Sum(["bad"]), 2)`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("Round(failed Sum) = %#v, errs=%+v", got, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @Count(@FailList())`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("Count(failed list) = %#v, errs=%+v", got, errs)
	}

	safeCases := []struct {
		body string
		want any
	}{
		{body: `value = (1 + 2 * 3) + (7 / 0) + (7 % 0) + (-"3") + (null + 5) + @Count("x")`, want: 9.0},
		{body: `value = "a" + 1 + null`, want: "a1"},
		{body: `value = null || "fallback"`, want: "fallback"},
		{body: `value = false && @FailNum(1)`, want: false},
		{body: `value = (true ? 7 : @FailNum(1))`, want: 7.0},
		{body: `value = [1, 2] || [@FailNum(1)]`, want: 2},
		{body: `value = @First([]) == null`, want: true},
		{body: `value = !null`, want: true},
		{body: `value = -null`, want: 0.0},
		{body: `value = null ? "a" : "b"`, want: "b"},
		{body: `value = @NeedArg($missing) || "fallback"`, want: "fallback"},
		{body: `value = @NeedArg($missing) ? "yes" : "no"`, want: "no"},
		{body: `value = @NeedArg($missing) == null`, want: true},
		{body: `value = @Sum([]) + @Avg([]) + @Min([]) + @Max([]) + @Sum([0, 0])`, want: 0.0},
		{body: "value = @Sum([\"2\", \"-3.5\", \" 10 \", \"\u00a012\", \"1e2\", \"0x10\", true, false])", want: 137.5},
	}
	for _, tc := range safeCases {
		got, errs := evalExpr(t, lib, tc.body, nil)
		if len(errs) != 0 {
			t.Fatalf("%s unexpected errs: %+v", tc.body, errs)
		}
		if tc.body == `value = [1, 2] || [@FailNum(1)]` {
			if len(got.([]any)) != 2 {
				t.Fatalf("%s = %#v", tc.body, got)
			}
			continue
		}
		if got != tc.want {
			t.Fatalf("%s = %#v, want %#v", tc.body, got, tc.want)
		}
	}

	warnCases := []struct {
		body string
		want any
	}{
		{body: `value = @Sum([1, "2", true, null])`, want: 4.0},
		{body: `value = "n=" + @Sum([1, null])`, want: "n=1"},
		{body: `value = -@Sum([1, null])`, want: -1.0},
		{body: `value = @Sum([1, null]) > 0 ? "pos" : "neg"`, want: "pos"},
		{body: `value = @Round(@Sum([1.234, null, 5.678]), 2)`, want: 6.91},
	}
	for _, tc := range warnCases {
		got, errs := evalExpr(t, lib, tc.body, nil)
		if got != tc.want || len(errs) != 1 || errs[0].Severity != "warning" || errs[0].Code != "missing-values" {
			t.Fatalf("%s = %#v errs=%+v", tc.body, got, errs)
		}
	}

	prog := lib.Parse(`root = View([@Sum(["bad"]) + 1, @Sum([1, 2, 3]) + 1])`)
	tree, errs := prog.Evaluate(nil)
	items := tree.Props.Values["items"].([]any)
	if items[0] != nil || items[1] != 7.0 || len(errs) != 1 {
		t.Fatalf("sibling isolation failed: items=%#v errs=%+v", items, errs)
	}

	rootCond := lib.Parse(`root = @Sum(["bad"]) > 0 ? View([1]) : View([2])`)
	if tree, errs = rootCond.Evaluate(nil); tree != nil || len(errs) == 0 {
		t.Fatalf("failed rootExpr ternary should not render wrong branch: tree=%v errs=%+v", tree, errs)
	}
}

func TestAssignmentsPreserveStateOnFailureAndAllowExplicitNull(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	prog := lib.Parse(`root = View([Trigger("Go", @Action([
		@Set($failSum, @Sum([10, @FailNum(1)])),
		@Set($failBad, @Sum([10, "x"])),
		@Set($failOp, 1 + @FailNum(1)),
		@Set($failRound, @Round(1.5e308, -308)),
		@Set($clearLit, null),
		@Set($clearRef, $nullState),
		@Set($clearFirst, @First([])),
		@Set($warnSet, @Sum([10, null, 5])),
		@Set($emptySet, @Sum([]))
	]))])
$failSum = 99
$failBad = 99
$failOp = 99
$failRound = 99
$clearLit = 99
$clearRef = 99
$clearFirst = 99
$warnSet = 99
$emptySet = 99
$nullState = null`)
	session := NewSession()
	session.Load(prog)
	tree, _ := session.Render()
	action, _ := tree.Props.Values["items"].([]any)[0].(*Element).Props.Get("action")
	session.Trigger("Go", "", action)
	for key, want := range map[string]any{
		"$failSum": 99.0, "$failBad": 99.0, "$failOp": 99.0, "$failRound": 99.0,
		"$clearLit": nil, "$clearRef": nil, "$clearFirst": nil,
		"$warnSet": 15.0, "$emptySet": 0.0,
	} {
		if got, _ := session.Get(key); got != want {
			t.Fatalf("@Set %s = %#v, want %#v", key, got, want)
		}
	}

	session.Set("$bound", 77.0)
	badBind := &Binding{Target: "$bound", expr: parseExpression(tokenize(`@Sum([$value, "bad"])`))}
	session.Assign(badBind, 5.0)
	if got, _ := session.Get("$bound"); got != 77.0 {
		t.Fatalf("failed Assign overwrote $bound with %#v", got)
	}
	okBind := &Binding{Target: "$bound", expr: parseExpression(tokenize(`$value`))}
	session.Assign(okBind, nil)
	if got, _ := session.Get("$bound"); got != nil {
		t.Fatalf("explicit null Assign gave %#v, want nil", got)
	}
}

func TestMissingDataStrictParamsAndNoDataLeak(t *testing.T) {
	lib := newAggregateTestLibrary(t)
	calls := 0
	var lastExtraPresent bool
	var lastFallback []any
	lib.RegisterFunction("NumStat", func(args *Object) (any, error) {
		calls++
		_, lastExtraPresent = args.Get("extra")
		lastFallback, _ = args.Values["fallback"].([]any)
		return float64(len(args.Values["values"].([]any))), nil
	})

	for _, fn := range []string{"Sum", "Avg", "Min", "Max"} {
		for _, arg := range []string{"", "null", "42", `[{a: 1}].missing`, `[1, ""]`, `[1, "abc"]`, `[1, {a: 1}]`, `[1, 1e308 * 2]`} {
			body := "value = @" + fn + "(" + arg + ")"
			if got, errs := evalExpr(t, lib, body, nil); got != nil || len(errs) == 0 || errs[0].Severity == "warning" {
				t.Fatalf("%s = %#v errs=%+v", body, got, errs)
			}
		}
	}

	for _, expr := range []string{`@NumStat([1, "bad", 3])`, `@NumStat([1, null, 3])`, `@RowStat([{n: 1}, {n: "bad"}])`} {
		calls = 0
		prog := lib.Parse("root = View([" + expr + "])")
		tree, _ := prog.Evaluate(nil)
		if len(prog.Errors) == 0 || calls != 0 || tree.Props.Values["items"].([]any)[0] != nil {
			t.Fatalf("literal %s not blocked: calls=%d errs=%+v", expr, calls, prog.Errors)
		}
	}
	for _, vals := range [][]any{{1.0, "bad"}, {1.0, nil}, {1.0, math.NaN()}, {1.0, math.Inf(1)}} {
		calls = 0
		if got, errs := evalExpr(t, lib, `value = @NumStat($v)`, map[string]any{"$v": vals}); calls != 0 || got != nil || len(errs) == 0 {
			t.Fatalf("runtime NumStat(%#v) not blocked: calls=%d got=%#v errs=%+v", vals, calls, got, errs)
		}
	}
	calls = 0
	if got, errs := evalExpr(t, lib, `value = @NumStat([])`, nil); got != 0.0 || len(errs) != 0 || calls != 1 {
		t.Fatalf("empty NumStat failed: got=%#v errs=%+v calls=%d", got, errs, calls)
	}
	calls = 0
	if got, errs := evalExpr(t, lib, `value = @NumStat([2, 3], $bad, $bad)`, map[string]any{"$bad": []any{1.0, "bad"}}); got != 2.0 || calls != 1 || lastExtraPresent || len(lastFallback) != 1 || lastFallback[0] != 5.0 || len(errs) == 0 {
		t.Fatalf("optional/default fallback failed: got=%#v calls=%d extra=%v fallback=%#v errs=%+v", got, calls, lastExtraPresent, lastFallback, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @ReqDefault($missing)`, nil); got != 42.0 || len(errs) != 0 {
		t.Fatalf("ReqDefault failed: got=%#v errs=%+v", got, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @NeedArg($missing)`, nil); got != nil || len(errs) != 0 {
		t.Fatalf("standalone missesRequired changed: got=%#v errs=%+v", got, errs)
	}
	if got, errs := evalExpr(t, lib, `value = @Sum([10, @NeedArg($missing)])`, nil); got != nil || len(errs) == 0 {
		t.Fatalf("nested missesRequired not caught: got=%#v errs=%+v", got, errs)
	}

	rackProg := lib.Parse(`root = View([Rack([Badge("a"), "bad", Badge("b")]), @SlotCount([Badge("a"), "bad", Badge("b")])])`)
	tree, _ := rackProg.Evaluate(nil)
	items := tree.Props.Values["items"].([]any)
	if len(items[0].(*Element).Props.Values["children"].([]any)) != 2 || items[1] != 2.0 {
		t.Fatalf("component-slot soft degradation broken: %#v", items)
	}

	secret := strings.Repeat("SECRET_TOKEN_", 32)
	for _, body := range []string{
		`value = @Sum($secret)`,
		`value = @Avg([1, $secret])`,
		`value = @PickMode($secret)`,
		`value = @NumStat([$secret, $secret])`,
	} {
		_, errs := evalExpr(t, lib, body, map[string]any{"$secret": secret})
		if len(errs) == 0 {
			t.Fatalf("%s expected diagnostic", body)
		}
		for _, e := range errs {
			if strings.Contains(e.Message, "SECRET_TOKEN_") {
				t.Fatalf("%s leaked secret in %q", body, e.Message)
			}
		}
	}

	many := make([]any, 500)
	for i := range many {
		many[i] = float64(i)
	}
	if got, errs := evalExpr(t, lib, `value = @Each($many, "x", @Sum([x, null]))`, map[string]any{"$many": many}); len(got.([]any)) != 500 || len(errs) != 1 || errs[0].Severity != "warning" {
		t.Fatalf("warning dedup: len=%d errs=%+v", len(got.([]any)), errs)
	}

	budgetProg := lib.Parse(`root = View([@Sum([1, 2, 3])])`)
	var budgetErrs []Error
	budget := 1
	ctx := budgetProg.context(nil, &budgetErrs)
	ctx.budget = &budget
	sumNode := budgetProg.Root.Props.Values["items"].([]any)[0].(*node)
	if got := ctx.evaluate(sumNode, false); got != nil || len(budgetErrs) == 0 {
		t.Fatalf("budget exhaustion: got=%#v errs=%+v", got, budgetErrs)
	}
}
