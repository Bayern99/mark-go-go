package genui

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func buildStatementViewJSON(t *testing.T, batches ...[]string) []byte {
	t.Helper()
	var msgs []map[string]any
	for i, batch := range batches {
		if i == 0 {
			msgs = append(msgs, map[string]any{
				"version": "1.0",
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": batch,
				},
			})
		} else {
			msgs = append(msgs, map[string]any{
				"version": "1.0",
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			})
		}
	}
	raw, err := json.Marshal(map[string]any{
		"version":  StatementViewVersion,
		"language": StatementLanguage,
		"sources":  map[string]any{},
		"a2ui":     msgs,
	})
	if err != nil {
		t.Fatalf("marshal statement view: %v", err)
	}
	return raw
}

func assertValidationCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected validation error %s, got nil", want)
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError(%s), got %T: %v", want, err, err)
	}
	if ve.Code != want {
		t.Fatalf("expected error code %s, got %s (%s)", want, ve.Code, ve.Message)
	}
}

func TestSubmitIntegrityCandidateValidation(t *testing.T) {
	invalidCases := []struct {
		name  string
		stmts []string
	}{
		{
			name: "bad-set-target",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(@Set(\"a\", \"ok\")))])])",
			},
		},
		{
			name: "missing-set-arg",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(@Set($a)))])])",
			},
		},
		{
			name: "empty-reset",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(@Reset()))])])",
			},
		},
		{
			name: "half-valid-reset",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(@Reset($a, \"bad\")))])])",
			},
		},
		{
			name: "empty-action",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(Action([])))])])",
			},
		},
		{
			name: "mixed-action-string",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(Action([@Set($a, \"ok\"), \"bad\"])))])])",
			},
		},
		{
			name: "mixed-action-null",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(Action([@Set($a, \"ok\"), null])))])])",
			},
		},
		{
			name: "action-wrapping-submit-with-bad-sibling",
			stmts: []string{
				"$a = \"\"",
				"$b = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", Action([@Set(\"bad\", \"x\"), @Submit(@Set($b, \"ok\"))]))])])",
			},
		},
		{
			name: "action-non-array-wrapping-submit",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", Action(@Submit(@Set($a, \"ok\"))))])])",
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := buildStatementViewJSON(t, tc.stmts)
			_, err := validateStatementCandidateContext(context.Background(), raw, nil)
			assertValidationCode(t, err, "INVALID_SUBMIT")
		})
	}

	validCases := []struct {
		name  string
		stmts []string
	}{
		{
			name: "optional-empty-action-branch",
			stmts: []string{
				"$a = \"\"",
				"$b = \"\"",
				"$flag = false",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(Action([@Set($a, \"ok\"), $flag ? @Set($b, \"yes\") : Action([])])))])])",
			},
		},
		{
			name: "optional-null-branch",
			stmts: []string{
				"$a = \"\"",
				"$b = \"\"",
				"$flag = false",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit(Action([@Set($a, \"ok\"), $flag ? @Set($b, \"yes\") : null])))])])",
			},
		},
		{
			name: "top-level-optional-empty-action",
			stmts: []string{
				"$a = \"\"",
				"$flag = false",
				"root = Col([Form([Input($a, \"A\"), Button(\"Go\", @Submit($flag ? @Set($a, \"ok\") : Action([])))])])",
			},
		},
		{
			name: "plain-non-submit-empty-action-still-allowed",
			stmts: []string{
				"$a = \"\"",
				"root = Col([Button(\"A\", Action([]))])",
			},
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			raw := buildStatementViewJSON(t, tc.stmts)
			if _, err := validateStatementCandidateContext(context.Background(), raw, nil); err != nil {
				t.Fatalf("expected valid candidate, got error: %v", err)
			}
		})
	}

	t.Run("plain-non-submit-malformed-actions-rejected-as-invalid-action-not-submit", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			"$a = \"\"",
			"root = Col([Button(\"B\", @Reset()), Button(\"C\", Action([@Set($a, \"ok\"), \"ignored\"]))])",
		})
		_, err := validateStatementCandidateContext(context.Background(), raw, nil)
		assertValidationCode(t, err, "INVALID_ACTION")
	})
}

func TestSubmitIntegritySharedControlsAndPartialUpdates(t *testing.T) {
	t.Run("shared-named-control-in-and-out-of-form", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			"$a = \"\"",
			"btn = Button(\"Save\", @Submit(@Set($a, \"ok\")))",
			"secA = Form([Input($a, \"A\"), btn])",
			"secB = Col([btn])",
			"root = Col([secA, secB])",
		})
		_, err := validateStatementCandidateContext(context.Background(), raw, nil)
		assertValidationCode(t, err, "INVALID_SUBMIT")
	})

	t.Run("shared-list-inline-control-in-and-out-of-form", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			"$a = \"\"",
			"controls = [Button(\"Save\", @Submit(@Set($a, \"ok\")))] ",
			"secA = Form(controls)",
			"secB = Col(controls)",
			"root = Col([secA, secB])",
		})
		_, err := validateStatementCandidateContext(context.Background(), raw, nil)
		assertValidationCode(t, err, "INVALID_SUBMIT")
	})

	t.Run("shared-object-inline-control-in-and-out-of-form", func(t *testing.T) {
		btn := &openuilang.Element{Type: "Button", Props: openuilang.NewObject()}
		btn.Props.Set("action", &openuilang.ActionPlan{Submit: true})
		shared := openuilang.NewObject()
		shared.Set("child", btn)

		formProps := openuilang.NewObject()
		formProps.Set("body", shared)
		secA := &openuilang.Element{Type: "Form", StatementID: "secA", Props: formProps}

		colProps := openuilang.NewObject()
		colProps.Set("body", shared)
		secB := &openuilang.Element{Type: "Col", StatementID: "secB", Props: colProps}

		rootProps := openuilang.NewObject()
		rootProps.Set("children", []any{secA, secB})
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: rootProps}

		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "secB" {
			t.Fatalf("expected 1 issue on secB, got %#v", issues)
		}
	})

	t.Run("shared-list-partial-update-adds-second-out-of-form-owner", func(t *testing.T) {
		baseBatch := []string{
			"$a = \"\"",
			"controls = [Button(\"Save\", @Submit(@Set($a, \"ok\")))]",
			"secA = Col(controls)",
			"secB = Form(controls)",
			"root = Col([secA, secB])",
		}
		baseRaw := buildStatementViewJSON(t, baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"secB"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		updateBatch := []string{
			"secB = Col(controls)",
		}
		updatedRaw := buildStatementViewJSON(t, baseBatch, updateBatch)
		_, err = validateStatementCandidateContext(context.Background(), updatedRaw, base)
		assertValidationCode(t, err, "INVALID_SUBMIT")
	})

	t.Run("shared-control-partial-update-moves-outside-form", func(t *testing.T) {
		baseBatch := []string{
			"$a = \"\"",
			"btn = Button(\"Save\", @Submit(@Set($a, \"ok\")))",
			"secA = Form([Input($a, \"A\"), btn])",
			"secB = Col([Text(\"Notes\")])",
			"root = Col([secA, secB])",
		}
		baseRaw := buildStatementViewJSON(t, baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"secB"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		updatedRaw := buildStatementViewJSON(t, baseBatch, []string{"secB = Col([btn])"})
		_, err = validateStatementCandidateContext(context.Background(), updatedRaw, base)
		assertValidationCode(t, err, "INVALID_SUBMIT")
	})

	t.Run("partial-update-ignores-untouched-preexisting-submit-issue", func(t *testing.T) {
		baseBatch := []string{
			"$a = \"\"",
			"secA = Col([Button(\"Save\", @Submit(@Set($a, \"ok\")))])",
			"secB = Col([Text(\"Old\")])",
			"root = Col([secA, secB])",
		}
		baseRaw := buildStatementViewJSON(t, baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"secB"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		updatedRaw := buildStatementViewJSON(t, baseBatch, []string{"secB = Col([Text(\"New\")])"})
		if _, err := validateStatementCandidateContext(context.Background(), updatedRaw, base); err != nil {
			t.Fatalf("expected untouched pre-existing submit issue to be ignored, got %v", err)
		}
	})
}

func TestSubmitIntegritySharedListObjectDAGBounded(t *testing.T) {
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("Library: %v", err)
	}

	t.Run("shared-list-dag-without-submit-manual-root", func(t *testing.T) {
		cur := []any{"leaf"}
		for i := 0; i < 28; i++ {
			cur = []any{cur, cur}
		}
		obj := openuilang.NewObject()
		obj.Set("k", "v")
		for i := 0; i < 28; i++ {
			next := openuilang.NewObject()
			next.Set("a", obj)
			next.Set("b", obj)
			obj = next
		}
		props := openuilang.NewObject()
		props.Set("list", cur)
		props.Set("obj", obj)
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: props}

		done := make(chan []submitIssue, 1)
		go func() {
			done <- collectSubmitIssues(nil, root)
		}()
		select {
		case issues := <-done:
			if len(issues) != 0 {
				t.Fatalf("expected 0 issues, got %#v", issues)
			}
		case <-time.After(1 * time.Second):
			t.Fatalf("collectSubmitIssues timed out on shared list/object DAG")
		}
	})

	t.Run("check-submit-actions-fast-path-without-submit", func(t *testing.T) {
		batches := [][]string{{
			"root = Col([Text(\"No submits here\")])",
		}}
		prog := lib.Parse(batches[0][0])
		cur := []any{"leaf"}
		for i := 0; i < 28; i++ {
			cur = []any{cur, cur}
		}
		props := openuilang.NewObject()
		props.Set("data", cur)
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: props}

		done := make(chan error, 1)
		go func() {
			done <- checkSubmitActions(lib, batches, prog, root, nil)
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		case <-time.After(500 * time.Millisecond):
			t.Fatalf("checkSubmitActions timed out on view without submit")
		}
	})

	t.Run("shared-list-dag-containing-submit-in-and-out-of-form", func(t *testing.T) {
		btn := &openuilang.Element{
			Type:  "Button",
			Props: openuilang.NewObject(),
		}
		btn.Props.Set("action", &openuilang.ActionPlan{Submit: true})
		cur := []any{btn}
		for i := 0; i < 24; i++ {
			cur = []any{cur, cur}
		}
		formProps := openuilang.NewObject()
		formProps.Set("children", cur)
		formEl := &openuilang.Element{Type: "Form", StatementID: "insideForm", Props: formProps}

		colProps := openuilang.NewObject()
		colProps.Set("children", cur)
		colEl := &openuilang.Element{Type: "Col", StatementID: "outsideForm", Props: colProps}

		rootProps := openuilang.NewObject()
		rootProps.Set("children", []any{formEl, colEl})
		root := &openuilang.Element{Type: "Col", StatementID: "root", Props: rootProps}

		done := make(chan []submitIssue, 1)
		go func() {
			done <- collectSubmitIssues(nil, root)
		}()
		select {
		case issues := <-done:
			if len(issues) != 1 || issues[0].statement != "outsideForm" {
				t.Fatalf("expected 1 issue on outsideForm, got %#v", issues)
			}
		case <-time.After(1 * time.Second):
			t.Fatalf("collectSubmitIssues timed out on submit DAG")
		}
	})

	t.Run("shared-object-dag-with-submit-and-cycles", func(t *testing.T) {
		btn := &openuilang.Element{
			Type:  "Button",
			Props: openuilang.NewObject(),
		}
		btn.Props.Set("action", &openuilang.ActionPlan{Submit: true})
		leaf := openuilang.NewObject()
		leaf.Set("btn", btn)
		leaf.Set("self", leaf)
		cur := leaf
		for i := 0; i < 24; i++ {
			next := openuilang.NewObject()
			next.Set("a", cur)
			next.Set("b", cur)
			cur = next
		}
		rootProps := openuilang.NewObject()
		rootProps.Set("payload", cur)
		root := &openuilang.Element{Type: "Col", StatementID: "cyclicOwner", Props: rootProps}

		done := make(chan []submitIssue, 1)
		go func() {
			done <- collectSubmitIssues(nil, root)
		}()
		select {
		case issues := <-done:
			if len(issues) != 1 || issues[0].statement != "cyclicOwner" {
				t.Fatalf("expected 1 issue on cyclicOwner, got %#v", issues)
			}
		case <-time.After(1 * time.Second):
			t.Fatalf("collectSubmitIssues timed out on cyclic shared object DAG")
		}
	})
}
