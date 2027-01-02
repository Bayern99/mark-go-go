package genui

import (
	"context"
	"errors"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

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
			raw := statementCandidate(t, "{}", tc.stmts)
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
			raw := statementCandidate(t, "{}", tc.stmts)
			if _, err := validateStatementCandidateContext(context.Background(), raw, nil); err != nil {
				t.Fatalf("expected valid candidate, got error: %v", err)
			}
		})
	}

	t.Run("plain-non-submit-malformed-actions-rejected-as-invalid-action-not-submit", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			"$a = \"\"",
			"root = Col([Button(\"B\", @Reset()), Button(\"C\", Action([@Set($a, \"ok\"), \"ignored\"]))])",
		})
		_, err := validateStatementCandidateContext(context.Background(), raw, nil)
		assertValidationCode(t, err, "INVALID_ACTION")
	})
}

func TestSubmitIntegritySharedControlsAndPartialUpdates(t *testing.T) {
	t.Run("shared-list-inline-control-in-and-out-of-form", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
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

}

func TestSubmitIntegritySharedListObjectDAGBounded(t *testing.T) {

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

		issues := collectSubmitIssues(nil, root)
		if len(issues) != 0 {
			t.Fatalf("expected 0 issues, got %#v", issues)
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

		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "outsideForm" {
			t.Fatalf("expected 1 issue on outsideForm, got %#v", issues)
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

		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "cyclicOwner" {
			t.Fatalf("expected 1 issue on cyclicOwner, got %#v", issues)
		}
	})
}
