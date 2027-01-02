package openuilang

import (
	"testing"
)

const submitTestCatalog = `{
 "id": "test:submit/v1",
 "version": "1",
 "language": "openui-lang/1.0",
 "root": "Col",
 "schema": {
  "$defs": {
   "Col": {
    "type": "object",
    "properties": {
     "children": {"type": "array"}
    },
    "required": ["children"]
   },
   "Form": {
    "type": "object",
    "properties": {
     "children": {}
    },
    "required": ["children"]
   },
   "Text": {
    "type": "object",
    "properties": {
     "text": {"type": "string"}
    },
    "required": ["text"]
   },
   "Button": {
    "type": "object",
    "properties": {
     "label": {"type": "string"},
     "action": {"$ref": "#/$defs/ActionExpression"}
    },
    "required": ["label"]
   },
   "ActionExpression": {
    "type": "object"
   }
  },
  "actions": {
   "Submit": {
    "params": {
     "type": "object",
     "properties": {
      "action": {"$ref": "#/$defs/ActionExpression"}
     },
     "required": ["action"]
    }
   },
   "CustomSave": {
    "params": {
     "type": "object",
     "properties": {
      "id": {"type": "string"}
     },
     "required": ["id"]
    }
   }
  },
  "functions": {
   "NextVal": {
    "params": {
     "type": "object",
     "properties": {}
    }
   }
  }
 },
 "components": {
  "Col": {"signature": "Col(children: Node[])"},
  "Form": {"signature": "Form(children: Node[])"},
  "Text": {"signature": "Text(text: string)"},
  "Button": {"signature": "Button(label: string, action?: ActionExpression)"}
 }
}`

func newSubmitTestLibrary(t *testing.T) *Library {
	t.Helper()
	lib, err := LoadLibrary([]byte(submitTestCatalog))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	lib.RegisterSubmitAction("Submit")
	return lib
}

