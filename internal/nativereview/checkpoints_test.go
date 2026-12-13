package nativereview

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fixtureCheckpointBeforeEdits = review.Checkpoint{
		ID: "c1", CreatedAt: time.Date(2026, time.January, 14, 9, 30, 0, 0, time.Local).UnixMilli(), Label: "Before edits", Backend: "git",
	}
	fixtureCheckpointFirstDraft = review.Checkpoint{
		ID: "c2", CreatedAt: time.Date(2026, time.January, 14, 8, 5, 0, 0, time.Local).UnixMilli(), Label: "First draft", Backend: "git",
	}
)

func TestCheckpointCompareOfTheShownVersionShowsNoDifferences(t *testing.T) {
	f := newCheckpointCompareFixture(t, "current text\n", review.Checkpoint{
		ID: "c1", CreatedAt: time.Date(2026, time.January, 14, 9, 30, 0, 0, time.Local).UnixMilli(), Label: "Before edits", Backend: "local",
	})
	if err := f.app.Click("Compare the selected checkpoint"); err != nil {
		t.Fatal(err)
	}
	f.app.Frame()
	compare, ok := f.app.AccessByRole(ui.RoleButton, "Compare the selected checkpoint")
	if !ok || !compare.Busy || !compare.Disabled || !f.app.HasText("Comparing…") {
		t.Fatalf("pending Compare = %+v, present=%t", compare, ok)
	}
	f.release()
	f.app.Frame()
	empty, ok := f.app.AccessByRole(ui.RoleGroup, "No differences from the current text")
	if !ok {
		t.Fatalf("identical comparison has no empty state: %q", f.app.Texts())
	}
	if empty.Description != "Before edits · 2026-01-14 09:30" {
		t.Fatalf("empty state description = %q, want the checkpoint's label and time", empty.Description)
	}
	if !f.app.HasText("No differences") || f.app.HasText("No differences · 12:03:41") {
		t.Fatalf("a new comparison result = %q, want it without a time", f.app.Texts())
	}
	restore, ok := f.app.AccessByRole(ui.RoleButton, "Restore shown version")
	if !ok || !restore.Disabled {
		t.Fatalf("Restore = %+v, present=%t; want it disabled for a matching checkpoint", restore, ok)
	}
	if !strings.Contains(restore.Description, "matches the current text") {
		t.Fatalf("disabled Restore description = %q, want the reason", restore.Description)
	}
	uitest.AssertReactiveClean(t, f.app)
}

func TestCheckpointCompareOfAnotherVersionShowsItsDiff(t *testing.T) {
	f := newCheckpointCompareFixture(t, "older text\n", review.Checkpoint{
		ID: "c1", CreatedAt: time.Date(2026, time.January, 14, 9, 30, 0, 0, time.Local).UnixMilli(), Label: "Before edits", Backend: "local",
	})
	if err := f.app.Click("Compare the selected checkpoint"); err != nil {
		t.Fatal(err)
	}
	f.app.Frame()
	f.release()
	f.app.Frame()
	for _, want := range []string{"current text", "older text", "Differences found"} {
		if !f.app.HasText(want) {
			t.Fatalf("differing comparison does not show %q: %q", want, f.app.Texts())
		}
	}
	if _, ok := f.app.AccessByRole(ui.RoleGroup, "No differences from the current text"); ok {
		t.Fatal("differing comparison showed the identical empty state")
	}
	restore, ok := f.app.AccessByRole(ui.RoleButton, "Restore shown version")
	if !ok || restore.Disabled {
		t.Fatalf("Restore = %+v, present=%t; want it available for a differing checkpoint", restore, ok)
	}
	uitest.AssertReactiveClean(t, f.app)
}

func TestCheckpointCompareThatCannotReadEndsWithTheReason(t *testing.T) {
	f := newCheckpointCompareFixture(t, "", review.Checkpoint{ID: "c1", Label: "Before edits", Backend: "local"}, errors.New("checkpoint c1 is missing"))
	if err := f.app.Click("Compare the selected checkpoint"); err != nil {
		t.Fatal(err)
	}
	f.app.Frame()
	f.release()
	f.app.Frame()
	compare, ok := f.app.AccessByRole(ui.RoleButton, "Compare the selected checkpoint")
	if !ok || compare.Busy || compare.Disabled {
		t.Fatalf("Compare after a read failure = %+v, present=%t; want it idle", compare, ok)
	}
	if !f.app.HasText("checkpoint c1 is missing") || f.app.HasText("checkpoint c1 is missing · 12:03:41") {
		t.Fatalf("a new read failure = %q, want it without a time", f.app.Texts())
	}
	if _, ok := f.app.AccessByRole(ui.RoleGroup, "No differences from the current text"); ok {
		t.Fatal("a failed read claimed there were no differences")
	}
	uitest.AssertReactiveClean(t, f.app)
}

