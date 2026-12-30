package genui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestWiringDiagnosticsWriteOnlyAndSelfStyleState(t *testing.T) {
	t.Run("write_only_bound_control_and_action_state", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$search = ""`,
			`$clicks = 0`,
			`$untouched = "idle"`,
			`searchBox = Input($search, "Search")`,
			`bumpBtn = Button("Bump", @Set($clicks, $clicks + 1))`,
			`root = Col([searchBox, bumpBtn])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasSearch := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "searchBox" && d.Component == "State" && d.Property == "$search" && strings.Contains(d.Message, "never read")
		})
		if !hasSearch {
			t.Fatalf("missing write-only diagnostic for $search: %+v", report.Degraded)
		}
		hasClicks := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Property == "$clicks" && d.Component == "State"
		})
		if hasClicks {
			t.Fatalf("$clicks read in its own @Set RHS should not be flagged as write-only: %+v", report.Degraded)
		}
		hasUntouched := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Property == "$untouched"
		})
		if hasUntouched {
			t.Fatalf("never-written state $untouched must not be flagged: %+v", report.Degraded)
		}
	})

	t.Run("write_only_constant_action_state", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$flag = false`,
			`toggleBtn = Button("Enable", @Set($flag, true))`,
			`root = Col([toggleBtn])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Statement != "toggleBtn" || report.Degraded[0].Component != "State" || report.Degraded[0].Property != "$flag" {
			t.Fatalf("unexpected diagnostics: %+v", report.Degraded)
		}
	})

	t.Run("self_style_only_nav_state", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$section = "overview"`,
			`navA = Button("Overview", @Set($section, "overview"), $section == "overview" ? "solid" : "outline")`,
			`navB = Button("Pricing", @Set($section, "pricing"), $section == "pricing" ? "solid" : "outline")`,
			`root = Col([Row([navA, navB]), Text("Static body")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 1 {
			t.Fatalf("expected 1 self-style-only diagnostic, got %+v", report.Degraded)
		}
		d := report.Degraded[0]
		if d.Statement != "navA" || d.Component != "State" || d.Property != "$section" || !strings.Contains(d.Message, "only styles") {
			t.Fatalf("unexpected self-style diagnostic: %+v", d)
		}
	})

	t.Run("content_read_and_set_rhs_read_produce_no_diagnostic", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$section = "overview"`,
			`$seed = 10`,
			`$copied = 0`,
			`navA = Button("Overview", @Set($section, "overview"), $section == "overview" ? "solid" : "outline")`,
			`copyBtn = Button("Copy", @Set($copied, $seed + 1))`,
			`body = $section == "overview" ? Text("Overview: " + $copied) : Text("Other")`,
			`root = Col([navA, copyBtn, body])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for wired state, got %+v", report.Degraded)
		}
	})
}

func TestWiringDiagnosticsConflictingSharedBindings(t *testing.T) {
	t.Run("distinct_labeled_editable_fields_flagged", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$field = ""`,
			`userInput = Input($field, "Username")`,
			`depInput = Input($field, "Departure")`,
			`root = Col([userInput, depInput, Text($field)])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 1 {
			t.Fatalf("expected 1 conflicting shared binding diagnostic, got %+v", report.Degraded)
		}
		d := report.Degraded[0]
		if d.Statement != "depInput" || d.Component != "State" || d.Property != "$field" {
			t.Fatalf("unexpected diagnostic target: %+v", d)
		}
		if !strings.Contains(d.Message, `"Username"`) || !strings.Contains(d.Message, `"Departure"`) {
			t.Fatalf("message should name both labels: %q", d.Message)
		}
	})

	t.Run("matching_unlabeled_and_slider_input_pairs_allowed", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$budget = 50`,
			`$query = ""`,
			`$note = ""`,
			`slider = Slider($budget, 0, 100, 10, "Budget Slider")`,
			`budgetBox = Input($budget, "Custom Budget")`,
			`q1 = Input($query, "Search")`,
			`q2 = Input($query, " search ")`,
			`n1 = Input($note)`,
			`n2 = Input($note, "Notes")`,
			`root = Col([slider, budgetBox, q1, q2, n1, n2, Text($budget), Text($query), Text($note)])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for matching/unlabeled/slider+input bindings, got %+v", report.Degraded)
		}
	})
}

