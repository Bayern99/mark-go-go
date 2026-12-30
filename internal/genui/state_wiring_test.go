package genui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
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
			return d.Statement == "bumpBtn" && d.Property == "$clicks" && d.Component == "State" && strings.Contains(d.Message, "never read")
		})
		if !hasClicks {
			t.Fatalf("$clicks only read in its own @Set RHS must be flagged as write-only: %+v", report.Degraded)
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

	t.Run("self_referential_toggle_and_dead_vs_live_state_chains", func(t *testing.T) {
		rawSelfToggle := buildStatementViewJSON(t, []string{
			`$tags = ["x"]`,
			`tagBtn = Button("Urgent", @Set($tags, @Toggle($tags, "x")), @Includes($tags, "x") ? "solid" : "ghost")`,
			`root = Col([tagBtn, Text("Static")])`,
		})
		report, err := CheckCandidate(context.Background(), rawSelfToggle)
		if err != nil {
			t.Fatalf("CheckCandidate(selfToggle): %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Property != "$tags" || !strings.Contains(report.Degraded[0].Message, "only styles") {
			t.Fatalf("expected self-style-only diagnostic for $tags, got %+v", report.Degraded)
		}

		rawLiveChain := buildStatementViewJSON(t, []string{
			`$draft = ""`,
			`$items = []`,
			`draftInput = Input($draft, "Draft")`,
			`addBtn = Button("Add", @Set($items, @Append($items, $draft)))`,
			`root = Col([draftInput, addBtn, Text(@Count($items))])`,
		})
		report, err = CheckCandidate(context.Background(), rawLiveChain)
		if err != nil {
			t.Fatalf("CheckCandidate(liveChain): %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for live state chain, got %+v", report.Degraded)
		}

		rawDeadChain := buildStatementViewJSON(t, []string{
			`$draft = ""`,
			`$items = []`,
			`draftInput = Input($draft, "Draft")`,
			`addBtn = Button("Add", @Set($items, @Append($items, $draft)))`,
			`root = Col([draftInput, addBtn, Text("Static")])`,
		})
		report, err = CheckCandidate(context.Background(), rawDeadChain)
		if err != nil {
			t.Fatalf("CheckCandidate(deadChain): %v", err)
		}
		hasDraft := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Property == "$draft" && d.Component == "State" && strings.Contains(d.Message, "never read")
		})
		hasItems := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Property == "$items" && d.Component == "State" && strings.Contains(d.Message, "never read")
		})
		if !hasDraft || !hasItems {
			t.Fatalf("expected write-only diagnostics for both $draft and $items, got %+v", report.Degraded)
		}
	})

	t.Run("pressable_background_self_style_only", func(t *testing.T) {
		raw := buildStatementViewJSON(t, []string{
			`$tab = "a"`,
			`tabA = Pressable([Text("Tab A")], @Set($tab, "a"), $tab == "a", 2, $tab == "a" ? "surface" : "transparent")`,
			`root = Col([tabA, Text("Static")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate(pressable): %v", err)
		}
		if len(report.Degraded) != 1 || report.Degraded[0].Property != "$tab" || !strings.Contains(report.Degraded[0].Message, "only styles") {
			t.Fatalf("expected self-style-only diagnostic for $tab, got %+v", report.Degraded)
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

	t.Run("incremental_update_on_root_does_not_leak_untouched_unresolved_statement", func(t *testing.T) {
		baseBatch := []string{
			`legacyMissing = Text("" + nopeIdent)`,
			`root = Col([Title("Old", "lg"), legacyMissing])`,
		}
		baseRaw := buildStatementViewJSON(t, baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"root"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}

		updatedRoot := buildStatementViewJSON(t, baseBatch, []string{`root = Col([Title("New", "lg"), legacyMissing])`})
		report, err := validateStatementCandidate(updatedRoot, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate(updatedRoot): %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("untouched legacyMissing unresolved ref leaked onto root: %+v", report.Degraded)
		}

		newMissRoot := buildStatementViewJSON(t, baseBatch, []string{`root = Col([Title("New", "lg"), legacyMissing, Text("" + freshMiss)])`})
		report, err = validateStatementCandidate(newMissRoot, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate(newMissRoot): %v", err)
		}
		hasFresh := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "root" && d.Component == "Reference" && d.Property == "freshMiss"
		})
		hasLegacy := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Property == "nopeIdent"
		})
		if !hasFresh || hasLegacy {
			t.Fatalf("expected only freshMiss on root, got %+v", report.Degraded)
		}
	})

	t.Run("where_predicate_dynamic_null_rejected_and_guarded_passes", func(t *testing.T) {
		badRaw := buildStatementViewJSON(t, []string{
			`rows = [{note: "OK"}, {note: null}]`,
			`filtered = @Where(rows, "r", @Lower(r.note) == "ok")`,
			`root = Col([Text(@Count(filtered))])`,
		})
		_, err := validateStatementCandidate(badRaw, nil)
		assertValidationCode(t, err, "FAILED_CALCULATION")

		goodRaw := buildStatementViewJSON(t, []string{
			`rows = [{note: "OK"}, {note: null}]`,
			`filtered = @Where(rows, "r", @Lower("" + r.note) == "ok")`,
			`root = Col([Text(@Count(filtered))])`,
		})
		report, err := validateStatementCandidate(goodRaw, nil)
		if err != nil {
			t.Fatalf("guarded @Where should pass, got: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("guarded @Where should have 0 degraded diagnostics, got %+v", report.Degraded)
		}
	})

	t.Run("large_valid_view_with_shared_sum_variant_buttons_passes_fast_without_false_diagnostics", func(t *testing.T) {
		const numVars = 60
		const numButtons = 3500
		stmts := make([]string, 0, numVars+3)
		for i := range numVars {
			stmts = append(stmts, fmt.Sprintf("$v%d = %d", i, i+1))
		}
		var sumExpr strings.Builder
		sumExpr.WriteString("allSum = $v0")
		for i := 1; i < numVars; i++ {
			fmt.Fprintf(&sumExpr, " + $v%d", i)
		}
		stmts = append(stmts, sumExpr.String())
		var rootExpr strings.Builder
		rootExpr.WriteString("root = Col([")
		for i := range numButtons {
			if i > 0 {
				rootExpr.WriteString(", ")
			}
			fmt.Fprintf(&rootExpr, `Button("B%d", @Set($v0, 1), allSum > 0 ? "solid" : "outline")`, i)
		}
		rootExpr.WriteString(", Text($v0)])")
		stmts = append(stmts, rootExpr.String())

		raw := buildStatementViewJSON(t, stmts)
		start := time.Now()
		report, err := validateStatementCandidate(raw, nil)
		if err != nil {
			t.Fatalf("large valid view rejected: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Fatalf("large valid view took too long: %s", elapsed)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics on large valid view, got %d (first: %+v)", len(report.Degraded), report.Degraded[0])
		}
	})

	t.Run("general_wiring_budget_exceeded_skips_incomplete_diagnostics_without_invalid_action", func(t *testing.T) {
		const n = 500
		stmts := make([]string, 0, n+4)
		for i := range n {
			stmts = append(stmts, fmt.Sprintf("$v%d = %d", i, i))
		}
		var sumExpr strings.Builder
		sumExpr.WriteString("allSum = $v0")
		for i := 1; i < n; i++ {
			fmt.Fprintf(&sumExpr, " + $v%d", i)
		}
		stmts = append(stmts, sumExpr.String())
		stmts = append(stmts, `unusedCard = Card([Text("Orphan")])`)
		var actExpr strings.Builder
		actExpr.WriteString(`root = Col([Button("Apply", Action([`)
		for i := range n {
			if i > 0 {
				actExpr.WriteString(", ")
			}
			fmt.Fprintf(&actExpr, "@Set($v%d, allSum)", i)
		}
		actExpr.WriteString(`])), Text($v0)])`)
		stmts = append(stmts, actExpr.String())

		raw := buildStatementViewJSON(t, stmts)
		report, err := validateStatementCandidate(raw, nil)
		if err != nil {
			t.Fatalf("general wiring budget exhaustion must not fail-closed with INVALID_ACTION, got: %v", err)
		}
		for _, d := range report.Degraded {
			if d.Component == "State" || d.Property == "orphan" {
				t.Fatalf("truncated wiring analysis emitted incomplete diagnostic: %+v", d)
			}
		}

		stmtsWithBadAction := append([]string(nil), stmts[:len(stmts)-1]...)
		stmtsWithBadAction = append(stmtsWithBadAction, strings.Replace(stmts[len(stmts)-1], `Text($v0)])`, `Button("Bad", @Toggle(["a"], "a")), Text($v0)])`, 1))
		badRaw := buildStatementViewJSON(t, stmtsWithBadAction)
		_, badErr := validateStatementCandidate(badRaw, nil)
		assertValidationCode(t, badErr, "INVALID_ACTION")
	})
}
