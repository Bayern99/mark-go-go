package openuilang

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const synthActionLibSpec = `{
  "root": "Form",
  "schema": {
    "$defs": {
      "Form": {
        "type": "object",
        "properties": {
          "name": {"type": "string"},
          "children": {"type": "array"}
        },
        "required": ["name", "children"]
      },
      "Button": {
        "type": "object",
        "properties": {
          "label": {"type": "string"},
          "action": {"type": "object"}
        },
        "required": ["label", "action"]
      },
      "Text": {
        "type": "object",
        "properties": {
          "text": {"type": "string"}
        }
      }
    },
    "functions": {
      "Trace": {
        "params": {
          "type": "object",
          "properties": {"tag": {"type": "string"}},
          "required": ["tag"]
        },
        "returns": {"type": "string"}
      },
      "Upper": {
        "params": {
          "type": "object",
          "properties": {"text": {"type": "string"}},
          "required": ["text"]
        },
        "returns": {"type": "string"}
      },
      "Lower": {
        "params": {
          "type": "object",
          "properties": {"text": {"type": "string"}},
          "required": ["text"]
        },
        "returns": {"type": "string"}
      },
      "Trim": {
        "params": {
          "type": "object",
          "properties": {"text": {"type": "string"}},
          "required": ["text"]
        },
        "returns": {"type": "string"}
      },
      "Concat": {
        "params": {
          "type": "object",
          "properties": {
            "list": {"type": "array"},
            "more": {"type": "array"}
          },
          "required": ["list", "more"]
        },
        "returns": {"type": "array"}
      }
    },
    "actions": {
      "Save": {
        "params": {
          "type": "object",
          "properties": {
            "title": {"type": "string"},
            "tag": {"type": "string"}
          },
          "required": ["title"]
        }
      },
      "SaveDefault": {
        "params": {
          "type": "object",
          "properties": {
            "title": {"type": "string", "default": "untitled"}
          },
          "required": ["title"]
        }
      }
    }
  }
}`

func newSynthActionLib(t *testing.T) *Library {
	t.Helper()
	lib, err := LoadLibrary([]byte(synthActionLibSpec))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterFunction("Trace", func(args *Object) (any, error) {
		s, _ := args.Values["tag"].(string)
		return s, nil
	})
	lib.RegisterFunction("Upper", func(args *Object) (any, error) {
		s, _ := args.Values["text"].(string)
		return strings.ToUpper(s), nil
	})
	lib.RegisterFunction("Lower", func(args *Object) (any, error) {
		s, _ := args.Values["text"].(string)
		return strings.ToLower(s), nil
	})
	lib.RegisterFunction("Trim", func(args *Object) (any, error) {
		s, _ := args.Values["text"].(string)
		return strings.TrimSpace(s), nil
	})
	lib.RegisterFunction("Concat", func(args *Object) (any, error) {
		a, _ := args.Values["list"].([]any)
		b, _ := args.Values["more"].([]any)
		out := make([]any, 0, len(a)+len(b))
		out = append(out, a...)
		out = append(out, b...)
		return out, nil
	})
	lib.RegisterSubmitAction("Submit")
	return lib
}

func renderButtonPlan(t *testing.T, lib *Library, src string, overrides map[string]any) (*Session, *ActionPlan, []Error) {
	t.Helper()
	prog := lib.Parse(src)
	sess := NewSession()
	sess.Load(prog)
	for k, v := range overrides {
		sess.Set(k, v)
	}
	root, errs := sess.Render()
	if root == nil {
		t.Fatalf("nil root for %s (parse errs: %+v, eval errs: %+v)", src, prog.Errors, errs)
	}
	children, _ := root.Props.Values["children"].([]any)
	if len(children) == 0 {
		t.Fatalf("no children in root")
	}
	btn, _ := children[0].(*Element)
	if btn == nil {
		t.Fatalf("first child is not element: %#v", children[0])
	}
	plan, _ := btn.Props.Values["action"].(*ActionPlan)
	if plan == nil {
		t.Fatalf("action prop is not *ActionPlan: %#v", btn.Props.Values["action"])
	}
	return sess, plan, errs
}

