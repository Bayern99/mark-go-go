package genui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func TestWiringDiagnosticsWriteOnlyAndSelfStyleState(t *testing.T) {
	t.Run("write_only_bound_control_and_action_state", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		rawSelfToggle := statementCandidate(t, "{}", []string{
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

		rawLiveChain := statementCandidate(t, "{}", []string{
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

		rawDeadChain := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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
		raw := statementCandidate(t, "{}", []string{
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

	t.Run("vertical_flex_box_not_flagged_as_false_positive", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`vertFlex = Box([Text("Vert")], null, null, null, null, null, null, null, null, 1)`,
			`horizFlex = Box([Text("Horiz")], null, null, null, null, null, null, null, null, 1)`,
			`zeroFlex = Box([Text("Zero")], null, null, null, null, null, null, null, null, 0)`,
			`root = Col([vertFlex, Row([horizFlex]), zeroFlex])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for vertical flex Box, got %+v", report.Degraded)
		}
	})

	t.Run("incremental_update_filters_untouched_base_wiring_diagnostics", func(t *testing.T) {
		baseBatch := []string{
			`$dead = ""`,
			`oldInput = Input($dead, "Dead")`,
			`title = Title("Old", "lg")`,
			`root = Col([title, oldInput])`,
		}
		baseRaw := statementCandidate(t, "{}", baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"title"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}

		cleanUpdate := statementCandidate(t, "{}", baseBatch, []string{`title = Title("New", "lg")`})
		report, err := validateStatementCandidateContext(context.Background(), cleanUpdate, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("expected untouched base wiring diagnostic filtered out, got %+v", report.Degraded)
		}

		badUpdate := statementCandidate(t, "{}", baseBatch, []string{`title = Button("Cond", $dead == "" ? @Set($dead, "x") : null)`})
		report, err = validateStatementCandidateContext(context.Background(), badUpdate, base)
		if err != nil {
			t.Fatalf("validateStatementCandidate: %v", err)
		}
		hasCondNull := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "title" && d.Component == "Button" && d.Property == "action"
		})
		if !hasCondNull {
			t.Fatalf("expected new conditional null action diagnostic on title, got %+v", report.Degraded)
		}
	})

	t.Run("wiring_diagnostics_capped_at_32", func(t *testing.T) {
		stmts := []string{`root = Col([Text("Only root")])`}
		for i := range 45 {
			stmts = append(stmts, fmt.Sprintf(`orphan%d = Card([Text("O%d")])`, i, i))
		}
		raw := statementCandidate(t, "{}", stmts)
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
		baseRaw := statementCandidate(t, "{}", baseBatch)
		base, err := readStatementBase(string(baseRaw), []string{"root"})
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}

		updatedRoot := statementCandidate(t, "{}", baseBatch, []string{`root = Col([Title("New", "lg"), legacyMissing])`})
		report, err := validateStatementCandidateContext(context.Background(), updatedRoot, base)
		if err != nil {
			t.Fatalf("validateStatementCandidateContext(context.Background(), updatedRoot): %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("untouched legacyMissing unresolved ref leaked onto root: %+v", report.Degraded)
		}

		newMissRoot := statementCandidate(t, "{}", baseBatch, []string{`root = Col([Title("New", "lg"), legacyMissing, Text("" + freshMiss)])`})
		report, err = validateStatementCandidateContext(context.Background(), newMissRoot, base)
		if err != nil {
			t.Fatalf("validateStatementCandidateContext(context.Background(), newMissRoot): %v", err)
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
		badRaw := statementCandidate(t, "{}", []string{
			`rows = [{note: "OK"}, {note: null}]`,
			`filtered = @Where(rows, "r", @Lower(r.note) == "ok")`,
			`root = Col([Text(@Count(filtered))])`,
		})
		_, err := validateStatementCandidateContext(context.Background(), badRaw, nil)
		assertValidationCode(t, err, "FAILED_CALCULATION")

		goodRaw := statementCandidate(t, "{}", []string{
			`rows = [{note: "OK"}, {note: null}]`,
			`filtered = @Where(rows, "r", @Lower("" + r.note) == "ok")`,
			`root = Col([Text(@Count(filtered))])`,
		})
		report, err := validateStatementCandidateContext(context.Background(), goodRaw, nil)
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

		raw := statementCandidate(t, "{}", stmts)
		start := time.Now()
		report, err := validateStatementCandidateContext(context.Background(), raw, nil)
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

		raw := statementCandidate(t, "{}", stmts)
		report, err := validateStatementCandidateContext(context.Background(), raw, nil)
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
		badRaw := statementCandidate(t, "{}", stmtsWithBadAction)
		_, badErr := validateStatementCandidateContext(context.Background(), badRaw, nil)
		assertValidationCode(t, badErr, "INVALID_ACTION")
	})
}

func TestWiringDiagnosticsExemptionsAndHardGates(t *testing.T) {
	t.Run("bound_in_submitted_form_exempt_from_write_only_state", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$name = ""`,
			`$email = ""`,
			`$submitted = false`,
			`signupForm = Form([Input($name, "Name", null, null, {required: true}), Input($email, "Email", null, null, {required: true, email: true}), Button("Register", @Submit(@Set($submitted, true)))])`,
			`root = Col([signupForm, Text($submitted ? "Submitted" : "Pending")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(report.Degraded) != 0 {
			t.Fatalf("form payload fields bound inside submitted Form must emit 0 diagnostics, got %+v", report.Degraded)
		}
		if report.FormCount != 1 {
			t.Fatalf("FormCount = %d, want 1", report.FormCount)
		}
	})

	t.Run("constructive_wording_never_advises_removing_interactive_state", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$q = ""`,
			`$tab = "a"`,
			`search = Input($q, "Search")`,
			`tabBtn = Button("A", @Set($tab, "a"), $tab == "a" ? "solid" : "outline")`,
			`root = Col([search, tabBtn, Text("Static")])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		const wantPhrase = "connect it to displayed content, filtered data, or a Form @Submit action"
		var sawWriteOnly, sawSelfStyle bool
		for _, d := range report.Degraded {
			if d.Component != "State" {
				continue
			}
			if strings.Contains(strings.ToLower(d.Message), "or remove it") {
				t.Fatalf("state diagnostic must not suggest removing interactive state: %q", d.Message)
			}
			if !strings.Contains(d.Message, wantPhrase) {
				t.Fatalf("state diagnostic missing constructive guidance %q: %q", wantPhrase, d.Message)
			}
			if d.Property == "$q" {
				sawWriteOnly = true
			}
			if d.Property == "$tab" {
				sawSelfStyle = true
			}
		}
		if !sawWriteOnly || !sawSelfStyle {
			t.Fatalf("expected both write-only and self-style diagnostics, got %+v", report.Degraded)
		}
	})

	t.Run("action_hazards_toggle_inversion_and_post_mutate_count_plus_one", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$pins = ["a"]`,
			`$notice = ""`,
			`$items = ["x"]`,
			`pinBtn = Button("Pin", Action([@Set($pins, @Toggle($pins, "a")), @Set($notice, @Includes($pins, "a") ? "Removed pin" : "Pinned item")]))`,
			`addBtn = Button("Add", Action([@Set($items, @Append($items, "item-" + (@Count($items) + 1))), @Set($notice, "Added #" + (@Count($items) + 1))]))`,
			`root = Col([pinBtn, addBtn, Text($notice), Text(@Count($pins)), Text(@Count($items))])`,
		})
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasToggle := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "pinBtn" && d.Component == "Action" && d.Property == string(openuilang.ActionHazardToggleNoticeInversion)
		})
		hasCountPlusOne := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "addBtn" && d.Component == "Action" && d.Property == string(openuilang.ActionHazardPostMutateCountPlusOne)
		})
		if !hasToggle || !hasCountPlusOne {
			t.Fatalf("expected both ActionHazards diagnostics, got %+v", report.Degraded)
		}
	})

	t.Run("unruled_submit_form_diagnosed_and_ruled_form_clean", func(t *testing.T) {
		unruled := statementCandidate(t, "{}", []string{
			`$title = ""`,
			`$saved = false`,
			`entryForm = Form([Input($title, "Title"), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([entryForm, Text($saved)])`,
		})
		rep, err := CheckCandidate(context.Background(), unruled)
		if err != nil {
			t.Fatalf("CheckCandidate(unruled): %v", err)
		}
		hasUnruled := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "entryForm" && d.Component == "Form" && d.Property == "rules" && strings.Contains(d.Message, "rules")
		})
		if !hasUnruled {
			t.Fatalf("expected UnruledSubmitForms diagnostic, got %+v", rep.Degraded)
		}

		ruled := statementCandidate(t, "{}", []string{
			`$title = ""`,
			`$saved = false`,
			`entryForm = Form([Input($title, "Title", null, null, {required: true}), Button("Save", @Submit(@Set($saved, true)))])`,
			`root = Col([entryForm, Text($saved)])`,
		})
		repRuled, err := CheckCandidate(context.Background(), ruled)
		if err != nil {
			t.Fatalf("CheckCandidate(ruled): %v", err)
		}
		if len(repRuled.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for ruled Form, got %+v", repRuled.Degraded)
		}
	})

	t.Run("conditional_null_action_and_unknown_component_diagnosed", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$ready = true`,
			`$count = 0`,
			`saveBtn = Button("Save", $ready ? @Set($count, $count + 1) : null)`,
			`badComp = MysteryWidget("hello")`,
			`root = Col([saveBtn, badComp, Text($count)])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasCondNull := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "saveBtn" && d.Component == "Button" && d.Property == "action" && strings.Contains(d.Message, "disabled: true")
		})
		hasUnknown := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "badComp" && d.Component == "MysteryWidget" && d.Property == "component"
		})
		if !hasCondNull || !hasUnknown {
			t.Fatalf("expected ConditionalNullActionButtons and UnknownComponents diagnostics, got %+v", rep.Degraded)
		}
	})

	t.Run("invalid_syntax_hard_rejected_with_exact_location", func(t *testing.T) {
		cases := []struct {
			name       string
			stmts      []string
			wantSubstr []string
		}{
			{
				name:       "unclosed_paren",
				stmts:      []string{`card = Text("hello"`, `root = Col([card])`},
				wantSubstr: []string{"[card]", "line 1 col", "("},
			},
			{
				name:       "mismatched_bracket",
				stmts:      []string{`root = Col([Text("hi")})`},
				wantSubstr: []string{"[root]", "line 1 col"},
			},
			{
				name:       "lowercase_helper_call",
				stmts:      []string{`root = Col([myHelper("hi")])`},
				wantSubstr: []string{"[root]", "line 1 col", "myHelper"},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				raw := statementCandidate(t, "{}", tc.stmts)
				rep, err := validateStatementCandidateContext(context.Background(), raw, nil)
				assertValidationCode(t, err, "INVALID_SYNTAX")
				if rep.SyntaxIssueCount == 0 {
					t.Fatalf("expected SyntaxIssueCount > 0")
				}
				for _, want := range tc.wantSubstr {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("INVALID_SYNTAX error missing %q: %s", want, err.Error())
					}
				}
			})
		}
	})

	t.Run("empty_view_hard_rejected", func(t *testing.T) {
		cases := []struct {
			name  string
			stmts []string
		}{
			{name: "empty_col", stmts: []string{`root = Col([])`}},
			{name: "nested_empty_containers", stmts: []string{`root = Col([Card([])])`}},
			{name: "unresolved_only_root", stmts: []string{`root = Col([missingBlock])`}},
			{name: "unknown_only_root", stmts: []string{`root = Col([Sparkle("x")])`}},
			{name: "root_is_unknown_component", stmts: []string{`root = Sparkle("x")`}},
			{name: "root_is_unresolved_ref", stmts: []string{`root = missingRoot`}},
			{name: "root_is_null", stmts: []string{`root = null`}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				raw := statementCandidate(t, "{}", tc.stmts)
				_, err := validateStatementCandidateContext(context.Background(), raw, nil)
				assertValidationCode(t, err, "EMPTY_VIEW")
			})
		}
	})
}