type fixtureCheckpoints struct {
	items  []review.Checkpoint
	read   func() (string, error)
	create func() (review.CheckpointCreation, error)
	stats  func(against string) (map[string]review.CheckpointDiff, error)
}

func (f fixtureCheckpoints) List(context.Context, string, string) ([]review.Checkpoint, error) {
	return f.items, nil
}

func (f fixtureCheckpoints) Create(context.Context, string, string, string, string, string) (review.CheckpointCreation, error) {
	if f.create != nil {
		return f.create()
	}
	return review.CheckpointCreation{Checkpoints: f.items}, nil
}

func (f fixtureCheckpoints) Read(context.Context, string, string, string) (string, error) {
	return f.read()
}

func (f fixtureCheckpoints) DiffStats(_ context.Context, _, _, against string) (map[string]review.CheckpointDiff, error) {
	if f.stats != nil {
		return f.stats(against)
	}
	return nil, nil
}

type checkpointCompareFixture struct {
	app                *ui.Tester
	started, releaseCh chan struct{}
	finished           chan struct{}
}

func (f *checkpointCompareFixture) release() {
	<-f.started
	close(f.releaseCh)
	<-f.finished
}

func newCheckpointCompareFixture(t *testing.T, checkpointText string, checkpoint review.Checkpoint, readErr ...error) *checkpointCompareFixture {
	t.Helper()
	const root = "/workspace"
	const text = "current text\n"
	path := root + "/Quiet Software.md"
	win := nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		Root: root, ActiveID: "a", Documents: []workspace.DocumentInfo{{WorkspaceRoot: root, ID: "a", Path: path}},
	}, workspace.NavSnapshot{}, nil, text, portrait.DefaultSpace, false)
	f := &checkpointCompareFixture{started: make(chan struct{}), releaseCh: make(chan struct{}), finished: make(chan struct{})}
	items := []review.Checkpoint{checkpoint}
	state := &checkpointState{id: "a", path: path, loaded: true, items: items, selected: checkpoint.ID, shown: checkpoint}
	p := &panel{
		win: win,
		ctx: context.Background(),
		checkpoints: fixtureCheckpoints{items: items, read: func() (string, error) {
			close(f.started)
			<-f.releaseCh
			if len(readErr) > 0 {
				return "", readErr[0]
			}
			return checkpointText, nil
		}},
		checkpointDocs: map[string]*checkpointState{"a": state},
		update:         func(change func()) { change(); close(f.finished) },
		now:            func() time.Time { return time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC) },
	}
	f.app = ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		p.drawCheckpoints()
	}, 520, 720)
	f.app.Frame()
	return f
}

func checkpointLayoutTester(t *testing.T, withError bool) *ui.Tester {
	t.Helper()
	const root = "/workspace"
	path := root + "/Quiet Software.md"
	proposal := review.ChangeProposal{ID: "p1", Revision: 1, WorkspaceRoot: root, DocumentID: "a", Path: path}
	win := nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		Root: root, ActiveID: "a", Documents: []workspace.DocumentInfo{{WorkspaceRoot: root, ID: "a", Path: path}},
	}, workspace.NavSnapshot{}, nil, "current text\n", portrait.DefaultSpace, false)
	scene := NewScene(win, SceneState{
		Compared: proposal, Comparison: &review.Comparison{Hunks: fixtureHunks()}, Checkpoints: []review.Checkpoint{{ID: "c1", Label: "Before edits"}},
	})
	if withError {
		scene.p.checkpointDocs["a"].errorText = "Could not refresh checkpoints"
	}
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		scene.Checkpoints()
	}, 520, 720)
	app.Frame()
	return app
}

