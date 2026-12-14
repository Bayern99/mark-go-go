package nativeui_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestWorkspaceMenuClosesTheCurrentlySelectedWorkspace(t *testing.T) {
	a := workspace.WorkspaceSummary{ID: "workspace-a", Root: "/a", Name: "A", Kind: "folder"}
	b := workspace.WorkspaceSummary{ID: "workspace-b", Root: "/b", Name: "B", Kind: "folder"}
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Root: b.Root, Name: b.Name, Kind: b.Kind, Workspaces: []workspace.WorkspaceSummary{a, b},
	}}
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	var closed []string
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{CloseWorkspace: func(id string) { closed = append(closed, id) }}, nativeui.Slots{})
	}, 1280, 820)
	if err := app.Click("Switch workspace"); err != nil {
		t.Fatal(err)
	}
	model.Workspace.Root, model.Workspace.Name = a.Root, a.Name
	state.Apply(model)
	app.Frame()
	if err := app.Click("Close Workspace"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(closed, []string{a.ID}) {
		t.Fatalf("the redrawn menu closed %v, want current workspace A", closed)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWorkspaceMenuUsesPopupMenuMetrics(t *testing.T) {
	model := libraryModel()
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	if err := app.Click("Switch workspace"); err != nil {
		t.Fatal(err)
	}
	app.Advance(portrait.Motion.Menu + 20*time.Millisecond)
	item, ok := app.AccessNamed("Open Folder…")
	if !ok {
		t.Fatalf("workspace menu did not open Open Folder…: %v", app.Texts())
	}
	if item.Bounds.H != portrait.Form.MenuRow {
		t.Fatalf("Open Folder… row height %v, want MenuRow %v", item.Bounds.H, portrait.Form.MenuRow)
	}
	if item.Bounds.W+2*portrait.Form.MenuPad < portrait.Form.PopupMenuMin {
		t.Fatalf("workspace menu item width %v plus pad is under PopupMenuMin %v", item.Bounds.W, portrait.Form.PopupMenuMin)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWorkspaceMenuKeepsSwitchTargetWhenEarlierRootDisappears(t *testing.T) {
	projects := workspace.WorkspaceSummary{ID: "projects", Root: "/Projects", Name: "Projects", Kind: "folder"}
	firstNotes := workspace.WorkspaceSummary{ID: "first-notes", Root: "/a/Notes", Name: "Notes", Kind: "folder"}
	secondNotes := workspace.WorkspaceSummary{ID: "second-notes", Root: "/b/Notes", Name: "Notes", Kind: "folder"}
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Root: secondNotes.Root, Name: secondNotes.Name, Kind: secondNotes.Kind,
		Workspaces: []workspace.WorkspaceSummary{projects, firstNotes, secondNotes},
	}}
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	var activated []string
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{ActivateWorkspace: func(id string) { activated = append(activated, id) }}, nativeui.Slots{})
	}, 1280, 820)
	if err := app.Click("Switch workspace"); err != nil {
		t.Fatal(err)
	}
	model.Workspace.Workspaces = model.Workspace.Workspaces[1:]
	state.Apply(model)
	app.Frame()
	for _, info := range app.AccessAll() {
		if info.Name == "Notes" && info.Role == ui.RoleMenuItemCheckBox && !info.Checked {
			app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			break
		}
	}
	if !slices.Equal(activated, []string{firstNotes.ID}) {
		t.Fatalf("choosing the first Notes workspace activated %v", activated)
	}
	uitest.AssertReactiveClean(t, app)
}

func fileTreeMotionShell(prefs ui.Preferences) (*ui.Tester, *nativeui.Model) {
	m := &nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Kind: "folder", Root: "/notes", ActiveID: "one",
		Documents: []workspace.DocumentInfo{
			{ID: "one", Name: "One.md", Path: "/notes/One.md"},
			{ID: "two", Name: "Two.md", Path: "/notes/Two.md"},
		},
	}, Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
		{ID: "file:One.md", Kind: "file", Name: "One.md", Path: "/notes/One.md", DocumentID: "one"},
		{ID: "file:Two.md", Kind: "file", Name: "Two.md", Path: "/notes/Two.md", DocumentID: "two"},
	}}}
	state := nativeui.NewShellState(*m)
	shell := nativeui.NewShell()
	app := ui.NewTesterWith(func() {
		shell.Mount(state, nativeui.Actions{Activate: func(id string) {
			m.Workspace.ActiveID = id
			state.Apply(*m)
		}}, nativeui.Slots{})
	}, 1280, 820, ui.TesterOptions{Preferences: prefs})
	app.Frame()
	return app, m
}

func fileTreePixels(t *testing.T, app *ui.Tester) []uint32 {
	t.Helper()
	tree, ok := app.AccessByRole(ui.RoleTree, "Workspace files")
	if !ok {
		t.Fatal("workspace tree is missing")
	}
	return pixels(app.Image(), tree.Bounds)
}

func checkFileTreeSelection(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	row, ok := app.AccessByRole(ui.RoleTreeItem, name)
	if !ok || !row.Selected || row.Name != name {
		t.Fatalf("selected tree row = %+v, %v; want %q selected with its name intact", row, ok, name)
	}
}

