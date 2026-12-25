package nativegenui

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func candidateJSONWithUpdate(t *testing.T, rawDoc string, sources map[string]genui.StatementSource, created, update []string) string {
	t.Helper()
	base := candidateJSON(t, rawDoc, sources, created)
	var payload map[string]any
	if err := json.Unmarshal([]byte(base), &payload); err != nil {
		t.Fatal(err)
	}
	messages, _ := payload["a2ui"].([]any)
	messages = append(messages, map[string]any{
		"version": "1.0",
		"updateComponents": map[string]any{
			"surfaceId":  "view",
			"components": update,
		},
	})
	payload["a2ui"] = messages
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func lifecycleWindow(doc workspace.DocumentInfo, source string) *nativeui.Window {
	return nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		ActiveID:  doc.ID,
		Documents: []workspace.DocumentInfo{doc},
	}, workspace.NavSnapshot{}, nil, source, portrait.DefaultSpace, false)
}

func lifecycleSettings() workspace.Settings {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	return settings
}

func queuePanelUI(p *panel) chan func() {
	ch := make(chan func(), 16)
	p.runOnUI = func(fn func()) { ch <- fn }
	return ch
}

func drainPanelUI(ch chan func()) {
	for {
		select {
		case fn := <-ch:
			fn()
		default:
			return
		}
	}
}

func finishQueuedGeneration(t *testing.T, ch chan func(), done chan error, v *documentView) {
	t.Helper()
	done <- nil
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		drainPanelUI(ch)
		if !v.run.active() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("generation did not finish")
}

func clickRestorePreviousView(t *testing.T, app *ui.Tester) {
	t.Helper()
	app.Frame()
	if err := app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Restore previous view"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
}

func TestUndoPartialUpdateKeepsReaderChoice(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{win: testWindow(), views: map[string]*documentView{"doc": v}}
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, a2Document, v.busy(doc))
	}, 760, 680)

	created := candidateJSON(t, a2Document, a2Sources, a2Statements)
	updated := candidateJSONWithUpdate(t, a2Document, a2Sources, a2Statements, []string{
		`lead = Source(["summary","method"], [Text("局部更新后的导语。")])`,
	})
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: created})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, CanUndo: true, Text: updated})
	app.Frame()
	app.Frame()
	if !app.HasText("8.72 秒") || !app.HasText("局部更新后的导语。") {
		t.Fatalf("partial update lost the reader choice: %v", app.Texts())
	}

	p.undoView = func(context.Context, string) error {
		p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: created})
		return nil
	}
	clickRestorePreviousView(t, app)
	if !app.HasText("8.72 秒") || app.HasText("28.4%") || app.HasText("局部更新后的导语。") {
		t.Fatalf("undoing a partial update lost the reader choice: %v", app.Texts())
	}
}

func TestUndoFullGenerationRestoresDefaultValues(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{win: testWindow(), views: map[string]*documentView{"doc": v}}
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, a2Document, v.busy(doc))
	}, 760, 680)

	v1 := candidateJSON(t, a2Document, a2Sources, a2Statements)
	v2 := candidateJSON(t, b2Document, b2Sources, b2Statements)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: v1})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	v.index(b2Document)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, CanUndo: true, Text: v2})
	app.Frame()
	app.Frame()
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("丙：符合") {
		t.Fatalf("full generation view did not take the reader choice: %v", app.Texts())
	}

	p.undoView = func(context.Context, string) error {
		v.index(a2Document)
		p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: v1})
		return nil
	}
	clickRestorePreviousView(t, app)
	if !app.HasText("28.4%") || app.HasText("8.72 秒") || app.HasText("丙：符合") {
		t.Fatalf("undoing a full generation did not restore default values: %v", app.Texts())
	}
}

