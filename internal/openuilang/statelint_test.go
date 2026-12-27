package openuilang

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLintStateDeclarationsValid(t *testing.T) {
	batch := []string{
		"// comment\nroot = Col([summary, btn, inp])",
		"$count = 0",
		"$signed = -42",
		"$spaced = - 3.14",
		"$negZero = -0",
		"$sci = -2.5e-3",
		"$text = \"quote \\\"ok\\\" // # not comment\"",
		"$single = 'it\\'s ok'",
		"$multi = \"line1\n$fake = $count + 1\nline3\"",
		"$flags = [true, false, null, [], {}]",
		"$nested = {\n  // inner\n  title: \"Plan\", # trailing\n  \"k-v\": [1, -2, - 3.5, {ok: true},],\n  0: \"zero\",\n  -1: null,\n}",
		"derived = $count + 1",
		"summary = Text(\"$notState = $count + 1\")",
		"btn = Button(\"Inc\", @Set($count, $count + 1))",
		"inp = Input($text = $value)",
	}
	if issues := LintStateDeclarations(batch); len(issues) != 0 {
		t.Fatalf("expected valid literals to pass, got %+v", issues)
	}
}

func TestLintStateDeclarationsInvalidAndBounds(t *testing.T) {
	cases := []struct {
		name     string
		stmt     string
		wantID   string
		wantHint string
		forbid   string
	}{
		{"state ref", "$b = $a", "$b", "state reference", "$a"},
		{"ident ref", "$b = secretIdent", "$b", "reference", "secretIdent"},
		{"builtin call", "$t = @Sum(rows.cost)", "$t", "function call", "Sum"},
		{"component call", "$c = Text(\"secretVal\")", "$c", "component call", "secretVal"},
		{"reserved call", "$q = Query(\"fetch\")", "$q", "component call", "fetch"},
		{"binary", "$s = 1 + 2", "$s", "binary expression", ""},
		{"signed binary", "$s = - 1 + 2", "$s", "binary expression", ""},
		{"unary not", "$u = !true", "$u", "unary expression", ""},
		{"double minus", "$u = --5", "$u", "unary expression", ""},
		{"unary plus", "$p = +5", "$p", `"+"`, ""},
		{"parens", "$g = (5)", "$g", "parenthesized", ""},
		{"multiline ternary", "$m = $flag\n  ? 1\n  : 2", "$m", "ternary", ""},
		{"member", "$l = rows.secretField", "$l", "member access", "secretField"},
		{"index", "$i = [1, 2][0]", "$i", "index expression", ""},
		{"assign", "$a = $b = 1", "$a", "assignment", ""},
		{"overflow inf", "$n = 1e400", "$n", "non-finite", ""},
		{"neg overflow", "$n = - 1e400", "$n", "non-finite", ""},
		{"malformed nan", "$n = 1e", "$n", "non-finite", ""},
		{"nested no key echo", "$cfg = {secretKey: [{innerKey: $a + 1}]}", "$cfg", "object[0]/list[0]/object[0]", "secretKey"},
		{"unclosed array", "$a = [1, 2", "$a", "unclosed", ""},
		{"unclosed object", "$o = {a: 1", "$o", "unclosed", ""},
		{"unterminated str", "$s = \"secret\\\"", "$s", "unterminated", "secret"},
		{"missing colon", "$o = {secretKey}", "$o", `":"`, "secretKey"},
		{"empty slot", "$a = [1, , 2]", "$a", "empty list element", ""},
		{"trailing token", "$n = 0x10", "$n", "trailing", ""},
		{"empty rhs", "$n = // comment", "$n", "missing", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			issues := LintStateDeclarations([]string{tc.stmt})
			if len(issues) != 1 {
				t.Fatalf("got %d issues (%+v), want 1", len(issues), issues)
			}
			got := issues[0]
			if got.StatementID != tc.wantID || !strings.Contains(got.Message, tc.wantHint) || !strings.Contains(got.Message, "regular statement") {
				t.Fatalf("unexpected issue: %+v", got)
			}
			if tc.forbid != "" && strings.Contains(got.Message, tc.forbid) {
				t.Fatalf("message leaked %q: %s", tc.forbid, got.Message)
			}
			if !utf8.ValidString(got.Message) {
				t.Fatalf("invalid UTF-8 in message: %q", got.Message)
			}
		})
	}

	longID := "$" + strings.Repeat("a", 120)
	deep := longID + " = {k0: [{k1: [{k2: [{k3: $x + 1}]}]}]}"
	issues := LintStateDeclarations([]string{deep})
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(issues))
	}
	msg := issues[0].Message
	if !utf8.ValidString(msg) || len([]rune(msg)) > maxStateMessageRunes {
		t.Fatalf("message unbounded or invalid UTF-8 (runes=%d): %q", len([]rune(msg)), msg)
	}
	if !strings.Contains(msg, "depth ") || !strings.Contains(msg, "regular statement") || strings.Contains(msg, "k0") {
		t.Fatalf("unexpected bounded message: %q", msg)
	}
}

