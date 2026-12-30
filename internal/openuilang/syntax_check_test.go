package openuilang

import (
	"reflect"
	"strings"
	"testing"
)

func hasIssueKind(issues []SyntaxIssue, kind SyntaxIssueKind) bool {
	for _, iss := range issues {
		if iss.Kind == kind {
			return true
		}
	}
	return false
}

func TestCheckSyntaxCatchesBrokenPrograms(t *testing.T) {
	t.Run("eol_unclosed_paren_swallows_next_statement", func(t *testing.T) {
		src := "header = Row([Title(\"Hi\"), Badge(\"New\")\npage = Box([header])\nroot = Col([page])"
		issues := CheckSyntax(src)
		if !hasIssueKind(issues, SyntaxUnclosedDelimiter) {
			t.Fatalf("expected SyntaxUnclosedDelimiter, got %+v", issues)
		}
		if !hasIssueKind(issues, SyntaxSwallowedStatement) {
			t.Fatalf("expected SyntaxSwallowedStatement, got %+v", issues)
		}
		foundSwallowed := false
		for _, iss := range issues {
			if iss.Kind == SyntaxSwallowedStatement {
				foundSwallowed = true
				if iss.StatementID != "page" || iss.Line != 2 || iss.Column != 1 || iss.Opener != "([" {
					t.Fatalf("unexpected swallowed issue details: %+v", iss)
				}
			}
		}
		if !foundSwallowed {
			t.Fatalf("missing SyntaxSwallowedStatement")
		}
	})

	t.Run("midline_unclosed_set_swallows_downstream_statement", func(t *testing.T) {
		src := "$x = 0\nbtn = Button(\"Go\", @Set($x, 1)\npage = Box([btn])\nroot = Col([page])"
		issues := CheckSyntax(src)
		if !hasIssueKind(issues, SyntaxUnclosedDelimiter) || !hasIssueKind(issues, SyntaxSwallowedStatement) {
			t.Fatalf("expected unclosed-delimiter and swallowed-statement, got %+v", issues)
		}
		foundUnclosed := false
		for _, iss := range issues {
			if iss.Kind == SyntaxUnclosedDelimiter {
				foundUnclosed = true
				if iss.StatementID != "btn" || iss.Line != 2 || iss.Opener != "(" {
					t.Fatalf("unexpected unclosed issue: %+v", iss)
				}
			}
		}
		if !foundUnclosed {
			t.Fatalf("missing unclosed issue")
		}
	})

	t.Run("eof_unclosed_delimiter_and_unclosed_string", func(t *testing.T) {
		issues := CheckSyntax(`root = Col([Text("hello`)
		if !hasIssueKind(issues, SyntaxUnclosedString) {
			t.Fatalf("expected SyntaxUnclosedString, got %+v", issues)
		}
		if !hasIssueKind(issues, SyntaxUnclosedDelimiter) {
			t.Fatalf("expected SyntaxUnclosedDelimiter, got %+v", issues)
		}
	})

	t.Run("mismatched_closing_delimiters_and_excess_colon", func(t *testing.T) {
		cases := []string{
			`root = Card([Text("hi"))`,
			`root = Text("hi")]`,
			`root = {a: 1}}`,
			`root = Text("hi"):`,
			`root = Card([Text("hi"):])`,
		}
		for _, src := range cases {
			issues := CheckSyntax(src)
			if !hasIssueKind(issues, SyntaxMismatchedDelimiter) {
				t.Errorf("%q: expected SyntaxMismatchedDelimiter, got %+v", src, issues)
			}
		}
	})

	t.Run("lowercase_custom_function_call", func(t *testing.T) {
		src := `items = [{name: "Ada"}]
root = Col(@Each(items, "p", portrait(p)))`
		issues := CheckSyntax(src)
		if !hasIssueKind(issues, SyntaxLowercaseCall) {
			t.Fatalf("expected SyntaxLowercaseCall, got %+v", issues)
		}
		for _, iss := range issues {
			if iss.Kind == SyntaxLowercaseCall {
				if iss.Token != "portrait" || iss.StatementID != "root" || iss.Line != 2 {
					t.Fatalf("unexpected lowercase call issue: %+v", iss)
				}
				if !strings.Contains(iss.Message, "does not support custom functions") {
					t.Fatalf("unexpected lowercase call message: %q", iss.Message)
				}
			}
		}
	})

	t.Run("missing_comma_and_unconsumed_trailing_token", func(t *testing.T) {
		missComma := CheckSyntax(`root = Col([Text("a") Text("b")])`)
		if !hasIssueKind(missComma, SyntaxMissingComma) {
			t.Fatalf("expected SyntaxMissingComma, got %+v", missComma)
		}
		missObjComma := CheckSyntax(`data = {a: 1 b: 2}`)
		if !hasIssueKind(missObjComma, SyntaxMissingComma) {
			t.Fatalf("expected SyntaxMissingComma in object, got %+v", missObjComma)
		}
		trailing := CheckSyntax(`root = Text("a") Text("b")`)
		if !hasIssueKind(trailing, SyntaxUnexpectedToken) {
			t.Fatalf("expected SyntaxUnexpectedToken for trailing token, got %+v", trailing)
		}
	})

	t.Run("program_syntax_issues_method", func(t *testing.T) {
		lib := loadNamedArgsTestLibrary(t, true)
		prog := lib.Parse("a = Box([Text(\"hi\")\nroot = Col([a])")
		issues := prog.SyntaxIssues()
		if !hasIssueKind(issues, SyntaxSwallowedStatement) {
			t.Fatalf("Program.SyntaxIssues() expected SyntaxSwallowedStatement, got %+v", issues)
		}
	})

	t.Run("unindented_state_decl_after_abrupt_unclosed_call_still_swallowed", func(t *testing.T) {
		cases := []string{
			"a = Col([Text(\"x\")\n$b = 1",
			"a = Col([Text(\"x\")\n$b = 1\nroot = Col([a, Text($b)])",
		}
		for _, src := range cases {
			issues := CheckSyntax(src)
			if !hasIssueKind(issues, SyntaxUnclosedDelimiter) {
				t.Errorf("%q: expected SyntaxUnclosedDelimiter, got %+v", src, issues)
			}
			foundSwallowed := false
			for _, iss := range issues {
				if iss.Kind == SyntaxSwallowedStatement && iss.StatementID == "$b" {
					foundSwallowed = true
				}
			}
			if !foundSwallowed {
				t.Errorf("%q: expected SyntaxSwallowedStatement for $b, got %+v", src, issues)
			}
		}
	})

	t.Run("escaped_quote_on_same_line_still_flags_unclosed_string", func(t *testing.T) {
		issues := CheckSyntax("a = Text(\"hello\\\"")
		if !hasIssueKind(issues, SyntaxUnclosedString) {
			t.Fatalf("expected SyntaxUnclosedString, got %+v", issues)
		}
	})

	t.Run("string_tokens_do_not_leak_prose_into_syntax_errors", func(t *testing.T) {
		secret := "CONFIDENTIAL_DOCUMENT_PROSE_NEVER_LEAK_INTO_DIAGNOSTICS_987654321"
		cases := []string{
			`"` + secret + `"`,
			`root = Col([Text("ok") "` + secret + `"])`,
			`root = Text("ok") "` + secret + `"`,
		}
		for _, src := range cases {
			issues := CheckSyntax(src)
			if len(issues) == 0 {
				t.Fatalf("%q: expected syntax issue", src)
			}
			for _, iss := range issues {
				if strings.Contains(iss.Token, "CONFIDENTIAL") || strings.Contains(iss.Message, "CONFIDENTIAL") ||
					strings.Contains(iss.Token, "NEVER_LEAK") || strings.Contains(iss.Message, "NEVER_LEAK") {
					t.Fatalf("syntax issue leaked string literal prose: %+v", iss)
				}
			}
		}
	})
}