func TestUndoViewErrorKeepsReaderStateAndPreview(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(b2Document)
	p := &panel{win: testWindow(), views: map[string]*documentView{"b2": v}}
	doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, b2Document, v.busy(doc))
	}, 640, 480)

	p.updated(genui.ViewEvent{
		ID:     "b2",
		Exists: true,
		Text:   candidateJSON(t, b2Document, b2Sources, b2Statements),
	})
	app.Frame()
	app.Frame()
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	app.Frame()

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements}
	v.progressed(genui.GenerateProgress{Preview: &preview})
	app.Frame()
	app.Frame()
	if err := app.Click("15,000 元"); err != nil {
		t.Fatal(err)
	}
	v.reader().scrollState().ScrollTo(0, 90)
	app.Frame()
	scrolled := v.reader().scrollState().Y()
	if scrolled <= 0 || !app.HasText("丙：超出 1,000 元") {
		t.Fatalf("preview state was not established: scroll=%v texts=%v", scrolled, app.Texts())
	}
	v.run.finish()
	v.snapshot.CanUndo = true
	v.bump()

	p.undoView = func(context.Context, string) error {
		return usererror.New("Could not go back to the earlier view.")
	}
	clickRestorePreviousView(t, app)
	if v.preview == nil || v.reading.session == nil {
		t.Fatal("UndoView error cleared the preview session")
	}
	if !app.HasText("丙：超出 1,000 元") || app.HasText("丙：符合") {
		t.Fatalf("UndoView error changed the preview reader choice: %v", app.Texts())
	}
	if got := v.reader().scrollState().Y(); got != scrolled {
		t.Fatalf("UndoView error changed preview scroll Y from %v to %v", scrolled, got)
	}
}

func TestAwaitingCommitBlocksGenerateUntilFileArrives(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	started := 0
	done := make(chan error, 1)
	p := &panel{
		win:      lifecycleWindow(doc, a2Document),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
		launchGeneration: func(context.Context, string, genui.GenerateRequest, func(genui.GenerateProgress) error) <-chan error {
			started++
			return done
		},
	}
	uiq := queuePanelUI(p)
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, a2Document, v.busy(doc))
	}, 760, 680)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements}
	v.progressed(genui.GenerateProgress{Preview: &preview})
	v.finished(nil)
	app.Frame()
	app.Frame()
	if !v.awaitingCommit || !v.busy(doc) {
		t.Fatalf("callback_then_file did not enter awaitingCommit: awaiting=%v busy=%v", v.awaitingCommit, v.busy(doc))
	}
	if _, ok := app.AccessNamed("Generate"); ok {
		t.Fatal("Generate stayed available during awaitingCommit")
	}
	if err := app.Click("GenUI options"); err == nil {
		app.Frame()
		if restore, ok := app.AccessNamed("Restore previous view"); ok && !restore.Disabled {
			t.Fatal("Restore previous view stayed enabled during awaitingCommit")
		}
	}
	p.generate(v, nil, "")
	if started != 0 || v.run.active() || !v.awaitingCommit {
		t.Fatalf("generate during awaitingCommit started another run: started=%d active=%v awaiting=%v", started, v.run.active(), v.awaitingCommit)
	}

	p.updated(genui.ViewEvent{ID: "doc", Exists: true, CanUndo: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()
	if v.awaitingCommit || v.busy(doc) {
		t.Fatalf("file arrival left awaitingCommit set: awaiting=%v busy=%v", v.awaitingCommit, v.busy(doc))
	}
	generate, ok := app.AccessNamed("Generate")
	if !ok || generate.Disabled {
		t.Fatalf("Generate stayed unavailable after the file arrived: %+v present=%v", generate, ok)
	}
	if err := app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if started != 1 || !v.run.active() {
		t.Fatalf("next generate after commit started=%d active=%v", started, v.run.active())
	}
	finishQueuedGeneration(t, uiq, done, v)
}

func TestAwaitingCommitDisablesRegenerateChanged(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win:      lifecycleWindow(doc, a2Document),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, a2Document, v.busy(doc))
	}, 760, 680)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements}
	v.progressed(genui.GenerateProgress{Preview: &preview})
	v.finished(nil)
	ref := v.reading.surface.Sources["summary"]
	ref.Hash = "stale"
	v.reading.surface.Sources["summary"] = ref
	v.bump()
	app.Frame()
	ids := v.changedIDs()
	if len(ids) == 0 {
		t.Fatal("changed statements were not listed during awaitingCommit")
	}
	if _, ok := app.AccessNamed("GenUI options"); ok {
		t.Fatal("options menu stayed available during awaitingCommit")
	}
	if _, ok := app.AccessNamed("Generate"); ok {
		t.Fatal("Generate stayed available during awaitingCommit")
	}
	p.generate(v, ids, genui.UpdateRefresh)
	if v.run.active() || !v.awaitingCommit {
		t.Fatalf("regenerate during awaitingCommit started a run: active=%v awaiting=%v", v.run.active(), v.awaitingCommit)
	}

	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	ref = v.reading.surface.Sources["summary"]
	ref.Hash = "stale"
	v.reading.surface.Sources["summary"] = ref
	v.bump()
	app.Frame()
	app.Frame()
	if err := app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	label := "Regenerate changed (" + strconv.Itoa(len(v.changedIDs())) + ")"
	regenerate, ok := app.AccessNamed(label)
	if !ok || regenerate.Disabled {
		t.Fatalf("%s access = %+v present=%v, want enabled after the file arrived", label, regenerate, ok)
	}
}

