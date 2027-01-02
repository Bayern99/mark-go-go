package openuilang

import (
	"errors"
	"math"
	"testing"
)

func testCalcLibrary(t *testing.T) *Library {
	t.Helper()
	spec := []byte(`{
		"root": "Box",
		"schema": {
			"$defs": {
				"Box": {
					"type": "object",
					"properties": {
						"a": {},
						"b": {},
						"action": {"$ref": "#/$defs/ActionExpression"},
						"input": {}
					},
					"required": []
				},
				"ActionExpression": {"type": "object"}
			},
			"functions": {
				"Double": {
					"params": {
						"type": "object",
						"properties": {
							"n": {"type": "number"},
							"scale": {"type": "number"}
						},
						"required": ["n"]
					},
					"returns": {"type": "number"}
				},
				"Pair": {
					"params": {
						"type": "object",
						"properties": {
							"x": {"type": "number"},
							"y": {"type": "number"}
						},
						"required": ["x", "y"]
					},
					"returns": {"type": "number"}
				},
				"Echo": {
					"params": {
						"type": "object",
						"properties": {
							"text": {"type": "string"}
						},
						"required": ["text"]
					},
					"returns": {"type": "string"}
				},
				"Boom": {
					"params": {
						"type": "object",
						"properties": {
							"token": {"type": "string"}
						},
						"required": ["token"]
					},
					"returns": {"type": "string"}
				}
			}
		},
		"components": {
			"Box": {
				"signature": "Box(a?: any, b?: any, action?: ActionExpression, input?: $binding<number>)"
			}
		}
	}`)
	lib, err := LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("Double", func(args *Object) (any, error) {
		n, _ := args.Values["n"].(float64)
		scale := 2.0
		if s, ok := args.Values["scale"].(float64); ok {
			scale = s
		}
		return n * scale, nil
	})
	lib.RegisterFunction("Pair", func(args *Object) (any, error) {
		x, _ := args.Values["x"].(float64)
		y, _ := args.Values["y"].(float64)
		return x + y, nil
	})
	lib.RegisterFunction("Echo", func(args *Object) (any, error) {
		s, _ := args.Values["text"].(string)
		return s, nil
	})
	lib.RegisterFunction("Boom", func(args *Object) (any, error) {
		token, _ := args.Values["token"].(string)
		return nil, errors.New("boom:" + token)
	})
	return lib
}

func TestStaticInvalidCallIsolatedInOperatorsAndNoDuplicateDiagnostics(t *testing.T) {
	lib := testCalcLibrary(t)
	cases := []struct {
		name string
		src  string
		want any
	}{
		{name: "add", src: `root = Box(1 + @Double("bad"), "ok")`, want: nil},
		{name: "concat", src: `root = Box("prefix:" + @Double("bad"), "ok")`, want: nil},
		{name: "or-fallback", src: `root = Box(@Double("bad") || "fallback", "ok")`, want: nil},
		{name: "and-left", src: `root = Box(@Double("bad") && "next", "ok")`, want: nil},
		{name: "eq-null", src: `root = Box(@Double("bad") == null, "ok")`, want: nil},
		{name: "unary-not", src: `root = Box(!@Double("bad"), "ok")`, want: nil},
		{name: "unary-neg", src: `root = Box(-@Double("bad"), "ok")`, want: nil},
		{name: "ternary-cond", src: `root = Box(@Double("bad") ? "yes" : "no", "ok")`, want: nil},
		{name: "member", src: `root = Box(@Double("bad").length, "ok")`, want: nil},
		{name: "index-obj", src: `root = Box(@Double("bad")[0], "ok")`, want: nil},
		{name: "index-key", src: `root = Box([10, 20][@Double("bad")], "ok")`, want: nil},
		{name: "missing-required-in-op", src: `root = Box(@Pair(1) + 5, "ok")`, want: nil},
		{name: "unknown-fn-evaluates-null", src: `root = Box(@NoSuchFn(1) == null ? "was null" : "other", "ok")`, want: "was null"},
		{name: "short-circuit-and", src: `root = Box(false && @Double("bad"), "ok")`, want: false},
		{name: "short-circuit-or", src: `root = Box(true || @Double("bad"), "ok")`, want: true},
		{name: "short-circuit-ternary", src: `root = Box(false ? @Double("bad") : "safe", "ok")`, want: "safe"},
		{name: "valid-null-or", src: `root = Box(null || "fallback", "ok")`, want: "fallback"},
		{name: "unfilled-state-or", src: "$x = null\nroot = Box(@Double($x) || \"empty\", \"ok\")", want: "empty"},
		{name: "warning-continues", src: `root = Box(@Sum([1, null, 2]) + 10, "ok")`, want: 13.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			s := NewSession()
			s.Load(prog)
			root, errs, _ := s.RenderWithDiagnostics()
			if root == nil {
				t.Fatalf("root is nil")
			}
			gotA, _ := root.Props.Get("a")
			if gotA != tc.want {
				t.Fatalf("prop a = %#v, want %#v", gotA, tc.want)
			}
			gotB, _ := root.Props.Get("b")
			if gotB != "ok" {
				t.Fatalf("sibling prop b = %#v, want %q", gotB, "ok")
			}
			if tc.name != "warning-continues" {
				for _, e := range errs {
					if e.Source == "runtime" && e.Severity != "warning" {
						t.Fatalf("unexpected duplicate runtime error: %+v", e)
					}
				}
			}
		})
	}
}