func TestSynthActionSharedDAGAndLimits(t *testing.T) {
	lib := newSynthActionLib(t)

	t.Run("shared AST ternary DAG deduplicates without blowup", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("$c = false\n")
		b.WriteString("d0 = null\n")
		for i := 1; i <= 28; i++ {
			fmt.Fprintf(&b, "d%d = $c ? d%d : d%d\n", i, i-1, i-1)
		}
		b.WriteString("root = Form(\"f\", [Button(\"Go\", @Submit(Action([d28])))])\n")
		_, plan, _ := renderButtonPlan(t, lib, b.String(), nil)
		if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected invalid empty DAG submit, got %+v", plan)
		}
	})

	t.Run("shared AST action DAG legal conditional skip", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("$c = false\n$x = 0\n")
		b.WriteString("a0 = @Set($x, 1)\n")
		for i := 1; i <= 28; i++ {
			fmt.Fprintf(&b, "a%d = $c ? a%d : a%d\n", i, i-1, i-1)
		}
		b.WriteString("root = Form(\"f\", [Button(\"Go\", @Submit(Action([$c ? a28 : null])))])\n")
		_, plan, _ := renderButtonPlan(t, lib, b.String(), nil)
		if !plan.Submit || plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected valid conditionally skipped DAG submit, got %+v", plan)
		}
	})

	t.Run("shared AST concat DAG deduplicates probe", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("$c = false\n")
		b.WriteString("l0 = []\n")
		for i := 1; i <= 28; i++ {
			fmt.Fprintf(&b, "l%d = @Concat(l%d, l%d)\n", i, i-1, i-1)
		}
		b.WriteString("root = Form(\"f\", [Button(\"Go\", @Submit(Action($c ? l28 : [])))])\n")
		_, plan, _ := renderButtonPlan(t, lib, b.String(), nil)
		if !plan.Submit || !plan.Invalid {
			t.Fatalf("expected invalid empty concat DAG submit, got %+v", plan)
		}
	})

	t.Run("shared nested value DAG in extra arg does not blow up", func(t *testing.T) {
		leaf := []any{1.0}
		dag := leaf
		for i := 0; i < 28; i++ {
			dag = []any{dag, dag}
		}

		srcWithSubmit := "$x = 0\n$y = 0\n$dag = null\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($x, 1)], [$dag, @Submit(@Set($y, 2))]))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, srcWithSubmit, map[string]any{"$dag": dag})
		if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected invalid submit when extra arg has submit after DAG, got %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		if got, _ := sess.Get("$x"); got != 0.0 {
			t.Fatalf("expected $x unchanged, got %v", got)
		}

		srcInactiveSubmit := "$x = 0\n$y = 0\n$flag = false\n$dag = null\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($x, 1)], $flag ? [@Submit(@Set($y, 2)), $dag] : [$dag]))])\n"
		sess2, plan2, _ := renderButtonPlan(t, lib, srcInactiveSubmit, map[string]any{"$dag": dag})
		if plan2.Submit || plan2.Invalid {
			t.Fatalf("expected normal action when extra submit branch inactive, got %+v", plan2)
		}
		sess2.Trigger("Go", "f", plan2)
		if got, _ := sess2.Get("$x"); got != 1.0 {
			t.Fatalf("expected $x=1, got %v", got)
		}

		cyc := []any{nil}
		cyc[0] = cyc
		srcCyc := "$x = 0\n$y = 0\n$flag = false\n$dag = null\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($x, 1)], $flag ? [@Submit(@Set($y, 2))] : $dag))])\n"
		_, planCyc, _ := renderButtonPlan(t, lib, srcCyc, map[string]any{"$dag": cyc})
		if !planCyc.Submit || !planCyc.Invalid || len(planCyc.Steps) != 0 {
			t.Fatalf("expected fail-closed invalid submit on cyclic extra value, got %+v", planCyc)
		}
	})

	t.Run("deep ternary and and chains enforce depth limit and fail closed on submit", func(t *testing.T) {
		buildChain := func(kind string, depth int, leaf *node) *node {
			cur := leaf
			for i := 0; i < depth; i++ {
				if kind == "ternary" {
					cur = &node{k: kTernary, a: &node{k: kBool, boolean: true}, b: cur, c: &node{k: kNull}}
				} else {
					cur = &node{k: kBinOp, name: "&&", a: &node{k: kBool, boolean: true}, b: cur}
				}
			}
			return cur
		}
		setA := &node{k: kComp, name: "Set", args: []*node{{k: kStateRef, name: "$a"}, {k: kNum, num: 1}}}
		setB := &node{k: kComp, name: "Set", args: []*node{{k: kStateRef, name: "$b"}, {k: kNum, num: 2}}}
		submitB := &node{k: kComp, name: "Submit", args: []*node{setB}}

		for _, kind := range []string{"ternary", "and"} {
			deepSubmit := buildChain(kind, maxEvalDepth+20, submitB)
			actNode := &node{k: kComp, name: "Action", args: []*node{{k: kArr, args: []*node{setA, deepSubmit}}}}
			budget := evaluationBudget
			var errs []Error
			ctx := &evalContext{
				lib:        lib,
				errors:     &errs,
				budget:     &budget,
				faults:     &evalFaults{},
				getState:   func(string) any { return nil },
				resolveRef: func(string) any { return nil },
			}
			plan, _ := ctx.evaluate(actNode, false).(*ActionPlan)
			if plan == nil || !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
				t.Fatalf("%s deep submit: expected blocked invalid submit, got %+v", kind, plan)
			}

			deepNormal := buildChain(kind, maxEvalDepth+20, setB)
			actNormal := &node{k: kComp, name: "Action", args: []*node{{k: kArr, args: []*node{setA, deepNormal}}}}
			budget2 := evaluationBudget
			ctxNormal := &evalContext{
				lib:        lib,
				errors:     &errs,
				budget:     &budget2,
				noSubmit:   true,
				faults:     &evalFaults{},
				getState:   func(string) any { return nil },
				resolveRef: func(string) any { return nil },
			}
			planNormal, _ := ctxNormal.evaluate(actNormal, false).(*ActionPlan)
			if planNormal == nil || planNormal.Submit || planNormal.Invalid || len(planNormal.Steps) != 1 {
				t.Fatalf("%s deep normal: expected normal step preserved, got %+v", kind, planNormal)
			}
		}
	})

	t.Run("budget exhaustion blocks partial explicit submit without breaking normal action", func(t *testing.T) {
		setA := &node{k: kComp, name: "Set", args: []*node{{k: kStateRef, name: "$a"}, {k: kNum, num: 1}}}
		setB := &node{k: kComp, name: "Set", args: []*node{{k: kStateRef, name: "$b"}, {k: kNum, num: 2}}}
		submitB := &node{k: kComp, name: "Submit", args: []*node{setB}}
		chain := setB
		for i := 0; i < 20; i++ {
			chain = &node{k: kTernary, a: &node{k: kBool, boolean: true}, b: chain, c: &node{k: kNull}}
		}

		actSubmit := &node{k: kComp, name: "Action", args: []*node{{k: kArr, args: []*node{setA, chain, submitB}}}}
		budget := 10
		var errs []Error
		ctx := &evalContext{
			lib:        lib,
			errors:     &errs,
			budget:     &budget,
			faults:     &evalFaults{},
			getState:   func(string) any { return nil },
			resolveRef: func(string) any { return nil },
		}
		plan, _ := ctx.evaluate(actSubmit, false).(*ActionPlan)
		if plan == nil || !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected budget abort to block partial submit, got %+v", plan)
		}

		actNormal := &node{k: kComp, name: "Action", args: []*node{{k: kArr, args: []*node{setA, chain}}}}
		budget2 := 10
		ctx2 := &evalContext{
			lib:        lib,
			errors:     &errs,
			budget:     &budget2,
			noSubmit:   true,
			faults:     &evalFaults{},
			getState:   func(string) any { return nil },
			resolveRef: func(string) any { return nil },
		}
		plan2, _ := ctx2.evaluate(actNormal, false).(*ActionPlan)
		if plan2 == nil || plan2.Submit || plan2.Invalid || len(plan2.Steps) != 1 {
			t.Fatalf("expected normal action to preserve valid prefix step on budget abort, got %+v", plan2)
		}
	})

	t.Run("probe work limit blocks submit without breaking normal action", func(t *testing.T) {
		setA := &node{k: kComp, name: "Set", args: []*node{{k: kStateRef, name: "$a"}, {k: kNum, num: 1}}}
		condSkip := &node{k: kTernary, a: &node{k: kBool, boolean: false}, b: setA, c: &node{k: kNull}}
		actNode := &node{k: kComp, name: "Action", args: []*node{{k: kArr, args: []*node{setA, condSkip}}}}
		submitNode := &node{k: kComp, name: "Submit", args: []*node{actNode}}

		budget := evaluationBudget
		var errs []Error
		ctxSubmit := &evalContext{
			lib:        lib,
			errors:     &errs,
			budget:     &budget,
			faults:     &evalFaults{probeWork: maxActionProbeWork},
			getState:   func(string) any { return nil },
			resolveRef: func(string) any { return nil },
		}
		plan, _ := ctxSubmit.evaluate(submitNode, false).(*ActionPlan)
		if plan == nil || !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected probe work limit to block submit, got %+v", plan)
		}

		budget2 := evaluationBudget
		ctxNormal := &evalContext{
			lib:        lib,
			errors:     &errs,
			budget:     &budget2,
			noSubmit:   true,
			faults:     &evalFaults{probeWork: maxActionProbeWork},
			getState:   func(string) any { return nil },
			resolveRef: func(string) any { return nil },
		}
		planNormal, _ := ctxNormal.evaluate(actNode, false).(*ActionPlan)
		if planNormal == nil || planNormal.Submit || planNormal.Invalid || len(planNormal.Steps) != 1 {
			t.Fatalf("expected probe work limit not to break normal action, got %+v", planNormal)
		}
	})
}

