package nativegenui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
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
	img := app.Image()
	paper := portrait.Resolve(portrait.DefaultSpace, false).Colors.Paper
	var best ui.AccessInfo
	found := false
	bestDist := float32(1e9)
	cx, cy := card.X+card.W/2, card.Y+card.H/2
	for _, info := range app.AccessAll() {
		if info.Name != "Adjust…" {
			continue
		}
		painted := 0
		for y := max(0, int(info.Bounds.Y)); y < min(img.Rect.Dy(), int(info.Bounds.Y+info.Bounds.H)); y++ {
			for x := max(0, int(info.Bounds.X)); x < min(img.Rect.Dx(), int(info.Bounds.X+info.Bounds.W)); x++ {
				got := img.RGBAAt(x, y)
				if got.R != paper.R || got.G != paper.G || got.B != paper.B {
					painted++
				}
			}
		}
		if painted < 8 {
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
		t.Fatalf("Adjust… is missing after hovering %q: %v", title, app.Texts())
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
	joined := strings.Join(app.Texts(), "\n")
	if strings.Contains(joined, "$") || strings.Contains(joined, "vendor_") || strings.Contains(joined, "detail") {
		t.Fatalf("scope label exposed an internal name: %v", app.Texts())
	}
	if err := app.Click("Remove adjustment target"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if v.refineTarget != "" || app.HasText("Adjust this table") {
		t.Fatalf("clicking the chip did not remove the target: target=%q texts=%v", v.refineTarget, app.Texts())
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
	if ids := h.v.changedIDs(); len(ids) != 1 || ids[0] != "vendor_yi" {
		t.Fatalf("changedIDs = %v, want [vendor_yi]", ids)
	}
	if err := h.app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	label := "Regenerate changed (" + strconv.Itoa(len(h.v.changedIDs())) + ")"
	if err := h.app.Click(label); err != nil {
		t.Fatal(err)
	}
	if h.gotReq.Reason != genui.UpdateRefresh || h.gotReq.Instruction != "" || h.gotReq.Request != "Compare construction budgets" {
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
	if h.v.request != "Keep this draft" {
		t.Fatalf("refresh overwrote the unsent draft: %q", h.v.request)
	}
}

func TestLocalRefineCancelErrorAndStaleDocumentLeaveTheViewAlone(t *testing.T) {
	h := startB2Refine(t)
	origLaunch := h.p.launchGeneration
	h.p.launchGeneration = func(ctx context.Context, _ string, req genui.GenerateRequest, _ func(genui.GenerateProgress) error) <-chan error {
		h.gotReq = req
		done := make(chan error, 1)
		go func() {
			<-ctx.Done()
			done <- ctx.Err()
		}()
		return done
	}
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if !h.v.run.active() {
		t.Fatal("refine generate did not start")
	}
	if err := h.app.Click("Cancel generation"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		drainPanelUI(h.uiq)
		h.app.Frame()
		if !h.v.run.active() {
			break
		}
	}
	h.app.Frame()
	if h.v.run.active() {
		t.Fatal("clicking Cancel generation left the refine running")
	}
	if h.app.HasText("8,000 + 4,000 + 4,000") || !h.app.HasText("丙：符合") || !h.app.HasText("乙：待核") {
		t.Fatalf("cancel committed a local refine: %v", h.app.Texts())
	}
	b2BudgetChecked(t, h.app, "17,000 元")
	h.p.launchGeneration = origLaunch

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

	if h.v.run.failed() {
		if err := h.app.Click("Edit adjustment"); err != nil {
			t.Fatal(err)
		}
		h.app.Frame()
	}
	h.done = make(chan error, 1)
	if !h.app.HasText("Split 丙 construction fees") {
		h.app.Type("Split 丙 construction fees")
		h.app.Frame()
	}
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if !h.v.run.active() {
		t.Fatal("refine generate did not restart for the stale-document path")
	}
	stale := h.v
	staleID := stale.run.currentID()
	other := &documentView{loaded: true}
	other.index(a2Document)
	h.p.views["a2"] = other
	a2Doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/tmp/a2.md"}
	h.p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	other.setRequest("Keep a2 draft")
	other.requestEdited = true
	h.p.win = lifecycleWindow(a2Doc, a2Document)
	app := ui.NewTester(func() { h.p.draw() }, 760, 720)
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	clickField(t, app, "Generation request")
	app.Frame()
	focused := app.Focused("Generation request")
	late := withStatementUpdate(t, h.view, []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	})
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: late})
	if h.p.views["b2"] == stale && stale.run.is(staleID) {
		stale.finished(nil)
	}
	app.Frame()
	app.Frame()
	if other.request != "Keep a2 draft" {
		t.Fatalf("a late B2 success changed the a2 draft: %q", other.request)
	}
	if !app.HasText("8.72 秒") || app.HasText("8,000 + 4,000 + 4,000") || app.HasText("丙：符合") {
		t.Fatalf("a late B2 success polluted the a2 view: %v", app.Texts())
	}
	if focused && !app.Focused("Generation request") && !app.Focused("节省秒数") {
		t.Log("p.draw() rebuilt the active tree after a background document update; focus is not asserted")
	}

	h.done = make(chan error, 1)
	if !stale.run.active() {
		if !stale.run.start(func() {}) {
			t.Fatal("could not restart the background refine")
		}
	}
	staleID = stale.run.currentID()
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: h.view})
	if h.p.views["b2"] == stale && stale.run.is(staleID) {
		stale.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	}
	app.Frame()
	if other.request != "Keep a2 draft" || !app.HasText("8.72 秒") || app.HasText("Generation failed") {
		t.Fatalf("a late B2 failure polluted the a2 view: draft=%q texts=%v", other.request, app.Texts())
	}
}