func TestLintStateDeclarationsOverridesAndLegacyPreserved(t *testing.T) {
	if issues := LintStateDeclarations([]string{"$x = $a + 1", "$x = 10"}); len(issues) != 0 {
		t.Fatalf("same-batch override failed: %+v", issues)
	}
	if issues := LintStateDeclarations([]string{"$x = $a + 1"}, []string{"$x = 5"}); len(issues) != 0 {
		t.Fatalf("cross-batch literal override failed: %+v", issues)
	}
	if issues := LintStateDeclarations([]string{"$x = $a + 1"}, []string{"$x = null"}); len(issues) != 0 {
		t.Fatalf("cross-batch null deletion failed: %+v", issues)
	}
	issues := LintStateDeclarations([]string{"root = Col([Text($x)])", "$x = 5"}, []string{"$x = +5"})
	if len(issues) != 1 || issues[0].Batch != 1 || issues[0].Component != 0 {
		t.Fatalf("expected batch 1 comp 0 failure for +5, got %+v", issues)
	}
	if issues := LintStateDeclarations([]string{"$x = $a + 1"}, []string{"card = Text(\"ok\")"}); len(issues) != 1 || issues[0].Batch != 0 {
		t.Fatalf("expected batch 0 failure to remain effective, got %+v", issues)
	}
	cursorIssues := LintStateDeclarations([]string{"", "root = Col([])", "$a = $x + 1\n$b = $y + 1", "", "$c = $z + 1"})
	if len(cursorIssues) != 3 || cursorIssues[0].Component != 2 || cursorIssues[1].Component != 2 || cursorIssues[2].Component != 4 {
		t.Fatalf("unexpected monotonic cursor components: %+v", cursorIssues)
	}

	spec := []byte(`{"root":"Col","schema":{"$defs":{"Col":{"type":"object","properties":{"children":{"type":"array"}},"required":["children"]},"Text":{"type":"object","properties":{"content":{"type":"string"}},"required":["content"]}}}}`)
	lib, err := LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	p := lib.Parse("root = Col([Text($b)])\n$a = 2\n$b = $a + 3")
	if len(p.Errors) != 0 {
		t.Fatalf("legacy Parse errors: %+v", p.Errors)
	}
	s := NewSession()
	s.Load(p)
	if v, _ := s.Get("$b"); v != float64(5) {
		t.Fatalf("legacy stateDefault $b = %v, want 5", v)
	}
	s.Set("$b", float64(9))
	if v, _ := s.Get("$b"); v != float64(9) {
		t.Fatalf("Session.Set $b = %v, want 9", v)
	}
	st := lib.NewStream()
	p1 := st.Push("root = Col([Text(\"hi\")])\n$list = [1, 2")
	if !p1.Incomplete || len(p1.Errors) != 0 {
		t.Fatalf("incomplete stream preview failed: incomplete=%v errors=%+v", p1.Incomplete, p1.Errors)
	}
	if p2 := st.Push(", 3]\n"); p2.Incomplete || len(p2.Errors) != 0 {
		t.Fatalf("completed stream failed: incomplete=%v errors=%+v", p2.Incomplete, p2.Errors)
	}
}