func TestCheckpointComposerAndActionsUseCompactAlignedLayout(t *testing.T) {
	app := checkpointLayoutTester(t, true)
	field, _ := app.AccessByRole(ui.RoleTextField, "Checkpoint label")
	create, _ := app.AccessByRole(ui.RoleButton, "Create checkpoint")
	if create.Bounds.H != portrait.Form.FieldCompact {
		t.Fatalf("Create checkpoint height = %v, want field height %v", create.Bounds.H, portrait.Form.FieldCompact)
	}
	if !near(field.Bounds.Y+field.Bounds.H/2, create.Bounds.Y+create.Bounds.H/2) {
		t.Fatalf("checkpoint field %v and Create button %v are not centered together", field.Bounds, create.Bounds)
	}

	compare, _ := app.AccessByRole(ui.RoleButton, "Compare the selected checkpoint")
	restore, _ := app.AccessByRole(ui.RoleButton, "Restore shown version")
	refresh, _ := app.AccessByRole(ui.RoleButton, "Refresh checkpoints")
	for name, info := range map[string]ui.AccessInfo{"Compare": compare, "Restore": restore, "Refresh": refresh} {
		if info.Bounds.W > portrait.Form.PopoverWide/2 {
			t.Errorf("%s stretches to %v instead of using its intrinsic width", name, info.Bounds.W)
		}
		if !near(info.Bounds.X, compare.Bounds.X) {
			t.Errorf("%s starts at %v, want shared leading edge %v", name, info.Bounds.X, compare.Bounds.X)
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCheckpointEmptyUsesPortraitEmpty(t *testing.T) {
	const (
		title       = "这份文档还没有任何历史检查点"
		description = "创建检查点后，可以在这里比较或恢复先前保存的版本。"
	)
	for _, preference := range []ui.Preferences{{}, {HighContrast: true}, {ReduceTransparency: true}} {
		tt := ui.NewTesterWith(func() {
			portrait.SetTheme(portrait.DefaultSpace, false)
			checkpointEmpty(title, description).Style(s.Width(220))
		}, 260, 180, ui.TesterOptions{Preferences: preference})
		tt.Frame()
		info, ok := tt.AccessByRole(ui.RoleGroup, title)
		if !ok || info.Description != description || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			t.Fatalf("checkpoint empty state with %+v: %+v, found %v", preference, info, ok)
		}
		if bounds, found := tt.Find(description); !found || bounds.W > 220 || bounds.H <= 16 {
			t.Fatalf("checkpoint empty description did not wrap with %+v: %+v, found %v", preference, bounds, found)
		}
		uitest.AssertReactiveClean(t, tt)
	}
}

func TestCheckpointRowsKeepTheirFocusRingInsideTheList(t *testing.T) {
	app := checkpointLayoutTester(t, false)
	list, ok := app.AccessNamed("Saved checkpoints")
	if !ok {
		t.Fatalf("the checkpoint list has no accessible name: %q", app.Texts())
	}
	name := find(t, app, "Before edits")
	if inset := name.X - list.Bounds.X; inset < 2.5 {
		t.Fatalf("the first checkpoint row starts %.1f inside its list %v; a focused row's ring would clip", inset, list.Bounds)
	}
	if inset := name.Y - list.Bounds.Y; inset < 2.5 {
		t.Fatalf("the first checkpoint row starts %.1f from the list top %v; a focused row's ring would clip", inset, list.Bounds)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSavingUnchangedTextReusesAndSelectsTheNewestCheckpoint(t *testing.T) {
	f := newCheckpointSaveFixture(t, review.CheckpointCreation{
		Checkpoint:  fixtureCheckpointBeforeEdits,
		Checkpoints: []review.Checkpoint{fixtureCheckpointBeforeEdits, fixtureCheckpointFirstDraft},
	})
	if err := f.app.Click("Create checkpoint"); err != nil {
		t.Fatal(err)
	}
	f.app.Frame()
	save, ok := f.app.AccessByRole(ui.RoleButton, "Create checkpoint")
	if !ok || !save.Busy || !save.Disabled || !f.app.HasText("Saving…") {
		t.Fatalf("pending Create checkpoint = %+v, present=%t", save, ok)
	}
	f.release()
	f.app.Frame()
	if !f.app.HasText("Already saved as “Before edits”") {
		t.Fatalf("a repeated save left no reused result: %q", f.app.Texts())
	}
	newest, ok := f.app.AccessByRole(ui.RoleButton, "Before edits · Git ref · 2026-01-14 09:30")
	if !ok || !newest.Checked {
		t.Fatalf("the newest checkpoint row = %+v, present=%t; want it selected", newest, ok)
	}
	older, ok := f.app.AccessByRole(ui.RoleButton, "First draft · Git ref · 2026-01-14 08:05")
	if !ok || older.Checked {
		t.Fatalf("the older checkpoint row = %+v, present=%t; want it no longer selected", older, ok)
	}
	if save, _ = f.app.AccessByRole(ui.RoleButton, "Create checkpoint"); save.Busy || save.Disabled {
		t.Fatalf("Create checkpoint after the reuse = %+v; want it idle", save)
	}
	if rows := checkpointRows(f.app); rows != 2 {
		t.Fatalf("the list shows %d snapshot rows; want the two it started with", rows)
	}
	uitest.AssertReactiveClean(t, f.app)
}

func TestRepeatedReusedSaveShowsTheCompletionTime(t *testing.T) {
	f := newCheckpointSaveFixture(t, review.CheckpointCreation{
		Checkpoint:  fixtureCheckpointBeforeEdits,
		Checkpoints: []review.Checkpoint{fixtureCheckpointBeforeEdits, fixtureCheckpointFirstDraft},
	})
	save := func() {
		if err := f.app.Click("Create checkpoint"); err != nil {
			t.Fatal(err)
		}
		f.app.Frame()
		f.release()
		f.app.Frame()
	}
	save()
	if _, ok := f.app.AccessByRole(ui.RoleStatus, "Already saved as “Before edits”"); !ok {
		t.Fatalf("the reused save = %q, want the conclusion without a time", f.app.Texts())
	}
	f.now = f.now.Add(2 * time.Second)
	save()
	if _, ok := f.app.AccessByRole(ui.RoleStatus, "Already saved as “Before edits” · 12:03:43"); !ok {
		t.Fatalf("the repeated reused save = %q, want one completion time", f.app.Texts())
	}
	uitest.AssertReactiveClean(t, f.app)
}

func TestCheckpointRowsShowHowTheyDifferFromTheCurrentText(t *testing.T) {
	const root = "/workspace"
	const text = "current text\n"
	path := root + "/Quiet Software.md"
	win := nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		Root: root, ActiveID: "a", Documents: []workspace.DocumentInfo{{WorkspaceRoot: root, ID: "a", Path: path}},
	}, workspace.NavSnapshot{}, nil, text, portrait.DefaultSpace, false)
	same := review.Checkpoint{
		ID: "c1", CreatedAt: time.Date(2026, time.January, 14, 9, 30, 0, 0, time.Local).UnixMilli(), Label: "Before edits", Backend: "git", ContentHash: review.ContentHash(text),
	}
	older := review.Checkpoint{
		ID: "c2", CreatedAt: time.Date(2026, time.January, 14, 8, 5, 0, 0, time.Local).UnixMilli(), Label: "First draft", Backend: "local",
	}
	items := []review.Checkpoint{same, older}
	state := &checkpointState{id: "a", path: path, loaded: true, items: items, selected: same.ID}
	against := make(chan string, 1)
	started, releaseCh, applied := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	p := &panel{
		win: win,
		ctx: context.Background(),
		checkpoints: fixtureCheckpoints{items: items, stats: func(text string) (map[string]review.CheckpointDiff, error) {
			against <- text
			close(started)
			<-releaseCh
			return map[string]review.CheckpointDiff{"c2": {Added: 2, Removed: 1}}, nil
		}},
		checkpointDocs: map[string]*checkpointState{"a": state},
		update:         func(change func()) { change(); once.Do(func() { close(applied) }) },
	}
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		p.drawCheckpoints()
	}, 520, 720)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Before edits · Git ref · Same as current · 2026-01-14 09:30"); !ok {
		t.Fatalf("the snapshot matching the current text = %q; want it marked as the same", app.Texts())
	}
	select {
	case got := <-against:
		if got != text {
			t.Fatalf("diff stats were computed against %q; want the current text", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the panel never computed the diffs of the remaining snapshots")
	}
	<-started
	close(releaseCh)
	<-applied
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "First draft · Local snapshot · +2 −1 · 2026-01-14 08:05"); !ok {
		t.Fatalf("the older snapshot = %q; want its difference and time", app.Texts())
	}
	if _, found := app.FindText("+2 −1 · 2026-01-14 08:05"); !found {
		t.Fatalf("the row does not show its difference next to one time: %q", app.Texts())
	}
	if _, found := app.FindText("Git ref"); found {
		t.Fatal("the row still shows the backend next to the difference")
	}
	if app.HasText(review.ContentHash(text)) {
		t.Fatal("a row shows the content hash")
	}
	uitest.AssertReactiveClean(t, app)
}

