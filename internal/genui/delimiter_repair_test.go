package genui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func committedStatementText(t *testing.T, viewPath string) string {
	t.Helper()
	raw, err := os.ReadFile(viewPath)
	if err != nil {
		t.Fatal(err)
	}
	view, err := ReadStatementView(raw)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, batch := range view.Statements {
		parts = append(parts, batch...)
	}
	return strings.Join(parts, "\n")
}

func TestLocalDelimiterRepairFixesMismatchedClosersWithoutModelRepair(t *testing.T) {
	cases := []struct {
		name    string
		program string
		want    string
	}{
		{
			name:    "closing_paren_where_bracket_expected_and_call_unclosed",
			program: `root = Col([Text("a"), Text("b"))`,
			want:    `root = Col([Text("a"), Text("b")])`,
		},
		{
			name:    "closing_bracket_for_call_paren",
			program: "a = Text(\"A\")\nroot = Col([a, Text(\"x\"])",
			want:    `root = Col([a, Text("x")])`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viewPath := filepath.Join(t.TempDir(), "view.json")
			runner := &scriptedRunner{turns: []scriptedTurn{
				{write: true, out: statementOutJSON(t, strings.Split(tc.program, "\n")...)},
			}}
			var canonEvents []map[string]any
			var repairEvents int
			orch := &Orchestrator{
				Runner:            runner,
				Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
				ViewPath:          viewPath,
				Model:             "fake-model",
				Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
				MaxRepairAttempts: 1,
				Observe: func(event string, payload any) {
					if event == "canonicalize.applied" {
						if m, ok := payload.(map[string]any); ok {
							canonEvents = append(canonEvents, m)
						}
					}
					if strings.HasPrefix(event, "repair.") {
						repairEvents++
					}
				},
			}
			if err := orch.Run(context.Background(), nil); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if runner.calls != 1 || repairEvents != 0 {
				t.Fatalf("calls = %d, repairEvents = %d, want 1 and 0", runner.calls, repairEvents)
			}
			if len(canonEvents) != 1 {
				t.Fatalf("canonicalize.applied events = %d, want 1", len(canonEvents))
			}
			got := committedStatementText(t, viewPath)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("committed view missing %q:\n%s", tc.want, got)
			}
		})
	}
}

func TestLocalDelimiterRepairAppendsMissingClosersWithoutModelRepair(t *testing.T) {
	cases := []struct {
		name    string
		program string
		want    string
	}{
		{
			name:    "single_missing_call_close",
			program: `root = Col([Text("deep")]`,
			want:    `root = Col([Text("deep")])`,
		},
		{
			name:    "deep_nested_unclosed_delimiters",
			program: `root = Col([Card([Text("deep"`,
			want:    `root = Col([Card([Text("deep")])])`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viewPath := filepath.Join(t.TempDir(), "view.json")
			runner := &scriptedRunner{turns: []scriptedTurn{
				{write: true, out: statementOutJSON(t, tc.program)},
			}}
			orch := &Orchestrator{
				Runner:            runner,
				Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
				ViewPath:          viewPath,
				Model:             "fake-model",
				Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
				MaxRepairAttempts: 1,
			}
			if err := orch.Run(context.Background(), nil); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if runner.calls != 1 {
				t.Fatalf("calls = %d, want 1", runner.calls)
			}
			got := committedStatementText(t, viewPath)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("committed view missing %q:\n%s", tc.want, got)
			}
		})
	}
}

func TestLocalDelimiterRepairAmbiguityFallsBackToModel(t *testing.T) {
	turn1 := statementOutJSON(t, `root = Col([Text("a"), Row([Text("b"]), Text("c")])`)
	turn2 := statementOutJSON(t, `root = Col([Text("a"), Row([Text("b")]), Text("c")])`)
	viewPath := filepath.Join(t.TempDir(), "view.json")
	runner := &scriptedRunner{turns: []scriptedTurn{
		{write: true, out: turn1},
		{write: true, out: turn2},
	}}
	orch := &Orchestrator{
		Runner:            runner,
		Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
		ViewPath:          viewPath,
		Model:             "fake-model",
		Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
		MaxRepairAttempts: 1,
	}
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if runner.calls != 2 {
		t.Fatalf("calls = %d, want 2 when local candidates are ambiguous", runner.calls)
	}
	if !strings.Contains(runner.prompts[1], "<draft>") {
		t.Fatalf("expected model repair prompt to carry original draft, got: %q", runner.prompts[1])
	}
	got := committedStatementText(t, viewPath)
	if !strings.Contains(got, `Row([Text("b")]), Text("c")`) {
		t.Fatalf("expected Turn 2 model repair to be committed, got: %s", got)
	}
}

func TestLocalDelimiterRepairFallsBackWhenFixFailsReferenceOrValidation(t *testing.T) {
	cases := []struct {
		name  string
		turn1 string
		turn2 string
		want  string
	}{
		{
			name:  "undefined_reference_after_delimiter_fix",
			turn1: statementOutJSON(t, `root = Col([Text(missingRef)]`),
			turn2: statementOutJSON(t, `missingRef = Text("resolved")`, `root = Col([missingRef])`),
			want:  `missingRef`,
		},
		{
			name:  "invalid_action_after_delimiter_fix",
			turn1: statementOutJSON(t, `$tags = ["a"]`, `root = Col([Button("Bad", @Toggle($tags, "a")))]`),
			turn2: statementOutJSON(t, `$tags = ["a"]`, `root = Col([Button("Good", @Set($tags, @Toggle($tags, "a")))])`),
			want:  `@Set($tags, @Toggle($tags, "a"))`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viewPath := filepath.Join(t.TempDir(), "view.json")
			runner := &scriptedRunner{turns: []scriptedTurn{
				{write: true, out: tc.turn1},
				{write: true, out: tc.turn2},
			}}
			orch := &Orchestrator{
				Runner:            runner,
				Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
				ViewPath:          viewPath,
				Model:             "fake-model",
				Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
				MaxRepairAttempts: 1,
			}
			if err := orch.Run(context.Background(), nil); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if runner.calls != 2 {
				t.Fatalf("calls = %d, want 2 when local fix fails reference/validation checks", runner.calls)
			}
			got := committedStatementText(t, viewPath)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("committed view missing %q: %s", tc.want, got)
			}
		})
	}
}

func TestLocalDelimiterRepairLeavesStringLiteralBracketsUntouched(t *testing.T) {
	litA := `a ( [ { ) ] } )`
	litB := `b] [`
	program := `root = Col([Text("` + litA + `"), Text("` + litB + `"))`
	viewPath := filepath.Join(t.TempDir(), "view.json")
	runner := &scriptedRunner{turns: []scriptedTurn{
		{write: true, out: statementOutJSON(t, program)},
	}}
	orch := &Orchestrator{
		Runner:            runner,
		Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
		ViewPath:          viewPath,
		Model:             "fake-model",
		Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
		MaxRepairAttempts: 1,
	}
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("calls = %d, want 1", runner.calls)
	}
	got := committedStatementText(t, viewPath)
	if !strings.Contains(got, `"`+litA+`"`) || !strings.Contains(got, `"`+litB+`"`) {
		t.Fatalf("string literals modified in committed view: %s", got)
	}
}
