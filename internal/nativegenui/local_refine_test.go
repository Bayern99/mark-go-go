package nativegenui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func b2ViewText(t *testing.T, request string, statements []string) string {
	t.Helper()
	return viewTextWithRequest(t, candidateJSON(t, b2Document, b2Sources, statements), request)
}

func viewTextWithRequest(t *testing.T, raw, request string) string {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal([]byte(raw), &file); err != nil {
		t.Fatal(err)
	}
	file["request"] = request
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func withStatementUpdate(t *testing.T, base string, updates []string) string {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal([]byte(base), &file); err != nil {
		t.Fatal(err)
	}
	messages, _ := file["a2ui"].([]any)
	messages = append(messages, map[string]any{
		"version": "1.0",
		"updateComponents": map[string]any{
			"surfaceId":  "view",
			"components": updates,
		},
	})
	file["a2ui"] = messages
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func hoverNamedCard(t *testing.T, app *ui.Tester, title string) ui.Rect {
	t.Helper()
	card, ok := app.Find(title)
	if !ok {
		t.Fatalf("card %q is missing: %v", title, app.Texts())
	}
	app.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	app.Frame()
	return card
}

func clickNearestUpdate(t *testing.T, app *ui.Tester, title string) {
	t.Helper()
	card := hoverNamedCard(t, app, title)
	var best ui.AccessInfo
	found := false
	bestDist := float32(1e9)
	cx, cy := card.X+card.W/2, card.Y+card.H/2
	for _, info := range app.AccessAll() {
		if info.Name != "Update card" {
			continue
		}
		dx := info.Bounds.X + info.Bounds.W/2 - cx
		dy := info.Bounds.Y + info.Bounds.H/2 - cy
		dist := dx*dx + dy*dy
		if !found || dist < bestDist {
			best, bestDist, found = info, dist, true
		}
	}
	if !found {
		t.Fatalf("Update card is missing after hovering %q: %v", title, app.Texts())
	}
	app.ClickAt(ui.Point{X: best.Bounds.X + best.Bounds.W/2, Y: best.Bounds.Y + best.Bounds.H/2})
	app.Frame()
}

func b2BudgetChecked(t *testing.T, app *ui.Tester, label string) {
	t.Helper()
	seg, ok := app.AccessByRole(ui.RoleRadio, label)
	if !ok {
		seg, ok = app.AccessNamed(label)
	}
	if !ok || !seg.Checked {
		t.Fatalf("%s lost checked state: %+v present=%v texts=%v", label, seg, ok, app.Texts())
	}
}

type b2RefineHarness struct {
	t      *testing.T
	p      *panel
	v      *documentView
	d      workspace.DocumentInfo
	app    *ui.Tester
	doc    string
	view   string
	uiq    chan func()
	done   chan error
	gotReq genui.GenerateRequest
	mdPath string
}

func startB2Refine(t *testing.T) *b2RefineHarness {
	t.Helper()
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "b2.md")
	if err := os.WriteFile(mdPath, []byte(b2Document), 0o644); err != nil {
		t.Fatal(err)
	}
	view := b2ViewText(t, "Compare construction budgets", b2Statements)
	if err := os.WriteFile(genui.ViewPath(mdPath), []byte(view), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: mdPath}
	v := &documentView{loaded: true}
	v.index(b2Document)
	h := &b2RefineHarness{t: t, v: v, d: doc, doc: b2Document, view: view, mdPath: mdPath, done: make(chan error, 1)}
	h.p = &panel{
		win:      lifecycleWindow(doc, b2Document),
		views:    map[string]*documentView{"b2": v},
		settings: lifecycleSettings(),
		launchGeneration: func(_ context.Context, _ string, req genui.GenerateRequest, _ func(genui.GenerateProgress) error) <-chan error {
			h.gotReq = req
			return h.done
		},
	}
	h.uiq = queuePanelUI(h.p)
	h.app = ui.NewTester(func() {
		raw := h.doc
		if src := h.p.win.Source(); src != nil {
			raw = src.Source()
		}
		h.p.drawReader(h.v, h.d, raw, h.v.busy(h.d))
	}, 760, 720)
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: view})
	h.app.Frame()
	h.app.Frame()
	if err := h.app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("丙：符合") || !h.app.HasText("乙：待核") {
		t.Fatalf("B2 snapshot is not 17,000 元 with 丙 matching: %v", h.app.Texts())
	}
	clickField(t, h.app, "Generation request")
	h.app.Key(ui.Cmd, ui.KeyA)
	h.app.Type("Keep this draft")
	h.app.Frame()
	clickNearestUpdate(t, h.app, "丙方案")
	h.app.Frame()
	h.app.Frame()
	if h.v.refineTarget != "vendor_bing" || !h.app.HasText("Adjust this block") {
		t.Fatalf("selecting 丙 did not mark the block: target=%q texts=%v", h.v.refineTarget, h.app.Texts())
	}
	if h.v.request != "" {
		t.Fatalf("selecting a target left the draft in the instruction field: %q", h.v.request)
	}
	return h
}

