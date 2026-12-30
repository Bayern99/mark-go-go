package genui_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

func buildStatementCandidate(t *testing.T, statements ...string) []byte {
	t.Helper()
	payload := map[string]any{
		"version":  genui.StatementViewVersion,
		"language": genui.StatementLanguage,
		"sources":  map[string]any{},
		"a2ui": []map[string]any{
			{
				"version": genui.TargetA2UIVersion,
				"createSurface": map[string]any{
					"surfaceId":  "view",
					"catalogId":  genui.StatementCatalogID,
					"components": statements,
				},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal candidate: %v", err)
	}
	return raw
}

func checkCandidateReport(t *testing.T, statements ...string) genui.CandidateReport {
	t.Helper()
	raw := buildStatementCandidate(t, statements...)
	report, err := genui.CheckCandidate(context.Background(), raw)
	if err != nil {
		t.Fatalf("CheckCandidate failed unexpectedly: %v", err)
	}
	if err := genui.ValidateCandidate(context.Background(), raw); err != nil {
		t.Fatalf("ValidateCandidate failed unexpectedly: %v", err)
	}
	if err := genui.ValidateStoredView(raw); err != nil {
		t.Fatalf("ValidateStoredView failed unexpectedly: %v", err)
	}
	return report
}

func TestChoiceControlTypeMismatchDiagnostics(t *testing.T) {
	controls := []string{"Select", "RadioGroup", "SegmentedControl"}
	for _, comp := range controls {
		t.Run(comp+"/number-value-string-options", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$tier = 1`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($tier, [{value: "1", label: "SecretOptionAlpha"}, {value: "2", label: "SecretOptionBeta"}])`, comp),
			)
			if len(report.Degraded) != 1 {
				t.Fatalf("got %d degraded diagnostics %+v, want 1", len(report.Degraded), report.Degraded)
			}
			d := report.Degraded[0]
			if d.Statement != "picker" || d.Component != comp || d.Property != "value" {
				t.Fatalf("unexpected diagnostic target: %+v", d)
			}
			if !strings.Contains(d.Message, "number") || !strings.Contains(d.Message, "string") {
				t.Fatalf("message should report both primitive types: %q", d.Message)
			}
			for _, secret := range []string{"SecretOptionAlpha", "SecretOptionBeta", "$tier", `"1"`} {
				if strings.Contains(d.Message, secret) {
					t.Fatalf("message leaked data %q: %q", secret, d.Message)
				}
			}
			if strings.Contains(d.Message, ";") || utf8.RuneCountInString(d.Message) > 110 {
				t.Fatalf("message should be a short direct sentence without semicolons (%d runes): %q", utf8.RuneCountInString(d.Message), d.Message)
			}
		})

		t.Run(comp+"/string-value-number-options", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$tier = "2"`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($tier, [{value: 1, label: "One"}, {value: 2, label: "Two"}])`, comp),
			)
			if len(report.Degraded) != 1 {
				t.Fatalf("got %d degraded diagnostics %+v, want 1", len(report.Degraded), report.Degraded)
			}
			d := report.Degraded[0]
			if d.Component != comp || d.Property != "value" {
				t.Fatalf("unexpected diagnostic: %+v", d)
			}
		})

		t.Run(comp+"/bool-value-string-options", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$flag = true`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($flag, ["true", "false"])`, comp),
			)
			if len(report.Degraded) != 1 || report.Degraded[0].Property != "value" {
				t.Fatalf("expected 1 value diagnostic, got %+v", report.Degraded)
			}
		})

		t.Run(comp+"/colliding-option-ui-keys", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$tier = 1`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($tier, [{value: 1, label: "Numeric"}, {value: "1", label: "Textual"}])`, comp),
			)
			if len(report.Degraded) != 1 {
				t.Fatalf("got %d degraded diagnostics %+v, want 1", len(report.Degraded), report.Degraded)
			}
			d := report.Degraded[0]
			if d.Statement != "picker" || d.Component != comp || d.Property != "options" {
				t.Fatalf("unexpected collision diagnostic: %+v", d)
			}
			if strings.Contains(d.Message, "Numeric") || strings.Contains(d.Message, "Textual") {
				t.Fatalf("message leaked option label: %q", d.Message)
			}
		})

		t.Run(comp+"/colliding-options-with-null-value", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$tier = null`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($tier, ["1", 1])`, comp),
			)
			if len(report.Degraded) != 1 || report.Degraded[0].Property != "options" {
				t.Fatalf("expected 1 options collision diagnostic, got %+v", report.Degraded)
			}
		})

		t.Run(comp+"/implicit-label-string-collides-with-number", func(t *testing.T) {
			report := checkCandidateReport(t,
				`$tier = 1`,
				`root = Col([picker])`,
				fmt.Sprintf(`picker = %s($tier, [{label: "1"}, {label: "2"}])`, comp),
			)
			if len(report.Degraded) != 1 || report.Degraded[0].Property != "value" {
				t.Fatalf("expected 1 value mismatch diagnostic, got %+v", report.Degraded)
			}
		})
	}

	t.Run("value-mismatch-and-option-collision-both-reported", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$flag = true`,
			`root = Col([picker])`,
			`picker = Select($flag, ["true", 1, "1"])`,
		)
		if len(report.Degraded) != 2 {
			t.Fatalf("expected 2 diagnostics (value + options), got %+v", report.Degraded)
		}
		if report.Degraded[0].Property != "value" || report.Degraded[1].Property != "options" {
			t.Fatalf("unexpected properties: %+v", report.Degraded)
		}
	})

	t.Run("unbound-literal-value-and-nested-options", func(t *testing.T) {
		report := checkCandidateReport(t,
			`root = Col([picker])`,
			`picker = Select(1, [["1"], ["2"]])`,
		)
		if len(report.Degraded) != 1 || report.Degraded[0].Property != "value" {
			t.Fatalf("expected 1 value diagnostic for literal value, got %+v", report.Degraded)
		}
	})
}

func TestChoiceControlDiagnosticsNoFalsePositives(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "unselected-null-with-blank-option",
			statements: []string{
				`$v = null`,
				`root = Col([Select($v, [{value: "", label: "All"}, {value: "a", label: "A"}])])`,
			},
		},
		{
			name: "blank-string-with-numeric-options",
			statements: []string{
				`$v = ""`,
				`root = Col([Select($v, [{value: 1, label: "One"}, {value: 2, label: "Two"}])])`,
			},
		},
		{
			name: "blank-string-matches-blank-plus-numeric-options",
			statements: []string{
				`$v = ""`,
				`root = Col([Select($v, [{value: "", label: "Any"}, {value: 1, label: "One"}, {value: 2, label: "Two"}])])`,
			},
		},
		{
			name: "valid-numeric-option-objects",
			statements: []string{
				`$v = 1`,
				`root = Col([Select($v, [{value: 1, label: "One"}, {value: 2, label: "Two"}]), RadioGroup($v, [{value: 1, label: "Low", description: "Basic"}, {value: 2, label: "High", description: "Full"}]), SegmentedControl($v, [{value: 1, label: "1x"}, {value: 2, label: "2x"}])])`,
			},
		},
		{
			name: "valid-string-and-bool-options",
			statements: []string{
				`$s = "1"`,
				`$b = true`,
				`root = Col([Select($s, ["1", "2"]), RadioGroup($b, [{value: true, label: "Yes"}, {value: false, label: "No"}])])`,
			},
		},
		{
			name: "mixed-types-with-distinct-keys",
			statements: []string{
				`$v = "all"`,
				`root = Col([Select($v, [{value: "all", label: "All"}, {value: 10, label: "10"}, {value: 20, label: "20"}])])`,
			},
		},
		{
			name: "non-matching-formatting-difference",
			statements: []string{
				`$a = "01"`,
				`$b = "1.0"`,
				`$c = "other"`,
				`root = Col([Select($a, [1, 2]), Select($b, [1, 2]), Select($c, [1, 2])])`,
			},
		},
		{
			name: "same-type-duplicate-options",
			statements: []string{
				`$v = 1`,
				`root = Col([Select($v, [1, 1, 2])])`,
			},
		},
		{
			name: "empty-options-and-non-primitive-option-value",
			statements: []string{
				`$v = ""`,
				`root = Col([Select($v, []), Select($v, [{value: {nested: 1}, label: "Obj"}])])`,
			},
		},
		{
			name: "negative-zero-matches-zero",
			statements: []string{
				`$v = -0`,
				`root = Col([Select($v, [{value: 0, label: "Zero"}, {value: 1, label: "One"}])])`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := checkCandidateReport(t, tc.statements...)
			if len(report.Degraded) != 0 {
				t.Fatalf("expected 0 degraded diagnostics, got %+v", report.Degraded)
			}
		})
	}
}

func TestSliderStepDiagnostics(t *testing.T) {
	t.Run("diagnoses-off-step-initial-values", func(t *testing.T) {
		cases := []struct {
			name       string
			statements []string
		}{
			{
				name: "integer-off-step",
				statements: []string{
					`$salary = 54321`,
					`root = Col([ctl])`,
					`ctl = Slider($salary, 0, 100000, 1000, "PrivateSalaryLabel")`,
				},
			},
			{
				name: "fractional-off-step",
				statements: []string{
					`$r = 3.75`,
					`root = Col([ctl])`,
					`ctl = Slider($r, 0, 10, 0.5)`,
				},
			},
			{
				name: "shifted-min-off-step",
				statements: []string{
					`$n = 10`,
					`root = Col([ctl])`,
					`ctl = Slider($n, 1, 100, 10)`,
				},
			},
			{
				name: "between-last-grid-and-max",
				statements: []string{
					`$n = 95`,
					`root = Col([ctl])`,
					`ctl = Slider($n, 0, 100, 30)`,
				},
			},
			{
				name: "decimal-off-step",
				statements: []string{
					`$r = 0.35`,
					`root = Col([ctl])`,
					`ctl = Slider($r, 0, 1, 0.1)`,
				},
			},
			{
				name: "step-wider-than-range-middle-value",
				statements: []string{
					`$n = 5`,
					`root = Col([ctl])`,
					`ctl = Slider($n, 0, 10, 20)`,
				},
			},
			{
				name: "large-scale-off-step",
				statements: []string{
					`$n = 1000000000.35`,
					`root = Col([ctl])`,
					`ctl = Slider($n, 1000000000, 1000000001, 0.1)`,
				},
			},
			{
				name: "tiny-scale-off-step",
				statements: []string{
					`$n = 0.00000000035`,
					`root = Col([ctl])`,
					`ctl = Slider($n, 0, 0.000000001, 0.0000000001)`,
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				report := checkCandidateReport(t, tc.statements...)
				if len(report.Degraded) != 1 {
					t.Fatalf("got %d degraded diagnostics %+v, want 1", len(report.Degraded), report.Degraded)
				}
				d := report.Degraded[0]
				if d.Statement != "ctl" || d.Component != "Slider" || d.Property != "value" {
					t.Fatalf("unexpected slider diagnostic: %+v", d)
				}
				for _, secret := range []string{"54321", "PrivateSalaryLabel", "$salary"} {
					if strings.Contains(d.Message, secret) {
						t.Fatalf("slider message leaked data %q: %q", secret, d.Message)
					}
				}
				if strings.Contains(d.Message, ";") || utf8.RuneCountInString(d.Message) > 110 {
					t.Fatalf("slider message should be a short direct sentence without semicolons (%d runes): %q", utf8.RuneCountInString(d.Message), d.Message)
				}
			})
		}
	})

	t.Run("no-false-positives-on-bounds-floats-or-continuous", func(t *testing.T) {
		cases := []struct {
			name       string
			statements []string
		}{
			{
				name: "exact-grid-and-lower-bound",
				statements: []string{
					`$a = 0`,
					`$b = 30`,
					`$c = 11`,
					`$d = -2.5`,
					`root = Col([Slider($a, 0, 100, 10), Slider($b, 0, 100, 10), Slider($c, 1, 100, 10), Slider($d, -10, 10, 2.5)])`,
				},
			},
			{
				name: "upper-bound-non-divisible-step",
				statements: []string{
					`$a = 100`,
					`$b = 100`,
					`$c = 10`,
					`root = Col([Slider($a, 1, 100, 10), Slider($b, 0, 100, 30), Slider($c, 0, 10, 20)])`,
				},
			},
			{
				name: "floating-point-decimal-and-scale-tolerance",
				statements: []string{
					`$a = 0.3`,
					`$b = 0.7`,
					`$c = 0.29`,
					`$d = 0`,
					`$e = 1000000000.3`,
					`$f = 0.0000000003`,
					`root = Col([Slider($a, 0, 1, 0.1), Slider($b, 0.1, 0.9, 0.2), Slider($c, 0, 1, 0.01), Slider($d, -0.3, 0.3, 0.1), Slider($e, 1000000000, 1000000001, 0.1), Slider($f, 0, 0.000000001, 0.0000000001)])`,
				},
			},
			{
				name: "continuous-range-without-positive-step",
				statements: []string{
					`$a = 3.75`,
					`root = Col([Slider($a, 0, 10), Slider($a, 0, 10, null), Slider($a, 0, 10, 0)])`,
				},
			},
			{
				name: "degenerate-out-of-range-or-non-numeric-not-reported-as-step",
				statements: []string{
					`$a = 150`,
					`$b = -5`,
					`$c = 5`,
					`$d = null`,
					`$e = "37"`,
					`root = Col([Slider($a, 0, 100, 10), Slider($b, 0, 100, 5), Slider($c, 10, 10, 2), Slider($d, 0, 100, 10), Slider($e, 0, 100, 10)])`,
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				report := checkCandidateReport(t, tc.statements...)
				if len(report.Degraded) != 0 {
					t.Fatalf("expected 0 degraded diagnostics, got %+v", report.Degraded)
				}
			})
		}
	})
}

func TestControlDiagnosticsBranchingDedupContainersAndBounds(t *testing.T) {
	t.Run("ignores-unexecuted-ternary-branch", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$show = false`,
			`$tier = 1`,
			`$v = 37`,
			`root = Col([$show ? Select($tier, ["1", "2"]) : Text("ok"), $show ? Slider($v, 0, 100, 10) : Text("ok2")])`,
		)
		if len(report.Degraded) != 0 {
			t.Fatalf("unexecuted branch produced diagnostics: %+v", report.Degraded)
		}
	})

	t.Run("inspects-popover-flashcard-table-and-list", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$tier = 1`,
			`$v = 37`,
			`root = Col([pop, card, tbl, lst])`,
			`pop = Popover(Button("Open"), Select($tier, ["1", "2"]))`,
			`card = Flashcard("Front", [Slider($v, 0, 100, 10)])`,
			`tbl = Table(["Control"], [[SegmentedControl($tier, ["1", "2"])]])`,
			`lst = List([ListItem("Item", null, null, [RadioGroup($tier, ["1", "2"])])])`,
		)
		if len(report.Degraded) != 4 {
			t.Fatalf("expected 4 diagnostics across Popover/Flashcard/Table/List, got %d: %+v", len(report.Degraded), report.Degraded)
		}
	})

	t.Run("deduplicates-repeated-and-looped-controls", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$tier = 1`,
			`root = Col([repeated, repeated, looped])`,
			`repeated = Select($tier, ["1", "2"])`,
			`looped = Col(@Each(@Range(0, 20), "i", Select($tier, ["1", "2"])))`,
		)
		if len(report.Degraded) != 2 {
			t.Fatalf("expected 2 deduplicated diagnostics (repeated + looped), got %d: %+v", len(report.Degraded), report.Degraded)
		}
	})

	t.Run("large-chart-does-not-starve-later-control", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$v = 37`,
			`rows = @Each(@Range(0, 500), "i", {k: "R" + i, y: i})`,
			`root = Col([Chart("bar", rows, "k", ["y"]), ctl])`,
			`ctl = Slider($v, 0, 100, 10)`,
		)
		if len(report.Degraded) != 1 || report.Degraded[0].Statement != "ctl" {
			t.Fatalf("expected slider diagnostic after large chart, got %+v", report.Degraded)
		}
	})

	t.Run("caps-total-diagnostics-for-many-distinct-statements", func(t *testing.T) {
		stmts := []string{`$v = 37`}
		names := make([]string, 0, 48)
		for i := range 48 {
			name := fmt.Sprintf("s%d", i)
			names = append(names, name)
			stmts = append(stmts, fmt.Sprintf(`%s = Slider($v, 0, 100, 10)`, name))
		}
		stmts = append([]string{fmt.Sprintf(`root = Col([%s])`, strings.Join(names, ", "))}, stmts...)
		report := checkCandidateReport(t, stmts...)
		if len(report.Degraded) != 32 {
			t.Fatalf("expected diagnostics capped at 32, got %d", len(report.Degraded))
		}
	})

	t.Run("incremental-update-remains-compatible-and-diagnosed", func(t *testing.T) {
		payload := map[string]any{
			"version":  genui.StatementViewVersion,
			"language": genui.StatementLanguage,
			"sources":  map[string]any{},
			"a2ui": []map[string]any{
				{
					"version": genui.TargetA2UIVersion,
					"createSurface": map[string]any{
						"surfaceId":  "view",
						"catalogId":  genui.StatementCatalogID,
						"components": []string{`$v = 30`, `root = Col([ctl])`, `ctl = Slider($v, 0, 100, 10)`},
					},
				},
				{
					"version": genui.TargetA2UIVersion,
					"updateComponents": map[string]any{
						"surfaceId":  "view",
						"components": []string{`$v = 37`},
					},
				},
			},
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		report, err := genui.CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate on update failed: %v", err)
		}
		if err := genui.ValidateStoredView(raw); err != nil {
			t.Fatalf("ValidateStoredView on update failed: %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Component != "Slider" {
			t.Fatalf("expected 1 slider degraded diagnostic after update, got %+v", report.Degraded)
		}
	})

	t.Run("truncated-options-suppresses-unproven-value-mismatch-but-keeps-proven-collision", func(t *testing.T) {
		report := checkCandidateReport(t,
			`$v = 1`,
			`$w = 2`,
			`tail = @Each(@Range(10, 1040), "i", "x" + i)`,
			`root = Col([onlyMismatch, withCollision])`,
			`onlyMismatch = Select($v, @Concat(["1"], @Append(tail, 1)))`,
			`withCollision = Select($w, @Concat(["2", 1, "1"], @Append(tail, 2)))`,
		)
		if len(report.Degraded) != 1 {
			t.Fatalf("expected only 1 proven collision diagnostic, got %+v", report.Degraded)
		}
		d := report.Degraded[0]
		if d.Statement != "withCollision" || d.Property != "options" {
			t.Fatalf("unexpected diagnostic for truncated options: %+v", d)
		}
		if strings.Contains(d.Message, ";") || utf8.RuneCountInString(d.Message) > 110 {
			t.Fatalf("collision message should be short and without semicolons: %q", d.Message)
		}
	})
}
