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
					"properties": {
						"children": {"type": "array"}
					},
					"required": ["children"]
				},
				"Box": {
					"type": "object",
					"properties": {
						"value": {},
						"mode": {"type": "string", "enum": ["compact", "expanded"]},
						"width": {"type": ["number", "string"]},
						"slot": {"anyOf": [{"$ref": "#/$defs/Tag"}]}
					},
					"required": ["value"]
				},
				"Tag": {
					"type": "object",
					"properties": {
						"label": {"type": "string"}
					},
					"required": ["label"]
				}
			},
			"functions": {
				"TakeAny": {
					"params": {
						"type": "object",
						"properties": {
							"requiredAny": {},
							"optionalAny": {}
						},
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
							"reqDef": {"type": "string", "default": "fallback-req"},
							"optDef": {"type": "string", "default": "fallback-opt"},
							"optPlain": {"type": "string"}
						},
						"required": ["reqDef"]
					}
				},
				"TakeSeqUnion": {
					"params": {
						"type": "object",
						"properties": {
							"input": {
								"anyOf": [
									{"type": "array"},
									{"type": "string"}
								]
							}
						},
						"required": ["input"]
					}
				},
				"TakeScalarUnion": {
					"params": {
						"type": "object",
						"properties": {
							"input": {
								"anyOf": [
									{"type": "string"},
									{"type": "number"}
								]
							}
						},
						"required": ["input"]
					}
				},
				"TakeNullableUnion": {
					"params": {
						"type": "object",
						"properties": {
							"input": {
								"anyOf": [
									{"type": "string"},
									{"type": "null"}
								]
							}
						},
						"required": ["input"]
					}
				},
				"TakeTypeArray": {
					"params": {
						"type": "object",
						"properties": {
							"input": {"type": ["string", "number"]},
							"nullable": {"type": ["string", "null"]}
						},
						"required": ["input"]
					}
				},
				"TakeOneOf": {
					"params": {
						"type": "object",
						"properties": {
							"input": {
								"oneOf": [
									{"type": "string"},
									{"type": "number"}
								]
							}
						},
						"required": ["input"]
					}
				},
				"TakeTypedListUnion": {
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
								"items": {
									"anyOf": [
										{"type": "string"},
										{"type": "number"}
									]
								}
							}
						},
						"required": ["items"]
					}
				},
				"TakeNullableUnionItems": {
					"params": {
						"type": "object",
						"properties": {
							"items": {
								"type": "array",
								"items": {
									"anyOf": [
										{"type": "string"},
										{"type": "null"}
									]
								}
							}
						},
						"required": ["items"]
					}
				},
				"Fallback": {
					"params": {
						"type": "object",
						"properties": {
							"value": {},
							"fallback": {}
						},
						"required": ["fallback"]
					}
				},
				"FailNow": {
					"params": {
						"type": "object",
						"properties": {},
						"required": []
					}
				}
			},
			"actions": {
				"Send": {
					"params": {
						"type": "object",
						"properties": {
							"payload": {}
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
		v, hasReq := args.Get("requiredAny")
		opt, hasOpt := args.Get("optionalAny")
		out := NewObject()
		out.Set("hasReq", hasReq)
		out.Set("req", v)
		out.Set("hasOpt", hasOpt)
		out.Set("opt", opt)
		return out, nil
	})
	lib.RegisterFunction("TakeTyped", func(args *Object) (any, error) {
		n, _ := args.Get("num")
		return n, nil
	})
	lib.RegisterFunction("TakeDefault", func(args *Object) (any, error) {
		req, _ := args.Get("reqDef")
		opt, _ := args.Get("optDef")
		plain, hasPlain := args.Get("optPlain")
		out := NewObject()
		out.Set("reqDef", req)
		out.Set("optDef", opt)
		out.Set("hasPlain", hasPlain)
		out.Set("plain", plain)
		return out, nil
	})
	echoInput := func(args *Object) (any, error) {
		v, _ := args.Get("input")
		return v, nil
	}
	lib.RegisterFunction("TakeSeqUnion", echoInput)
	lib.RegisterFunction("TakeScalarUnion", echoInput)
	lib.RegisterFunction("TakeNullableUnion", func(args *Object) (any, error) {
		v, has := args.Get("input")
		out := NewObject()
		out.Set("has", has)
		out.Set("val", v)
		return out, nil
	})
	lib.RegisterFunction("TakeTypeArray", echoInput)
	lib.RegisterFunction("TakeOneOf", echoInput)
	lib.RegisterFunction("TakeTypedListUnion", echoInput)
	lib.RegisterFunction("TakeUnionItems", func(args *Object) (any, error) {
		v, _ := args.Get("items")
		return v, nil
	})
	lib.RegisterFunction("TakeNullableUnionItems", func(args *Object) (any, error) {
		v, _ := args.Get("items")
		return v, nil
	})
	lib.RegisterFunction("Fallback", func(args *Object) (any, error) {
		v, _ := args.Get("value")
		if v == nil {
			fb, _ := args.Get("fallback")
			return fb, nil
		}
		return v, nil
	})
	lib.RegisterFunction("FailNow", func(args *Object) (any, error) {
		return nil, errors.New("boom")
	})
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

func TestFunctionContractRequiredAnyAndNullDistinctions(t *testing.T) {
	lib := loadContractTestLibrary(t)

	val, parseErrs, runErrs := evalBoxValue(t, lib, `root = Col([Box(@TakeAny())])`, nil)
	if !hasErrorCode(parseErrs, "missing-required") {
		t.Fatalf("expected missing-required parse error, got %+v", parseErrs)
	}
	if val != nil {
		t.Fatalf("expected nil value on missing required any, got %#v", val)
	}
	if len(runErrs) != 0 {
		t.Fatalf("expected no duplicate standalone runtime errors, got %+v", runErrs)
	}

	val, parseErrs, runErrs = evalBoxValue(t, lib, `root = Col([Box(@TakeAny(null))])`, nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("explicit null for required any should succeed, parse=%+v run=%+v", parseErrs, runErrs)
	}
	obj, ok := val.(*Object)
	if !ok {
		t.Fatalf("expected object result, got %#v", val)
	}
	if hasReq, _ := obj.Get("hasReq"); hasReq != true {
		t.Fatalf("expected requiredAny present, got %#v", hasReq)
	}
	if req, _ := obj.Get("req"); req != nil {
		t.Fatalf("expected requiredAny nil, got %#v", req)
	}
	if hasOpt, _ := obj.Get("hasOpt"); hasOpt != false {
		t.Fatalf("expected optionalAny absent, got %#v", hasOpt)
	}

	val, parseErrs, runErrs = evalBoxValue(t, lib, "$x = null\nroot = Col([Box(@TakeAny($x, $x))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("dynamic null for required any should succeed, parse=%+v run=%+v", parseErrs, runErrs)
	}
	obj, ok = val.(*Object)
	if !ok {
		t.Fatalf("expected object result, got %#v", val)
	}
	if hasReq, _ := obj.Get("hasReq"); hasReq != true {
		t.Fatalf("expected dynamic null requiredAny present, got %#v", hasReq)
	}
	if req, _ := obj.Get("req"); req != nil {
		t.Fatalf("expected dynamic null requiredAny nil, got %#v", req)
	}
	if hasOpt, _ := obj.Get("hasOpt"); hasOpt != false {
		t.Fatalf("expected dynamic null optionalAny skipped, got %#v", hasOpt)
	}

	val, parseErrs, runErrs = evalBoxValue(t, lib, `root = Col([Box(@TakeTyped(null))])`, nil)
	if !hasErrorCode(parseErrs, "null-required") {
		t.Fatalf("expected null-required for typed param, got %+v", parseErrs)
	}
	if val != nil || len(runErrs) != 0 {
		t.Fatalf("expected nil value and no standalone runtime error, val=%#v run=%+v", val, runErrs)
	}

	val, parseErrs, runErrs = evalBoxValue(t, lib, "$n = null\nroot = Col([Box(@TakeTyped($n))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("nullable dynamic state for typed param should preserve empty-state semantics, parse=%+v run=%+v", parseErrs, runErrs)
	}
	if val != nil {
		t.Fatalf("expected nil for empty dynamic typed param, got %#v", val)
	}
}

func TestFunctionContractDefaultsAndOptionalSemantics(t *testing.T) {
	lib := loadContractTestLibrary(t)

	for _, tc := range []struct {
		name   string
		source string
	}{
		{"missing", `root = Col([Box(@TakeDefault())])`},
		{"explicitNull", `root = Col([Box(@TakeDefault(null, null, null))])`},
		{"dynamicNull", "$a = null\nroot = Col([Box(@TakeDefault($a, $a, $a))])"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, nil)
			if len(parseErrs) != 0 || len(runErrs) != 0 {
				t.Fatalf("expected no errors, parse=%+v run=%+v", parseErrs, runErrs)
			}
			obj, ok := val.(*Object)
			if !ok {
				t.Fatalf("expected object result, got %#v", val)
			}
			if got, _ := obj.Get("reqDef"); got != "fallback-req" {
				t.Fatalf("reqDef = %#v, want fallback-req", got)
			}
			if got, _ := obj.Get("optDef"); got != "fallback-opt" {
				t.Fatalf("optDef = %#v, want fallback-opt", got)
			}
			if hasPlain, _ := obj.Get("hasPlain"); hasPlain != false {
				t.Fatalf("optPlain should be omitted, got hasPlain=%#v", hasPlain)
			}
		})
	}
}

