package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

const syntheticFormLibrarySpec = `{
  "root": "Col",
  "schema": {
    "properties": {
      "Col": { "$ref": "#/$defs/Col" },
      "Form": { "$ref": "#/$defs/Form" },
      "Input": { "$ref": "#/$defs/Input" },
      "TextArea": { "$ref": "#/$defs/TextArea" },
      "Select": { "$ref": "#/$defs/Select" },
      "RadioGroup": { "$ref": "#/$defs/RadioGroup" },
      "Checkbox": { "$ref": "#/$defs/Checkbox" },
      "DatePicker": { "$ref": "#/$defs/DatePicker" },
      "Button": { "$ref": "#/$defs/Button" }
    },
    "$defs": {
      "Col": {
        "type": "object",
        "properties": {
          "children": { "type": "array" }
        }
      },
      "Form": {
        "type": "object",
        "properties": {
          "children": { "type": "array" }
        }
      },
      "Input": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "value": {},
          "type": { "type": "string" },
          "rules": { "type": "object" },
          "placeholder": { "type": "string" }
        }
      },
      "TextArea": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "value": {},
          "rules": { "type": "object" },
          "placeholder": { "type": "string" }
        }
      },
      "Select": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "value": {},
          "options": { "type": "array" },
          "rules": { "type": "object" }
        }
      },
      "RadioGroup": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "value": {},
          "options": { "type": "array" },
          "rules": { "type": "object" }
        }
      },
      "Checkbox": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "checked": {},
          "rules": { "type": "object" }
        }
      },
      "DatePicker": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "value": {},
          "min": { "type": "string" },
          "max": { "type": "string" },
          "rules": { "type": "object" }
        }
      },
      "Button": {
        "type": "object",
        "properties": {
          "label": { "type": "string" },
          "action": {}
        }
      }
    }
  },
  "components": {
    "Input": { "signature": "Input(label?: string, value?: $binding<any>, type?: string, rules?: object, placeholder?: string)" },
    "TextArea": { "signature": "TextArea(label?: string, value?: $binding<any>, rules?: object, placeholder?: string)" },
    "Select": { "signature": "Select(label?: string, value?: $binding<any>, options?: array, rules?: object)" },
    "RadioGroup": { "signature": "RadioGroup(label?: string, value?: $binding<any>, options?: array, rules?: object)" },
    "Checkbox": { "signature": "Checkbox(label?: string, checked?: $binding<boolean>, rules?: object)" },
    "DatePicker": { "signature": "DatePicker(label?: string, value?: $binding<string>, min?: string, max?: string, rules?: object)" }
  }
}`

func mountSyntheticFormReading(t *testing.T, src string) (*Reading, *ui.Tester) {
	t.Helper()
	lib, err := openuilang.LoadLibrary([]byte(syntheticFormLibrarySpec))
	if err != nil {
		t.Fatalf("load synthetic library: %v", err)
	}
	lib.RegisterSubmitAction("Submit")
	prog := lib.Parse(src)
	if len(prog.Errors) > 0 {
		t.Fatalf("parse errors: %+v", prog.Errors)
	}
	surf := newStatementSurface(prog, nil, "", nil, openuilang.NewSession())
	if surf.tree == nil {
		t.Fatalf("surface tree is nil")
	}
	r := &Reading{}
	r.Load(surf)
	tt := ui.NewTester(r.View, 800, 2400)
	t.Cleanup(tt.Close)
	return r, tt
}

