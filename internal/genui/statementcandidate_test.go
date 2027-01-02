package genui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func statementCandidate(t *testing.T, sources string, batches ...[]string) []byte {
	t.Helper()
	var messages []map[string]any
	for i, batch := range batches {
		kind := "updateComponents"
		body := map[string]any{"surfaceId": "view", "components": batch}
		if i == 0 {
			kind, body["catalogId"] = "createSurface", StatementCatalogID
		}
		messages = append(messages, map[string]any{"version": "1.0", kind: body})
	}
	raw, err := json.Marshal(map[string]any{"version": 3, "language": StatementLanguage, "sources": json.RawMessage(sources), "a2ui": messages})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func doubling(n int) []string {
	var out []string
	for i := 1; i <= n; i++ {
		out = append(out, "s"+strconv.Itoa(i)+" = Col([s"+strconv.Itoa(i-1)+", s"+strconv.Itoa(i-1)+"])")
	}
	return out
}

const oneSource = `{"overview": {"heading": "Overview", "occurrence": 1}}`

func TestAStatementCandidateIsAcceptedWhenItRendersWithFewFaults(t *testing.T) {
	for name, test := range map[string]struct {
		statements []string
		want       string
	}{
		"a valid view":                {[]string{`root = Col([lead, Slider($n, 0, 10)])`, `$n = 3`, `lead = Source(["overview"], [Text("n is " + $n)])`}, ""},
		"one faulty statement":        {[]string{`root = Col([lead, extra])`, `lead = Text("Kept")`, `extra = Sparkle("unknown")`}, ""},
		"one statement, three faults": {[]string{`root = Col([Text("Kept"), lead, Title()])`, `lead = Chart("bogus", "none", 3, 4)`}, ""},
		"a subtree shared many times": {append([]string{`root = Col([s30])`, `s0 = Source(["overview"], [Text("x")])`}, doubling(30)...), ""},
		"no root":                     {[]string{`lead = Text("Orphan")`}, "no root"},
		"too many faults":             {[]string{`root = Col([a, b, c, d])`, `a = Sparkle()`, `b = Glitter()`, `c = Shimmer()`}, "faulty statements"},
		"a source it does not own":    {[]string{`root = Col([Source(["budget"], [Text("Cost")])])`}, `"budget"`},
	} {
		err := ValidateCandidate(context.Background(), statementCandidate(t, oneSource, test.statements))
		switch {
		case test.want == "" && err != nil:
			t.Errorf("%s: rejected with %v", name, err)
		case test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, test.want)
		}
	}
}

