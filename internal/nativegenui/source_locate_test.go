package nativegenui

import (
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
	if err := app.Click("Match 2"); err != nil {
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
	if anchor > start || head < end {
		t.Fatalf("乙方案 jump = %d..%d, want to cover %d..%d", anchor, head, start, end)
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
