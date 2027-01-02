package genui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type scriptedTurn struct {
	out           string
	write         bool
	err           error
	reply         string
	model         string
	waitForCancel bool
	started       chan struct{}
}

type timeoutFallbackParentContext struct {
	context.Context
}

func (timeoutFallbackParentContext) Err() error { return nil }

type scriptedRunner struct {
	mu      sync.Mutex
	turns   []scriptedTurn
	prompts []string
	dirs    []string
	calls   int
}

func (r *scriptedRunner) Probe(context.Context) (ProbeResult, error) { return ProbeResult{}, nil }

func (r *scriptedRunner) ListModels(context.Context) (ModelCatalog, error) {
	return ModelCatalog{}, nil
}

func (r *scriptedRunner) Close() error { return nil }

func (r *scriptedRunner) ExecuteTurn(ctx context.Context, turn Turn) (TurnResult, error) {
	if ctx.Err() != nil {
		return TurnResult{}, ErrCancelled
	}
	r.mu.Lock()
	idx := r.calls
	r.calls++
	r.prompts = append(r.prompts, turn.Prompt)
	r.dirs = append(r.dirs, turn.Dir)
	var step scriptedTurn
	if idx < len(r.turns) {
		step = r.turns[idx]
	}
	r.mu.Unlock()
	if step.started != nil {
		close(step.started)
	}
	if step.waitForCancel {
		<-ctx.Done()
		return TurnResult{}, ErrCancelled
	}
	if step.write {
		if err := os.WriteFile(filepath.Join(turn.Dir, "out.json"), []byte(step.out), 0o644); err != nil {
			return TurnResult{}, err
		}
	}
	if step.err != nil {
		return TurnResult{}, step.err
	}
	model := step.model
	if model == "" {
		model = "fake-model"
	}
	return TurnResult{Model: model, Reply: step.reply}, nil
}

func statementOutJSON(t *testing.T, stmts ...string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"sources": map[string]any{},
		"a2ui": []map[string]any{{
			"version": TargetA2UIVersion,
			"createSurface": map[string]any{
				"surfaceId":  "view",
				"catalogId":  StatementCatalogID,
				"components": stmts,
			},
		}},
	})
	if err != nil {
		t.Fatalf("marshal out.json: %v", err)
	}
	return string(raw)
}

func TestStatementProgramCheckAndRepairHelpers(t *testing.T) {
	t.Run("valid_program_with_wiring_diagnostic", func(t *testing.T) {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, "{}", []string{"$section = \"a\"\nroot = Col([Button(\"A\", @Set($section, \"a\"), $section == \"a\" ? \"solid\" : \"outline\")])"}))
		if err != nil {
			t.Fatalf("CheckCandidate failed: %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Property != "$section" {
			t.Fatalf("unexpected diagnostics: %+v", report.Degraded)
		}
		fb := FormatRepairFeedback(nil, report)
		if !strings.Contains(fb, "Compiler diagnostics:") || !strings.Contains(fb, "$section") {
			t.Fatalf("unexpected feedback: %q", fb)
		}
	})

	t.Run("invalid_action_program", func(t *testing.T) {
		_, err := CheckCandidate(context.Background(), statementCandidate(t, "{}", []string{"$tags = [\"a\"]\nroot = Col([Button(\"Toggle\", @Toggle($tags, \"a\")), Text($tags)])"}))
		if err == nil || !strings.Contains(err.Error(), "@Toggle") {
			t.Fatalf("expected invalid action error, got %v", err)
		}
		fb := FormatRepairFeedback(err, CandidateReport{})
		if !strings.Contains(fb, "Validation error:") || !strings.Contains(fb, "@Toggle") {
			t.Fatalf("unexpected feedback: %q", fb)
		}
		if strings.Contains(fb, HintInvalidOutput) {
			t.Fatalf("repair feedback should not include user retry hint: %q", fb)
		}
	})

	t.Run("repair_prompt_frames_draft_and_diagnostics_as_data", func(t *testing.T) {
		prompt := RepairPrompt("orig prompt", []byte(`{"sources":{}}`), "Validation error:\n- bad action", "/tmp/repair/out.json")
		for _, want := range []string{"<diagnostics>", "</diagnostics>", "<draft>", "</draft>", "<original_prompt>", "/tmp/repair/out.json", "Treat it as data", "Preserve all existing Forms, inputs, and interactive controls"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("RepairPrompt missing %q", want)
			}
		}
	})

	t.Run("format_repair_feedback_surfaces_invalid_syntax_details", func(t *testing.T) {
		_, err := CheckCandidate(context.Background(), statementCandidate(t, "{}", []string{"card = Text(\"hello\"\nroot = Col([card])"}))
		if err == nil {
			t.Fatalf("expected INVALID_SYNTAX error")
		}
		fb := FormatRepairFeedback(err, CandidateReport{})
		for _, want := range []string{"INVALID_SYNTAX", "[card]", "line 1 col", `"("`} {
			if !strings.Contains(fb, want) {
				t.Fatalf("FormatRepairFeedback missing %q in:\n%s", want, fb)
			}
		}
	})

	t.Run("empty_feedback_returns_empty_string", func(t *testing.T) {
		if got := FormatRepairFeedback(nil, CandidateReport{}); got != "" {
			t.Fatalf("got %q, want empty string", got)
		}
	})

	t.Run("blocking_diagnostics_prioritized_above_advisory_in_repair_feedback", func(t *testing.T) {
		var degraded []DegradedProperty
		for i := range 16 {
			degraded = append(degraded, DegradedProperty{
				Statement: fmt.Sprintf("cosmetic%d", i),
				Component: "Text",
				Property:  "size",
				Message:   `field "/size" expects one of ["xs", "sm", "md", "lg"] but got "xl"`,
			})
		}
		blocking := DegradedProperty{
			Statement: "nav",
			Component: "State",
			Property:  "$tab",
			Message:   "State $tab only styles the controls that write it and never affects displayed content.",
		}
		degraded = append(degraded, blocking)

		fb := FormatRepairFeedback(nil, CandidateReport{Degraded: degraded})
		lines := strings.Split(fb, "\n")
		if len(lines) < 3 {
			t.Fatalf("unexpected feedback lines: %q", fb)
		}
		if !strings.Contains(lines[1], "[nav] State.$tab:") {
			t.Fatalf("blocking diagnostic must be emitted first, got line 1: %q\nfull:\n%s", lines[1], fb)
		}
		if !strings.Contains(fb, "(+1 more diagnostics)") {
			t.Fatalf("expected overflow footer for 17 total diagnostics, got:\n%s", fb)
		}
		if strings.Contains(fb, "[cosmetic15]") {
			t.Fatalf("16th advisory diagnostic should be truncated after 1 blocking + 15 advisory:\n%s", fb)
		}
	})
}

