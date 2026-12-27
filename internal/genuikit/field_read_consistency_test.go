package genuikit

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestCrossPathFieldReadConsistency(t *testing.T) {
	var nilObj *openuilang.Object

	sampleObj := object(
		"name", "a中😀",
		"empty", "",
		"zwj", "👨‍👩‍👧‍👦",
		"comb", "e\u0301",
		"nullVal", nil,
		"num", 12.5,
		"flag", false,
		"length", 77.0,
		"0", "zero-own",
		"01", "padded-own",
		"a.b", "top-dotted",
		"shadow.k", nil,
		"shadow", object("k", "nested-k"),
		"a", object(
			"b", "nested-b",
			"b.c", "inner-dotted",
			"0", "inner-zero",
			"01", "inner-padded",
			"nullSub", nil,
		),
		"items", []any{
			object("title", "你好😀", "tags", []any{"go", "测试"}),
			nil,
		},
		"matrix", []any{[]any{"p", "q"}, []any{"🎉"}},
		"姓名", "李四",
		"指标.均值", 9.25,
		"数据", object("标题", "🚀语言"),
		"０", "fw-zero",
		"a..b", "literal-double-dot",
		"[0]", "literal-bracket-zero",
	)

	receivers := []struct {
		name  string
		value any
	}{
		{"object", sampleObj},
		{"empty-object", object()},
		{"typed-nil-object", nilObj},
		{"nil", nil},
		{"array-strings", []any{"", "abc", "你好", "😀", "a中😀"}},
		{"array-mixed", []any{object("a", 1.0), nil, []any{"x"}}},
		{"empty-array", []any{}},
		{"text-empty", ""},
		{"text-ascii", "hello"},
		{"text-bmp", "中文"},
		{"text-emoji", "😀"},
		{"text-zwj", "👨‍👩‍👧‍👦"},
		{"number", 42.0},
		{"bool", true},
	}

	paths := []string{
		"",
		"name",
		"name.length",
		"name.0",
		"name[0]",
		"name.toUpperCase",
		"name.length.length",
		"empty.length",
		"zwj.length",
		"comb.length",
		"length",
		"length.length",
		"0",
		"[0]",
		"1",
		"[1]",
		"4",
		"[4]",
		"100",
		"[100]",
		"10000",
		"[10000]",
		"0.length",
		"[0].length",
		"3.length",
		"[3].length",
		"0.a",
		"[0].a",
		"1.a",
		"[1].a",
		"2[0]",
		"[2][0]",
		"2[0].length",
		"01",
		"[01]",
		"00",
		" ",
		" 0",
		"0 ",
		"\u00a00",
		"\ufeff0",
		"+0",
		"-0",
		"-1",
		"1.0",
		"1e0",
		"0x1",
		"0b1",
		"0o1",
		"０",
		"a.b",
		"shadow.k",
		"a.b.c",
		"a.0",
		"a[0]",
		"a.01",
		"a.nullSub",
		"a.nullSub.x",
		"nullVal",
		"nullVal.length",
		"nullVal[0]",
		"missing",
		"missing.length",
		"items.length",
		"items[0].title",
		"items.0.title",
		"items[0].title.length",
		"items.0.title.length",
		"items[0].tags[1]",
		"items[0].tags[1].length",
		"items[0].tags.01",
		"items[1]",
		"items[1].title",
		"items[9]",
		"matrix[0][1]",
		"matrix.0.1",
		"matrix[1][0].length",
		"姓名",
		"姓名.length",
		"指标.均值",
		"数据.标题.length",
		"a..b",
		".a",
		"a.",
		"a[]",
		"a[0",
		"a]",
		"toString",
		"__proto__",
		"constructor",
		"push",
		"num.length",
		"flag.length",
	}

	for _, r := range receivers {
		for _, p := range paths {
			gotOpenUI, foundOpenUI, reasonOpenUI := openuilang.CompileFieldPath(p, 0, 0).Read(r.value)
			gotKit, foundKit, reasonKit := compilePath(p).read(r.value)
			if foundOpenUI != foundKit || reasonOpenUI != reasonKit || !reflect.DeepEqual(gotOpenUI, gotKit) {
				t.Fatalf("mismatch for receiver=%s path=%q: openuilang=(%#v, %v, %q) genuikit=(%#v, %v, %q)",
					r.name, p, gotOpenUI, foundOpenUI, reasonOpenUI, gotKit, foundKit, reasonKit)
			}
		}
	}

	deep := any("😀")
	parts := make([]string, maxPathDepth-1)
	for i := range parts {
		parts[i] = fmt.Sprintf("k%d", i)
	}
	for i := len(parts) - 1; i >= 0; i-- {
		deep = object(parts[i], deep)
	}
	deepPath := strings.Join(parts, ".") + ".length"
	v1, f1, r1 := openuilang.CompileFieldPath(deepPath, 0, 0).Read(deep)
	v2, f2, r2 := compilePath(deepPath).read(deep)
	if !f1 || !f2 || r1 != "" || r2 != "" || v1 != 2.0 || v2 != 2.0 {
		t.Fatalf("depth-%d boundary mismatch: openuilang=(%#v,%v,%q) genuikit=(%#v,%v,%q)",
			maxPathDepth, v1, f1, r1, v2, f2, r2)
	}

	valNull, foundNull, reasonNull := compilePath("nullVal").read(sampleObj)
	if !foundNull || reasonNull != "" || valNull != nil {
		t.Fatalf("explicit null read = (%#v, %v, %q), want (nil, true, \"\")", valNull, foundNull, reasonNull)
	}
	valMiss, foundMiss, reasonMiss := compilePath("absent").read(sampleObj)
	if foundMiss || reasonMiss != "" || valMiss != nil {
		t.Fatalf("missing read = (%#v, %v, %q), want (nil, false, \"\")", valMiss, foundMiss, reasonMiss)
	}
	valShadow, foundShadow, reasonShadow := compilePath("shadow.k").read(sampleObj)
	if !foundShadow || reasonShadow != "" || valShadow != nil {
		t.Fatalf("own dotted explicit null read = (%#v, %v, %q), want (nil, true, \"\")", valShadow, foundShadow, reasonShadow)
	}
	valArrNull, foundArrNull, reasonArrNull := compilePath("items[1]").read(sampleObj)
	if !foundArrNull || reasonArrNull != "" || valArrNull != nil {
		t.Fatalf("array explicit null read = (%#v, %v, %q), want (nil, true, \"\")", valArrNull, foundArrNull, reasonArrNull)
	}
}

