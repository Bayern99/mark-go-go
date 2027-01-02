package openuilang

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func loadContractTestLibrary(t *testing.T) *Library {
	t.Helper()
	spec := `{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {
					"type": "object",
					"properties": {"children": {"type": "array"}},
					"required": ["children"]
				},
				"Box": {
					"type": "object",
					"properties": {
						"value": {},
						"mode": {"type": "string", "enum": ["compact", "expanded"]},
						"flex": {"anyOf": [{"type": "string"}, {"type": "number"}]}
					},
					"required": ["value"]
				},
				"Tag": {
					"type": "object",
					"properties": {"label": {"type": "string"}},
					"required": ["label"]
				}
			},
			"functions": {
				"TakeAny": {
					"params": {
						"type": "object",
						"properties": {"requiredAny": {}, "optionalAny": {}},
						"required": ["requiredAny"]
					}
				},
				"TakeTyped": {
					"params": {
						"type": "object",
						"properties": {
							"num": {"type": "number"},
							"mode": {"type": "string", "enum": ["short", "long"]}
						},
						"required": ["num"]
					},
					"returns": {"type": "number"}
				},
				"TakeDefault": {
					"params": {
						"type": "object",
						"properties": {
							"reqDef": {"type": "string", "default": "req"},
							"optDef": {"type": "string", "default": "opt"},
							"optPlain": {"type": "string"}
						},
						"required": ["reqDef"]
					}
				},
				"TakeSeq": {
					"params": {
						"type": "object",
						"properties": {"input": {"anyOf": [{"type": "array"}, {"type": "string"}]}},
						"required": ["input"]
					}
				},
				"TakeScalar": {
					"params": {
						"type": "object",
						"properties": {"input": {"anyOf": [{"type": "string"}, {"type": "number"}]}},
						"required": ["input"]
					}
				},
				"TakeNullable": {
					"params": {
						"type": "object",
						"properties": {"input": {"anyOf": [{"type": "string"}, {"type": "null"}]}},
						"required": ["input"]
					}
				},
				"TakeTypedList": {
					"params": {
						"type": "object",
						"properties": {
							"input": {
								"anyOf": [
									{"type": "array", "items": {"type": "number"}},
									{"type": "string"}
								]
							}
						},
						"required": ["input"]
					}
				},
				"TakeUnionItems": {
					"params": {
						"type": "object",
						"properties": {
							"items": {
								"type": "array",
								"items": {"anyOf": [{"type": "string"}, {"type": "number"}]}
							}
						},
						"required": ["items"]
					}
				},
				"Fallback": {
					"params": {
						"type": "object",
						"properties": {"value": {}, "fallback": {}},
						"required": ["fallback"]
					}
				},
				"FailNow": {"params": {"type": "object", "properties": {}, "required": []}},
				"ReturnUnion": {
					"params": {"type": "object", "properties": {}, "required": []},
					"returns": {"anyOf": [{"type": "string"}, {"type": "number"}]}
				}
			},
			"actions": {
				"Send": {
					"params": {
						"type": "object",
						"properties": {
							"payload": {},
							"extra": {"anyOf": [{"type": "string"}, {"type": "number"}]}
						},
						"required": ["payload"]
					}
				}
			}
		}
	}`
	lib, err := LoadLibrary([]byte(spec))
	if err != nil {
		t.Fatalf("load library: %v", err)
	}
	lib.RegisterFunction("TakeAny", func(args *Object) (any, error) {
		req, hasReq := args.Get("requiredAny")
		_, hasOpt := args.Get("optionalAny")
		return []any{hasReq, req, hasOpt}, nil
	})
	lib.RegisterFunction("TakeTyped", func(args *Object) (any, error) {
		n, _ := args.Get("num")
		return n, nil
	})
	lib.RegisterFunction("TakeDefault", func(args *Object) (any, error) {
		req, _ := args.Get("reqDef")
		opt, _ := args.Get("optDef")
		_, hasPlain := args.Get("optPlain")
		return []any{req, opt, hasPlain}, nil
	})
	echo := func(key string) Function {
		return func(args *Object) (any, error) {
			v, _ := args.Get(key)
			return v, nil
		}
	}
	lib.RegisterFunction("TakeSeq", echo("input"))
	lib.RegisterFunction("TakeScalar", echo("input"))
	lib.RegisterFunction("TakeNullable", func(args *Object) (any, error) {
		v, has := args.Get("input")
		return []any{has, v}, nil
	})
	lib.RegisterFunction("TakeTypedList", echo("input"))
	lib.RegisterFunction("TakeUnionItems", echo("items"))
	lib.RegisterFunction("Fallback", func(args *Object) (any, error) {
		if v, _ := args.Get("value"); v != nil {
			return v, nil
		}
		fb, _ := args.Get("fallback")
		return fb, nil
	})
	lib.RegisterFunction("FailNow", func(*Object) (any, error) { return nil, errors.New("boom") })
	lib.RegisterFunction("ReturnUnion", func(*Object) (any, error) { return true, nil })
	return lib
}