func firstButtonAction(t *testing.T, root *Element) *ActionPlan {
	t.Helper()
	var found *ActionPlan
	var walk func(any)
	walk = func(v any) {
		if found != nil {
			return
		}
		switch x := v.(type) {
		case *Element:
			if x == nil {
				return
			}
			if x.Type == "Button" {
				if act, ok := x.Props.Get("action"); ok {
					if plan, ok := act.(*ActionPlan); ok {
						found = plan
						return
					}
				}
			}
			walk(x.Props)
		case *Object:
			if x == nil {
				return
			}
			for _, k := range x.Keys {
				walk(x.Values[k])
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(root)
	if found == nil {
		t.Fatalf("no Button ActionPlan found in rendered tree")
	}
	return found
}

func TestSubmitIntegrityInvalidWrappedActions(t *testing.T) {
	lib := newSubmitTestLibrary(t)
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "set-string-target",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Set(\"a\", 1)))])",
		},
		{
			name: "set-ident-target",
			src:  "$a = 0\nx = \"a\"\nroot = Form([Button(\"Go\", @Submit(@Set(x, 1)))])",
		},
		{
			name: "set-member-target",
			src:  "$a = 0\n$obj = {v: 0}\nroot = Form([Button(\"Go\", @Submit(@Set($obj.v, 1)))])",
		},
		{
			name: "set-assign-syntax",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Set($a = 1)))])",
		},
		{
			name: "set-missing-value",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Set($a)))])",
		},
		{
			name: "set-no-args",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Set()))])",
		},
		{
			name: "set-excess-args",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(@Set($a, 1, $b, 2)))])",
		},
		{
			name: "reset-empty",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Reset()))])",
		},
		{
			name: "reset-bad-target",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Reset(\"a\")))])",
		},
		{
			name: "reset-half-valid",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Reset($a, \"b\")))])",
		},
		{
			name: "reset-array-arg",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(@Reset([$a])))])",
		},
		{
			name: "action-empty",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([])))])",
		},
		{
			name: "action-no-args",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action()))])",
		},
		{
			name: "action-non-array",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action(@Set($a, 1))))])",
		},
		{
			name: "action-excess-args",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1)], @Set($b, 2))))])",
		},
		{
			name: "action-mixed-string",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), \"oops\", @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-null",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), null, @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-bool",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), false, @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-component",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), Text(\"hi\"), @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-function",
			src:  "$a = 0\n$b = 0\n$items = [1, 2]\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Count($items), @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-unknown-fn",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Nope(), @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-empty-nested",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), Action([]), @Set($b, 2)])))])",
		},
		{
			name: "action-mixed-bad-set-between-valid",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Set(\"bad\", 2), @Set($b, 3)])))])",
		},
		{
			name: "action-mixed-missing-set-between-valid",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Set($b), @Set($b, 3)])))])",
		},
		{
			name: "action-mixed-empty-reset-between-valid",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Reset(), @Set($b, 3)])))])",
		},
		{
			name: "action-mixed-half-reset-between-valid",
			src:  "$a = 0\n$b = 0\n$c = 5\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Reset($c, \"bad\"), @Set($b, 3)])))])",
		},
		{
			name: "outer-action-valid-before-bad-submit",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", Action([@Set($a, 1), @Submit(@Set(\"bad\", 2)), @Set($b, 3)]))])",
		},
		{
			name: "outer-action-bad-set-before-submit",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", Action([@Set(\"bad\", 1), @Submit(@Set($a, 2)), @Set($b, 3)]))])",
		},
		{
			name: "outer-action-bad-set-after-submit",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", Action([@Set($a, 1), @Submit(@Set($b, 2)), @Set(\"bad\", 3)]))])",
		},
		{
			name: "outer-action-non-action-with-submit",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", Action([@Submit(@Set($a, 1)), \"oops\", @Set($b, 2)]))])",
		},
		{
			name: "outer-action-non-array-wrapping-submit",
			src:  "$a = 0\nroot = Form([Button(\"Go\", Action(@Submit(@Set($a, 1))))])",
		},
		{
			name: "outer-action-excess-arg-is-submit",
			src:  "$a = 0\n$b = 0\nroot = Form([Button(\"Go\", Action([@Set($a, 1)], @Submit(@Set($b, 2))))])",
		},
		{
			name: "run-empty",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Run()])))])",
		},
		{
			name: "run-bad-ref",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @Run(\"q\")])))])",
		},
		{
			name: "openurl-missing-arg",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @OpenUrl()])))])",
		},
		{
			name: "toassistant-missing-arg",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @ToAssistant()])))])",
		},
		{
			name: "custom-action-missing-required",
			src:  "$a = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), @CustomSave()])))])",
		},
		{
			name: "ternary-both-empty",
			src:  "$a = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit($flag ? Action([]) : Action([])))])",
		},
		{
			name: "ternary-non-action-other-branch-with-null",
			src:  "$a = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag ? \"nope\" : null])))])",
		},
		{
			name: "ternary-active-branch-broken",
			src:  "$a = 0\n$b = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag ? @Set($b, 2) : @Set(\"bad\", 3)])))])",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := lib.Parse(tc.src)
			sess := NewSession()
			sess.Load(prog)
			sess.Set("$c", 99.0)
			root, _ := sess.Render()
			plan := firstButtonAction(t, root)
			if !plan.Submit {
				t.Fatalf("expected Submit=true, got false")
			}
			if !plan.Invalid {
				t.Fatalf("expected Invalid=true, got false (steps=%d)", len(plan.Steps))
			}
			if len(plan.Steps) != 0 {
				t.Fatalf("expected 0 steps on invalid submit plan, got %d", len(plan.Steps))
			}
			events := sess.Trigger("Go", "f1", plan)
			if len(events) != 0 {
				t.Fatalf("expected 0 events, got %d", len(events))
			}
			if v, _ := sess.Get("$a"); v != 0.0 {
				t.Fatalf("expected $a unchanged (0), got %#v", v)
			}
			if v, ok := sess.Get("$b"); ok && v != 0.0 {
				t.Fatalf("expected $b unchanged (0), got %#v", v)
			}
			if v, _ := sess.Get("$c"); v != 99.0 {
				t.Fatalf("expected $c unchanged (99), got %#v", v)
			}
		})
	}
}

