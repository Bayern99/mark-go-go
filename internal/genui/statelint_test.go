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
)

func buildStatementCandidateJSON(t *testing.T, batches [][]string) []byte {
	t.Helper()
	if len(batches) == 0 {
		t.Fatal("need at least one batch")
	}
	msgs := make([]map[string]any, 0, len(batches))
	for i, batch := range batches {
		if i == 0 {
			msgs = append(msgs, map[string]any{
				"version": TargetA2UIVersion,
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": batch,
				},
			})
		} else {
			msgs = append(msgs, map[string]any{
				"version": TargetA2UIVersion,
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			})
		}
	}
	doc := map[string]any{
		"version":     StatementViewVersion,
		"language":    StatementLanguage,
		"generatedAt": "2026-01-01T00:00:00Z",
		"sources":     map[string]any{"s1": map[string]any{"heading": "Overview", "occurrence": 1}},
		"a2ui":        msgs,
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal candidate: %v", err)
	}
	return data
}

func TestCandidateStateLintValidAndHardRejection(t *testing.T) {
	valid := buildStatementCandidateJSON(t, [][]string{{
		"root = Col([summary, card])",
		"$price = 12.5",
		"$qty = 2",
		"$delta = - 3",
		"$label = \"Quote \\\"ok\\\" // # $fake = $price + 1\"",
		"$opts = {\n  // comment\n  active: true,\n  note: null,\n  tags: [\"a\", -1]\n}",
		"total = $price * $qty + $delta",
		"summary = Source([\"s1\"], [Text($label + \": \" + total)])",
		"card = Card([Slider($qty, 1, 10, 1, \"Qty\")])",
	}})
	if _, err := CheckCandidate(context.Background(), valid); err != nil {
		t.Fatalf("expected valid candidate to pass, got: %v", err)
	}

	largeWithOneBad := []string{
		"root = Col([s0, s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11, s12, s13, s14, s15, s16, s17, s18, s19, s20, s21, s22, s23, s24])",
		"$base = 10",
		"$frozen = $base * 2",
	}
	for i := 0; i < 25; i++ {
		largeWithOneBad = append(largeWithOneBad, fmt.Sprintf("s%d = Text(\"item %d\")", i, i))
	}
	invalid := buildStatementCandidateJSON(t, [][]string{largeWithOneBad})
	_, rawErr := validateStatementCandidate(invalid)
	var ve *ValidationError
	if !errors.As(rawErr, &ve) {
		t.Fatalf("expected *ValidationError, got %T: %v", rawErr, rawErr)
	}
	if ve.Code != "INVALID_STATE_DEFAULT" || ve.ComponentID != "$frozen" || ve.Path != "/a2ui/0/createSurface/components/2" {
		t.Fatalf("unexpected ValidationError fields: %+v", ve)
	}
	err := ValidateCandidate(context.Background(), invalid)
	if err == nil {
		t.Fatal("expected single frozen state declaration to fail even in a large view")
	}
	if !strings.Contains(err.Error(), "$frozen") || !strings.Contains(err.Error(), "frozen = ...") {
		t.Fatalf("expected error to locate $frozen and give fix direction, got: %v", err)
	}

	multiBad := buildStatementCandidateJSON(t, [][]string{{
		"root = Col([Text($x), Text($y)])",
		"$a = 1",
		"$x = $a + 1",
		"$y = @Sum([1, 2])",
	}})
	_, multiErr := validateStatementCandidate(multiBad)
	if multiErr == nil || !strings.Contains(multiErr.Error(), "$x") || !strings.Contains(multiErr.Error(), "$y") {
		t.Fatalf("expected multi-violation summary naming both $x and $y, got: %v", multiErr)
	}
}