func TestLocalRefineTargetEscapeRestoresDraftFocusAndIgnoresIME(t *testing.T) {
	h := startB2Refine(t)
	if !h.app.Focused("Generation request") {
		t.Fatal("selecting a target did not focus the generation request")
	}
	h.app.Type("Split the fees")
	h.app.Frame()
	h.app.Compose("ceshi", 5)
	h.app.Frame()
	h.app.Key(0, ui.KeyEscape)
	h.app.Frame()
	if h.v.refineTarget != "vendor_bing" || h.v.request != "Split the fees" {
		t.Fatalf("Escape during IME composition cancelled the target: target=%q request=%q", h.v.refineTarget, h.v.request)
	}
	h.app.Compose("", 0)
	h.app.Frame()
	h.app.Key(0, ui.KeyEscape)
	h.app.Frame()
	h.app.Frame()
	if h.v.refineTarget != "" || h.v.request != "Keep this draft" {
		t.Fatalf("Escape did not restore the draft: target=%q request=%q", h.v.refineTarget, h.v.request)
	}
	if !h.app.Focused("Generation request") {
		t.Fatal("Escape did not restore focus to the generation request")
	}
	if h.app.HasText("Adjust this block") {
		t.Fatal("Escape left the target chip visible")
	}
}

func TestLocalRefineTableTargetShowsTheReplacementScope(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{win: lifecycleWindow(doc, a2Document), views: map[string]*documentView{"doc": v}, settings: lifecycleSettings()}
	app := ui.NewTester(func() { p.drawReader(v, doc, a2Document, v.busy(doc)) }, 760, 640)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()
	clickNearestUpdate(t, app, "测试统计")
	app.Frame()
	if v.refineTarget != "detail" || !app.HasText("Adjust this table") {
		t.Fatalf("table row target = %q texts=%v, want detail / Adjust this table", v.refineTarget, app.Texts())
	}
	if strings.Contains(strings.Join(app.Texts(), "\n"), "$") || strings.Contains(strings.Join(app.Texts(), "\n"), "vendor_") {
		t.Fatalf("scope label exposed an internal name: %v", app.Texts())
	}
}

func TestLocalRefineKeepsBudgetJudgementsAndRestoresTheDraft(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if h.gotReq.Reason != genui.UpdateRefine || h.gotReq.Instruction != "Split 丙 construction fees" || h.gotReq.Request != "Compare construction budgets" {
		t.Fatalf("refine request = %+v", h.gotReq)
	}
	if len(h.gotReq.ReplaceIDs) != 1 || h.gotReq.ReplaceIDs[0] != "vendor_bing" {
		t.Fatalf("refine replace IDs = %v", h.gotReq.ReplaceIDs)
	}
	if !strings.Contains(h.gotReq.Conditions, "17000") {
		t.Fatalf("refine conditions = %q, want the current 17,000 budget", h.gotReq.Conditions)
	}
	next := withStatementUpdate(t, h.view, []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	})
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	h.v.finished(nil)
	h.app.Frame()
	h.app.Frame()
	for _, want := range []string{"8,000 + 4,000 + 4,000", "16,000", "丙：符合", "乙：待核", "甲：符合"} {
		if !h.app.HasText(want) {
			t.Fatalf("split view missing %q: %v", want, h.app.Texts())
		}
	}
	b2BudgetChecked(t, h.app, "17,000 元")
	if h.v.request != "Keep this draft" {
		t.Fatalf("draft after refine = %q, want the unsent draft", h.v.request)
	}
	if raw, err := os.ReadFile(h.mdPath); err != nil || string(raw) != b2Document {
		t.Fatalf("local refine wrote the Markdown source: %q %v", raw, err)
	}

	h.v.snapshot.CanUndo = true
	h.p.undoView = func(context.Context, string) error {
		h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: false, Text: h.view})
		return nil
	}
	if err := h.app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	if err := h.app.Click("Restore previous view"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	if h.app.HasText("8,000 + 4,000 + 4,000") || !h.app.HasText("施工合计 16,000 元（布线 8,000 + 安装 4,000 + 调试 4,000）") {
		t.Fatalf("undo did not restore the previous display: %v", h.app.Texts())
	}
	if !h.app.HasText("丙：符合") || !h.app.HasText("乙：待核") {
		t.Fatalf("undo changed budget judgements: %v", h.app.Texts())
	}
	b2BudgetChecked(t, h.app, "17,000 元")
}

