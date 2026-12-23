package nativegenui

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func startPreviewHandoff(t *testing.T, id, rawDoc string, sources map[string]genui.StatementSource, statements []string) (*documentView, *panel, *ui.Tester) {
	t.Helper()
	v := &documentView{loaded: true}
	v.index(rawDoc)
	p := &panel{
		win:   testWindow(),
		views: map[string]*documentView{id: v},
	}
	doc := workspace.DocumentInfo{ID: id, Name: id + ".md", Path: "/tmp/" + id + ".md"}
	app := ui.NewTester(func() {
		p.drawReader(v, doc, rawDoc, v.run.active())
	}, 760, 720)
	app.Frame()
	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: sources, Statements: statements}
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &preview})
	app.Frame()
	app.Frame()
	return v, p, app
}

func commitPreviewHandoff(t *testing.T, v *documentView, p *panel, app *ui.Tester, id, rawDoc string, sources map[string]genui.StatementSource, statements []string) {
	t.Helper()
	p.updated(genui.ViewEvent{
		ID:     id,
		Exists: true,
		Text:   candidateJSON(t, rawDoc, sources, statements),
	})
	v.finished(nil)
	app.Frame()
	app.Frame()
}

func TestPreviewHandoffKeepsNumericAndBooleanChoicesAndTextEdits(t *testing.T) {
	numeric := []string{
		`root = Col([summary, controls, vendor_jia, vendor_yi, vendor_bing, notes])`,
		`$budget = 15000`,
		`summary = Source(["scope"], [Text($budget == 17000 ? "17,000 元内可确认符合的是甲和丙。乙缺调试价，仍待核。" : "15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。")])`,
		`controls = Source(["scope"], [SegmentedControl($budget, [{value:15000,label:"15,000 元"},{value:17000,label:"17,000 元"}])])`,
		`vendor_jia = Source(["jia"], [Card([Title("甲方案", "sm"), Text("施工合计 14,000 元（布线 6,000 + 安装 5,000 + 调试 3,000）"), Badge("甲：符合", "success")])])`,
		`vendor_yi = Source(["yi"], [Card([Title("乙方案", "sm"), Text("已知布线与安装 9,000 元；调试费用另计，未列金额"), Badge("乙：待核", "warning")])])`,
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工合计 16,000 元（布线 8,000 + 安装 4,000 + 调试 4,000）"), Badge($budget == 17000 ? "丙：符合" : "丙：超出 1,000 元", $budget == 17000 ? "success" : "danger")])])`,
		`notes = Source(["scope"], [Card([Title("核算边界", "sm"), Text("仅计布线、安装与调试，剔除设备购置费；未知金额不按零计。")])])`,
	}
	v, p, app := startPreviewHandoff(t, "b2n", b2Document, b2Sources, numeric)
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("丙：符合") {
		t.Fatalf("numeric preview choice did not update 丙: %v", app.Texts())
	}
	commitPreviewHandoff(t, v, p, app, "b2n", b2Document, b2Sources, numeric)
	if !app.HasText("丙：符合") || app.HasText("丙：超出 1,000 元") {
		t.Fatalf("numeric budget was reset on handoff: %v", app.Texts())
	}
	if app.HasText("Reset") || app.HasText("was reset") || app.HasText("已重置") {
		t.Fatalf("numeric handoff showed a reset notice: %v", app.Texts())
	}
	if got, _ := v.reader().session.Get("$budget"); got != float64(17000) {
		t.Fatalf("numeric budget after handoff = %#v, want 17000", got)
	}

	flags := []string{
		`root = Col([toggle, ready, agree, note])`,
		`$flag = false`,
		`$agreed = false`,
		`$amount = 12`,
		`toggle = SegmentedControl($flag, [{value:false,label:"Off"},{value:true,label:"On"}])`,
		`ready = Text($flag ? "Flag on" : "Flag off")`,
		`agree = Checkbox($agreed, "Include notes")`,
		`note = Input($amount, "Amount")`,
		`shown = Text("Amount " + $amount)`,
	}
	flags[0] = `root = Col([toggle, ready, agree, note, shown])`
	v, p, app = startPreviewHandoff(t, "flags", a2Document, a2Sources, flags)
	if err := app.Click("On"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Include notes"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Amount"); err != nil {
		t.Fatal(err)
	}
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("18")
	app.Frame()
	app.Frame()
	if !app.HasText("Flag on") || !app.HasText("Amount 18") {
		t.Fatalf("preview edits did not apply: %v", app.Texts())
	}
	commitPreviewHandoff(t, v, p, app, "flags", a2Document, a2Sources, flags)
	if !app.HasText("Flag on") {
		t.Fatalf("boolean choice was lost on handoff: %v", app.Texts())
	}
	box, ok := app.AccessByRole(ui.RoleCheckBox, "Include notes")
	if !ok || !box.Checked {
		t.Fatalf("checkbox was lost on handoff: %+v ok=%v texts=%v", box, ok, app.Texts())
	}
	if !app.HasText("Amount 18") {
		t.Fatalf("text input bound to a number was lost on handoff: %v", app.Texts())
	}
	if app.HasText("was reset") || app.HasText("Reset") {
		t.Fatalf("compatible edits showed a reset notice: %v", app.Texts())
	}
}