func TestAStatementUpdateKeepsTheStatementsItDoesNotName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md.genui.json")
	saved := statementCandidate(t, oneSource, []string{`root = Col([lead, tail])`, `lead = Source(["overview"], [Text("Old")])`, `tail = Text("Stays")`})
	if err := os.WriteFile(path, saved, 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := ReadBaseView(path, []string{"lead"})
	if err != nil {
		t.Fatal(err)
	}
	update := func(statements ...string) json.RawMessage {
		raw, _ := json.Marshal([]any{map[string]any{"version": "1.0", "updateComponents": map[string]any{"surfaceId": "view", "components": statements}}})
		return raw
	}
	if _, _, err := base.Merge(update(`tail = Text("Changed")`), nil); err == nil || !strings.Contains(err.Error(), `"tail"`) {
		t.Errorf("an update of a statement it was not asked to replace gave %v", err)
	}
	if _, _, err := base.Merge(update("lead = Text(\"New\")\ntail = Text(\"Changed\")"), nil); err == nil {
		t.Error("a component holding two statements was accepted")
	}
	sources, merged, err := base.Merge(update(`lead = Source(["overview"], [Text("New"), more])`, `more = Caption("Added")`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !WritesStatements(merged) || len(sources) != 1 {
		t.Fatalf("merged %s with sources %v", merged, sources)
	}
	view := statementCandidate(t, oneSource)
	var file map[string]json.RawMessage
	_ = json.Unmarshal(view, &file)
	file["a2ui"] = merged
	whole, _ := json.Marshal(file)
	if err := ValidateCandidate(context.Background(), whole); err != nil {
		t.Fatal(err)
	}
	read, err := ReadStatementView(whole)
	if err != nil || len(read.Statements) != 2 || read.Statements[0][2] != `tail = Text("Stays")` {
		t.Errorf("the merged view lost a statement: %v %v", read, err)
	}
}

func TestThePromptForStatementsAsksForTheStatementFormat(t *testing.T) {
	full := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage}, nil, "/tmp/x")
	for _, want := range []string{StatementCatalogID, `Text(\u0022Title\u0022)`, `"version":"1.0","createSurface"`, "top-level version", "openui-lang statement", "Do not use the network", "Preserve facts exactly", "use a Table"} {
		if !strings.Contains(full, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if old := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT"}, nil, "/tmp/x"); strings.Contains(old, StatementCatalogID) || !strings.Contains(old, "ComparisonTable") {
		t.Error("a request without the statement language changed its prompt")
	}
}

var threeOversizedTexts = []string{
	`root = Col([latency, recall, cost])`,
	`latency = Card([Title("p95 latency", "md"), Text("23 ms", "xl", "success", "semibold")])`,
	`recall = Card([Title("Recall@10", "md"), Text("0.97", "xl")])`,
	`cost = Source(["overview"], [Text("$2,850 a month", "xl")])`,
}

func TestAStatementCandidateIsAcceptedWhenOptionalPropertiesHoldValuesTheCatalogDoesNotAllow(t *testing.T) {
	if err := ValidateCandidate(context.Background(), statementCandidate(t, oneSource, threeOversizedTexts)); err != nil {
		t.Fatalf("rejected with %v", err)
	}
}

func TestTheCandidateReportListsEachDegradedPropertyWithItsStatement(t *testing.T) {
	const oversized = `field "/size" expects one of ["xs", "sm", "md", "lg"] but got "xl"`
	for name, test := range map[string]struct {
		statements []string
		want       []DegradedProperty
	}{
		"one in each of three statements": {threeOversizedTexts, []DegradedProperty{
			{Statement: "latency", Component: "Text", Property: "size", Message: oversized},
			{Statement: "recall", Component: "Text", Property: "size", Message: oversized},
			{Statement: "cost", Component: "Text", Property: "size", Message: oversized},
		}},
		"the same property twice in a statement": {[]string{`root = Col([pair])`, `pair = Row([Text("23 ms", "xl"), Text("0.97", "xl")])`}, []DegradedProperty{
			{Statement: "pair", Component: "Text", Property: "size", Message: oversized},
		}},
		"a property of a component that is dropped": {[]string{`root = Col([Text("Kept"), chart])`, `chart = Chart("spiral", [{month: "Jan", cost: 1}], "month", ["cost"], "money")`}, nil},
		"properties of several components": {[]string{`root = Col([Badge("Late", "loud"), Row([Title("Costs", "huge")], 2, "middle"), Text("Struck", "md", "muted", "bold", "yes")])`}, []DegradedProperty{
			{Statement: "root", Component: "Badge", Property: "color", Message: `field "/color" expects one of ["neutral", "info", "success", "warning", "danger", "purple", "pink"] but got "loud"`},
			{Statement: "root", Component: "Title", Property: "size", Message: `field "/size" expects one of ["sm", "md", "lg", "xl", "2xl", "3xl"] but got "huge"`},
			{Statement: "root", Component: "Row", Property: "align", Message: `field "/align" expects one of ["start", "center", "end", "stretch", "baseline"] but got "middle"`},
			{Statement: "root", Component: "Text", Property: "weight", Message: `field "/weight" expects one of ["normal", "medium", "semibold"] but got "bold"`},
			{Statement: "root", Component: "Text", Property: "italic", Message: `field "/italic" expects boolean but got string`},
		}},
	} {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, test.statements))
		if err != nil {
			t.Errorf("%s: rejected with %v", name, err)
		}
		if !slices.Equal(report.Degraded, test.want) {
			t.Errorf("%s: degraded %+v, want %+v", name, report.Degraded, test.want)
		}
	}
}

func TestAStatementCandidateStillCountsTheStatementsItCannotDraw(t *testing.T) {
	oversized := threeOversizedTexts[1:]
	for name, test := range map[string]struct {
		statements []string
		want       string
	}{
		"unknown components":                         {[]string{`root = Col([a, b, c])`, `a = Sparkle("x")`, `b = Glitter("y")`, `c = Shimmer("z")`}, "3 faulty statements"},
		"missing required arguments":                 {[]string{`root = Col([a, b, c])`, `a = Text()`, `b = Badge()`, `c = Link("Docs")`}, "3 faulty statements"},
		"undefined references":                       {[]string{`root = Col([a, b, c])`}, "3 faulty statements"},
		"required properties of the wrong type":      {[]string{`root = Col([a, b, c])`, `a = Chart("spiral", [{month: "Jan", cost: 1}])`, `b = Title(12)`, `c = Slider($n, "low", 10)`, `$n = 3`}, "3 faulty statements"},
		"two faults beside degraded properties":      {append([]string{`root = Col([latency, recall, cost, a, b])`, `a = Sparkle("x")`, `b = Title(12)`}, oversized...), ""},
		"three faults beside degraded properties":    {append([]string{`root = Col([latency, recall, cost, a, b, c])`, `a = Sparkle("x")`, `b = Title(12)`, `c = Text()`}, oversized...), "3 faulty statements"},
		"a degraded property on a dropped component": {[]string{`root = Col([a, b, c])`, `a = Chart("spiral", [{month: "Jan", cost: 1}], "month", ["cost"], "money")`, `b = Glitter("y")`, `c = Shimmer("z")`}, "3 faulty statements"},
	} {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, test.statements))
		switch {
		case test.want == "" && err != nil:
			t.Errorf("%s: rejected with %v", name, err)
		case test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, test.want)
		case test.want != "" && len(report.Degraded) > 0:
			t.Errorf("%s: a rejected candidate reports %+v", name, report.Degraded)
		}
	}
}