func TestComponentsAndActionsNotBlanketNullable(t *testing.T) {
	lib := loadContractTestLibrary(t)

	prog := lib.Parse(`root = Col([Box(null)])`)
	if !hasErrorCode(prog.Errors, "null-required") {
		t.Fatalf("component required any should still reject explicit null, got %+v", prog.Errors)
	}

	prog = lib.Parse(`root = Col([Box(@Send(null))])`)
	if !hasErrorCode(prog.Errors, "null-required") {
		t.Fatalf("action required any should still reject explicit null, got %+v", prog.Errors)
	}

	val, parseErrs, runErrs := evalBoxValue(t, lib, "$p = null\nroot = Col([Box(@Send($p))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("unexpected errors for dynamic null action arg: parse=%+v run=%+v", parseErrs, runErrs)
	}
	plan, ok := val.(*ActionPlan)
	if !ok || len(plan.Steps) != 0 {
		t.Fatalf("action with dynamic null required arg should produce empty plan, got %#v", val)
	}
}

func TestFunctionContractUnionSchemas(t *testing.T) {
	lib := loadContractTestLibrary(t)

	validCases := []struct {
		name   string
		source string
		want   any
	}{
		{"seqArray", `root = Col([Box(@TakeSeqUnion([1, 2]))])`, []any{1.0, 2.0}},
		{"seqString", `root = Col([Box(@TakeSeqUnion("abc"))])`, "abc"},
		{"scalarString", `root = Col([Box(@TakeScalarUnion("abc"))])`, "abc"},
		{"scalarNumber", `root = Col([Box(@TakeScalarUnion(42))])`, 42.0},
		{"typeArrayString", `root = Col([Box(@TakeTypeArray("abc", null))])`, "abc"},
		{"typeArrayNumber", `root = Col([Box(@TakeTypeArray(7, "ok"))])`, 7.0},
		{"oneOfString", `root = Col([Box(@TakeOneOf("abc"))])`, "abc"},
		{"oneOfNumber", `root = Col([Box(@TakeOneOf(9))])`, 9.0},
		{"typedListUnionArray", `root = Col([Box(@TakeTypedListUnion([1, 2]))])`, []any{1.0, 2.0}},
		{"typedListUnionString", `root = Col([Box(@TakeTypedListUnion("ok"))])`, "ok"},
		{"unionItems", `root = Col([Box(@TakeUnionItems(["a", 1]))])`, []any{"a", 1.0}},
		{"nullableUnionItems", `root = Col([Box(@TakeNullableUnionItems(["a", null]))])`, []any{"a", nil}},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, nil)
			if len(parseErrs) != 0 || len(runErrs) != 0 {
				t.Fatalf("unexpected errors: parse=%+v run=%+v", parseErrs, runErrs)
			}
			if !reflect.DeepEqual(val, tc.want) {
				t.Fatalf("got %#v, want %#v", val, tc.want)
			}
		})
	}

	val, parseErrs, runErrs := evalBoxValue(t, lib, `root = Col([Box(@TakeNullableUnion(null))])`, nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("nullable union should accept explicit null, parse=%+v run=%+v", parseErrs, runErrs)
	}
	if obj, ok := val.(*Object); !ok {
		t.Fatalf("expected object, got %#v", val)
	} else if has, _ := obj.Get("has"); has != true {
		t.Fatalf("expected input present")
	}

	invalidParseCases := []struct {
		name   string
		source string
		code   string
	}{
		{"seqNumber", `root = Col([Box(@TakeSeqUnion(123))])`, "type-mismatch"},
		{"seqBool", `root = Col([Box(@TakeSeqUnion(true))])`, "type-mismatch"},
		{"seqObj", `root = Col([Box(@TakeSeqUnion({a: 1}))])`, "type-mismatch"},
		{"seqNull", `root = Col([Box(@TakeSeqUnion(null))])`, "null-required"},
		{"scalarBool", `root = Col([Box(@TakeScalarUnion(true))])`, "type-mismatch"},
		{"scalarArray", `root = Col([Box(@TakeScalarUnion([1]))])`, "type-mismatch"},
		{"scalarNull", `root = Col([Box(@TakeScalarUnion(null))])`, "null-required"},
		{"nullableUnionMissing", `root = Col([Box(@TakeNullableUnion())])`, "missing-required"},
		{"nullableUnionNumber", `root = Col([Box(@TakeNullableUnion(123))])`, "type-mismatch"},
		{"typeArrayBool", `root = Col([Box(@TakeTypeArray(true))])`, "type-mismatch"},
		{"typeArrayNull", `root = Col([Box(@TakeTypeArray(null))])`, "null-required"},
		{"oneOfBool", `root = Col([Box(@TakeOneOf(false))])`, "type-mismatch"},
		{"typedListUnionBadItem", `root = Col([Box(@TakeTypedListUnion([1, "bad"]))])`, "type-mismatch"},
		{"typedListUnionNullItem", `root = Col([Box(@TakeTypedListUnion([1, null]))])`, "type-mismatch"},
		{"unionItemsBool", `root = Col([Box(@TakeUnionItems(["a", true]))])`, "type-mismatch"},
		{"unionItemsNull", `root = Col([Box(@TakeUnionItems(["a", null]))])`, "type-mismatch"},
		{"nullableUnionItemsBool", `root = Col([Box(@TakeNullableUnionItems(["a", true]))])`, "type-mismatch"},
	}
	for _, tc := range invalidParseCases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, _ := evalBoxValue(t, lib, tc.source, nil)
			if !hasErrorCode(parseErrs, tc.code) {
				t.Fatalf("expected %s, got %+v", tc.code, parseErrs)
			}
			if val != nil {
				t.Fatalf("expected nil value on invalid call, got %#v", val)
			}
		})
	}

	dynamicRejectCases := []struct {
		name   string
		source string
		state  map[string]any
	}{
		{"seqBool", `root = Col([Box(@TakeSeqUnion($x))])`, map[string]any{"$x": true}},
		{"seqComponent", `root = Col([Box(@TakeSeqUnion(Tag("hi")))])`, nil},
		{"scalarComponent", `root = Col([Box(@TakeScalarUnion(Tag("hi")))])`, nil},
		{"scalarNaN", `root = Col([Box(@TakeScalarUnion($x))])`, map[string]any{"$x": math.NaN()}},
		{"scalarInf", `root = Col([Box(@TakeScalarUnion($x))])`, map[string]any{"$x": math.Inf(1)}},
		{"nullableUnionNum", `root = Col([Box(@TakeNullableUnion($x))])`, map[string]any{"$x": 5.0}},
		{"typedListBadElem", `root = Col([Box(@TakeTypedListUnion($x))])`, map[string]any{"$x": []any{1.0, "x"}}},
		{"unionItemsNaN", `root = Col([Box(@TakeUnionItems($x))])`, map[string]any{"$x": []any{"a", math.NaN()}}},
	}
	for _, tc := range dynamicRejectCases {
		t.Run("runtime_"+tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
			if len(parseErrs) != 0 {
				t.Fatalf("expected no parse errors, got %+v", parseErrs)
			}
			if val != nil {
				t.Fatalf("expected nil result on runtime mismatch, got %#v", val)
			}
			if len(runErrs) == 0 {
				t.Fatalf("expected runtime error for %s", tc.name)
			}
		})
	}
}