func TestAwaitingCommitClearsWhenDocumentClosesWithoutFile(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win:   lifecycleWindow(doc, a2Document),
		views: map[string]*documentView{"doc": v},
	}
	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements}
	v.progressed(genui.GenerateProgress{Preview: &preview})
	v.finished(nil)
	if !v.awaitingCommit {
		t.Fatal("successful callback did not enter awaitingCommit")
	}

	p.win = nativeui.SceneWindow(workspace.WorkspaceSnapshot{}, workspace.NavSnapshot{}, nil, "", portrait.DefaultSpace, false)
	p.changed()
	if p.views["doc"] != nil {
		t.Fatal("closing the document left the awaitingCommit view in place")
	}
}

func TestPreviewPrefixRewriteResetsReaderChoiceAndScroll(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(b2Document)
	p := &panel{win: testWindow(), views: map[string]*documentView{"b2": v}}
	doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
	app := ui.NewTester(func() {
		p.drawReader(v, doc, b2Document, v.run.active())
	}, 640, 320)
	app.Frame()

	v.run.start(func() {})
	first := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements[:7]}
	v.progressed(genui.GenerateProgress{Preview: &first})
	app.Frame()
	app.Frame()
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	v.reader().scrollState().ScrollTo(0, 110)
	app.Frame()
	app.Frame()
	scrolled := v.reader().scrollState().Y()
	if scrolled <= 0 || !app.HasText("丙：符合") {
		t.Fatalf("preview choice was not established: scroll=%v texts=%v", scrolled, app.Texts())
	}

	rewritten := append([]string{}, b2Statements[:7]...)
	rewritten[2] = `summary = Source(["scope"], [Text($budget == "17000" ? "17,000 元内可确认符合的是甲和丙。乙缺调试价，仍待核。" : "重写后的 15,000 元摘要。")])`
	second := genui.StatementPreview{Sources: b2Sources, Statements: rewritten}
	v.progressed(genui.GenerateProgress{Preview: &second})
	app.Frame()
	app.Frame()
	if !app.HasText("丙：超出 1,000 元") || app.HasText("丙：符合") {
		t.Fatalf("rewriting the preview prefix kept the 17,000 元 choice: %v", app.Texts())
	}
	if got := v.reader().scrollState().Y(); got != 0 {
		t.Fatalf("rewriting the preview prefix left scroll Y = %v, want 0", got)
	}
}

func TestClosedPanelFailureDoesNotEmitSecondAbandon(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "b2.md", Path: "/tmp/b2.md"}
	v := &documentView{loaded: true}
	v.index(b2Document)
	var recorded []string
	open := true
	p := &panel{
		win:   lifecycleWindow(doc, b2Document),
		views: map[string]*documentView{"doc": v},
		isGenUIOpen: func(string) bool {
			return open
		},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			recorded = append(recorded, ev.Event+":"+ev.Verdict)
		},
	}
	v.bindPanel(p, "doc")
	v.run.start(func() {})
	open = false
	p.changed()
	if !v.panelClosed {
		t.Fatal("closing the panel did not mark the view closed")
	}
	v.finished(errors.New("candidate validation failed"))
	if got := recorded; len(got) != 1 || got[0] != "abandon:closed" {
		t.Fatalf("close then failure events = %v, want [abandon:closed]", got)
	}
}