func TestWiringDiagnosticsOrphansUnresolvedAndVerticalFlex(t *testing.T) {
	t.Run("orphan_component_flagged_but_data_helper_ignored", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`rows = [{name: "A"}, {name: "B"}]`,
			`firstRow = @First(rows)`,
			`unusedLabel = "helper"`,
			`unusedCard = Card([Text("Orphan")])`,
			`root = Col([Text("Shown")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 1 {
			t.Fatalf("expected 1 orphan component diagnostic, got %+v", report.Degraded)
		}
		d := report.Degraded[0]
		if d.Statement != "unusedCard" || d.Component != "Card" || d.Property != "orphan" {
			t.Fatalf("unexpected orphan diagnostic: %+v", d)
		}
	})

	t.Run("unresolved_identifier_with_and_without_state_hint", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$inboxMsgs = "3 unread"`,
			`root = Col([inboxMsgs, totallyMissing, Text("ok")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasHint := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "root" && d.Component == "Reference" && d.Property == "inboxMsgs" && strings.Contains(d.Message, `"$inboxMsgs"`)
		})
		if !hasHint {
			t.Fatalf("expected missing-$ hint for inboxMsgs in %+v", report.Degraded)
		}
		hasPlain := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "root" && d.Component == "Reference" && d.Property == "totallyMissing" && !strings.Contains(d.Message, "did you mean")
		})
		if !hasPlain {
			t.Fatalf("expected plain unresolved diagnostic for totallyMissing in %+v", report.Degraded)
		}
	})

	t.Run("vertical_flex_box_flagged_and_horizontal_allowed", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`badFlex = Box([Text("Bad")], null, null, null, null, null, null, null, null, 1)`,
			`okFlex = Box([Text("Ok")], null, null, null, null, null, null, null, null, 1)`,
			`zeroFlex = Box([Text("Zero")], null, null, null, null, null, null, null, null, 0)`,
			`root = Col([badFlex, Row([okFlex]), zeroFlex])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 1 {
			t.Fatalf("expected 1 vertical flex Box diagnostic, got %+v", report.Degraded)
		}
		d := report.Degraded[0]
		if d.Statement != "badFlex" || d.Component != "Box" || d.Property != "flex" {
			t.Fatalf("unexpected vertical flex diagnostic: %+v", d)
		}
	})

	t.Run("incremental_update_filters_untouched_base_wiring_diagnostics", func(t *testing.T) {
		baseBatch := []string{
			`$dead = ""`,
			`oldInput = Input($dead, "Dead")`,
			`title = Title("Old", "lg")`,
			`root = Col([title, oldInput])`,
		}
		baseRaw := buildStatementViewJSON(t, baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"title"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}

		cleanUpdate := buildStatementViewJSON(t, baseBatch, []string{`title = Title("New", "lg")`})
		report, err := validateStatementCandidate(cleanUpdate, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected untouched base wiring diagnostic filtered out, got %+v", report.Degraded)
		}

		badUpdate := buildStatementViewJSON(t, baseBatch, []string{`title = Box([Text("Flex")], null, null, null, null, null, null, null, null, 1)`})
		report, err = validateStatementCandidate(badUpdate, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate: %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Statement != "title" || report.Degraded[0].Property != "flex" {
			t.Fatalf("expected new vertical flex diagnostic on title, got %+v", report.Degraded)
		}
	})

	t.Run("wiring_diagnostics_capped_at_32", func(t *testing.T) {
		stmts := []string{`root = Col([Text("Only root")])`}
		for i := range 45 {
			stmts = append(stmts, fmt.Sprintf(`orphan%d = Card([Text("O%d")])`, i, i))
		}
		raw := buildStatementViewJSON(t, stmts)
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != maxWiringDiagnostics {
			t.Fatalf("expected %d capped wiring diagnostics, got %d", maxWiringDiagnostics, len(report.Degraded))
		}
	})
}