func TestNestedFunctionErrorsNotSwallowed(t *testing.T) {
	lib := loadContractTestLibrary(t)

	cases := []struct {
		name   string
		source string
		state  map[string]any
	}{
		{"fallbackAroundTypeMismatch", `root = Col([Box(@Fallback(@TakeTyped("bad"), "ok"))])`, nil},
		{"fallbackAroundMissingRequired", `root = Col([Box(@Fallback(@TakeAny(), "ok"))])`, nil},
		{"fallbackAroundNullRequired", `root = Col([Box(@Fallback(@TakeTyped(null), "ok"))])`, nil},
		{"fallbackAroundUnionMismatch", `root = Col([Box(@Fallback(@TakeSeqUnion(123), "ok"))])`, nil},
		{"fallbackAroundUnknownFn", `root = Col([Box(@Fallback(@NoSuchFn(1), "ok"))])`, nil},
		{"fallbackAroundRefError", "bad = @TakeTyped(\"bad\")\nroot = Col([Box(@Fallback(bad, \"ok\"))])", nil},
		{"fallbackAroundRuntimeTypeMismatch", `root = Col([Box(@Fallback(@TakeTyped($x), "ok"))])`, map[string]any{"$x": "bad"}},
		{"fallbackAroundRuntimeThrow", `root = Col([Box(@Fallback(@FailNow(), "ok"))])`, nil},
		{"takeAnyAroundParseError", `root = Col([Box(@TakeAny(@TakeTyped("bad")))])`, nil},
		{"sumAroundParseError", `root = Col([Box(@Sum([1, @TakeTyped("bad")]))])`, nil},
		{"filterAroundParseError", `root = Col([Box(@Filter(@TakeSeqUnion(123), "a", "==", 1))])`, nil},
		{"sortAroundParseError", `root = Col([Box(@Sort(@TakeSeqUnion(123), "a"))])`, nil},
		{"eachAroundParseError", `root = Col([Box(@Each(@TakeSeqUnion(123), "x", x))])`, nil},
		{"fallbackAroundFilterError", `root = Col([Box(@Fallback(@Filter(@TakeSeqUnion(123), "a", "==", 1), [1]))])`, nil},
		{"fallbackAroundEachError", `root = Col([Box(@Fallback(@Each(@TakeSeqUnion(123), "x", x), [1]))])`, nil},
		{"fallbackAroundEachItemError", `root = Col([Box(@Fallback(@Each([1, 2], "x", @TakeTyped("bad")), [1]))])`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, _, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
			if val != nil {
				t.Fatalf("nested error was swallowed into %#v", val)
			}
			if len(runErrs) == 0 {
				t.Fatalf("expected runtime error when nested error propagated")
			}
		})
	}

	val, parseErrs, runErrs := evalBoxValue(t, lib, "$x = null\nroot = Col([Box(@Fallback($x, \"ok\"))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("normal null state should still fall back cleanly, parse=%+v run=%+v", parseErrs, runErrs)
	}
	if val != "ok" {
		t.Fatalf("expected fallback \"ok\", got %#v", val)
	}
}

