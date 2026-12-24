package nativegenui

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func locateDoc(raw string) (*panel, *documentView, workspace.DocumentInfo) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "doc.md", Path: "/tmp/doc.md", ViewMode: "genui"}
	v := &documentView{loaded: true}
	p := &panel{
		win:      lifecycleWindow(doc, raw),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
	}
	return p, v, doc
}

func locateApp(p *panel) *ui.Tester {
	return ui.NewTesterWith(func() { p.draw() }, 760, 720, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
}

func loadLocateView(t *testing.T, p *panel, raw string, sources map[string]genui.StatementSource, statements []string) {
	t.Helper()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, raw, sources, statements)})
}

func openSourceHeading(t *testing.T, app *ui.Tester, heading string) {
	t.Helper()
	mark, ok := app.Find("§ " + heading)
	if !ok {
		t.Fatalf("source heading %q is missing: %v", heading, app.Texts())
	}
	app.ClickAt(ui.Point{X: mark.X + mark.W/2, Y: mark.Y + mark.H/2})
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: "+heading); !ok {
		t.Fatalf("clicking the source did not pin its preview: %v", app.Texts())
	}
}

func utf16Index(raw, needle string) (int, int) {
	i := strings.Index(raw, needle)
	if i < 0 {
		return -1, -1
	}
	start := len(utf16.Encode([]rune(raw[:i])))
	return start, start + len(utf16.Encode([]rune(needle)))
}

func replaceWindowSource(t *testing.T, p *panel, next string) {
	t.Helper()
	src := p.win.Source()
	cur := src.Source()
	if err := src.Apply(src.Version(), 0, len(cur), cur, next); err != nil {
		t.Fatal(err)
	}
}