func TestStaticInvalidAndNonFiniteArithmeticPreserveInteractiveState(t *testing.T) {
	lib := testCalcLibrary(t)
	cases := []struct {
		name      string
		expr      string
		wantSaved any
	}{
		{name: "static-invalid-direct", expr: `@Double("bad")`, wantSaved: 42.0},
		{name: "static-invalid-in-op", expr: `@Double("bad") || 99`, wantSaved: 42.0},
		{name: "missing-required-direct", expr: `@Pair(1)`, wantSaved: 42.0},
		{name: "overflow-mul", expr: `1e308 * 10`, wantSaved: 42.0},
		{name: "overflow-add", expr: `1e308 + 1e308`, wantSaved: 42.0},
		{name: "overflow-sub", expr: `-1e308 - 1e308`, wantSaved: 42.0},
		{name: "overflow-div", expr: `1e308 / 1e-308`, wantSaved: 42.0},
		{name: "nan-sub", expr: `(1e308 * 10) - (1e308 * 10)`, wantSaved: 42.0},
		{name: "nan-mod", expr: `(1e308 * 10) % 1`, wantSaved: 42.0},
		{name: "neg-infinity-string", expr: `-"Infinity"`, wantSaved: 42.0},
		{name: "nested-array-overflow", expr: `[1, 1e308 * 10]`, wantSaved: 42.0},
		{name: "nested-obj-overflow", expr: `{v: 1e308 * 10}`, wantSaved: 42.0},
		{name: "short-circuit-safe", expr: `false ? @Double("bad") : 7`, wantSaved: 7.0},
		{name: "div-by-zero-semantics", expr: `1 / 0`, wantSaved: 0.0},
		{name: "mod-by-zero-semantics", expr: `5 % 0`, wantSaved: 0.0},
		{name: "valid-null-clears", expr: `null`, wantSaved: nil},
		{name: "warning-set-succeeds", expr: `@Sum([1, null, 2]) + 1`, wantSaved: 4.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "$v = 42\nroot = Box(null, null, @Set($v, " + tc.expr + "))"
			prog := lib.Parse(src)
			s := NewSession()
			s.Load(prog)
			root, _ := s.Render()
			action, _ := root.Props.Get("action")
			s.Trigger("go", "", action)
			got, _ := s.Get("$v")
			if got != tc.wantSaved {
				t.Fatalf("after Trigger(%s), $v = %#v, want %#v", tc.expr, got, tc.wantSaved)
			}
		})
	}
}

func TestBindingAssignPreservesStateOnInvalidAndNonFinite(t *testing.T) {
	lib := testCalcLibrary(t)
	prog := lib.Parse("$v = 42\nroot = Box(null, null, null, $v = $value * 1e308)")
	s := NewSession()
	s.Load(prog)
	root, _ := s.Render()
	rawBinding, _ := root.Props.Get("input")
	binding, ok := rawBinding.(*Binding)
	if !ok {
		t.Fatalf("expected *Binding, got %T", rawBinding)
	}
	s.Assign(binding, 10.0)
	got, _ := s.Get("$v")
	if got != 42.0 {
		t.Fatalf("overflow Assign overwrote state: got %#v, want 42", got)
	}
	s.Assign(binding, 0.0)
	got, _ = s.Get("$v")
	if got != 0.0 {
		t.Fatalf("finite Assign failed: got %#v, want 0", got)
	}

	prog2 := lib.Parse("$v = 42\nroot = Box(null, null, null, $v = $value + @Double(\"bad\"))")
	s2 := NewSession()
	s2.Load(prog2)
	root2, _ := s2.Render()
	binding2 := root2.Props.Values["input"].(*Binding)
	s2.Assign(binding2, 5.0)
	got2, _ := s2.Get("$v")
	if got2 != 42.0 {
		t.Fatalf("kInvalid Assign overwrote state: got %#v, want 42", got2)
	}

	s2.Assign(&Binding{Target: "$v"}, math.NaN())
	got3, _ := s2.Get("$v")
	if got3 != 42.0 {
		t.Fatalf("NaN direct Assign overwrote state: got %#v, want 42", got3)
	}
}

