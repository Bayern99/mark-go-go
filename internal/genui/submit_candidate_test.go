package genui_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

func statementViewJSON(t *testing.T, batches ...[]string) []byte {
	t.Helper()
	messages := make([]map[string]any, len(batches))
	for i, batch := range batches {
		if i == 0 {
			messages[i] = map[string]any{
				"version": "1.0",
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  genui.StatementCatalogID,
					"components": batch,
				},
			}
		} else {
			messages[i] = map[string]any{
				"version": "1.0",
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			}
		}
	}
	raw, err := json.Marshal(map[string]any{
		"version":  genui.StatementViewVersion,
		"language": genui.StatementLanguage,
		"sources":  map[string]any{},
		"a2ui":     messages,
	})
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	return raw
}

func TestLocalSubmitCandidateValidation(t *testing.T) {
	validCases := []struct {
		name       string
		statements []string
	}{
		{
			name: "submitSetInForm",
			statements: []string{
				`$name = ""`,
				`$saved = false`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])])`,
			},
		},
		{
			name: "submitCompoundInNestedCardAndPopover",
			statements: []string{
				`$name = ""`,
				`$saved = false`,
				`saveBtn = Button("Confirm", @Submit(Action([@Set($saved, true), @Reset($name)])))`,
				`root = Col([Form([Card([Input($name, "Name", null, null, {required: true}), Popover(Text("Submit"), [saveBtn])])])])`,
			},
		},
		{
			name: "legacyFormWithPlainSet",
			statements: []string{
				`$name = ""`,
				`$saved = false`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Set($saved, true))])])`,
			},
		},
		{
			name: "legacyFormWithResetAndToAssistantAndBare",
			statements: []string{
				`$name = ""`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Reset", @Reset($name)), Button("Send", @ToAssistant("go")), Button("Bare")])])`,
			},
		},
	}

	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			raw := statementViewJSON(t, tc.statements)
			if _, err := genui.CheckCandidate(context.Background(), raw); err != nil {
				t.Fatalf("expected valid candidate, got error: %v", err)
			}
		})
	}

	invalidCases := []struct {
		name       string
		statements []string
		wantSubstr string
	}{
		{
			name: "submitOutsideForm",
			statements: []string{
				`$name = ""`,
				`$saved = false`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true})]), Button("Save", @Submit(@Set($saved, true)))])`,
			},
			wantSubstr: "must be inside a Form",
		},
		{
			name: "mixedSubmitOutsideForm",
			statements: []string{
				`$a = 0`,
				`$b = 0`,
				`root = Col([Button("Save", Action([@Set($a, 1), @Submit(@Set($b, 2))]))])`,
			},
			wantSubstr: "must be inside a Form",
		},
		{
			name: "sharedButtonInsideAndOutsideForm",
			statements: []string{
				`$name = ""`,
				`$saved = false`,
				`saveBtn = Button("Save", @Submit(@Set($saved, true)))`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), saveBtn]), saveBtn])`,
			},
			wantSubstr: "must be inside a Form",
		},
		{
			name: "submitMissingArg",
			statements: []string{
				`$name = ""`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Submit())])])`,
			},
			wantSubstr: "@Submit",
		},
		{
			name: "submitStringArg",
			statements: []string{
				`$name = ""`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Submit("save"))])])`,
			},
			wantSubstr: "@Submit",
		},
		{
			name: "submitObjectArg",
			statements: []string{
				`$name = ""`,
				`root = Col([Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Submit({ok: true}))])])`,
			},
			wantSubstr: "@Submit",
		},
		{
			name: "submitExcessArgs",
			statements: []string{
				`$a = 0`,
				`$b = 0`,
				`root = Col([Form([Button("Save", @Submit(@Set($a, 1), @Set($b, 2)))])])`,
			},
			wantSubstr: "@Submit",
		},
		{
			name: "mixedWithInvalidSubmit",
			statements: []string{
				`$a = 0`,
				`$ok = false`,
				`root = Col([Form([Button("Save", Action([@Set($a, 1), @Submit($ok ? @Set($a, 2) : "bad")]))])])`,
			},
			wantSubstr: "@Submit",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			raw := statementViewJSON(t, tc.statements)
			err := genui.ValidateCandidate(context.Background(), raw)
			if err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
			var ge *genui.GenError
			if !errors.As(err, &ge) || ge.Kind != genui.FailInvalidOutput {
				t.Fatalf("expected FailInvalidOutput GenError, got %T %v", err, err)
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("expected error containing %q, got %q", tc.wantSubstr, err.Error())
			}
			if err := genui.ValidateStoredView(raw); err != nil {
				t.Fatalf("ValidateStoredView must still accept saved v3 view, got: %v", err)
			}
		})
	}
}

type stubRunner struct {
	out []byte
}

func (r stubRunner) Probe(context.Context) (genui.ProbeResult, error) {
	return genui.ProbeResult{Status: genui.AgentReady}, nil
}

func (r stubRunner) ListModels(context.Context) (genui.ModelCatalog, error) {
	return genui.ModelCatalog{}, nil
}

func (r stubRunner) ExecuteTurn(_ context.Context, turn genui.Turn) (genui.TurnResult, error) {
	if err := os.WriteFile(filepath.Join(turn.Dir, "out.json"), r.out, 0o644); err != nil {
		return genui.TurnResult{}, err
	}
	return genui.TurnResult{Model: "test", Reply: "ok"}, nil
}

func (r stubRunner) Close() error { return nil }

func updatePayloadJSON(t *testing.T, components []string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"sources": map[string]any{},
		"a2ui": []map[string]any{
			{
				"version": "1.0",
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": components,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal update: %v", err)
	}
	return raw
}

func TestLocalSubmitIncrementalUpdateValidation(t *testing.T) {
	dir := t.TempDir()
	viewPath := filepath.Join(dir, ".doc.md.genui.json")
	base := statementViewJSON(t, []string{
		`$name = ""`,
		`$saved = false`,
		`title = Title("Base", "lg")`,
		`legacyOut = Button("OldOut", @Submit(@Set($saved, true)))`,
		`form = Form([Input($name, "Name", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
		`root = Col([title, form, legacyOut])`,
	})
	if err := os.WriteFile(viewPath, base, 0o644); err != nil {
		t.Fatalf("write base view: %v", err)
	}

	orch := genui.Orchestrator{
		Runner:   stubRunner{out: updatePayloadJSON(t, []string{`title = Title("Updated", "lg")`})},
		ViewPath: viewPath,
		Req: genui.GenerateRequest{
			Mode:       "update",
			Reason:     genui.UpdateRefine,
			Language:   genui.StatementLanguage,
			ReplaceIDs: []string{"title"},
		},
	}
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatalf("unrelated update with untouched pre-existing unscoped submit should pass, got: %v", err)
	}

	orchBad := genui.Orchestrator{
		Runner:   stubRunner{out: updatePayloadJSON(t, []string{`title = Button("BadNew", @Submit(@Set($saved, true)))`})},
		ViewPath: viewPath,
		Req: genui.GenerateRequest{
			Mode:       "update",
			Reason:     genui.UpdateRefine,
			Language:   genui.StatementLanguage,
			ReplaceIDs: []string{"title"},
		},
	}
	err := orchBad.Run(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "must be inside a Form") {
		t.Fatalf("update introducing unscoped @Submit must fail, got: %v", err)
	}
}