func TestSourceLocateExcerptCentersOnEvidenceAfter600Runes(t *testing.T) {
	evidence := "The late depot opened after six hundred characters."
	raw := "# Overview\n\n" + strings.Repeat("x", 720) + "\n\n" + evidence + "\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"overview": {Heading: "Overview"},
	}, []string{
		`root = Col([evidence])`,
		`evidence = Source(["overview"], [Text("` + evidence + `")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Overview")
	if app.HasText("Section only") {
		t.Fatalf("late evidence was treated as section-only: %v", app.Texts())
	}
	if !strings.Contains(strings.Join(app.Texts(), "\n"), evidence) {
		t.Fatalf("excerpt omitted evidence after rune 600: %v", app.Texts())
	}
	if strings.Contains(strings.Join(app.Texts(), "\n"), "# Overview") {
		t.Fatalf("excerpt still started at the section heading: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, evidence)
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("jump selection = %d..%d, want evidence %d..%d", anchor, head, start, end)
	}
	if p.win.Active().ViewMode != "markdown" || !p.win.GenUIOpen("doc") {
		t.Fatalf("Open in Markdown did not RevealMarkdown: mode=%s open=%v", p.win.Active().ViewMode, p.win.GenUIOpen("doc"))
	}
}

func TestSourceLocateRepeatedAmountListsCandidates(t *testing.T) {
	raw := "# Fees\n\nFirst invoice lists 9,000 元 for wiring.\n\nSecond invoice lists 9,000 元 for installation.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"fees": {Heading: "Fees"},
	}, []string{
		`root = Col([amount])`,
		`amount = Source(["fees"], [Text("9,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if !app.HasText("2 matches") {
		t.Fatalf("repeated amount did not list matches: %v", app.Texts())
	}
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || !open.Disabled {
		t.Fatalf("Open in Markdown stayed enabled before a match was chosen: %+v", open)
	}
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	joined := strings.Join(app.Texts(), "\n")
	if !strings.Contains(joined, "Second invoice lists 9,000 元 for installation.") {
		t.Fatalf("choosing Match 2 did not show the second amount: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	second := "Second invoice lists 9,000 元 for installation."
	start, end := utf16Index(raw, "9,000 元")
	secondAt := strings.Index(raw, second)
	wantStart := len(utf16.Encode([]rune(raw[:secondAt+strings.Index(second, "9,000 元")])))
	wantEnd := wantStart + len(utf16.Encode([]rune("9,000 元")))
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != wantStart || head != wantEnd {
		t.Fatalf("jump selection = %d..%d, want second amount %d..%d (first would be %d..%d)", anchor, head, wantStart, wantEnd, start, end)
	}
}

func TestSourceLocateRepeatedHeadingUsesOccurrence(t *testing.T) {
	raw := "# Notes\n\nFirst notes section unique alpha.\n\n# Notes\n\nSecond notes section unique beta.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"notes": {Heading: "Notes", Occurrence: 2},
	}, []string{
		`root = Col([notes])`,
		`notes = Source(["notes"], [Text("Second notes section unique beta.")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Notes (2)")
	joined := strings.Join(app.Texts(), "\n")
	if !strings.Contains(joined, "Second notes section unique beta.") {
		t.Fatalf("occurrence 2 excerpt missed the second Notes section: %v", app.Texts())
	}
	if strings.Contains(joined, "First notes section unique alpha.") {
		t.Fatalf("occurrence 2 excerpt leaked the first Notes section: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, "Second notes section unique beta.")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("occurrence 2 jump = %d..%d, want %d..%d", anchor, head, start, end)
	}
}

func TestSourceLocateChineseEmojiKeepsUTF16Offsets(t *testing.T) {
	evidence := "金额是 1,200 元😀已含税。"
	raw := "# 报价\n\n前文说明。\n\n" + evidence + "\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"quote": {Heading: "报价"},
	}, []string{
		`root = Col([quote])`,
		`quote = Source(["quote"], [Text("` + evidence + `")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "报价")
	if !strings.Contains(strings.Join(app.Texts(), "\n"), evidence) {
		t.Fatalf("emoji excerpt missed the original sentence: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, evidence)
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("emoji jump = %d..%d, want UTF-16 %d..%d", anchor, head, start, end)
	}
	if end-start == len([]rune(evidence)) {
		t.Fatal("emoji span was counted as runes rather than UTF-16 units")
	}
}

func TestSourceLocateKeepsStaleAndMissingFeedback(t *testing.T) {
	raw := "# Overview\n\nOld paragraph unique.\n"
	p, v, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"overview": {Heading: "Overview"},
	}, []string{
		`root = Col([overview])`,
		`overview = Source(["overview"], [Text("Old paragraph unique.")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Overview")
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "Old paragraph unique.") {
		t.Fatalf("unchanged source omitted its located excerpt: %v", app.Texts())
	}

	replaceWindowSource(t, p, "# Overview\n\nNew paragraph unique.\n")
	v.index("# Overview\n\nNew paragraph unique.\n")
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: Overview"); !ok {
		openSourcePreview(t, app, "Overview")
	}
	if !app.HasText("This section changed after the view was generated.") || app.HasText("New paragraph unique.") {
		t.Fatalf("stale source lost its changed feedback: %v", app.Texts())
	}

	replaceWindowSource(t, p, "# Another section\n\nOther text.\n")
	v.index("# Another section\n\nOther text.\n")
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Overview, source missing"); !ok {
		t.Fatalf("missing source lost its missing status: %v", app.Texts())
	}
	if jump, ok := app.AccessByRole(ui.RoleButton, "Overview"); !ok || !jump.Disabled {
		t.Fatalf("missing source jump is not disabled: %+v", jump)
	}
}

func TestSourceLocateMarksSectionOnlyWhenNeedlesMiss(t *testing.T) {
	raw := "# Overview\n\nAn overview of the depot.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"overview": {Heading: "Overview"},
	}, []string{
		`root = Col([overview])`,
		`overview = Source(["overview"], [Text("This sentence is absent from the source.")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Overview")
	if !app.HasText("Section only") {
		t.Fatalf("unmatched evidence was not marked Section only: %v", app.Texts())
	}
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "An overview of the depot.") {
		t.Fatalf("section-only preview omitted the section excerpt: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	section := workspace.ExtractSections(raw)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != section.Start || head != section.End {
		t.Fatalf("section-only jump = %d..%d, want section %d..%d", anchor, head, section.Start, section.End)
	}
}

func TestSourceLocateRoundTripKeepsReaderState(t *testing.T) {
	p, v, doc := locateDoc(b2Document)
	loadLocateView(t, p, b2Document, b2Sources, b2Statements)
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("丙：符合") {
		t.Fatalf("budget choice was not established: %v", app.Texts())
	}
	v.reading.scrollState().ScrollTo(0, 96)
	app.Frame()
	app.Frame()
	scrolled := v.reading.scrollState().Y()
	if scrolled <= 0 {
		t.Fatalf("reader scroll was not established: %v", scrolled)
	}

	openSourceHeading(t, app, "乙方案")
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "调试费用另计，未列金额") {
		t.Fatalf("乙方案 preview missed its source sentence: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	if p.win.Active().ViewMode != "markdown" || !p.win.GenUIOpen(doc.ID) {
		t.Fatalf("RevealMarkdown lost the GenUI session: mode=%s open=%v", p.win.Active().ViewMode, p.win.GenUIOpen(doc.ID))
	}
	start, end := utf16Index(b2Document, "调试费用另计，未列金额")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("乙方案 jump = %d..%d, want exact evidence %d..%d", anchor, head, start, end)
	}

	p.win.SetMode("genui")
	p.changed()
	app.Frame()
	app.Frame()
	if !app.HasText("丙：符合") || app.HasText("丙：超出 1,000 元") {
		t.Fatalf("returning from Markdown lost the 17,000 元 choice: %v", app.Texts())
	}
	seg, ok := app.AccessByRole(ui.RoleRadio, "17,000 元")
	if !ok {
		seg, ok = app.AccessNamed("17,000 元")
	}
	if !ok || !seg.Checked {
		t.Fatalf("returning from Markdown lost the selected budget row: %+v", seg)
	}
	if got := v.reading.scrollState().Y(); got != scrolled {
		t.Fatalf("returning from Markdown scroll Y = %v, want %v", got, scrolled)
	}
	if !p.win.GenUIOpen(doc.ID) {
		t.Fatal("returning to GenUI closed the session")
	}
}

func clickMatch(t *testing.T, app *ui.Tester, n int) error {
	t.Helper()
	prefix := fmt.Sprintf("Match %d:", n)
	for _, a := range app.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, prefix) {
			return app.Click(a.Name)
		}
	}
	return app.Click(fmt.Sprintf("Match %d", n))
}

func matchButtonNames(app *ui.Tester) []string {
	var names []string
	for _, a := range app.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "Match ") {
			names = append(names, a.Name)
		}
	}
	return names
}

func TestSourceLocateChecklistClickKeepsShorterItem(t *testing.T) {
	raw := "# Report\n\nVerify actual figures carefully.\n\nConfirm the complete quarterly budget deadline for all departments.\n"
	viewJSON := `{"version":2,"sources":{"rep":{"heading":"Report"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Review figures","quote":"actual figures","done":false},{"text":"Check deadline","quote":"Confirm the complete quarterly budget deadline for all departments.","done":false}],"sources":["rep"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Review figures"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, "actual figures")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("clicked shorter item selected %d..%d, want actual figures %d..%d", anchor, head, start, end)
	}
}

func TestSourceLocateChecklistMissDoesNotJumpToSibling(t *testing.T) {
	raw := "# Report\n\nVerify actual figures carefully.\n\nConfirm the complete quarterly budget deadline for all departments.\n"
	viewJSON := `{"version":2,"sources":{"rep":{"heading":"Report"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Review figures","quote":"missing quote text","done":false},{"text":"Check deadline","quote":"Confirm the complete quarterly budget deadline for all departments.","done":false}],"sources":["rep"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Review figures"); err != nil {
		t.Fatal(err)
	}
	section := workspace.ExtractSections(raw)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != section.Start || head != section.End {
		t.Fatalf("missing extra selected %d..%d, want section %d..%d", anchor, head, section.Start, section.End)
	}
}

func TestSourceLocateChecklistMultipleFallsBackToSection(t *testing.T) {
	raw := "# Fees\n\nFirst invoice lists 9,000 元 for wiring.\n\nSecond invoice lists 9,000 元 for installation.\n"
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Check fee","quote":"9,000 元","done":false}],"sources":["fees"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Check fee"); err != nil {
		t.Fatal(err)
	}
	section := workspace.ExtractSections(raw)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != section.Start || head != section.End {
		t.Fatalf("multiple checklist hits selected %d..%d, want section %d..%d", anchor, head, section.Start, section.End)
	}
}

func TestSourceLocateSliderBoundsStaySectionOnly(t *testing.T) {
	raw := "# Budget\n\nWiring costs 6,000 yuan and takes 1.5 weeks.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"budget": {Heading: "Budget"}}, []string{
		`root = Col([card])`,
		`$m = 3`,
		`card = Source(["budget"], [Card([Text("Paraphrased cost note"), Slider($m, 3, 6, 1, "Months")])])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Budget")
	if !app.HasText("Section only") {
		t.Fatalf("slider bounds were treated as evidence: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	section := workspace.ExtractSections(raw)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != section.Start || head != section.End {
		t.Fatalf("slider jump = %d..%d, want section %d..%d", anchor, head, section.Start, section.End)
	}
}

func TestSourceLocateVendorTitlesStaySectionOnly(t *testing.T) {
	p, _, _ := locateDoc(b2Document)
	loadLocateView(t, p, b2Document, b2Sources, b2Statements)
	app := locateApp(p)
	app.Frame()
	app.Frame()
	for _, heading := range []string{"甲方案", "丙方案"} {
		openSourceHeading(t, app, heading)
		if !app.HasText("Section only") {
			t.Fatalf("%s title matched the heading instead of staying section-only: %v", heading, app.Texts())
		}
		if err := app.Click("Open in Markdown"); err != nil {
			t.Fatal(err)
		}
		var section workspace.Section
		for _, s := range workspace.ExtractSections(b2Document) {
			if s.Heading == heading {
				section = s
				break
			}
		}
		anchor, head := p.win.Source().SelectionUTF16()
		if anchor != section.Start || head != section.End {
			t.Fatalf("%s jump = %d..%d, want section %d..%d", heading, anchor, head, section.Start, section.End)
		}
		p.win.SetMode("genui")
		p.changed()
		app.Frame()
		app.Frame()
	}
}

func TestSourceLocateChoiceInvalidatesAfterHitsChange(t *testing.T) {
	raw := "# Fees\n\nItem A: 9,000 元 wiring. Item A2: 9,000 元 labor.\n\nItem B: 4,000 元 paint. Item B2: 4,000 元 trim.\n"
	p, v, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([pick, card])`,
		`$which = "a"`,
		`pick = SegmentedControl($which, [{value:"a",label:"A"},{value:"b",label:"B"}])`,
		`card = Source(["fees"], [Text($which == "a" ? "9,000 元" : "4,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	v.reading.surface.Session.Set("$which", "b")
	v.reading.surface.refresh()
	v.reading.syncSlots()
	v.reading.bumpRev()
	app.Frame()
	app.Frame()
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || !open.Disabled {
		t.Fatalf("Open in Markdown stayed enabled after the chosen hit changed: %+v", open)
	}
	if err := app.Click("Open in Markdown"); err == nil {
		anchor, head := p.win.Source().SelectionUTF16()
		b2Start, b2End := utf16Index(raw, "Item B2: 4,000 元 trim.")
		if anchor >= b2Start && head <= b2End+1 {
			t.Fatalf("stale choice jumped to unchosen Item B2 %d..%d", anchor, head)
		}
	}
}

func TestSourceLocateChoiceOutOfRangeDisablesJump(t *testing.T) {
	raw := "# Fees\n\nFirst 9,000 元 wiring.\n\nSecond 9,000 元 labor.\n\nThird 9,000 元 paint.\n"
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"KeyPoints","items":["9,000 元"],"sources":["fees"]}]}}]}`
	p, v, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 3); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	next := strings.Replace(raw, "\n\nThird 9,000 元 paint.\n", "\n", 1)
	replaceWindowSource(t, p, next)
	v.index(next)
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: Fees"); !ok {
		openSourcePreview(t, app, "Fees")
	}
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || !open.Disabled {
		t.Fatalf("out-of-range choice left Open in Markdown enabled: %+v texts=%v", open, app.Texts())
	}
}

func TestSourceLocateMultiSourceKeepsStaleWithoutHits(t *testing.T) {
	raw := "# Scope\n\nOriginal scope sentence unique.\n\n# Notes\n\nUnrelated notes stay put.\n"
	p, v, _ := locateDoc(raw)
	secs := workspace.ExtractSections(raw)
	viewJSON := fmt.Sprintf(`{"version":2,"sources":{"scope":{"heading":"Scope","hash":"%s"},"notes":{"heading":"Notes","hash":"%s"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Check scope","quote":"Original scope sentence unique.","done":false}],"sources":["scope","notes"]}]}}]}`, secs[0].Hash, secs[1].Hash)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	changed := "# Scope\n\nRewritten scope without the old sentence.\n\n# Notes\n\nUnrelated notes stay put.\n"
	replaceWindowSource(t, p, changed)
	v.index(changed)
	app.Frame()
	app.Frame()
	if err := app.Click("Check scope"); err != nil {
		t.Fatal(err)
	}
	notes := workspace.ExtractSections(changed)[1]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor == notes.Start && head == notes.End {
		t.Fatalf("stale multi-source click jumped to unrelated notes %d..%d", anchor, head)
	}
	scope := workspace.ExtractSections(changed)[0]
	if anchor != scope.Start || head != scope.End {
		t.Fatalf("stale multi-source click = %d..%d, want stale scope section %d..%d", anchor, head, scope.Start, scope.End)
	}
}

func TestSourceLocateMultiSourceDoesNotLetWeakNeedleWin(t *testing.T) {
	raw := "# Fees\n\nWiring 9,000 元. Install 9,000 元.\n\n# Notes\n\nOption 2 applies.\n"
	p, v, _ := locateDoc(raw)
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"},"notes":{"heading":"Notes"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","title":"applies","items":[{"text":"Check fee","quote":"9,000 元","done":false}],"sources":["fees","notes"]}]}}]}`
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Check fee"); err != nil {
		t.Fatal(err)
	}
	weakStart, weakEnd := utf16Index(raw, "applies")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor == weakStart && head == weakEnd {
		t.Fatalf("weak needle won over the repeated extra: %d..%d", anchor, head)
	}
	fees := workspace.ExtractSections(raw)[0]
	if anchor != fees.Start || head != fees.End {
		t.Fatalf("repeated extra click = %d..%d, want fees section %d..%d", anchor, head, fees.Start, fees.End)
	}
	loc := v.locateNode(Node{Title: "applies", Sources: []string{"fees", "notes"}}, "9,000 元")
	if loc.kind != sourceLocateMultiple || loc.section.Heading != "Fees" {
		t.Fatalf("locateNode = kind %d heading %q, want multiple Fees", loc.kind, loc.section.Heading)
	}
}

func TestSourceLocateMultiSourceSameTextIsMultiple(t *testing.T) {
	raw := "# Fees\n\nWiring 9,000 元 for the hall.\n\n# Notes\n\nNotes also list 9,000 元 as pending.\n"
	p, _, _ := locateDoc(raw)
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"},"notes":{"heading":"Notes"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Check fee","quote":"9,000 元","done":false}],"sources":["fees","notes"]}]}}]}`
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Check fee"); err != nil {
		t.Fatal(err)
	}
	anchor, head := p.win.Source().SelectionUTF16()
	firstStart, firstEnd := utf16Index(raw, "9,000 元")
	if anchor == firstStart && head == firstEnd {
		t.Fatalf("cross-source duplicate was treated as unique %d..%d", anchor, head)
	}
	fees := workspace.ExtractSections(raw)[0]
	notes := workspace.ExtractSections(raw)[1]
	inFees := anchor == fees.Start && head == fees.End
	inNotes := anchor == notes.Start && head == notes.End
	if !inFees && !inNotes {
		t.Fatalf("cross-source multiple selected %d..%d, want a whole section", anchor, head)
	}
}

