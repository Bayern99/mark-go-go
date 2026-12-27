package genui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func makeStatementViewJSON(t *testing.T, batches ...[]string) []byte {
	t.Helper()
	messages := make([]map[string]any, 0, len(batches))
	for i, batch := range batches {
		if i == 0 {
			messages = append(messages, map[string]any{
				"version": "1.0",
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  StatementCatalogID,
					"components": batch,
				},
			})
		} else {
			messages = append(messages, map[string]any{
				"version": "1.0",
				"updateComponents": map[string]any{
					"surfaceId":  "view",
					"components": batch,
				},
			})
		}
	}
	payload := map[string]any{
		"version":  StatementViewVersion,
		"language": StatementLanguage,
		"sources":  map[string]any{},
		"a2ui":     messages,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	return raw
}

func TestCandidateBlocksConfirmedCalculationFailures(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
		secret     string
		wantSubstr string
	}{
		{
			name: "missing-required-param",
			statements: []string{
				`root = Col([Title("Loan", "lg"), Text(@Payment(100000, 5))])`,
			},
			wantSubstr: "/periods",
		},
		{
			name: "null-required-param",
			statements: []string{
				`root = Col([Title("Total", "lg"), Text(@Format(null))])`,
			},
			wantSubstr: "/value",
		},
		{
			name: "static-type-mismatch",
			statements: []string{
				`root = Col([Title("Total", "lg"), Text(@Format("SECRET_ARG_VALUE"))])`,
			},
			secret:     "SECRET_ARG_VALUE",
			wantSubstr: "expects number but got string",
		},
		{
			name: "dynamic-type-mismatch",
			statements: []string{
				`$amount = "SECRET_STATE_VAL"`,
				`root = Col([Title("Total", "lg"), Text(@Format($amount))])`,
			},
			secret:     "SECRET_STATE_VAL",
			wantSubstr: "expects number but got string",
		},
		{
			name: "runtime-function-throws",
			statements: []string{
				`root = Col([Title("Convert", "lg"), Text(@Convert(10, "SECRET_UNIT_FROM", "kg"))])`,
			},
			secret: "SECRET_UNIT_FROM",
		},
		{
			name: "structured-groupby-issue-detail",
			statements: []string{
				`root = Col([Chart("bar", @GroupBy([{k: "a", amount: "SECRET_CELL_A"}, {k: "b", amount: "SECRET_CELL_B"}], "k", "amount", "sum"), "key", ["value"])])`,
			},
			secret:     "SECRET_CELL_",
			wantSubstr: `field "amount"`,
		},
		{
			name: "builtin-aggregate-missing-arg",
			statements: []string{
				`root = Col([Title("Sum", "lg"), Text(@Sum())])`,
			},
			wantSubstr: "missing argument",
		},
		{
			name: "builtin-aggregate-type-mismatch",
			statements: []string{
				`root = Col([Title("Sum", "lg"), Text(@Sum(["SECRET_ITEM"]))])`,
			},
			secret:     "SECRET_ITEM",
			wantSubstr: "item 0 is not a finite number",
		},
		{
			name: "builtin-numeric-overflow",
			statements: []string{
				`root = Col([Title("Round", "lg"), Text(@Round(1e308 * 10))])`,
			},
			wantSubstr: "input is not a finite number",
		},
		{
			name: "action-only-in-render",
			statements: []string{
				`root = Col([Title("Rand", "lg"), Text(@Random(1, 10))])`,
			},
			wantSubstr: "@Set",
		},
		{
			name: "optional-numeric-param-non-finite-expr",
			statements: []string{
				`root = Col([Title("Total", "lg"), Text(@Format(100, "currency", 1e308 * 10))])`,
			},
			wantSubstr: `field "/decimals" expects number but got non-finite number`,
		},
		{
			name: "optional-numeric-param-non-finite-after-degraded-opt",
			statements: []string{
				`root = Col([Title("Total", "lg"), Text(@Format(100, "not-a-kind", 1e308 * 10))])`,
			},
			wantSubstr: `field "/decimals" expects number but got non-finite number`,
		},
		{
			name: "optional-numeric-param-literal-inf",
			statements: []string{
				`root = Col([Title("Seq", "lg"), Text(@Join(@Range(0, 10, 1e309)))])`,
			},
			wantSubstr: `field "/step" expects number but got non-finite number`,
		},
		{
			name: "long-statement-id-capped",
			statements: []string{
				`root = Col([` + strings.Repeat("a", 120) + `])`,
				strings.Repeat("a", 120) + ` = Text(@Convert(10, "SECRET_LONG_ARG", "kg"))`,
			},
			secret: "SECRET_LONG_ARG",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := makeStatementViewJSON(t, tc.statements)
			err := ValidateCandidate(context.Background(), raw)
			if err == nil {
				t.Fatalf("ValidateCandidate accepted invalid calculation")
			}
			_, checkErr := CheckCandidate(context.Background(), raw)
			if checkErr == nil {
				t.Fatalf("CheckCandidate accepted invalid calculation")
			}
			msg := err.Error()
			if tc.secret != "" && strings.Contains(msg, tc.secret) {
				t.Fatalf("diagnostic leaked argument data %q: %s", tc.secret, msg)
			}
			if tc.wantSubstr != "" && !strings.Contains(msg, tc.wantSubstr) {
				t.Fatalf("diagnostic missing actionable detail %q: %s", tc.wantSubstr, msg)
			}
			if utf8.RuneCountInString(msg) > 520 {
				t.Fatalf("diagnostic too long (%d runes): %s", utf8.RuneCountInString(msg), msg)
			}
			if storedErr := ValidateStoredView(raw); storedErr != nil {
				t.Fatalf("stored view must remain readable: %v", storedErr)
			}
		})
	}
}