func evalBoxValue(t *testing.T, lib *Library, source string, state map[string]any) (any, []Error, []Error) {
	t.Helper()
	prog := lib.Parse(source)
	var reader StateReader
	if state != nil {
		reader = func(name string) (any, bool) {
			v, ok := state[name]
			return v, ok
		}
	}
	root, runErrs := prog.Evaluate(reader)
	if root == nil {
		return nil, prog.Errors, runErrs
	}
	children, _ := root.Props.Get("children")
	list, _ := children.([]any)
	if len(list) == 0 {
		return nil, prog.Errors, runErrs
	}
	box, ok := list[0].(*Element)
	if !ok || box == nil {
		return list[0], prog.Errors, runErrs
	}
	val, _ := box.Props.Get("value")
	return val, prog.Errors, runErrs
}

func hasErrorCode(errs []Error, code string) bool {
	for _, e := range errs {
		if e.Code == code {
			return true
		}
	}
	return false
}

func TestFunctionParamNullAndDefaultSemantics(t *testing.T) {
	lib := loadContractTestLibrary(t)
	cases := []struct {
		name      string
		source    string
		parseCode string
		want      any
	}{
		{"missingRequiredAny", `root = Col([Box(@TakeAny())])`, "missing-required", nil},
		{"explicitNullRequiredAny", `root = Col([Box(@TakeAny(null))])`, "", []any{true, nil, false}},
		{"dynamicNullRequiredAny", "$x = null\nroot = Col([Box(@TakeAny($x, $x))])", "", []any{true, nil, false}},
		{"explicitNullTyped", `root = Col([Box(@TakeTyped(null))])`, "null-required", nil},
		{"dynamicNullTypedEmptyState", "$n = null\nroot = Col([Box(@TakeTyped($n))])", "", nil},
		{"nullableAnyOfMissing", `root = Col([Box(@TakeNullable())])`, "missing-required", nil},
		{"nullableAnyOfExplicitNull", `root = Col([Box(@TakeNullable(null))])`, "", []any{true, nil}},
		{"nullableAnyOfDynamicNull", "$s = null\nroot = Col([Box(@TakeNullable($s))])", "", []any{true, nil}},
		{"defaultMissing", `root = Col([Box(@TakeDefault())])`, "", []any{"req", "opt", false}},
		{"defaultExplicitNull", `root = Col([Box(@TakeDefault(null, null, null))])`, "", []any{"req", "opt", false}},
		{"defaultDynamicNull", "$a = null\nroot = Col([Box(@TakeDefault($a, $a, $a))])", "", []any{"req", "opt", false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, nil)
			if tc.parseCode != "" {
				if !hasErrorCode(parseErrs, tc.parseCode) {
					t.Fatalf("expected %s, got %+v", tc.parseCode, parseErrs)
				}
			} else if len(parseErrs) != 0 {
				t.Fatalf("unexpected parse errors: %+v", parseErrs)
			}
			if len(runErrs) != 0 {
				t.Fatalf("unexpected runtime errors: %+v", runErrs)
			}
			if !reflect.DeepEqual(val, tc.want) {
				t.Fatalf("got %#v, want %#v", val, tc.want)
			}
		})
	}
}