func TestGenerationPromptDoesNotRepeatDirectionInLabelsAndNumbers(t *testing.T) {
	for _, language := range []string{"", StatementLanguage} {
		prompt := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: language}, nil, "generated")
		for _, want := range []string{"Do not repeat direction in both a label and a number", "take unsigned numbers", `a signed number takes a neutral label such as "change"`} {
			if !strings.Contains(prompt, want) {
				t.Errorf("language %q prompt lacks %q", language, want)
			}
		}
	}
}

func TestThePromptForStatementsKeepsNumberedStepsOutOfTheTimeline(t *testing.T) {
	full := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage}, nil, "/tmp/x")
	for _, want := range []string{"use a timeline List", "time or date as its marker", "use a numbered List"} {
		if !strings.Contains(full, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(full, "route steps, use a timeline List") {
		t.Error("the prompt still sends every ordered sequence to a timeline")
	}
	if old := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT"}, nil, "/tmp/x"); !strings.Contains(old, "route steps, use Timeline") || strings.Contains(old, "numbered List") {
		t.Error("a request without the statement language changed its prompt")
	}
}

func TestATableCellSourceIsDegradedWithItsStatement(t *testing.T) {
	for name, test := range map[string]struct {
		statements []string
		want       string
	}{
		"direct":          {[]string{`root = Col([Table(["Item", "Value"], [["Cable", Source(["overview"], [Text("6,000")])]])])`}, "root"},
		"variable":        {[]string{`root = Col([Table(["Item", "Value"], [["Cable", cell]])])`, `cell = Source(["overview"], [Text("6,000")])`}, "cell"},
		"each":            {[]string{`root = Col([Table(["Item", "Value"], @Each(["Cable"], "name", [name, Source(["overview"], [Text("6,000")])]))])`}, "root"},
		"named table":     {[]string{`root = Col([pricing])`, `pricing = Table(["A", "B"], [["Cable", Source(["overview"], [Text("6,000")])]])`}, "pricing"},
		"named rows":      {[]string{`root = Col([pricing])`, `rows = [["Cable", Source(["overview"], [Text("6,000")])]]`, `pricing = Table(["A", "B"], rows)`}, "pricing"},
		"nested row":      {[]string{`root = Col([Table(["Item", "Value"], [["Cable", Row([Source(["overview"], [Text("6,000")])])]])])`}, "root"},
		"popover trigger": {[]string{`root = Col([Table(["Item", "Value"], [["Cable", Popover(Source(["overview"], [Text("6,000")]), [Text("formula")])]])])`}, "root"},
		"nested table":    {[]string{`root = Col([Table(["Item", "Value"], [["Cable", Popover(Text("6,000"), [Table(["A"], [[Source(["overview"], [Text("6,000")])]])])]])])`}, "root"},
		"shared outside":  {[]string{`root = Col([cell, Table(["Item", "Value"], [["Cable", cell]])])`, `cell = Source(["overview"], [Text("6,000")])`}, "cell"},
		"shared dag cell": {append([]string{`root = Col([s8, Table(["Item", "Value"], [["Cable", cell]])])`, `cell = Source(["overview"], [Text("6,000")])`, `s0 = Col([cell])`}, doubling(8)...), "cell"},
	} {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, test.statements))
		if err != nil {
			t.Errorf("%s: rejected a cell Source instead of degrading it: %v", name, err)
			continue
		}
		found := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == test.want && d.Component == "Source" && d.Message != "" && strings.Contains(d.Message, "provenance")
		})
		if !found {
			t.Errorf("%s: degraded %+v, want a Source provenance entry for statement %q", name, report.Degraded, test.want)
		}
	}
	for name, statements := range map[string][]string{
		"table in source": {`root = Col([Source(["overview"], [Table(["Item", "Value"], [["Cable", "6,000"]])])])`},
		"popover source":  {`root = Col([Table(["Item", "Value"], [["Cable", Popover(Text("6,000"), [Source(["overview"], [Text("6,000 from the report")])])]])])`},
		"nested popover":  {`root = Col([Table(["Item", "Value"], [["Cable", Popover(Text("6,000"), [Table(["A"], [[Popover(Text("6,000"), [Source(["overview"], [Text("nested")])])]])])]])])`},
	} {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, statements))
		if err != nil {
			t.Errorf("%s: rejected a legal Source placement: %v", name, err)
		} else if len(report.Degraded) != 0 {
			t.Errorf("%s: a legal Source placement reported degraded entries: %+v", name, report.Degraded)
		}
	}
}