func TestCheckSyntaxValidProgramsHaveZeroIssues(t *testing.T) {
	validCases := []struct {
		name string
		src  string
	}{
		{
			name: "multiline_ternary",
			src: `$n = 2
label = $n > 1
  ? "many"
  : "few"
root = Col([Text(label)])`,
		},
		{
			name: "multiline_objects_and_arrays",
			src: `rows = [
  {
    id: "a1",
    name: "Alpha",
    active: true
  },
  {
    id: "b2",
    name: "Beta",
    active: false
  }
]
filtered = @Where(rows, "r", r.active)
root = Col(@Each(filtered, "r", Text(r.name)))`,
		},
		{
			name: "named_args_and_ternaries_in_calls",
			src: `$busy = false
$q = ""
$flag = true
flag = true
root = Col([
  Box([Text("hi")], direction: "row", gap: 3, wrap: true),
  Card([Text("body")], padding: 4),
  Button("Save", action: flag ? @Set($busy, true) : null, size: "sm", disabled: $busy),
  Input($q, placeholder: "Search...", rules: {required: true})
])`,
		},
		{
			name: "multiline_assign_binding_inside_call",
			src: `$email = ""
emailInput = Input(
  $email = @Trim($value),
  "Email"
)
root = Col([emailInput, Text($email)])`,
		},
		{
			name: "multiline_assign_binding_inside_array",
			src: `$v = ""
root = Col([Text($v)])
b = [
  $v = $value
]`,
		},
		{
			name: "multiline_unindented_assign_binding_inside_call",
			src: `$v = ""
root = Col([Input(
$v = @Trim($value),
label: "Name"
), Text($v)])`,
		},
		{
			name: "multiline_unindented_assign_binding_after_comma_before_closer",
			src: `$v = ""
root = Col([Input(
label: "Name",
$v = @Trim($value)
), Text($v)])`,
		},
		{
			name: "multiline_assign_binding_after_ternary_operator",
			src: `$v = ""
$ok = true
root = Col([Input(
$ok ?
$v = @Trim($value) :
$v = $value
), Text($v)])`,
		},
		{
			name: "backslash_before_newline_in_multiline_strings",
			src:  "a = Text(\"line1\\\n\")\nb = Text('line2\\\n')\nc = Text(\"line3\\\r\n\")\nd = Text(\"line4\\\\\n\")\nroot = Col([a, b, c, d])",
		},
		{
			name: "comments_and_multiline_string",
			src: `// top comment
# hash comment
v = Text("line one
// still inside string")
w = Text("portrait(notACall) // also inside string")
root = Col([v, w]) // trailing comment`,
		},
		{
			name: "trailing_commas_and_unary_minus",
			src: `nums = [1, 2, -3, [1 -2],]
obj = {a: 1, b: -2,}
root = Col([Text(@Count(nums) + obj.a)])`,
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			issues := CheckSyntax(tc.src)
			if len(issues) != 0 {
				t.Fatalf("expected 0 syntax issues for %s, got %+v", tc.name, issues)
			}
		})
	}
}

