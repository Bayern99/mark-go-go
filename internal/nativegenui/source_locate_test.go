package nativegenui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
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
	app := ui.NewTesterWith(func() { p.draw() }, 760, 520, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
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
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([tm, card])`,
		`$sec = 1`,
		`tm = Timer($sec, "Countdown")`,
		`card = Source(["fees"], [Text($sec > 0 ? "9,000 元" : "4,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Advance(1500 * time.Millisecond)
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
	raw := "# Fees\n\nItem A: 9,000 元 wiring. Item A2: 9,000 元 labor. Item A3: 9,000 元 paint.\n\nItem B: 4,000 元 trim. Item B2: 4,000 元 finish.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([tm, card])`,
		`$sec = 1`,
		`tm = Timer($sec, "Countdown")`,
		`card = Source(["fees"], [Text($sec > 0 ? "9,000 元" : "4,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 3); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Advance(1500 * time.Millisecond)
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: Fees"); !ok {
		t.Fatalf("choice invalidation closed the preview: %v", app.Texts())
	}
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || !open.Disabled {
		t.Fatalf("out-of-range choice left Open in Markdown enabled: %+v texts=%v", open, app.Texts())
	}
}

func TestSourceLocateMultiSourceKeepsStaleWithoutHits(t *testing.T) {
	raw := "# Notes\n\nUnrelated notes stay put.\n\n# Scope\n\nOriginal scope sentence unique.\n"
	p, v, _ := locateDoc(raw)
	secs := workspace.ExtractSections(raw)
	viewJSON := fmt.Sprintf(`{"version":2,"sources":{"scope":{"heading":"Scope","hash":"%s"},"notes":{"heading":"Notes","hash":"%s"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Check scope","quote":"Original scope sentence unique.","done":false}],"sources":["notes","scope"]}]}}]}`, secs[1].Hash, secs[0].Hash)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	changed := "# Notes\n\nUnrelated notes stay put.\n\n# Scope\n\nRewritten scope without the old sentence.\n"
	replaceWindowSource(t, p, changed)
	v.index(changed)
	app.Frame()
	app.Frame()
	loc := v.locateNode(Node{ID: "root", Sources: []string{"notes", "scope"}}, "Original scope sentence unique.")
	if loc.kind != sourceLocateStale {
		t.Fatalf("stale multi-source kind = %d, want stale", loc.kind)
	}
	if loc.section.Heading != "Scope" {
		t.Fatalf("stale multi-source section = %q, want Scope", loc.section.Heading)
	}
	if err := app.Click("Check scope"); err != nil {
		t.Fatal(err)
	}
	notes := workspace.ExtractSections(changed)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor == notes.Start && head == notes.End {
		t.Fatalf("stale multi-source click jumped to unrelated notes %d..%d", anchor, head)
	}
	scope := workspace.ExtractSections(changed)[1]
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
		if len(needles) != 1 || needles[0] != "deep" {
			t.Fatalf("depth %d needles = %v, want [deep]", depth, needles)
		}
	}
}

func TestSourceLocateBoxPathFindsInnerSource(t *testing.T) {
	raw := "# Summary\n\nFirst card unique alpha lives here.\n\nSecond card unique beta lives here.\n"
	s, err := Open(candidateJSON(t, raw, map[string]genui.StatementSource{
		"summary": {Heading: "Summary"},
	}, []string{
		`root = Col([first, box])`,
		`first = Source(["summary"], [Text("First card unique alpha lives here.")])`,
		`box = Box([second])`,
		`second = Source(["summary"], [Text("Second card unique beta lives here.")])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	v := &documentView{}
	v.reading.Load(s)
	v.reading.slots = nil
	el := elementAtPath(s.tree, "root/1/0")
	if el == nil || el.Type != "Source" {
		t.Fatalf("Box path resolved to %#v, want inner Source", el)
	}
	needles := v.sourceNeedles(Node{ID: "root/1/0", Sources: []string{"summary"}})
	if len(needles) == 0 || needles[0] != "Second card unique beta lives here." {
		t.Fatalf("Box inner source needles = %v, want second card text", needles)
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
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("%s sourceExcerpt panicked: %v", tc.name, rec)
				}
			}()
			_ = sourceExcerpt(raw, tc.section)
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
	p, v, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([card])`,
		`card = Source(["fees"], [Text("9,000 元"), Text("installation")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	ref, sec, found := v.source("fees")
	if !found {
		t.Fatal("fees source missing")
	}
	loc := locateSources(raw, []liveSource{{ref: ref, section: sec}}, sec, sec, true, false, []string{"9,000 元"}, []string{"installation"}, v.notes, true)
	if loc.kind != sourceLocateUnique {
		t.Fatalf("context locate kind = %d, want unique", loc.kind)
	}
	second := "Beta invoice lists 9,000 元 for installation after the night shift ended."
	secondAt := strings.Index(raw, second)
	wantStart := len(utf16.Encode([]rune(raw[:secondAt+strings.Index(second, "9,000 元")])))
	wantEnd := wantStart + len(utf16.Encode([]rune("9,000 元")))
	if loc.hits[0].start != wantStart || loc.hits[0].end != wantEnd {
		t.Fatalf("context hit = %d..%d, want installation amount %d..%d", loc.hits[0].start, loc.hits[0].end, wantStart, wantEnd)
	}
}

func TestSourceLocateNeedlesRejectShortASCII(t *testing.T) {
	if usefulNeedle("2") || usefulNeedle("ms") || usefulNeedle("No") || usefulNeedle("——") {
		t.Fatal("short ASCII fragments were accepted as needles")
	}
	if !usefulNeedle("9,000 元") || !usefulNeedle("预算") || !usefulNeedle("41%") || !usefulNeedle("$15") || !usefulNeedle("Q3") {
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

func TestSourceLocateChecklistSiblingQuoteDoesNotHijack(t *testing.T) {
	raw := "# Fees\n\nAlpha invoice lists 9,000 元 for wiring after the survey crew left the depot yard.\n\nBeta invoice lists 9,000 元 for installation after the night shift ended.\n"
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Checklist","items":[{"text":"Check wiring fee","quote":"9,000 元","done":false},{"text":"Confirm install work","quote":"installation","done":false}],"sources":["fees"]}]}}]}`
	p, _, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Check wiring fee"); err != nil {
		t.Fatal(err)
	}
	section := workspace.ExtractSections(raw)[0]
	anchor, head := p.win.Source().SelectionUTF16()
	if anchor != section.Start || head != section.End {
		t.Fatalf("sibling quote hijacked checklist click %d..%d, want section %d..%d", anchor, head, section.Start, section.End)
	}
}

func TestSourceLocatePreviewRefreshesAfterTimerSettle(t *testing.T) {
	raw := "# Fees\n\nItem A: 9,000 元 wiring.\n\nItem A2: 9,000 元 labor.\n\nItem B: 4,000 元 paint.\n\nItem B2: 4,000 元 trim.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([tm, card])`,
		`$sec = 1`,
		`tm = Timer($sec, "Countdown")`,
		`card = Source(["fees"], [Text($sec > 0 ? "9,000 元" : "4,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Advance(1500 * time.Millisecond)
	app.Frame()
	app.Frame()
	if !app.HasText("4,000 元") {
		t.Fatalf("timer did not update the card: %v", app.Texts())
	}
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || !open.Disabled {
		t.Fatalf("Open in Markdown stayed enabled after timer settle: %+v texts=%v", open, app.Texts())
	}
	if err := app.Click("Open in Markdown"); err == nil {
		anchor, head := p.win.Source().SelectionUTF16()
		oldStart, oldEnd := utf16Index(raw, "9,000 元")
		if anchor == oldStart && head == oldEnd {
			t.Fatalf("timer settle jumped to stale 9,000 元 %d..%d", anchor, head)
		}
	}
}

func TestSourceLocateUnrelatedRedrawKeepsChoice(t *testing.T) {
	raw := "# Fees\n\nFirst invoice lists 9,000 元 for wiring.\n\nSecond invoice lists 9,000 元 for installation.\n\n# Notes\n\nLater notes stay put.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"fees": {Heading: "Fees"}}, []string{
		`root = Col([amount])`,
		`amount = Source(["fees"], [Text("9,000 元")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	app.Frame()
	if open, ok := app.AccessNamed("Open in Markdown"); !ok || open.Disabled {
		t.Fatalf("unrelated redraw cleared a valid choice: %+v", open)
	}
	var selected bool
	for _, a := range app.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "Match 2:") && a.Checked {
			selected = true
		}
	}
	if !selected {
		t.Fatal("unrelated redraw dropped the selected match")
	}
}

func TestSourceLocateChartNeedlesFindMorningSet(t *testing.T) {
	raw := "# What it costs\n\n| Item | Kanazawa | Kyoto |\n| --- | ---: | ---: |\n| Blend, siphon | 480 | 600 |\n| Thick toast | 350 | 420 |\n| Morning set | 700 | 850 |\n| Hand-drip | 650 | 780 |\n"
	p, v, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"costs": {Heading: "What it costs"}}, []string{
		`root = Col([prices])`,
		`prices = Source(["costs"], [Chart("bar", items, "item", ["Kanazawa", "Kyoto"], null, false, 200)])`,
		`items = [{item: "Blend", Kanazawa: 480, Kyoto: 600}, {item: "Toast", Kanazawa: 350, Kyoto: 420}, {item: "Morning set", Kanazawa: 700, Kyoto: 850}, {item: "Hand-drip", Kanazawa: 650, Kyoto: 780}]`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	needles := v.sourceNeedles(Node{ID: "root/0", Sources: []string{"costs"}})
	found := false
	for _, needle := range needles {
		if needle == "Morning set" {
			found = true
		}
		if needle == "bar" || needle == "200" {
			t.Fatalf("chart layout leaked into needles: %v", needles)
		}
	}
	if !found {
		t.Fatalf("chart needles omitted Morning set: %v", needles)
	}
	openSourcePreview(t, app, "What it costs")
	if app.HasText("Section only") {
		t.Fatalf("chart card stayed section-only: %v", app.Texts())
	}
}

func TestSourceLocateKissatenCardsKeepPreciseHits(t *testing.T) {
	root := filepath.Join("..", "testdata", "readme")
	view, err := os.ReadFile(filepath.Join(root, "kissaten.md.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(root, "kissaten.md"))
	if err != nil {
		t.Fatal(err)
	}
	raw := string(md)
	p, v, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: string(view)})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	stats := corpusLocateStats(t, v)
	if stats.unique < 2 {
		t.Fatalf("kissaten locate stats unique/multiple/section = %d/%d/%d, want costs and prefecture unique", stats.unique, stats.multiple, stats.section)
	}
	ref, sec, found := v.source("costs")
	costs := locateSource(v.sourceText, ref, sec, found, v.sourceNeedles(Node{ID: "root/2/1", Sources: []string{"costs"}}), v.notes)
	if costs.kind != sourceLocateUnique || len(costs.hits) == 0 || costs.hits[0].text != "Morning set" {
		t.Fatalf("kissaten costs locate = kind %d hits %+v, want unique Morning set", costs.kind, costs.hits)
	}
	surviveNeedles := v.sourceNeedles(Node{ID: "root/1", Sources: []string{"survive"}})
	for _, needle := range surviveNeedles {
		if needle == "list" {
			t.Fatalf("Badge.icon leaked into kissaten needles: %v", surviveNeedles)
		}
	}
}

func TestSourceLocatePopoverFlashcardPathsMatchSyncTree(t *testing.T) {
	raw := "# Summary\n\nFirst card unique alpha.\n\nSecond card unique beta.\n\nFlashcard back text unique.\n"
	s, err := Open(candidateJSON(t, raw, map[string]genui.StatementSource{"summary": {Heading: "Summary"}}, []string{
		`root = Col([first, pop, fc, table])`,
		`first = Source(["summary"], [Text("First card unique alpha.")])`,
		`pop = Popover(Button("Open"), Source(["summary"], [Text("Second card unique beta.")]))`,
		`fc = Flashcard("Front", Source(["summary"], [Text("Flashcard back text unique.")]))`,
		`cell = Source(["summary"], [Text("First card unique alpha.")])`,
		`table = Table(["A"], [[cell]])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	v := &documentView{}
	v.reading.Load(s)
	v.reading.initSlots()
	var walk func(any, string)
	walk = func(value any, path string) {
		switch item := value.(type) {
		case []any:
			for i, child := range flatten(item, nil) {
				walk(child, path+"/"+fmt.Sprintf("%d", i))
			}
		case *openuilang.Element:
			if item == nil {
				return
			}
			got := elementAtPath(s.tree, path)
			if got != item {
				t.Fatalf("elementAtPath(%q) = %#v, want %#v", path, got, item)
			}
			if item.Props == nil {
				return
			}
			switch item.Type {
			case "Flashcard":
				for _, side := range []string{"front", "back"} {
					if _, isStr := item.Props.Values[side].(string); !isStr {
						walk(flatten(item.Props.Values[side], nil), path+"/"+side)
					}
				}
			case "Popover":
				for _, part := range []string{"trigger", "content"} {
					walk(flatten(item.Props.Values[part], nil), path+"/"+part)
				}
			case "List":
				walk(flatten(item.Props.Values["items"], nil), path)
			case "Table":
				rows, _ := item.Props.Values["rows"].([]any)
				for rowIdx, row := range rows {
					cells, _ := row.([]any)
					for colIdx, cell := range cells {
						walk(cell, path+"/"+fmt.Sprintf("%d/%d", rowIdx, colIdx))
					}
				}
			default:
				walk(item.Props.Values["children"], path)
			}
		}
	}
	walk(s.tree, "root")
	if el := elementAtPath(s.tree, "root/1/content/0"); el == nil || el.Type != "Source" {
		t.Fatalf("popover content path = %#v, want Source", el)
	}
	if el := elementAtPath(s.tree, "root/2/back/0"); el == nil || el.Type != "Source" {
		t.Fatalf("flashcard back path = %#v, want Source", el)
	}
	v.reading.slots = nil
	needles := v.sourceNeedles(Node{ID: "root/1/content/0", Sources: []string{"summary"}})
	if len(needles) == 0 || needles[0] != "Second card unique beta." {
		t.Fatalf("popover source needles = %v, want second card", needles)
	}
}

func TestSourceLocateSameLineCandidateSnippetsDiffer(t *testing.T) {
	raw := "# Fees\n\nItem A: 9,000 元 wiring. Item A2: 9,000 元 labor.\n"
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
		t.Fatalf("same-line matches missing: %v", app.Texts())
	}
	if strings.TrimPrefix(names[0], "Match 1: ") == strings.TrimPrefix(names[1], "Match 2: ") {
		t.Fatalf("same-line candidate snippets are identical: %q vs %q", names[0], names[1])
	}
}

func TestSourceLocateSliderUnitStaysSectionOnly(t *testing.T) {
	raw := "# Budget\n\nWiring takes 1.5 weeks.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"budget": {Heading: "Budget"}}, []string{
		`root = Col([card])`,
		`$w = 1`,
		`card = Source(["budget"], [Slider($w, 1, 4, 1, "Duration", "weeks")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Budget")
	if !app.HasText("Section only") {
		t.Fatalf("slider unit was treated as evidence: %v", app.Texts())
	}
}

type locateStats struct {
	unique, multiple, section int
}

func corpusLocateStats(t *testing.T, v *documentView) locateStats {
	t.Helper()
	var stats locateStats
	reader := v.reader()
	if reader == nil || reader.surface == nil || reader.surface.tree == nil {
		t.Fatal("corpus view is not loaded")
	}
	seen := map[*openuilang.Element]bool{}
	var walk func(any, string)
	walk = func(value any, path string) {
		switch item := value.(type) {
		case []any:
			for i, child := range flatten(item, nil) {
				walk(child, path+"/"+fmt.Sprintf("%d", i))
			}
		case *openuilang.Element:
			if item == nil || seen[item] {
				return
			}
			seen[item] = true
			if item.Type == "Source" {
				var ids []string
				for _, id := range flatten(item.Props.Values["sources"], nil) {
					if text, ok := id.(string); ok {
						ids = append(ids, text)
					}
				}
				needles := v.sourceNeedles(Node{ID: path, Sources: ids})
				for _, id := range ids {
					ref, sec, found := v.source(id)
					loc := locateSource(v.sourceText, ref, sec, found, needles, v.notes)
					switch loc.kind {
					case sourceLocateUnique:
						stats.unique++
					case sourceLocateMultiple:
						stats.multiple++
					default:
						stats.section++
					}
				}
			}
			if item.Props == nil {
				return
			}
			switch item.Type {
			case "Flashcard":
				for _, side := range []string{"front", "back"} {
					walk(flatten(item.Props.Values[side], nil), path+"/"+side)
				}
			case "Popover":
				for _, part := range []string{"trigger", "content"} {
					walk(flatten(item.Props.Values[part], nil), path+"/"+part)
				}
			case "List":
				walk(flatten(item.Props.Values["items"], nil), path)
			default:
				walk(item.Props.Values["children"], path)
			}
		}
	}
	walk(reader.surface.tree, "root")
	return stats
}

func TestSourceLocateCorpusStats(t *testing.T) {
	c1Document := "# 三对二\n\n## 基本型\n\n将一个循环等分为六格。右手击第 1、3、5 格，左手击第 1、4 格。第 6 格之后回到第 1 格。\n\n## 常见偏差\n\n左手第一击固定，第二击可在第 3、4、5 格之间切换，分别表示早一格、原位置和晚一格。观察双手重合处和左手相邻两击的间距，计入跨循环的间隔。\n"
	c1Sources := map[string]genui.StatementSource{
		"basic": {Heading: "基本型"},
		"bias":  {Heading: "常见偏差"},
		"ctrl":  {Heading: "常见偏差"},
	}
	c1Statements := []string{
		`root = Col([basic, bias, ctrl])`,
		`$beat = "4"`,
		`basic = Source(["basic"], [Text("右手击第 1、3、5 格，左手击第 1、4 格。")])`,
		`bias = Source(["bias"], [Text("第二击可在第 3、4、5 格之间切换")])`,
		`ctrl = Source(["ctrl"], [SegmentedControl($beat, [{value:"3",label:"早一格"},{value:"4",label:"原位置"},{value:"5",label:"晚一格"}])])`,
	}
	run := func(name, raw string, sources map[string]genui.StatementSource, statements []string) locateStats {
		p, v, _ := locateDoc(raw)
		loadLocateView(t, p, raw, sources, statements)
		app := locateApp(p)
		app.Frame()
		app.Frame()
		stats := corpusLocateStats(t, v)
		t.Logf("%s unique/multiple/section = %d/%d/%d", name, stats.unique, stats.multiple, stats.section)
		return stats
	}
	a2 := run("a2", a2Document, a2Sources, a2Statements)
	b2 := run("b2", b2Document, b2Sources, b2Statements)
	c1 := run("c1", c1Document, c1Sources, c1Statements)
	root := filepath.Join("..", "testdata", "readme")
	view, err := os.ReadFile(filepath.Join(root, "kissaten.md.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(root, "kissaten.md"))
	if err != nil {
		t.Fatal(err)
	}
	p, v, _ := locateDoc(string(md))
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: string(view)})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	kissaten := corpusLocateStats(t, v)
	t.Logf("kissaten unique/multiple/section = %d/%d/%d", kissaten.unique, kissaten.multiple, kissaten.section)
	if a2.unique+a2.multiple+a2.section != 4 {
		t.Fatalf("a2 source count = %+v", a2)
	}
	if b2.unique+b2.multiple+b2.section != 6 {
		t.Fatalf("b2 source count = %+v", b2)
	}
	if c1.unique+c1.multiple+c1.section != 3 {
		t.Fatalf("c1 source count = %+v", c1)
	}
	if kissaten.unique < 2 {
		t.Fatalf("kissaten unique = %d, want at least 2", kissaten.unique)
	}
}

func locateLoadedCard(t *testing.T, raw string, statements []string) (*panel, *documentView, *ui.Tester, sourceLocate) {
	t.Helper()
	p, v, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"d": {Heading: "Data"}}, statements)
	app := locateApp(p)
	app.Frame()
	app.Frame()
	needles := v.sourceNeedles(Node{ID: "root/0", Sources: []string{"d"}})
	ref, sec, found := v.source("d")
	return p, v, app, locateSource(v.sourceText, ref, sec, found, needles, v.notes)
}

func sourcePreviewRemakes(app *ui.Tester, from int) int {
	n := 0
	for _, r := range app.Remakes()[from:] {
		if strings.Contains(r.At, "source_preview.go") && r.Remade() {
			n++
		}
	}
	return n
}

func excerptText(app *ui.Tester) string {
	for _, text := range app.Texts() {
		if strings.Contains(text, "Sentence about the depot survey.") {
			return text
		}
	}
	return ""
}

func TestSourceLocateClosedPreviewIgnoresTimerTicks(t *testing.T) {
	raw := "# Notes\n\nParaphrased summary stays in the notes.\n"
	p, _, _ := locateDoc(raw)
	loadLocateView(t, p, raw, map[string]genui.StatementSource{"notes": {Heading: "Notes"}}, []string{
		`root = Col([tm, other])`,
		`$sec = 10`,
		`tm = Timer($sec, "Countdown")`,
		`other = Source(["notes"], [Text("Paraphrased summary.")])`,
	})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	if app.Remakes() == nil {
		t.Fatal("tester did not record Dynamic remakes")
	}
	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	before := len(app.Remakes())
	app.Advance(1100 * time.Millisecond)
	app.Frame()
	app.Frame()
	app.Advance(1100 * time.Millisecond)
	app.Frame()
	app.Frame()
	app.Advance(1100 * time.Millisecond)
	app.Frame()
	app.Frame()
	if n := sourcePreviewRemakes(app, before); n != 0 {
		t.Fatalf("closed preview remade %d times across timer ticks", n)
	}
}

func TestSourceLocateUnrelatedTimerTickKeepsPreviewFocusAndScroll(t *testing.T) {
	longBody := "# Notes\n\n" + strings.Repeat("Sentence about the depot survey. ", 30) + "ENDING_SENTINEL\n"
	p, v, _ := locateDoc(longBody)
	loadLocateView(t, p, longBody, map[string]genui.StatementSource{"notes": {Heading: "Notes"}}, []string{
		`root = Col([tm, other])`,
		`$sec = 10`,
		`tm = Timer($sec, "Countdown")`,
		`other = Source(["notes"], [Text("Paraphrased summary.")])`,
	})
	app := ui.NewTesterWith(func() { p.draw() }, 360, 320, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	app.Frame()
	app.Frame()
	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	popup := openSourcePreview(t, app, "Notes")
	if err := app.Focus("Open in Markdown"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	excerpt := excerptText(app)
	if excerpt == "" {
		t.Fatalf("preview omitted the long excerpt: %v", app.Texts())
	}
	beforeScroll, ok := app.Find(excerpt)
	if !ok {
		t.Fatalf("excerpt text is missing: %v", app.Texts())
	}
	app.Scroll(ui.Point{X: popup.Bounds.X + popup.Bounds.W/2, Y: popup.Bounds.Y + popup.Bounds.H/2}, 0, 2000)
	app.Frame()
	scrolled, ok := app.Find(excerpt)
	if !ok || scrolled.Y >= beforeScroll.Y {
		t.Fatalf("excerpt did not scroll: before=%+v after=%+v", beforeScroll, scrolled)
	}
	computes := 0
	v.excerptSource = func(raw string, loc sourceLocate, choice int) string {
		computes++
		return loc.excerpt(raw, choice)
	}
	v.excerpts = nil
	if app.Remakes() == nil {
		t.Fatal("tester did not record Dynamic remakes")
	}
	before := len(app.Remakes())
	app.Advance(1100 * time.Millisecond)
	app.Frame()
	app.Frame()
	if !app.Focused("Open in Markdown") {
		t.Fatal("unrelated timer tick dropped Open in Markdown focus")
	}
	after, ok := app.Find(excerpt)
	if !ok || after.Y != scrolled.Y {
		t.Fatalf("unrelated timer tick reset excerpt scroll: before=%v after=%+v", scrolled.Y, after)
	}
	if n := sourcePreviewRemakes(app, before); n != 0 {
		t.Fatalf("unrelated timer tick remade the preview %d times", n)
	}
	if computes != 0 {
		t.Fatalf("unrelated timer tick recomputed the excerpt %d times", computes)
	}
}

func TestSourceLocatePositiveNumberDoesNotCiteNegative(t *testing.T) {
	raw := "# Data\n\nNet loss was -1,240 yuan.\n"
	_, _, _, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Gain"], [["Net", 1240]])])`,
	})
	for _, hit := range loc.hits {
		if hit.text == "1,240" || hit.text == "1240" {
			t.Fatalf("positive 1240 cited negative amount %+v", loc.hits)
		}
	}
	if loc.kind == sourceLocateUnique && (len(loc.hits) != 1 || loc.hits[0].text != "Net") {
		t.Fatalf("positive 1240 locate = kind %d hits %+v, want section only or unique Net", loc.kind, loc.hits)
	}
	if loc.kind != sourceLocateSection && loc.kind != sourceLocateUnique {
		t.Fatalf("positive 1240 locate = kind %d hits %+v, want section only or unique Net", loc.kind, loc.hits)
	}
}

func TestSourceLocatePositiveDecimalDoesNotCiteNegative(t *testing.T) {
	raw := "# Data\n\nTemperature dropped to -12.5 C.\n"
	_, _, app, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Value"], [["Temp", 12.5]])])`,
	})
	if loc.kind != sourceLocateSection {
		t.Fatalf("positive 12.5 locate = kind %d hits %+v, want section only", loc.kind, loc.hits)
	}
	openSourcePreview(t, app, "Data")
	if !app.HasText("Section only") {
		t.Fatalf("positive 12.5 cited a negative temperature: %v", app.Texts())
	}
}

func TestSourceLocatePositivePercentDoesNotCiteNegative(t *testing.T) {
	raw := "# Data\n\nRevenue dropped -41% year over year.\n"
	_, _, app, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Share"], [["YoY", "41%"]])])`,
	})
	if loc.kind != sourceLocateSection {
		t.Fatalf("positive 41%% locate = kind %d hits %+v, want section only", loc.kind, loc.hits)
	}
	openSourcePreview(t, app, "Data")
	if !app.HasText("Section only") {
		t.Fatalf("positive 41%% cited a negative percent: %v", app.Texts())
	}
}

func TestSourceLocatePlainNumberDoesNotCitePercent(t *testing.T) {
	raw := "# Data\n\nSystem achieved 100% availability.\n"
	_, _, app, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Value"], [["Price", 100]])])`,
	})
	if loc.kind != sourceLocateSection {
		t.Fatalf("plain 100 locate = kind %d hits %+v, want section only", loc.kind, loc.hits)
	}
	openSourcePreview(t, app, "Data")
	if !app.HasText("Section only") {
		t.Fatalf("plain 100 cited a percent: %v", app.Texts())
	}
}

func TestSourceLocateRoundedFloatDoesNotCiteNearbyDecimal(t *testing.T) {
	raw := "# Data\n\nBaseline 1.23 and measured 1.234.\n"
	_, _, _, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Value"], [["Measured", 1.234]])])`,
	})
	if loc.kind != sourceLocateUnique || len(loc.hits) != 1 || loc.hits[0].text != "1.234" {
		t.Fatalf("table 1.234 locate = kind %d hits %+v, want unique 1.234", loc.kind, loc.hits)
	}
}

func TestSourceLocateNegativeTableHitsGroupedASCII(t *testing.T) {
	raw := "# Data\n\nNet loss was -1,240 yuan.\n"
	_, _, _, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Gain"], [["Net", -1240]])])`,
	})
	if loc.kind != sourceLocateUnique || len(loc.hits) != 1 || loc.hits[0].text != "-1,240" {
		t.Fatalf("table -1240 locate = kind %d hits %+v, want unique -1,240", loc.kind, loc.hits)
	}
}