func TestASharedSubtreeWithATableCellSourceIsDegradedQuickly(t *testing.T) {
	statements := append([]string{`root = Col([s12, Table(["Item", "Value"], [["Cable", cell]])])`, `cell = Source(["overview"], [Text("6,000")])`, `s0 = Col([cell])`}, doubling(12)...)
	start := time.Now()
	report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, statements))
	if err != nil || !slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool { return d.Statement == "cell" }) {
		t.Fatalf("got report %+v err %v, want the shared cell Source degraded for cell", report.Degraded, err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("shared-subtree degradation took %s", time.Since(start))
	}
}

func TestRejectedPrompt379CellSourceCandidatesNowPassWithDegraded(t *testing.T) {
	for file, want := range map[string][]string{
		"testdata/table-cell-source-b2.genui.json": {"plan_a_name", "plan_a_items", "plan_b_name", "plan_b_items", "plan_b_sum", "plan_c_name", "plan_c_items"},
		"testdata/table-cell-source-b1.genui.json": {"comparison"},
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		report, err := CheckCandidate(context.Background(), raw)
		if err != nil {
			t.Errorf("%s: rejected with %v", file, err)
			continue
		}
		var got []string
		for _, d := range report.Degraded {
			if d.Component != "Source" || d.Statement == "" || d.Message == "" {
				t.Errorf("%s: unexpected degraded entry %+v", file, d)
			}
			got = append(got, d.Statement)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: degraded statements %v, want all %v", file, got, want)
		}
	}
}

func TestTableCellSourceDegradedFindsNestedSourcesAndSharedRowOwners(t *testing.T) {
	for name, test := range map[string]struct {
		statements []string
		want       []string
	}{
		"nested source statements": {
			[]string{`root = Col([Table(["A"], [[outer]])])`, `outer = Source(["overview"], [inner])`, `inner = Source(["overview"], [Text("6,000")])`},
			[]string{"outer", "inner"},
		},
		"inner table inside source popover": {
			[]string{
				`root = Col([Table(["A"], [[outer]])])`,
				`outer = Source(["overview"], [Popover(Text("1"), [popOnly, innerTable])])`,
				`popOnly = Source(["overview"], [Text("shown footer")])`,
				`innerTable = Table(["B"], [[inner]])`,
				`inner = Source(["overview"], [Text("inner cell")])`,
			},
			[]string{"outer", "inner"},
		},
		"two named tables sharing unnamed rows": {
			[]string{
				`root = Col([t1, t2])`,
				`rows = [["Cable", Source(["overview"], [Text("6,000")])]]`,
				`t1 = Table(["A"], rows)`,
				`t2 = Table(["A"], rows)`,
			},
			[]string{"t1", "t2"},
		},
	} {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, test.statements))
		if err != nil {
			t.Errorf("%s: rejected with %v", name, err)
			continue
		}
		var got []string
		for _, d := range report.Degraded {
			got = append(got, d.Statement)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: degraded statements %v, want %v", name, got, test.want)
		}
	}

	statements := append([]string{`root = Col([s20, Table(["Item", "Value"], [["Cable", cell]])])`, `cell = Source(["overview"], [Text("6,000")])`, `s0 = Col([cell])`}, doubling(20)...)
	start := time.Now()
	report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, statements))
	if err != nil || len(report.Degraded) != 1 || report.Degraded[0].Statement != "cell" {
		t.Fatalf("deep shared DAG: report %+v err %v", report.Degraded, err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("deep shared DAG with cell Source took %s", elapsed)
	}
}

func TestWriteViewObservesDegradedTableCellSourcesAndKeepsCandidateBytes(t *testing.T) {
	a2ui, err := json.Marshal([]any{map[string]any{"version": "1.0", "createSurface": map[string]any{"surfaceId": "view", "catalogId": StatementCatalogID, "components": []string{`root = Col([Table(["Item", "Value"], [["Cable", Source(["overview"], [Text("6,000")])]])])`}}}})
	if err != nil {
		t.Fatal(err)
	}
	viewPath := filepath.Join(t.TempDir(), "doc.md.genui.json")
	var events []map[string]any
	o := &Orchestrator{
		ViewPath: viewPath,
		Now:      time.Now,
		Observe: func(event string, payload any) {
			if event != "validation.result" {
				return
			}
			m, ok := payload.(map[string]any)
			if !ok {
				t.Errorf("validation.result payload is %T", payload)
				return
			}
			events = append(events, m)
		},
	}
	run := &orchestratorRun{orchestrator: o}
	content, _, err := run.assembleAndValidate(context.Background(), map[string]AgentSource{"overview": {Heading: "Overview", Occurrence: 1}}, json.RawMessage(a2ui))
	if err != nil {
		t.Fatalf("assembleAndValidate failed on a degraded cell Source: %v", err)
	}
	if err := run.commitView(context.Background(), content); err != nil {
		t.Fatalf("commitView failed on a degraded cell Source: %v", err)
	}
	if len(events) != 1 || events[0]["ok"] != true {
		t.Fatalf("validation.result events = %+v, want one ok result", events)
	}
	degraded, ok := events[0]["degraded"].([]DegradedProperty)
	if !ok || len(degraded) == 0 {
		t.Fatalf("validation.result degraded = %#v, want non-empty []DegradedProperty", events[0]["degraded"])
	}
	saved, err := os.ReadFile(viewPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `Source([\"overview\"]`) {
		t.Error("saved view rewrote the Source out of the cell")
	}
}