func TestLocalBudgetRevertUpdatesBingWhileKeepingTheViewedRow(t *testing.T) {
	h := startB2Refine(t)
	if err := h.app.Click("15,000 元"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("丙方案") || !h.app.HasText("丙：超出 1,000 元") || h.app.HasText("丙：符合") {
		t.Fatalf("reverting to 15,000 元 did not update 丙: %v", h.app.Texts())
	}
	if !h.app.HasText("甲：符合") || !h.app.HasText("乙：待核") {
		t.Fatalf("reverting budget changed 甲 or 乙: %v", h.app.Texts())
	}
	b2BudgetChecked(t, h.app, "15,000 元")
}

func TestSourceRefreshUpdatesYiAndDropsTheUnlistedFeeSentence(t *testing.T) {
	h := startB2Refine(t)
	h.app.Key(0, ui.KeyEscape)
	h.app.Frame()
	changed := strings.Replace(b2Document, "调试费用另计，未列金额。", "调试 7,000 元。", 1)
	src := h.p.win.Source()
	if err := src.Apply(src.Version(), 0, len(src.Source()), src.Source(), changed); err != nil {
		t.Fatal(err)
	}
	h.doc = changed
	h.v.index(changed)
	h.app.Frame()
	h.app.Frame()
	if ids := h.v.changedIDs(); len(ids) == 0 {
		t.Fatal("editing 乙 did not mark a changed source")
	}
	if err := h.app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	label := "Regenerate changed (" + strconv.Itoa(len(h.v.changedIDs())) + ")"
	if err := h.app.Click(label); err != nil {
		t.Fatal(err)
	}
	if h.gotReq.Reason != genui.UpdateRefresh || h.gotReq.Instruction != "" {
		t.Fatalf("refresh request = %+v", h.gotReq)
	}
	next := withStatementUpdate(t, h.view, []string{
		`vendor_yi = Source(["yi"], [Card([Title("乙方案", "sm"), Text("施工合计 16,000 元（布线与安装 9,000 + 调试 7,000）"), Badge($budget == "17000" ? "乙：符合" : "乙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	})
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	h.v.finished(nil)
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("施工合计 16,000 元（布线与安装 9,000 + 调试 7,000）") || h.app.HasText("未列金额") {
		t.Fatalf("source refresh did not replace 乙 evidence: %v", h.app.Texts())
	}
	if !h.app.HasText("乙：符合") {
		t.Fatalf("at 17,000 元 refreshed 乙 is not matching: %v", h.app.Texts())
	}
	if err := h.app.Click("15,000 元"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	if !h.app.HasText("乙：超出 1,000 元") {
		t.Fatalf("at 15,000 元 refreshed 乙 is not over budget: %v", h.app.Texts())
	}
}

func TestLocalRefineCancelErrorAndStaleDocumentLeaveTheViewAlone(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if !h.v.run.active() {
		t.Fatal("refine generate did not start")
	}
	h.v.finished(context.Canceled)
	h.app.Frame()
	h.app.Frame()
	if h.app.HasText("8,000 + 4,000 + 4,000") || !h.app.HasText("丙：符合") || !h.app.HasText("乙：待核") {
		t.Fatalf("cancel committed a local refine: %v", h.app.Texts())
	}
	b2BudgetChecked(t, h.app, "17,000 元")

	h.done = make(chan error, 1)
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("The update did not change the selected block.") && !h.app.HasText("Generation failed") {
		t.Fatalf("rejected patch did not show a nearby explanation: %v", h.app.Texts())
	}
	if !h.app.HasText("丙：符合") || h.app.HasText("8,000 + 4,000 + 4,000") {
		t.Fatalf("rejected patch changed the committed view: %v", h.app.Texts())
	}

	stale := h.v
	staleID := stale.run.currentID()
	other := &documentView{loaded: true}
	other.index(a2Document)
	h.p.views["a2"] = other
	h.p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	if h.p.views["b2"] == stale && stale.run.is(staleID) {
		stale.finished(nil)
	}
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: b2ViewText(t, "Compare construction budgets", b2Statements)})
	h.app.Frame()
	if other.reading.surface == nil || !strings.Contains(strings.Join(func() []string {
		app := ui.NewTester(other.drawReading, 640, 480)
		app.Frame()
		return app.Texts()
	}(), "\n"), "28.4%") {
		t.Fatal("a late B2 refine polluted the other document")
	}
}
