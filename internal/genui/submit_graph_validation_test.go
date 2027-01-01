package genui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func makeTestElement(typ, stmtID string, props map[string]any) *openuilang.Element {
	obj := openuilang.NewObject()
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		obj.Set(k, props[k])
	}
	return &openuilang.Element{Type: typ, StatementID: stmtID, Props: obj}
}

func wrapDeepElements(depth int, leaf any) any {
	cur := leaf
	for i := 0; i < depth; i++ {
		cur = makeTestElement("Col", "", map[string]any{"children": []any{cur}})
	}
	return cur
}

func wrapDeepObjects(depth int, leaf any) any {
	cur := leaf
	for i := 0; i < depth; i++ {
		obj := openuilang.NewObject()
		obj.Set("next", cur)
		cur = obj
	}
	return cur
}

func wrapDeepSlices(depth int, leaf any) any {
	cur := leaf
	for i := 0; i < depth; i++ {
		cur = []any{cur}
	}
	return cur
}

func issueSignatures(issues []submitIssue) []string {
	out := make([]string, len(issues))
	for i, issue := range issues {
		out[i] = issue.statement + "|" + issue.message
	}
	slices.Sort(out)
	return out
}

func makeSubmitTestViewJSON(batches [][]string) []byte {
	a2ui := make([]map[string]any, len(batches))
	for i, batch := range batches {
		if i == 0 {
			a2ui[i] = map[string]any{
				"version": TargetA2UIVersion,
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": batch,
				},
			}
		} else {
			a2ui[i] = map[string]any{
				"version": TargetA2UIVersion,
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			}
		}
	}
	raw, err := json.Marshal(map[string]any{
		"version":  StatementViewVersion,
		"language": StatementLanguage,
		"sources":  map[string]any{},
		"a2ui":     a2ui,
	})
	if err != nil {
		panic(err)
	}
	return raw
}

func TestCollectSubmitIssuesDeepFirstSharedSubtreeOrderInvariant(t *testing.T) {
	plans := []struct {
		name    string
		plan    *openuilang.ActionPlan
		inForm  bool
		wantSub string
	}{
		{
			name:    "unwrapped_submit",
			plan:    &openuilang.ActionPlan{Submit: true},
			inForm:  false,
			wantSub: "must be inside a Form",
		},
		{
			name:    "invalid_submit_outside_form",
			plan:    &openuilang.ActionPlan{Submit: true, Invalid: true},
			inForm:  false,
			wantSub: "requires a valid action",
		},
		{
			name:    "invalid_submit_inside_form",
			plan:    &openuilang.ActionPlan{Submit: true, Invalid: true},
			inForm:  true,
			wantSub: "requires a valid action",
		},
	}

	makeShared := []struct {
		name  string
		build func(plan *openuilang.ActionPlan) any
	}{
		{
			name: "shared_slice",
			build: func(plan *openuilang.ActionPlan) any {
				return []any{makeTestElement("Button", "sharedLeaf", map[string]any{"action": plan})}
			},
		},
		{
			name: "shared_object",
			build: func(plan *openuilang.ActionPlan) any {
				obj := openuilang.NewObject()
				obj.Set("btn", makeTestElement("Button", "sharedLeaf", map[string]any{"action": plan}))
				return obj
			},
		},
		{
			name: "shared_element",
			build: func(plan *openuilang.ActionPlan) any {
				return makeTestElement("Col", "sharedLeaf", map[string]any{"action": plan})
			},
		},
	}

	wrappers := []struct {
		name string
		wrap func(any) any
	}{
		{name: "boundary_elements", wrap: func(v any) any { return wrapDeepElements(84, v) }},
		{name: "boundary_objects", wrap: func(v any) any { return wrapDeepObjects(252, v) }},
		{name: "boundary_slices", wrap: func(v any) any { return wrapDeepSlices(252, v) }},
		{name: "deep_elements", wrap: func(v any) any { return wrapDeepElements(120, v) }},
		{name: "deep_objects", wrap: func(v any) any { return wrapDeepObjects(300, v) }},
		{name: "deep_slices", wrap: func(v any) any { return wrapDeepSlices(300, v) }},
	}

	for _, p := range plans {
		for _, s := range makeShared {
			for _, w := range wrappers {
				name := p.name + "/" + s.name + "/" + w.name
				t.Run(name, func(t *testing.T) {
					shared := s.build(p.plan)
					deepBranch := w.wrap(shared)
					rootType := "Col"
					if p.inForm {
						rootType = "Form"
					}
					deepFirst := makeTestElement(rootType, "root", map[string]any{
						"children": []any{deepBranch, shared},
					})
					shallowFirst := makeTestElement(rootType, "root", map[string]any{
						"children": []any{shared, deepBranch},
					})
					deepOnly := makeTestElement(rootType, "root", map[string]any{
						"children": []any{deepBranch},
					})

					gotDeepFirst := collectSubmitIssues(nil, deepFirst)
					gotShallowFirst := collectSubmitIssues(nil, shallowFirst)
					gotDeepOnly := collectSubmitIssues(nil, deepOnly)

					if len(gotDeepFirst) == 0 {
						t.Fatalf("deep-first missed submit issue")
					}
					if !slices.Equal(issueSignatures(gotDeepFirst), issueSignatures(gotShallowFirst)) {
						t.Fatalf("order changed result: deep-first=%v shallow-first=%v", gotDeepFirst, gotShallowFirst)
					}
					if !slices.Equal(issueSignatures(gotDeepOnly), issueSignatures(gotShallowFirst)) {
						t.Fatalf("deep-only differed: deep-only=%v shallow-first=%v", gotDeepOnly, gotShallowFirst)
					}
					if !strings.Contains(gotDeepFirst[0].message, p.wantSub) {
						t.Fatalf("unexpected message %q, want substring %q", gotDeepFirst[0].message, p.wantSub)
					}
				})
			}
		}
	}
}