func TestSplitTopLevelLinesBoundaries(t *testing.T) {
	src := `// header comment
$tab = "overview"

panel = $tab == "overview"
  ? Card([Text("A")])
  : Card([Text("B")])

rows = [
  {id: 1},
  {id: 2}
]
root = Col([panel, Text(@Count(rows))])`

	stmts := SplitTopLevelLines(src)
	var ids []string
	var spans [][2]int
	for _, st := range stmts {
		ids = append(ids, st.ID)
		spans = append(spans, [2]int{st.StartLine, st.EndLine})
	}
	wantIDs := []string{"$tab", "panel", "rows", "root"}
	wantSpans := [][2]int{{2, 2}, {4, 6}, {8, 11}, {12, 12}}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("IDs = %v, want %v", ids, wantIDs)
	}
	if !reflect.DeepEqual(spans, wantSpans) {
		t.Fatalf("line spans = %v, want %v", spans, wantSpans)
	}
	if !stmts[0].IsState || stmts[1].IsState {
		t.Fatalf("unexpected IsState flags: %+v", stmts)
	}
	if stmts[0].Raw != `$tab = "overview"` {
		t.Fatalf("stmts[0].Raw = %q", stmts[0].Raw)
	}

	escStmts := SplitTopLevelLines("a = Text(\"line1\\\n\")\nroot = Col([a])")
	if len(escStmts) != 2 || escStmts[0].ID != "a" || escStmts[1].ID != "root" {
		t.Fatalf("SplitTopLevelLines backslash-newline unexpected: %+v", escStmts)
	}
}

func FuzzCheckSyntax(f *testing.F) {
	seeds := []string{
		"",
		"root = Col([Text(\"hi\")])",
		"a = Row([Title(\"x\")\nb = Box([a])",
		"a = Card([portrait(p), Text(\"a\") Text(\"b\")])",
		"a = Text(\"unclosed",
		"a = ((((((((((((((((((((((",
		"a = ]]]}}):::",
		"$x = 1\ny = $x ? 1 : 2",
		"a = {k: 1, k2: [1, 2]}",
		"```openui\nroot = Col([Text(\"ok\")])\n```",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		_ = CheckSyntax(input)
		_ = SplitTopLevelLines(input)
	})
}