func TestSynthActionSoftFallbackAndInvalidNodes(t *testing.T) {
	lib := newSynthActionLib(t)

	t.Run("soft missing absorbed by fallback works for custom action ToAssistant OpenUrl", func(t *testing.T) {
		cases := []struct {
			name      string
			src       string
			wantType  string
			wantMsg   string
			wantTitle string
			wantURL   string
			submit    bool
		}{
			{
				name:      "normal custom action fallback",
				src:       "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Save(@Upper($empty) || \"fallback\"))])\n",
				wantType:  "Save",
				wantTitle: "fallback",
			},
			{
				name:      "submit custom action fallback",
				src:       "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@Save(@Upper($empty) || \"fallback\")))])\n",
				wantType:  "Save",
				wantTitle: "fallback",
				submit:    true,
			},
			{
				name:      "normal custom action optional soft missing",
				src:       "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Save(\"ok\", @Upper($empty)))])\n",
				wantType:  "Save",
				wantTitle: "ok",
			},
			{
				name:      "submit custom action optional soft missing",
				src:       "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@Save(\"ok\", @Upper($empty))))])\n",
				wantType:  "Save",
				wantTitle: "ok",
				submit:    true,
			},
			{
				name:      "submit custom action default param soft missing",
				src:       "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@SaveDefault(@Upper($empty))))])\n",
				wantType:  "SaveDefault",
				wantTitle: "untitled",
				submit:    true,
			},
			{
				name:     "submit ToAssistant or fallback",
				src:      "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@ToAssistant(@Upper($empty) || \"hello\")))])\n",
				wantType: "continue_conversation",
				wantMsg:  "hello",
				submit:   true,
			},
			{
				name:     "submit ToAssistant ternary fallback",
				src:      "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@ToAssistant(@Upper($empty) ? @Upper($empty) : \"hello\")))])\n",
				wantType: "continue_conversation",
				wantMsg:  "hello",
				submit:   true,
			},
			{
				name:     "submit OpenUrl fallback",
				src:      "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@OpenUrl(@Trim($empty) || \"https://example.com\")))])\n",
				wantType: "open_url",
				wantURL:  "https://example.com",
				submit:   true,
			},
			{
				name:     "submit ToAssistant soft missing direct",
				src:      "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@ToAssistant(@Upper($empty))))])\n",
				wantType: "continue_conversation",
				submit:   true,
			},
			{
				name:     "submit OpenUrl soft missing direct",
				src:      "$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(@OpenUrl(@Trim($empty))))])\n",
				wantType: "open_url",
				submit:   true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				sess, plan, _ := renderButtonPlan(t, lib, tc.src, nil)
				if plan.Invalid || plan.Submit != tc.submit {
					t.Fatalf("unexpected plan state: %+v", plan)
				}
				events := sess.Trigger("Go", "f", plan)
				if len(events) != 1 || events[0].Type != tc.wantType {
					t.Fatalf("unexpected events: %+v", events)
				}
				if tc.wantMsg != "" && events[0].Message != tc.wantMsg {
					t.Fatalf("want message %q, got %q", tc.wantMsg, events[0].Message)
				}
				if tc.wantTitle != "" {
					if got, _ := events[0].Params.Get("title"); got != tc.wantTitle {
						t.Fatalf("want title %q, got %v", tc.wantTitle, got)
					}
				}
				if tc.wantURL != "" {
					if got, _ := events[0].Params.Get("url"); got != tc.wantURL {
						t.Fatalf("want url %q, got %v", tc.wantURL, got)
					}
				}
			})
		}
	})

	t.Run("unabsorbed required missing on custom action still fails submit", func(t *testing.T) {
		src := "$empty = null\n$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @Save(@Upper($empty))])))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, nil)
		if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected invalid submit, got %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		if got, _ := sess.Get("$a"); got != 0.0 {
			t.Fatalf("expected $a=0, got %v", got)
		}
	})

	t.Run("unknown function and real errors in active submit condition or arg block all writes", func(t *testing.T) {
		blocked := []struct {
			name string
			src  string
		}{
			{
				name: "ToAssistant unknown fn fallback",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @ToAssistant(@NoSuch() || \"ok\")])))])\n",
			},
			{
				name: "OpenUrl unknown fn fallback",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @OpenUrl(@NoSuch() || \"https://a.test\")])))])\n",
			},
			{
				name: "CustomAction unknown fn fallback",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @Save(@NoSuch() || \"ok\")])))])\n",
			},
			{
				name: "CustomAction optional arg unknown fn",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @Save(\"ok\", @NoSuch())])))])\n",
			},
			{
				name: "CustomAction optional arg real error",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @Save(\"ok\", @Upper(123))])))])\n",
			},
			{
				name: "ToAssistant real error fallback",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @ToAssistant(@Upper(123) || \"ok\")])))])\n",
			},
			{
				name: "ToAssistant nested propagated soft missing",
				src:  "$a = 0\n$empty = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @ToAssistant(@Lower(@Upper($empty)))])))])\n",
			},
			{
				name: "Submit ternary unknown fn condition",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @NoSuch() ? @Set($b, 2) : @Set($b, 3)])))])\n",
			},
			{
				name: "Submit and unknown fn condition",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @NoSuch() && @Set($b, 2)])))])\n",
			},
			{
				name: "Submit negated unknown fn condition",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), !@NoSuch() && @Set($b, 2)])))])\n",
			},
			{
				name: "Action ternary unknown fn gating submit",
				src:  "$a = 0\n$b = 0\n$c = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @NoSuch() ? @Submit(@Set($b, 2)) : @Set($c, 3)]))])\n",
			},
			{
				name: "Action and unknown fn gating submit",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @NoSuch() && @Submit(@Set($b, 2))]))])\n",
			},
			{
				name: "Action ternary real error gating submit",
				src:  "$a = 0\n$b = 0\n$c = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @Upper(123) ? @Submit(@Set($b, 2)) : @Set($c, 3)]))])\n",
			},
			{
				name: "Submit invalid action node as condition",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(@Save(123) ? @Set($a, 1) : @Set($b, 2)))])\n",
			},
			{
				name: "Submit top-level ternary unknown fn condition",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(@NoSuch() ? @Set($a, 1) : @Set($b, 2)))])\n",
			},
			{
				name: "Action and unknown fn gating invalid submit",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @NoSuch() && @Submit(Action([]))]))])\n",
			},
			{
				name: "Action or real error gating submit",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @Upper(123) || @Submit(@Set($b, 2))]))])\n",
			},
			{
				name: "Action nested array with submit blocks prefix",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), [@Submit(@Set($b, 2))]]))])\n",
			},
			{
				name: "Action nested each inside array with submit blocks prefix",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @Each([1], x, @Submit(@Set($b, x)))]))])\n",
			},
			{
				name: "Action object containing submit is invalid submit",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", Action({bad: @Submit(@Set($a, 1))}))])\n",
			},
		}
		for _, tc := range blocked {
			t.Run(tc.name, func(t *testing.T) {
				sess, plan, _ := renderButtonPlan(t, lib, tc.src, nil)
				if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
					t.Fatalf("expected blocked invalid submit, got %+v", plan)
				}
				sess.Trigger("Go", "f", plan)
				if got, _ := sess.Get("$a"); got != 0.0 {
					t.Fatalf("expected $a unchanged (0), got %v", got)
				}
			})
		}
	})

	t.Run("unrelated functions and normal action contracts remain intact", func(t *testing.T) {
		prog := lib.Parse("$empty = null\nroot = Form(\"f\", [Text(@Lower(@Upper($empty))), Text(@NoSuch() || \"fallback\")])\n")
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) == 0 {
			t.Fatalf("expected propagated runtime error from @Lower(@Upper($empty))")
		}
		children := root.Props.Values["children"].([]any)
		t2 := children[1].(*Element)
		if got, _ := t2.Props.Get("text"); got != "fallback" {
			t.Fatalf("expected unknown fn fallback in Text to remain 'fallback', got %v", got)
		}

		srcNormal := "$a = 0\n$c = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($a, 1), @NoSuch() ? @Set($c, 2) : @Set($c, 3)]))])\n"
		sess2, plan2, _ := renderButtonPlan(t, lib, srcNormal, nil)
		if plan2.Submit || plan2.Invalid {
			t.Fatalf("expected normal action contract, got %+v", plan2)
		}
		sess2.Trigger("Go", "f", plan2)
		if a, _ := sess2.Get("$a"); a != 1.0 {
			t.Fatalf("expected $a=1, got %v", a)
		}
		if c, _ := sess2.Get("$c"); c != 3.0 {
			t.Fatalf("expected $c=3, got %v", c)
		}

		srcUnselected := "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(true ? @Set($a, 7) : @NoSuch()))])\n"
		sess3, plan3, _ := renderButtonPlan(t, lib, srcUnselected, nil)
		if !plan3.Submit || plan3.Invalid {
			t.Fatalf("expected unselected invalid branch not to fail submit, got %+v", plan3)
		}
		sess3.Trigger("Go", "f", plan3)
		if a, _ := sess3.Get("$a"); a != 7.0 {
			t.Fatalf("expected $a=7, got %v", a)
		}
	})
}

