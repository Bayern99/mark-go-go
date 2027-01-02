package openuilang

import (
	"reflect"
	"testing"
)

func makeTestObject(pairs ...any) *Object {
	out := NewObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		out.Set(pairs[i].(string), pairs[i+1])
	}
	return out
}

func resolveTestField(object any, path string) any {
	return resolveFieldPath(object, CompileFieldPath(path, 0, 0))
}

func TestFieldReadContractSingleAndNested(t *testing.T) {
	var nilObj *Object

	root := makeTestObject(
		"name", "a中😀",
		"empty", "",
		"zwj", "👨‍👩‍👧‍👦",
		"comb", "e\u0301",
		"nullVal", nil,
		"undefVal", undefined,
		"num", 42.0,
		"flag", true,
		"length", 99.0,
		"0", "zero-key",
		"01", "padded-key",
		"a.b", "own-dotted",
		"shadow.x", nil,
		"shadow", makeTestObject("x", "nested-shadowed"),
		"a", makeTestObject(
			"b", "nested-b",
			"b.c", "inner-dotted",
			"c", makeTestObject("d", 7.0),
			"01", "inner-padded",
		),
		"items", []any{
			makeTestObject("title", "你好😀", "tags", []any{"go", "语言"}),
			nil,
		},
		"matrix", []any{[]any{"x", "y"}, []any{"🎉"}},
		"姓名", "张三",
		"指标.均值", 3.5,
		"数据", makeTestObject("标题", "🚀测试"),
		"０", "fullwidth-zero",
		"a..b", "weird-own",
		".lead", "leading-dot-own",
		"emptyKey", makeTestObject("", "inner-empty"),
	)

	cases := []struct {
		name   string
		target any
		path   string
		want   any
	}{
		{"empty-path-object", root, "", root},
		{"empty-path-scalar", "hi", "", "hi"},
		{"empty-path-null", nil, "", nil},
		{"empty-path-undefined", undefined, "", nil},
		{"own-field", root, "name", "a中😀"},
		{"own-length", root, "length", 99.0},
		{"own-numeric-key", root, "0", "zero-key"},
		{"own-padded-key", root, "01", "padded-key"},
		{"own-dotted-beats-nested", root, "a.b", "own-dotted"},
		{"own-dotted-null-shadows-nested", root, "shadow.x", nil},
		{"nested-own-dotted", root, "a.b.c", "inner-dotted"},
		{"nested-padded-key", root, "a.01", "inner-padded"},
		{"own-weird-key", root, "a..b", "weird-own"},
		{"own-leading-dot-key", root, ".lead", "leading-dot-own"},
		{"malformed-leading-dot", makeTestObject("", makeTestObject("x", 1.0)), ".x", nil},
		{"malformed-trailing-dot", root, "emptyKey.", nil},
		{"malformed-double-dot", makeTestObject("a", makeTestObject("", makeTestObject("b", 1.0))), "a..b", nil},
		{"text-length-top-empty", "", "length", 0.0},
		{"text-length-top-ascii", "abc", "length", 3.0},
		{"text-length-top-bmp", "你好", "length", 2.0},
		{"text-length-top-surrogate", "😀", "length", 2.0},
		{"text-length-nested-mixed", root, "name.length", 4.0},
		{"text-length-nested-empty", root, "empty.length", 0.0},
		{"text-length-nested-zwj", root, "zwj.length", 11.0},
		{"text-length-nested-combining", root, "comb.length", 2.0},
		{"text-length-non-ascii-key", root, "姓名.length", 2.0},
		{"text-length-deep-non-ascii", root, "数据.标题.length", 4.0},
		{"own-non-ascii-dotted", root, "指标.均值", 3.5},
		{"own-fullwidth-digit", root, "０", "fullwidth-zero"},
		{"text-no-index-dot", root, "name.0", nil},
		{"text-no-index-bracket", root, "name[0]", nil},
		{"text-no-prototype", root, "name.toUpperCase", nil},
		{"text-length-no-chain", root, "name.length.length", nil},
		{"array-length-top", []any{"a", "b"}, "length", 2.0},
		{"array-length-nested", root, "items.length", 2.0},
		{"array-dot-index", root, "items.0.title", "你好😀"},
		{"array-bracket-index", root, "items[0].title", "你好😀"},
		{"array-bracket-text-length", root, "items[0].title.length", 4.0},
		{"array-dot-text-length", root, "items.0.title.length", 4.0},
		{"array-nested-bracket", root, "items[0].tags[1]", "语言"},
		{"array-nested-bracket-length", root, "items[0].tags[1].length", 2.0},
		{"matrix-bracket-bracket", root, "matrix[0][1]", "y"},
		{"matrix-emoji-length", root, "matrix[1][0].length", 2.0},
		{"top-bracket-array", []any{"first", "second"}, "[1]", "second"},
		{"top-bracket-on-object-rejected", makeTestObject("0", "zero"), "[0]", nil},
		{"nested-bracket-on-object-rejected", makeTestObject("a", makeTestObject("0", "zero")), "a[0]", nil},
		{"array-out-of-bounds", root, "items[5]", nil},
		{"array-explicit-null-elem", root, "items[1]", nil},
		{"array-traverse-through-null", root, "items[1].title", nil},
		{"null-field-traverse", root, "nullVal.length", nil},
		{"undefined-field-traverse", root, "undefVal.length", nil},
		{"missing-field", root, "missing", nil},
		{"missing-field-traverse", root, "missing.length", nil},
		{"typed-nil-object", nilObj, "a", nil},
		{"nil-receiver", nil, "a.b", nil},
		{"number-length-rejected", root, "num.length", nil},
		{"bool-length-rejected", root, "flag.length", nil},
		{"object-no-prototype-tostring", makeTestObject("a", 1.0), "toString", nil},
		{"object-no-prototype-proto", makeTestObject("a", 1.0), "__proto__", nil},
		{"object-no-synthetic-length", makeTestObject("a", 1.0), "length", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveTestField(tc.target, tc.path)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("resolveTestField(%q) = %#v, want %#v", tc.path, got, tc.want)
			}
		})
	}

	arr := []any{"zero", "one", "two"}
	invalidIndices := []string{
		" ", " 0", "0 ", "\t0", "\u00a00", "\ufeff0",
		"00", "01", "+0", "-0", "+1", "-1",
		"1.0", "1.", ".0", "1e0", "1E0",
		"0x1", "0X1", "0b1", "0o1",
		"０", "NaN", "Infinity", "push", "toString", "slice",
	}
	for _, bad := range invalidIndices {
		if got := member(arr, bad); got != nil {
			t.Fatalf("member(arr, %q) = %#v, want nil", bad, got)
		}
		if got := resolveTestField(arr, bad); got != nil {
			t.Fatalf("resolveTestField(arr, %q) = %#v, want nil", bad, got)
		}
		if got := resolveTestField(arr, "["+bad+"]"); got != nil {
			t.Fatalf("resolveTestField(arr, %q) = %#v, want nil", "["+bad+"]", got)
		}
	}

	for i, want := range arr {
		key := string(rune('0' + i))
		if got := member(arr, key); got != want {
			t.Fatalf("member(arr, %q) = %#v, want %#v", key, got, want)
		}
		if got := resolveTestField(arr, key); got != want {
			t.Fatalf("resolveTestField(arr, %q) = %#v, want %#v", key, got, want)
		}
		if got := resolveTestField(arr, "["+key+"]"); got != want {
			t.Fatalf("resolveTestField(arr, %q) = %#v, want %#v", "["+key+"]", got, want)
		}
	}
	if got := member("a中😀", "length"); got != 4.0 {
		t.Fatalf("member(text, length) = %#v, want 4", got)
	}
	if got := member("a中😀", "0"); got != nil {
		t.Fatalf("member(text, 0) = %#v, want nil", got)
	}
}