func TestOnlyANewStatementViewForARequestGetsTheAnswerShapeRules(t *testing.T) {
	path := writeStatementBase(t, "Compare the options", []string{`root = Col([lead])`, `lead = Source(["overview"], [Text("Old")])`})
	base, err := ReadBaseView(path, []string{"lead"})
	if err != nil {
		t.Fatal(err)
	}
	shape := []string{"inside a Source", "A simple lookup may be that sentence alone and takes no control, even when the document holds numbers or ranges to explore", "state what would change the answer", "change one cause and see the effect"}
	for _, tc := range []struct {
		name string
		req  GenerateRequest
		base *BaseView
		want bool
	}{
		{"statements with a request", GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage, Request: "Which plan fits the budget?"}, nil, true},
		{"statements without a request", GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage}, nil, false},
		{"statements with a blank request", GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage, Request: "  \n"}, nil, false},
		{"catalog view with a request", GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Request: "Which plan fits the budget?"}, nil, false},
		{"statement update", GenerateRequest{Text: "# Overview\n", Mode: "update", Format: "FORMAT", Language: StatementLanguage, Reason: UpdateRefine, Request: "Compare the options", Instruction: "Split the fees", ReplaceIDs: []string{"lead"}}, base, false},
		{"statement refresh", GenerateRequest{Text: "# Overview\n", Mode: "update", Format: "FORMAT", Language: StatementLanguage, Reason: UpdateRefresh, Request: "Compare the options"}, base, false},
	} {
		prompt := GenerationPrompt(tc.req, tc.base, "generated")
		if !strings.Contains(prompt, "Keep a missing value unknown") {
			t.Errorf("%s: prompt lacks the missing-value rule", tc.name)
		}
		for _, rule := range shape {
			if got := strings.Contains(prompt, rule); got != tc.want {
				t.Errorf("%s: has %q = %v, want %v", tc.name, rule, got, tc.want)
			}
		}
		for _, leak := range []string{"28.4%", "阅读速度", "排练厅", "三对二", "调试", "预算"} {
			if strings.Contains(prompt, leak) {
				t.Errorf("%s: prompt leaked evaluation wording %q", tc.name, leak)
			}
		}
	}
}

func TestThePromptForStatementsTurnsATableByItsColumnCount(t *testing.T) {
	full := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT", Language: StatementLanguage}, nil, "/tmp/x")
	if strings.Contains(full, "one row per subject and one column per shared attribute") {
		t.Error("the prompt still fixes one row per subject however many attributes there are")
	}
	for _, want := range []string{"about five columns or fewer", "one row per attribute and one column per subject", "keeping every relevant subject and attribute"} {
		if !strings.Contains(full, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if old := GenerationPrompt(GenerateRequest{Text: "# Doc", Mode: "full", Format: "FORMAT"}, nil, "/tmp/x"); !strings.Contains(old, "ComparisonTable with one row per subject and one column per shared attribute") {
		t.Error("a request without the statement language changed its table rule")
	}
}

func TestParserBindingAndMissingRequiredErrorsSurfacedIntoDegraded(t *testing.T) {
	t.Run("unknown_prop_preserves_did_you_mean", func(t *testing.T) {
		report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, []string{
			`root = Col([Title("Storage migration", siz: "xl")])`,
		}))
		if err != nil {
			t.Fatalf("CheckCandidate rejected single unknown-prop: %v", err)
		}
		found := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "root" && d.Component == "Title" && d.Property == "siz" && strings.Contains(d.Message, `did you mean "size"`)
		})
		if !found {
			t.Fatalf("expected unknown-prop diagnostic with did you mean suggestion, got %+v", report.Degraded)
		}
	})

	t.Run("duplicate_prop_positional_after_named_and_missing_required_surfaced", func(t *testing.T) {
		cases := []struct {
			name       string
			stmts      []string
			wantComp   string
			wantSubstr string
		}{
			{
				name:       "duplicate_prop",
				stmts:      []string{`root = Col([Title("Hello", size: "md", size: "lg")])`},
				wantComp:   "Title",
				wantSubstr: "duplicate",
			},
			{
				name:       "positional_after_named",
				stmts:      []string{`root = Col([Title(text: "Hello", "lg")])`},
				wantComp:   "Title",
				wantSubstr: "positional argument",
			},
			{
				name:       "single_missing_required",
				stmts:      []string{`root = Col([Text("Kept"), Title()])`},
				wantComp:   "Title",
				wantSubstr: "missing required",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				report, err := CheckCandidate(context.Background(), statementCandidate(t, oneSource, tc.stmts))
				if err != nil {
					t.Fatalf("%s rejected: %v", tc.name, err)
				}
				found := slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
					return d.Component == tc.wantComp && strings.Contains(d.Message, tc.wantSubstr)
				})
				if !found {
					t.Fatalf("%s missing degraded entry with %q, got %+v", tc.name, tc.wantSubstr, report.Degraded)
				}
			})
		}
	})
}