func TestCandidateAllowsBenignNullsOptionalsUntakenBranchesWarningsAndNonCalcFaults(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "unfilled-user-input-state",
			statements: []string{
				`$price = null`,
				`root = Col([Input($price, "Price", "number"), Text(@Format($price, "currency") || "Enter a price")])`,
			},
		},
		{
			name: "unfilled-aggregate-inputs",
			statements: []string{
				`$a = null`,
				`$b = null`,
				`root = Col([Input($a, "A", "number"), Input($b, "B", "number"), Text(@Sum([$a, $b]) || "—")])`,
			},
		},
		{
			name: "skipped-optional-and-default-params",
			statements: []string{
				`root = Col([Text(@Format(1234.5, null, 1)), Text(@Join(@Range(1, 4)))])`,
			},
		},
		{
			name: "untaken-ternary-branch",
			statements: []string{
				`$show = false`,
				`root = Col([Text($show ? @Payment(100000, 5) : "Hidden"), Text($show ? @Convert(10, "bad", "kg") : "OK")])`,
			},
		},
		{
			name: "untaken-short-circuit-branch",
			statements: []string{
				`$ready = false`,
				`root = Col([Text($ready && @Format("bad")), Text(true || @Payment(100, 5))])`,
			},
		},
		{
			name: "non-fatal-aggregate-warning",
			statements: []string{
				`root = Col([Text(@Format(@Sum([10, null, 20]), "number"))])`,
			},
		},
		{
			name: "optional-component-prop-degradation",
			statements: []string{
				`root = Col([Badge("Status", "not-a-color")])`,
			},
		},
		{
			name: "single-unknown-component-within-threshold",
			statements: []string{
				`root = Col([Title("Page", "lg"), UnknownWidget("hello")])`,
			},
		},
		{
			name: "optional-function-param-degraded-call-succeeds",
			statements: []string{
				`root = Col([Text(@Format(100, "not-a-kind"))])`,
			},
		},
		{
			name: "any-param-default-handles-nan-and-null",
			statements: []string{
				`root = Col([Text(@Format(@Default((1e308 * 10) - (1e308 * 10), 0))), Text(@Format(@Default(null, 0)))])`,
			},
		},
		{
			name: "untaken-branch-literal-non-finite-optional",
			statements: []string{
				`root = Col([Text(false ? @Join(@Range(0, 10, 1e309)) : "ok")])`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := makeStatementViewJSON(t, tc.statements)
			if _, err := CheckCandidate(context.Background(), raw); err != nil {
				t.Fatalf("CheckCandidate unexpectedly rejected %s: %v", tc.name, err)
			}
		})
	}
}

func TestPartialUpdateDoesNotBlockOnUntouchedHistoricalCalcFault(t *testing.T) {
	baseBatch := []string{
		`root = Col([broken_calc, notes])`,
		`broken_calc = Card([Text(@Convert(10, "km", "kg"))])`,
		`notes = Card([Text("Old notes")])`,
	}
	baseRaw := makeStatementViewJSON(t, baseBatch)
	base, err := readStatementBase(string(baseRaw), []string{"notes"})
	if err != nil {
		t.Fatalf("readStatementBase: %v", err)
	}

	unrelatedUpdate := makeStatementViewJSON(t, baseBatch, []string{
		`notes = Card([Text("Updated notes")])`,
	})
	if _, err := checkCandidate(context.Background(), unrelatedUpdate, base); err != nil {
		t.Fatalf("unrelated edit was blocked by untouched historical fault: %v", err)
	}

	introducingNewFault := makeStatementViewJSON(t, baseBatch, []string{
		`notes = Card([Text(@Format("bad"))])`,
	})
	if _, err := checkCandidate(context.Background(), introducingNewFault, base); err == nil {
		t.Fatalf("update introducing new calculation failure was not blocked")
	}

	baseTouchBroken, err := readStatementBase(string(baseRaw), []string{"broken_calc"})
	if err != nil {
		t.Fatalf("readStatementBase broken_calc: %v", err)
	}
	stillBrokenUpdate := makeStatementViewJSON(t, baseBatch, []string{
		`broken_calc = Card([Text(@Convert(20, "km", "kg"))])`,
	})
	if _, err := checkCandidate(context.Background(), stillBrokenUpdate, baseTouchBroken); err == nil {
		t.Fatalf("update modifying broken_calc with still-broken calculation was not blocked")
	}

	validBaseBatch := []string{
		`$x = 10`,
		`root = Col([calc])`,
		`calc = Card([Text(@Format($x))])`,
	}
	validBaseRaw := makeStatementViewJSON(t, validBaseBatch)
	validBase, err := readStatementBase(string(validBaseRaw), []string{"$x"})
	if err != nil {
		t.Fatalf("readStatementBase validBase: %v", err)
	}
	breakingViaState := makeStatementViewJSON(t, validBaseBatch, []string{
		`$x = "not-a-number"`,
	})
	if _, err := checkCandidate(context.Background(), breakingViaState, validBase); err == nil {
		t.Fatalf("update breaking downstream calculation via state edit was not blocked")
	}
}