func TestCollectSubmitIssuesCyclesAndOrderInvariance(t *testing.T) {
	t.Run("clean_cycles_all_container_types", func(t *testing.T) {
		el := makeTestElement("Col", "cycEl", map[string]any{})
		obj := openuilang.NewObject()
		sl := make([]any, 2)
		el.Props.Set("obj", obj)
		obj.Set("sl", sl)
		obj.Set("self", obj)
		sl[0] = el
		sl[1] = sl
		root := makeTestElement("Col", "root", map[string]any{"children": []any{el, obj, sl}})
		if issues := collectSubmitIssues(nil, root); len(issues) != 0 {
			t.Fatalf("expected no issues for clean cycle, got %v", issues)
		}
	})

	t.Run("cycle_with_submit_entry_order_invariant", func(t *testing.T) {
		plan := &openuilang.ActionPlan{Submit: true}
		nodeA := openuilang.NewObject()
		nodeB := openuilang.NewObject()
		nodeA.Set("b", nodeB)
		nodeB.Set("a", nodeA)
		nodeA.Set("act", plan)

		rootAB := makeTestElement("Col", "root", map[string]any{
			"children": []any{
				makeTestElement("Col", "ownerA", map[string]any{"ref": nodeA}),
				makeTestElement("Col", "ownerB", map[string]any{"ref": nodeB}),
			},
		})
		rootBA := makeTestElement("Col", "root", map[string]any{
			"children": []any{
				makeTestElement("Col", "ownerB", map[string]any{"ref": nodeB}),
				makeTestElement("Col", "ownerA", map[string]any{"ref": nodeA}),
			},
		})

		gotAB := collectSubmitIssues(nil, rootAB)
		gotBA := collectSubmitIssues(nil, rootBA)
		if len(gotAB) != 2 {
			t.Fatalf("expected 2 owner issues, got %v", gotAB)
		}
		if !slices.Equal(issueSignatures(gotAB), issueSignatures(gotBA)) {
			t.Fatalf("cycle entry order changed result: AB=%v BA=%v", gotAB, gotBA)
		}
	})

	t.Run("cycle_crossing_form_boundary_order_invariant", func(t *testing.T) {
		shared := openuilang.NewObject()
		form := makeTestElement("Form", "f1", map[string]any{"shared": shared})
		shared.Set("back", form)
		shared.Set("act", &openuilang.ActionPlan{Submit: true})

		outside := makeTestElement("Col", "outside", map[string]any{"shared": shared})
		formFirst := makeTestElement("Col", "root", map[string]any{"children": []any{form, outside}})
		outsideFirst := makeTestElement("Col", "root", map[string]any{"children": []any{outside, form}})

		got1 := collectSubmitIssues(nil, formFirst)
		got2 := collectSubmitIssues(nil, outsideFirst)
		if len(got1) != 1 || got1[0].statement != "outside" {
			t.Fatalf("expected single issue on outside, got %v", got1)
		}
		if !slices.Equal(issueSignatures(got1), issueSignatures(got2)) {
			t.Fatalf("order changed cross-form cycle result: %v vs %v", got1, got2)
		}
	})

	t.Run("cycle_incomplete_cache_poisoning_cross_form", func(t *testing.T) {
		nodeA := openuilang.NewObject()
		nodeB := openuilang.NewObject()
		wrapperQ := openuilang.NewObject()
		nodeA.Set("b", nodeB)
		nodeA.Set("act", &openuilang.ActionPlan{Submit: true})
		nodeB.Set("a", nodeA)
		wrapperQ.Set("b", nodeB)

		form := makeTestElement("Form", "f1", map[string]any{"children": []any{nodeA, wrapperQ}})
		outside := makeTestElement("Col", "outside", map[string]any{"ref": wrapperQ})

		formFirst := makeTestElement("Col", "root", map[string]any{"children": []any{form, outside}})
		outsideFirst := makeTestElement("Col", "root", map[string]any{"children": []any{outside, form}})

		got1 := collectSubmitIssues(nil, formFirst)
		got2 := collectSubmitIssues(nil, outsideFirst)
		if len(got1) != 1 || got1[0].statement != "outside" {
			t.Fatalf("form-first missed unwrapped submit via cycle: got %v", got1)
		}
		if !slices.Equal(issueSignatures(got1), issueSignatures(got2)) {
			t.Fatalf("order changed result: formFirst=%v outsideFirst=%v", got1, got2)
		}
	})
}

