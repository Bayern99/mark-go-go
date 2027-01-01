package genui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func testStatementCandidate(t *testing.T, batches [][]string) []byte {
	t.Helper()
	msgs := make([]map[string]any, len(batches))
	for i, batch := range batches {
		if i == 0 {
			msgs[i] = map[string]any{
				"version": TargetA2UIVersion,
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": batch,
				},
			}
		} else {
			msgs[i] = map[string]any{
				"version": TargetA2UIVersion,
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			}
		}
	}
	data, err := json.Marshal(map[string]any{
		"version":     StatementViewVersion,
		"language":    StatementLanguage,
		"generatedAt": "2026-01-01T00:00:00Z",
		"sources":     map[string]any{"s1": map[string]any{"heading": "Overview", "occurrence": 1}},
		"a2ui":        msgs,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return data
}

func TestCandidateStateLintAndRuntimeWarnings(t *testing.T) {
	valid := testStatementCandidate(t, [][]string{{
		"root = Col([summary, card])",
		"$price = 12.5",
		"$qty = 2",
		"$delta = - 3",
		"$opts = {\n  // comment\n  active: true,\n  note: null,\n  tags: [\"a\", -1]\n}",
		"total = $price * $qty + $delta",
		"summary = Source([\"s1\"], [Text(\"Quote \\\"ok\\\" $fake = $price + 1: \" + total)])",
		"card = Card([Slider($qty, 1, 10, 1, \"Qty\")])",
	}})
	if _, err := CheckCandidate(context.Background(), valid); err != nil {
		t.Fatalf("valid candidate failed: %v", err)
	}

	large := []string{"root = Col([s0, s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11, s12, s13, s14, s15, s16, s17, s18, s19, s20])", "$base = 10", "$frozen = $base * 2"}
	for i := 0; i < 21; i++ {
		large = append(large, fmt.Sprintf("s%d = Text(\"item %d\")", i, i))
	}
	err := ValidateCandidate(context.Background(), testStatementCandidate(t, [][]string{large}))
	if err == nil || !strings.Contains(err.Error(), "/a2ui/0/createSurface/components/2") || !strings.Contains(err.Error(), "$frozen") || !strings.Contains(err.Error(), "frozen = ...") {
		t.Fatalf("expected located hard failure bypassing fault floor, got: %v", err)
	}

	manyBad := []string{"root = Col([Text($x0)])", "$a = 1"}
	for i := 0; i < 10; i++ {
		manyBad = append(manyBad, fmt.Sprintf("$x%d = $a + %d", i, i))
	}
	manyErr := ValidateCandidate(context.Background(), testStatementCandidate(t, [][]string{manyBad}))
	if manyErr == nil || !utf8.ValidString(manyErr.Error()) || !strings.Contains(manyErr.Error(), "+9 more:") || strings.Contains(manyErr.Error(), "$x5") {
		t.Fatalf("expected bounded multi-error summary, got: %v", manyErr)
	}

	directMulti := testStatementCandidate(t, [][]string{
		{"root = Col([card])", "$a = 1", "$frozen = $a + 1", "card = Text($frozen)"},
		{"card = Text(\"updated\")"},
	})
	if err := ValidateCandidate(context.Background(), directMulti); err == nil || !strings.Contains(err.Error(), "/a2ui/0/createSurface/components/2") {
		t.Fatalf("direct ValidateCandidate must reject untouched batch-0 invalid: %v", err)
	}
	if err := ValidateCandidate(context.Background(), testStatementCandidate(t, [][]string{
		{"root = Col([card])", "$a = 1", "$frozen = $a + 1", "card = Text($a)"},
		{"$frozen = null"},
	})); err != nil {
		t.Fatalf("null deletion override should pass: %v", err)
	}
	if err := ValidateCandidate(context.Background(), testStatementCandidate(t, [][]string{
		{"root = Col([Text($x)])", "$x = 1"},
		{"$x = +5"},
	})); err == nil || !strings.Contains(err.Error(), "/a2ui/1/updateComponents/components/0") {
		t.Fatalf("expected +5 in update batch to fail at batch 1: %v", err)
	}
	if err := ValidateCandidate(context.Background(), testStatementCandidate(t, [][]string{{"root = Col([Text($x)])", "$x = [1, 2"}})); err == nil {
		t.Fatal("expected unclosed array literal to fail")
	}

	legacy := testStatementCandidate(t, [][]string{{"root = Col([Text($legacy)])", "$a = 1", "$legacy = $a + 1"}})
	if err := ValidateStoredView(legacy); err != nil {
		t.Fatalf("ValidateStoredView must accept legacy view: %v", err)
	}

	if d, f := collectStatementProblems(nil, nil); d != nil || f != nil {
		t.Fatalf("expected nil slices on empty problems, got %+v / %+v", d, f)
	}
	degraded, faults := collectStatementProblems(
		[]openuilang.Error{
			{Source: "parser", Severity: "warning", StatementID: "fallback", Message: "no root fallback"},
			{Source: "parser", Degraded: true, StatementID: "card", Component: "Text", Path: "/size", Message: "bad size"},
		},
		[]openuilang.Error{
			{Source: "runtime", Severity: "warning", StatementID: "w1", Component: "Text", Path: "/content", Message: "warn 1"},
			{Source: "runtime", Severity: "warning", StatementID: "w2", Component: "Text", Path: "/content", Message: "warn 2"},
			{Source: "runtime", Severity: "warning", StatementID: "w1", Component: "Text", Path: "/content", Message: "warn 1"},
			{Source: "runtime", Severity: "warning", StatementID: "w3", Component: "Text", Path: "/content", Message: "warn 3"},
			{Source: "runtime", StatementID: "err1", Component: "Text", Message: "fatal runtime"},
			{Source: "runtime", StatementID: "err1", Component: "Text", Message: "duplicate fatal"},
		},
	)
	if len(degraded) != 4 || degraded[0].Statement != "card" || degraded[1].Statement != "w1" || degraded[2].Statement != "w2" || degraded[3].Statement != "w3" || len(faults) != 2 {
		t.Fatalf("collectStatementProblems: degraded=%+v faults=%+v", degraded, faults)
	}
}

type scriptRunner struct {
	write func(dir string) error
}

func (r *scriptRunner) Probe(context.Context) (ProbeResult, error) {
	return ProbeResult{Status: AgentReady}, nil
}
func (r *scriptRunner) ListModels(context.Context) (ModelCatalog, error) { return ModelCatalog{}, nil }
func (r *scriptRunner) Close() error                                     { return nil }
func (r *scriptRunner) ExecuteTurn(_ context.Context, t Turn) (TurnResult, error) {
	if err := r.write(t.Dir); err != nil {
		return TurnResult{}, err
	}
	return TurnResult{Model: "test-model", Reply: "done"}, nil
}

func TestOrchestratorStateLintAndCustomValidate(t *testing.T) {
	t.Run("full rejects frozen state after streaming preview and even with custom Validate", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		outJSON := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"` + StatementCatalogID + `","components":["root = Col([card])","$a = 1","$frozen = $a + 1","card = Source([\"s1\"], [Text($frozen)])"]}}]}`
		previewSeen := make(chan struct{}, 1)
		customCalled := false
		orch := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				outPath := filepath.Join(workDir, "out.json")
				if err := os.WriteFile(outPath, []byte(outJSON[:len(outJSON)-25]), 0o644); err != nil {
					return err
				}
				select {
				case <-previewSeen:
				case <-time.After(time.Second):
					return errors.New("preview timeout")
				}
				return os.WriteFile(outPath, []byte(outJSON), 0o644)
			}},
			Req:             GenerateRequest{Text: "# Overview\nhi\n", Mode: "full", Language: StatementLanguage},
			ViewPath:        viewPath,
			PreviewInterval: 5 * time.Millisecond,
			Validate: func(context.Context, []byte) error {
				customCalled = true
				return nil
			},
		}
		err := orch.Run(context.Background(), func(p GenerateProgress) error {
			if p.Preview != nil {
				select {
				case previewSeen <- struct{}{}:
				default:
				}
			}
			return nil
		})
		if !customCalled {
			t.Fatal("expected custom Validate to be invoked")
		}
		var ge *GenError
		if !errors.As(err, &ge) || ge.Kind != FailInvalidOutput || !strings.Contains(ge.Message, "$frozen") {
			t.Fatalf("expected FailInvalidOutput naming $frozen, got: %v", err)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("invalid view must not be saved: %v", statErr)
		}
	})

	t.Run("custom Validate retains non-statement view semantics", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".v2.md.genui.json")
		v2Out := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"` + CatalogID + `","components":[{"id":"root","component":"Text","text":"ok"}]}}]}`
		orch := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(v2Out), 0o644)
			}},
			Req:      GenerateRequest{Text: "# Overview\nhi\n", Mode: "full"},
			ViewPath: viewPath,
			Validate: func(context.Context, []byte) error { return nil },
		}
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("expected v2 view with custom Validate to succeed, got: %v", err)
		}
	})

	t.Run("partial update trusts identical prefix, rejects new invalid or tampered prefix", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		legacy := testStatementCandidate(t, [][]string{{
			"root = Col([card])",
			"$a = 1",
			"$legacy = $a + 1",
			"card = Source([\"s1\"], [Text(\"old \" + $legacy)])",
		}})
		if err := os.WriteFile(viewPath, legacy, 0o644); err != nil {
			t.Fatalf("write legacy: %v", err)
		}

		runUpdate := func(replaceIDs []string, reason, outJSON string) error {
			orch := &Orchestrator{
				Runner: &scriptRunner{write: func(workDir string) error {
					return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(outJSON), 0o644)
				}},
				Req:      GenerateRequest{Text: "# Overview\nhi\n", Mode: "update", Reason: reason, ReplaceIDs: replaceIDs, Language: StatementLanguage},
				ViewPath: viewPath,
			}
			return orch.Run(context.Background(), nil)
		}

		badNew := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$newBad = $a * 2","card = Source([\"s1\"], [Text($newBad)])"]}}]}`
		if err := runUpdate([]string{"card"}, UpdateRefine, badNew); err == nil || !strings.Contains(err.Error(), "$newBad") {
			t.Fatalf("expected new invalid state in update to fail: %v", err)
		}
		badReplaceLegacy := `{"sources":{},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$legacy = $a + 2"]}}]}`
		if err := runUpdate([]string{"$legacy"}, UpdateRefresh, badReplaceLegacy); err == nil {
			t.Fatal("expected replacing $legacy with expression to fail")
		}
		goodKeepLegacy := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$newGood = -5","card = Source([\"s1\"], [Text(\"new \" + $legacy + $newGood)])"]}}]}`
		if err := runUpdate([]string{"card"}, UpdateRefine, goodKeepLegacy); err != nil {
			t.Fatalf("expected partial update keeping untouched legacy to succeed: %v", err)
		}

		base, err := baseViewFromText(string(legacy), []string{"card"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}
		tampered := testStatementCandidate(t, [][]string{
			{"root = Col([card])", "$a = 1", "$injected = $a + 9", "card = Source([\"s1\"], [Text($injected)])"},
			{"card = Source([\"s1\"], [Text(\"new\")])"},
		})
		if _, err := validateStatementCandidateContext(context.Background(), tampered, base); err == nil || !strings.Contains(err.Error(), "$injected") {
			t.Fatalf("tampered historical prefix must not be exempted: %v", err)
		}
		badPatch := json.RawMessage(`[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$d = @Sum([1, 2])","card = Source([\"s1\"], [Text($d)])"]}}]`)
		if _, _, err := base.Merge(badPatch, nil); err == nil {
			t.Fatal("BaseView.Merge must reject invalid state in patch")
		}
	})
}