func TestPreviewHandoffResetsDeclaredTypeChangesAndKeepsNoticesBesideControls(t *testing.T) {
	preview := []string{
		`root = Col([budgetBox, keep])`,
		`$budget = "15000"`,
		`budgetBox = Card([SegmentedControl($budget, [{value:"15000",label:"15,000"},{value:"17000",label:"17,000"}], true), Text($budget == "17000" ? "Picked 17000" : "Picked 15000")])`,
		`keep = Text("Still here")`,
	}
	committed := []string{
		`root = Col([budgetBox, keep, reset])`,
		`$budget = 15000`,
		`budgetBox = Card([SegmentedControl($budget, [{value:15000,label:"15,000"},{value:17000,label:"17,000"}], true), Text($budget == 17000 ? "Picked 17000" : "Picked 15000")])`,
		`keep = Text("Still here")`,
		`reset = Button("Restore budget", @Reset($budget))`,
	}
	v, p, app := startPreviewHandoff(t, "typed", a2Document, a2Sources, preview)
	if err := app.Click("17,000"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("Picked 17000") {
		t.Fatalf("preview did not take 17000: %v", app.Texts())
	}
	commitPreviewHandoff(t, v, p, app, "typed", a2Document, a2Sources, committed)
	if !app.HasText("Picked 15000") || app.HasText("Picked 17000") {
		t.Fatalf("declared type change did not reset budget: %v", app.Texts())
	}
	notice := "This value was reset because its type changed."
	if !app.HasText(notice) {
		t.Fatalf("missing type-reset notice: %v", app.Texts())
	}
	joined := strings.Join(app.Texts(), "\n")
	if strings.Contains(joined, "$budget") || strings.Contains(joined, "root/") {
		t.Fatalf("type-reset notice exposed an internal name or path:\n%s", joined)
	}
	texts := app.Texts()
	noticeAt, optionAt, keepAt := -1, -1, -1
	for i, text := range texts {
		switch text {
		case "17,000":
			optionAt = i
		case notice:
			noticeAt = i
		case "Still here":
			keepAt = i
		}
	}
	if optionAt < 0 || noticeAt < 0 || keepAt < 0 || !(optionAt < noticeAt && noticeAt < keepAt) {
		t.Fatalf("type-reset notice was not next to the control: option=%d notice=%d keep=%d texts=%v", optionAt, noticeAt, keepAt, texts)
	}

	if err := app.Click("Restore budget"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if app.HasText(notice) {
		t.Fatalf("@Reset did not clear the type-reset notice: %v", app.Texts())
	}
}

func TestPreviewHandoffKeepsUnboundPopoverAndFlashcardFieldsAndDatePicker(t *testing.T) {
	preview := []string{
		`root = Col([Popover(Badge("Details"), Input("aside", null, "text", "Popover aside")), Flashcard(Input("front", null, "text", "Card front"), "Back side"), DatePicker($when, "When"), Text("Date " + $when)])`,
		`$when = "2026-06-01"`,
	}
	v, p, app := startPreviewHandoff(t, "slots", a2Document, a2Sources, preview)
	if err := app.Click("Card front"); err != nil {
		t.Fatalf("clicking flashcard input: %v texts=%v", err, app.Texts())
	}
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("kept-card")
	app.Frame()
	if err := app.Click("When"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("June 20, 2026"); err != nil {
		t.Fatalf("choosing June 20, 2026: %v texts=%v", err, app.Texts())
	}
	app.Frame()
	app.Frame()
	if got, _ := v.reader().session.Get("$when"); got != "2026-06-20" {
		t.Fatalf("preview date = %#v, want 2026-06-20 texts=%v", got, app.Texts())
	}
	if err := app.Click("Details"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if err := app.Click("Popover aside"); err != nil {
		t.Fatalf("clicking popover input: %v texts=%v", err, app.Texts())
	}
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("kept-aside")
	app.Frame()
	if err := app.Click("Details"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()

	commitPreviewHandoff(t, v, p, app, "slots", a2Document, a2Sources, preview)
	if app.HasText("removed") || app.HasText("was reset") {
		t.Fatalf("slot handoff showed a removal or reset notice: %v", app.Texts())
	}
	if got := v.reader().session.Field("", "root/1/front/0"); got != "kept-card" {
		t.Fatalf("flashcard input lost state: %#v touched=%v texts=%v", got, v.reader().touched, app.Texts())
	}
	if got := v.reader().session.Field("", "root/0/content/0"); got != "kept-aside" {
		t.Fatalf("popover content input lost state: %#v touched=%v texts=%v", got, v.reader().touched, app.Texts())
	}
	if got, _ := v.reader().session.Get("$when"); got != "2026-06-20" {
		t.Fatalf("date picker lost 2026-06-20 on handoff: %#v texts=%v", got, app.Texts())
	}
	if !app.HasText("6/20/2026") && !app.HasText("Date 2026-06-20") {
		t.Fatalf("date picker UI lost the chosen day: %v", app.Texts())
	}
	if err := app.Click("Details"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if aside, ok := app.AccessNamed("Popover aside"); ok && aside.Value != "kept-aside" {
		t.Fatalf("popover content input lost state: %+v texts=%v", aside, app.Texts())
	}
}

func TestPreviewHandoffOmitsRemovedStateNotices(t *testing.T) {
	preview := []string{
		`root = Col([filter, extra])`,
		`$tempFilter = "off"`,
		`filter = SegmentedControl($tempFilter, [{value:"off",label:"All"},{value:"fast",label:"Fast"}])`,
		`extra = Input("draft", null, "text", "Scratch")`,
	}
	committed := []string{
		`root = Col([kept])`,
		`kept = Text("Formal view")`,
	}
	v, p, app := startPreviewHandoff(t, "gone", a2Document, a2Sources, preview)
	if err := app.Click("Fast"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Scratch"); err != nil {
		t.Fatal(err)
	}
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("temp")
	app.Frame()
	commitPreviewHandoff(t, v, p, app, "gone", a2Document, a2Sources, committed)
	if !app.HasText("Formal view") {
		t.Fatalf("committed view missing: %v", app.Texts())
	}
	joined := strings.Join(app.Texts(), "\n")
	for _, leak := range []string{"removed", "was reset", "tempFilter", "Scratch", "$", "root/", "已移除"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("removed state still showed %q in:\n%s", leak, joined)
		}
	}
}
