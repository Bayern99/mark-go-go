package openuilang

import (
	"math"
	"testing"
)

func testRequiredRule() *Object {
	obj := NewObject()
	obj.Set("required", true)
	return obj
}

func TestControlsSeamProgramSource(t *testing.T) {
	var nilProg *Program
	if nilProg.Source() != "" {
		t.Fatalf("nil Program Source() = %q, want empty", nilProg.Source())
	}
	if got := (&Program{}).Source(); got != "" {
		t.Fatalf("zero Program Source() = %q, want empty", got)
	}
	src := "name = \"mark\"\nroot = Text(@name)\n"
	if got := (&Library{}).Parse(src).Source(); got != src {
		t.Fatalf("parsed Source() = %q, want %q", got, src)
	}
}

func TestControlsSeamSplitIdentifierWords(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"$userName", []string{"user", "name"}},
		{"HTTPServer2Id", []string{"http", "server", "id"}},
		{"isOff", []string{"is", "off"}},
		{"plain", []string{"plain"}},
		{"", nil},
	}
	for _, tc := range cases {
		got := SplitIdentifierWords(tc.in)
		if len(got) != len(tc.want) {
			t.Fatalf("SplitIdentifierWords(%q) = %v, want %v", tc.in, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("SplitIdentifierWords(%q) = %v, want %v", tc.in, got, tc.want)
			}
		}
	}
}

func TestControlsSeamDateParsing(t *testing.T) {
	if ISODateLayout != "2006-01-02" {
		t.Fatalf("ISODateLayout = %q", ISODateLayout)
	}
	parsed, ok := ParseISODate("2026-03-09")
	if !ok || parsed.Year() != 2026 || parsed.Month() != 3 || parsed.Day() != 9 {
		t.Fatalf("ParseISODate valid failed: %v %v", parsed, ok)
	}
	if _, ok := ParseISODate("2026-02-30"); ok {
		t.Fatal("ParseISODate accepted impossible date")
	}
	iso, tm, ok := CanonicalISODate("2026-03-09")
	if iso != "2026-03-09" || !ok || !tm.Equal(parsed) {
		t.Fatalf("CanonicalISODate = %q, %v, %v", iso, tm, ok)
	}
	if _, _, ok := CanonicalISODate("2026-13-01"); ok {
		t.Fatal("CanonicalISODate accepted month 13")
	}
}

func TestControlsSeamEmptyDateValue(t *testing.T) {
	typedNilObj := (*Object)(nil)
	nestedEmpty := NewObject()
	nestedEmpty.Set("value", "")
	nestedNil := NewObject()
	nestedNil.Set("value", nil)

	for i, v := range []any{nil, "", []any{}, &Object{}, NewObject(), typedNilObj, nestedEmpty, nestedNil} {
		if !EmptyDateValue(v) {
			t.Fatalf("EmptyDateValue empty case %d = false, want true", i)
		}
	}
	nonEmptyInner := NewObject()
	nonEmptyInner.Set("value", "2026-01-01")
	nonEmptyObj := NewObject()
	nonEmptyObj.Set("other", 1)
	for i, v := range []any{"2026-01-01", []any{"x"}, 0, false, " ", nonEmptyInner, nonEmptyObj, 123} {
		if EmptyDateValue(v) {
			t.Fatalf("EmptyDateValue non-empty case %d = true, want false", i)
		}
	}
}

func TestValidateDateValueSeam(t *testing.T) {
	for i, v := range []any{nil, "", []any{}, NewObject(), (*Object)(nil)} {
		if got := ValidateDateValue(v, "", "", nil, nil); got != "" {
			t.Fatalf("ValidateDateValue empty %d without rules = %q", i, got)
		}
		if got := ValidateDateValue(v, "", "", testRequiredRule(), nil); got != "This field is required" {
			t.Fatalf("ValidateDateValue empty %d with required = %q", i, got)
		}
	}
	nestedEmpty := NewObject()
	nestedEmpty.Set("value", "")
	if got := ValidateDateValue(nestedEmpty, "", "", testRequiredRule(), nil); got != "This field is required" {
		t.Fatalf("ValidateDateValue nested value empty = %q", got)
	}

	for _, bad := range []any{12345, false, true, 20260101.0, []any{"x"}} {
		if got := ValidateDateValue(bad, "", "", nil, nil); got != "Choose a valid date" {
			t.Fatalf("ValidateDateValue(%v) = %q, want Choose a valid date", bad, got)
		}
	}
	for _, badText := range []string{"2026-02-31", "31-02-2026", "2026-2-3", "not-a-date"} {
		if got := ValidateDateValue(badText, "", "", nil, nil); got != "Choose a valid date" {
			t.Fatalf("ValidateDateValue(%q) = %q, want Choose a valid date", badText, got)
		}
	}

	fmtCustom := func(s string) string { return "D(" + s + ")" }
	if got := ValidateDateValue("2026-05-10", "2026-06-01", "2026-12-31", nil, nil); got != "Choose 2026-06-01 or later" {
		t.Fatalf("low default bound = %q", got)
	}
	if got := ValidateDateValue("2026-05-10", "2026-06-01", "2026-12-31", nil, fmtCustom); got != "Choose D(2026-06-01) or later" {
		t.Fatalf("low custom bound = %q", got)
	}
	if got := ValidateDateValue("2027-01-01", "2026-06-01", "2026-12-31", nil, nil); got != "Choose 2026-12-31 or earlier" {
		t.Fatalf("high default bound = %q", got)
	}
	if got := ValidateDateValue("2027-01-01", "2026-06-01", "2026-12-31", nil, fmtCustom); got != "Choose D(2026-12-31) or earlier" {
		t.Fatalf("high custom bound = %q", got)
	}
	if got := ValidateDateValue("2026-06-01", "2026-06-01", "2026-12-31", nil, nil); got != "" {
		t.Fatalf("boundary low = %q, want ok", got)
	}
	if got := ValidateDateValue("2026-12-31", "2026-06-01", "2026-12-31", nil, nil); got != "" {
		t.Fatalf("boundary high = %q, want ok", got)
	}
	if got := ValidateDateValue("2026-05-10", "not-a-date", "also-bad", nil, nil); got != "" {
		t.Fatalf("unparseable bounds = %q, want ok", got)
	}

	pat := NewObject()
	pat.Set("pattern", "^2027-")
	if got := ValidateDateValue("2026-05-10", "", "", pat, nil); got != "Invalid format" {
		t.Fatalf("rules forwarding = %q, want Invalid format", got)
	}
	patOK := NewObject()
	patOK.Set("pattern", "^2026-05-10$")
	if got := ValidateDateValue("2026-05-10", "", "", patOK, nil); got != "" {
		t.Fatalf("rules exact ISO match = %q, want ok", got)
	}
}