func TestCandidateStateLintMultiBatchOverridesAndBypassPrevention(t *testing.T) {
	t.Run("direct check rejects untouched invalid from earlier batch", func(t *testing.T) {
		cand := buildStatementCandidateJSON(t, [][]string{
			{
				"root = Col([card])",
				"$a = 1",
				"$frozen = $a + 1",
				"card = Text($frozen)",
			},
			{
				"card = Text(\"updated\")",
			},
		})
		err := ValidateCandidate(context.Background(), cand)
		if err == nil {
			t.Fatal("expected direct ValidateCandidate to reject invalid state in batch 0")
		}
		if !strings.Contains(err.Error(), "$frozen") {
			t.Fatalf("expected error to mention $frozen, got: %v", err)
		}
	})

	t.Run("later batch literal override passes", func(t *testing.T) {
		cand := buildStatementCandidateJSON(t, [][]string{
			{
				"root = Col([card])",
				"$a = 1",
				"$frozen = $a + 1",
				"card = Text($frozen)",
			},
			{
				"$frozen = 2",
			},
		})
		if err := ValidateCandidate(context.Background(), cand); err != nil {
			t.Fatalf("expected later batch override to pass, got: %v", err)
		}
	})

	t.Run("later batch null deletion passes", func(t *testing.T) {
		cand := buildStatementCandidateJSON(t, [][]string{
			{
				"root = Col([card])",
				"$a = 1",
				"$frozen = $a + 1",
				"card = Text($a)",
			},
			{
				"$frozen = null",
			},
		})
		if err := ValidateCandidate(context.Background(), cand); err != nil {
			t.Fatalf("expected later batch null deletion to pass, got: %v", err)
		}
	})

	t.Run("later batch unsupported unary plus fails", func(t *testing.T) {
		cand := buildStatementCandidateJSON(t, [][]string{
			{
				"root = Col([card])",
				"$x = 1",
				"card = Text($x)",
			},
			{
				"$x = +5",
			},
		})
		_, rawErr := validateStatementCandidate(cand)
		var ve *ValidationError
		if !errors.As(rawErr, &ve) || ve.Path != "/a2ui/1/updateComponents/components/0" || ve.ComponentID != "$x" {
			t.Fatalf("expected ValidationError at updateComponents/components/0 for $x, got: %+v", rawErr)
		}
		if err := ValidateCandidate(context.Background(), cand); err == nil {
			t.Fatal("expected +5 in update batch to fail")
		}
	})

	t.Run("unclosed literal cannot bypass lint", func(t *testing.T) {
		cand := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([Text($x)])",
			"$x = [1, 2",
		}})
		if err := ValidateCandidate(context.Background(), cand); err == nil {
			t.Fatal("expected unclosed array literal to fail")
		}
	})

	t.Run("stored view with legacy expression still readable", func(t *testing.T) {
		legacy := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([Text($legacy)])",
			"$a = 1",
			"$legacy = $a + 1",
		}})
		if err := ValidateStoredView(legacy); err != nil {
			t.Fatalf("expected ValidateStoredView to accept legacy saved view, got: %v", err)
		}
	})
}

type scriptRunner struct {
	write func(dir string) error
}

func (r *scriptRunner) Probe(context.Context) (ProbeResult, error) {
	return ProbeResult{Status: AgentReady}, nil
}

func (r *scriptRunner) ListModels(context.Context) (ModelCatalog, error) {
	return ModelCatalog{}, nil
}

func (r *scriptRunner) ExecuteTurn(_ context.Context, turn Turn) (TurnResult, error) {
	if err := r.write(turn.Dir); err != nil {
		return TurnResult{}, err
	}
	return TurnResult{Model: "test-model", Reply: "done"}, nil
}

func (r *scriptRunner) Close() error { return nil }