func checkpointRows(app *ui.Tester) int {
	rows := 0
	for _, info := range app.AccessAll() {
		if info.Role != ui.RoleButton {
			continue
		}
		if strings.Contains(info.Name, " · Git ref · ") || strings.Contains(info.Name, " · Local snapshot · ") {
			rows++
		}
	}
	return rows
}

func TestSavingChangedTextRecordsANewCheckpoint(t *testing.T) {
	fresh := review.Checkpoint{
		ID: "c3", CreatedAt: time.Date(2026, time.January, 14, 11, 0, 0, 0, time.Local).UnixMilli(), Label: "Fresh note", Backend: "git",
	}
	f := newCheckpointSaveFixture(t, review.CheckpointCreation{
		Checkpoint:  fresh,
		Created:     true,
		Checkpoints: []review.Checkpoint{fresh, fixtureCheckpointBeforeEdits, fixtureCheckpointFirstDraft},
	})
	if err := f.app.Click("Create checkpoint"); err != nil {
		t.Fatal(err)
	}
	f.app.Frame()
	f.release()
	f.app.Frame()
	if !f.app.HasText("Saved as “Fresh note”") || f.app.HasText("Saved as “Fresh note” · 12:03:41") {
		t.Fatalf("a new save = %q, want its result without a time", f.app.Texts())
	}
	row, ok := f.app.AccessByRole(ui.RoleButton, "Fresh note · Git ref · 2026-01-14 11:00")
	if !ok || !row.Checked {
		t.Fatalf("the new checkpoint row = %+v, present=%t; want it selected", row, ok)
	}
	if !f.app.HasText("Before edits · Git ref · 2026-01-14 09:30") {
		t.Fatalf("the earlier checkpoints are gone: %q", f.app.Texts())
	}
	if rows := checkpointRows(f.app); rows != 3 {
		t.Fatalf("the list shows %d snapshot rows; want the three the save returned", rows)
	}
	uitest.AssertReactiveClean(t, f.app)
}