func TestCollectSubmitIssuesSharedCrossFormAndOwnerAttribution(t *testing.T) {
	t.Run("shared_object_inside_and_outside_form", func(t *testing.T) {
		shared := openuilang.NewObject()
		shared.Set("act", &openuilang.ActionPlan{Submit: true})
		inForm := makeTestElement("Form", "f1", map[string]any{"box": shared})
		outForm := makeTestElement("Col", "outsideBox", map[string]any{"box": shared})

		r1 := makeTestElement("Col", "root", map[string]any{"children": []any{inForm, outForm}})
		r2 := makeTestElement("Col", "root", map[string]any{"children": []any{outForm, inForm}})

		got1 := collectSubmitIssues(nil, r1)
		got2 := collectSubmitIssues(nil, r2)
		if len(got1) != 1 || got1[0].statement != "outsideBox" {
			t.Fatalf("expected outsideBox issue, got %v", got1)
		}
		if !slices.Equal(issueSignatures(got1), issueSignatures(got2)) {
			t.Fatalf("order changed result: %v vs %v", got1, got2)
		}
	})

	t.Run("shared_anonymous_form_with_invalid_submit_preserves_owners", func(t *testing.T) {
		anonForm := makeTestElement("Form", "", map[string]any{
			"children": []any{
				makeTestElement("Button", "", map[string]any{
					"action": &openuilang.ActionPlan{Submit: true, Invalid: true},
				}),
			},
		})
		root := makeTestElement("Col", "root", map[string]any{
			"children": []any{
				makeTestElement("Col", "cardA", map[string]any{"children": []any{anonForm}}),
				makeTestElement("Col", "cardB", map[string]any{"children": []any{anonForm}}),
			},
		})
		issues := collectSubmitIssues(nil, root)
		stmts := make([]string, len(issues))
		for i, issue := range issues {
			stmts[i] = issue.statement
		}
		slices.Sort(stmts)
		if !slices.Equal(stmts, []string{"cardA", "cardB"}) {
			t.Fatalf("expected issues for cardA and cardB, got %v", issues)
		}
	})

	t.Run("shared_named_button_across_many_owners_collapses_work", func(t *testing.T) {
		namedBtn := makeTestElement("Button", "sharedBtn", map[string]any{
			"action": &openuilang.ActionPlan{Submit: true},
		})
		chain := any(namedBtn)
		for i := 0; i < 600; i++ {
			obj := openuilang.NewObject()
			obj.Set("next", chain)
			chain = obj
		}
		owners := make([]any, 600)
		for i := range owners {
			owners[i] = makeTestElement("Col", fmt.Sprintf("owner_%d", i), map[string]any{"ref": chain})
		}
		root := makeTestElement("Col", "root", map[string]any{"children": owners})
		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "sharedBtn" {
			t.Fatalf("expected single sharedBtn issue, got %v", issues)
		}
	})

	t.Run("shared_container_with_many_clean_siblings_across_owners", func(t *testing.T) {
		items := make([]any, 1000)
		for i := 0; i < 999; i++ {
			items[i] = makeTestElement("Text", "", map[string]any{"text": "clean"})
		}
		items[999] = makeTestElement("Button", "", map[string]any{
			"action": &openuilang.ActionPlan{Submit: true},
		})
		owners := make([]any, 300)
		for i := range owners {
			owners[i] = makeTestElement("Col", fmt.Sprintf("owner_%d", i), map[string]any{"children": items})
		}
		root := makeTestElement("Col", "root", map[string]any{"children": owners})
		issues := collectSubmitIssues(nil, root)
		if len(issues) != 300 {
			t.Fatalf("expected 300 distinct owner issues without hitting budget, got %d", len(issues))
		}
		for _, issue := range issues {
			if issue.budgetExceeded {
				t.Fatalf("unexpected budgetExceeded issue: %v", issue)
			}
		}
	})

	t.Run("overlapping_subslices_same_backing_array_not_aliased", func(t *testing.T) {
		backing := []any{
			makeTestElement("Text", "ok", map[string]any{"text": "safe"}),
			makeTestElement("Button", "tailBtn", map[string]any{"action": &openuilang.ActionPlan{Submit: true}}),
		}
		prefix := backing[:1]
		full := backing[:2]
		root := makeTestElement("Col", "root", map[string]any{"children": []any{prefix, full}})
		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "tailBtn" {
			t.Fatalf("expected tailBtn issue on full subslice, got %v", issues)
		}
	})

	t.Run("shared_props_across_form_and_nonform_element", func(t *testing.T) {
		sharedProps := openuilang.NewObject()
		sharedProps.Set("action", &openuilang.ActionPlan{Submit: true})
		form := &openuilang.Element{Type: "Form", StatementID: "f1", Props: sharedProps}
		box := &openuilang.Element{Type: "Col", StatementID: "b1", Props: sharedProps}

		r1 := makeTestElement("Col", "root", map[string]any{"children": []any{form, box}})
		r2 := makeTestElement("Col", "root", map[string]any{"children": []any{box, form}})
		got1 := collectSubmitIssues(nil, r1)
		got2 := collectSubmitIssues(nil, r2)
		if len(got1) != 1 || got1[0].statement != "b1" {
			t.Fatalf("expected single b1 issue, got %v", got1)
		}
		if !slices.Equal(issueSignatures(got1), issueSignatures(got2)) {
			t.Fatalf("order changed result: %v vs %v", got1, got2)
		}
	})
}