func TestEmptyContainerWithMissingRequiredErrorRejectedAsEmptyView(t *testing.T) {
	for name, stmts := range map[string][]string{
		"card_with_empty_text": {`root = Col([Card([Text()])])`},
		"col_with_dropped_chart": {
			`root = Col([chart])`,
			`chart = Chart("spiral", [{month: "Jan", cost: 1}], "month", ["cost"], "money")`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := validateStatementCandidateContext(context.Background(), statementCandidate(t, oneSource, stmts), nil)
			assertValidationCode(t, err, "EMPTY_VIEW")
		})
	}
}

func TestIncrementalUpdateSyntaxFilteringSurvivesLineShift(t *testing.T) {
	baseBatch := []string{
		`lead = Text("One line")`,
		`legacy = myHelper("old")`,
		`root = Col([lead, legacy])`,
	}
	baseRaw := statementCandidate(t, oneSource, baseBatch)
	base, err := readStatementBase(string(baseRaw), []string{"lead"})
	if err != nil {
		t.Fatalf("readStatementBase: %v", err)
	}
	multilineLead := "lead = Col([\n  Text(\"Line 1\"),\n  Text(\"Line 2\"),\n  Text(\"Line 3\")\n])"
	updatedRaw := statementCandidate(t, oneSource, baseBatch, []string{multilineLead})
	if _, err := validateStatementCandidateContext(context.Background(), updatedRaw, base); err != nil {
		t.Fatalf("expected untouched base syntax issue on shifted line to be filtered, got %v", err)
	}
}

func TestMultipleOptionalUnknownPropsDegradeWithoutFatalTooManyFaults(t *testing.T) {
	raw := statementCandidate(t, oneSource, []string{
		`a = Title("Heading", siz: "lg")`,
		`b = Card([Text("Body")], elevation: "high")`,
		`c = Row([Text("One"), Text("Two")], spacing: 2)`,
		`d = Badge("Ready", tone: "info")`,
		`root = Col([a, b, c, d])`,
	})
	rep, err := CheckCandidate(context.Background(), raw)
	if err != nil {
		t.Fatalf("4 optional unknown-prop usages must not fail with TOO_MANY_FAULTS: %v", err)
	}
	if len(rep.Degraded) != 4 {
		t.Fatalf("expected 4 degraded unknown-prop diagnostics, got %+v", rep.Degraded)
	}
	if len(BlockingDegraded(rep.Degraded)) != 4 {
		t.Fatalf("expected all 4 unknown-prop diagnostics to be blocking, got %+v", BlockingDegraded(rep.Degraded))
	}
}

func TestExcessiveUnknownPropsRejectedAsTooManyFaults(t *testing.T) {
	t.Run("15_hallucinated_unknown_props_across_statements_rejected", func(t *testing.T) {
		stmts := make([]string, 0, 16)
		refs := make([]string, 0, 15)
		for i := range 15 {
			id := "s" + strconv.Itoa(i)
			refs = append(refs, id)
			stmts = append(stmts, id+` = Text("Item `+strconv.Itoa(i)+`", hallucinated`+strconv.Itoa(i)+`: "bad")`)
		}
		stmts = append(stmts, `root = Col([`+strings.Join(refs, ", ")+`])`)
		rep, err := validateStatementCandidateContext(context.Background(), statementCandidate(t, oneSource, stmts), nil)
		assertValidationCode(t, err, "TOO_MANY_FAULTS")
		if len(rep.Degraded) != 0 {
			t.Fatalf("rejected candidate must not report degraded diagnostics, got %+v", rep.Degraded)
		}
	})

	t.Run("15_hallucinated_unknown_props_in_single_root_rejected", func(t *testing.T) {
		items := make([]string, 0, 15)
		for i := range 15 {
			items = append(items, `Text("Item `+strconv.Itoa(i)+`", bogus`+strconv.Itoa(i)+`: "x")`)
		}
		stmts := []string{`root = Col([` + strings.Join(items, ", ") + `])`}
		rep, err := validateStatementCandidateContext(context.Background(), statementCandidate(t, oneSource, stmts), nil)
		assertValidationCode(t, err, "TOO_MANY_FAULTS")
		if len(rep.Degraded) != 0 {
			t.Fatalf("rejected candidate must not report degraded diagnostics, got %+v", rep.Degraded)
		}
	})

}