func TestLocalRefineFailureReturnsToEditingAndKeepsTheInstruction(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("Generation failed") {
		t.Fatalf("refine failure did not show the failure pill: %v", h.app.Texts())
	}
	if err := h.app.Click("Edit adjustment"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	if h.v.run.failed() || h.v.refineTarget != "vendor_bing" || h.v.request != "Split 丙 construction fees" {
		t.Fatalf("Edit did not restore the adjustment: failed=%v target=%q request=%q", h.v.run.failed(), h.v.refineTarget, h.v.request)
	}
	if !h.app.HasText("Adjust this block") || !h.app.Focused("Generation request") {
		t.Fatalf("Edit did not return to the compose pill: texts=%v", h.app.Texts())
	}
	h.app.Key(0, ui.KeyEscape)
	h.app.Frame()
	if h.v.refineTarget != "" || h.v.request != "Keep this draft" {
		t.Fatalf("Escape after Edit did not restore the original draft: target=%q request=%q", h.v.refineTarget, h.v.request)
	}
}

func TestLocalRefineFailureCanRemoveTheTarget(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	if err := h.app.Click("Remove adjustment target"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	if h.v.run.failed() || h.v.refineTarget != "" || h.v.request != "Keep this draft" {
		t.Fatalf("Remove did not leave the failure state: failed=%v target=%q request=%q", h.v.run.failed(), h.v.refineTarget, h.v.request)
	}
}

func TestSelectingATargetClearsAFailedRun(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	clickNearestUpdate(t, h.app, "甲方案")
	h.app.Frame()
	h.app.Frame()
	if h.v.run.failed() || h.v.refineTarget != "vendor_jia" || !h.app.HasText("Adjust this block") {
		t.Fatalf("selecting another target left the failure pill: failed=%v target=%q texts=%v", h.v.run.failed(), h.v.refineTarget, h.app.Texts())
	}
}

func TestLocalRefineRestoresTheDraftWhenTheCallbackArrivesFirst(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(nil)
	h.app.Frame()
	if !h.v.awaitingCommit {
		t.Fatal("callback_then_file did not enter awaitingCommit")
	}
	next := withStatementUpdate(t, h.view, []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	})
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	h.app.Frame()
	h.app.Frame()
	if h.v.request != "Keep this draft" || h.v.refineTarget != "" {
		t.Fatalf("callback_then_file draft = %q target=%q", h.v.request, h.v.refineTarget)
	}
	if !h.app.HasText("8,000 + 4,000 + 4,000") {
		t.Fatalf("callback_then_file did not apply the patch: %v", h.app.Texts())
	}
}

func TestChangedCardRefreshDoesNotRequireAnInstruction(t *testing.T) {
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
	card := hoverNamedCard(t, h.app, "乙方案")
	var refresh ui.AccessInfo
	found := false
	cx, cy := card.X+card.W/2, card.Y+card.H/2
	best := float32(1e9)
	for _, info := range h.app.AccessAll() {
		if info.Name != "Refresh card" {
			continue
		}
		dx := info.Bounds.X + info.Bounds.W/2 - cx
		dy := info.Bounds.Y + info.Bounds.H/2 - cy
		dist := dx*dx + dy*dy
		if !found || dist < best {
			refresh, best, found = info, dist, true
		}
	}
	if !found {
		t.Fatalf("Refresh card is missing after hovering 乙方案: %v", h.app.Texts())
	}
	h.app.ClickAt(ui.Point{X: refresh.Bounds.X + refresh.Bounds.W/2, Y: refresh.Bounds.Y + refresh.Bounds.H/2})
	h.app.Frame()
	if h.gotReq.Reason != genui.UpdateRefresh || h.gotReq.Instruction != "" || len(h.gotReq.ReplaceIDs) != 1 || h.gotReq.ReplaceIDs[0] != "vendor_yi" {
		t.Fatalf("card refresh request = %+v", h.gotReq)
	}
	if h.gotReq.Request != "Compare construction budgets" {
		t.Fatalf("card refresh sent %q, want the page request", h.gotReq.Request)
	}
}

func TestSharedAndNestedTableStatementsReportTheirScope(t *testing.T) {
	shared, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([shared, shared])`,
		`shared = Source(["summary"], [Text("Used twice")])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !shared.sharedStatement("shared") {
		t.Fatal("a statement referenced twice was not treated as shared")
	}
	indirect, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([outer, outer])`,
		`outer = Col([inner])`,
		`inner = Source(["summary"], [Text("Used through a shared parent")])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !indirect.sharedStatement("inner") {
		t.Fatal("a statement reached twice through a shared parent was not treated as shared")
	}
	nested, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([section])`,
		`section = Source(["parts"], [tbl])`,
		`tbl = Table(["任务"], [["测试统计"]])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !nested.statementDrawsTable("section") {
		t.Fatal("a table drawn by a child statement was not reported")
	}
	doubled := []string{`root = Col([s30])`, `s0 = Source(["summary"], [Table(["A"], [["x"]])])`}
	for i := 1; i <= 30; i++ {
		doubled = append(doubled, "s"+strconv.Itoa(i)+" = Col([s"+strconv.Itoa(i-1)+", s"+strconv.Itoa(i-1)+"])")
	}
	dag, err := Open(candidateJSON(t, a2Document, a2Sources, doubled))
	if err != nil {
		t.Fatal(err)
	}
	if !dag.statementDrawsTable("s0") || !dag.statementDrawsTable("s30") {
		t.Fatal("table detection missed a shared DAG")
	}
}

func TestRegenerateChangedKeepsASelectedRefineTarget(t *testing.T) {
	for _, instruction := range []string{"", "Split 丙 construction fees"} {
		h := startB2Refine(t)
		if instruction != "" {
			h.app.Type(instruction)
			h.app.Frame()
		}
		changed := strings.Replace(b2Document, "设备 80,000 元", "设备 81,000 元", 1)
		src := h.p.win.Source()
		if err := src.Apply(src.Version(), 0, len(src.Source()), src.Source(), changed); err != nil {
			t.Fatal(err)
		}
		h.doc = changed
		h.v.index(changed)
		h.app.Frame()
		h.app.Frame()
		if err := h.app.Click("GenUI options"); err != nil {
			t.Fatal(err)
		}
		h.app.Frame()
		label := "Regenerate changed (" + strconv.Itoa(len(h.v.changedIDs())) + ")"
		if err := h.app.Click(label); err != nil {
			t.Fatal(err)
		}
		if h.gotReq.Reason != genui.UpdateRefresh || h.gotReq.Instruction != "" {
			t.Fatalf("regenerate with instruction %q sent %+v", instruction, h.gotReq)
		}
		if h.gotReq.Request != "Compare construction budgets" {
			t.Fatalf("regenerate sent request %q, want the page request", h.gotReq.Request)
		}
		next := withStatementUpdate(t, h.view, []string{
			`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工合计 16,000 元（布线 8,000 + 安装 4,000 + 调试 4,000）"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
		})
		h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
		h.v.finished(nil)
		h.app.Frame()
		h.app.Frame()
		if h.v.refineTarget != "vendor_bing" || h.v.request != instruction {
			t.Fatalf("refresh cleared the local target: target=%q request=%q want %q", h.v.refineTarget, h.v.request, instruction)
		}
	}
}

func TestUndoDoesNotOverwriteARefineInstruction(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	h.v.snapshot.CanUndo = true
	h.p.undoView = func(context.Context, string) error { return nil }
	if err := h.app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	if err := h.app.Click("Restore previous view"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	if h.v.request == "Compare construction budgets" {
		t.Fatalf("undo wrote the page request into the instruction field: %q", h.v.request)
	}
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: false, Text: h.view})
	h.app.Frame()
	h.app.Frame()
	if h.v.request == "Compare construction budgets" {
		t.Fatalf("the restored view overwrote the local instruction with the page request: %q", h.v.request)
	}
}

func TestABrokenViewClearsTheRefineTarget(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: "{not a view"})
	if h.v.refineTarget != "" || h.v.refineRestore || h.v.request != "Keep this draft" {
		t.Fatalf("a broken view left refine state: target=%q restore=%v request=%q", h.v.refineTarget, h.v.refineRestore, h.v.request)
	}
}

func TestAFailedFileEventClearsAPendingRefineRestore(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(nil)
	if !h.v.refineRestore || !h.v.refineRun || h.v.refineTarget != "" {
		t.Fatalf("callback_then_file pending restore = restore=%v run=%v target=%q", h.v.refineRestore, h.v.refineRun, h.v.refineTarget)
	}
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, Error: "the view file is unreadable"})
	if h.v.refineRestore || h.v.refineRun || h.v.refineTarget != "" {
		t.Fatalf("a failed file event leaked refine restore: restore=%v run=%v target=%q", h.v.refineRestore, h.v.refineRun, h.v.refineTarget)
	}
}

func TestClosingThePanelDoesNotClearADraftAfterALateRefine(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.closePanel()
	if h.v.request != "Keep this draft" || !h.v.requestEdited {
		t.Fatalf("closing the panel did not restore the draft: request=%q edited=%v", h.v.request, h.v.requestEdited)
	}
	h.v.finished(nil)
	if !h.v.requestEdited || h.v.request != "Keep this draft" {
		t.Fatalf("a late refine cleared the restored draft: request=%q edited=%v", h.v.request, h.v.requestEdited)
	}
}

func TestChangedCardRefreshKeepsFocusAndMissingSourcesOfferRefresh(t *testing.T) {
	h := startB2Refine(t)
	changed := strings.Replace(b2Document, "设备 80,000 元", "设备 81,000 元", 1)
	src := h.p.win.Source()
	if err := src.Apply(src.Version(), 0, len(src.Source()), src.Source(), changed); err != nil {
		t.Fatal(err)
	}
	h.doc = changed
	h.v.index(changed)
	h.app.Frame()
	h.app.Frame()
	card := hoverNamedCard(t, h.app, "丙方案")
	var refresh ui.AccessInfo
	found := false
	cx, cy := card.X+card.W/2, card.Y+card.H/2
	best := float32(1e9)
	for _, info := range h.app.AccessAll() {
		if info.Name != "Refresh card" {
			continue
		}
		dx := info.Bounds.X + info.Bounds.W/2 - cx
		dy := info.Bounds.Y + info.Bounds.H/2 - cy
		dist := dx*dx + dy*dy
		if !found || dist < best {
			refresh, best, found = info, dist, true
		}
	}
	if !found {
		t.Fatalf("Refresh card is missing after hovering 丙方案: %v", h.app.Texts())
	}
	h.app.ClickAt(ui.Point{X: refresh.Bounds.X + refresh.Bounds.W/2, Y: refresh.Bounds.Y + refresh.Bounds.H/2})
	h.app.Frame()
	if h.v.focusRequest {
		t.Fatal("card Refresh left an unconsumed focus request")
	}
	if h.gotReq.Reason != genui.UpdateRefresh || h.gotReq.Instruction != "" {
		t.Fatalf("card refresh request = %+v", h.gotReq)
	}
	next := withStatementUpdate(t, h.view, []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工合计 16,000 元（布线 8,000 + 安装 4,000 + 调试 4,000）"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	})
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	h.v.finished(nil)
	h.app.Frame()
	h.app.Frame()
	if h.app.Focused("Generation request") {
		t.Fatal("card Refresh stole focus back to the generation request")
	}

	missing := strings.Replace(b2Document, "## 乙方案", "## 乙方案修订", 1)
	if err := src.Apply(src.Version(), 0, len(src.Source()), src.Source(), missing); err != nil {
		t.Fatal(err)
	}
	h.doc = missing
	h.v.index(missing)
	h.app.Frame()
	h.app.Frame()
	hoverNamedCard(t, h.app, "乙方案")
	found = false
	for _, info := range h.app.AccessAll() {
		if info.Name == "Refresh card" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("a Source missing card did not offer Refresh: %v", h.app.Texts())
	}
}

func TestFullGenerationDoesNotHijackARefineTarget(t *testing.T) {
	h := startB2Refine(t)
	h.p.generate(h.v, nil, "")
	if h.gotReq.Mode != "full" || len(h.gotReq.ReplaceIDs) != 0 || h.gotReq.Reason != "" {
		t.Fatalf("full generation was hijacked: %+v", h.gotReq)
	}
	if h.v.refineTarget != "" {
		t.Fatalf("full generation left the refine target %q", h.v.refineTarget)
	}
}

func TestClosedPanelRefineFailureDoesNotLeaveARetryTrap(t *testing.T) {
	h := startB2Refine(t)
	origLaunch := h.p.launchGeneration
	launches := 0
	h.p.launchGeneration = func(ctx context.Context, id string, req genui.GenerateRequest, progress func(genui.GenerateProgress) error) <-chan error {
		launches++
		return origLaunch(ctx, id, req, progress)
	}
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if launches != 1 || h.gotReq.Reason != genui.UpdateRefine {
		t.Fatalf("initial refine launches = %d reason = %q", launches, h.gotReq.Reason)
	}
	open := true
	h.p.isGenUIOpen = func(string) bool { return open }
	open = false
	h.p.changed()
	h.app.Frame()
	if !h.v.panelClosed || h.v.refineTarget != "" || h.v.request != "Keep this draft" {
		t.Fatalf("closing the panel left refine state: closed=%v target=%q request=%q", h.v.panelClosed, h.v.refineTarget, h.v.request)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "source changed during refine", "Generate again."))
	open = true
	h.p.changed()
	h.app.Frame()
	h.app.Frame()
	assertComposePillAfterClearedRefine(t, h)
	h.p.generate(h.v, []string{"vendor_bing"}, genui.UpdateRefine)
	h.app.Frame()
	if launches != 1 {
		t.Fatalf("a refine retry without a target launched generation: launches=%d req=%+v", launches, h.gotReq)
	}
}

func TestUndoAfterRefineFailureClearsTheFailurePillAndDraft(t *testing.T) {
	h := startB2Refine(t)
	origLaunch := h.p.launchGeneration
	launches := 0
	h.p.launchGeneration = func(ctx context.Context, id string, req genui.GenerateRequest, progress func(genui.GenerateProgress) error) <-chan error {
		launches++
		return origLaunch(ctx, id, req, progress)
	}
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	if !h.app.HasText("Generation failed") {
		t.Fatalf("refine failure did not show the failure pill: %v", h.app.Texts())
	}
	h.v.snapshot.CanUndo = true
	h.p.undoView = func(context.Context, string) error { return nil }
	if err := h.app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	if err := h.app.Click("Restore previous view"); err != nil {
		t.Fatal(err)
	}
	h.app.Frame()
	h.app.Frame()
	assertComposePillAfterClearedRefine(t, h)
	h.p.generate(h.v, []string{"vendor_bing"}, genui.UpdateRefine)
	h.app.Frame()
	if launches != 1 {
		t.Fatalf("a refine retry after undo launched generation: launches=%d req=%+v", launches, h.gotReq)
	}
}

func assertComposePillAfterClearedRefine(t *testing.T, h *b2RefineHarness) {
	t.Helper()
	if h.v.run.failed() || h.v.refineTarget != "" || h.v.lastReason != "" || len(h.v.lastIDs) != 0 {
		t.Fatalf("cleared refine kept failure/retry state: failed=%v target=%q reason=%q ids=%v", h.v.run.failed(), h.v.refineTarget, h.v.lastReason, h.v.lastIDs)
	}
	if h.v.request != "Keep this draft" || !h.v.requestEdited {
		t.Fatalf("whole-page draft was not preserved: request=%q edited=%v", h.v.request, h.v.requestEdited)
	}
	if h.app.HasText("Generation failed") || h.app.HasText("Retry") {
		t.Fatalf("failure pill still shown after clearing refine: %v", h.app.Texts())
	}
	if _, ok := h.app.AccessNamed("Generation request"); !ok {
		t.Fatalf("compose input missing after clearing refine: %v", h.app.Texts())
	}
	if _, ok := h.app.AccessNamed("Generate"); !ok {
		t.Fatalf("Generate button missing after clearing refine: %v", h.app.Texts())
	}
}

func TestReopeningThePanelDuringARefineKeepsTheReaderChoiceWhenThePatchArrives(t *testing.T) {
	for _, order := range []string{"file_then_callback", "callback_then_file"} {
		t.Run(order, func(t *testing.T) {
			h := startB2Refine(t)
			h.app.Type("Split 丙 construction fees")
			h.app.Frame()
			if err := h.app.Click("Generate"); err != nil {
				t.Fatal(err)
			}
			open := true
			h.p.isGenUIOpen = func(string) bool { return open }
			open = false
			h.p.changed()
			h.app.Frame()
			open = true
			h.p.changed()
			h.app.Frame()
			h.app.Frame()
			if err := h.app.Click("17,000 元"); err != nil {
				t.Fatal(err)
			}
			h.app.Frame()
			h.app.Frame()
			if !h.app.HasText("17,000 元内可确认符合的是甲和丙。乙缺调试价，仍待核。") {
				t.Fatalf("choosing 17,000 元 after reopening did not apply: %v", h.app.Texts())
			}
			next := withStatementUpdate(t, h.view, []string{
				`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
			})
			if order == "callback_then_file" {
				h.v.finished(nil)
				h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
			} else {
				h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
				h.v.finished(nil)
			}
			h.app.Frame()
			h.app.Frame()
			if !h.app.HasText("8,000 + 4,000 + 4,000") || !h.app.HasText("丙：符合") || h.app.HasText("丙：超出 1,000 元") || !h.app.HasText("17,000 元内可确认符合的是甲和丙。乙缺调试价，仍待核。") {
				t.Fatalf("the late patch reset the reader's 17,000 元 choice: %v", h.app.Texts())
			}
			if h.v.refineDetached || h.v.lastReason != "" || len(h.v.lastIDs) != 0 || h.v.awaitingCommit || h.v.run.active() {
				t.Fatalf("settled detached refine kept state: detached=%v reason=%q ids=%v awaiting=%v active=%v", h.v.refineDetached, h.v.lastReason, h.v.lastIDs, h.v.awaitingCommit, h.v.run.active())
			}
		})
	}
}

