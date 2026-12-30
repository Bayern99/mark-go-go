package genui

import (
	"context"
	"encoding/json"
	"errors"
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

func TestCheckStatementProgramAndRepairHelpers(t *testing.T) {
	t.Run("valid_program_with_wiring_diagnostic", func(t *testing.T) {
		report, err := CheckStatementProgram(context.Background(), "$section = \"a\"\nroot = Col([Button(\"A\", @Set($section, \"a\"), $section == \"a\" ? \"solid\" : \"outline\")])")
		if err != nil {
			t.Fatalf("CheckStatementProgram failed: %v", err)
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
		_, err := CheckStatementProgram(context.Background(), "$tags = [\"a\"]\nroot = Col([Button(\"Toggle\", @Toggle($tags, \"a\")), Text($tags)])")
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
		_, err := CheckStatementProgram(context.Background(), "card = Text(\"hello\"\nroot = Col([card])")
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
		orch.Timeout = 80 * time.Millisecond
		err := orch.Run(context.Background(), nil)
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
}