func TestScanStatementMetricsSkipsShadowedTemplateParams(t *testing.T) {
	shadowedSrc := strings.Join([]string{
		`$x = ""`,
		`orphanForm = Form([Input($x, "X"), Button("Go", @Set($x, "y"))])`,
		`card(orphanForm) = Card([Text(orphanForm)])`,
		`root = Col([card("hello")])`,
	}, "\n")
	m := collectCandidateMetricsFromSource(shadowedSrc)
	if m.FormCount != 0 || m.InteractiveCount != 0 {
		t.Fatalf("shadowed template param must not inflate metrics: got FormCount=%d InteractiveCount=%d", m.FormCount, m.InteractiveCount)
	}

	unshadowedSrc := strings.Join([]string{
		`$x = ""`,
		`realForm = Form([Input($x, "X"), Button("Go", @Set($x, "y"))])`,
		`card(label) = Card([Text(label), realForm])`,
		`root = Col([card("hello")])`,
	}, "\n")
	m2 := collectCandidateMetricsFromSource(unshadowedSrc)
	if m2.FormCount != 1 || m2.InteractiveCount != 2 {
		t.Fatalf("unshadowed template reference should count metrics: got FormCount=%d InteractiveCount=%d", m2.FormCount, m2.InteractiveCount)
	}
}