func TestCollectSubmitIssuesExponentialDAGNoBlowup(t *testing.T) {
	buildDAG := func(levels int, leaf any) any {
		cur := leaf
		for i := 0; i < levels; i++ {
			cur = []any{cur, cur}
		}
		return cur
	}

	t.Run("clean_dag", func(t *testing.T) {
		root := makeTestElement("Col", "root", map[string]any{
			"children": buildDAG(40, makeTestElement("Text", "leaf", map[string]any{"text": "ok"})),
		})
		if issues := collectSubmitIssues(nil, root); len(issues) != 0 {
			t.Fatalf("expected no issues, got %v", issues)
		}
	})

	t.Run("valid_submit_inside_form_dag", func(t *testing.T) {
		btn := makeTestElement("Button", "okBtn", map[string]any{
			"action": &openuilang.ActionPlan{Submit: true},
		})
		root := makeTestElement("Form", "root", map[string]any{
			"children": buildDAG(40, btn),
		})
		if issues := collectSubmitIssues(nil, root); len(issues) != 0 {
			t.Fatalf("expected no issues, got %v", issues)
		}
	})

	t.Run("unwrapped_submit_in_dag", func(t *testing.T) {
		btn := makeTestElement("Button", "badBtn", map[string]any{
			"action": &openuilang.ActionPlan{Submit: true},
		})
		root := makeTestElement("Col", "root", map[string]any{
			"children": buildDAG(40, btn),
		})
		issues := collectSubmitIssues(nil, root)
		if len(issues) != 1 || issues[0].statement != "badBtn" {
			t.Fatalf("expected badBtn issue, got %v", issues)
		}
	})
}