func TestPanelDrawKeepsReaderFocusAcrossPreviewProgress(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win:      lifecycleWindow(doc, a2Document),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 680)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements}
	v.progressed(genui.GenerateProgress{Text: "Writing the view", Preview: &preview})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("8.72 秒") || !app.Focused("节省秒数") {
		t.Fatalf("preview choice was not established: focused=%v texts=%v", app.Focused("节省秒数"), app.Texts())
	}

	if app.Remakes() == nil {
		t.Fatal("tester did not record Dynamic remakes")
	}
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}
	n := len(app.Remakes())
	v.progressed(genui.GenerateProgress{Text: "Checking the view", Preview: &preview})
	app.Frame()
	v.bump()
	app.Frame()
	v.progressed(genui.GenerateProgress{Text: "Still writing", Preview: &preview})
	app.Frame()
	app.Frame()
	for _, r := range app.Remakes()[n:] {
		if r.At == drawAt && r.Remade() {
			t.Fatalf("preview progress remade the panel draw tree: %+v", r)
		}
	}
	if !app.HasText("8.72 秒") || app.HasText("28.4%") {
		t.Fatalf("preview progress rebuilt the reader choice: %v", app.Texts())
	}
	if !app.Focused("节省秒数") {
		t.Fatal("preview progress dropped reader focus")
	}
}

func panelDrawDynamic(app *ui.Tester) string {
	for _, r := range app.Remakes() {
		if r.Cause == ui.RemakeMount && r.Inside == "" && strings.Contains(r.At, "/internal/nativegenui/panel.go:") {
			return r.At
		}
	}
	return ""
}

func assertPanelDrawRemade(t *testing.T, app *ui.Tester, change func()) {
	t.Helper()
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}
	before := len(app.Remakes())
	change()
	app.Frame()
	app.Frame()
	for _, r := range app.Remakes()[before:] {
		if r.At == drawAt && r.Remade() {
			return
		}
	}
	t.Fatalf("change did not remake the panel draw tree: %+v", app.Remakes()[before:])
}

func hoverCardUpdate(t *testing.T, app *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	card, ok := app.Find(title)
	if !ok {
		t.Fatalf("card %q is missing: %v", title, app.Texts())
	}
	app.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	app.Frame()
	update, ok := app.AccessNamed("Adjust…")
	if !ok {
		t.Fatalf("Adjust… is missing after hovering %q: %v", title, app.Texts())
	}
	return update
}

