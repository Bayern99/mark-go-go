package genui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestControlActionValidationRejectsBrokenActions(t *testing.T) {
	invalidCases := []struct {
		name       string
		stmts      []string
		wantSubstr string
	}{
		{
			name: "bare_toggle_on_button",
			stmts: []string{
				`$tags = ["a"]`,
				`row = Button("Toggle", @Toggle($tags, "a"))`,
				`root = Col([row, Text($tags)])`,
			},
			wantSubstr: "@Toggle",
		},
		{
			name: "bare_append_on_icon_button",
			stmts: []string{
				`$items = ["a"]`,
				`addBtn = IconButton("plus", @Append($items, "b"), "Add")`,
				`root = Col([addBtn, Text($items)])`,
			},
			wantSubstr: "@Append",
		},
		{
			name: "bare_toggle_on_pressable",
			stmts: []string{
				`$tags = ["a"]`,
				`tile = Pressable([Text("A")], @Toggle($tags, "a"))`,
				`root = Col([tile, Text($tags)])`,
			},
			wantSubstr: "@Toggle",
		},
		{
			name: "malformed_set_missing_dollar",
			stmts: []string{
				`$x = 0`,
				`btn = Button("Go", @Set("x", 1))`,
				`root = Col([btn, Text($x)])`,
			},
			wantSubstr: "malformed",
		},
		{
			name: "malformed_reset_zero_args",
			stmts: []string{
				`$x = 0`,
				`btn = Button("Reset", @Reset())`,
				`root = Col([btn, Text($x)])`,
			},
			wantSubstr: "malformed",
		},
		{
			name: "malformed_action_zero_args",
			stmts: []string{
				`btn = Button("Empty", Action())`,
				`root = Col([btn])`,
			},
			wantSubstr: "Action",
		},
		{
			name: "action_with_non_array_arg",
			stmts: []string{
				`$x = 0`,
				`btn = Button("Go", Action(@Set($x, 1)))`,
				`root = Col([btn, Text($x)])`,
			},
			wantSubstr: "Action",
		},
		{
			name: "action_with_non_action_step",
			stmts: []string{
				`$tags = ["a"]`,
				`$x = 0`,
				`btn = Button("Go", Action([@Set($x, 1), @Toggle($tags, "a")]))`,
				`root = Col([btn, Text($x), Text($tags)])`,
			},
			wantSubstr: "@Toggle",
		},
		{
			name: "literal_object_action",
			stmts: []string{
				`btn = Button("Obj", {foo: 1})`,
				`root = Col([btn])`,
			},
			wantSubstr: "object",
		},
		{
			name: "literal_string_action",
			stmts: []string{
				`btn = Button("Str", "save")`,
				`root = Col([btn])`,
			},
			wantSubstr: "string",
		},
		{
			name: "literal_number_action",
			stmts: []string{
				`btn = Button("Num", 123)`,
				`root = Col([btn])`,
			},
			wantSubstr: "number",
		},
		{
			name: "literal_bool_action",
			stmts: []string{
				`btn = Button("Bool", true)`,
				`root = Col([btn])`,
			},
			wantSubstr: "boolean",
		},
		{
			name: "literal_array_action",
			stmts: []string{
				`$x = 0`,
				`btn = Button("Arr", [@Set($x, 1)])`,
				`root = Col([btn, Text($x)])`,
			},
			wantSubstr: "Action([",
		},
		{
			name: "unknown_function_action",
			stmts: []string{
				`btn = Button("Unknown", @DoMagic(1))`,
				`root = Col([btn])`,
			},
			wantSubstr: "@DoMagic",
		},
		{
			name: "runtime_list_through_object_member",
			stmts: []string{
				`cfg = {act: ["not-an-action"]}`,
				`row = Button("Go", cfg.act)`,
				`root = Col([row])`,
			},
			wantSubstr: "evaluated to a list",
		},
		{
			name: "runtime_string_through_object_member",
			stmts: []string{
				`cfg = {act: "oops"}`,
				`row = Button("Go", cfg.act)`,
				`root = Col([row])`,
			},
			wantSubstr: "evaluated to a string",
		},
		{
			name: "runtime_number_through_object_member",
			stmts: []string{
				`cfg = {act: 42}`,
				`row = Button("Go", cfg.act)`,
				`root = Col([row])`,
			},
			wantSubstr: "evaluated to a number",
		},
		{
			name: "inactive_ternary_branch_broken_action",
			stmts: []string{
				`$flag = false`,
				`$tags = ["a"]`,
				`btn = Button("Cond", $flag ? @Toggle($tags, "a") : null)`,
				`root = Col([btn, Text($tags)])`,
			},
			wantSubstr: "@Toggle",
		},
		{
			name: "inactive_ternary_branch_malformed_set_target",
			stmts: []string{
				`$cond = true`,
				`$a = 0`,
				`btn = Button("Cond", $cond ? @Set($a, 1) : @Set(notState, 1))`,
				`root = Col([btn, Text($a)])`,
			},
			wantSubstr: "malformed @Set",
		},
		{
			name: "inactive_ternary_branch_malformed_set_arity",
			stmts: []string{
				`$cond = true`,
				`$a = 0`,
				`btn = Button("Cond", $cond ? @Set($a, 1) : @Set($a))`,
				`root = Col([btn, Text($a)])`,
			},
			wantSubstr: "malformed @Set",
		},
		{
			name: "inactive_ternary_branch_malformed_reset",
			stmts: []string{
				`$cond = true`,
				`$a = 0`,
				`btn = Button("Cond", $cond ? @Set($a, 1) : @Reset())`,
				`root = Col([btn, Text($a)])`,
			},
			wantSubstr: "malformed @Reset",
		},
		{
			name: "inactive_ternary_branch_malformed_open_url",
			stmts: []string{
				`$cond = true`,
				`$a = 0`,
				`btn = Button("Cond", $cond ? @Set($a, 1) : @OpenUrl())`,
				`root = Col([btn, Text($a)])`,
			},
			wantSubstr: "malformed @OpenUrl",
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := statementCandidate(t, "{}", tc.stmts)
			_, err := validateStatementCandidateContext(context.Background(), raw, nil)
			assertValidationCode(t, err, "INVALID_ACTION")
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantSubstr)
			}
			if err := ValidateStoredView(raw); err != nil {
				t.Fatalf("ValidateStoredView must remain compatible: %v", err)
			}
		})
	}
}