func TestCollectSubmitIssuesOversizedGraphFailsClosedBounded(t *testing.T) {
	t.Run("oversized_graph_phase1", func(t *testing.T) {
		items := make([]any, 250_000)
		root := makeTestElement("Col", "root", map[string]any{"children": items})
		issues := collectSubmitIssues(nil, root)
		if len(issues) == 0 {
			t.Fatalf("expected budget-exceeded issue rather than silent pass")
		}
	})

	t.Run("oversized_owner_state_explosion_phase2", func(t *testing.T) {
		chain := any(&openuilang.ActionPlan{Submit: true})
		for i := 0; i < 600; i++ {
			obj := openuilang.NewObject()
			obj.Set("next", chain)
			chain = obj
		}
		owners := make([]any, 600)
		for i := range owners {
			owners[i] = makeTestElement("Col", fmt.Sprintf("owner_%d", i), map[string]any{"ref": chain})
		}
		root := makeTestElement("Col", "root", map[string]any{"children": owners})
		issues := collectSubmitIssues(nil, root)
		if len(issues) == 0 {
			t.Fatalf("expected issues on state explosion")
		}
		hasBudget := false
		for _, issue := range issues {
			if strings.Contains(issue.message, "budget") {
				hasBudget = true
				break
			}
		}
		if !hasBudget {
			t.Fatalf("expected explicit budget issue when phase2 overflows, got %d issues (last=%v)", len(issues), issues[len(issues)-1])
		}
	})

	t.Run("oversized_graph_not_suppressed_by_incremental_base", func(t *testing.T) {
		lib, err := genuikit.Library()
		if err != nil {
			t.Fatalf("Library: %v", err)
		}
		baseBatch := []string{
			`$x = 0`,
			`btn = Button("Save", @Submit(@Set($x, 1)))`,
			`root = Form([btn])`,
		}
		baseRaw := makeSubmitTestViewJSON([][]string{baseBatch})
		base, err := baseViewFromText(string(baseRaw), []string{"btn"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}
		items := make([]any, 250_000)
		root := makeTestElement("Col", "root", map[string]any{"children": items})
		batches := [][]string{
			baseBatch,
			{`btn = Button("Save", @Submit(@Set($x, 2)))`},
		}
		err = checkSubmitActions(lib, batches, nil, root, base)
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Code != "INVALID_SUBMIT" {
			t.Fatalf("expected INVALID_SUBMIT on oversized incremental check, got %v", err)
		}
	})

	t.Run("program_submit_error_suppresses_duplicate_generic_invalid_only_for_same_stmt", func(t *testing.T) {
		program := &openuilang.Program{
			Errors: []openuilang.Error{
				{Component: "Submit", StatementID: "s1", Message: "missing action"},
			},
		}
		sharedInvalid := openuilang.NewObject()
		sharedInvalid.Set("act", &openuilang.ActionPlan{Submit: true, Invalid: true})
		root := makeTestElement("Form", "root", map[string]any{
			"children": []any{
				makeTestElement("Col", "s1", map[string]any{"ref": sharedInvalid}),
				makeTestElement("Col", "s2", map[string]any{"ref": sharedInvalid}),
			},
		})
		issues := collectSubmitIssues(program, root)
		if len(issues) != 2 {
			t.Fatalf("expected 2 issues (specific s1 + generic s2), got %v", issues)
		}
		if issues[0].statement != "s1" || !strings.Contains(issues[0].message, "missing action") {
			t.Fatalf("unexpected s1 issue: %v", issues[0])
		}
		if issues[1].statement != "s2" || !strings.Contains(issues[1].message, "requires a valid action") {
			t.Fatalf("unexpected s2 issue: %v", issues[1])
		}
	})
}

func TestBatchesMayHaveSubmitNoSubmitCompatibility(t *testing.T) {
	cases := []struct {
		name  string
		stmts []string
		want  bool
	}{
		{
			name:  "plain_text_no_submit",
			stmts: []string{`root = Col([Text("Hello")])`},
			want:  false,
		},
		{
			name:  "button_label_submit_string_only",
			stmts: []string{`root = Col([Button("Submit", @Set($x, 1))])`},
			want:  false,
		},
		{
			name:  "comment_mentions_submit",
			stmts: []string{"root = Col([Text(\"ok\")]) // @Submit(@Set($x, 1))"},
			want:  false,
		},
		{
			name:  "identifier_prefix_submit",
			stmts: []string{`SubmitCard = Col([Text("hi")])`, `root = SubmitCard`},
			want:  false,
		},
		{
			name:  "submit_identifier_divided",
			stmts: []string{`x = Submit / 2`},
			want:  false,
		},
		{
			name:  "state_var_named_submit",
			stmts: []string{`$Submit = 1`, `root = Text($Submit)`},
			want:  false,
		},
		{
			name:  "member_access_named_submit",
			stmts: []string{`root = Text(obj.Submit(1))`},
			want:  false,
		},
		{
			name:  "fenced_openui_js_ignored",
			stmts: []string{"```openui-js\nroot = @Submit(@Set($x, 1))\n```"},
			want:  false,
		},
		{
			name:  "url_comment_like_string_before_submit_call",
			stmts: []string{`root = Col([Text("https://example.com/#frag"), Button("Go", @Submit(@Set($x, 1)))])`},
			want:  true,
		},
		{
			name:  "skipped_char_before_submit_call",
			stmts: []string{`root = Col([Button("Go", ; @Submit(@Set($x, 1)))])`},
			want:  true,
		},
		{
			name:  "multiline_ternary_submit_call",
			stmts: []string{"root = $ok\n  ? Form([Button(\"Go\", @Submit(@Set($x, 1)))])\n  : Col([Text(\"no\")])"},
			want:  true,
		},
		{
			name:  "at_submit_call",
			stmts: []string{`root = Col([Button("Go", @Submit(@Set($x, 1)))])`},
			want:  true,
		},
		{
			name:  "bare_submit_call",
			stmts: []string{`root = Col([Button("Go", Submit(@Set($x, 1)))])`},
			want:  true,
		},
		{
			name:  "at_submit_with_space_and_comment",
			stmts: []string{"root = Col([Button(\"Go\", @Submit # note\n (@Set($x, 1)))])"},
			want:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := batchesMayHaveSubmit([][]string{tc.stmts}, nil); got != tc.want {
				t.Fatalf("batchesMayHaveSubmit(%v) = %v, want %v", tc.stmts, got, tc.want)
			}
		})
	}

	t.Run("oversized_graph_without_submit_call_remains_compatible", func(t *testing.T) {
		lib, err := genuikit.Library()
		if err != nil {
			t.Fatalf("Library: %v", err)
		}
		items := make([]any, 250_000)
		root := makeTestElement("Col", "root", map[string]any{"children": items})
		batches := [][]string{{`root = Col([Button("Submit", @Set($x, 1))])`}}
		if err := checkSubmitActions(lib, batches, nil, root, nil); err != nil {
			t.Fatalf("expected no error when batches have no Submit call, got %v", err)
		}
	})

	t.Run("incremental_batch_deleting_submit_stays_compatible", func(t *testing.T) {
		batches := [][]string{
			{
				`$x = 0`,
				`oldBtn = Button("Go", @Submit(@Set($x, 1)))`,
				`root = Form([oldBtn])`,
			},
			{
				`oldBtn = null`,
				`root = Col([Text("done")])`,
			},
		}
		if batchesMayHaveSubmit(batches, nil) {
			t.Fatalf("expected false once incremental batch removes @Submit statement")
		}
	})

	t.Run("openuilang_has_call_general_queries", func(t *testing.T) {
		if openuilang.HasCall(`root = Text(Sum(xs))`, "Sum") {
			t.Fatalf("bare builtin Sum should not count as call")
		}
		if !openuilang.HasCall(`root = Text(@Sum(xs))`, "Sum") {
			t.Fatalf("@Sum call should match")
		}
		if !openuilang.HasCall(`root = Button("Go", Action([@Set($x, 1)]))`, "Action") {
			t.Fatalf("bare Action call should match")
		}
		if openuilang.HasCall(`root = Text("hi")`, "") {
			t.Fatalf("empty name should not match")
		}
	})
}