func TestSynthActionListDynamicBranches(t *testing.T) {
	lib := newSynthActionLib(t)

	t.Run("valid conditional skips empty results concat each scoping and sequential writes", func(t *testing.T) {
		cases := []struct {
			name    string
			src     string
			wantSum float64
			submit  bool
		}{
			{
				name:    "static array ternary null skip",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([$flag ? @Set($sum, 1) : null])))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "static array and skip",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([$flag && @Set($sum, 1)])))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "static array ternary Action([]) skip",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([$flag ? @Set($sum, 1) : Action([])])))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "ternary list empty branch",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action($flag ? [@Set($sum, 1)] : [])))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "concat with conditional skipped items",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($sum, $sum + 2)], [$flag ? @Set($sum, $sum + 10) : null, $flag && @Set($sum, $sum + 20)]))))])\n",
				wantSum: 2,
				submit:  true,
			},
			{
				name:    "concat of two conditionally empty branches",
				src:     "$sum = 0\n$f1 = false\n$f2 = false\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat($f1 ? [@Set($sum, 1)] : [], $f2 ? [@Set($sum, 2)] : []))))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "each with ternary null skip and sequential read-after-write",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([1, 2, 3], x, x > 1 ? @Set($sum, $sum + x) : null))))])\n",
				wantSum: 5,
				submit:  true,
			},
			{
				name:    "each with and skip and sequential read-after-write",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([1, 2, 3], x, x > 1 && @Set($sum, $sum + x)))))])\n",
				wantSum: 5,
				submit:  true,
			},
			{
				name:    "each with ternary Action([]) skip",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([1, 2, 3], x, x > 1 ? @Set($sum, $sum + x) : Action([])))))])\n",
				wantSum: 5,
				submit:  true,
			},
			{
				name:    "each all skipped is valid conditionally empty",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([1, 2], x, x > 10 && @Set($sum, $sum + x)))))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "each empty array with valid template",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([], x, x > 0 ? @Set($sum, $sum + x) : null))))])\n",
				wantSum: 0,
				submit:  true,
			},
			{
				name:    "concat with each and sequential writes",
				src:     "$sum = 99\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($sum, 10)], @Each([1, 2, 3], x, x % 2 == 1 ? @Set($sum, $sum + x) : null)))))])\n",
				wantSum: 14,
				submit:  true,
			},
			{
				name:    "nested each variable shadowing",
				src:     "$sum = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([[1, 2], [3]], x, Action(@Each(x, x, @Set($sum, $sum + x)))))))])\n",
				wantSum: 6,
				submit:  true,
			},
			{
				name:    "each over object rows with member condition and skip",
				src:     "$sum = 0\n$rows = [{active: true, delta: 3}, {active: false, delta: 100}, {active: true, delta: 4}]\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each($rows, row, row.active ? @Set($sum, $sum + row.delta) : null))))])\n",
				wantSum: 7,
				submit:  true,
			},
			{
				name:    "unselected submit branch not executed",
				src:     "$sum = 0\n$flag = false\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($sum, 4), $flag ? @Submit(@Set($sum, 99)) : @Set($sum, $sum + 1)]))])\n",
				wantSum: 5,
				submit:  false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				sess, plan, _ := renderButtonPlan(t, lib, tc.src, nil)
				if plan.Invalid || plan.Submit != tc.submit {
					t.Fatalf("unexpected plan: %+v", plan)
				}
				sess.Trigger("Go", "f", plan)
				if got, _ := sess.Get("$sum"); got != tc.wantSum {
					t.Fatalf("want $sum=%v, got %v", tc.wantSum, got)
				}
			})
		}
	})

	t.Run("invalid actions unconditional empties and bad list constructions block whole submit", func(t *testing.T) {
		blocked := []struct {
			name string
			src  string
		}{
			{
				name: "unconditional empty Action",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([])))])\n",
			},
			{
				name: "unconditional Action([]) inside list",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), Action([])])))])\n",
			},
			{
				name: "unconditional null inside list",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), null])))])\n",
			},
			{
				name: "explicit invalid custom action inside list",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action([@Set($a, 1), @Save(123)])))])\n",
			},
			{
				name: "unconditional empty Concat",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([], []))))])\n",
			},
			{
				name: "Concat with unconditional null item",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], [null]))))])\n",
			},
			{
				name: "Concat with unconditional Action([]) item",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], [Action([])]))))])\n",
			},
			{
				name: "Concat with literal non-array",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], \"bad\"))))])\n",
			},
			{
				name: "Concat with runtime non-array state",
				src:  "$a = 0\n$bad = \"oops\"\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], $bad))))])\n",
			},
			{
				name: "Concat with runtime null state",
				src:  "$a = 0\n$bad = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], $bad))))])\n",
			},
			{
				name: "Each with string source",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each(\"bad\", x, @Set($a, x)))))])\n",
			},
			{
				name: "Each with number source",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each(42, x, @Set($a, x)))))])\n",
			},
			{
				name: "Each with null source",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each(null, x, @Set($a, x)))))])\n",
			},
			{
				name: "Each with object state source",
				src:  "$a = 0\n$obj = {k: 1}\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each($obj, x, @Set($a, x)))))])\n",
			},
			{
				name: "Concat prefix blocked when Each has non-array source and submit template",
				src:  "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action(@Concat([@Set($a, 1)], @Each(\"bad\", x, @Submit(@Set($b, x))))))])\n",
			},
			{
				name: "Each empty array with null template",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([], x, null))))])\n",
			},
			{
				name: "Each empty array with Action([]) template",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([], x, Action([])))))])\n",
			},
			{
				name: "Each non-empty array with Action([]) template",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([1, 2], x, Action([])))))])\n",
			},
			{
				name: "Concat with Each empty array and null template",
				src:  "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], @Each([], x, null)))))])\n",
			},
		}
		for _, tc := range blocked {
			t.Run(tc.name, func(t *testing.T) {
				sess, plan, _ := renderButtonPlan(t, lib, tc.src, nil)
				if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
					t.Fatalf("expected blocked invalid submit, got %+v", plan)
				}
				sess.Trigger("Go", "f", plan)
				if got, _ := sess.Get("$a"); got != 0.0 {
					t.Fatalf("expected $a unchanged (0), got %v", got)
				}
			})
		}
	})

	t.Run("non-submit list compatibility preserved", func(t *testing.T) {
		src := "$a = 0\n$b = 0\nroot = Form(\"f\", [Button(\"Go\", Action(@Concat([@Set($a, 1)], @Each(\"bad\", x, @Set($b, x)))))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, nil)
		if plan.Submit || plan.Invalid {
			t.Fatalf("expected non-submit plan, got %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		if got, _ := sess.Get("$a"); got != 1.0 {
			t.Fatalf("expected $a=1, got %v", got)
		}
		if got, _ := sess.Get("$b"); got != 0.0 {
			t.Fatalf("expected $b=0, got %v", got)
		}
	})
}