func TestControlActionValidationAllowsLegitimateAndDiagnosesToAssistant(t *testing.T) {
	validCases := []struct {
		name  string
		stmts []string
	}{
		{
			name: "disabled_button_keeps_non_null_action",
			stmts: []string{
				`$flag = false`,
				`$count = 0`,
				`root = Col([Button("Inc", @Set($count, $count + 1), null, null, null, null, !$flag), Text($count)])`,
			},
		},
		{
			name: "omitted_and_null_action",
			stmts: []string{
				`root = Col([Button("Bare"), Button("Null", null), IconButton("info", null, "Info"), Pressable([Text("Card")], null)])`,
			},
		},
		{
			name: "wrapped_toggle_in_set",
			stmts: []string{
				`$tags = ["a"]`,
				`root = Col([Button("Toggle A", @Set($tags, @Toggle($tags, "a"))), Text($tags)])`,
			},
		},
		{
			name: "action_list_with_guarded_reset",
			stmts: []string{
				`$flag = true`,
				`$x = 1`,
				`root = Col([Button("Run", Action([@Set($x, 2), $flag && @Reset($x)])), Text($x)])`,
			},
		},
		{
			name: "open_url_action",
			stmts: []string{
				`root = Col([Button("Docs", @OpenUrl("https://example.com"))])`,
			},
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := statementCandidate(t, "{}", tc.stmts)
			report, err := CheckCandidate(context.Background(), raw)
			if err != nil {
				t.Fatalf("expected valid candidate, got error: %v", err)
			}
			if len(report.Degraded) != 0 {
				t.Fatalf("expected 0 degraded diagnostics, got %+v", report.Degraded)
			}
		})
	}

	t.Run("conditional_null_action_allowed_with_diagnostic", func(t *testing.T) {
		for _, flagVal := range []string{"true", "false"} {
			raw := statementCandidate(t, "{}", []string{
				`$flag = ` + flagVal,
				`$count = 0`,
				`root = Col([Button("Inc", $flag ? @Set($count, $count + 1) : null), Text($count)])`,
			})
			report, err := CheckCandidate(context.Background(), raw)
			if err != nil {
				t.Fatalf("flag=%s: conditional null action must not be hard-rejected, got error: %v", flagVal, err)
			}
			found := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
				return d.Statement == "root" && d.Component == "Button" && d.Property == "action" && strings.Contains(d.Message, "disabled: true")
			})
			if !found {
				t.Fatalf("flag=%s: expected conditional null action diagnostic, got %+v", flagVal, report.Degraded)
			}
		}
	})

	t.Run("to_assistant_produces_diagnostic_not_rejection", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`askBtn = Button("Ask", @ToAssistant("Help me"))`,
			`askIcon = IconButton("sparkles", @ToAssistant("Assist"), "Assist")`,
			`askTile = Pressable([Text("Tap")], Action([@ToAssistant("More")]))`,
			`root = Col([askBtn, askIcon, askTile])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("@ToAssistant must not be hard-rejected, got error: %v", err)
		}
		for _, want := range []struct {
			stmt string
			comp string
		}{
			{"askBtn", "Button"},
			{"askIcon", "IconButton"},
			{"askTile", "Pressable"},
		} {
			found := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
				return d.Statement == want.stmt && d.Component == want.comp && d.Property == "action" && strings.Contains(d.Message, "@ToAssistant")
			})
			if !found {
				t.Fatalf("missing @ToAssistant diagnostic for %+v in %+v", want, report.Degraded)
			}
		}
	})
}

func TestControlActionValidationIncrementalBaseCompatibility(t *testing.T) {
	baseBatch := []string{
		`$tags = ["a"]`,
		`title = Title("Old", "lg")`,
		`legacyBad = Button("Legacy", @Toggle($tags, "a"))`,
		`root = Col([title, legacyBad, Text($tags)])`,
	}
	baseRaw := statementCandidate(t, "{}", baseBatch)
	base, err := readStatementBase(string(baseRaw), []string{"title"})
	if err != nil {
		t.Fatalf("readStatementBase: %v", err)
	}

	okUpdate := statementCandidate(t, "{}", baseBatch, []string{`title = Title("New", "lg")`})
	if _, err := validateStatementCandidateContext(context.Background(), okUpdate, base); err != nil {
		t.Fatalf("unrelated update with untouched pre-existing bad action should pass, got: %v", err)
	}

	badUpdate := statementCandidate(t, "{}", baseBatch, []string{`title = Button("NewBad", @Append($tags, "b"))`})
	_, err = validateStatementCandidateContext(context.Background(), badUpdate, base)
	assertValidationCode(t, err, "INVALID_ACTION")
}

func TestControlActionValidationDAGAndBudgetFailClosed(t *testing.T) {
	t.Run("shared_dag_completes_quickly", func(t *testing.T) {
		stmts := append([]string{
			`s0 = Col([Button("Bare")])`,
			`root = Col([s28])`,
		}, doubling(28)...)
		raw := statementCandidate(t, "{}", stmts)
		start := time.Now()
		if _, err := validateStatementCandidateContext(context.Background(), raw, nil); err != nil {
			t.Fatalf("shared valid DAG rejected: %v", err)
		}
		if time.Since(start) > time.Second {
			t.Fatalf("shared DAG took too long: %s", time.Since(start))
		}
	})

	t.Run("shared_list_dag_with_broken_action_reports_owner_quickly", func(t *testing.T) {
		btn := &openuilang.Element{Type: "Button", Props: openuilang.NewObject()}
		btn.Props.Set("action", []any{"bad"})
		cur := []any{btn}
		for range 24 {
			cur = []any{cur, cur}
		}
		secA := &openuilang.Element{Type: "Col", StatementID: "secA", Props: openuilang.NewObject()}
		secA.Props.Set("children", cur)
		secB := &openuilang.Element{Type: "Col", StatementID: "secB", Props: openuilang.NewObject()}
		secB.Props.Set("children", cur)
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: openuilang.NewObject()}
		root.Props.Set("children", []any{secA, secB})

		start := time.Now()
		issues := collectActionIssues(nil, root)
		if time.Since(start) > time.Second {
			t.Fatalf("collectActionIssues on shared DAG took too long: %s", time.Since(start))
		}
		if len(issues) != 2 || issues[0].statement != "secA" || issues[1].statement != "secB" {
			t.Fatalf("expected issues on secA and secB, got %+v", issues)
		}
	})

	t.Run("oversized_graph_fails_closed_even_with_base", func(t *testing.T) {
		lib, err := genuikit.Library()
		if err != nil {
			t.Fatalf("Library: %v", err)
		}
		baseBatch := []string{
			`$x = 0`,
			`btn = Button("Go", @Set($x, 1))`,
			`root = Col([btn, Text($x)])`,
		}
		baseRaw := statementCandidate(t, "{}", baseBatch)
		base, err := baseViewFromText(string(baseRaw), []string{"btn"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}
		items := make([]any, 250_000)
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: openuilang.NewObject()}
		root.Props.Set("children", items)

		err = checkControlActions(lib, [][]string{baseBatch, {`btn = Button("Go", @Set($x, 2))`}}, nil, root, base)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Code != "INVALID_ACTION" || !strings.Contains(ve.Message, "budget") {
			t.Fatalf("expected INVALID_ACTION budget error, got %v", err)
		}
	})
}