func TestOrchestratorFullAndPartialUpdateStateLint(t *testing.T) {
	t.Run("full generation rejects frozen state even after streaming preview", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		outJSON := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"` + StatementCatalogID + `","components":["root = Col([card])","$a = 1","$frozen = $a + 1","card = Source([\"s1\"], [Text($frozen)])"]}}]}`
		previewSeen := make(chan struct{}, 1)
		orch := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				outPath := filepath.Join(workDir, "out.json")
				half := outJSON[:len(outJSON)-25]
				if err := os.WriteFile(outPath, []byte(half), 0o644); err != nil {
					return err
				}
				select {
				case <-previewSeen:
				case <-time.After(time.Second):
					return errors.New("timed out waiting for streaming preview")
				}
				return os.WriteFile(outPath, []byte(outJSON), 0o644)
			}},
			Req: GenerateRequest{
				Text:     "# Overview\nhello\n",
				Mode:     "full",
				Language: StatementLanguage,
			},
			ViewPath:        viewPath,
			PreviewInterval: 5 * time.Millisecond,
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
		if err == nil {
			t.Fatal("expected full generation with frozen state to fail")
		}
		var ge *GenError
		if !errors.As(err, &ge) || ge.Kind != FailInvalidOutput {
			t.Fatalf("expected FailInvalidOutput, got: %v", err)
		}
		if !strings.Contains(ge.Message, "$frozen") {
			t.Fatalf("expected error to name $frozen, got: %q", ge.Message)
		}
		if _, statErr := os.Stat(viewPath); !os.IsNotExist(statErr) {
			t.Fatalf("invalid view should not be saved; stat err=%v", statErr)
		}
	})

	t.Run("full regeneration with existing legacy file on disk still rejects frozen state", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		legacy := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([card])",
			"$a = 1",
			"$legacy = $a + 1",
			"card = Source([\"s1\"], [Text($legacy)])",
		}})
		if err := os.WriteFile(viewPath, legacy, 0o644); err != nil {
			t.Fatalf("write legacy: %v", err)
		}
		outJSON := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"` + StatementCatalogID + `","components":["root = Col([card])","$a = 1","$legacy = $a + 1","card = Source([\"s1\"], [Text($legacy)])"]}}]}`
		orch := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(outJSON), 0o644)
			}},
			Req: GenerateRequest{
				Text:     "# Overview\nhello\n",
				Mode:     "full",
				Language: StatementLanguage,
			},
			ViewPath: viewPath,
		}
		if err := orch.Run(context.Background(), nil); err == nil {
			t.Fatal("expected full regeneration to reject $legacy = $a + 1 without baseline exemption")
		}
	})

	t.Run("full generation accepts literal state and derived regular statement", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		outJSON := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"` + StatementCatalogID + `","components":["root = Col([card])","$a = 1","derived = $a + 1","card = Source([\"s1\"], [Text(derived)])"]}}]}`
		orch := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(outJSON), 0o644)
			}},
			Req: GenerateRequest{
				Text:     "# Overview\nhello\n",
				Mode:     "full",
				Language: StatementLanguage,
			},
			ViewPath: viewPath,
		}
		if err := orch.Run(context.Background(), nil); err != nil {
			t.Fatalf("expected full generation to succeed, got: %v", err)
		}
		if _, err := os.Stat(viewPath); err != nil {
			t.Fatalf("expected view file to be written: %v", err)
		}
	})

	t.Run("partial update allows untouched legacy state but rejects new invalid state", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		legacy := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([card])",
			"$a = 1",
			"$legacy = $a + 1",
			"card = Source([\"s1\"], [Text(\"old \" + $legacy)])",
		}})
		if err := os.WriteFile(viewPath, legacy, 0o644); err != nil {
			t.Fatalf("write legacy base: %v", err)
		}

		badUpdate := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$newBad = $a * 2","card = Source([\"s1\"], [Text($newBad)])"]}}]}`
		orchBad := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(badUpdate), 0o644)
			}},
			Req: GenerateRequest{
				Text:       "# Overview\nhello\n",
				Mode:       "update",
				Reason:     UpdateRefine,
				ReplaceIDs: []string{"card"},
				Language:   StatementLanguage,
			},
			ViewPath: viewPath,
		}
		err := orchBad.Run(context.Background(), nil)
		if err == nil {
			t.Fatal("expected partial update writing $newBad = $a * 2 to fail")
		}
		if !strings.Contains(err.Error(), "$newBad") {
			t.Fatalf("expected error to name $newBad, got: %v", err)
		}
		afterBad, _ := os.ReadFile(viewPath)
		if string(afterBad) != string(legacy) {
			t.Fatal("failed partial update must not overwrite existing view file")
		}

		goodUpdate := `{"sources":{"s1":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$newGood = -5","card = Source([\"s1\"], [Text(\"new \" + $legacy + $newGood)])"]}}]}`
		orchGood := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(goodUpdate), 0o644)
			}},
			Req: GenerateRequest{
				Text:       "# Overview\nhello\n",
				Mode:       "update",
				Reason:     UpdateRefine,
				ReplaceIDs: []string{"card"},
				Language:   StatementLanguage,
			},
			ViewPath: viewPath,
		}
		if err := orchGood.Run(context.Background(), nil); err != nil {
			t.Fatalf("expected partial update keeping untouched legacy state to succeed, got: %v", err)
		}
	})

	t.Run("partial update replacing legacy state must make it literal", func(t *testing.T) {
		dir := t.TempDir()
		viewPath := filepath.Join(dir, ".doc.md.genui.json")
		legacy := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([card])",
			"$a = 1",
			"$legacy = $a + 1",
			"card = Source([\"s1\"], [Text($legacy)])",
		}})
		if err := os.WriteFile(viewPath, legacy, 0o644); err != nil {
			t.Fatalf("write legacy base: %v", err)
		}

		stillBad := `{"sources":{},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$legacy = $a + 2"]}}]}`
		orchStillBad := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(stillBad), 0o644)
			}},
			Req: GenerateRequest{
				Text:       "# Overview\nhello\n",
				Mode:       "update",
				Reason:     UpdateRefresh,
				ReplaceIDs: []string{"$legacy"},
				Language:   StatementLanguage,
			},
			ViewPath: viewPath,
		}
		if err := orchStillBad.Run(context.Background(), nil); err == nil {
			t.Fatal("expected replacing $legacy with another expression to fail")
		}

		fixed := `{"sources":{},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$legacy = 42"]}}]}`
		orchFixed := &Orchestrator{
			Runner: &scriptRunner{write: func(workDir string) error {
				return os.WriteFile(filepath.Join(workDir, "out.json"), []byte(fixed), 0o644)
			}},
			Req: GenerateRequest{
				Text:       "# Overview\nhello\n",
				Mode:       "update",
				Reason:     UpdateRefresh,
				ReplaceIDs: []string{"$legacy"},
				Language:   StatementLanguage,
			},
			ViewPath: viewPath,
		}
		if err := orchFixed.Run(context.Background(), nil); err != nil {
			t.Fatalf("expected replacing $legacy with literal to succeed, got: %v", err)
		}
	})

	t.Run("base merge directly rejects invalid new state", func(t *testing.T) {
		legacy := buildStatementCandidateJSON(t, [][]string{{
			"root = Col([card])",
			"$a = 1",
			"$legacy = $a + 1",
			"card = Source([\"s1\"], [Text($legacy)])",
		}})
		base, err := baseViewFromText(string(legacy), []string{"card"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}
		badPatch := json.RawMessage(`[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["$derived = @Sum([1, 2])","card = Source([\"s1\"], [Text($derived)])"]}}]`)
		if _, _, err := base.Merge(badPatch, nil); err == nil {
			t.Fatal("expected BaseView.Merge to reject invalid state declaration in patch")
		}
	})
}