func TestSourceLocateTablePercentUnitHitsPercent(t *testing.T) {
	raw := "# Data\n\nEarly openings reached 41%.\n"
	_, _, _, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Item", "Value"], [["Rate", 41, "%"]])])`,
	})
	if loc.kind != sourceLocateUnique || len(loc.hits) != 1 || loc.hits[0].text != "41%" {
		t.Fatalf("table 41 with %% locate = kind %d hits %+v, want unique 41%%", loc.kind, loc.hits)
	}
}

func TestSourceLocateRangeKeepsLeadingNumber(t *testing.T) {
	raw := "# Data\n\nStay between 100-200 ms.\n"
	_, _, _, loc := locateLoadedCard(t, raw, []string{
		`root = Col([card])`,
		`card = Source(["d"], [Table(["Metric", "Value"], [["Low", 100]])])`,
	})
	if loc.kind != sourceLocateUnique || len(loc.hits) != 1 || loc.hits[0].text != "100" {
		t.Fatalf("range 100-200 locate = kind %d hits %+v, want unique 100", loc.kind, loc.hits)
	}
}

func TestSourceLocateChoiceInvalidatesWhenSectionHashChanges(t *testing.T) {
	raw := "# Fees\n\nItem A: 9,000 元 wiring. Item B: 9,000 元 labor.\n\n# Fees\n\nItem A: 9,000 元 wiring. Item B: 9,000 元 labor.\n"
	viewJSON := `{"version":2,"sources":{"fees":{"heading":"Fees"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"KeyPoints","items":["9,000 元"],"sources":["fees"]}]}}]}`
	p, v, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	openSourcePreview(t, app, "Fees")
	if err := clickMatch(t, app, 2); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if v.previewSource.choice != 1 || v.previewSource.secHash == "" {
		t.Fatalf("choice was not stored with the section hash: %+v", v.previewSource)
	}
	renamed := "# Old\n\nItem A: 9,000 元 wiring. Item B: 9,000 元 labor.\n\n# Fees\n\nItem A: 9,000 元 wiring. Item B: 9,000 元 labor.\n"
	replaceWindowSource(t, p, renamed)
	v.index(renamed)
	ref, sec, found := v.source("fees")
	loc := locateSource(v.sourceText, ref, sec, found, []string{"9,000 元"}, v.notes)
	if got := v.previewSource.activeChoice(loc); got >= 0 {
		t.Fatalf("renamed duplicate heading kept choice %d", got)
	}

	rewritten := "# Fees\n\nItem X: 9,000 元 wiring. Item Y: 9,000 元 labor.\n\n# Fees\n\nItem A: 9,000 元 wiring. Item B: 9,000 元 labor.\n"
	p2, v2, _ := locateDoc(raw)
	p2.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: viewJSON})
	app2 := locateApp(p2)
	app2.Frame()
	app2.Frame()
	openSourcePreview(t, app2, "Fees")
	if err := clickMatch(t, app2, 2); err != nil {
		t.Fatal(err)
	}
	app2.Frame()
	replaceWindowSource(t, p2, rewritten)
	v2.index(rewritten)
	ref, sec, found = v2.source("fees")
	loc = locateSource(v2.sourceText, ref, sec, found, []string{"9,000 元"}, v2.notes)
	if got := v2.previewSource.activeChoice(loc); got >= 0 {
		t.Fatalf("same-length rewrite kept choice %d", got)
	}
}