type safeTestErr struct {
	msg    string
	detail string
}

func (e *safeTestErr) Error() string      { return e.msg }
func (e *safeTestErr) SafeDetail() string { return e.detail }

func TestStructuredCallFailuresSkipUntakenBranchesAndRecordExecuted(t *testing.T) {
	lib := testCalcLibrary(t)
	lib.RegisterFunction("BoomSafe", func(args *Object) (any, error) {
		return nil, &safeTestErr{
			msg:    "BoomSafe: field \"amount\": unparseable numeric value (string) at 2 rows [0, 1]",
			detail: "field \"amount\": unparseable numeric value (string) at 2 rows [0, 1]",
		}
	})
	lib.calls["BoomSafe"] = &callDef{
		kind:   "function",
		params: []paramDef{{name: "token", required: true, schema: &Object{Keys: []string{"type"}, Values: map[string]any{"type": "string"}}}},
		schema: &Object{
			Keys: []string{"type", "properties", "required"},
			Values: map[string]any{
				"type": "object",
				"properties": &Object{
					Keys:   []string{"token"},
					Values: map[string]any{"token": &Object{Keys: []string{"type"}, Values: map[string]any{"type": "string"}}},
				},
				"required": []any{"token"},
			},
		},
	}

	src := "$flag = false\nroot = Box($flag ? @Double(\"bad\") : \"ok\", $flag ? @Boom(\"secret\") : \"ok\")"
	prog := lib.Parse(src)
	s := NewSession()
	s.Load(prog)
	_, _, failures := s.RenderWithDiagnostics()
	if len(failures) != 0 {
		t.Fatalf("untaken branches reported call failures: %+v", failures)
	}

	srcTaken := "calc = @Pair(1)\nroot = Box(calc)"
	progTaken := lib.Parse(srcTaken)
	sTaken := NewSession()
	sTaken.Load(progTaken)
	_, _, failuresTaken := sTaken.RenderWithDiagnostics()
	if len(failuresTaken) != 1 || failuresTaken[0].Kind != CallFailureMissingRequired || failuresTaken[0].Function != "Pair" || failuresTaken[0].StatementID != "calc" || failuresTaken[0].Path != "/y" {
		t.Fatalf("unexpected failures: %+v", failuresTaken)
	}

	srcThrow := "calc = @Boom(\"super-secret\")\nroot = Box(calc)"
	progThrow := lib.Parse(srcThrow)
	sThrow := NewSession()
	sThrow.Load(progThrow)
	_, _, failuresThrow := sThrow.RenderWithDiagnostics()
	if len(failuresThrow) != 1 || failuresThrow[0].Kind != CallFailureEvalError || failuresThrow[0].Function != "Boom" || failuresThrow[0].StatementID != "calc" || failuresThrow[0].Detail != "" {
		t.Fatalf("unexpected throw failures: %+v", failuresThrow)
	}

	srcSafe := "calc = @BoomSafe(\"super-secret\")\nroot = Box(calc)"
	progSafe := lib.Parse(srcSafe)
	sSafe := NewSession()
	sSafe.Load(progSafe)
	_, _, failuresSafe := sSafe.RenderWithDiagnostics()
	if len(failuresSafe) != 1 || failuresSafe[0].Detail != "field \"amount\": unparseable numeric value (string) at 2 rows [0, 1]" {
		t.Fatalf("expected safe structured detail, got: %+v", failuresSafe)
	}

	srcRepeat := "root = Box(@Each([1, 2, 3, 4, 5, 6, 7, 8, 9, 10], \"i\", @Boom(\"x\")))"
	progRepeat := lib.Parse(srcRepeat)
	sRepeat := NewSession()
	sRepeat.Load(progRepeat)
	_, _, failuresRepeat := sRepeat.RenderWithDiagnostics()
	if len(failuresRepeat) != 1 {
		t.Fatalf("expected deduplicated CallFailure count 1, got %d: %+v", len(failuresRepeat), failuresRepeat)
	}
}