func TestFunctionAnyOfValidation(t *testing.T) {
	lib := loadContractTestLibrary(t)
	cases := []struct {
		name      string
		source    string
		state     map[string]any
		parseCode string
		wantRun   bool
		want      any
	}{
		{"seqArray", `root = Col([Box(@TakeSeq([1, 2]))])`, nil, "", false, []any{1.0, 2.0}},
		{"seqString", `root = Col([Box(@TakeSeq("abc"))])`, nil, "", false, "abc"},
		{"scalarString", `root = Col([Box(@TakeScalar("abc"))])`, nil, "", false, "abc"},
		{"scalarNumber", `root = Col([Box(@TakeScalar(42))])`, nil, "", false, 42.0},
		{"typedListOk", `root = Col([Box(@TakeTypedList([1, 2]))])`, nil, "", false, []any{1.0, 2.0}},
		{"unionItemsOk", `root = Col([Box(@TakeUnionItems(["a", 1]))])`, nil, "", false, []any{"a", 1.0}},
		{"seqStaticBad", `root = Col([Box(@TakeSeq(123))])`, nil, "type-mismatch", false, nil},
		{"seqStaticNull", `root = Col([Box(@TakeSeq(null))])`, nil, "null-required", false, nil},
		{"scalarStaticBad", `root = Col([Box(@TakeScalar(true))])`, nil, "type-mismatch", false, nil},
		{"nullableStaticBad", `root = Col([Box(@TakeNullable(123))])`, nil, "type-mismatch", false, nil},
		{"typedListBadElem", `root = Col([Box(@TakeTypedList([1, "x"]))])`, nil, "type-mismatch", false, nil},
		{"typedListNullElem", `root = Col([Box(@TakeTypedList([1, null]))])`, nil, "type-mismatch", false, nil},
		{"unionItemsBadElem", `root = Col([Box(@TakeUnionItems(["a", true]))])`, nil, "type-mismatch", false, nil},
		{"unionItemsNullElem", `root = Col([Box(@TakeUnionItems(["a", null]))])`, nil, "type-mismatch", false, nil},
		{"seqDynamicBad", `root = Col([Box(@TakeSeq($x))])`, map[string]any{"$x": true}, "", true, nil},
		{"seqComponent", `root = Col([Box(@TakeSeq(Tag("t")))])`, nil, "", true, nil},
		{"scalarComponent", `root = Col([Box(@TakeScalar(Tag("t")))])`, nil, "", true, nil},
		{"scalarNaN", `root = Col([Box(@TakeScalar($x))])`, map[string]any{"$x": math.NaN()}, "", true, nil},
		{"nullableDynamicBad", `root = Col([Box(@TakeNullable($x))])`, map[string]any{"$x": 5.0}, "", true, nil},
		{"unionItemsDynamicNaN", `root = Col([Box(@TakeUnionItems($x))])`, map[string]any{"$x": []any{"a", math.Inf(1)}}, "", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
			if tc.parseCode != "" {
				if !hasErrorCode(parseErrs, tc.parseCode) {
					t.Fatalf("expected %s, got %+v", tc.parseCode, parseErrs)
				}
			} else if len(parseErrs) != 0 {
				t.Fatalf("unexpected parse errors: %+v", parseErrs)
			}
			if tc.wantRun && len(runErrs) == 0 {
				t.Fatalf("expected runtime error")
			}
			if !tc.wantRun && len(runErrs) != 0 {
				t.Fatalf("unexpected runtime errors: %+v", runErrs)
			}
			if !reflect.DeepEqual(val, tc.want) {
				t.Fatalf("got %#v, want %#v", val, tc.want)
			}
		})
	}
}