func TestSubmitIntegrityConditionalAndSequentialPreserved(t *testing.T) {
	lib := newSubmitTestLibrary(t)

	t.Run("optional-empty-action-branch", func(t *testing.T) {
		src := "$a = 0\n$b = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag ? @Set($b, 2) : Action([])])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit when $flag=false, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 0.0 {
			t.Fatalf("expected $b=0, got %#v", v)
		}
		sess.Set("$a", 0.0)
		sess.Set("$flag", true)
		root, errs = sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan = firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit when $flag=true, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 2.0 {
			t.Fatalf("expected $b=2, got %#v", v)
		}
	})

	t.Run("optional-null-branch-in-action", func(t *testing.T) {
		src := "$a = 0\n$b = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag ? @Set($b, 2) : null])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit when $flag=false, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 0.0 {
			t.Fatalf("expected $b=0, got %#v", v)
		}
	})

	t.Run("optional-and-branch-in-action", func(t *testing.T) {
		src := "$a = 0\n$b = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag && @Set($b, 2)])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit when $flag=false, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 0.0 {
			t.Fatalf("expected $b=0, got %#v", v)
		}
	})

	t.Run("top-level-optional-empty-action-ternary", func(t *testing.T) {
		src := "$a = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit($flag ? @Set($a, 1) : Action([])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit no-op when $flag=false, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Set("$flag", true)
		root, _ = sess.Render()
		plan = firstButtonAction(t, root)
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1 when $flag=true, got %#v", v)
		}
	})

	t.Run("inactive-broken-branch-does-not-poison-active", func(t *testing.T) {
		src := "$a = 0\n$b = 0\n$flag = true\nroot = Form([Button(\"Go\", @Submit(Action([@Set($a, 1), $flag ? @Set($b, 2) : @Set(\"bad\", 3)])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid active branch, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 2.0 {
			t.Fatalf("expected $b=2, got %#v", v)
		}
	})

	t.Run("sequential-read-after-write", func(t *testing.T) {
		src := "$count = 2\n$seen = 0\n$draft = \"init\"\nroot = Form([Button(\"Go\", @Submit(Action([@Set($count, $count + 1), @Set($seen, $count), @Reset($draft)])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		sess.Set("$draft", "edited")
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid sequential submit, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$count"); v != 3.0 {
			t.Fatalf("expected $count=3, got %#v", v)
		}
		if v, _ := sess.Get("$seen"); v != 3.0 {
			t.Fatalf("expected $seen=3, got %#v", v)
		}
		if v, _ := sess.Get("$draft"); v != "init" {
			t.Fatalf("expected $draft reset to init, got %#v", v)
		}
	})

	t.Run("conditional-action-list-and-outer-submit-with-optional-step", func(t *testing.T) {
		src := "$a = 0\n$b = 0\n$flag = false\nroot = Form([Button(\"Go\", @Submit(Action($flag ? [@Set($a, 1)] : [])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid conditional empty list submit, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Set("$flag", true)
		root, errs = sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan = firstButtonAction(t, root)
		sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}

		src2 := "$a = 0\n$b = 0\n$c = 0\n$flag = false\nroot = Form([Button(\"Go\", Action([@Set($a, 1), @Submit(@Set($b, 2)), $flag ? @Set($c, 3) : null]))])"
		prog2 := lib.Parse(src2)
		sess2 := NewSession()
		sess2.Load(prog2)
		root2, errs2 := sess2.Render()
		if len(errs2) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs2)
		}
		plan2 := firstButtonAction(t, root2)
		if !plan2.Submit || plan2.Invalid {
			t.Fatalf("expected valid outer action with submit and optional step, got Submit=%v Invalid=%v", plan2.Submit, plan2.Invalid)
		}
		sess2.Trigger("Go", "f1", plan2)
		if v, _ := sess2.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess2.Get("$b"); v != 2.0 {
			t.Fatalf("expected $b=2, got %#v", v)
		}
		if v, _ := sess2.Get("$c"); v != 0.0 {
			t.Fatalf("expected $c=0, got %#v", v)
		}
	})

	t.Run("openurl-with-empty-initial-state-and-action-only-function", func(t *testing.T) {
		lib.RegisterActionFunction("NextVal", func(args *Object) (any, error) {
			return 42.0, nil
		})
		src := "$url = \"\"\n$rolled = 0\nroot = Form([Button(\"Go\", @Submit(Action([@Set($rolled, @NextVal()), @OpenUrl($url)])))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if !plan.Submit || plan.Invalid {
			t.Fatalf("expected valid submit with empty $url and action-only fn, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Set("$url", "https://example.com")
		root, _ = sess.Render()
		plan = firstButtonAction(t, root)
		events := sess.Trigger("Go", "f1", plan)
		if v, _ := sess.Get("$rolled"); v != 42.0 {
			t.Fatalf("expected $rolled=42, got %#v", v)
		}
		if len(events) != 1 || events[0].Type != "open_url" {
			t.Fatalf("expected open_url event, got %#v", events)
		}
	})
}