func renderButtonPlanDiag(t *testing.T, lib *Library, src string, overrides map[string]any) (*Session, *ActionPlan, []Error, []CallFailure) {
	t.Helper()
	prog := lib.Parse(src)
	sess := NewSession()
	sess.Load(prog)
	for k, v := range overrides {
		sess.Set(k, v)
	}
	root, errs, fails := sess.RenderWithDiagnostics()
	if root == nil {
		t.Fatalf("nil root for %s (parse errs: %+v, eval errs: %+v)", src, prog.Errors, errs)
	}
	children, _ := root.Props.Values["children"].([]any)
	btn := children[0].(*Element)
	plan, _ := btn.Props.Values["action"].(*ActionPlan)
	if plan == nil {
		t.Fatalf("action prop is not *ActionPlan: %#v", btn.Props.Values["action"])
	}
	return sess, plan, errs, fails
}

func TestSynthActionConcatRealFunction(t *testing.T) {
	t.Run("respects custom registered Concat order single evaluation and conditional skip", func(t *testing.T) {
		lib := newSynthActionLib(t)
		concatCalls := 0
		traceCalls := map[string]int{}
		lib.RegisterFunction("Trace", func(args *Object) (any, error) {
			tag, _ := args.Values["tag"].(string)
			traceCalls[tag]++
			return tag, nil
		})
		lib.RegisterFunction("Concat", func(args *Object) (any, error) {
			concatCalls++
			a, _ := args.Values["list"].([]any)
			b, _ := args.Values["more"].([]any)
			out := make([]any, 0, len(a)+len(b))
			out = append(out, b...)
			out = append(out, a...)
			return out, nil
		})

		src := "$flag = false\n$x = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@ToAssistant(@Trace(\"a\"))], [$flag ? @Set($x, 1) : null, @ToAssistant(@Trace(\"b\"))]))))])\n"
		sess, plan, errs, fails := renderButtonPlanDiag(t, lib, src, nil)
		if !plan.Submit || plan.Invalid || len(errs) != 0 || len(fails) != 0 {
			t.Fatalf("unexpected plan/errs/fails: plan=%+v errs=%+v fails=%+v", plan, errs, fails)
		}
		if concatCalls != 1 {
			t.Fatalf("expected custom Concat called once, got %d", concatCalls)
		}
		if traceCalls["a"] != 1 || traceCalls["b"] != 1 {
			t.Fatalf("expected each operand evaluated once, got %+v", traceCalls)
		}
		events := sess.Trigger("Go", "f", plan)
		if len(events) != 2 || events[0].Message != "b" || events[1].Message != "a" {
			t.Fatalf("expected custom Concat reversed order [b, a], got %+v", events)
		}
	})

	t.Run("respects custom registered Concat nested call order", func(t *testing.T) {
		lib := newSynthActionLib(t)
		concatCalls := 0
		lib.RegisterFunction("Concat", func(args *Object) (any, error) {
			concatCalls++
			a, _ := args.Values["list"].([]any)
			b, _ := args.Values["more"].([]any)
			out := make([]any, 0, len(a)+len(b))
			out = append(out, b...)
			out = append(out, a...)
			return out, nil
		})
		src := "$flag = false\n$x = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat(@Concat([@ToAssistant(\"a\")], [$flag && @Set($x, 1)]), [@ToAssistant(\"b\")]))))])\n"
		sess, plan, _, _ := renderButtonPlanDiag(t, lib, src, nil)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("unexpected plan: %+v", plan)
		}
		if concatCalls != 2 {
			t.Fatalf("expected 2 Concat calls, got %d", concatCalls)
		}
		events := sess.Trigger("Go", "f", plan)
		if len(events) != 2 || events[0].Message != "b" || events[1].Message != "a" {
			t.Fatalf("expected [b, a], got %+v", events)
		}
	})

	t.Run("respects registered Concat capacity error diagnostics and blocks whole submit", func(t *testing.T) {
		lib := newSynthActionLib(t)
		lib.RegisterFunction("Concat", func(args *Object) (any, error) {
			a, _ := args.Values["list"].([]any)
			b, _ := args.Values["more"].([]any)
			if len(a)+len(b) > 2 {
				return nil, errors.New("concat limit 2")
			}
			out := make([]any, 0, len(a)+len(b))
			out = append(out, a...)
			out = append(out, b...)
			return out, nil
		})

		src := "$pre = 0\n$a = 0\n$b = 0\n$c = 0\nroot = Form(\"f\", [Button(\"Go\", Action([@Set($pre, 1), Action(@Concat([@Set($a, 1), @Set($b, 2)], [@Submit(@Set($c, 3))]))]))])\n"
		sess, plan, errs, fails := renderButtonPlanDiag(t, lib, src, nil)
		if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected submit blocked when Concat throws limit error, got %+v", plan)
		}
		foundErr := false
		for _, e := range errs {
			if strings.Contains(e.Message, "concat limit 2") {
				foundErr = true
			}
		}
		if !foundErr {
			t.Fatalf("expected runtime error from Concat limit, got %+v", errs)
		}
		foundFail := false
		for _, f := range fails {
			if f.Function == "Concat" && f.Kind == CallFailureEvalError {
				foundFail = true
			}
		}
		if !foundFail {
			t.Fatalf("expected CallFailureEvalError for Concat, got %+v", fails)
		}
		sess.Trigger("Go", "f", plan)
		if got, _ := sess.Get("$pre"); got != 0.0 {
			t.Fatalf("expected $pre unchanged (0), got %v", got)
		}

		srcSkippedCount := "$flag = false\n$a = 0\n$b = 0\n$c = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1), $flag ? @Set($b, 2) : null], [@Set($c, 3)]))))])\n"
		_, planSkip, errsSkip, _ := renderButtonPlanDiag(t, lib, srcSkippedCount, nil)
		if !planSkip.Submit || !planSkip.Invalid || len(planSkip.Steps) != 0 {
			t.Fatalf("expected skipped element to count toward Concat capacity limit, got %+v (errs=%+v)", planSkip, errsSkip)
		}
	})

	t.Run("respects Concat parameter and return schema diagnostics", func(t *testing.T) {
		lib := newSynthActionLib(t)
		srcBadArg := "$a = 0\n$bad = \"oops\"\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], $bad))))])\n"
		_, plan, errs, fails := renderButtonPlanDiag(t, lib, srcBadArg, nil)
		if !plan.Submit || !plan.Invalid || len(plan.Steps) != 0 {
			t.Fatalf("expected blocked submit on bad Concat arg, got %+v", plan)
		}
		foundArgFail := false
		for _, f := range fails {
			if f.Function == "Concat" && f.Kind == CallFailureTypeMismatch && f.Path == "/more" {
				foundArgFail = true
			}
		}
		if !foundArgFail {
			t.Fatalf("expected Concat /more type-mismatch diagnostic, errs=%+v fails=%+v", errs, fails)
		}

		libBadRet := newSynthActionLib(t)
		libBadRet.RegisterFunction("Concat", func(args *Object) (any, error) {
			return "not-an-array", nil
		})
		srcBadRet := "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], []))))])\n"
		_, planRet, errsRet, failsRet := renderButtonPlanDiag(t, libBadRet, srcBadRet, nil)
		if !planRet.Submit || !planRet.Invalid || len(planRet.Steps) != 0 {
			t.Fatalf("expected blocked submit on invalid Concat return type, got %+v", planRet)
		}
		foundRetFail := false
		for _, f := range failsRet {
			if f.Function == "Concat" && f.Kind == CallFailureEvalError && f.Path == "/returns" {
				foundRetFail = true
			}
		}
		if !foundRetFail {
			t.Fatalf("expected Concat /returns diagnostic, errs=%+v fails=%+v", errsRet, failsRet)
		}
	})

	t.Run("preserves soft fallback and invalid node blocking inside Concat", func(t *testing.T) {
		lib := newSynthActionLib(t)
		srcSoft := "$empty = null\n$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], [@ToAssistant(@Upper($empty) || \"fallback\")]))))])\n"
		sess, plan, errs, _ := renderButtonPlanDiag(t, lib, srcSoft, nil)
		if !plan.Submit || plan.Invalid || len(errs) != 0 {
			t.Fatalf("expected valid soft fallback inside Concat, plan=%+v errs=%+v", plan, errs)
		}
		events := sess.Trigger("Go", "f", plan)
		if len(events) != 1 || events[0].Message != "fallback" {
			t.Fatalf("unexpected events: %+v", events)
		}
		if got, _ := sess.Get("$a"); got != 1.0 {
			t.Fatalf("expected $a=1, got %v", got)
		}

		srcInvalid := "$a = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Concat([@Set($a, 1)], [@ToAssistant(@NoSuch() || \"fallback\")]))))])\n"
		sess2, plan2, errs2, _ := renderButtonPlanDiag(t, lib, srcInvalid, nil)
		if !plan2.Submit || !plan2.Invalid || len(plan2.Steps) != 0 {
			t.Fatalf("expected invalid node inside Concat to block submit, got %+v", plan2)
		}
		foundProp := false
		for _, e := range errs2 {
			if strings.Contains(e.Message, "@Concat failed because an argument failed to evaluate") {
				foundProp = true
			}
		}
		if !foundProp {
			t.Fatalf("expected @Concat failure propagation diagnostic, got %+v", errs2)
		}
		sess2.Trigger("Go", "f", plan2)
		if got, _ := sess2.Get("$a"); got != 0.0 {
			t.Fatalf("expected $a=0, got %v", got)
		}
	})
}

