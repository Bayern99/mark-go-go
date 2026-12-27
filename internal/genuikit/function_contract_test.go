package genuikit

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func splitTopLevelParams(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(raw[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(raw[start:]))
	return out
}

func parseSignatureParams(signature string) (names []string, required []string) {
	open := strings.IndexByte(signature, '(')
	close := strings.LastIndexByte(signature, ')')
	if open < 0 || close <= open {
		return nil, nil
	}
	for _, part := range splitTopLevelParams(signature[open+1 : close]) {
		head, _, _ := strings.Cut(part, ":")
		head = strings.TrimSpace(head)
		optional := strings.HasSuffix(head, "?")
		name := strings.TrimSuffix(head, "?")
		names = append(names, name)
		if !optional {
			required = append(required, name)
		}
	}
	return names, required
}

func TestCatalogFunctionRequiredMatchesPublicSignatures(t *testing.T) {
	var raw struct {
		Schema struct {
			Functions map[string]struct {
				Params struct {
					Properties json.RawMessage `json:"properties"`
					Required   []string        `json:"required"`
				} `json:"params"`
			} `json:"functions"`
		} `json:"schema"`
		Functions map[string]struct {
			Signature string `json:"signature"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(catalog, &raw); err != nil {
		t.Fatalf("unmarshal catalog: %v", err)
	}
	for name, doc := range raw.Functions {
		spec, ok := raw.Schema.Functions[name]
		if !ok {
			t.Fatalf("function %s missing from schema.functions", name)
		}
		sigNames, sigRequired := parseSignatureParams(doc.Signature)
		wantReq := sigRequired
		if wantReq == nil {
			wantReq = []string{}
		}
		gotReq := spec.Params.Required
		if gotReq == nil {
			gotReq = []string{}
		}
		if !reflect.DeepEqual(gotReq, wantReq) {
			t.Errorf("%s required = %v, signature %q requires %v", name, gotReq, doc.Signature, wantReq)
		}
		var propMap map[string]json.RawMessage
		if err := json.Unmarshal(spec.Params.Properties, &propMap); err != nil {
			t.Fatalf("%s properties decode: %v", name, err)
		}
		if len(propMap) != len(sigNames) {
			t.Errorf("%s property count = %d, signature has %d (%v)", name, len(propMap), len(sigNames), sigNames)
		}
		for _, paramName := range sigNames {
			if _, exists := propMap[paramName]; !exists {
				t.Errorf("%s missing schema property %q from signature %q", name, paramName, doc.Signature)
			}
		}
	}
}

func evalGenUIText(t *testing.T, source string, state map[string]any) (any, []openuilang.Error, []openuilang.Error) {
	t.Helper()
	lib, err := NewLibrary(Environment{Location: time.UTC})
	if err != nil {
		t.Fatalf("load library: %v", err)
	}
	prog := lib.Parse(source)
	var reader openuilang.StateReader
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
	el, ok := list[0].(*openuilang.Element)
	if !ok || el == nil {
		return list[0], prog.Errors, runErrs
	}
	textVal, _ := el.Props.Get("text")
	return textVal, prog.Errors, runErrs
}

func containsCode(errs []openuilang.Error, code string) bool {
	for _, e := range errs {
		if e.Code == code {
			return true
		}
	}
	return false
}

func TestGenUIRequiredAnyFunctions(t *testing.T) {
	missingCases := []string{
		`root = Col([Text(@Append([1, 2]))])`,
		`root = Col([Text(@Prepend([1, 2]))])`,
		`root = Col([Text(@Remove([{a: 1}], "a"))])`,
		`root = Col([Text(@Update([{a: 1}], "a", 1, "b"))])`,
		`root = Col([Text(@Toggle([1, 2]))])`,
		`root = Col([Text(@Includes([1, 2]))])`,
		`root = Col([Text(@Find([{a: 1}], "a"))])`,
		`root = Col([Text(@IndexOf([1, 2]))])`,
		`root = Col([Text(@Default(1))])`,
		`root = Col([Text(@Default())])`,
	}
	for _, src := range missingCases {
		val, parseErrs, _ := evalGenUIText(t, src, nil)
		if !containsCode(parseErrs, "missing-required") {
			t.Errorf("%s: expected missing-required, got %+v", src, parseErrs)
		}
		if val != nil {
			t.Errorf("%s: expected nil result, got %#v", src, val)
		}
	}

	explicitNullCases := []struct {
		name   string
		source string
		check  func(t *testing.T, v any)
	}{
		{
			"appendNull",
			`root = Col([Text(@Append([1], null))])`,
			func(t *testing.T, v any) {
				if !reflect.DeepEqual(v, []any{1.0, nil}) {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"prependNull",
			`root = Col([Text(@Prepend([1], null))])`,
			func(t *testing.T, v any) {
				if !reflect.DeepEqual(v, []any{nil, 1.0}) {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"removeNull",
			`root = Col([Text(@Remove([{id: 1, v: null}, {id: 2, v: "x"}], "v", null))])`,
			func(t *testing.T, v any) {
				rows, ok := v.([]any)
				if !ok || len(rows) != 1 {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"updateSetNull",
			`root = Col([Text(@Update([{id: 1, v: "x"}], "id", 1, "v", null))])`,
			func(t *testing.T, v any) {
				rows, ok := v.([]any)
				if !ok || len(rows) != 1 {
					t.Fatalf("got %#v", v)
				}
				row, ok := rows[0].(*openuilang.Object)
				if !ok {
					t.Fatalf("got %#v", rows[0])
				}
				if field, _ := row.Get("v"); field != nil {
					t.Fatalf("expected v to be nil, got %#v", field)
				}
			},
		},
		{
			"toggleNull",
			`root = Col([Text(@Toggle([1], null))])`,
			func(t *testing.T, v any) {
				if !reflect.DeepEqual(v, []any{1.0, nil}) {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"includesNull",
			`root = Col([Text(@Includes([1, null], null))])`,
			func(t *testing.T, v any) {
				if v != true {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"findNull",
			`root = Col([Text(@Find([{id: 1, v: null}], "v", null).id)])`,
			func(t *testing.T, v any) {
				if v != 1.0 {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"indexOfNull",
			`root = Col([Text(@IndexOf([1, null], null))])`,
			func(t *testing.T, v any) {
				if v != 1.0 {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"defaultNullFallback",
			`root = Col([Text(@Default(null, null))])`,
			func(t *testing.T, v any) {
				if v != nil {
					t.Fatalf("got %#v", v)
				}
			},
		},
		{
			"defaultNullValue",
			`root = Col([Text(@Default(null, 42))])`,
			func(t *testing.T, v any) {
				if v != 42.0 {
					t.Fatalf("got %#v", v)
				}
			},
		},
	}
	for _, tc := range explicitNullCases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalGenUIText(t, tc.source, nil)
			if len(parseErrs) != 0 || len(runErrs) != 0 {
				t.Fatalf("unexpected errors: parse=%+v run=%+v", parseErrs, runErrs)
			}
			tc.check(t, val)
		})
	}

	val, parseErrs, runErrs := evalGenUIText(t, "$x = null\nroot = Col([Text(@Append([1], $x))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 || !reflect.DeepEqual(val, []any{1.0, nil}) {
		t.Fatalf("dynamic null append failed: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}

	val, parseErrs, runErrs = evalGenUIText(t, "$x = null\nroot = Col([Text(@Default($x, 7))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 || val != 7.0 {
		t.Fatalf("dynamic null default failed: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}

	val, parseErrs, runErrs = evalGenUIText(t, "$min = null\nroot = Col([Text(@Between([{v: 3}, {v: 12}], \"v\", $min, 10))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 {
		t.Fatalf("between open end failed: parse=%+v run=%+v", parseErrs, runErrs)
	}
	if rows, ok := val.([]any); !ok || len(rows) != 1 {
		t.Fatalf("expected 1 row from Between, got %#v", val)
	}
}

func TestGenUIUnionArgsAndNestedErrorPropagation(t *testing.T) {
	validUnionCases := []struct {
		name   string
		source string
		want   any
	}{
		{"includesArray", `root = Col([Text(@Includes([1, 2], 2))])`, true},
		{"includesString", `root = Col([Text(@Includes("hello", "ell"))])`, true},
		{"sliceArray", `root = Col([Text(@Slice([1, 2, 3], 1, 3))])`, []any{2.0, 3.0}},
		{"sliceString", `root = Col([Text(@Slice("hello", 1, 4))])`, "ell"},
		{"padString", `root = Col([Text(@Pad("7", 3))])`, "007"},
		{"padNumber", `root = Col([Text(@Pad(7, 3))])`, "007"},
		{"formatDateString", `root = Col([Text(@FormatDate("2026-10-09", "iso"))])`, "2026-10-09"},
		{"formatDateNumber", `root = Col([Text(@FormatDate(1791504000000, "iso"))])`, "2026-10-09"},
	}
	for _, tc := range validUnionCases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalGenUIText(t, tc.source, nil)
			if len(parseErrs) != 0 || len(runErrs) != 0 {
				t.Fatalf("unexpected errors: parse=%+v run=%+v", parseErrs, runErrs)
			}
			if !reflect.DeepEqual(val, tc.want) {
				t.Fatalf("got %#v, want %#v", val, tc.want)
			}
		})
	}

	badLiterals := []string{
		`root = Col([Text(@Includes(123, "a"))])`,
		`root = Col([Text(@Slice(123, 0))])`,
		`root = Col([Text(@Pad(true, 4))])`,
		`root = Col([Text(@FormatDate(true))])`,
		`root = Col([Text(@AddDays(false, 1))])`,
		`root = Col([Text(@AddMonths([1], 1))])`,
		`root = Col([Text(@DaysBetween(true, "2026-01-01"))])`,
		`root = Col([Text(@MonthsBetween("2026-01-01", {}))])`,
		`root = Col([Text(@StartOf([], "month"))])`,
	}
	for _, src := range badLiterals {
		val, parseErrs, _ := evalGenUIText(t, src, nil)
		if !containsCode(parseErrs, "type-mismatch") {
			t.Errorf("%s: expected type-mismatch, got %+v", src, parseErrs)
		}
		if val != nil {
			t.Errorf("%s: expected nil, got %#v", src, val)
		}
	}

	val, parseErrs, runErrs := evalGenUIText(t, "$x = null\nroot = Col([Text(@FormatDate($x))])", nil)
	if len(parseErrs) != 0 || len(runErrs) != 0 || val != nil {
		t.Fatalf("runtime empty state for FormatDate should stay quiet nil: val=%#v parse=%+v run=%+v", val, parseErrs, runErrs)
	}

	nestedErrCases := []struct {
		name   string
		source string
		state  map[string]any
	}{
		{"defaultFormatBad", `root = Col([Text(@Default(@Format("bad"), "ok"))])`, nil},
		{"defaultAppendMissing", `root = Col([Text(@Default(@Append([1]), "ok"))])`, nil},
		{"defaultSliceBad", `root = Col([Text(@Default(@Slice(123, 0), []))])`, nil},
		{"defaultDynamicBad", `root = Col([Text(@Default(@Format($x), "ok"))])`, map[string]any{"$x": "bad"}},
		{"defaultPaymentThrow", `root = Col([Text(@Default(@Payment(100, 5, 0), 0))])`, nil},
		{"appendFormatBad", `root = Col([Text(@Append([1], @Format("bad")))])`, nil},
		{"sumFormatBad", `root = Col([Text(@Sum([1, @Format("bad")]))])`, nil},
		{"betweenBadMin", `root = Col([Text(@Between([{v: 1}], "v", @Format("bad"), 10))])`, nil},
	}
	for _, tc := range nestedErrCases {
		t.Run(tc.name, func(t *testing.T) {
			val, _, runErrs := evalGenUIText(t, tc.source, tc.state)
			if val != nil {
				t.Fatalf("nested error was swallowed into %#v", val)
			}
			if len(runErrs) == 0 {
				t.Fatalf("expected runtime error")
			}
		})
	}

	const sentinel = "PRIVATE_VALUE_998877"
	_, parseErrs, runErrs = evalGenUIText(t, `root = Col([Text(@Format("`+sentinel+`"))])`, nil)
	for _, e := range append(parseErrs, runErrs...) {
		if strings.Contains(e.Message, sentinel) {
			t.Fatalf("leaked user data: %q", e.Message)
		}
	}
	_, parseErrs, runErrs = evalGenUIText(t, `root = Col([Text(@Format(1, $k))])`, map[string]any{"$k": sentinel})
	for _, e := range append(parseErrs, runErrs...) {
		if strings.Contains(e.Message, sentinel) {
			t.Fatalf("leaked user data: %q", e.Message)
		}
	}
}