func TestValidateStatementCandidateSubmitDeepAndIncremental(t *testing.T) {
	t.Run("deep_chain_shared_submit_statement_order_invariant", func(t *testing.T) {
		buildBatches := func(chainLen int, mode string) [][]string {
			stmts := []string{
				`$x = 0`,
				`leaf = Button("Save", @Submit(@Set($x, 1)))`,
				`n0 = Col([leaf])`,
			}
			for i := 1; i <= chainLen; i++ {
				stmts = append(stmts, fmt.Sprintf("n%d = Col([n%d])", i, i-1))
			}
			top := fmt.Sprintf("n%d", chainLen)
			switch mode {
			case "deep_first":
				stmts = append(stmts, fmt.Sprintf("root = Col([%s, leaf])", top))
			case "shallow_first":
				stmts = append(stmts, fmt.Sprintf("root = Col([leaf, %s])", top))
			case "deep_only":
				stmts = append(stmts, fmt.Sprintf("root = Col([%s])", top))
			}
			return [][]string{stmts}
		}

		for _, chainLen := range []int{83, 95} {
			for _, mode := range []string{"deep_first", "shallow_first", "deep_only"} {
				raw := makeSubmitTestViewJSON(buildBatches(chainLen, mode))
				_, err := validateStatementCandidateContext(context.Background(), raw, nil)
				var valErr *ValidationError
				if !errors.As(err, &valErr) || valErr.Code != "INVALID_SUBMIT" {
					t.Fatalf("chainLen=%d mode=%s: expected INVALID_SUBMIT, got %v", chainLen, mode, err)
				}
			}
		}
	})

	t.Run("incremental_update_preserves_untouched_and_catches_new_owner", func(t *testing.T) {
		baseBatch := []string{
			`$x = 0`,
			`shared = [Button("Save", @Submit(@Set($x, 1)))]`,
			`oldBox = Col(shared)`,
			`title = Text("v1")`,
			`root = Col([title, oldBox])`,
		}
		baseRaw := makeSubmitTestViewJSON([][]string{baseBatch})
		base, err := baseViewFromText(string(baseRaw), []string{"title"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}

		okUpdate := makeSubmitTestViewJSON([][]string{
			baseBatch,
			{`title = Text("v2")`},
		})
		if _, err := validateStatementCandidateContext(context.Background(), okUpdate, base); err != nil {
			t.Fatalf("expected untouched pre-existing issue to be tolerated, got %v", err)
		}

		badBase, err := baseViewFromText(string(baseRaw), []string{"root"})
		if err != nil {
			t.Fatalf("baseViewFromText(root): %v", err)
		}
		badUpdate := makeSubmitTestViewJSON([][]string{
			baseBatch,
			{
				`newBox = Col(shared)`,
				`root = Col([title, oldBox, newBox])`,
			},
		})
		_, err = validateStatementCandidateContext(context.Background(), badUpdate, badBase)
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Code != "INVALID_SUBMIT" {
			t.Fatalf("expected INVALID_SUBMIT for newly added owner of shared submit, got %v", err)
		}
	})

	t.Run("incremental_update_moving_shared_submit_outside_form_rejected", func(t *testing.T) {
		baseBatch := []string{
			`$x = 0`,
			`btn = Button("Save", @Submit(@Set($x, 1)))`,
			`formBox = Form([btn])`,
			`root = Col([formBox])`,
		}
		baseRaw := makeSubmitTestViewJSON([][]string{baseBatch})
		base, err := baseViewFromText(string(baseRaw), []string{"root"})
		if err != nil {
			t.Fatalf("baseViewFromText: %v", err)
		}
		badUpdate := makeSubmitTestViewJSON([][]string{
			baseBatch,
			{`root = Col([formBox, btn])`},
		})
		_, err = validateStatementCandidateContext(context.Background(), badUpdate, base)
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Code != "INVALID_SUBMIT" {
			t.Fatalf("expected INVALID_SUBMIT when update exposes shared submit outside form, got %v", err)
		}
	})
}