func TestWiringWriteOnlyZeroFPRefinements(t *testing.T) {
	t.Run("line_through_checkbox_exempt_standalone_and_with_reset", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$step1 = false`,
			`$step2 = false`,
			`c1 = Checkbox($step1, "Pack passport", lineThrough: true)`,
			`c2 = Checkbox($step2, "Charge laptop", true)`,
			`resetBtn = Button("Reset checklist", @Reset($step1, $step2))`,
			`root = Col([c1, c2, resetBtn])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(rep.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for lineThrough Checkboxes, got %+v", rep.Degraded)
		}
	})

	t.Run("line_through_checkbox_written_by_set_still_flagged", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$done = false`,
			`root = Col([Checkbox($done, "Task", lineThrough: true), Button("Mark", @Set($done, true))])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasState := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Component == "State" && d.Property == "$done" && strings.Contains(d.Message, "never read")
		})
		if !hasState {
			t.Fatalf("expected State.write_only when lineThrough Checkbox is also written by @Set, got %+v", rep.Degraded)
		}
	})

	t.Run("non_line_through_standalone_checkbox_still_flagged", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$opt = false`,
			`root = Col([Checkbox($opt, "Enable option"), Text("Static")])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		hasState := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Component == "State" && d.Property == "$opt" && strings.Contains(d.Message, "never read")
		})
		if !hasState {
			t.Fatalf("expected non-lineThrough Checkbox to remain flagged, got %+v", rep.Degraded)
		}
	})

	t.Run("non_search_unruled_textarea_and_note_fields_cleared_by_action_exempt", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$scratch = ""`,
			`$note = ""`,
			`$memo = ""`,
			`notes = TextArea($scratch, "Scratchpad", "Write personal notes")`,
			`noteInput = Input($note, "Quick note")`,
			`memoInput = Input($memo, "Personal", placeholder: "Optional memo")`,
			`clearBtn = Button("Clear", Action([@Set($scratch, ""), @Reset($note, $memo)]))`,
			`root = Col([notes, noteInput, memoInput, clearBtn])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		if len(rep.Degraded) != 0 {
			t.Fatalf("expected 0 diagnostics for cleared non-search unruled TextArea/note fields, got %+v", rep.Degraded)
		}
	})

	t.Run("search_and_filter_inputs_and_dead_choice_controls_still_flagged", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$q1 = ""`,
			`$q2 = ""`,
			`$cat = "all"`,
			`$tab = "a"`,
			`$radio = "x"`,
			`$slider = 5`,
			`searchForm = Form([Input($q1, "Search docs"), Input($q2, "Query", placeholder: "Filter by keyword")])`,
			`clearBtn = Button("Clear", Action([@Reset($q1), @Set($q2, "")]))`,
			`root = Col([searchForm, clearBtn, Select($cat, ["all", "work"]), SegmentedControl($tab, ["a", "b"]), RadioGroup($radio, ["x", "y"]), Slider($slider, 0, 10, 1)])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		for _, wantVar := range []string{"$q1", "$q2", "$cat", "$tab", "$radio", "$slider"} {
			found := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
				return d.Component == "State" && d.Property == wantVar && strings.Contains(d.Message, "never read")
			})
			if !found {
				t.Fatalf("expected dead %s to remain flagged in %+v", wantVar, rep.Degraded)
			}
		}
	})
}

