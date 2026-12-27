package openuilang

import (
	"strings"
	"testing"
)

func TestLintStateDeclarationsValidLiterals(t *testing.T) {
	input := strings.Join([]string{
		"// leading comment",
		"root = Col([summary, btn, inp])",
		"$count = 0",
		"$negZero = -0",
		"$signed = -42",
		"$spacedSigned = - 3.14",
		"$sci = -2.5e-3",
		"$text = \"hello \\\"world\\\" // not comment # not comment\"",
		"$single = 'it\\'s ok'",
		"$multiStr = \"line1\n$fake = $count + 1\nline3\"",
		"$yes = true",
		"$no = false",
		"$empty = null",
		"$emptyList = []",
		"$emptyObj = {}",
		"$nested = {",
		"  // inner comment",
		"  title: \"Plan\", # trailing comment",
		"  \"k-v\": [1, -2, - 3.5, true, false, null, [\"a\"],],",
		"  0: \"zero\",",
		"  -1: {deep: [true, {ok: \"yes\"}]},",
		"}",
		"derived = $count + 1",
		"rows = @Each([1, 2], \"x\", {v: x * $signed})",
		"summary = Text(\"$notState = $count + 1\")",
		"btn = Button(\"Inc\", @Set($count, $count + 1))",
		"inp = Input($text = $value)",
	}, "\n")

	if issues := LintStateDeclarations(input); len(issues) != 0 {
		t.Fatalf("expected no lint issues for valid literal defaults, got: %+v", issues)
	}
}