func TestComponentToleranceAndStreamingPreserved(t *testing.T) {
	lib := loadContractTestLibrary(t)

	prog := lib.Parse(`root = Col([Box("ok", "invalid-mode", true), Box("sibling")])`)
	if prog.Root == nil {
		t.Fatalf("expected root to survive degraded optional component props")
	}
	degraded := 0
	for _, e := range prog.Errors {
		if e.Degraded {
			degraded++
		}
	}
	if degraded < 2 {
		t.Fatalf("expected degraded errors for optional invalid props, got %+v", prog.Errors)
	}
	root, runErrs := prog.Evaluate(nil)
	if root == nil || len(runErrs) != 0 {
		t.Fatalf("expected clean evaluation of degraded component, root=%v errs=%+v", root, runErrs)
	}

	streamProg := lib.Parse(`root = Col([Box(@TakeTyped(1, "sho`)
	if !streamProg.Incomplete {
		t.Fatalf("expected incomplete streaming program")
	}
	if len(streamProg.Errors) != 0 {
		t.Fatalf("expected partial enum streaming tolerance, got %+v", streamProg.Errors)
	}

	slotProg := lib.Parse(`root = Col([Box("ok", null, 100, Tag("t"))])`)
	if len(slotProg.Errors) != 0 {
		t.Fatalf("expected valid component slot and width union, got %+v", slotProg.Errors)
	}
}

