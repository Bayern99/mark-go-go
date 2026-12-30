package genui

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestCanonicalizeStatementProgramZeroTouchOnValidPrograms(t *testing.T) {
	validPrograms := []string{
		"$count = 0\nroot = Col([Title(\"Counter\", \"lg\"), Button(\"Inc\", @Set($count, $count + 1)), Text($count)])",
		"$tab = \"a\"\nrows = [{name: \"Alpha\", v: 1}, {name: \"Beta\", v: 2}]\nshown = @Where(rows, \"r\", r.v > 0)\nroot = Col([SegmentedControl($tab, [\"a\", \"b\"]), $tab == \"a\" ? Table([\"Name\"], @Each(shown, \"r\", [r.name])) : Text(\"B\")])",
		"$name = \"x\"\nobj = {name: \"literal\"}\nroot = Col([Text(obj.name), Title(text: $name, size: \"md\")])",
		"root = Col([\n  Card([\n    Text(\"Line 1\"),\n    Text(\"Line 2\")\n  ])\n])",
		"root = Col([Text(\"valid\", \"xl\")])",
		"$v = 1\nb = [\n  $v = $value\n]\nroot = Col([Text(\"ok\")])",
		"$v = 1\nb = [\n$v = $value\n]\nroot = Col([Text(\"ok\")])",
		"a = Text(\"hello\\\n\")\nroot = Col([a])",
	}

	for i, src := range validPrograms {
		got, changes := CanonicalizeStatementProgram(src)
		if got != src {
			t.Fatalf("case %d mutated valid program:\ngot:  %q\nwant: %q", i, got, src)
		}
		if len(changes) != 0 {
			t.Fatalf("case %d returned unexpected changes: %+v", i, changes)
		}
	}
}