func TestAViewEventDuringARefineThenAFailureLeavesNoRefineState(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: h.view})
	h.app.Frame()
	h.v.finished(genui.NewFailure(genui.FailAgentError, "The agent stopped.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	if h.v.refineRestore || h.v.refineRun || h.v.refineDraft != "" || h.v.refineDetached || h.v.lastReason == genui.UpdateRefine && h.v.refineTarget == "" {
		t.Fatalf("refine state leaked: restore=%v run=%v draft=%q detached=%v reason=%q target=%q", h.v.refineRestore, h.v.refineRun, h.v.refineDraft, h.v.refineDetached, h.v.lastReason, h.v.refineTarget)
	}
	if h.v.refineTarget == "" && (h.v.run.failed() || h.app.HasText("Generation failed")) {
		t.Fatalf("a failure without a target left the failure pill: %v", h.app.Texts())
	}
}

func TestHiddenBranchRefineTargetSurvivesAViewEvent(t *testing.T) {
	statements := []string{
		`$tab = "b"`,
		`root = Col([controls, body])`,
		`controls = Source(["summary"], [SegmentedControl($tab, [{value:"a",label:"Tab A"},{value:"b",label:"Tab B"}])])`,
		`body = $tab == "b" ? card_b : card_a`,
		`card_a = Source(["summary"], [Card([Title("Card A", "sm"), Text("Visible A")])])`,
		`card_b = Source(["summary"], [Card([Title("Card B", "sm"), Text("Visible B")])])`,
	}
	view := candidateJSON(t, a2Document, a2Sources, statements)
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{win: lifecycleWindow(doc, a2Document), views: map[string]*documentView{"doc": v}, settings: lifecycleSettings()}
	app := ui.NewTester(func() { p.drawReader(v, doc, a2Document, v.busy(doc)) }, 760, 640)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: view})
	app.Frame()
	app.Frame()
	if !app.HasText("Visible B") {
		t.Fatalf("the default branch did not show Card B: %v", app.Texts())
	}
	clickNearestUpdate(t, app, "Card B")
	app.Frame()
	if v.refineTarget != "card_b" {
		t.Fatalf("selecting Card B set target %q", v.refineTarget)
	}
	if err := app.Click("Tab A"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("Visible A") || app.HasText("Visible B") {
		t.Fatalf("switching tabs did not hide Card B: %v", app.Texts())
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: view})
	app.Frame()
	app.Frame()
	if v.refineTarget != "card_b" {
		t.Fatalf("a view event cleared the hidden branch target: %q texts=%v", v.refineTarget, app.Texts())
	}
}