func TestSourceLocateSharedDAGNeedlesStayBounded(t *testing.T) {
	for _, depth := range []int{18, 30} {
		stmts := []string{`root = Col([src])`, fmt.Sprintf(`src = Source(["summary"], [s%d])`, depth), `s0 = Text("deep")`}
		for i := 1; i <= depth; i++ {
			stmts = append(stmts, fmt.Sprintf("s%d = Col([s%d, s%d])", i, i-1, i-1))
		}
		s, err := Open(candidateJSON(t, a2Document, a2Sources, stmts))
		if err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		v := &documentView{}
		v.reading.Load(s)
		needles := v.sourceNeedles(Node{ID: "root/0", Sources: []string{"summary"}})
		if len(needles) > 256 {
			t.Fatalf("depth %d produced %d needles, want at most 256", depth, len(needles))
		}
	}
}

func TestSourceLocateBoxPathFindsInnerSource(t *testing.T) {
	raw := "# Summary\n\nFirst card unique alpha lives here.\n\n# Method\n\nSecond card unique beta lives here.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{
		"summary": {Heading: "Summary"},
		"method":  {Heading: "Method"},
	}, []string{
		`root = Col([first, box])`,
		`first = Source(["summary"], [Text("First card unique alpha lives here.")])`,
		`box = Box([second])`,
		`second = Source(["method"], [Text("Second card unique beta lives here.")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Method")
	if !app.HasText("Second card unique beta lives here.") {
		t.Fatalf("Box source preview missed the inner card: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, "Second card unique beta lives here.")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("Box source jump = %d..%d, want inner evidence %d..%d", anchor, head, start, end)
	}
}

func TestSourceLocateCandidateSnippetsDiffer(t *testing.T) {
	raw := "# Fees\n\nFirst invoice lists 9,000 元 for wiring after the survey.\n\nSecond invoice lists 9,000 元 for installation after the survey.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([amount])`,
		`amount = Source(["fees"], [Text("9,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	names := matchButtonNames(app)
	if len(names) < 2 {
		t.Fatalf("repeated amount did not expose two match buttons: %v", app.Texts())
	}
	if names[0] == names[1] {
		t.Fatalf("candidate buttons share the same accessible name: %q", names[0])
	}
	first, second := names[0], names[1]
	if strings.TrimPrefix(first, "Match 1: ") == strings.TrimPrefix(second, "Match 2: ") {
		t.Fatalf("candidate snippets are identical: %q vs %q", first, second)
	}
}

func TestSourceLocateExcerptGuardsOutOfRange(t *testing.T) {
	raw := "# Overview\n\nHello world.\n"
	section := workspace.ExtractSections(raw)[0]
	hit := sourceHit{start: section.Start, end: section.Start + 2, text: "He"}
	cases := []struct {
		name    string
		section workspace.Section
		hit     sourceHit
	}{
		{"section inverted", workspace.Section{Start: section.End, End: section.Start, Heading: section.Heading}, hit},
		{"hit after section", section, sourceHit{start: section.End + 4, end: section.End + 8, text: "late"}},
		{"hit before section", section, sourceHit{start: section.Start - 4, end: section.Start - 1, text: "early"}},
	}
	for _, tc := range cases {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("%s excerptAround panicked: %v", tc.name, rec)
				}
			}()
			_ = excerptAround(raw, tc.section, tc.hit)
		}()
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("%s candidateSnippet panicked: %v", tc.name, rec)
				}
			}()
			_ = candidateSnippet(raw, tc.section, tc.hit)
		}()
	}
}

func TestSourceLocateIgnoresReaderNotes(t *testing.T) {
	raw := "# Fees\n\nThe invoice lists 9,000 元 for wiring.\n\n<!-- note: 9,000 元 appears in a reader note -->\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([amount])`,
		`amount = Source(["fees"], [Text("9,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if app.HasText("2 matches") {
		t.Fatalf("reader note was counted as a second match: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, "9,000 元")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("note-ignored jump = %d..%d, want body amount %d..%d", anchor, head, start, end)
	}
}

func TestSourceLocateCandidateButtonsExposeSnippet(t *testing.T) {
	raw := "# Fees\n\nFirst invoice lists 9,000 元 for wiring.\n\nSecond invoice lists 9,000 元 for installation.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([amount])`,
		`amount = Source(["fees"], [Text("9,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if !app.HasText("choose one") {
		t.Fatalf("multiple matches omitted the next step: %v", app.Texts())
	}
	names := matchButtonNames(app)
	if len(names) < 2 || !strings.Contains(names[1], "9,000") {
		t.Fatalf("candidate accessible names omitted the snippet: %v", names)
	}
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	var selected bool
	for _, a := range app.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "Match 2:") && a.Checked {
			selected = true
		}
	}
	if !selected {
		t.Fatal("chosen match button was not Selected")
	}
}

func TestSourceLocateV2NodePreviewUsesQuote(t *testing.T) {
	raw := "# Report\n\nThe depot opened after the survey finished.\n"
	viewJSON := `{"version":2,"sources":{"rep":{"heading":"Report"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"KeyPoints","title":"Report","items":["The depot opened after the survey finished."],"sources":["rep"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Report")
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "The depot opened after the survey finished.") {
		t.Fatalf("v2 node preview missed the source sentence: %v", app.Texts())
	}
	if err := app.Click("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	start, end := utf16Index(raw, "The depot opened after the survey finished.")
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != start || head != end {
		t.Fatalf("v2 jump = %d..%d, want %d..%d", anchor, head, start, end)
	}
}

func TestSourceLocateFilterHitsUsesContext(t *testing.T) {
	raw := "# Fees\n\nAlpha invoice lists 9,000 元 for wiring after the survey crew left the depot yard.\n\nBeta invoice lists 9,000 元 for installation after the night shift ended.\n"
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","title":"installation","items":[{"text":"Check fee","quote":"9,000 元","done":false}],"sources":["fees"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Check fee"); err != nil {
		t.Fatal(err)
	}
	second := "Beta invoice lists 9,000 元 for installation after the night shift ended."
	secondAt := strings.Index(raw, second)
	wantStart := len(utf16.Encode([]rune(raw[:secondAt+strings.Index(second, "9,000 元")])))
	wantEnd := wantStart + len(utf16.Encode([]rune("9,000 元")))
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != wantStart || head != wantEnd {
		t.Fatalf("context jump = %d..%d, want installation amount %d..%d", anchor, head, wantStart, wantEnd)
	}
}

func TestSourceLocateNeedlesRejectShortASCII(t *testing.T) {
	if usefulNeedle("2") || usefulNeedle("ms") || usefulNeedle("No") {
		t.Fatal("short ASCII fragments were accepted as needles")
	}
	if !usefulNeedle("9,000 元") || !usefulNeedle("预算") {
		t.Fatal("content needles were rejected")
	}
	body := "Wiring costs 6,000 yuan and takes 1.5 weeks. items forms"
	if boundedHit(body, "6", strings.Index(body, "6")) {
		t.Fatal("digit needle matched inside 6,000")
	}
	if boundedHit(body, "1", strings.Index(body, "1.5")) {
		t.Fatal("digit needle matched inside 1.5")
	}
	if boundedHit(body, "ms", strings.Index(body, "ms")) {
		t.Fatal("ASCII needle matched inside items")
	}
}

func TestSourceLocateRankedNeedlesStayStable(t *testing.T) {
	got := rankedNeedles([]string{"alpha", "bravo", "longer-needle"})
	if len(got) < 3 || got[0] != "longer-needle" || got[1] != "alpha" || got[2] != "bravo" {
		t.Fatalf("rankedNeedles = %v, want longer-needle then original order", got)
	}
}