func TestContainsNonFiniteBoundedAndSharedFriendly(t *testing.T) {
	if allocs := testing.AllocsPerRun(100, func() {
		if containsNonFinite(42.0) || containsNonFinite("hello") || containsNonFinite(true) || containsNonFinite(nil) {
			t.Fatal("scalar falsely flagged")
		}
	}); allocs != 0 {
		t.Fatalf("expected 0 allocs for scalars, got %v", allocs)
	}

	leaf := NewObject()
	leaf.Set("v", 1.0)
	cur := leaf
	for i := 0; i < 30; i++ {
		next := NewObject()
		next.Set("l", cur)
		next.Set("r", cur)
		cur = next
	}
	if containsNonFinite(cur) {
		t.Fatalf("finite shared object DAG rejected")
	}

	badLeaf := NewObject()
	badLeaf.Set("v", math.NaN())
	badCur := badLeaf
	for i := 0; i < 30; i++ {
		next := NewObject()
		next.Set("l", badCur)
		next.Set("r", badCur)
		badCur = next
	}
	if !containsNonFinite(badCur) {
		t.Fatalf("shared object DAG with NaN leaf not detected")
	}

	sLeaf := []any{1.0}
	sCur := sLeaf
	for i := 0; i < 30; i++ {
		sCur = []any{sCur, sCur}
	}
	if containsNonFinite(sCur) {
		t.Fatalf("finite shared slice DAG rejected")
	}

	cycObj := NewObject()
	cycObj.Set("self", cycObj)
	if !containsNonFinite(cycObj) {
		t.Fatalf("cyclic object should fail closed")
	}

	cycSlice := []any{nil}
	cycSlice[0] = cycSlice
	if !containsNonFinite(cycSlice) {
		t.Fatalf("cyclic slice should fail closed")
	}

	deep := NewObject()
	deep.Set("v", 1.0)
	for i := 0; i <= maxNonFiniteDepth; i++ {
		next := NewObject()
		next.Set("next", deep)
		deep = next
	}
	if !containsNonFinite(deep) {
		t.Fatalf("over-depth object should fail closed")
	}

	lib := testCalcLibrary(t)
	prog := lib.Parse("$v = 42\nroot = Box()")
	s := NewSession()
	s.Load(prog)
	s.Assign(&Binding{Target: "$v"}, cur)
	if got, _ := s.Get("$v"); got != cur {
		t.Fatalf("shared finite DAG should be accepted in Assign")
	}
	s.Assign(&Binding{Target: "$v"}, cycObj)
	if got, _ := s.Get("$v"); got != cur {
		t.Fatalf("cyclic object must not overwrite existing state")
	}
	s.Assign(&Binding{Target: "$v"}, badCur)
	if got, _ := s.Get("$v"); got != cur {
		t.Fatalf("shared DAG with NaN must not overwrite existing state")
	}
}