func TestNestedFunctionFailurePropagation(t *testing.T) {
	lib := loadContractTestLibrary(t)
	cases := []struct {
		name   string
		source string
		state  map[string]any
	}{
		{"typeMismatch", `root = Col([Box(@Fallback(@TakeTyped("bad"), "ok"))])`, nil},
		{"missingRequired", `root = Col([Box(@Fallback(@TakeAny(), "ok"))])`, nil},
		{"nullRequired", `root = Col([Box(@Fallback(@TakeTyped(null), "ok"))])`, nil},
		{"anyOfMismatch", `root = Col([Box(@Fallback(@TakeSeq(123), "ok"))])`, nil},
		{"unknownFn", `root = Col([Box(@Fallback(@NoSuchFn(1), "ok"))])`, nil},
		{"refError", "bad = @TakeTyped(\"bad\")\nroot = Col([Box(@Fallback(bad, \"ok\"))])", nil},
		{"runtimeMismatch", `root = Col([Box(@Fallback(@TakeTyped($x), "ok"))])`, map[string]any{"$x": "bad"}},
		{"runtimeThrow", `root = Col([Box(@Fallback(@FailNow(), "ok"))])`, nil},
		{"outerRequiredAny", `root = Col([Box(@TakeAny(@TakeTyped("bad")))])`, nil},
		{"sumSwallowGuard", `root = Col([Box(@Sum([1, @TakeTyped("bad")]))])`, nil},
		{"filterSwallowGuard", `root = Col([Box(@Fallback(@Filter(@TakeSeq(123), "a", "==", 1), [1]))])`, nil},
		{"sortSwallowGuard", `root = Col([Box(@Sort(@TakeSeq(123), "a"))])`, nil},
		{"eachListGuard", `root = Col([Box(@Fallback(@Each(@TakeSeq(123), "x", x), [1]))])`, nil},
		{"eachBodyGuard", `root = Col([Box(@Fallback(@Each([1], "x", @TakeTyped("bad")), [1]))])`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, _, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
			if val != nil || len(runErrs) == 0 {
				t.Fatalf("nested error swallowed: val=%#v runErrs=%+v", val, runErrs)
			}
		})
	}

	val, parseErrs, runErrs := evalBoxValue(t, lib, "$x = null\nroot = Col([Box(@Fallback($x, \"ok\"))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 || val != "ok" {
		t.Fatalf("normal empty state control failed: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}
}

func TestNonFunctionPathsUnchanged(t *testing.T) {
	lib := loadContractTestLibrary(t)

	if prog := lib.Parse(`root = Col([Box(null)])`); !hasErrorCode(prog.Errors, "null-required") {
		t.Fatalf("component required any should still reject null, got %+v", prog.Errors)
	}
	if prog := lib.Parse(`root = Col([Box("ok", null, true)])`); len(prog.Errors) != 0 {
		t.Fatalf("component non-slot anyOf should remain compatible, got %+v", prog.Errors)
	}
	if prog := lib.Parse(`root = Col([Box("ok", "bad-mode"), Box("kept")])`); prog.Root == nil || len(prog.Errors) == 0 || !prog.Errors[0].Degraded {
		t.Fatalf("component optional degradation changed: root=%v errs=%+v", prog.Root, prog.Errors)
	}
	if prog := lib.Parse(`root = Col([Box(@TakeTyped(1, "sho`); !prog.Incomplete || len(prog.Errors) != 0 {
		t.Fatalf("streaming partial enum tolerance changed: incomplete=%v errs=%+v", prog.Incomplete, prog.Errors)
	}

	if prog := lib.Parse(`root = Col([Box(@Send(null))])`); !hasErrorCode(prog.Errors, "null-required") {
		t.Fatalf("action required any should still reject null, got %+v", prog.Errors)
	}
	val, parseErrs, runErrs := evalBoxValue(t, lib, "$p = null\nroot = Col([Box(@Send($p))])", nil)
	if plan, ok := val.(*ActionPlan); len(parseErrs) != 0 || len(runErrs) != 0 || !ok || len(plan.Steps) != 0 {
		t.Fatalf("action dynamic null should produce empty plan: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}
	val, parseErrs, runErrs = evalBoxValue(t, lib, `root = Col([Box(@Send("ok", true))])`, nil)
	if plan, ok := val.(*ActionPlan); len(parseErrs) != 0 || len(runErrs) != 0 || !ok || len(plan.Steps) != 1 {
		t.Fatalf("action non-slot anyOf should remain compatible: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}

	val, parseErrs, runErrs = evalBoxValue(t, lib, `root = Col([Box(@ReturnUnion())])`, nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 || val != true {
		t.Fatalf("returns anyOf path should remain compatible: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}
}

func TestFunctionErrorsNoUserDataLeak(t *testing.T) {
	lib := loadContractTestLibrary(t)
	const sentinel = "TOP_SECRET_USER_DATA_918273"
	cases := []struct {
		source string
		state  map[string]any
	}{
		{`root = Col([Box(@TakeTyped("` + sentinel + `"))])`, nil},
		{`root = Col([Box(@TakeTyped(1, "` + sentinel + `"))])`, nil},
		{`root = Col([Box(@TakeTypedList(["` + sentinel + `"]))])`, nil},
		{`root = Col([Box(@TakeTyped(1, $s))])`, map[string]any{"$s": sentinel}},
		{`root = Col([Box(@TakeNullable($s))])`, map[string]any{"$s": map[string]any{"k": sentinel}}},
		{`root = Col([Box(@Fallback(@TakeTyped("` + sentinel + `"), "` + sentinel + `"))])`, nil},
	}
	for i, tc := range cases {
		_, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
		for _, e := range append(parseErrs, runErrs...) {
			if strings.Contains(e.Message, sentinel) {
				t.Fatalf("case %d leaked user data: %q", i, e.Message)
			}
		}
	}
}