func TestSynthActionEachLargeLazySet(t *testing.T) {
	lib := newSynthActionLib(t)

	t.Run("large plain array above plainData limit keeps lexical binding in lazy Set", func(t *testing.T) {
		big := make([]any, 12_000)
		for i := range big {
			big[i] = float64(i)
		}
		src := "$big = null\n$saved = \"initial\"\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$big], item, @Set($saved, item)))))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, map[string]any{"$big": big})
		if !plan.Submit || plan.Invalid {
			t.Fatalf("unexpected plan: %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		got, _ := sess.Get("$saved")
		gotList, ok := got.([]any)
		if !ok || len(gotList) != len(big) || gotList[11999] != 11999.0 {
			t.Fatalf("expected $saved to preserve 12000-item slice, got %T len=%d", got, len(gotList))
		}
	})

	t.Run("shared DAG value in Each lazy Set preserves binding without blowup", func(t *testing.T) {
		dag := []any{1.0}
		for i := 0; i < 28; i++ {
			dag = []any{dag, dag}
		}
		src := "$dag = null\n$saved = \"initial\"\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$dag], item, @Set($saved, item)))))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, map[string]any{"$dag": dag})
		if !plan.Submit || plan.Invalid {
			t.Fatalf("unexpected plan: %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		got, _ := sess.Get("$saved")
		if got == nil || got == "initial" {
			t.Fatalf("expected $saved to receive DAG value, got %#v", got)
		}
	})

	t.Run("oversized and cyclic values do not silently overwrite state with nil", func(t *testing.T) {
		huge := make([]any, maxNonFiniteWork+5_000)
		for i := range huge {
			huge[i] = float64(i)
		}
		srcLen := "$huge = null\n$len = 0\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$huge], item, @Set($len, item.length)))))])\n"
		sessLen, planLen, _ := renderButtonPlan(t, lib, srcLen, map[string]any{"$huge": huge})
		if !planLen.Submit || planLen.Invalid {
			t.Fatalf("unexpected plan: %+v", planLen)
		}
		sessLen.Trigger("Go", "f", planLen)
		if got, _ := sessLen.Get("$len"); got != float64(len(huge)) {
			t.Fatalf("expected $len=%d, got %v", len(huge), got)
		}

		srcDirect := "$huge = null\n$saved = \"keep\"\nroot = Form(\"f\", [Button(\"Go\", Action(@Each([$huge], item, @Set($saved, item))))])\n"
		sessDirect, planDirect, _ := renderButtonPlan(t, lib, srcDirect, map[string]any{"$huge": huge})
		sessDirect.Trigger("Go", "f", planDirect)
		if got, _ := sessDirect.Get("$saved"); got != "keep" {
			t.Fatalf("expected oversized direct write safely skipped (keep), got %#v", got)
		}

		cyc := []any{nil}
		cyc[0] = cyc
		srcCyc := "$cyc = null\n$saved = \"keep\"\nroot = Form(\"f\", [Button(\"Go\", Action(@Each([$cyc], item, @Set($saved, item))))])\n"
		sessCyc, planCyc, _ := renderButtonPlan(t, lib, srcCyc, map[string]any{"$cyc": cyc})
		sessCyc.Trigger("Go", "f", planCyc)
		if got, _ := sessCyc.Get("$saved"); got != "keep" {
			t.Fatalf("expected cyclic direct write safely skipped (keep), got %#v", got)
		}
	})

	t.Run("nested Each shadowing and outer capture with large values", func(t *testing.T) {
		big1 := make([]any, 12_000)
		big2 := make([]any, 12_000)
		big1[0] = 101.0
		big2[0] = 202.0

		srcShadow := "$b1 = null\n$b2 = null\n$saved = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$b1], x, Action(@Each([$b2], x, @Set($saved, x)))))))])\n"
		sess1, plan1, _ := renderButtonPlan(t, lib, srcShadow, map[string]any{"$b1": big1, "$b2": big2})
		sess1.Trigger("Go", "f", plan1)
		got1, _ := sess1.Get("$saved")
		list1, ok1 := got1.([]any)
		if !ok1 || len(list1) != len(big2) || list1[0] != 202.0 {
			t.Fatalf("expected inner shadowed big2, got %T", got1)
		}

		srcOuter := "$b1 = null\n$saved = null\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$b1], x, Action(@Each([1], y, @Set($saved, x)))))))])\n"
		sess2, plan2, _ := renderButtonPlan(t, lib, srcOuter, map[string]any{"$b1": big1})
		sess2.Trigger("Go", "f", plan2)
		got2, _ := sess2.Get("$saved")
		list2, ok2 := got2.([]any)
		if !ok2 || len(list2) != len(big1) || list2[0] != 101.0 {
			t.Fatalf("expected outer big1, got %T", got2)
		}
	})

	t.Run("deep plain value above plainData depth keeps lexical binding in lazy Set", func(t *testing.T) {
		var deep any = 42.0
		for i := 0; i < maxPlainDataDepth+40; i++ {
			deep = []any{deep}
		}
		src := "$deep = null\n$saved = \"initial\"\nroot = Form(\"f\", [Button(\"Go\", @Submit(Action(@Each([$deep], item, @Set($saved, item)))))])\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, map[string]any{"$deep": deep})
		if !plan.Submit || plan.Invalid {
			t.Fatalf("unexpected plan: %+v", plan)
		}
		sess.Trigger("Go", "f", plan)
		cur, _ := sess.Get("$saved")
		for i := 0; i < maxPlainDataDepth+40; i++ {
			list, ok := cur.([]any)
			if !ok || len(list) != 1 {
				t.Fatalf("unexpected nested structure at depth %d: %T", i, cur)
			}
			cur = list[0]
		}
		if cur != 42.0 {
			t.Fatalf("expected leaf 42, got %v", cur)
		}
	})

	t.Run("component Each preserves lexical binding for lazy Button Set on large value", func(t *testing.T) {
		big := make([]any, 12_000)
		big[0] = 77.0
		src := "$big = null\n$saved = \"initial\"\nroot = Form(\"f\", @Each([$big], item, Button(\"Pick\", @Set($saved, item))))\n"
		sess, plan, _ := renderButtonPlan(t, lib, src, map[string]any{"$big": big})
		sess.Trigger("Pick", "f", plan)
		got, _ := sess.Get("$saved")
		gotList, ok := got.([]any)
		if !ok || len(gotList) != len(big) || gotList[0] != 77.0 {
			t.Fatalf("expected $saved to preserve 12000-item slice from component Each, got %T", got)
		}
	})
}