func TestCanonicalizeStatementProgramEOLCloseDelimiter(t *testing.T) {
	t.Run("missing_closing_paren_before_next_statement", func(t *testing.T) {
		raw := "a = Text(\"Hello\"\nb = Text(\"World\")\nroot = Col([a, b])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "a = Text(\"Hello\")\nb = Text(\"World\")\nroot = Col([a, b])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "eol-close-delimiter" || changes[0].StatementID != "a" || changes[0].Line != 1 {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
			t.Fatalf("canonicalized output still has syntax issues: %+v", issues)
		}
		got2, changes2 := CanonicalizeStatementProgram(got)
		if got2 != got || len(changes2) != 0 {
			t.Fatalf("not idempotent: got2=%q changes2=%+v", got2, changes2)
		}
	})

	t.Run("missing_nested_delimiters_depth_3_at_eof", func(t *testing.T) {
		raw := "$n = 1\nroot = Col([Card([Text(\"Val: \" + $n)"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$n = 1\nroot = Col([Card([Text(\"Val: \" + $n)])])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "eol-close-delimiter" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
			t.Fatalf("syntax issues remain: %+v", issues)
		}
	})

	t.Run("missing_delimiters_on_multiline_statement_preserves_blank_lines", func(t *testing.T) {
		raw := "card = Card([\n  Text(\"A\"),\n  Text(\"B\"\n\nroot = Col([card])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "card = Card([\n  Text(\"A\"),\n  Text(\"B\")])\n\nroot = Col([card])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "eol-close-delimiter" || changes[0].Line != 3 {
			t.Fatalf("unexpected changes: %+v", changes)
		}
	})

	t.Run("depth_above_4_refuses_to_guess", func(t *testing.T) {
		raw := "root = Col([Card([Row([Box([Text(\"deep\""
		got, changes := CanonicalizeStatementProgram(raw)
		if got != raw || len(changes) != 0 {
			t.Fatalf("depth > 4 must remain untouched, got %q changes %+v", got, changes)
		}
	})

	t.Run("backslash_before_newline_in_string_matches_lexer", func(t *testing.T) {
		closedSrc := "a = Text(\"hello\\\n\")\nroot = Col([a])"
		spansClosed, anyUnclosed, anyMismatch, anyInStr := isolateCanonicalStatementsWithFlags(closedSrc)
		if anyUnclosed || anyMismatch || anyInStr || len(spansClosed) != 2 {
			t.Fatalf("closed string with backslash before newline misparsed: spans=%+v unclosed=%v mismatch=%v inStr=%v", spansClosed, anyUnclosed, anyMismatch, anyInStr)
		}
		got, changes := CanonicalizeStatementProgram(closedSrc)
		if got != closedSrc || len(changes) != 0 {
			t.Fatalf("valid backslash-before-newline string must not be mutated: got=%q changes=%+v", got, changes)
		}

		unclosedCall := "a = Text(\"hello\\\n\"\nroot = Col([a])"
		spansOpen, _, _, openInStr := isolateCanonicalStatementsWithFlags(unclosedCall)
		if openInStr || len(spansOpen) != 2 || spansOpen[0].inStr || string(spansOpen[0].unclosed) != "(" {
			t.Fatalf("expected string closed and '(' unclosed on statement a, got spans=%+v inStr=%v", spansOpen, openInStr)
		}
	})
}

func TestCanonicalizeStatementProgramExactArityCallClose(t *testing.T) {
	t.Run("missing_set_close_inside_action_list", func(t *testing.T) {
		raw := "$a = 0\n$b = 0\nbtn = Button(\"Run\", Action([@Set($a, 1, @Set($b, 2)]))\nroot = Col([btn, Text($a), Text($b)])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$a = 0\n$b = 0\nbtn = Button(\"Run\", Action([@Set($a, 1), @Set($b, 2)]))\nroot = Col([btn, Text($a), Text($b)])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "exact-arity-call-close" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
			t.Fatalf("syntax issues remain: %+v", issues)
		}
	})

	t.Run("missing_two_set_closes_inside_action_list", func(t *testing.T) {
		raw := "$a = 0\n$b = 0\nbtn = Button(\"Run\", Action([@Set($a, 1, @Set($b, 2]))\nroot = Col([btn, Text($a), Text($b)])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$a = 0\n$b = 0\nbtn = Button(\"Run\", Action([@Set($a, 1), @Set($b, 2)]))\nroot = Col([btn, Text($a), Text($b)])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) == 0 || changes[0].Kind != "exact-arity-call-close" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
			t.Fatalf("syntax issues remain: %+v", issues)
		}
	})

	t.Run("missing_submit_close_inside_button_call", func(t *testing.T) {
		raw := "$name = \"\"\n$saved = false\nact = @Set($saved, true)\nform = Form([Input($name, \"Name\", null, null, {required: true}), Button(\"Save\", @Submit(act, \"solid\")])\nroot = Col([form, Text($saved)])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$name = \"\"\n$saved = false\nact = @Set($saved, true)\nform = Form([Input($name, \"Name\", null, null, {required: true}), Button(\"Save\", @Submit(act), \"solid\")])\nroot = Col([form, Text($saved)])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "exact-arity-call-close" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
			t.Fatalf("syntax issues remain: %+v", issues)
		}
	})

	t.Run("exact_arity_close_beats_eol_close_on_button_submit", func(t *testing.T) {
		raw := "$saved = false\nact = @Set($saved, true)\nbtn = Button(\"Save\", @Submit(act, \"solid\")\nroot = Col([Form([btn]), Text($saved)])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$saved = false\nact = @Set($saved, true)\nbtn = Button(\"Save\", @Submit(act), \"solid\")\nroot = Col([Form([btn]), Text($saved)])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "exact-arity-call-close" {
			t.Fatalf("expected exact-arity-call-close, got %+v", changes)
		}
	})

	t.Run("exact_arity_followed_by_eol_close_in_two_passes", func(t *testing.T) {
		raw := "$saved = false\nact = @Set($saved, true)\nroot = Col([Form([Button(\"Save\", @Submit(act, \"solid\")"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$saved = false\nact = @Set($saved, true)\nroot = Col([Form([Button(\"Save\", @Submit(act), \"solid\")])])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 2 || changes[0].Kind != "exact-arity-call-close" || changes[1].Kind != "eol-close-delimiter" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
	})
}

func TestCanonicalizeStatementProgramDeclaredStateDollarTypo(t *testing.T) {
	t.Run("replaces_bare_identifier_matching_declared_state", func(t *testing.T) {
		raw := "$count = 3\n$label = \"items\"\nroot = Col([Text(count + \" \" + label)])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$count = 3\n$label = \"items\"\nroot = Col([Text($count + \" \" + $label)])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 2 || changes[0].Kind != "declared-state-dollar-typo" || changes[1].Kind != "declared-state-dollar-typo" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
	})

	t.Run("handles_ternary_then_branch_without_confusing_for_key", func(t *testing.T) {
		raw := "$show = true\n$val = \"ok\"\nroot = Col([Text($show ? val : \"none\")])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$show = true\n$val = \"ok\"\nroot = Col([Text($show ? $val : \"none\")])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 1 || changes[0].Kind != "declared-state-dollar-typo" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
	})

	t.Run("preserves_loop_vars_member_access_keys_and_strings", func(t *testing.T) {
		raw := "$r = \"outer\"\n$name = \"top\"\nrows = [{name: \"Ada\", r: 1}]\nshown = @Where(rows, \"r\", r.r > 0)\nroot = Col([Text(r), Text(\"r name\"), Col(@Each(shown, \"r\", Text(r.name + \" \" + name)))])"
		got, changes := CanonicalizeStatementProgram(raw)
		want := "$r = \"outer\"\n$name = \"top\"\nrows = [{name: \"Ada\", r: 1}]\nshown = @Where(rows, \"r\", r.r > 0)\nroot = Col([Text($r), Text(\"r name\"), Col(@Each(shown, \"r\", Text(r.name + \" \" + $name)))])"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if len(changes) != 2 {
			t.Fatalf("expected 2 changes, got %+v", changes)
		}
	})

	t.Run("reordered_named_args_in_each_and_where_preserve_loop_var", func(t *testing.T) {
		rawClean := "$r = \"outer\"\nrows = [{name: \"Ada\", v: 1}]\nshown = @Where(predicate: r.v > 0, list: rows, varName: \"r\")\nroot = Col([Text($r), Col(@Each(array: shown, template: Text(r.name), varName: \"r\"))])"
		gotClean, changesClean := CanonicalizeStatementProgram(rawClean)
		if gotClean != rawClean || len(changesClean) != 0 {
			t.Fatalf("reordered named loop args must not mutate loop var: got=%q changes=%+v", gotClean, changesClean)
		}

		rawWithTypo := "$r = \"outer\"\n$tag = \"vip\"\nrows = [{name: \"Ada\", v: 1}]\nshown = @Where(predicate: r.v > 0 && tag != \"\", list: rows, varName: \"r\")\nroot = Col([Text($r), Col(@Each(array: shown, template: Text(r.name + \" \" + tag), varName: \"r\"))])"
		gotTypo, changesTypo := CanonicalizeStatementProgram(rawWithTypo)
		wantTypo := "$r = \"outer\"\n$tag = \"vip\"\nrows = [{name: \"Ada\", v: 1}]\nshown = @Where(predicate: r.v > 0 && $tag != \"\", list: rows, varName: \"r\")\nroot = Col([Text($r), Col(@Each(array: shown, template: Text(r.name + \" \" + $tag), varName: \"r\"))])"
		if gotTypo != wantTypo {
			t.Fatalf("got:\n%s\nwant:\n%s", gotTypo, wantTypo)
		}
		if len(changesTypo) != 2 {
			t.Fatalf("expected 2 changes for tag only, got %+v", changesTypo)
		}
	})

	t.Run("negative_cases_must_refuse_to_guess", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "undeclared_identifier",
				src:  "$other = 1\nroot = Col([Text(missing), Text($other)])",
			},
			{
				name: "defined_statement_id_not_state",
				src:  "$card = 1\ncard = Text(\"Real\")\nroot = Col([card, Text($card)])",
			},
			{
				name: "unclosed_string_literal",
				src:  "root = Col([Text(\"unterminated)])",
			},
			{
				name: "unknown_component_not_invented",
				src:  "root = Col([MagicWidget(\"x\")])",
			},
			{
				name: "lowercase_helper_call_not_rewritten",
				src:  "$helper = 1\nroot = Col([helper(\"x\"), Text($helper)])",
			},
			{
				name: "state_default_ref_not_rewritten",
				src:  "$a = 1\n$b = a\nroot = Col([Text($a), Text($b)])",
			},
			{
				name: "string_contents_never_mutated",
				src:  "$a = 1\nroot = Col([Text(\"Action([@Set($a, 1, @Set($b, 2)])\" + $a)])",
			},
			{
				name: "mismatched_brace_not_guessed",
				src:  "root = Col([Text(\"hi\"})]",
			},
			{
				name: "balanced_excess_args_on_set_untouched",
				src:  "$a = 0\nroot = Col([Button(\"Go\", @Set($a, 1, 2)), Text($a)])",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.src)
				if got != tc.src || len(changes) != 0 {
					t.Fatalf("canonicalizer must not mutate %s:\ngot:     %q\nchanges: %+v", tc.name, got, changes)
				}
			})
		}
	})
}

func TestCanonicalizeA2UICandidatePreservesEnvelopeFields(t *testing.T) {
	t.Run("createSurface_repaired_and_preserves_sources_and_meta", func(t *testing.T) {
		in := `{
			"version": 3,
			"language": "openui-lang/1.0",
			"sources": {"s1": {"heading": "Overview", "occurrence": 1}},
			"a2ui": [{
				"version": "1.0",
				"createSurface": {
					"surfaceId": "view",
					"catalogId": "markgogo.dev:genui/v3",
					"components": [
						"$n = 2",
						"lead = Source([\"s1\"], [Text(\"Count: \" + n)",
						"root = Col([lead])"
					]
				}
			}]
		}`
		out, changes, changed := CanonicalizeA2UICandidate([]byte(in))
		if !changed || len(changes) != 2 {
			t.Fatalf("expected 2 changes (eol + dollar typo), changed=%v changes=%+v", changed, changes)
		}
		var decoded map[string]any
		if err := json.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("canonicalized JSON invalid: %v", err)
		}
		if decoded["version"] != float64(3) || decoded["language"] != "openui-lang/1.0" {
			t.Fatalf("lost top-level fields: %+v", decoded)
		}
		sources, ok := decoded["sources"].(map[string]any)
		if !ok || sources["s1"] == nil {
			t.Fatalf("lost sources: %+v", decoded["sources"])
		}
		rep, err := CheckCandidate(context.Background(), out)
		if err != nil {
			t.Fatalf("canonicalized candidate failed CheckCandidate: %v", err)
		}
		if len(rep.Degraded) != 0 {
			t.Fatalf("expected 0 degraded diagnostics after canonicalization, got %+v", rep.Degraded)
		}
	})

	t.Run("updateComponents_repaired_preserving_surface_and_sources", func(t *testing.T) {
		in := `{"sources":{"s1":{"heading":"Intro","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["lead = Source([\"s1\"], [Text(\"Updated\")"]}}]}`
		out, changes, changed := CanonicalizeA2UICandidate([]byte(in))
		if !changed || len(changes) != 1 || changes[0].Kind != "eol-close-delimiter" {
			t.Fatalf("changed=%v changes=%+v", changed, changes)
		}
		if !strings.Contains(string(out), `"surfaceId":"view"`) || !strings.Contains(string(out), `"Intro"`) {
			t.Fatalf("lost updateComponents metadata: %s", out)
		}
	})

	t.Run("valid_candidate_returns_exact_input_bytes", func(t *testing.T) {
		in := []byte(`{"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":["root = Col([Text(\"ok\")])"]}}]}`)
		out, changes, changed := CanonicalizeA2UICandidate(in)
		if changed || len(changes) != 0 || string(out) != string(in) {
			t.Fatalf("valid A2UI candidate must be untouched: changed=%v changes=%+v", changed, changes)
		}
	})

	t.Run("v2_object_components_untouched", func(t *testing.T) {
		in := []byte(`{"version":2,"sources":{},"a2ui":[{"createSurface":{"surfaceId":"s","catalogId":"markgogo.dev:genui/v1","components":[{"id":"c","type":"Text"}]}}]}`)
		out, changes, changed := CanonicalizeA2UICandidate(in)
		if changed || len(changes) != 0 || string(out) != string(in) {
			t.Fatalf("v2 candidate must be untouched")
		}
	})

	t.Run("updateComponents_with_base_preserves_base_statement_ref_sharing_state_name", func(t *testing.T) {
		baseRaw := statementCandidate(t, oneSource, []string{
			`lead = Text("Original summary")`,
			`cost = Text("Old cost")`,
			`root = Col([lead, cost])`,
		})
		base, err := readStatementBase(string(baseRaw), []string{"cost"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		updateJSON := []byte(refineUpdateJSON(
			`$lead = "USD"`,
			`cost = Col([lead, Text($lead)])`,
		))
		out, changes, changed := CanonicalizeA2UICandidateWithBase(updateJSON, base)
		if changed || len(changes) != 0 || string(out) != string(updateJSON) {
			t.Fatalf("expected 0 changes preserving base ref lead, got changed=%v changes=%+v out=%s", changed, changes, out)
		}
		if !strings.Contains(string(out), `Col([lead, Text($lead)])`) {
			t.Fatalf("lead reference was corrupted: %s", out)
		}
	})

	t.Run("updateComponents_with_base_fixes_real_state_typo_while_keeping_base_ref", func(t *testing.T) {
		baseRaw := statementCandidate(t, oneSource, []string{
			`lead = Text("Original summary")`,
			`cost = Text("Old cost")`,
			`root = Col([lead, cost])`,
		})
		base, err := readStatementBase(string(baseRaw), []string{"cost"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		updateJSON := []byte(refineUpdateJSON(
			`$lead = "USD"`,
			`$currency = "EUR"`,
			`cost = Col([lead, Text(currency), Text($lead)])`,
		))
		out, changes, changed := CanonicalizeA2UICandidateWithBase(updateJSON, base)
		if !changed || len(changes) != 1 || changes[0].Kind != "declared-state-dollar-typo" {
			t.Fatalf("expected 1 dollar-typo fix for currency only, got changed=%v changes=%+v out=%s", changed, changes, out)
		}
		if !strings.Contains(string(out), `Col([lead, Text($currency), Text($lead)])`) {
			t.Fatalf("unexpected canonical update output: %s", out)
		}
	})

	t.Run("updateComponents_improvement_never_bypasses_hardErrorsByStmt_on_no_root", func(t *testing.T) {
		before := canonicalScore{
			syntaxIssues: []openuilang.SyntaxIssue{
				{Kind: openuilang.SyntaxUnclosedDelimiter, StatementID: "a"},
				{Kind: openuilang.SyntaxSwallowedStatement, StatementID: "b"},
			},
			syntaxByKind: map[openuilang.SyntaxIssueKind]int{
				openuilang.SyntaxUnclosedDelimiter:  1,
				openuilang.SyntaxSwallowedStatement: 1,
			},
			hasNoRoot:        true,
			hardErrorsByStmt: map[string]int{},
			nonActionByStmt:  map[string]int{},
		}
		after := canonicalScore{
			syntaxIssues:     nil,
			syntaxByKind:     map[openuilang.SyntaxIssueKind]int{},
			hasNoRoot:        false,
			hardErrorsByStmt: map[string]int{"a": 1},
			nonActionByStmt:  map[string]int{},
		}
		ch := CanonicalChange{Kind: "eol-close-delimiter", StatementID: "a"}
		if isCanonicalImprovement(before, after, ch, true) {
			t.Fatalf("updateComponents must never bypass hardErrorsByStmt because of before.hasNoRoot")
		}
	})

	t.Run("giant_malformed_input_bounded_by_candidate_cap", func(t *testing.T) {
		var b strings.Builder
		for i := range 60 {
			b.WriteString("s")
			b.WriteString(strings.Repeat("a", 1))
			b.WriteByte(byte('a' + i%26))
			b.WriteString(" = Card([Row([Box([Text(\"bad\"\n")
		}
		b.WriteString("root = Col([Text(\"ok\")])")
		got, _ := CanonicalizeStatementProgram(b.String())
		if got == "" {
			t.Fatalf("expected non-empty output")
		}
	})
}

func TestCheckAndCanonicalizeStatementProgram(t *testing.T) {
	raw := "$x = 5\na = Text(\"X=\" + x\nroot = Col([a])"
	canonical, changes, rep, err := CheckAndCanonicalizeStatementProgram(context.Background(), raw)
	if err != nil {
		t.Fatalf("CheckAndCanonicalizeStatementProgram failed: %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %+v", changes)
	}
	if !strings.Contains(canonical, "a = Text(\"X=\" + $x)") {
		t.Fatalf("unexpected canonical output: %q", canonical)
	}
	if len(rep.Degraded) != 0 {
		t.Fatalf("expected 0 degraded diagnostics, got %+v", rep.Degraded)
	}
}

func TestCanonicalizeStatementProgramV2MechanicalRules(t *testing.T) {
	t.Run("mismatched_delim_swap_and_replacement", func(t *testing.T) {
		cases := []struct {
			name string
			raw  string
			want string
		}{
			{
				name: "swap_rparen_rbrack",
				raw:  `root = Col([Text("ok"))]` + "\n",
				want: `root = Col([Text("ok")])` + "\n",
			},
			{
				name: "swap_rparen_rbrace",
				raw:  "$x = \"\"\nroot = Col([Input($x, \"Name\", null, null, {required: true)}], Text($x))",
				want: "$x = \"\"\nroot = Col([Input($x, \"Name\", null, null, {required: true})], Text($x))",
			},
			{
				name: "swap_rbrack_rbrace",
				raw:  "rows = [{a: 1]}\nroot = Col([Text(@Count(rows))])",
				want: "rows = [{a: 1}]\nroot = Col([Text(@Count(rows))])",
			},
			{
				name: "replace_wrong_closer_matching_opener",
				raw:  "a = Text(\"A\")\nb = Text(\"B\")\nroot = Col([a, b))",
				want: "a = Text(\"A\")\nb = Text(\"B\")\nroot = Col([a, b])",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.raw)
				if got != tc.want {
					t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
				}
				if len(changes) != 1 || changes[0].Kind != "mismatched-delim-fix" {
					t.Fatalf("unexpected changes: %+v", changes)
				}
				if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
					t.Fatalf("syntax issues remain: %+v", issues)
				}
				got2, ch2 := CanonicalizeStatementProgram(got)
				if got2 != got || len(ch2) != 0 {
					t.Fatalf("not idempotent: got2=%q ch2=%+v", got2, ch2)
				}
			})
		}
	})

	t.Run("excess_closing_delim_removed", func(t *testing.T) {
		cases := []struct {
			name string
			raw  string
			want string
		}{
			{
				name: "excess_rparen",
				raw:  `root = Col([Text("ok")]))`,
				want: `root = Col([Text("ok")])`,
			},
			{
				name: "excess_rbrack",
				raw:  "rows = [1, 2]]\nroot = Col([Text(@Count(rows))])",
				want: "rows = [1, 2]\nroot = Col([Text(@Count(rows))])",
			},
			{
				name: "excess_rbrace",
				raw:  "cfg = {a: 1}}\nroot = Col([Text(cfg.a)])",
				want: "cfg = {a: 1}\nroot = Col([Text(cfg.a)])",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.raw)
				if got != tc.want {
					t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
				}
				if len(changes) != 1 || changes[0].Kind != "excess-closing-delim" {
					t.Fatalf("unexpected changes: %+v", changes)
				}
				if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
					t.Fatalf("syntax issues remain: %+v", issues)
				}
			})
		}
	})

	t.Run("empty_arg_comma_cleanup", func(t *testing.T) {
		cases := []struct {
			name string
			raw  string
			want string
		}{
			{
				name: "duplicate_comma_in_array",
				raw:  `root = Col([Text("a"), , Text("b")])`,
				want: `root = Col([Text("a"), Text("b")])`,
			},
			{
				name: "leading_comma_in_array",
				raw:  `root = Col([, Text("a")])`,
				want: `root = Col([Text("a")])`,
			},
			{
				name: "duplicate_comma_in_object",
				raw:  "cfg = {a: 1, , b: 2}\nroot = Col([Text(cfg.a + cfg.b)])",
				want: "cfg = {a: 1, b: 2}\nroot = Col([Text(cfg.a + cfg.b)])",
			},
			{
				name: "empty_positional_arg_inserts_null_when_schema_prefers",
				raw:  `root = Col([Title("Hi", , "muted")])`,
				want: `root = Col([Title("Hi", null, "muted")])`,
			},
			{
				name: "duplicate_comma_after_named_arg_removes_comma",
				raw:  `root = Col([Title("Hi", size: "lg", , color: "info")])`,
				want: `root = Col([Title("Hi", size: "lg", color: "info")])`,
			},
			{
				name: "trailing_double_comma_removes_extra_comma",
				raw:  `root = Col([Text("a"), ,])`,
				want: `root = Col([Text("a"),])`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.raw)
				if got != tc.want {
					t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
				}
				if len(changes) != 1 || changes[0].Kind != "empty-arg-comma" {
					t.Fatalf("unexpected changes: %+v", changes)
				}
				if issues := openuilang.CheckSyntax(got); len(issues) != 0 {
					t.Fatalf("syntax issues remain: %+v", issues)
				}
			})
		}
	})

	t.Run("constant_state_fold_pure_only", func(t *testing.T) {
		foldCases := []struct {
			name string
			raw  string
			want string
		}{
			{
				name: "arithmetic_expression",
				raw:  "$total = 60 * 5\nroot = Col([Text($total)])",
				want: "$total = 300\nroot = Col([Text($total)])",
			},
			{
				name: "range_builtin",
				raw:  "$nums = @Range(1, 4)\nroot = Col([Text(@Count($nums))])",
				want: "$nums = [1, 2, 3]\nroot = Col([Text(@Count($nums))])",
			},
			{
				name: "pure_helper_reference",
				raw:  "defaultRows = [{name: \"A\", v: 1}, {name: \"B\", v: 2}]\n$init = defaultRows\nroot = Col([Text(@Count($init))])",
				want: "defaultRows = [{name: \"A\", v: 1}, {name: \"B\", v: 2}]\n$init = [{name: \"A\", v: 1}, {name: \"B\", v: 2}]\nroot = Col([Text(@Count($init))])",
			},
			{
				name: "object_with_keyword_key_and_expr",
				raw:  "$cfg = {sum: 2 + 3, \"true\": \"yes\"}\nroot = Col([Text($cfg.sum)])",
				want: "$cfg = {sum: 5, \"true\": \"yes\"}\nroot = Col([Text($cfg.sum)])",
			},
		}
		for _, tc := range foldCases {
			t.Run(tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.raw)
				if got != tc.want {
					t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
				}
				if len(changes) != 1 || changes[0].Kind != "constant-state-fold" {
					t.Fatalf("unexpected changes: %+v", changes)
				}
				if issues := openuilang.LintStateDeclarations([]string{got}); len(issues) != 0 {
					t.Fatalf("state lint issues remain: %+v", issues)
				}
				got2, ch2 := CanonicalizeStatementProgram(got)
				if got2 != got || len(ch2) != 0 {
					t.Fatalf("not idempotent: got2=%q ch2=%+v", got2, ch2)
				}
			})
		}

		noFoldCases := []struct {
			name string
			raw  string
		}{
			{
				name: "reactive_state_sum",
				raw:  "$a = 1\n$b = 2\n$frozen = $a + $b\nroot = Col([Text($frozen)])",
			},
			{
				name: "transitive_reactive_helper",
				raw:  "$a = 10\ndoubled = $a * 2\n$frozen = doubled\nroot = Col([Text($frozen)])",
			},
			{
				name: "nondeterministic_random",
				raw:  "$r = @Random(1, 10)\nroot = Col([Text($r)])",
			},
			{
				name: "nondeterministic_pick",
				raw:  "$p = @Pick([\"a\", \"b\"])\nroot = Col([Text($p)])",
			},
			{
				name: "nondeterministic_shuffle",
				raw:  "$s = @Shuffle([1, 2, 3])\nroot = Col([Text(@Count($s))])",
			},
			{
				name: "component_element_default",
				raw:  "$el = Text(\"hi\")\nroot = Col([Text(\"ok\")])",
			},
			{
				name: "non_finite_overflow",
				raw:  "$inf = 1e308 * 10\nroot = Col([Text($inf)])",
			},
		}
		for _, tc := range noFoldCases {
			t.Run("no_fold/"+tc.name, func(t *testing.T) {
				got, changes := CanonicalizeStatementProgram(tc.raw)
				if got != tc.raw || len(changes) != 0 {
					t.Fatalf("must not fold %s:\ngot: %q\nchanges: %+v", tc.name, got, changes)
				}
			})
		}
	})

	t.Run("unguarded_form_submit_wrap_and_exclusions", func(t *testing.T) {
		raw := strings.Join([]string{
			`$name = ""`,
			`$email = ""`,
			`$items = []`,
			`$saved = false`,
			`$open = true`,
			`$mode = "edit"`,
			`$agree = false`,
			`entryForm = Form([`,
			`  Input($name, "Name", rules: {required: true}),`,
			`  Input($email, "Email", rules: {required: true, email: true}),`,
			`  Checkbox($agree, "Agree"),`,
			`  Button("Add", Action([@Set($items, @Append($items, {name: $name, email: $email})), @Set($name, "")])),`,
			`  Button("Save Flag", @Set($saved, true)),`,
			`  Button("Cancel", @Set($open, false)),`,
			`  Button("Abort", @Set($mode, "cancelled")),`,
			`  Button("Reset", @Reset($name, $email)),`,
			`  Button("Docs", @OpenUrl("https://example.com")),`,
			`  Button("Check Agree", @Set($agree, true))`,
			`])`,
			`outsideBtn = Button("Outside", @Set($saved, true))`,
			`root = Col([entryForm, outsideBtn, Text(@Count($items)), Text($saved), Text($open), Text($mode), Text($agree)])`,
		}, "\n")
		got, changes := CanonicalizeStatementProgram(raw)
		if len(changes) != 2 {
			t.Fatalf("expected 2 unguarded-form-submit-wrap changes, got %+v\noutput:\n%s", changes, got)
		}
		for _, ch := range changes {
			if ch.Kind != "unguarded-form-submit-wrap" {
				t.Fatalf("unexpected change kind: %+v", ch)
			}
		}
		for _, wantSub := range []string{
			`Button("Add", @Submit(Action([@Set($items, @Append($items, {name: $name, email: $email})), @Set($name, "")])))`,
			`Button("Save Flag", @Submit(@Set($saved, true)))`,
			`Button("Cancel", @Set($open, false))`,
			`Button("Abort", @Set($mode, "cancelled"))`,
			`Button("Reset", @Reset($name, $email))`,
			`Button("Docs", @OpenUrl("https://example.com"))`,
			`Button("Check Agree", @Set($agree, true))`,
			`outsideBtn = Button("Outside", @Set($saved, true))`,
		} {
			if !strings.Contains(got, wantSub) {
				t.Fatalf("missing expected snippet %q in:\n%s", wantSub, got)
			}
		}
		rep, err := CheckStatementProgram(context.Background(), got)
		if err != nil {
			t.Fatalf("wrapped form failed CheckStatementProgram: %v", err)
		}
		if len(rep.Degraded) != 0 {
			t.Fatalf("expected 0 degraded diagnostics, got %+v", rep.Degraded)
		}
		got2, ch2 := CanonicalizeStatementProgram(got)
		if got2 != got || len(ch2) != 0 {
			t.Fatalf("not idempotent: ch2=%+v", ch2)
		}
	})

	t.Run("unguarded_form_submit_wrap_datepicker_and_named_action", func(t *testing.T) {
		raw := strings.Join([]string{
			`$due = ""`,
			`$saved = ""`,
			`root = Col([Form([DatePicker($due, "Due Date"), Button("Schedule", action: @Set($saved, $due))]), Text($saved)])`,
		}, "\n")
		got, changes := CanonicalizeStatementProgram(raw)
		if len(changes) != 1 || changes[0].Kind != "unguarded-form-submit-wrap" {
			t.Fatalf("unexpected changes: %+v", changes)
		}
		if !strings.Contains(got, `Button("Schedule", action: @Submit(@Set($saved, $due)))`) {
			t.Fatalf("unexpected wrapped output:\n%s", got)
		}
	})

	t.Run("already_submitted_and_unruled_forms_are_zero_touch", func(t *testing.T) {
		cases := []string{
			"$name = \"\"\n$saved = false\nroot = Col([Form([Input($name, \"Name\", rules: {required: true}), Button(\"Save\", @Submit(@Set($saved, true)))]), Text($saved)])",
			"$name = \"\"\n$saved = false\nroot = Col([Form([Input($name, \"Name\"), Button(\"Save\", @Set($saved, true))]), Text($saved)])",
			"$name = \"\"\n$saved = false\nsaveBtn = Button(\"Save\", @Set($saved, true))\nroot = Col([Form([Input($name, \"Name\", rules: {required: true}), saveBtn]), saveBtn, Text($saved)])",
		}
		for i, src := range cases {
			got, changes := CanonicalizeStatementProgram(src)
			if got != src || len(changes) != 0 {
				t.Fatalf("case %d must stay zero-touch, got changes=%+v out=%q", i, changes, got)
			}
		}
	})
}