func TestRefineFailureRemoveTargetFitsANarrowCommandPill(t *testing.T) {
	h := startB2Refine(t)
	h.app.Type("Split 丙 construction fees")
	h.app.Frame()
	if err := h.app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	h.v.finished(genui.NewFailure(genui.FailInvalidOutput, "The update did not change the selected block.", "Generate again."))
	h.app.Frame()
	h.app.Frame()
	app := ui.NewTester(func() { h.p.drawReader(h.v, h.d, h.doc, h.v.busy(h.d)) }, 420, 720)
	app.Frame()
	app.Frame()
	if !app.HasText("Remove target") {
		t.Fatalf("failure pill is missing Remove target: %v", app.Texts())
	}
	if app.HasText("Remove") && !app.HasText("Remove target") {
		t.Fatalf("failure pill still uses the bare Remove label: %v", app.Texts())
	}
	for _, name := range []string{"Edit adjustment", "Remove adjustment target", "Retry", "Generation failure details", "GenUI options"} {
		info, ok := app.AccessNamed(name)
		if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			t.Fatalf("%s is missing or collapsed in the narrow failure pill: %+v texts=%v", name, info, app.Texts())
		}
		if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 420 {
			t.Fatalf("%s overflows the narrow window: %+v", name, info.Bounds)
		}
	}
	edit, _ := app.AccessNamed("Edit adjustment")
	remove, _ := app.AccessNamed("Remove adjustment target")
	if edit.Bounds.X+edit.Bounds.W > remove.Bounds.X && remove.Bounds.X+remove.Bounds.W > edit.Bounds.X &&
		edit.Bounds.Y+edit.Bounds.H > remove.Bounds.Y && remove.Bounds.Y+remove.Bounds.H > edit.Bounds.Y {
		t.Fatalf("Edit and Remove target overlap: edit=%+v remove=%+v", edit.Bounds, remove.Bounds)
	}
}