func TestWiringSearchDeadFormAndCheckboxExemptions(t *testing.T) {
	t.Run("expanded_search_labels_cjk_and_var_names_flagged", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$a = ""`,
			`$b = ""`,
			`$c = ""`,
			`$d = ""`,
			`$e = ""`,
			`$q = ""`,
			`$search = ""`,
			`$query = ""`,
			`$filter = ""`,
			`$find = ""`,
			`$keyword = ""`,
			`f1 = TextArea($a, "Find items")`,
			`f2 = TextArea($b, "搜索")`,
			`f3 = TextArea($c, "Notes", placeholder: "查找或筛选内容")`,
			`f4 = Input($d, "Note", placeholder: "Lookup code")`,
			`f5 = Input($e, "Comment", placeholder: "Match pattern")`,
			`v1 = TextArea($q, "Scratchpad")`,
			`v2 = TextArea($search, "Scratchpad")`,
			`v3 = TextArea($query, "Scratchpad")`,
			`v4 = TextArea($filter, "Scratchpad")`,
			`v5 = TextArea($find, "Scratchpad")`,
			`v6 = TextArea($keyword, "Scratchpad")`,
			`clearAll = Button("Clear", @Reset($a, $b, $c, $d, $e, $q, $search, $query, $filter, $find, $keyword))`,
			`root = Col([f1, f2, f3, f4, f5, v1, v2, v3, v4, v5, v6, clearAll])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		for _, wantVar := range []string{"$a", "$b", "$c", "$d", "$e", "$q", "$search", "$query", "$filter", "$find", "$keyword"} {
			found := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
				return d.Component == "State" && d.Property == wantVar && strings.Contains(d.Message, "never read")
			})
			if !found {
				t.Fatalf("expected search/filter state %s to be flagged in %+v", wantVar, rep.Degraded)
			}
		}
	})

	t.Run("dead_unsubmitted_form_and_ruled_inputs_flagged", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$name = ""`,
			`$bio = ""`,
			`$start = ""`,
			`$ruledNote = ""`,
			`$ruledArea = ""`,
			`$due = ""`,
			`deadForm = Form([Input($name, "Full Name"), TextArea($bio, "Notes"), DatePicker($start, "Start Date"), Button("Reset", @Reset($name, $bio, $start))])`,
			`reqNote = Input($ruledNote, "Quick Note", rules: {required: true})`,
			`reqArea = TextArea($ruledArea, "Draft", rules: {minLength: 5})`,
			`duePicker = DatePicker($due, "Target Date")`,
			`clearOther = Button("Clear", @Reset($ruledNote, $ruledArea, $due))`,
			`root = Col([deadForm, reqNote, reqArea, duePicker, clearOther])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		for _, wantVar := range []string{"$name", "$bio", "$start", "$ruledNote", "$ruledArea", "$due"} {
			found := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
				return d.Component == "State" && d.Property == wantVar && strings.Contains(d.Message, "never read")
			})
			if !found {
				t.Fatalf("expected dead/ruled/unsubmitted-form state %s to be flagged in %+v", wantVar, rep.Degraded)
			}
		}
	})

	t.Run("template_checkbox_line_through_in_hidden_branch_exempt", func(t *testing.T) {
		raw := statementCandidate(t, "{}", []string{
			`$tab = "a"`,
			`$step1 = false`,
			`$step2 = false`,
			`$step3 = false`,
			`zeroArgTask() = Checkbox($step1, "Pack passport", lineThrough: true)`,
			`TaskRow(checked, label) = Checkbox(checked, label, lineThrough: true)`,
			`PlainTask(checked, label) = Checkbox(checked, label)`,
			`hiddenPanel = Col([zeroArgTask(), TaskRow($step2, "Charge laptop"), PlainTask($step3, "Plain option")])`,
			`root = Col([SegmentedControl($tab, ["a", "b"]), $tab == "a" ? Text("Overview") : hiddenPanel])`,
		})
		rep, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Fatalf("CheckCandidate: %v", err)
		}
		for _, exemptVar := range []string{"$step1", "$step2"} {
			if slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
				return d.Component == "State" && d.Property == exemptVar
			}) {
				t.Fatalf("lineThrough Checkbox %s inside template in hidden branch must be exempt: %+v", exemptVar, rep.Degraded)
			}
		}
		hasStep3 := slices.ContainsFunc(rep.Degraded, func(d DegradedProperty) bool {
			return d.Component == "State" && d.Property == "$step3" && strings.Contains(d.Message, "never read")
		})
		if !hasStep3 {
			t.Fatalf("non-lineThrough Checkbox $step3 inside template must still be flagged: %+v", rep.Degraded)
		}
	})
}