func TestSubmitIntegrityPlainActionBehaviorPreserved(t *testing.T) {
	lib := newSubmitTestLibrary(t)

	t.Run("plain-mixed-action-still-runs-valid-steps", func(t *testing.T) {
		src := "$a = 0\n$b = 0\nroot = Col([Button(\"Go\", Action([@Set($a, 1), @Set(\"bad\", 2), \"oops\", @Reset(), @Set($b, 3)]))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		root, errs := sess.Render()
		if len(errs) != 0 {
			t.Fatalf("unexpected render errors: %#v", errs)
		}
		plan := firstButtonAction(t, root)
		if plan.Submit || plan.Invalid {
			t.Fatalf("expected plain action Submit=false Invalid=false, got Submit=%v Invalid=%v", plan.Submit, plan.Invalid)
		}
		sess.Trigger("Go", "", plan)
		if v, _ := sess.Get("$a"); v != 1.0 {
			t.Fatalf("expected $a=1, got %#v", v)
		}
		if v, _ := sess.Get("$b"); v != 3.0 {
			t.Fatalf("expected $b=3, got %#v", v)
		}
	})

	t.Run("plain-half-reset-still-resets-valid-target", func(t *testing.T) {
		src := "$a = \"init\"\nroot = Col([Button(\"Go\", @Reset($a, \"bad\"))])"
		prog := lib.Parse(src)
		sess := NewSession()
		sess.Load(prog)
		sess.Set("$a", "changed")
		root, _ := sess.Render()
		plan := firstButtonAction(t, root)
		if plan.Submit || plan.Invalid {
			t.Fatalf("expected plain reset Submit=false Invalid=false")
		}
		sess.Trigger("Go", "", plan)
		if v, _ := sess.Get("$a"); v != "init" {
			t.Fatalf("expected $a reset to init, got %#v", v)
		}
	})

	t.Run("plain-empty-action-and-failed-custom-action-stay-noop", func(t *testing.T) {
		for _, expr := range []string{"Action([])", "@Reset()", "@Set(\"bad\", 1)", "@CustomSave()"} {
			src := "root = Col([Button(\"Go\", " + expr + ")])"
			prog := lib.Parse(src)
			sess := NewSession()
			sess.Load(prog)
			root, _ := sess.Render()
			plan := firstButtonAction(t, root)
			if plan.Submit || plan.Invalid {
				t.Fatalf("%s: expected Submit=false Invalid=false, got Submit=%v Invalid=%v", expr, plan.Submit, plan.Invalid)
			}
			if events := sess.Trigger("Go", "", plan); len(events) != 0 {
				t.Fatalf("%s: expected no events, got %#v", expr, events)
			}
		}
	})
}