func TestErrorMessagesNeverLeakUserData(t *testing.T) {
	lib := loadContractTestLibrary(t)
	const sentinel = "TOP_SECRET_USER_DATA_918273"

	cases := []struct {
		source string
		state  map[string]any
	}{
		{`root = Col([Box(@TakeTyped("` + sentinel + `"))])`, nil},
		{`root = Col([Box(@TakeTyped(1, "` + sentinel + `"))])`, nil},
		{`root = Col([Box(@TakeTypedListUnion(["` + sentinel + `"]))])`, nil},
		{`root = Col([Box(@TakeTyped($s))])`, map[string]any{"$s": sentinel}},
		{`root = Col([Box(@TakeTyped(1, $s))])`, map[string]any{"$s": sentinel}},
		{`root = Col([Box(@TakeNullableUnion($s))])`, map[string]any{"$s": map[string]any{"k": sentinel}}},
		{`root = Col([Box(@TakeSeqUnion($s))])`, map[string]any{"$s": 99999.0}},
		{`root = Col([Box(@Fallback(@TakeTyped("` + sentinel + `"), "` + sentinel + `"))])`, nil},
	}
	for i, tc := range cases {
		_, parseErrs, runErrs := evalBoxValue(t, lib, tc.source, tc.state)
		for _, e := range append(parseErrs, runErrs...) {
			if strings.Contains(e.Message, sentinel) {
				t.Fatalf("case %d leaked user data in error message: %q", i, e.Message)
			}
		}
	}
}