func TestLintStateDeclarationsInvalidCases(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantID   string
		wantPath string
		wantHint string
	}{
		{
			name:     "state reference",
			input:    "$a = 1\n$b = $a",
			wantID:   "$b",
			wantHint: "b = ...",
		},
		{
			name:     "identifier reference",
			input:    "$b = rows",
			wantID:   "$b",
			wantHint: "b = ...",
		},
		{
			name:     "builtin call",
			input:    "$total = @Sum(rows.cost)",
			wantID:   "$total",
			wantHint: "@Sum",
		},
		{
			name:     "catalog function call",
			input:    "$label = @Format($a, \"currency\")",
			wantID:   "$label",
			wantHint: "@Format",
		},
		{
			name:     "bare function ref",
			input:    "$fn = @Sum",
			wantID:   "$fn",
			wantHint: "@Sum",
		},
		{
			name:     "component call",
			input:    "$el = Text(\"hi\")",
			wantID:   "$el",
			wantHint: "Text(...)",
		},
		{
			name:     "reserved query call",
			input:    "$q = Query(\"fetch\")",
			wantID:   "$q",
			wantHint: "Query(...)",
		},
		{
			name:     "reserved mutation call",
			input:    "$m = Mutation(\"save\")",
			wantID:   "$m",
			wantHint: "Mutation(...)",
		},
		{
			name:     "binary expression",
			input:    "$total = $price * $qty",
			wantID:   "$total",
			wantHint: "binary expression",
		},
		{
			name:     "binary on literals",
			input:    "$sum = 1 + 2",
			wantID:   "$sum",
			wantHint: "binary expression",
		},
		{
			name:     "string concat",
			input:    "$greeting = \"hi \" + \"there\"",
			wantID:   "$greeting",
			wantHint: "binary expression",
		},
		{
			name:     "boolean logical op",
			input:    "$both = true && false",
			wantID:   "$both",
			wantHint: "binary expression",
		},
		{
			name:     "signed number then binary",
			input:    "$calc = - 1 + 2",
			wantID:   "$calc",
			wantHint: "binary expression",
		},
		{
			name:     "unary not",
			input:    "$inv = !true",
			wantID:   "$inv",
			wantHint: "unary expression",
		},
		{
			name:     "unary minus state ref",
			input:    "$neg = -$a",
			wantID:   "$neg",
			wantHint: "unary expression",
		},
		{
			name:     "double minus",
			input:    "$dbl = --5",
			wantID:   "$dbl",
			wantHint: "unary expression",
		},
		{
			name:     "spaced double minus",
			input:    "$dbl = - - 5",
			wantID:   "$dbl",
			wantHint: "unary expression",
		},
		{
			name:     "negated parens",
			input:    "$neg = -(5)",
			wantID:   "$neg",
			wantHint: "unary expression",
		},
		{
			name:     "unary plus unsupported",
			input:    "$pos = +5",
			wantID:   "$pos",
			wantHint: "\"+\"",
		},
		{
			name:     "parenthesized literal",
			input:    "$grp = (5)",
			wantID:   "$grp",
			wantHint: "parenthesized",
		},
		{
			name:     "ternary on literal",
			input:    "$pick = true ? 1 : 2",
			wantID:   "$pick",
			wantHint: "ternary",
		},
		{
			name:     "multiline ternary",
			input:    "$pick = $flag\n  ? \"yes\"\n  : \"no\"",
			wantID:   "$pick",
			wantHint: "ternary",
		},
		{
			name:     "member access on literal",
			input:    "$len = \"abc\".length",
			wantID:   "$len",
			wantHint: ".length",
		},
		{
			name:     "index on literal",
			input:    "$first = [1, 2][0]",
			wantID:   "$first",
			wantHint: "index",
		},
		{
			name:     "inline assignment",
			input:    "$a = $b = 1",
			wantID:   "$a",
			wantHint: "assignment",
		},
		{
			name:     "positive infinity overflow",
			input:    "$big = 1e400",
			wantID:   "$big",
			wantHint: "non-finite",
		},
		{
			name:     "negative infinity overflow",
			input:    "$big = -1e400",
			wantID:   "$big",
			wantHint: "non-finite",
		},
		{
			name:     "spaced negative infinity overflow",
			input:    "$big = - 1e400",
			wantID:   "$big",
			wantHint: "non-finite",
		},
		{
			name:     "malformed exponent nan",
			input:    "$bad = 1e",
			wantID:   "$bad",
			wantHint: "non-finite",
		},
		{
			name:     "Infinity identifier",
			input:    "$inf = Infinity",
			wantID:   "$inf",
			wantHint: "Infinity",
		},
		{
			name:     "NaN identifier",
			input:    "$nan = NaN",
			wantID:   "$nan",
			wantHint: "NaN",
		},
		{
			name:     "nested object path",
			input:    "$cfg = {\n  items: [\n    {ok: true, val: $a + 1}\n  ]\n}",
			wantID:   "$cfg",
			wantPath: "/items/0/val",
			wantHint: "/items/0/val",
		},
		{
			name:     "nested array call",
			input:    "$arr = [1, [2, @Sum(xs)]]",
			wantID:   "$arr",
			wantPath: "/1/1",
			wantHint: "/1/1",
		},
		{
			name:     "nested object binary on literals",
			input:    "$obj = {a: 1 + 2}",
			wantID:   "$obj",
			wantPath: "/a",
			wantHint: "binary expression",
		},
		{
			name:     "nested array binary on literals",
			input:    "$arr = [1 + 2]",
			wantID:   "$arr",
			wantPath: "/0",
			wantHint: "binary expression",
		},
		{
			name:     "unclosed array",
			input:    "$arr = [1, 2",
			wantID:   "$arr",
			wantHint: "unclosed",
		},
		{
			name:     "unclosed object",
			input:    "$obj = {a: 1",
			wantID:   "$obj",
			wantHint: "unclosed",
		},
		{
			name:     "unterminated double string",
			input:    "$s = \"hello",
			wantID:   "$s",
			wantHint: "unterminated",
		},
		{
			name:     "unterminated escaped double string",
			input:    "$s = \"hello\\\"",
			wantID:   "$s",
			wantHint: "unterminated",
		},
		{
			name:     "unterminated single string",
			input:    "$s = 'hello",
			wantID:   "$s",
			wantHint: "unterminated",
		},
		{
			name:     "missing colon in object",
			input:    "$obj = {a}",
			wantID:   "$obj",
			wantPath: "/a",
			wantHint: `":"`,
		},
		{
			name:     "missing value in object",
			input:    "$obj = {a: }",
			wantID:   "$obj",
			wantPath: "/a",
			wantHint: "missing",
		},
		{
			name:     "missing comma in list",
			input:    "$arr = [1 2]",
			wantID:   "$arr",
			wantPath: "/0",
			wantHint: "expected",
		},
		{
			name:     "empty slot in list",
			input:    "$arr = [1, , 2]",
			wantID:   "$arr",
			wantPath: "/1",
			wantHint: "empty list element",
		},
		{
			name:     "trailing tokens",
			input:    "$n = 1 2",
			wantID:   "$n",
			wantHint: "trailing",
		},
		{
			name:     "hex trailing ident",
			input:    "$n = 0x10",
			wantID:   "$n",
			wantHint: "trailing",
		},
		{
			name:     "empty rhs",
			input:    "$n =",
			wantID:   "$n",
			wantHint: "missing",
		},
		{
			name:     "empty rhs with comment",
			input:    "$n = // nothing here",
			wantID:   "$n",
			wantHint: "missing",
		},
		{
			name:     "multiline call",
			input:    "$rows = @Each(\n  items,\n  \"x\",\n  {v: x.v}\n)",
			wantID:   "$rows",
			wantHint: "@Each",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			issues := LintStateDeclarations(tc.input)
			if len(issues) != 1 {
				t.Fatalf("expected 1 issue for %q, got %d: %+v", tc.input, len(issues), issues)
			}
			got := issues[0]
			if got.StatementID != tc.wantID {
				t.Fatalf("StatementID = %q, want %q (msg: %s)", got.StatementID, tc.wantID, got.Message)
			}
			if got.Path != tc.wantPath {
				t.Fatalf("Path = %q, want %q (msg: %s)", got.Path, tc.wantPath, got.Message)
			}
			if !strings.Contains(got.Message, tc.wantHint) {
				t.Fatalf("Message %q does not contain %q", got.Message, tc.wantHint)
			}
			if !strings.Contains(got.Message, "literal") || !strings.Contains(got.Message, "regular statement") {
				t.Fatalf("Message %q missing fix direction", got.Message)
			}
		})
	}
}