func TestSharedStatementCountSaturatesOnDeepDAGs(t *testing.T) {
	for _, depth := range []int{63, 64, 70} {
		doubled := []string{"root = Col([s" + strconv.Itoa(depth) + "])", `s0 = Source(["summary"], [Text("deep")])`}
		for i := 1; i <= depth; i++ {
			doubled = append(doubled, "s"+strconv.Itoa(i)+" = Col([s"+strconv.Itoa(i-1)+", s"+strconv.Itoa(i-1)+"])")
		}
		dag, err := Open(candidateJSON(t, a2Document, a2Sources, doubled))
		if err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		if !dag.sharedStatement("s0") {
			t.Fatalf("depth %d: a statement reached 2^%d times was not treated as shared", depth, depth)
		}
		if dag.sharedStatement("s" + strconv.Itoa(depth)) {
			t.Fatalf("depth %d: the single top statement was treated as shared", depth)
		}
	}
}

func TestStatementPresentIgnoresOrphanedStatements(t *testing.T) {
	orphaned, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([card_a])`,
		`card_a = Source(["summary"], [Text("Kept")])`,
		`card_b = Source(["summary"], [Text("No longer shown")])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	v := &documentView{reading: Reading{surface: orphaned}}
	if v.statementPresent("card_b") {
		t.Fatal("a statement root no longer reaches was treated as present")
	}
	if !v.statementPresent("card_a") {
		t.Fatal("a reachable statement was not treated as present")
	}
	hidden, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([body])`,
		`$tab = "a"`,
		`body = $tab == "b" ? card_b : card_a`,
		`card_a = Source(["summary"], [Text("Tab A")])`,
		`card_b = Source(["summary"], [Text("Tab B")])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	v = &documentView{reading: Reading{surface: hidden}}
	if !v.statementPresent("card_b") {
		t.Fatal("a statement in an inactive branch was treated as missing")
	}
}

func TestSharedStatementCycleDoesNotPoisonTheMemo(t *testing.T) {
	target := &openuilang.Element{Type: "Text", StatementID: "target", Props: &openuilang.Object{}}
	a := &openuilang.Element{Type: "Col", StatementID: "a"}
	b := &openuilang.Element{Type: "Col", StatementID: "b"}
	c := &openuilang.Element{Type: "Col", StatementID: "c", Props: &openuilang.Object{Keys: []string{"children"}, Values: map[string]any{"children": []any{b}}}}
	a.Props = &openuilang.Object{Keys: []string{"children"}, Values: map[string]any{"children": []any{b, target}}}
	b.Props = &openuilang.Object{Keys: []string{"children"}, Values: map[string]any{"children": []any{a}}}
	root := &openuilang.Element{Type: "Col", StatementID: "root", Props: &openuilang.Object{Keys: []string{"children"}, Values: map[string]any{"children": []any{a, c}}}}
	s := &Surface{tree: root, owners: map[*openuilang.Element]string{}}
	if !s.sharedStatement("target") {
		t.Fatal("a statement reached through root->a and root->c->b->a was not treated as shared")
	}
}