func TestSourceReturnFocus(t *testing.T) {
	for _, tc := range []struct {
		name           string
		single, framed bool
		width          float32
	}{
		{"axPress", false, false, 760}, {"axFocus", false, false, 760}, {"failedBack", false, false, 760}, {"retired", false, false, 760}, {"scroll", false, false, 760}, {"interrupt", false, false, 760},
		{"second", false, false, 760}, {"fold", false, false, 260}, {"single", true, false, 760}, {"card", true, true, 760}, {"cardPair", false, true, 760},
		{"mouse", false, false, 760}, {"mouseBack", false, false, 760}, {"mouseJump", false, false, 760}, {"tab", false, false, 760}, {"clickTab", false, false, 760},
		{"hidden", false, false, 760}, {"missing", false, false, 760}, {"invalid", false, false, 760}, {"closed", false, false, 760}, {"failed", false, false, 760}, {"handoff", false, false, 760},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := "# First\n\nOne.\n\n# Second\n\nTwo.\n"
			p, v, _ := locateDoc(raw)
			ids, body := `"first", "second"`, `Text("Two.")`
			if tc.single {
				ids = `"second"`
			}
			if tc.framed {
				body = "Card([" + body + "])"
			}
			sources := map[string]genui.StatementSource{"first": {Heading: "First"}, "second": {Heading: "Second"}}
			tail := ""
			if tc.name == "scroll" {
				tail = strings.Repeat(`, Text("Following paragraph.")`, 40)
			}
			loadLocateView(t, p, raw, sources, []string{`$show = true`, `root = Col([$show ? evidence : Button("Show again", @Set($show, true))` + tail + `])`, `evidence = Source([` + ids + `], [` + body + `])`})
			model := func() nativeui.Model {
				ws := p.win.Workspace()
				ws.Page = workspace.WindowPageWorkspace
				return nativeui.Model{Workspace: ws, GenUI: true, ReturnToGenUI: p.win.Active().ViewMode == "markdown" && p.genUIOpen("doc")}
			}
			shell := nativeui.NewShell()
			state := nativeui.NewShellState(model())
			syncView := func() { state.Apply(model()); p.changed() }
			failBack := tc.name == "failedBack"
			app := ui.NewTesterWith(func() {
				shell.Mount(state, nativeui.Actions{SetMode: func(mode string) {
					if failBack {
						return
					}
					p.win.SetMode(mode)
					syncView()
				}}, nativeui.Slots{GenUI: p.draw, PrepareGenUIReturn: p.prepareGenUIReturn})
			}, 1100, 720, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			defer app.Close()
			app.Frame()
			app.Frame()
			activate := func(name string, mouse bool) {
				t.Helper()
				if tc.name == "axPress" || tc.name == "axFocus" {
					if !app.AccessPress(name, tc.name == "axFocus") {
						t.Fatalf("missing AXPress on %q", name)
					}
				} else if mouse {
					if err := app.Click(name); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := app.Focus(name); err != nil {
						t.Fatal(err)
					}
					app.Key(0, ui.KeyEnter)
				}
			}
			mouseJump := tc.name == "mouse" || tc.name == "mouseJump"
			activate("Second", mouseJump)
			app.Frame()
			if tc.name == "failed" {
				if v.previewSource.key == "" {
					t.Fatal("missing preview")
				}
				v.openSource(workspace.Section{Start: -1})
				if v.sourceReturn.key != "" || p.win.Active().ViewMode != "genui" {
					t.Fatal("failed reveal retained return focus")
				}
				return
			}
			oldAnchor := *sourcePreviewTargetForKey(v.previewTargets, v.previewSource.key).anchor
			activate("Open in Markdown", mouseJump)
			if tc.name == "scroll" {
				v.reading.scroll.ScrollTo(0, 180)
			}
			if p.win.Active().ViewMode != "markdown" || (v.sourceReturn.key != "") == mouseJump {
				t.Fatalf("jump: %s %+v", p.win.Active().ViewMode, v.sourceReturn)
			}
			syncView()
			app.Frame()
			switch tc.name {
			case "hidden":
				v.reading.surface.Session.Set("$show", false)
				v.reading.surface.refresh()
				v.reading.syncSlots()
			case "closed":
				p.win.SetMode("markdown")
				syncView()
			case "handoff":
				v.preview = &Reading{}
				loadLocateView(t, p, raw, sources, []string{`root = Col([Text("Changed")])`})
			}
			if tc.name == "closed" || tc.name == "handoff" {
				if v.sourceReturn.key != "" {
					t.Fatal("stale return after " + tc.name)
				}
				return
			}
			app.Resize(tc.width, 720)
			if failBack {
				activate("Back to GenUI", false)
				if v.sourceReturn.armed {
					t.Fatal("failed mode switch left return armed")
				}
				failBack = false
			}
			tab := tc.name == "failedBack" || tc.name == "tab" || tc.name == "clickTab"
			if tab {
				activate("GenUI", tc.name == "clickTab")
			} else {
				activate("Back to GenUI", tc.name == "mouse" || tc.name == "mouseBack")
			}
			if tc.name == "mouseBack" && v.sourceReturn.armed {
				t.Fatal("mouse return armed")
			}
			p.bump()
			app.Frame()
			if tc.name == "interrupt" {
				app.ClickAt(ui.Point{X: 10, Y: 10})
			}
			key := v.sourceReturn.key
			if tc.name == "retired" || tc.name == "missing" || tc.name == "invalid" {
				target := sourcePreviewTargetForKey(v.previewTargets, key)
				if target == nil {
					t.Fatal("expected pending target")
				}
				if tc.name == "retired" {
					if oldAnchor.Valid() {
						t.Fatal("old anchor still mounted")
					}
					target.anchor = &oldAnchor
				} else if tc.name == "invalid" {
					target.anchor = nil
				} else {
					v.previewTargets = nil
				}
			}
			app.Frame()
			if v.sourceReturn.key != "" {
				t.Fatal("unconsumed return")
			}
			if tc.name == "hidden" {
				activate("Show again", false)
				app.Frame()
				app.Frame()
				if _, ok := app.AccessNamed("Second"); !ok || app.Focused("Second") {
					t.Fatal("remounted source missing or stole focus")
				}
				return
			}
			if tc.name == "interrupt" || tc.name == "retired" || tab || mouseJump || tc.name == "mouseBack" || tc.name == "missing" || tc.name == "invalid" {
				app.MoveTo(ui.Point{X: 10, Y: 10})
				app.Frame()
				if app.Focused("Second") {
					t.Fatal("unexpected focus")
				}
				if (tc.name == "tab" || tc.name == "failedBack") && !app.Focused("GenUI") {
					t.Fatal("tab lost focus")
				}
				return
			}
			want := "Second"
			if tc.width == 260 {
				want = "2 sources"
			}
			if !app.Focused(want) {
				t.Fatalf("return did not focus %s, mode=%s", want, p.win.Active().ViewMode)
			}
			if tc.name == "scroll" && v.reading.scroll.Y() != 180 {
				t.Fatalf("scroll moved to %v", v.reading.scroll.Y())
			}
			if (tc.name == "axPress" || tc.name == "axFocus") && !v.previewTargets[1].anchor.FocusVisible() {
				t.Fatal("missing focus ring")
			}
			if err := app.Focus("Generation request"); err != nil {
				t.Fatal(err)
			}
			app.Resize(920, 720)
			app.Frame()
			app.Frame()
			if !app.Focused("Generation request") {
				t.Fatal("source took focus back")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSourceReturnFocusDocumentSwitch(t *testing.T) {
	p, v, d := locateDoc("A")
	v.sourceReturn = sourceReturnFocus{key: "source", armed: true}
	other := workspace.DocumentInfo{ID: "other", ViewMode: "markdown"}
	p.win = nativeui.SceneWindow(workspace.WorkspaceSnapshot{ActiveID: other.ID, Documents: []workspace.DocumentInfo{d, other}}, workspace.NavSnapshot{}, nil, "B", portrait.DefaultSpace, false)
	p.changed()
	if v.sourceReturn.key != "" || v.panelClosed {
		t.Fatal("switch must drop pending focus while keeping original view open")
	}
}