func TestLintStateDeclarationsOverridesAndBatches(t *testing.T) {
	t.Run("same batch valid override clears earlier invalid", func(t *testing.T) {
		issues := LintStateDeclarations("$x = $a + 1\n$x = 10")
		if len(issues) != 0 {
			t.Fatalf("expected valid override to pass, got %+v", issues)
		}
	})

	t.Run("same batch invalid override fails", func(t *testing.T) {
		issues := LintStateDeclarations("$x = 10\n$x = $a + 1")
		if len(issues) != 1 || issues[0].StatementID != "$x" {
			t.Fatalf("expected invalid override to fail, got %+v", issues)
		}
	})

	t.Run("later batch overrides invalid with literal", func(t *testing.T) {
		issues := LintStateDeclarationsBatches([]string{
			"root = Col([Text($x)])\n$x = $a + 1",
			"$x = 5",
		})
		if len(issues) != 0 {
			t.Fatalf("expected later batch override to pass, got %+v", issues)
		}
	})

	t.Run("later batch deletes invalid with null", func(t *testing.T) {
		issues := LintStateDeclarationsBatches([]string{
			"root = Col([Text($x)])\n$x = $a + 1",
			"$x = null",
		})
		if len(issues) != 0 {
			t.Fatalf("expected deletion by null to pass, got %+v", issues)
		}
	})

	t.Run("later batch invalid plus not treated as null deletion", func(t *testing.T) {
		batches := []string{
			"root = Col([Text($x)])\n$x = 5",
			"$x = +5",
		}
		issues := LintStateDeclarationsBatches(batches)
		if len(issues) != 1 || issues[0].StatementID != "$x" {
			t.Fatalf("expected +5 in later batch to fail, got %+v", issues)
		}
		overlaid := Overlay(batches[0], batches[1])
		if !strings.Contains(overlaid, "$x = +5") {
			t.Fatalf("expected Overlay to keep $x = +5 instead of deleting it, got %q", overlaid)
		}
	})

	t.Run("later batch unrelated does not hide earlier batch invalid", func(t *testing.T) {
		issues := LintStateDeclarationsBatches([]string{
			"root = Col([card])\n$x = $a + 1\ncard = Text($x)",
			"card = Text(\"updated\")",
		})
		if len(issues) != 1 || issues[0].StatementID != "$x" {
			t.Fatalf("expected untouched earlier invalid to remain effective, got %+v", issues)
		}
	})

	t.Run("delete then redeclare invalid", func(t *testing.T) {
		issues := LintStateDeclarationsBatches([]string{
			"$x = $a + 1",
			"$x = null",
			"$x = @Sum([1, 2])",
		})
		if len(issues) != 1 || issues[0].StatementID != "$x" {
			t.Fatalf("expected redeclared invalid to fail, got %+v", issues)
		}
	})
}

func TestLegacyRuntimeAndStreamingPreserved(t *testing.T) {
	spec := []byte(`{
		"root": "Col",
		"schema": {
			"$defs": {
				"Col": {"type": "object", "properties": {"children": {"type": "array"}}, "required": ["children"]},
				"Text": {"type": "object", "properties": {"content": {"type": "string"}}, "required": ["content"]}
			}
		}
	}`)
	lib, err := LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}

	program := lib.Parse("root = Col([Text($b)])\n$a = 2\n$b = $a + 3")
	if len(program.Errors) != 0 {
		t.Fatalf("expected legacy Parse to keep zero errors, got %+v", program.Errors)
	}
	sess := NewSession()
	sess.Load(program)
	if v, ok := sess.Get("$b"); !ok || v != float64(5) {
		t.Fatalf("expected legacy stateDefault $b=5, got %v (ok=%v)", v, ok)
	}
	sess.Set("$b", float64(9))
	if v, ok := sess.Get("$b"); !ok || v != float64(9) {
		t.Fatalf("expected Session.Set to update $b=9, got %v", v)
	}

	stream := lib.NewStream()
	p1 := stream.Push("root = Col([Text(\"hi\")])\n$list = [1, 2")
	if !p1.Incomplete {
		t.Fatalf("expected incomplete streaming program")
	}
	if len(p1.Errors) != 0 {
		t.Fatalf("expected no lint errors during incomplete streaming preview, got %+v", p1.Errors)
	}
	p2 := stream.Push(", 3]\n")
	if p2.Incomplete || len(p2.Errors) != 0 {
		t.Fatalf("expected clean completed stream, incomplete=%v errors=%+v", p2.Incomplete, p2.Errors)
	}
}