func TestPartialStatementUpdateExemptsUntouchedLegacyIssues(t *testing.T) {
	ctx := context.Background()
	mustLegacyBase := func(t *testing.T, batch []string, replaceIDs ...string) (*BaseView, string) {
		t.Helper()
		baseRaw := statementCandidate(t, oneSource, batch)
		base, err := readStatementBase(string(baseRaw), replaceIDs)
		if err != nil {
			t.Fatalf("readStatementBase: %v", err)
		}
		return base, string(baseRaw)
	}

	t.Run("untouched_off_step_slider_and_mismatched_select_pass_without_blocking_degraded", func(t *testing.T) {
		baseBatch := []string{
			`$n = 2`,
			`$choice = 1`,
			`slider = Slider($n, 0, 10, 3)`,
			`picker = Select($choice, ["1", "2"])`,
			`lead = Source(["overview"], [Text("Old")])`,
			`root = Col([lead, slider, picker])`,
		}
		base, baseRaw := mustLegacyBase(t, baseBatch, "lead")
		baseReport, baseErr := validateStatementCandidateContext(ctx, []byte(baseRaw), nil)
		if baseErr != nil {
			t.Fatalf("base without exemption rejected: %v", baseErr)
		}
		if len(BlockingDegraded(baseReport.Degraded)) < 2 {
			t.Fatalf("base must contain blocking legacy control diagnostics, got %+v", baseReport.Degraded)
		}

		updatedRaw := statementCandidate(t, oneSource, baseBatch, []string{`lead = Source(["overview"], [Text("Adjusted")])`})
		report, err := validateStatementCandidateContext(ctx, updatedRaw, base)
		if err != nil {
			t.Fatalf("partial update rejected by untouched control diagnostics: %v", err)
		}
		if blocking := BlockingDegraded(report.Degraded); len(blocking) != 0 {
			t.Fatalf("partial update kept untouched blocking diagnostics: %+v", report.Degraded)
		}

		newFaultyUpdate := statementCandidate(t, oneSource, baseBatch, []string{
			`$m = 2`,
			`lead = Col([Slider($m, 0, 10, 3), Source(["overview"], [Text("Adjusted")])])`,
		})
		touchedReport, err := validateStatementCandidateContext(ctx, newFaultyUpdate, base)
		if err != nil {
			t.Fatalf("partial update with new touched off-step slider returned error: %v", err)
		}
		foundNewSlider := slices.ContainsFunc(touchedReport.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "lead" && d.Component == "Slider" && d.Property == "value"
		})
		if !foundNewSlider || len(BlockingDegraded(touchedReport.Degraded)) == 0 {
			t.Fatalf("expected new Slider control diagnostic on touched statement lead, got %+v", touchedReport.Degraded)
		}
	})

	t.Run("untouched_missing_source_passes_while_new_missing_source_fails", func(t *testing.T) {
		baseBatch := []string{
			`legacySrc = Source(["missingLegacy"], [Text("Legacy citation")])`,
			`lead = Source(["overview"], [Text("Old")])`,
			`root = Col([lead, legacySrc])`,
		}
		base, baseRaw := mustLegacyBase(t, baseBatch, "lead")
		_, baseErr := validateStatementCandidateContext(ctx, []byte(baseRaw), nil)
		assertValidationCode(t, baseErr, "MISSING_SOURCE")

		updatedRaw := statementCandidate(t, oneSource, baseBatch, []string{`lead = Source(["overview"], [Text("Adjusted")])`})
		if _, err := validateStatementCandidateContext(ctx, updatedRaw, base); err != nil {
			t.Fatalf("partial update rejected by pre-existing missing Source id: %v", err)
		}

		badUpdate := statementCandidate(t, oneSource, baseBatch, []string{
			`lead = Col([Source(["overview"], [Text("Adjusted")]), Source(["newMissing"], [Text("New citation")])])`,
		})
		_, err := validateStatementCandidateContext(ctx, badUpdate, base)
		assertValidationCode(t, err, "MISSING_SOURCE")
		if err != nil && !strings.Contains(err.Error(), `"newMissing"`) {
			t.Fatalf("error should name the new missing source, got %v", err)
		}

		reusedMissingUpdate := statementCandidate(t, oneSource, baseBatch, []string{
			`lead = Col([Source(["overview"], [Text("Adjusted")]), Source(["missingLegacy"], [Text("Copied missing citation")])])`,
		})
		_, err = validateStatementCandidateContext(ctx, reusedMissingUpdate, base)
		assertValidationCode(t, err, "MISSING_SOURCE")
		if err != nil && !strings.Contains(err.Error(), `"missingLegacy"`) {
			t.Fatalf("touched statement reusing legacy missing source must be rejected, got %v", err)
		}
	})

	t.Run("untouched_legacy_faults_unknown_props_and_unresolved_pass_while_new_ones_fail", func(t *testing.T) {
		baseBatch := []string{
			`f0 = Sparkle("a")`,
			`f1 = Glitter("b")`,
			`f2 = Shimmer("c")`,
			`f3 = Text()`,
			`f4 = Badge()`,
			`u0 = Title("a", bad0: "x")`,
			`u1 = Title("b", bad1: "x")`,
			`u2 = Title("c", bad2: "x")`,
			`u3 = Title("d", bad3: "x")`,
			`u4 = Title("e", bad4: "x")`,
			`u5 = Title("f", bad5: "x")`,
			`u6 = Title("g", bad6: "x")`,
			`r0 = Text(ghostAlpha)`,
			`r1 = Text(ghostBeta)`,
			`r2 = Text(ghostGamma)`,
			`legacyGroup = Col([f0, f1, f2, f3, f4, u0, u1, u2, u3, u4, u5, u6, r0, r1, r2])`,
			`body = Text("Kept")`,
			`lead = Source(["overview"], [Text("Old")])`,
			`root = Col([lead, body, legacyGroup])`,
		}
		base, baseRaw := mustLegacyBase(t, baseBatch, "lead")
		_, baseErr := validateStatementCandidateContext(ctx, []byte(baseRaw), nil)
		assertValidationCode(t, baseErr, "TOO_MANY_FAULTS")

		updatedRaw := statementCandidate(t, oneSource, baseBatch, []string{`lead = Source(["overview"], [Text("Adjusted")])`})
		report, err := validateStatementCandidateContext(ctx, updatedRaw, base)
		if err != nil {
			t.Fatalf("partial update rejected by untouched legacy faults: %v", err)
		}
		if blocking := BlockingDegraded(report.Degraded); len(blocking) != 0 {
			t.Fatalf("expected no blocking degraded from untouched legacy faults, got %+v", report.Degraded)
		}

		freshFaults := statementCandidate(t, oneSource, baseBatch, []string{
			`n0 = Sparkle("new0")`,
			`n1 = Glitter("new1")`,
			`n2 = Shimmer("new2")`,
			`lead = Col([n0, n1, n2, Source(["overview"], [Text("Adjusted")])])`,
		})
		_, err = validateStatementCandidateContext(ctx, freshFaults, base)
		assertValidationCode(t, err, "TOO_MANY_FAULTS")
	})

	t.Run("untouched_statement_with_newly_changed_shared_value_still_reports_new_diagnostic", func(t *testing.T) {
		baseBatch := []string{
			`$shared = 0`,
			`consumer = Col([Slider($shared, 0, 10, 3)])`,
			`lead = Source(["overview"], [Text("Old")])`,
			`root = Col([lead, consumer])`,
		}
		base, baseRaw := mustLegacyBase(t, baseBatch, "lead")
		baseReport, baseErr := validateStatementCandidateContext(ctx, []byte(baseRaw), nil)
		if baseErr != nil {
			t.Fatalf("base view rejected: %v", baseErr)
		}
		for _, d := range baseReport.Degraded {
			if d.Component == "Slider" {
				t.Fatalf("base should have on-step slider without Slider diagnostics, got %+v", baseReport.Degraded)
			}
		}

		changedShared := statementCandidate(t, oneSource, baseBatch, []string{`$shared = 2`})
		report, err := validateStatementCandidateContext(ctx, changedShared, base)
		if err != nil {
			t.Fatalf("update changing shared value rejected with error: %v", err)
		}
		if !slices.ContainsFunc(report.Degraded, func(d DegradedProperty) bool {
			return d.Statement == "consumer" && d.Component == "Slider" && d.Property == "value"
		}) {
			t.Fatalf("expected new Slider diagnostic surfaced on untouched consumer of changed $shared, got %+v", report.Degraded)
		}
	})
}
