package genuikit

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func parseSignatureParams(signature string) (names []string, required []string) {
	open := strings.IndexByte(signature, '(')
	close := strings.LastIndexByte(signature, ')')
	if open < 0 || close <= open {
		return nil, nil
	}
	body := strings.TrimSpace(signature[open+1 : close])
	if body == "" {
		return nil, nil
	}
	depth, inStr, start := 0, false, 0
	emit := func(part string) {
		head, _, _ := strings.Cut(strings.TrimSpace(part), ":")
		head = strings.TrimSpace(head)
		name, optional := strings.CutSuffix(head, "?")
		names = append(names, name)
		if !optional {
			required = append(required, name)
		}
	}
	for i := 0; i < len(body); i++ {
		c := body[i]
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
				emit(body[start:i])
				start = i + 1
			}
		}
	}
	emit(body[start:])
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
		if sigRequired == nil {
			sigRequired = []string{}
		}
		gotReq := spec.Params.Required
		if gotReq == nil {
			gotReq = []string{}
		}
		if !reflect.DeepEqual(gotReq, sigRequired) {
			t.Errorf("%s required = %v, signature %q requires %v", name, gotReq, doc.Signature, sigRequired)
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
				t.Errorf("%s missing schema property %q", name, paramName)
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

func TestGenUIFunctionContracts(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		state     map[string]any
		parseCode string
		wantRun   bool
		want      any
	}{
		{"missingAppend", `root = Col([Text(@Append([1]))])`, nil, "missing-required", false, nil},
		{"missingPrepend", `root = Col([Text(@Prepend([1]))])`, nil, "missing-required", false, nil},
		{"missingRemove", `root = Col([Text(@Remove([{a: 1}], "a"))])`, nil, "missing-required", false, nil},
		{"missingUpdate", `root = Col([Text(@Update([{a: 1}], "a", 1, "b"))])`, nil, "missing-required", false, nil},
		{"missingToggle", `root = Col([Text(@Toggle([1]))])`, nil, "missing-required", false, nil},
		{"missingIncludes", `root = Col([Text(@Includes([1]))])`, nil, "missing-required", false, nil},
		{"missingFind", `root = Col([Text(@Find([{a: 1}], "a"))])`, nil, "missing-required", false, nil},
		{"missingIndexOf", `root = Col([Text(@IndexOf([1]))])`, nil, "missing-required", false, nil},
		{"missingDefaultFallback", `root = Col([Text(@Default(1))])`, nil, "missing-required", false, nil},
		{"explicitNullAppend", `root = Col([Text(@Append([1], null))])`, nil, "", false, []any{1.0, nil}},
		{"explicitNullIncludes", `root = Col([Text(@Includes([1, null], null))])`, nil, "", false, true},
		{"explicitNullFind", `root = Col([Text(@Find([{id: 1, v: null}], "v", null).id)])`, nil, "", false, 1.0},
		{"explicitNullIndexOf", `root = Col([Text(@IndexOf([1, null], null))])`, nil, "", false, 1.0},
		{"explicitNullDefaultValue", `root = Col([Text(@Default(null, 42))])`, nil, "", false, 42.0},
		{"explicitNullDefaultFallback", `root = Col([Text(@Default(null, null))])`, nil, "", false, nil},
		{"dynamicNullAppend", "$x = null\nroot = Col([Text(@Append([1], $x))])", nil, "", false, []any{1.0, nil}},
		{"dynamicNullDefault", "$x = null\nroot = Col([Text(@Default($x, 7))])", nil, "", false, 7.0},
		{"dynamicNullBetween", "$min = null\nroot = Col([Text(@Count(@Between([{v: 3}, {v: 12}], \"v\", $min, 10)))])", nil, "", false, 1.0},
		{"unionIncludesStr", `root = Col([Text(@Includes("hello", "ell"))])`, nil, "", false, true},
		{"unionSliceArray", `root = Col([Text(@Slice([1, 2, 3], 1, 3))])`, nil, "", false, []any{2.0, 3.0}},
		{"unionSliceStr", `root = Col([Text(@Slice("hello", 1, 4))])`, nil, "", false, "ell"},
		{"unionPadNum", `root = Col([Text(@Pad(7, 3))])`, nil, "", false, "007"},
		{"unionFormatDateNum", `root = Col([Text(@FormatDate(1791504000000, "iso"))])`, nil, "", false, "2026-10-09"},
		{"unionIncludesBad", `root = Col([Text(@Includes(123, "a"))])`, nil, "type-mismatch", false, nil},
		{"unionSliceBad", `root = Col([Text(@Slice(true, 0))])`, nil, "type-mismatch", false, nil},
		{"unionPadBad", `root = Col([Text(@Pad(true, 4))])`, nil, "type-mismatch", false, nil},
		{"unionFormatDateBad", `root = Col([Text(@FormatDate(true))])`, nil, "type-mismatch", false, nil},
		{"unionDaysBetweenBad", `root = Col([Text(@DaysBetween(true, "2026-01-01"))])`, nil, "type-mismatch", false, nil},
		{"unionFormatDateDynamicBad", `root = Col([Text(@FormatDate($d))])`, map[string]any{"$d": true}, "", true, nil},
		{"unionFormatDateEmptyState", "$d = null\nroot = Col([Text(@FormatDate($d))])", nil, "", false, nil},
		{"nestedDefaultParseErr", `root = Col([Text(@Default(@Format("bad"), "ok"))])`, nil, "type-mismatch", true, nil},
		{"nestedDefaultMissingErr", `root = Col([Text(@Default(@Append([1]), "ok"))])`, nil, "missing-required", true, nil},
		{"nestedDefaultUnionErr", `root = Col([Text(@Default(@Slice(123, 0), []))])`, nil, "type-mismatch", true, nil},
		{"nestedDefaultRuntimeErr", `root = Col([Text(@Default(@Format($x), "ok"))])`, map[string]any{"$x": "bad"}, "", true, nil},
		{"nestedDefaultThrowErr", `root = Col([Text(@Default(@Payment(100, 5, 0), 0))])`, nil, "", true, nil},
		{"nestedAppendErr", `root = Col([Text(@Append([1], @Format("bad")))])`, nil, "type-mismatch", true, nil},
		{"nestedSumErr", `root = Col([Text(@Sum([1, @Format("bad")]))])`, nil, "type-mismatch", true, nil},
		{"nestedBetweenErr", `root = Col([Text(@Between([{v: 1}], "v", @Format("bad"), 10))])`, nil, "type-mismatch", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			val, parseErrs, runErrs := evalGenUIText(t, tc.source, tc.state)
			if tc.parseCode != "" {
				if !containsCode(parseErrs, tc.parseCode) {
					t.Fatalf("expected parse %s, got %+v", tc.parseCode, parseErrs)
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

	const sentinel = "PRIVATE_VALUE_998877"
	_, parseErrs, runErrs := evalGenUIText(t, `root = Col([Text(@Format(1, $k))])`, map[string]any{"$k": sentinel})
	for _, e := range append(parseErrs, runErrs...) {
		if strings.Contains(e.Message, sentinel) {
			t.Fatalf("leaked user data: %q", e.Message)
		}
	}
}