func TestPanelDrawDisablesGenerateWhileAwaitingCommit(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "b2.md", Path: "/tmp/b2.md"}
	v := &documentView{loaded: true}
	v.index(b2Document)
	started := 0
	done := make(chan error, 1)
	p := &panel{
		win:      lifecycleWindow(doc, b2Document),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
		launchGeneration: func(context.Context, string, genui.GenerateRequest, func(genui.GenerateProgress) error) <-chan error {
			started++
			return done
		},
	}
	uiq := queuePanelUI(p)
	app := ui.NewTester(func() { p.draw() }, 760, 680)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, CanUndo: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	app.Frame()
	app.Frame()

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements}
	v.progressed(genui.GenerateProgress{Preview: &preview})
	v.finished(nil)
	app.Frame()
	app.Frame()
	if !v.awaitingCommit || !v.busy(doc) {
		t.Fatalf("callback_then_file did not enter awaitingCommit: awaiting=%v busy=%v", v.awaitingCommit, v.busy(doc))
	}
	if _, ok := app.AccessNamed("Generate"); ok {
		t.Fatal("Generate stayed available during awaitingCommit")
	}
	if err := app.Click("GenUI options"); err == nil {
		app.Frame()
		if restore, ok := app.AccessNamed("Restore previous view"); ok && !restore.Disabled {
			t.Fatal("Restore previous view stayed enabled during awaitingCommit")
		}
		if ids := v.changedIDs(); len(ids) > 0 {
			label := "Regenerate changed (" + strconv.Itoa(len(ids)) + ")"
			if regenerate, ok := app.AccessNamed(label); ok && !regenerate.Disabled {
				t.Fatal("Regenerate changed stayed enabled during awaitingCommit")
			}
		}
	}
	if update := hoverCardUpdate(t, app, "甲方案"); !update.Disabled {
		t.Fatal("Adjust… stayed enabled during awaitingCommit")
	}
	p.generate(v, nil, "")
	if started != 0 || v.run.active() || !v.awaitingCommit {
		t.Fatalf("generate during awaitingCommit started another run: started=%d active=%v awaiting=%v", started, v.run.active(), v.awaitingCommit)
	}

	p.updated(genui.ViewEvent{ID: "doc", Exists: true, CanUndo: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	app.Frame()
	app.Frame()
	if v.awaitingCommit || v.busy(doc) {
		t.Fatalf("file arrival left awaitingCommit set: awaiting=%v busy=%v", v.awaitingCommit, v.busy(doc))
	}
	generate, ok := app.AccessNamed("Generate")
	if !ok || generate.Disabled {
		t.Fatalf("Generate stayed unavailable after the file arrived: %+v present=%v", generate, ok)
	}
	if err := app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	restore, ok := app.AccessNamed("Restore previous view")
	if !ok || restore.Disabled {
		t.Fatalf("Restore previous view stayed unavailable after the file arrived: %+v present=%v", restore, ok)
	}
	if err := app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if update := hoverCardUpdate(t, app, "甲方案"); update.Disabled {
		t.Fatal("Adjust… stayed disabled after the file arrived")
	}
	if err := app.Click("Generate"); err != nil {
		t.Fatal(err)
	}
	if started != 1 || !v.run.active() {
		t.Fatalf("next generate after commit started=%d active=%v", started, v.run.active())
	}
	finishQueuedGeneration(t, uiq, done, v)
}

func TestAwaitingCommitKeepsLoadingStateOnEmptyDocument(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win:      lifecycleWindow(doc, a2Document),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 680)
	app.Frame()

	v.run.start(func() {})
	v.bump()
	app.Frame()
	if !app.HasText("Generating view…") {
		t.Fatalf("active run did not show loading state: %v", app.Texts())
	}

	v.finished(nil)
	app.Frame()
	app.Frame()
	if !v.awaitingCommit {
		t.Fatal("callback_then_file did not enter awaitingCommit")
	}
	if !app.HasText("Generating view…") || app.HasText("No view yet") {
		t.Fatalf("awaitingCommit flashed empty state before file arrived: %v", app.Texts())
	}

	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()
	if !app.HasText("28.4%") || app.HasText("Generating view…") {
		t.Fatalf("committed view did not replace loading state: %v", app.Texts())
	}
}

func TestClosingPanelDuringAwaitingCommitRecordsAbandonAndCommitClosed(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "b2.md", Path: "/tmp/b2.md"}
	v := &documentView{loaded: true}
	v.index(b2Document)
	var recorded []string
	open := true
	p := &panel{
		win:   lifecycleWindow(doc, b2Document),
		views: map[string]*documentView{"doc": v},
		isGenUIOpen: func(string) bool {
			return open
		},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			recorded = append(recorded, ev.Event+":"+ev.Verdict)
		},
	}
	v.bindPanel(p, "doc")
	v.run.start(func() {})
	v.finished(nil)
	if !v.awaitingCommit {
		t.Fatal("callback_then_file did not enter awaitingCommit")
	}

	open = false
	p.changed()
	if !v.panelClosed {
		t.Fatal("closing panel during awaitingCommit did not mark panelClosed")
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	if !v.panelClosed {
		t.Fatal("late file arrival reopened closed panel")
	}
	if strings.Join(recorded, ",") != "abandon:closed,commit:closed" {
		t.Fatalf("events = %v, want [abandon:closed commit:closed]", recorded)
	}
}