func FuzzCanonicalize(f *testing.F) {
	seeds := []string{
		"",
		"root = Col([Text(\"ok\")])",
		"a = Text(\"hi\"\nroot = Col([a])",
		"$a = 0\n$b = 0\nroot = Col([Button(\"Go\", Action([@Set($a, 1, @Set($b, 2)])), Text($a), Text($b)])",
		"$saved = false\nact = @Set($saved, true)\nroot = Col([Form([Button(\"Save\", @Submit(act, \"solid\")]), Text($saved)])",
		"$x = 1\nroot = Col([Text(x)])",
		"$x = 1\nrows = [{x: 2}]\nroot = Col([Text($x), Col(@Each(rows, \"x\", Text(x.x)))])",
		"root = Col([Text(\"unclosed)",
		"root = Col([Card([Row([Box([Text(\"deep\"",
		"foo = bar(1, 2\nbaz = [1, 2, {a: 3",
		"$x = 1\nroot = Col([Text($x ? x : 0)])",
		"root = Col([Text(\"ok\"))]",
		"root = Col([Text(\"ok\")))",
		"root = Col([Text(\"a\"), , Text(\"b\")])",
		"$total = 60 * 5\nroot = Col([Text($total)])",
		"$name = \"\"\n$saved = false\nroot = Col([Form([Input($name, \"Name\", rules: {required: true}), Button(\"Save\", @Set($saved, true))]), Text($saved)])",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	lib, err := genuikit.Library()
	if err != nil {
		f.Fatalf("Library: %v", err)
	}

	allowedKinds := []string{
		"eol-close-delimiter",
		"exact-arity-call-close",
		"declared-state-dollar-typo",
		"mismatched-delim-fix",
		"excess-closing-delim",
		"empty-arg-comma",
		"constant-state-fold",
		"unguarded-form-submit-wrap",
	}

	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 32768 {
			return
		}
		before := scoreCanonical(input, lib)
		got1, ch1 := CanonicalizeStatementProgram(input)

		if len(before.syntaxIssues) == 0 && !before.incomplete && before.unresolvedCount == 0 && before.hardParseErrors == 0 && before.stateLintCount == 0 && !strings.Contains(input, "Form") {
			if got1 != input || len(ch1) != 0 {
				t.Fatalf("mutated valid input:\nin:  %q\nout: %q\nch:  %+v", input, got1, ch1)
			}
		}

		if len(ch1) > 0 {
			after := scoreCanonical(got1, lib)
			if len(after.syntaxIssues) > len(before.syntaxIssues) {
				t.Fatalf("syntax issues increased: %d -> %d\nin:  %q\nout: %q", len(before.syntaxIssues), len(after.syntaxIssues), input, got1)
			}
			if before.syntaxByKind[openuilang.SyntaxSwallowedStatement] == 0 && after.hardParseErrors > before.hardParseErrors {
				t.Fatalf("hard parse errors increased: %d -> %d\nin:  %q\nout: %q", before.hardParseErrors, after.hardParseErrors, input, got1)
			}
			if before.syntaxByKind[openuilang.SyntaxSwallowedStatement] == 0 && after.stateLintCount > before.stateLintCount {
				t.Fatalf("state lint issues increased: %d -> %d\nin:  %q\nout: %q", before.stateLintCount, after.stateLintCount, input, got1)
			}
			for _, ch := range ch1 {
				if !slices.Contains(allowedKinds, ch.Kind) {
					t.Fatalf("unexpected change kind %q", ch.Kind)
				}
			}
		}

		if len(ch1) < maxCanonicalPasses {
			got2, ch2 := CanonicalizeStatementProgram(got1)
			if got2 != got1 || len(ch2) != 0 {
				t.Fatalf("not idempotent:\ngot1: %q\ngot2: %q\nch2:  %+v", got1, got2, ch2)
			}
		}
	})
}