func TestOrchestratorRepairLoop(t *testing.T) {
	newOrch := func(t *testing.T, runner Runner, maxRepair int, viewPath string, observe func(string, any)) *Orchestrator {
		t.Helper()
		return &Orchestrator{
			Runner:            runner,
			Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
			ViewPath:          viewPath,
			Model:             "fake-model",
			Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
			PreviewInterval:   time.Millisecond,
			MaxRepairAttempts: maxRepair,
			Observe:           observe,
		}
	}

	t.Run("turn1_clean_runs_single_turn_only", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: statementOutJSON(t, `$n = 1`, `root = Col([Button("Inc", @Set($n, $n + 1)), Text($n)])`)},
			},
		}
		var repairEvents int
		orch := newOrch(t, runner, 1, viewPath, func(event string, _ any) {
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 1 {
			t.Fatalf("calls = %d, want 1", runner.calls)
		}
		if repairEvents != 0 {
			t.Fatalf("repairEvents = %d, want 0", repairEvents)
		}
	})

	t.Run("turn1_invalid_action_repaired_on_turn2", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t, `$tags = ["a"]`, `row = Button("Toggle", @Toggle($tags, "a"))`, `root = Col([row, Text($tags)])`)
		turn2 := statementOutJSON(t, `$tags = ["a"]`, `row = Button("Toggle", @Set($tags, @Toggle($tags, "a")))`, `root = Col([row, Text($tags)])`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		var events []string
		var payloads []map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if strings.HasPrefix(event, "repair.") {
				events = append(events, event)
				if m, ok := payload.(map[string]any); ok {
					payloads = append(payloads, m)
				}
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if runner.dirs[0] == runner.dirs[1] {
			t.Fatalf("repair turn reused Turn 1 dir %q", runner.dirs[0])
		}
		if !strings.Contains(runner.prompts[1], "@Toggle") || !strings.Contains(runner.prompts[1], "<draft>") {
			t.Fatalf("repair prompt lacked feedback or draft: %q", runner.prompts[1])
		}
		if len(events) != 2 || events[0] != "repair.attempt" || events[1] != "repair.result" {
			t.Fatalf("repair events = %v, want [repair.attempt repair.result]", events)
		}
		if payloads[0]["reason"] != "invalid" || payloads[1]["adopted"] != true || payloads[1]["ok"] != true {
			t.Fatalf("unexpected repair payloads: %+v", payloads)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `@Set($tags, @Toggle($tags`) {
			t.Fatalf("written view did not adopt Turn 2 fix: %s", written)
		}
	})

	t.Run("turn1_valid_with_diagnostics_cleaned_on_turn2", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("Static")])`,
		)
		turn2 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, $section == "a" ? Text("Panel A") : Text("Panel B")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		var payloads []map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if strings.HasPrefix(event, "repair.") {
				if m, ok := payload.(map[string]any); ok {
					payloads = append(payloads, m)
				}
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if len(payloads) != 2 || payloads[0]["reason"] != "degraded" || payloads[1]["adopted"] != true || payloads[1]["degradedCount"] != 0 {
			t.Fatalf("unexpected repair payloads: %+v", payloads)
		}
		for _, key := range []string{"canonicalized", "degradedCount", "evalElapsedUs", "execVerifyUs"} {
			if _, ok := payloads[0][key]; !ok {
				t.Fatalf("repair.attempt missing telemetry key %q: %+v", key, payloads[0])
			}
			if _, ok := payloads[1][key]; !ok {
				t.Fatalf("repair.result missing telemetry key %q: %+v", key, payloads[1])
			}
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "Panel A") {
			t.Fatalf("written view did not adopt Turn 2 repair: %s", written)
		}
	})

	t.Run("monotonic_fallback_when_turn2_becomes_invalid", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("KeptTurn1")])`,
		)
		turn2Invalid := statementOutJSON(t,
			`$tags = ["a"]`,
			`root = Col([Button("Broken", @Toggle($tags, "a")), Text($tags)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Invalid},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("monotonic fallback must keep valid Turn 1, got error: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if resultPayload["ok"] != false || resultPayload["adopted"] != false {
			t.Fatalf("unexpected repair.result payload: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeptTurn1") {
			t.Fatalf("monotonic fallback did not keep Turn 1: %s", written)
		}
	})

	t.Run("monotonic_fallback_when_turn2_adds_diagnostics", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("KeptTurn1")])`,
		)
		turn2Worse := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`orphan = Card([Text("Extra")])`,
			`root = Col([navA, Text("WorseTurn2")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Worse},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("monotonic fallback failed: %v", err)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeptTurn1") {
			t.Fatalf("monotonic fallback did not keep Turn 1 when Turn 2 had more diagnostics: %s", written)
		}
	})

	t.Run("monotonic_fallback_when_turn2_runner_errors", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("KeptTurn1")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{err: AgentError("transient failure")},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("monotonic fallback must keep valid Turn 1 on repair runner error, got: %v", err)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeptTurn1") {
			t.Fatalf("monotonic fallback did not keep Turn 1: %s", written)
		}
	})

	t.Run("max_repair_attempts_zero_runs_strictly_one_turn", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("OnlyOne")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: statementOutJSON(t, `root = Col([Text("ShouldNotRun")])`)},
			},
		}
		orch := newOrch(t, runner, 0, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 1 {
			t.Fatalf("calls = %d, want 1 when MaxRepairAttempts == 0", runner.calls)
		}
	})

	t.Run("respects_context_cancellation_before_repair_turn", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		ctx, cancel := context.WithCancel(context.Background())
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("Turn1")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: statementOutJSON(t, `root = Col([Text("Turn2")])`)},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, func(event string, _ any) {
			if event == "validation.result" {
				cancel()
			}
		})
		err := orch.Run(ctx, nil)
		if err == nil || (!errors.Is(err, ErrCancelled) && FailureOf(err).Kind != FailCancelled) {
			t.Fatalf("expected cancellation error, got %v", err)
		}
		if runner.calls != 1 {
			t.Fatalf("calls = %d, want 1 after cancellation", runner.calls)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("viewPath should not be written after cancellation: %v", statErr)
		}
	})

	t.Run("turn1_undefined_refs_too_many_faults_repaired_on_turn2", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`root = Col([Text(missingA), Text(missingB), Text(missingC)])`,
		)
		turn2 := statementOutJSON(t,
			`$a = "A"`,
			`$b = "B"`,
			`$c = "C"`,
			`root = Col([Text($a), Text($b), Text($c)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if !strings.Contains(runner.prompts[1], "faulty statements") {
			t.Fatalf("repair prompt did not carry TOO_MANY_FAULTS feedback: %q", runner.prompts[1])
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `Text($a)`) {
			t.Fatalf("written view did not adopt Turn 2 fix: %s", written)
		}
	})

	t.Run("canonicalize_before_repair_rescues_turn1_with_zero_extra_calls", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$a = "SecretValueA"`,
			`$b = "SecretValueB"`,
			`$c = "SecretValueC"`,
			`lead = Text(a`,
			`root = Col([lead, Text(b), Text(c)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
			},
		}
		var canonEvents []map[string]any
		var repairEvents int
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "canonicalize.applied" {
				if m, ok := payload.(map[string]any); ok {
					canonEvents = append(canonEvents, m)
				}
			}
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("canonicalize rescue failed: %v", err)
		}
		if runner.calls != 1 {
			t.Fatalf("calls = %d, want 1 (zero extra repair calls)", runner.calls)
		}
		if repairEvents != 0 {
			t.Fatalf("repairEvents = %d, want 0", repairEvents)
		}
		if len(canonEvents) != 1 {
			t.Fatalf("expected 1 canonicalize.applied event, got %+v", canonEvents)
		}
		encoded, _ := json.Marshal(canonEvents[0])
		for _, secret := range []string{"SecretValueA", "SecretValueB", "SecretValueC"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("canonicalize.applied leaked secret %q: %s", secret, encoded)
			}
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `Text($a)`) || !strings.Contains(string(written), `Text($c)`) {
			t.Fatalf("committed view missing canonicalized statements: %s", written)
		}
	})

	t.Run("non_destructive_repair_rejects_stripping_form", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$title = ""`,
			`$saved = false`,
			`entryForm = Form([Input($title, "Title"), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([entryForm, Text("KeptForm:" + $saved)])`,
		)
		turn2StrippedForm := statementOutJSON(t,
			`$saved = false`,
			`root = Col([Button("Save", @Set($saved, true)), Text("NoForm:" + $saved)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2StrippedForm},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("Turn 2 stripping Form must NOT be adopted: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeptForm:") {
			t.Fatalf("expected Turn 1 with Form to be kept, got: %s", written)
		}
	})

	t.Run("non_destructive_repair_rejects_dropping_multiple_controls", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$a = 1`,
			`$b = 2`,
			`$c = 3`,
			`$dead = "x"`,
			`root = Col([Button("A", @Set($a, $a + 1)), Button("B", @Set($b, $b + 1)), Button("C", @Set($c, $c + 1)), Input($dead, "Filter"), Text("KeepControls:" + $a + $b + $c)])`,
		)
		turn2Dropped := statementOutJSON(t,
			`$a = 1`,
			`root = Col([Button("A", @Set($a, $a + 1)), Text("DroppedControls:" + $a)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Dropped},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("Turn 2 dropping 3 interactive controls must NOT be adopted: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeepControls:") {
			t.Fatalf("expected Turn 1 controls kept, got: %s", written)
		}
	})

	t.Run("non_destructive_repair_rejects_stripping_button_action", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("KeepAction")])`,
		)
		turn2NoAction := statementOutJSON(t,
			`navA = Button("A")`,
			`root = Col([navA, Text("StrippedAction")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2NoAction},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("Turn 2 stripping button action must NOT be adopted: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeepAction") {
			t.Fatalf("expected Turn 1 action button kept, got: %s", written)
		}
	})

	t.Run("non_destructive_repair_adopts_when_form_and_controls_preserved", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$title = ""`,
			`$saved = false`,
			`entryForm = Form([Input($title, "Title"), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([entryForm, Text("V1:" + $saved)])`,
		)
		turn2Fixed := statementOutJSON(t,
			`$title = ""`,
			`$saved = false`,
			`entryForm = Form([Input($title, "Title", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([entryForm, Text("V2:" + $saved)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Fixed},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "V2:") {
			t.Fatalf("expected non-destructive Turn 2 fix to be adopted, got: %s", written)
		}
	})

	t.Run("custom_validate_respected_and_repaired", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t, `root = Col([Text("Draft")])`)
		turn2 := statementOutJSON(t, `root = Col([Text("Fixed")])`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		orch.Validate = func(_ context.Context, content []byte) error {
			if strings.Contains(string(content), "Draft") {
				return errors.New("custom check rejected Draft")
			}
			return nil
		}
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if !strings.Contains(runner.prompts[1], "custom check rejected Draft") {
			t.Fatalf("repair prompt missing custom validation error: %q", runner.prompts[1])
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "Fixed") {
			t.Fatalf("written view did not adopt Turn 2: %s", written)
		}
	})

	t.Run("update_mode_repair_uses_agent_update_draft", func(t *testing.T) {
		viewPath := writeStatementBase(t, "Compare options", []string{
			`$tags = ["a"]`,
			`lead = Source(["overview"], [Text("Old")])`,
			`root = Col([lead, Text($tags)])`,
		})
		badUpdate := refineUpdateJSON(`lead = Source(["overview"], [Button("Bad", @Toggle($tags, "a"))])`)
		goodUpdate := refineUpdateJSON(`lead = Source(["overview"], [Button("Good", @Set($tags, @Toggle($tags, "a")))])`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: badUpdate},
				{write: true, out: goodUpdate},
			},
		}
		orch := &Orchestrator{
			Runner:            runner,
			Req:               GenerateRequest{Text: "# Overview\n\nBody.\n", Mode: "update", Reason: UpdateRefine, Language: StatementLanguage, ReplaceIDs: []string{"lead"}},
			ViewPath:          viewPath,
			Model:             "fake-model",
			Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
			MaxRepairAttempts: 1,
		}
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("update repair failed: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		_, afterDraft, hasDraft := strings.Cut(runner.prompts[1], "<draft>\n")
		draftSection, _, hasDraftEnd := strings.Cut(afterDraft, "\n</draft>")
		if !hasDraft || !hasDraftEnd {
			t.Fatalf("repair prompt missing <draft> markers: %q", runner.prompts[1])
		}
		if !strings.Contains(draftSection, "updateComponents") || strings.Contains(draftSection, "createSurface") {
			t.Fatalf("update repair draft should contain only the agent update payload, got: %q", draftSection)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `@Set($tags, @Toggle($tags`) {
			t.Fatalf("updated view missing repaired statement: %s", written)
		}
	})

	t.Run("monotonic_timeout_fallback_commits_valid_turn1_when_repair_times_out", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("KeptAfterTimeout")])`,
		)
		turn2Started := make(chan struct{})
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{waitForCancel: true, started: turn2Started},
			},
		}
		var mu sync.Mutex
		var repairResults []map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				if m, ok := payload.(map[string]any); ok {
					mu.Lock()
					repairResults = append(repairResults, m)
					mu.Unlock()
				}
			}
		})
		orch.Timeout = time.Minute
		baseCtx, cancelCause := context.WithCancelCause(context.Background())
		defer cancelCause(nil)
		errCh := make(chan error, 1)
		go func() {
			errCh <- orch.Run(timeoutFallbackParentContext{Context: baseCtx}, nil)
		}()
		select {
		case <-turn2Started:
		case <-time.After(5 * time.Second):
			t.Fatal("Turn 2 did not start in time")
		}
		cancelCause(ErrTimedOut)
		err := <-errCh
		if err != nil {
			t.Fatalf("repair timeout after valid Turn 1 must commit Turn 1, got error: %v", err)
		}
		select {
		case <-turn2Started:
		default:
			t.Fatalf("expected Turn 2 to start before timing out")
		}
		mu.Lock()
		gotResults := append([]map[string]any(nil), repairResults...)
		mu.Unlock()
		if len(gotResults) != 1 || gotResults[0]["ok"] != false || gotResults[0]["adopted"] != false || gotResults[0]["timedOut"] != true || gotResults[0]["degradedCount"] != 1 {
			t.Fatalf("unexpected repair.result payloads: %+v", gotResults)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatalf("expected Turn 1 view committed to %s: %v", viewPath, err)
		}
		if !strings.Contains(string(written), "KeptAfterTimeout") {
			t.Fatalf("written view did not contain Turn 1 content: %s", written)
		}
	})

	t.Run("parent_cancel_during_repair_returns_cancelled_without_committing", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("MustNotCommit")])`,
		)
		turn2Started := make(chan struct{})
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{waitForCancel: true, started: turn2Started},
			},
		}
		parentCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		orch := newOrch(t, runner, 1, viewPath, nil)
		orch.Timeout = 5 * time.Second
		errCh := make(chan error, 1)
		go func() {
			errCh <- orch.Run(parentCtx, nil)
		}()
		select {
		case <-turn2Started:
		case <-time.After(2 * time.Second):
			t.Fatal("Turn 2 did not start in time")
		}
		cancel()
		err := <-errCh
		if err == nil || (!errors.Is(err, ErrCancelled) && FailureOf(err).Kind != FailCancelled) {
			t.Fatalf("expected cancellation error, got %v", err)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("viewPath must not be written after explicit cancellation: %v", statErr)
		}
	})

	t.Run("timeout_after_invalid_turn1_returns_timeout_without_committing", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1Invalid := statementOutJSON(t,
			`$tags = ["a"]`,
			`root = Col([Button("Bad", @Toggle($tags, "a")), Text($tags)])`,
		)
		turn2Started := make(chan struct{})
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1Invalid},
				{waitForCancel: true, started: turn2Started},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		orch.Timeout = 80 * time.Millisecond
		err := orch.Run(context.Background(), nil)
		if err == nil || FailureOf(err).Kind != FailTimeout {
			t.Fatalf("expected FailTimeout after invalid Turn 1, got %v", err)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("viewPath must not be written when Turn 1 was invalid: %v", statErr)
		}
	})

	t.Run("turn1_misspelled_named_prop_repaired_on_turn2", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t, `root = Col([Title("Storage migration", siz: "xl")])`)
		turn2 := statementOutJSON(t, `root = Col([Title("Storage migration", size: "xl")])`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		orch := newOrch(t, runner, 1, viewPath, nil)
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2", runner.calls)
		}
		if !strings.Contains(runner.prompts[1], `did you mean "size"`) {
			t.Fatalf("repair prompt lacked unknown-prop suggestion: %q", runner.prompts[1])
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `size: \"xl\"`) {
			t.Fatalf("written view did not adopt Turn 2 named prop fix: %s", written)
		}
	})

	t.Run("non_destructive_repair_adopts_moving_form_to_hidden_tab", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$tab = "overview"`,
			`$title = ""`,
			`$saved = false`,
			`nav = Row([Button("Overview", @Set($tab, "overview"), $tab == "overview" ? "solid" : "outline"), Button("Submit", @Set($tab, "submit"), $tab == "submit" ? "solid" : "outline")])`,
			`entryForm = Form([Input($title, "Title", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([nav, entryForm, Text("Saved:" + $saved)])`,
		)
		turn2 := statementOutJSON(t,
			`$tab = "overview"`,
			`$title = ""`,
			`$saved = false`,
			`nav = Row([Button("Overview", @Set($tab, "overview"), $tab == "overview" ? "solid" : "outline"), Button("Submit", @Set($tab, "submit"), $tab == "submit" ? "solid" : "outline")])`,
			`overview = Text("Overview panel")`,
			`entryForm = Form([Input($title, "Title", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([nav, $tab == "overview" ? overview : entryForm, Text("Saved:" + $saved)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if resultPayload["adopted"] != true {
			t.Fatalf("wiring $tab moving Form to tab 2 must be adopted: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "Overview panel") {
			t.Fatalf("expected Turn 2 with Form in tab 2 to be committed: %s", written)
		}
	})

	t.Run("non_destructive_repair_rejects_deleting_sole_input", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$q = ""`,
			`search = Input($q, "Search")`,
			`root = Col([search, Text("KeepSoleInput")])`,
		)
		turn2Deleted := statementOutJSON(t,
			`root = Col([Text("DeletedSoleInput")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Deleted},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("deleting sole Input (1 -> 0) must be rejected: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeepSoleInput") {
			t.Fatalf("expected Turn 1 with sole Input kept, got: %s", written)
		}
	})

	t.Run("non_destructive_repair_rejects_gutting_broken_5_control_view_to_static_stub", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1Broken := statementOutJSON(t,
			`$tags = ["a"]`,
			`$q = ""`,
			`$cat = "all"`,
			`$flag = false`,
			`$n = 1`,
			`root = Col([Input($q, "Query"), Select($cat, ["all", "work"]), Checkbox($flag, "Active"), Slider($n, 0, 10, 1), Button("Toggle", @Toggle($tags, "a")), Text($tags)])`,
		)
		turn2StaticStub := statementOutJSON(t,
			`root = Col([Text("Static stub only")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1Broken},
				{write: true, out: turn2StaticStub},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		err := orch.Run(context.Background(), nil)
		if err == nil {
			t.Fatalf("expected Run to fail when broken 5-control view is replaced by 0-control static stub")
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("gutted 0-control static stub must be rejected: %+v", resultPayload)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("viewPath must not be written with gutted static stub: %v", statErr)
		}
	})

	t.Run("non_destructive_repair_rejects_disabled_null_action_button", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`saveBtn = Button("Save", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([saveBtn, Text("KeepLiveButton")])`,
		)
		turn2Neutered := statementOutJSON(t,
			`saveBtn = Button("Save", null, disabled: true)`,
			`root = Col([saveBtn, Text("NeuteredButton")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2Neutered},
			},
		}
		var resultPayload map[string]any
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if event == "repair.result" {
				resultPayload, _ = payload.(map[string]any)
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if resultPayload["adopted"] != false {
			t.Fatalf("neutering button to Button(\"Save\", null, disabled: true) must be rejected: %+v", resultPayload)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "KeepLiveButton") {
			t.Fatalf("expected Turn 1 button kept, got: %s", written)
		}
	})

	t.Run("update_mode_canonicalizer_preserves_base_statement_ref_in_orchestrator", func(t *testing.T) {
		viewPath := writeStatementBase(t, "Compare costs", []string{
			`lead = Source(["overview"], [Text("Original summary")])`,
			`cost = Text("Old cost")`,
			`root = Col([lead, cost])`,
		})
		updateOut := refineUpdateJSON(
			`$lead = "USD"`,
			`cost = Col([lead, Text($lead)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: updateOut},
			},
		}
		var canonApplied int
		orch := &Orchestrator{
			Runner:            runner,
			Req:               GenerateRequest{Text: "# Overview\n\nBody.\n", Mode: "update", Reason: UpdateRefine, Language: StatementLanguage, ReplaceIDs: []string{"cost"}},
			ViewPath:          viewPath,
			Model:             "fake-model",
			Now:               func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) },
			MaxRepairAttempts: 1,
			Observe: func(event string, _ any) {
				if event == "canonicalize.applied" {
					canonApplied++
				}
			},
		}
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("update Run failed: %v", err)
		}
		if canonApplied != 0 {
			t.Fatalf("expected 0 canonicalize mutations on valid update, got %d", canonApplied)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `Col([lead, Text($lead)])`) {
			t.Fatalf("written view corrupted base statement reference lead: %s", written)
		}
	})

	t.Run("validation_result_observation_sanitizes_and_truncates_secret_prose", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		secretProse := "TopSecretUserProse 秘密原文内容不应进入观察事件 " + strings.Repeat("confidential ", 30)
		turn1 := statementOutJSON(t, `root = Col([Text("ok")]) "`+secretProse+`"`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
			},
		}
		var observedErr string
		orch := newOrch(t, runner, 0, viewPath, func(event string, payload any) {
			if event == "validation.result" {
				if m, ok := payload.(map[string]any); ok {
					observedErr, _ = m["error"].(string)
				}
			}
		})
		if err := orch.Run(context.Background(), nil); err == nil {
			t.Fatalf("expected INVALID_SYNTAX error")
		}
		if observedErr == "" {
			t.Fatalf("expected non-empty sanitized error in validation.result observation")
		}
		for _, forbidden := range []string{"TopSecretUserProse", "秘密原文内容", "confidential"} {
			if strings.Contains(observedErr, forbidden) {
				t.Fatalf("validation.result leaked raw prose %q: %q", forbidden, observedErr)
			}
		}
		if len([]rune(observedErr)) > maxObserveErrorRunes+1 {
			t.Fatalf("validation.result error not truncated: %d runes (%q)", len([]rune(observedErr)), observedErr)
		}
	})

	t.Run("advisory_cosmetic_and_table_source_only_triggers_zero_repair_calls", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`card = Card([Title("Metric", "huge"), Text("23 ms", "xl", "success", "bold"), Badge("OK", "loud")], variant: "elevated")`,
			`row = Row([Icon("check", "huge"), Button("Open", @OpenUrl("https://example.com"), "filled", "info", "xl")], "wide", "middle", "evenly")`,
			`root = Col([card, row], "wide", "middle")`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: statementOutJSON(t, `root = Col([Text("ShouldNotRun")])`)},
			},
		}
		var repairEvents int
		var observedDegraded int
		orch := newOrch(t, runner, 1, viewPath, func(event string, payload any) {
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
			if event == "validation.result" {
				if m, ok := payload.(map[string]any); ok {
					if ds, ok := m["degraded"].([]DegradedProperty); ok {
						observedDegraded = len(ds)
					}
				}
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 1 {
			t.Fatalf("calls = %d, want 1 (zero repair calls for advisory-only diagnostics)", runner.calls)
		}
		if repairEvents != 0 {
			t.Fatalf("repairEvents = %d, want 0", repairEvents)
		}
		if observedDegraded == 0 {
			t.Fatalf("expected advisory diagnostics to remain recorded in validation.result telemetry")
		}
	})

	t.Run("blocking_diagnostic_triggers_repair_and_records_blocking_count_telemetry", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([navA, Text("Static")])`,
		)
		turn2 := statementOutJSON(t,
			`$section = "a"`,
			`navA = Button("A", @Set($section, "a"), $section == "a" ? "solid" : "outline")`,
			`root = Col([Text("Header", "xl"), navA, $section == "a" ? Text("Panel A") : Text("Panel B")])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
				{write: true, out: turn2},
				{write: true, out: statementOutJSON(t, `root = Col([Text("ShouldNotRunTurn3")])`)},
			},
		}
		var payloads []map[string]any
		orch := newOrch(t, runner, 2, viewPath, func(event string, payload any) {
			if strings.HasPrefix(event, "repair.") {
				if m, ok := payload.(map[string]any); ok {
					payloads = append(payloads, m)
				}
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 2 {
			t.Fatalf("calls = %d, want 2 (stop early once blockingDegradedCount == 0 even with advisory remaining)", runner.calls)
		}
		if len(payloads) != 2 {
			t.Fatalf("expected 2 repair events, got %+v", payloads)
		}
		if payloads[0]["blockingDegradedCount"] != 1 || payloads[1]["blockingDegradedCount"] != 0 || payloads[1]["degradedCount"] != 1 || payloads[1]["adopted"] != true {
			t.Fatalf("unexpected repair telemetry payloads: %+v", payloads)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), "Panel A") {
			t.Fatalf("expected Turn 2 (0 blocking, 1 advisory) to be adopted over Turn 1 (1 blocking), got: %s", written)
		}
	})

	t.Run("advisory_table_cell_source_only_triggers_zero_repair_calls", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1Raw, err := json.Marshal(map[string]any{
			"sources": map[string]any{"s1": map[string]any{"heading": "Doc", "occurrence": 1}},
			"a2ui": []map[string]any{{
				"version": TargetA2UIVersion,
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": []string{`root = Col([Table(["Item", "Value"], [["Cable", Source(["s1"], [Text("6,000")])]])])`},
				},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: string(turn1Raw)},
				{write: true, out: statementOutJSON(t, `root = Col([Text("ShouldNotRun")])`)},
			},
		}
		var repairEvents int
		orch := newOrch(t, runner, 1, viewPath, func(event string, _ any) {
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 1 || repairEvents != 0 {
			t.Fatalf("expected 1 call and 0 repair events for table-cell Source advisory, got calls=%d repairEvents=%d", runner.calls, repairEvents)
		}
	})

	t.Run("should_adopt_repair_respects_blocking_and_advisory_tie_breaks", func(t *testing.T) {
		blk := DegradedProperty{Statement: "nav", Component: "State", Property: "$tab", Message: "State $tab only styles controls."}
		adv1 := DegradedProperty{Statement: "a", Component: "Text", Property: "size", Message: `field "/size" expects one of ["xs", "sm", "md", "lg"] but got "xl"`}
		adv2 := DegradedProperty{Statement: "b", Component: "Badge", Property: "color", Message: `field "/color" expects one of ["neutral", "info", "success", "warning", "danger", "purple", "pink"] but got "loud"`}

		bestOneBlk := evaluatedCandidate{valid: true, report: CandidateReport{Degraded: []DegradedProperty{blk}}}
		candZeroBlkOneAdv := evaluatedCandidate{valid: true, report: CandidateReport{Degraded: []DegradedProperty{adv1}}}
		candOneBlkOneAdv := evaluatedCandidate{valid: true, report: CandidateReport{Degraded: []DegradedProperty{blk, adv1}}}
		bestOneBlkTwoAdv := evaluatedCandidate{valid: true, report: CandidateReport{Degraded: []DegradedProperty{blk, adv1, adv2}}}

		if !shouldAdoptRepair(bestOneBlk, candZeroBlkOneAdv) {
			t.Fatalf("must adopt candidate reducing blocking count even if advisory count rises")
		}
		if shouldAdoptRepair(bestOneBlk, candOneBlkOneAdv) {
			t.Fatalf("must reject candidate with equal blocking count and more advisory diagnostics")
		}
		if !shouldAdoptRepair(bestOneBlkTwoAdv, candOneBlkOneAdv) {
			t.Fatalf("must adopt candidate with equal blocking count and strictly fewer total degraded diagnostics")
		}
	})

	t.Run("canonicalizer_rescues_constant_fold_and_form_submit_with_zero_repair_calls", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1 := statementOutJSON(t,
			`$total = 60 * 5`,
			`$name = ""`,
			`$saved = false`,
			`form = Form([Input($name, "Name", rules: {required: true}), Button("Save", @Set($saved, true))])`,
			`root = Col([Text($total), form, Text($saved)])`,
		)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1},
			},
		}
		var repairEvents int
		orch := newOrch(t, runner, 1, viewPath, func(event string, _ any) {
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
		})
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if runner.calls != 1 || repairEvents != 0 {
			t.Fatalf("expected 1 turn and 0 repair events, got calls=%d repairEvents=%d", runner.calls, repairEvents)
		}
		written, err := os.ReadFile(viewPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(written), `$total = 300`) || !strings.Contains(string(written), `@Submit(@Set($saved, true))`) {
			t.Fatalf("expected folded constant and wrapped @Submit in committed view, got: %s", written)
		}
	})
}

func TestBlockingVsAdvisoryDegradedClassification(t *testing.T) {
	advisory := []DegradedProperty{
		{Statement: "tbl", Component: "Source", Property: "sources", Message: "A Source in a Table cell is drawn without its source footer, so this cell's provenance is not displayed."},
		{Statement: "c", Component: "Card", Property: "variant", Message: `field "/variant" expects one of ["outline", "soft"] but got "elevated"`},
		{Statement: "r", Component: "Row", Property: "justify", Message: `field "/justify" expects one of ["start", "center", "end", "between", "around", "evenly"] but got "left"`},
		{Statement: "r", Component: "Row", Property: "align", Message: `field "/align" expects one of ["start", "center", "end", "stretch", "baseline"] but got "middle"`},
		{Statement: "r", Component: "Row", Property: "gap", Message: `field "/gap" expects number but got string`},
		{Statement: "col", Component: "Col", Property: "gap", Message: `field "/gap" expects number but got string`},
		{Statement: "col", Component: "Col", Property: "align", Message: `field "/align" expects one of ["start", "center", "end", "stretch", "baseline"] but got "middle"`},
		{Statement: "bx", Component: "Box", Property: "radius", Message: `field "/radius" expects number but got boolean`},
		{Statement: "bx", Component: "Box", Property: "padding", Message: `field "/padding" expects number but got string`},
		{Statement: "bx", Component: "Box", Property: "gap", Message: `field "/gap" expects number but got string`},
		{Statement: "bt", Component: "Button", Property: "color", Message: `field "/color" expects one of ["primary", "danger", "success"] but got "info"`},
		{Statement: "bt", Component: "Button", Property: "variant", Message: `field "/variant" expects one of ["solid", "outline", "soft", "ghost"] but got "filled"`},
		{Statement: "bt", Component: "Button", Property: "size", Message: `field "/size" expects one of ["sm", "md", "lg"] but got "xl"`},
		{Statement: "tx", Component: "Text", Property: "size", Message: `field "/size" expects one of ["xs", "sm", "md", "lg"] but got "xl"`},
		{Statement: "tx", Component: "Text", Property: "weight", Message: `field "/weight" expects one of ["normal", "medium", "semibold"] but got "bold"`},
		{Statement: "ti", Component: "Title", Property: "size", Message: `field "/size" expects one of ["sm", "md", "lg", "xl", "2xl", "3xl"] but got "huge"`},
		{Statement: "bg", Component: "Badge", Property: "color", Message: `field "/color" expects one of ["neutral", "info", "success", "warning", "danger", "purple", "pink"] but got "loud"`},
		{Statement: "ic", Component: "Icon", Property: "size", Message: `field "/size" expects one of ["sm", "md", "lg", "xl"] but got "2xl"`},
	}
	for _, d := range advisory {
		if IsBlockingDegraded(d) {
			t.Errorf("expected advisory (false), got blocking (true): %+v", d)
		}
	}
	if got := BlockingDegraded(advisory); len(got) != 0 {
		t.Fatalf("BlockingDegraded(advisory) = %+v, want empty", got)
	}

	blocking := []DegradedProperty{
		{Statement: "calc", Component: "Runtime", Property: "corrupt_text", Message: "Rendered output contains invalid value (NaN)."},
		{Statement: "tab", Component: "Runtime", Property: "branch_error", Message: "Changing SegmentedControl triggered a runtime error."},
		{Statement: "btn", Component: "Runtime", Property: "action_error", Message: "Button action failed."},
		{Statement: "form", Component: "Runtime", Property: "unsafe_submit", Message: "@Submit allowed execution with empty required fields."},
		{Statement: "ctrl", Component: "Runtime", Property: "no_effect", Message: "Changing Select produced no visible content change."},
		{Statement: "pin", Component: "Action", Property: "toggle-notice-inversion", Message: "Action step hazard."},
		{Statement: "nav", Component: "State", Property: "$tab", Message: "State $tab only styles the controls that write it."},
		{Statement: "ref", Component: "Reference", Property: "missing", Message: "Identifier \"missing\" is used but never defined."},
		{Statement: "form", Component: "Form", Property: "rules", Message: "Form has 1 text input(s) with @Submit but no validation rules."},
		{Statement: "card", Component: "Card", Property: "orphan", Message: "Statement \"card\" defines a Card component that is never referenced from root."},
		{Statement: "root", Component: "Title", Property: "siz", Message: `unknown prop "siz" on Title (did you mean "size"?)`},
		{Statement: "root", Component: "Title", Property: "size", Message: `duplicate argument for prop "size" on Title`},
		{Statement: "root", Component: "Title", Property: "text", Message: `missing required field "/text"`},
		{Statement: "root", Component: "Title", Property: "", Message: `positional argument cannot appear after named argument in Title`},
		{Statement: "root", Component: "Sparkle", Property: "component", Message: `Unknown component "Sparkle"`},
		{Statement: "btn", Component: "Button", Property: "action", Message: `Button uses a conditional null action`},
		{Statement: "ib", Component: "IconButton", Property: "action", Message: `@ToAssistant is not available in a saved view`},
		{Statement: "pr", Component: "Pressable", Property: "action", Message: `@ToAssistant is not available in a saved view`},
		{Statement: "sl", Component: "Slider", Property: "value", Message: `Slider initial value is not reachable by step.`},
		{Statement: "sel", Component: "Select", Property: "value", Message: `Select value (number) matches a string option only as text.`},
		{Statement: "sel", Component: "Select", Property: "options", Message: `Select mixes number and string options.`},
		{Statement: "sc", Component: "SegmentedControl", Property: "value", Message: `SegmentedControl value mismatch.`},
		{Statement: "rg", Component: "RadioGroup", Property: "value", Message: `RadioGroup value mismatch.`},
		{Statement: "src", Component: "Source", Property: "sources", Message: `missing required field "/sources"`},
	}
	for _, d := range blocking {
		if !IsBlockingDegraded(d) {
			t.Errorf("expected blocking (true), got advisory (false): %+v", d)
		}
	}
	mixed := append(append([]DegradedProperty(nil), advisory...), blocking...)
	if got := BlockingDegraded(mixed); len(got) != len(blocking) {
		t.Fatalf("BlockingDegraded(mixed) returned %d items, want %d", len(got), len(blocking))
	}
}

func TestOrchestratorUpdateCommitsUntouchedLegacyControlDiagnosticWithoutRepair(t *testing.T) {
	viewPath := writeStatementBase(t, "Compare options", []string{
		`$n = 2`,
		`slider = Slider($n, 0, 10, 3)`,
		`lead = Source(["overview"], [Text("Old")])`,
		`root = Col([lead, slider])`,
	})
	savedBase, err := os.ReadFile(viewPath)
	if err != nil {
		t.Fatal(err)
	}
	baseReport, err := CheckCandidate(context.Background(), savedBase)
	if err != nil {
		t.Fatalf("legacy base view failed baseline validation: %v", err)
	}
	if len(BlockingDegraded(baseReport.Degraded)) == 0 {
		t.Fatalf("legacy base must carry a blocking Slider control diagnostic to make this test meaningful: %+v", baseReport.Degraded)
	}

	runner := &scriptedRunner{
		turns: []scriptedTurn{
			{write: true, out: refineUpdateJSON(`lead = Source(["overview"], [Text("Adjusted")])`)},
		},
	}
	repairEvents := 0
	orch := &Orchestrator{
		Runner:            runner,
		Req:               GenerateRequest{Text: "# Overview\n\nBody.\n", Mode: "update", Reason: UpdateRefine, Language: StatementLanguage, ReplaceIDs: []string{"lead"}},
		ViewPath:          viewPath,
		Model:             "fake-model",
		Now:               func() time.Time { return time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC) },
		MaxRepairAttempts: 2,
		Observe: func(event string, _ any) {
			if strings.HasPrefix(event, "repair.") {
				repairEvents++
			}
		},
	}
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatalf("update Run failed on untouched legacy control diagnostic: %v", err)
	}
	if runner.calls != 1 || repairEvents != 0 {
		t.Fatalf("calls = %d, repair events = %d; want 1 turn and 0 repair events", runner.calls, repairEvents)
	}
	written, err := os.ReadFile(viewPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), "Adjusted") {
		t.Fatalf("committed view missing updated statement: %s", written)
	}
}

func TestOrchestratorCustomValidateMetricsGuardBlocksStrippedRepair(t *testing.T) {
	t.Run("rejected_interactive_draft_reports_candidate_metrics", func(t *testing.T) {
		o := &Orchestrator{
			Now:               time.Now,
			MaxRepairAttempts: 1,
			Validate: func(_ context.Context, _ []byte) error {
				return errors.New("custom check rejected interactive draft")
			},
		}
		run := &orchestratorRun{orchestrator: o, validate: o.Validate}
		a2ui, err := json.Marshal([]any{map[string]any{
			"version": TargetA2UIVersion,
			"createSurface": map[string]any{
				"surfaceId": "view",
				"catalogId": StatementCatalogID,
				"components": []string{
					`$q = ""`, `$cat = "all"`, `$n = 1`,
					`root = Col([Input($q, "Query"), Select($cat, ["all", "work"]), Slider($n, 0, 10, 1)])`,
				},
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		_, report, valErr := run.assembleAndValidate(context.Background(), map[string]AgentSource{}, a2ui)
		if valErr == nil {
			t.Fatal("expected custom validation error")
		}
		if report.InteractiveCount != 3 {
			t.Fatalf("InteractiveCount = %d, want 3 even when custom Validate rejects", report.InteractiveCount)
		}
	})

	t.Run("run_refuses_stripped_zero_control_repair_candidate", func(t *testing.T) {
		viewPath := filepath.Join(t.TempDir(), "view.json")
		turn1Interactive := statementOutJSON(t,
			`$q = ""`,
			`$cat = "all"`,
			`$n = 1`,
			`root = Col([Input($q, "Query"), Select($cat, ["all", "work"]), Slider($n, 0, 10, 1), Text("InteractiveDraft")])`,
		)
		turn2Stripped := statementOutJSON(t, `root = Col([Text("StaticOnlyRepair")])`)
		runner := &scriptedRunner{
			turns: []scriptedTurn{
				{write: true, out: turn1Interactive},
				{write: true, out: turn2Stripped},
			},
		}
		var repairResult map[string]any
		orch := &Orchestrator{
			Runner:            runner,
			Req:               GenerateRequest{Text: "# Doc\n", Mode: "full", Language: StatementLanguage},
			ViewPath:          viewPath,
			Now:               func() time.Time { return time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC) },
			MaxRepairAttempts: 1,
			Validate: func(_ context.Context, content []byte) error {
				s := string(content)
				if strings.Contains(s, "Input") || strings.Contains(s, "Slider") {
					return errors.New("custom check rejected interactive draft")
				}
				return nil
			},
			Observe: func(event string, payload any) {
				if event == "repair.result" {
					repairResult, _ = payload.(map[string]any)
				}
			},
		}
		err := orch.Run(context.Background(), nil)
		if err == nil {
			t.Fatal("expected Run to return error when interactive draft is rejected and repair is stripped")
		}
		if runner.calls != 2 {
			t.Fatalf("runner.calls = %d, want 2", runner.calls)
		}
		if repairResult == nil || repairResult["ok"] != true || repairResult["adopted"] != false {
			t.Fatalf("repair.result = %+v, want ok=true adopted=false", repairResult)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("stripped repair candidate must not be committed to viewPath: %v", statErr)
		}
	})
}