func TestBackgroundViewEventDoesNotRemakeTheActivePanelDraw(t *testing.T) {
	a2Doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/tmp/a2.md"}
	a2 := &documentView{loaded: true}
	a2.index(a2Document)
	b2 := &documentView{loaded: true}
	b2.index(b2Document)
	p := &panel{
		win:      lifecycleWindow(a2Doc, a2Document),
		views:    map[string]*documentView{"a2": a2, "b2": b2},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 520)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	clickField(t, app, "Generation request")
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("Keep a2 draft")
	app.Frame()
	if a2.reading.scroll != nil && a2.reading.scroll.MaxY() > 0 {
		a2.reading.scroll.ScrollTo(0, min(40, a2.reading.scroll.MaxY()))
		app.Frame()
	}
	scrollY := float32(0)
	if a2.reading.scroll != nil {
		scrollY = a2.reading.scroll.Y()
	}
	request, ok := app.AccessNamed("Generation request")
	if !app.HasText("8.72 秒") || !ok || request.Value != "Keep a2 draft" {
		t.Fatalf("active a2 reader was not ready: request=%+v texts=%v", request, app.Texts())
	}

	if app.Remakes() == nil {
		t.Fatal("tester did not record Dynamic remakes")
	}
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}
	n := len(app.Remakes())
	next := withStatementUpdate(t, candidateJSON(t, b2Document, b2Sources, b2Statements), []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge("丙：符合", "success")])])`,
	})
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	app.Frame()
	app.Frame()
	for _, r := range app.Remakes()[n:] {
		if r.At == drawAt && r.Remade() {
			t.Fatalf("a background document update remade the active panel draw tree: %+v", r)
		}
	}
	request, ok = app.AccessNamed("Generation request")
	if a2.request != "Keep a2 draft" || !ok || request.Value != "Keep a2 draft" {
		t.Fatalf("a background document update changed the a2 draft: request=%q field=%+v", a2.request, request)
	}
	if !app.HasText("8.72 秒") || app.HasText("8,000 + 4,000 + 4,000") {
		t.Fatalf("a background document update rebuilt the a2 reader: %v", app.Texts())
	}
	if a2.reading.scroll != nil && a2.reading.scroll.Y() != scrollY {
		t.Fatalf("a background document update moved a2 scroll from %v to %v", scrollY, a2.reading.scroll.Y())
	}
}

func TestSwitchingToABackgroundDocumentShowsItsLatestView(t *testing.T) {
	a2Doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/tmp/a2.md"}
	b2Doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
	a2 := &documentView{loaded: true}
	a2.index(a2Document)
	b2 := &documentView{loaded: true}
	b2.index(b2Document)
	p := &panel{
		win:      lifecycleWindow(a2Doc, a2Document),
		views:    map[string]*documentView{"a2": a2, "b2": b2},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 720)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	app.Frame()
	app.Frame()
	next := withStatementUpdate(t, candidateJSON(t, b2Document, b2Sources, b2Statements), []string{
		`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工明细 8,000 + 4,000 + 4,000，合计 16,000 元"), Badge("丙：符合", "success")])])`,
	})
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: next})
	app.Frame()
	if app.HasText("8,000 + 4,000 + 4,000") {
		t.Fatalf("background b2 content leaked into the active a2 view: %v", app.Texts())
	}
	p.win = lifecycleWindow(b2Doc, b2Document)
	p.changed()
	app.Frame()
	app.Frame()
	if !app.HasText("8,000 + 4,000 + 4,000") || app.HasText("8.72 秒") {
		t.Fatalf("switching to b2 did not show its latest view: %v", app.Texts())
	}
}