func TestOptionalNumericParamRejectsNonFiniteAcrossSources(t *testing.T) {
	spec := []byte(`{
		"root": "Box",
		"schema": {
			"$defs": {
				"Box": {
					"type": "object",
					"properties": {
						"val": {},
						"gap": {"type": "number", "default": 4},
						"action": {"$ref": "#/$defs/ActionExpression"}
					},
					"required": []
				},
				"ActionExpression": {"type": "object"}
			},
			"functions": {
				"OptNum": {
					"params": {
						"type": "object",
						"properties": {
							"n": {"type": "number"},
							"scale": {"type": "number", "default": 2},
							"union": {"anyOf": [{"type": "string"}, {"type": "number"}]},
							"weights": {"type": "array", "items": {"type": "number"}},
							"opts": {
								"type": "object",
								"properties": {
									"limit": {"type": "number"}
								}
							}
						},
						"required": ["n"]
					},
					"returns": {"type": "number"}
				},
				"AnyVal": {
					"params": {
						"type": "object",
						"properties": {
							"v": {}
						}
					}
				}
			}
		}
	}`)
	lib, err := LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	called := 0
	lib.RegisterFunction("OptNum", func(args *Object) (any, error) {
		called++
		n, _ := args.Values["n"].(float64)
		scale := 2.0
		if s, ok := args.Values["scale"].(float64); ok {
			scale = s
		}
		return n * scale, nil
	})
	lib.RegisterFunction("AnyVal", func(args *Object) (any, error) {
		if n, ok := args.Values["v"].(float64); ok && !isFiniteNumber(n) {
			return "fallback", nil
		}
		return args.Values["v"], nil
	})

	failCases := []struct {
		name     string
		src      string
		state    map[string]any
		wantPath string
	}{
		{name: "literal-inf", src: `root = Box(@OptNum(5, 1e309))`, wantPath: "/scale"},
		{name: "expr-inf", src: `root = Box(@OptNum(5, 1e308 * 10))`, wantPath: "/scale"},
		{name: "expr-nan", src: `root = Box(@OptNum(5, (1e308 * 10) - (1e308 * 10)))`, wantPath: "/scale"},
		{name: "state-nan", src: "$s = 1\nroot = Box(@OptNum(5, $s))", state: map[string]any{"$s": math.NaN()}, wantPath: "/scale"},
		{name: "state-inf", src: "$s = 1\nroot = Box(@OptNum(5, $s))", state: map[string]any{"$s": math.Inf(-1)}, wantPath: "/scale"},
		{name: "optional-union", src: `root = Box(@OptNum(5, null, 1e308 * 10))`, wantPath: "/union"},
		{name: "optional-array-item", src: `root = Box(@OptNum(5, null, null, [1, 1e308 * 10]))`, wantPath: "/weights/1"},
		{name: "optional-nested-object", src: `root = Box(@OptNum(5, null, null, null, {limit: 1e308 * 10}))`, wantPath: "/opts/limit"},
		{name: "isolated-in-op", src: `root = Box(@OptNum(5, 1e308 * 10) || 99)`, wantPath: "/scale"},
	}
	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			called = 0
			prog := lib.Parse(tc.src)
			s := NewSession()
			s.Load(prog)
			for k, v := range tc.state {
				s.Set(k, v)
			}
			root, _, failures := s.RenderWithDiagnostics()
			if called != 0 {
				t.Fatalf("OptNum should not have executed, called=%d", called)
			}
			if got, _ := root.Props.Get("val"); got != nil {
				t.Fatalf("val = %#v, want nil", got)
			}
			if len(failures) != 1 || failures[0].Kind != CallFailureTypeMismatch || failures[0].Path != tc.wantPath {
				t.Fatalf("unexpected failures: %+v", failures)
			}
		})
	}

	progSet := lib.Parse("$v = 42\nroot = Box(null, null, @Set($v, @OptNum(5, 1e308 * 10)))")
	sSet := NewSession()
	sSet.Load(progSet)
	rootSet, _ := sSet.Render()
	sSet.Trigger("go", "", rootSet.Props.Values["action"])
	if got, _ := sSet.Get("$v"); got != 42.0 {
		t.Fatalf("@Set with non-finite optional numeric arg overwrote state: %#v", got)
	}

	okCases := []struct {
		name string
		src  string
		want any
	}{
		{name: "omitted-default", src: `root = Box(@OptNum(5))`, want: 10.0},
		{name: "null-placeholder-default", src: `root = Box(@OptNum(5, null))`, want: 10.0},
		{name: "null-state-default", src: "$s = null\nroot = Box(@OptNum(5, $s))", want: 10.0},
		{name: "ordinary-optional-degrade", src: `root = Box(@OptNum(5, "bad"))`, want: 10.0},
		{name: "any-param-receives-non-finite", src: `root = Box(@AnyVal(1e308 * 10))`, want: "fallback"},
		{name: "short-circuit-literal", src: `root = Box(false ? @OptNum(5, 1e309) : 7)`, want: 7.0},
		{name: "short-circuit-expr", src: `root = Box(false ? @OptNum(5, 1e308 * 10) : 7)`, want: 7.0},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			s := NewSession()
			s.Load(prog)
			root, _, failures := s.RenderWithDiagnostics()
			if len(failures) != 0 {
				t.Fatalf("unexpected call failures: %+v", failures)
			}
			if got, _ := root.Props.Get("val"); got != tc.want {
				t.Fatalf("val = %#v, want %#v", got, tc.want)
			}
		})
	}

	compProg := lib.Parse(`root = Box("ok", "bad")`)
	compSess := NewSession()
	compSess.Load(compProg)
	compRoot, _, compFailures := compSess.RenderWithDiagnostics()
	if len(compFailures) != 0 {
		t.Fatalf("component optional prop should not produce function CallFailure: %+v", compFailures)
	}
	if got, _ := compRoot.Props.Get("gap"); got != 4.0 {
		t.Fatalf("component default fallback broken: got %#v, want 4", got)
	}

	compInfProg := lib.Parse(`root = Box("ok", 1e309)`)
	compInfSess := NewSession()
	compInfSess.Load(compInfProg)
	compInfRoot, _, compInfFailures := compInfSess.RenderWithDiagnostics()
	if compInfRoot == nil || len(compInfFailures) != 0 {
		t.Fatalf("component should not produce function CallFailure: root=%v failures=%+v", compInfRoot, compInfFailures)
	}
}