func TestFileTreeEchoLandsAtOnceForThePointer(t *testing.T) {
	app, m := fileTreeMotionShell(ui.Preferences{})
	two := mustAccess(t, app, ui.RoleTreeItem, "Two.md")
	app.MoveTo(ui.Point{X: two.Bounds.X + two.Bounds.W/2, Y: two.Bounds.Y + two.Bounds.H/2})
	app.Advance(time.Second)
	from := fileTreePixels(t, app)
	if err := app.Click("Two.md"); err != nil {
		t.Fatal(err)
	}
	if m.Workspace.ActiveID != "two" {
		t.Fatalf("click activated %q, want two", m.Workspace.ActiveID)
	}
	app.Advance(portrait.Motion.Hover)
	landed := fileTreePixels(t, app)
	if changed(from, landed) == 0 {
		t.Fatal("the active file did not gain its echo wash")
	}
	app.Advance(portrait.Motion.Switch / 3)
	if n := changed(landed, fileTreePixels(t, app)); n != 0 {
		t.Fatalf("file echo moved after a pointer switch: %d pixels changed", n)
	}
	app.Advance(time.Second)
	if n := changed(landed, fileTreePixels(t, app)); n != 0 {
		t.Fatalf("file echo kept moving after settling: %d pixels changed", n)
	}
	checkFileTreeSelection(t, app, "Two.md")
	uitest.AssertReactiveClean(t, app)
}

func TestFileTreeEchoLandsAtOnceForKeyboardOrReducedMotion(t *testing.T) {
	t.Run("keyboard", func(t *testing.T) {
		app, m := fileTreeMotionShell(ui.Preferences{})
		focus(t, app, "One.md")
		app.Key(0, ui.KeyDown)
		if !app.Focused("Two.md") {
			t.Fatal("Down did not move through the workspace tree")
		}
		app.Key(0, ui.KeyEnter)
		app.Frame()
		if m.Workspace.ActiveID != "two" {
			t.Fatalf("Enter activated %q, want two", m.Workspace.ActiveID)
		}
		landed := fileTreePixels(t, app)
		app.Advance(time.Second)
		if n := changed(landed, fileTreePixels(t, app)); n != 0 {
			t.Fatalf("keyboard selection capsule still moving: %d pixels changed", n)
		}
		checkFileTreeSelection(t, app, "Two.md")
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("reduced motion", func(t *testing.T) {
		app, m := fileTreeMotionShell(ui.Preferences{ReduceMotion: true})
		if err := app.Click("Two.md"); err != nil {
			t.Fatal(err)
		}
		if m.Workspace.ActiveID != "two" {
			t.Fatalf("click activated %q, want two", m.Workspace.ActiveID)
		}
		landed := fileTreePixels(t, app)
		app.Advance(time.Second)
		if n := changed(landed, fileTreePixels(t, app)); n != 0 {
			t.Fatalf("reduced-motion selection capsule still moving: %d pixels changed", n)
		}
		checkFileTreeSelection(t, app, "Two.md")
		uitest.AssertReactiveClean(t, app)
	})
}

func TestFileTreeReopensPathAfterDocumentCloses(t *testing.T) {
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Kind:     "folder",
		Root:     "/notes",
		ActiveID: "welcome",
		Documents: []workspace.DocumentInfo{
			{ID: "welcome", Name: "Welcome.md", Path: "/notes/Welcome.md"},
		},
	}, Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
		{ID: "file:Discussion.md", Kind: "file", Name: "Discussion.md", Path: "/notes/Discussion.md", DocumentID: "closed"},
		{ID: "file:Welcome.md", Kind: "file", Name: "Welcome.md", Path: "/notes/Welcome.md", DocumentID: "welcome"},
	}}}
	var activated, opened string
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{
			Activate: func(id string) { activated = id },
			OpenPath: func(path string, _ int) { opened = path },
		}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	if err := app.Click("Discussion.md"); err != nil {
		t.Fatal(err)
	}
	if activated != "" {
		t.Fatalf("activated closed document %q", activated)
	}
	if opened != "/notes/Discussion.md" {
		t.Fatalf("opened path = %q, want Discussion.md", opened)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestFileTreeActivatesOpenDocumentDeletedFromDisk(t *testing.T) {
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Kind:     "folder",
		Root:     "/notes",
		ActiveID: "welcome",
		Documents: []workspace.DocumentInfo{
			{ID: "welcome", Name: "Welcome.md", Path: "/notes/Welcome.md"},
			{ID: "deleted", Name: "Deleted.md", Path: "/notes/Deleted.md", Deleted: true},
		},
	}, Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
		{ID: "file:Deleted.md", Kind: "file", Name: "Deleted.md", Path: "/notes/Deleted.md", DocumentID: "deleted", Deleted: true},
	}}}
	var activated, opened string
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{
			Activate: func(id string) { activated = id },
			OpenPath: func(path string, _ int) { opened = path },
		}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	if err := app.Click("Deleted.md"); err != nil {
		t.Fatal(err)
	}
	if activated != "deleted" || opened != "" {
		t.Fatalf("activated = %q, opened = %q; want the existing deleted document", activated, opened)
	}
	uitest.AssertReactiveClean(t, app)
}