func TestValidateFormControlValueSeam(t *testing.T) {
	if msg, ok := ValidateFormControlValue("Input", "", "", "", testRequiredRule(), nil); !ok || msg != "This field is required" {
		t.Fatalf("Input required = %q, %v", msg, ok)
	}
	if msg, ok := ValidateFormControlValue("TextArea", "hello", "", "", nil, nil); !ok || msg != "" {
		t.Fatalf("TextArea = %q, %v", msg, ok)
	}

	if got := NormalizeChoiceFieldValue("abc"); got != "abc" {
		t.Fatalf("NormalizeChoiceFieldValue string = %q", got)
	}
	if got := NormalizeChoiceFieldValue(3.25); got != "3.25" {
		t.Fatalf("NormalizeChoiceFieldValue(3.25) = %q", got)
	}
	if got := NormalizeChoiceFieldValue(true); got != "true" {
		t.Fatalf("NormalizeChoiceFieldValue(true) = %q", got)
	}
	if got := NormalizeChoiceFieldValue(false); got != "false" {
		t.Fatalf("NormalizeChoiceFieldValue(false) = %q", got)
	}
	if got := NormalizeChoiceFieldValue(7); got != "" {
		t.Fatalf("NormalizeChoiceFieldValue(int 7) = %q, want empty", got)
	}

	for _, typ := range []string{"Select", "RadioGroup"} {
		msg, ok := ValidateFormControlValue(typ, 3.5, "", "", nil, nil)
		if !ok || msg != "" {
			t.Fatalf("%s numeric = %q, %v", typ, msg, ok)
		}
		msg, ok = ValidateFormControlValue(typ, 12, "", "", testRequiredRule(), nil)
		if !ok || msg != "This field is required" {
			t.Fatalf("%s int value -> empty = %q, %v", typ, msg, ok)
		}
		msg, ok = ValidateFormControlValue(typ, true, "", "", nil, nil)
		if !ok || msg != "" {
			t.Fatalf("%s bool value = %q, %v", typ, msg, ok)
		}
	}

	for _, tc := range []struct {
		val  any
		want string
	}{
		{true, ""},
		{false, "This field is required"},
		{"true", "This field is required"},
		{nil, "This field is required"},
	} {
		got, ok := ValidateFormControlValue("Checkbox", tc.val, "", "", testRequiredRule(), nil)
		if !ok || got != tc.want {
			t.Fatalf("Checkbox(%v) = %q, %v; want %q, true", tc.val, got, ok, tc.want)
		}
	}

	emailRule := NewObject()
	emailRule.Set("email", true)
	if got, ok := ValidateFormControlValue("Input", "bad", "", "", emailRule, nil); !ok || got != "Please enter a valid email" {
		t.Fatalf("Input email rule = %q, %v", got, ok)
	}
	if got, ok := ValidateFormControlValue("UnknownType", "x", "", "", nil, nil); ok || got != "" {
		t.Fatalf("unknown component = %q, %v, want \"\", false", got, ok)
	}
}