func TestSyntheticSetActionPreservesBlurProblemOnUnchangedValue(t *testing.T) {
	src := `
$email = "not-an-email"
$note = ""
root = Col([form])
form = Form([
  Input("Email", $email, "text", {required: true, email: true}),
  Button("EchoSame", @Set($email, $email)),
  Button("WriteLiteralSame", @Set($email, "not-an-email")),
  Button("RoundTripSame", @Action([@Set($email, "temp"), @Set($email, "not-an-email")])),
  Button("MultiStepSame", @Action([@Set($note, "touched"), @Set($email, $email)])),
  Button("ChangeInvalid", @Set($email, "still-invalid")),
  Button("FixValid", @Set($email, "user@example.com"))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if tt.HasText("Please enter a valid email") {
		t.Fatalf("unexpected problem before blur")
	}
	if err := tt.Focus("Email, required"); err != nil {
		t.Fatalf("focus email: %v", err)
	}
	if err := tt.Focus("EchoSame"); err != nil {
		t.Fatalf("blur email to button: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("expected blur validation error, texts=%q", tt.Texts())
	}

	if err := tt.Click("EchoSame"); err != nil {
		t.Fatalf("click EchoSame: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("same-value @Set($email, $email) cleared active blur error, problems=%v texts=%q", r.problems, tt.Texts())
	}

	if err := tt.Click("WriteLiteralSame"); err != nil {
		t.Fatalf("click WriteLiteralSame: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("same-value literal @Set cleared active blur error, problems=%v", r.problems)
	}

	if err := tt.Click("RoundTripSame"); err != nil {
		t.Fatalf("click RoundTripSame: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("net-unchanged round-trip @Set cleared active blur error, problems=%v", r.problems)
	}

	if err := tt.Click("MultiStepSame"); err != nil {
		t.Fatalf("click MultiStepSame: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("multi-step same-value @Set cleared active blur error, problems=%v", r.problems)
	}
	if got, _ := r.surface.Session.Get("$note"); got != "touched" {
		t.Fatalf("expected sibling @Set step to run, got %#v", got)
	}

	if err := tt.Click("ChangeInvalid"); err != nil {
		t.Fatalf("click ChangeInvalid: %v", err)
	}
	if tt.HasText("Please enter a valid email") {
		t.Fatalf("real value change via @Set should clear stale error, problems=%v", r.problems)
	}

	if err := tt.Focus("Email, required"); err != nil {
		t.Fatalf("refocus email: %v", err)
	}
	if err := tt.Focus("FixValid"); err != nil {
		t.Fatalf("blur email again: %v", err)
	}
	if !tt.HasText("Please enter a valid email") {
		t.Fatalf("expected blur error after changing to another invalid value")
	}
	if err := tt.Click("FixValid"); err != nil {
		t.Fatalf("click FixValid: %v", err)
	}
	if tt.HasText("Please enter a valid email") {
		t.Fatalf("valid @Set should clear error, problems=%v", r.problems)
	}
}

func TestSyntheticSetActionPreservesSubmitProblemsAcrossPrimitivesAndDoesNotInventErrors(t *testing.T) {
	src := `
$name = ""
$bio = ""
$age = 5
$zero = 0
$opt = null
$choice = ""
$radio = ""
$agree = false
$when = "2020-01-01"
$untouched = ""
root = Col([form, untouchedForm])
form = Form([
  Input("Name", $name, "text", {required: true}),
  TextArea("Bio", $bio, {required: true}),
  Input("Age", $age, "number", {min: 18}),
  Input("Zero", $zero, "number", {min: 1}),
  Input("Opt", $opt, "text", {required: true}),
  Select("Choice", $choice, [{value: "a", label: "A"}], {required: true}),
  RadioGroup("Radio", $radio, [{value: "r1", label: "R1"}], {required: true}),
  Checkbox("Agree", $agree, {required: true}),
  DatePicker("When", $when, "2025-01-01", "", {}),
  Button("SubmitMain", @Submit(@ToAssistant("go"))),
  Button("RewriteAllSame", @Action([
    @Set($name, ""),
    @Set($bio, ""),
    @Set($age, 5),
    @Set($zero, -0),
    @Set($opt, null),
    @Set($choice, ""),
    @Set($radio, ""),
    @Set($agree, false),
    @Set($when, "2020-01-01")
  ])),
  Button("MixedChangeAndSame", @Action([
    @Set($name, "Alice"),
    @Set($bio, ""),
    @Set($age, 5)
  ])),
  Button("NullToEmpty", @Set($opt, ""))
])
untouchedForm = Form([
  Input("Untouched", $untouched, "text", {required: true}),
  Button("PokeUntouched", @Set($untouched, ""))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Click("PokeUntouched"); err != nil {
		t.Fatalf("click PokeUntouched: %v", err)
	}
	if len(r.problems) != 0 {
		t.Fatalf("same-value @Set must not invent errors on unvalidated fields, got %v", r.problems)
	}

	if err := tt.Click("SubmitMain"); err != nil {
		t.Fatalf("click SubmitMain: %v", err)
	}
	if len(r.problems) != 9 {
		t.Fatalf("expected 9 submit problems on main form, got %d: %v", len(r.problems), r.problems)
	}

	if err := tt.Click("RewriteAllSame"); err != nil {
		t.Fatalf("click RewriteAllSame: %v", err)
	}
	if len(r.problems) != 9 {
		t.Fatalf("same-value @Set cleared submit problems, got %d: %v", len(r.problems), r.problems)
	}
	if !tt.HasText("Must be at least 18") || !tt.HasText("Must be at least 1") || !tt.HasText("Choose Jan 1, 2025 or later") {
		t.Fatalf("expected numeric and date submit errors to remain visible, texts=%q", tt.Texts())
	}

	if err := tt.Click("MixedChangeAndSame"); err != nil {
		t.Fatalf("click MixedChangeAndSame: %v", err)
	}
	if len(r.problems) != 8 {
		t.Fatalf("mixed @Set should clear only changed $name problem while keeping unchanged $bio and $age, got %d: %v", len(r.problems), r.problems)
	}

	if err := tt.Click("NullToEmpty"); err != nil {
		t.Fatalf("click NullToEmpty: %v", err)
	}
	if len(r.problems) != 7 {
		t.Fatalf("type-changing @Set null->\"\" should clear only $opt problem, got %d: %v", len(r.problems), r.problems)
	}
}

func TestSyntheticSetActionRuleRelaxationAndRuleChange(t *testing.T) {
	src := `
$mode = "strict"
$code = "ab"
root = Col([form])
form = Form([
  Input("", $code, "text", $mode == "strict" ? {minLength: 5} : ($mode == "tight" ? {minLength: 7} : {minLength: 2}), "Code input"),
  Button("TightenSame", @Action([@Set($mode, "tight"), @Set($code, $code)])),
  Button("RelaxSame", @Action([@Set($mode, "relaxed"), @Set($code, $code)]))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Focus("Code input"); err != nil {
		t.Fatalf("focus code: %v", err)
	}
	if err := tt.Focus("TightenSame"); err != nil {
		t.Fatalf("blur code: %v", err)
	}
	if !tt.HasText("Must be at least 5 characters") {
		t.Fatalf("expected minLength 5 error, texts=%q", tt.Texts())
	}

	if err := tt.Click("TightenSame"); err != nil {
		t.Fatalf("click TightenSame: %v", err)
	}
	if !tt.HasText("Must be at least 7 characters") {
		t.Fatalf("expected error message to update to minLength 7, problems=%v texts=%q", r.problems, tt.Texts())
	}

	if err := tt.Click("RelaxSame"); err != nil {
		t.Fatalf("click RelaxSame: %v", err)
	}
	if len(r.problems) != 0 || tt.HasText("Must be at least") {
		t.Fatalf("expected relaxed rules to clear problem even with same-value @Set, problems=%v", r.problems)
	}
}

func TestSyntheticResetClearsSameValueProblemsAndDateResetSeq(t *testing.T) {
	src := `
$email = ""
$when = "2020-01-01"
root = Col([form])
form = Form([
  Input("Email", $email, "text", {required: true}),
  DatePicker("When", $when, "2025-01-01", "", {}),
  Button("Submit", @Submit(@ToAssistant("go"))),
  Button("ResetBoth", @Reset($email, $when)),
  Button("SetThenReset", @Action([@Set($email, ""), @Reset($email)])),
  Button("ResetThenSet", @Action([@Reset($email), @Set($email, "")]))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Click("Submit"); err != nil {
		t.Fatalf("click Submit: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("expected 2 problems after submit, got %v", r.problems)
	}
	beforeResetSeq := r.resetSeq["$when"]

	if err := tt.Click("ResetBoth"); err != nil {
		t.Fatalf("click ResetBoth: %v", err)
	}
	if len(r.problems) != 0 {
		t.Fatalf("explicit @Reset with unchanged default value must clear problems, got %v", r.problems)
	}
	if r.resetSeq["$when"] <= beforeResetSeq {
		t.Fatalf("expected @Reset to bump resetSeq for $when")
	}

	if err := tt.Click("Submit"); err != nil {
		t.Fatalf("click Submit before SetThenReset: %v", err)
	}
	if err := tt.Click("SetThenReset"); err != nil {
		t.Fatalf("click SetThenReset: %v", err)
	}
	if len(r.problems) != 1 {
		t.Fatalf("expected @Set then @Reset to clear $email problem leaving only $when, got %v", r.problems)
	}

	if err := tt.Click("Submit"); err != nil {
		t.Fatalf("click Submit before ResetThenSet: %v", err)
	}
	if err := tt.Click("ResetThenSet"); err != nil {
		t.Fatalf("click ResetThenSet: %v", err)
	}
	if len(r.problems) != 1 {
		t.Fatalf("expected @Reset then @Set to clear $email problem leaving only $when, got %v", r.problems)
	}
}

func TestSyntheticActionIntentVsEffectiveWriteAndCompositeValues(t *testing.T) {
	src := `
$email = "bad"
$obj = {a: false}
saveMut = Mutation("save", {})
root = Col([
  form,
  Button("FailSetEmail", @Set($email, 1e308 * 10)),
  Button("MutBeforeSet", @Action([@Run(saveMut), @Set($email, "good@example.com")])),
  Button("MutBeforeReset", @Action([@Run(saveMut), @Reset($email)])),
  Button("FailSetObj", @Set($obj, 1e308 * 10)),
  Button("ReplaceObj", @Set($obj, {b: false})),
  Button("ValidSameEmail", @Set($email, "bad"))
])
form = Form([
  Input("Email", $email, "text", {email: true}),
  Input("Obj", $obj, "text", {required: true}),
  Button("SubmitForm", @Submit(@ToAssistant("go")))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Click("SubmitForm"); err != nil {
		t.Fatalf("click SubmitForm: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("expected 2 problems, got %v", r.problems)
	}
	r.invalidations["$email"] = "Reset notice"

	if err := tt.Click("FailSetEmail"); err != nil {
		t.Fatalf("click FailSetEmail: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("failed @Set must not clear $email problem, got %v", r.problems)
	}
	if r.invalidations["$email"] == "" {
		t.Fatalf("failed @Set must not clear pristine invalidation notice")
	}

	if err := tt.Click("MutBeforeSet"); err != nil {
		t.Fatalf("click MutBeforeSet: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("unexecuted @Set after @Run(mutation) must not clear $email problem, got %v", r.problems)
	}
	if got, _ := r.surface.Session.Get("$email"); got != "bad" {
		t.Fatalf("expected $email to remain unchanged after mutation stop, got %#v", got)
	}

	beforeResetSeq := r.resetSeq["$email"]
	if err := tt.Click("MutBeforeReset"); err != nil {
		t.Fatalf("click MutBeforeReset: %v", err)
	}
	if len(r.problems) != 2 || r.resetSeq["$email"] != beforeResetSeq {
		t.Fatalf("unexecuted @Reset after @Run(mutation) must not clear problem or bump resetSeq, problems=%v resetSeq=%d", r.problems, r.resetSeq["$email"])
	}

	if err := tt.Click("FailSetObj"); err != nil {
		t.Fatalf("click FailSetObj: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("failed @Set on pristine composite target must not clear problem, got %v", r.problems)
	}

	if err := tt.Click("ValidSameEmail"); err != nil {
		t.Fatalf("click ValidSameEmail: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("same-value @Set must keep $email problem, got %v", r.problems)
	}
	if r.invalidations["$email"] != "" {
		t.Fatalf("effective @Set should clear reset invalidation notice, got %q", r.invalidations["$email"])
	}

	if err := tt.Click("ReplaceObj"); err != nil {
		t.Fatalf("click ReplaceObj: %v", err)
	}
	if len(r.problems) != 1 {
		t.Fatalf("composite replacement via @Set should clear $obj problem without recursive compare, got %v", r.problems)
	}
}

func TestSyntheticFormIsolationWithSameValueAndChangingSet(t *testing.T) {
	src := `
$a = ""
$b = ""
$c = "valid"
$shared = "bad"
root = Col([formA, formB, formC])
formA = Form([
  Input("FieldA", $a, "text", {required: true}),
  Input("SharedA", $shared, "text", {email: true}),
  Button("SubmitA", @Submit(@ToAssistant("a")))
])
formB = Form([
  Input("FieldB", $b, "text", {required: true}),
  Input("SharedB", $shared, "text", {email: true}),
  Button("PokeSharedSame", @Set($shared, "bad"))
])
formC = Form([
  Input("FieldC", $c, "text", {required: true}),
  Button("SubmitCSameA", @Submit(@Action([@Set($a, $a), @ToAssistant("c")]))),
  Button("SubmitCFixA", @Submit(@Action([@Set($a, "filled"), @ToAssistant("c2")])))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Click("SubmitA"); err != nil {
		t.Fatalf("click SubmitA: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("expected 2 problems in formA, got %v", r.problems)
	}

	if err := tt.Click("PokeSharedSame"); err != nil {
		t.Fatalf("click PokeSharedSame: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("same-value @Set($shared, \"bad\") from formB must preserve formA problems and not add formB problems, got %v", r.problems)
	}

	if err := tt.Click("SubmitCSameA"); err != nil {
		t.Fatalf("click SubmitCSameA: %v", err)
	}
	if len(r.problems) != 2 {
		t.Fatalf("valid formC submit writing unchanged $a must preserve formA problems, got %v", r.problems)
	}

	if err := tt.Click("SubmitCFixA"); err != nil {
		t.Fatalf("click SubmitCFixA: %v", err)
	}
	if len(r.problems) != 1 {
		t.Fatalf("changing $a from formC should clear only $a problem leaving $shared in formA, got %v", r.problems)
	}
}

func TestSyntheticDirectUserEditStillClearsProblem(t *testing.T) {
	src := `
$email = "bad"
root = Col([form])
form = Form([
  Input("", $email, "text", {email: true}, "Email input"),
  Button("Other", @Set($email, $email))
])
`
	r, tt := mountSyntheticFormReading(t, src)

	if err := tt.Focus("Email input"); err != nil {
		t.Fatalf("focus email: %v", err)
	}
	if err := tt.Focus("Other"); err != nil {
		t.Fatalf("blur email: %v", err)
	}
	if len(r.problems) != 1 {
		t.Fatalf("expected 1 blur problem, got %v", r.problems)
	}

	if err := tt.Focus("Email input"); err != nil {
		t.Fatalf("refocus email: %v", err)
	}
	tt.Type("x")
	if len(r.problems) != 0 || tt.HasText("Please enter a valid email") {
		t.Fatalf("direct user typing should still clear active problem, problems=%v", r.problems)
	}
}