func TestGenuikitFunctionsTextLengthAndWritePolicyUnchanged(t *testing.T) {
	rows := []any{
		object("id", 1.0, "text", "a", "done", false),
		object("id", 2.0, "text", "😀", "done", false),
		object("id", 3.0, "text", "你好😀", "done", false),
	}

	found, err := listFunctions["Find"](arguments{object("list", rows, "field", "text.length", "value", 2.0)})
	if err != nil || !same(found, rows[1]) {
		t.Fatalf("Find(text.length == 2) = (%#v, %v), want rows[1]", found, err)
	}

	joined, err := textFunctions["Join"](arguments{object("list", []any{"", "a", "你好", "😀"}, "sep", ",", "field", "length")})
	if err != nil || joined != "0,1,2,2" {
		t.Fatalf("Join(length) = (%#v, %v), want \"0,1,2,2\"", joined, err)
	}

	updated, err := listFunctions["Update"](arguments{object(
		"list", rows,
		"field", "text.length",
		"value", 4.0,
		"setField", "done",
		"setValue", true,
	)})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	gotDone, ok, reason := compilePath("[2].done").read(updated)
	if !ok || reason != "" || gotDone != true {
		t.Fatalf("updated[2].done = (%#v, %v, %q), want true", gotDone, ok, reason)
	}

	if _, reason := compilePath("text.length").set(rows[0], 5.0, true); reason == "" {
		t.Fatalf("expected writing text.length to fail")
	}
	if _, reason := compilePath("length").set([]any{"a"}, 5.0, true); reason == "" {
		t.Fatalf("expected writing array.length to fail")
	}
	if _, reason := compilePath("[5]").set([]any{"a"}, "x", true); reason == "" {
		t.Fatalf("expected out-of-bounds array write to fail without auto-expanding")
	}
}