type checkpointSaveFixture struct {
	app                *ui.Tester
	now                time.Time
	started, releaseCh chan struct{}
	finished           chan struct{}
}

func (f *checkpointSaveFixture) release() {
	<-f.started
	close(f.releaseCh)
	<-f.finished
	f.started, f.releaseCh, f.finished = make(chan struct{}), make(chan struct{}), make(chan struct{})
}

func newCheckpointSaveFixture(t *testing.T, creation review.CheckpointCreation) *checkpointSaveFixture {
	t.Helper()
	const root = "/workspace"
	path := root + "/Quiet Software.md"
	win := nativeui.SceneWindow(workspace.WorkspaceSnapshot{
		Root: root, ActiveID: "a", Documents: []workspace.DocumentInfo{{WorkspaceRoot: root, ID: "a", Path: path}},
	}, workspace.NavSnapshot{}, nil, "current text\n", portrait.DefaultSpace, false)
	f := &checkpointSaveFixture{
		now:     time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC),
		started: make(chan struct{}), releaseCh: make(chan struct{}), finished: make(chan struct{}),
	}
	state := &checkpointState{id: "a", path: path, loaded: true, items: []review.Checkpoint{fixtureCheckpointBeforeEdits, fixtureCheckpointFirstDraft}, selected: fixtureCheckpointFirstDraft.ID}
	p := &panel{
		win: win,
		ctx: context.Background(),
		checkpoints: fixtureCheckpoints{items: state.items, create: func() (review.CheckpointCreation, error) {
			close(f.started)
			<-f.releaseCh
			return creation, nil
		}},
		checkpointDocs: map[string]*checkpointState{"a": state},
		update:         func(change func()) { change(); close(f.finished) },
		now:            func() time.Time { return f.now },
	}
	f.app = ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		p.drawCheckpoints()
	}, 520, 720)
	f.app.Frame()
	return f
}