func TestFieldReadPreservesProjectionIndexSortFilter(t *testing.T) {
	rows := []any{
		makeTestObject("tags", []any{"😀😀"}),
		makeTestObject("tags", []any{"a"}),
		makeTestObject("tags", []any{"你好"}),
	}
	sorted := builtinFunction("Sort", []any{rows, "tags[0].length", "asc"}).([]any)
	wantOrder := []any{rows[1], rows[2], rows[0]}
	if !reflect.DeepEqual(sorted, wantOrder) {
		t.Fatalf("Sort by tags[0].length = %#v, want %#v", sorted, wantOrder)
	}
	filtered := builtinFunction("Filter", []any{rows, "tags[0].length", "==", 4.0}).([]any)
	if len(filtered) != 1 || filtered[0] != rows[0] {
		t.Fatalf("Filter by tags[0].length == 4 = %#v, want [rows[0]]", filtered)
	}

	ctx := &evalContext{
		getState:   func(string) any { return nil },
		resolveRef: func(string) any { return nil },
		faults:     &evalFaults{},
	}
	proj := ctx.evaluate(&node{
		k:    kMember,
		name: "name",
		a: &node{
			k: kArr,
			args: []*node{
				literalNode(makeTestObject("name", "Ada")),
				literalNode(makeTestObject("name", nil)),
				literalNode(makeTestObject()),
			},
		},
	}, false)
	if !reflect.DeepEqual(proj, []any{"Ada", nil, nil}) {
		t.Fatalf("array projection = %#v, want [Ada, nil, nil]", proj)
	}
	idx := ctx.evaluate(&node{
		k: kIndex,
		a: literalNode([]any{"x", "y"}),
		b: &node{k: kNum, num: 1},
	}, false)
	if idx != "y" {
		t.Fatalf("kIndex array = %#v, want y", idx)
	}
	objIdx := ctx.evaluate(&node{
		k: kIndex,
		a: literalNode(makeTestObject("a.b", "dot")),
		b: &node{k: kStr, str: "a.b"},
	}, false)
	if objIdx != "dot" {
		t.Fatalf("kIndex object = %#v, want dot", objIdx)
	}
}