func TestBackgroundGenerationFailureDoesNotRemakeTheActivePanelDraw(t *testing.T) {
	a2Doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/tmp/a2.md"}
	a2 := &documentView{loaded: true}
	a2.index(a2Document)
	p := &panel{
		win:      lifecycleWindow(a2Doc, a2Document),
		views:    map[string]*documentView{"a2": a2},
		settings: lifecycleSettings(),
	}
	backend, _ := p.settings.GenUI.Active()
	p.status(backend).probe = genui.ProbeResult{Status: genui.AgentReady}
	p.status(backend).tested = true
	app := ui.NewTester(func() { p.draw() }, 760, 680)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	clickField(t, app, "Generation request")
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("Keep a2 draft")
	app.Frame()
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}
	n := len(app.Remakes())
	p.noteGenerationFailure(errors.New("the background document failed"), backend)
	app.Frame()
	app.Frame()
	for _, r := range app.Remakes()[n:] {
		if r.At == drawAt && r.Remade() {
			t.Fatalf("an unchanged probe remade the active panel draw tree: %+v", r)
		}
	}
	request, ok := app.AccessNamed("Generation request")
	if a2.request != "Keep a2 draft" || !ok || request.Value != "Keep a2 draft" || !app.HasText("8.72 秒") {
		t.Fatalf("an unchanged probe rebuilt the a2 reader: request=%q field=%+v texts=%v", a2.request, request, app.Texts())
	}
}

func TestBackgroundGenerationChangesDoNotRemakeActivePanel(t *testing.T) {
	a2Doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/work/a2.md", ViewMode: "genui"}
	b2Doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/work/b2.md", ViewMode: "genui"}
	a2 := &documentView{loaded: true}
	a2.index(a2Document)
	b2 := &documentView{loaded: true}
	b2.index(b2Document)
	p := &panel{
		win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "a2",
			Documents: []workspace.DocumentInfo{a2Doc, b2Doc},
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
		views:    map[string]*documentView{"a2": a2, "b2": b2},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 360)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: candidateJSON(t, b2Document, b2Sources, b2Statements)})
	p.changed()
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	clickField(t, app, "Generation request")
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("Keep a2 draft")
	app.Frame()
	if a2.reading.scroll == nil || a2.reading.scroll.MaxY() <= 0 {
		t.Fatal("active reader fixture is not scrollable")
	}
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}

	for _, tc := range []struct {
		name   string
		change func(*workspace.DocumentInfo)
	}{
		{name: "generation start", change: func(d *workspace.DocumentInfo) { d.Generating = true }},
		{name: "generation finish", change: func(d *workspace.DocumentInfo) { d.Generating = false }},
		{name: "edited", change: func(d *workspace.DocumentInfo) { d.Edited = true }},
		{name: "rename", change: func(d *workspace.DocumentInfo) { d.Name = "renamed.md" }},
		{name: "path", change: func(d *workspace.DocumentInfo) { d.Path = "/work/renamed.md" }},
		{name: "read only", change: func(d *workspace.DocumentInfo) { d.ReadOnly = true }},
		{name: "action error", change: func(d *workspace.DocumentInfo) { d.ActionError = "failed" }},
		{name: "view mode", change: func(d *workspace.DocumentInfo) { d.ViewMode = "markdown" }},
	} {
		if !app.Focused("Generation request") {
			clickField(t, app, "Generation request")
		}
		a2.reading.scroll.ScrollTo(0, min(40, a2.reading.scroll.MaxY()))
		app.Frame()
		scrollY := a2.reading.scroll.Y()
		before := len(app.Remakes())
		nextDocs := []workspace.DocumentInfo{a2Doc, b2Doc}
		tc.change(&nextDocs[1])
		p.win = nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "a2",
			Documents: nextDocs,
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false)
		p.changed()
		app.Frame()
		app.Frame()
		for _, r := range app.Remakes()[before:] {
			if r.At == drawAt && r.Remade() {
				t.Errorf("background %s remade the active panel draw tree: %+v", tc.name, r)
			}
		}
		if !app.Focused("Generation request") {
			t.Errorf("background %s dropped the active input focus", tc.name)
		}
		if got := a2.reading.scroll.Y(); got != scrollY {
			t.Errorf("background %s moved active scroll from %v to %v", tc.name, scrollY, got)
		}
		request, ok := app.AccessNamed("Generation request")
		if a2.request != "Keep a2 draft" || !ok || request.Value != "Keep a2 draft" {
			t.Errorf("background %s changed the active draft: request=%q field=%+v", tc.name, a2.request, request)
		}
	}
}