func TestSliderValidationSeam(t *testing.T) {
	tol := SliderStepTolerance(0.3, 0, 1, 0.1)
	if tol < 1e-10 || tol > 1e-9 {
		t.Fatalf("SliderStepTolerance = %v, expected ~1e-10", tol)
	}

	if !SliderValueOnStep(0.3, 0, 1, 0.1) {
		t.Fatal("0.3 should be on 0.1 step despite float repr")
	}
	if SliderValueOnStep(0.35, 0, 1, 0.1) {
		t.Fatal("0.35 should not be on 0.1 step")
	}
	if !SliderValueOnStep(1.0, 0, 1, 0.3) || !SliderValueOnStep(0, 0, 1, 0.3) {
		t.Fatal("lo and hi endpoints must count as on-step")
	}
	if !SliderValueOnStep(0.9, 0, 1, 0.3) || SliderValueOnStep(0.92, 0, 1, 0.3) {
		t.Fatal("0.3 grid membership mismatch")
	}
	if !SliderValueOnStep(0.37, 1, 0, 0.1) || !SliderValueOnStep(0.37, 0, 1, 0) {
		t.Fatal("degenerate step or range should report on-step")
	}

	if got := SnapSliderValue(0.30000000000000004, 0, 1, 0.1); got != 0.3 {
		t.Fatalf("SnapSliderValue clean decimal = %v, want exact 0.3", got)
	}
	if got := SnapSliderValue(0.5, 0, 1, 0.3); got != 0.6 {
		t.Fatalf("SnapSliderValue(0.5, step 0.3) = %v, want 0.6", got)
	}
	if got := SnapSliderValue(0.96, 0, 1, 0.3); got != 1 {
		t.Fatalf("Snap above last grid closer to hi = %v, want hi 1", got)
	}
	if got := SnapSliderValue(0.93, 0, 1, 0.3); got != 0.9 {
		t.Fatalf("Snap above last grid closer to lastGrid = %v, want 0.9", got)
	}
	if got := SnapSliderValue(-5, 0, 1, 0.3); got != 0 {
		t.Fatalf("Snap below lo = %v, want 0", got)
	}
	if got := SnapSliderValue(5, 0, 1, 0.3); got != 1 {
		t.Fatalf("Snap above hi = %v, want 1", got)
	}
	if got := SnapSliderValue(-0.00000000001, 0, 1, 0.1); got != 0 || math.Signbit(got) {
		t.Fatalf("Snap near-zero negative = %v signbit=%v, want +0", got, math.Signbit(got))
	}

	if got := StepSliderValue(0.3, 0, 1, 0.1, 1); got != 0.4 {
		t.Fatalf("Step up from 0.3 = %v, want exact 0.4", got)
	}
	if got := StepSliderValue(0.3, 0, 1, 0.1, -1); got != 0.2 {
		t.Fatalf("Step down from 0.3 = %v, want exact 0.2", got)
	}
	if got := StepSliderValue(0.36, 0, 1, 0.1, 2); got != 0.5 {
		t.Fatalf("Step up 2 from off-grid 0.36 = %v, want 0.5", got)
	}
	if got := StepSliderValue(0.35, 0, 1, 0.1, 1); got != 0.4 {
		t.Fatalf("Step up from off-grid 0.35 = %v, want 0.4", got)
	}
	if got := StepSliderValue(0.35, 0, 1, 0.1, -1); got != 0.3 {
		t.Fatalf("Step down from off-grid 0.35 = %v, want 0.3", got)
	}
	if got := StepSliderValue(0.1, 0, 1, 0.1, -1); got != 0 || math.Signbit(got) {
		t.Fatalf("Step down to zero = %v signbit=%v, want +0", got, math.Signbit(got))
	}
	if got := StepSliderValue(0.9, 0, 1, 0.1, 5); got != 1 {
		t.Fatalf("Step clamp high = %v, want 1", got)
	}
	if got := StepSliderValue(0.1, 0, 1, 0.1, -5); got != 0 {
		t.Fatalf("Step clamp low = %v, want 0", got)
	}
	if got := StepSliderValue(0.35, 0, 1, 0.1, 0); got != 0.35 {
		t.Fatalf("Step zero delta = %v, want unchanged 0.35", got)
	}
}

func TestValidateControlHelpersAcceptTypedNilRules(t *testing.T) {
	var nilRules *Object
	if got := ValidateField("", nilRules); got != "" {
		t.Fatalf("ValidateField typed-nil = %q, want empty", got)
	}
	if got := ValidateDateValue("", "", "", nilRules, nil); got != "" {
		t.Fatalf("ValidateDateValue typed-nil = %q, want empty", got)
	}
	if got := ValidateDateValue("2026-06-15", "", "", nilRules, nil); got != "" {
		t.Fatalf("ValidateDateValue valid date typed-nil = %q, want empty", got)
	}
	for _, kind := range []string{"Input", "TextArea", "Select", "RadioGroup", "Checkbox", "DatePicker"} {
		msg, handled := ValidateFormControlValue(kind, "", "", "", nilRules, nil)
		if !handled || msg != "" {
			t.Fatalf("ValidateFormControlValue(%s, typed-nil) = (%q, %v), want (\"\", true)", kind, msg, handled)
		}
	}
	required := NewObject()
	required.Set("required", true)
	if got := ValidateField(nilRules, required); got != "This field is required" {
		t.Fatalf("ValidateField(typed-nil value, required) = %q, want %q", got, "This field is required")
	}
}