func TestActiveGenerationFinishRemakesPanel(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/work/a2.md", ViewMode: "genui", Generating: true}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "a2",
			Documents: []workspace.DocumentInfo{doc},
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
		views:    map[string]*documentView{"a2": v},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 680)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.changed()
	app.Frame()
	app.Frame()
	if _, ok := app.AccessNamed("Cancel generation"); !ok {
		t.Fatalf("active generation did not show its cancel control: %v", app.Texts())
	}
	drawAt := panelDrawDynamic(app)
	if drawAt == "" {
		t.Fatal("panel draw Dynamic was not recorded")
	}
	before := len(app.Remakes())
	doc.Generating = false
	p.win = nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		ActiveID:  "a2",
		Documents: []workspace.DocumentInfo{doc},
	}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false)
	p.changed()
	app.Frame()
	app.Frame()
	remade := false
	for _, r := range app.Remakes()[before:] {
		if r.At == drawAt && r.Remade() {
			remade = true
		}
	}
	if !remade {
		t.Fatal("active generation finish did not remake the panel draw tree")
	}
	generate, ok := app.AccessNamed("Generate")
	if !ok || generate.Disabled {
		t.Fatalf("active generation finish left Generate unavailable: %+v present=%v texts=%v", generate, ok, app.Texts())
	}
	if _, ok := app.AccessNamed("Cancel generation"); ok {
		t.Fatalf("active generation finish left its cancel control visible: %v", app.Texts())
	}
}

func TestCurrentDocumentInfoChangesRemakePanel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*workspace.DocumentInfo)
	}{
		{name: "rename", change: func(d *workspace.DocumentInfo) { d.Name = "renamed.md" }},
		{name: "edited", change: func(d *workspace.DocumentInfo) { d.Edited = true }},
		{name: "read only", change: func(d *workspace.DocumentInfo) { d.ReadOnly = true }},
		{name: "action error", change: func(d *workspace.DocumentInfo) { d.ActionError = "failed" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/work/a2.md", ViewMode: "genui"}
			v := &documentView{loaded: true}
			v.index(a2Document)
			p := &panel{
				win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
					ActiveID:  "a2",
					Documents: []workspace.DocumentInfo{doc},
				}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
				views:    map[string]*documentView{"a2": v},
				settings: lifecycleSettings(),
			}
			app := ui.NewTester(func() { p.draw() }, 760, 520)
			p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
			p.changed()
			app.Frame()
			app.Frame()
			tc.change(&doc)
			assertPanelDrawRemade(t, app, func() {
				p.win = nativeui.SceneWindow(workspace.WorkspaceSnapshot{
					ActiveID:  "a2",
					Documents: []workspace.DocumentInfo{doc},
				}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false)
				p.changed()
			})
		})
	}
}

func TestPreferenceResetRemakesPanel(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", Path: "/work/a2.md", ViewMode: "genui"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "a2",
			Documents: []workspace.DocumentInfo{doc},
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
		views:    map[string]*documentView{"a2": v},
		settings: lifecycleSettings(),
	}
	p.win.SetPreference("mgo.folds:/work/a2.md", "expanded")
	app := ui.NewTester(func() { p.draw() }, 760, 520)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.changed()
	app.Frame()
	app.Frame()
	assertPanelDrawRemade(t, app, func() {
		p.win.ResetPreferences("mgo.folds:/work/a2.md")
		p.changed()
	})
}

func TestSetModeRemakesPanelWithoutAPathPreference(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "a2", Name: "a2.md", ViewMode: "preview"}
	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "a2",
			Documents: []workspace.DocumentInfo{doc},
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
		views:    map[string]*documentView{"a2": v},
		settings: lifecycleSettings(),
	}
	app := ui.NewTester(func() { p.draw() }, 760, 520)
	p.updated(genui.ViewEvent{ID: "a2", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	p.changed()
	app.Frame()
	app.Frame()
	assertPanelDrawRemade(t, app, func() {
		p.win.SetMode("markdown")
		p.changed()
	})
}
