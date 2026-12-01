package nativeui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestShowHomeFromSettingsAndResumePreservesDocument(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, docs, w, app, root, _ := settingsOpenWorkspace(t)
	path := filepath.Join(root, "Original.md")
	diskBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var documentID string
	var nativeDoc *mygo.Document[string]
	draft := "Unsaved \n\n" + strings.Repeat("Additional line\n", 80)
	mygo.RunOnMain(func() {
		documentID = w.snapshot.ActiveID
		nativeDoc = docs.ForWindow(w.win)
		w.shell.closeSettings()
		if err := w.host.SetViewMode(w.ctx, documentID, "markdown"); err != nil {
			t.Error(err)
		}
		w.refresh()
		app.Frame()
		source := w.Source()
		if err := source.Apply(source.Version(), 0, 0, "", draft); err != nil {
			t.Error(err)
		}
		if err := source.SelectUTF16(4, 4); err != nil {
			t.Error(err)
		}
		app.Frame()
		source.SetScrollY(73)
		app.Frame()
		if err := w.publish(documentID, 0); err != nil {
			t.Error(err)
		}
		w.OpenSettings("general", false)
		app.Frame()
	})
	if nativeDoc == nil {
		t.Fatal("fixture has no native active document")
	}
	undo := &mygo.MenuItem{Role: mygo.RoleUndo}
	redo := &mygo.MenuItem{Role: mygo.RoleRedo}
	mygo.RunOnMain(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleEditMenu, Submenu: []*mygo.MenuItem{undo, redo}}}))
		workspace.ApplyNativeEditMenu(true, true)
	})
	showHomeFromCommand(t, app)
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
	mygo.RunOnMain(func() {
		app.Frame()
		if resume, ok := app.AccessByRole(ui.RoleButton, "Resume"); !ok {
			t.Error("Home has no Resume action")
		} else if !strings.Contains(resume.Description, "Original.md") {
			t.Errorf("Resume description %q does not identify the active document", resume.Description)
		}
		if _, ok := app.AccessByRole(ui.RoleHeading, "Open Workspaces"); !ok {
			t.Error("Home does not list open workspaces")
		}
		if _, ok := app.AccessByRole(ui.RoleNavigation, "Workspace navigation"); ok {
			t.Error("Home left workspace navigation visible")
		}
		if app.Focused("Markdown source") {
			t.Error("Home left the hidden editor focused")
		}
		if active := docs.ForWindow(w.win); active != nil {
			t.Errorf("Home kept native document %q active", active.ID())
		}
		if undo.IsEnabled() || redo.IsEnabled() {
			t.Error("Home left native Undo or Redo enabled")
		}
		if err := host.SetNativeEditState(w.ctx, documentID, true, true); err != nil {
			t.Error(err)
		}
		if undo.IsEnabled() || redo.IsEnabled() {
			t.Error("a late editor notification enabled native editing on Home")
		}
		app.Key(ui.Cmd, ui.KeyS)
		app.Key(ui.Cmd, ui.KeyZ)
		app.Key(ui.Cmd, ui.KeyF)
		if !host.InterceptCommand(mygo.RoleSave, nativeDoc, w.win) || !host.InterceptCommand(mygo.RoleUndo, nativeDoc, w.win) {
			t.Error("hidden native document commands were not intercepted")
		}
		w.command(workspace.NativeCommand{ID: documentID, Command: "save", Keyboard: true})
		w.command(workspace.NativeCommand{ID: documentID, Command: "undo", Keyboard: true})
	})
	diskAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(diskAfter) != string(diskBefore) {
		t.Fatalf("Home saved the hidden document: %q", diskAfter)
	}

	snapshot, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := workspace.WorkspaceChanged.Emit(w.win, snapshot); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	reopenSettings(w, app)
	mygo.RunOnMain(func() {
		app.Key(0, ui.KeyEscape)
		app.Frame()
		if w.snapshot.Page != workspace.WindowPageHome || w.shell.settingsOpen {
			t.Error("Settings did not return to Home")
		}
		if !app.Focused("Resume") || app.Focused("Markdown source") {
			t.Error("Settings returned focus to the hidden editor instead of Home")
		}
		if err := app.Click("Resume"); err != nil {
			t.Error(err)
		}
	})
	waitForFeedback(t, func() bool {
		return w.snapshot.Page == workspace.WindowPageWorkspace && w.snapshot.ActiveID == documentID && !w.shell.settingsOpen
	})
	mygo.RunOnMain(func() {
		app.Frame()
		source := w.Source()
		if source == nil || source.Source() != draft+"# Original document\n" {
			t.Fatalf("Resume restored source %q", source.Source())
		}
		anchor, head := source.SelectionUTF16()
		if anchor != 4 || head != 4 || source.ScrollY() != 73 || !source.CanUndo() {
			t.Fatalf("Resume lost selection %d/%d scroll %.0f or undo %v", anchor, head, source.ScrollY(), source.CanUndo())
		}
		if w.snapshot.Documents[0].ViewMode != "markdown" {
			t.Fatalf("Resume restored view mode %q", w.snapshot.Documents[0].ViewMode)
		}
		if docs.ForWindow(w.win) != nativeDoc {
			t.Error("Resume did not reactivate the original native document")
		}
	})
	diskAfter, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(diskAfter) != string(diskBefore) {
		t.Fatalf("Resume saved the document without a save command: %q", diskAfter)
	}
}

func showHomeFromCommand(t *testing.T, app *ui.Tester) {
	t.Helper()
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type("show home")
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleOption, "Show Home"); !ok {
			t.Error("Show Home is missing from the Command Bar")
			app.Key(0, ui.KeyEscape)
			return
		}
		if err := app.Click("Show Home"); err != nil {
			t.Error(err)
		}
	})
}

func TestHomeResumePresentsAnEmptyWorkspace(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	empty := t.TempDir()
	if err := host.OpenWorkspace(w.ctx, empty); err != nil {
		t.Fatal(err)
	}
	assertWorkspacePage(t, w, app, empty)
	showHomeFromCommand(t, app)
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && w.snapshot.ActiveID == "" })
	mygo.RunOnMain(func() {
		app.Frame()
		if err := app.Click("Resume"); err != nil {
			t.Error(err)
		}
	})
	assertWorkspacePage(t, w, app, empty)
	if w.snapshot.ActiveID != "" {
		t.Fatalf("empty workspace resumed document %q", w.snapshot.ActiveID)
	}
}

func TestHomeAllowsWindowCloseButNotDocumentCommands(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, root, _ := settingsOpenWorkspace(t)
	path := filepath.Join(root, "Original.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() {
		w.shell.closeSettings()
		source := w.Source()
		if err := source.Apply(source.Version(), 0, 0, "", "Unsaved on Home\n"); err != nil {
			t.Error(err)
		}
		if err := w.publish(w.snapshot.ActiveID, 0); err != nil {
			t.Error(err)
		}
		app.Frame()
	})
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	mygo.RunOnMain(func() {
		documentID := w.snapshot.ActiveID
		w.command(workspace.NativeCommand{ID: documentID, Command: "save", Keyboard: true})
		w.command(workspace.NativeCommand{ID: documentID, Command: "undo", Keyboard: true})
		w.command(workspace.NativeCommand{Command: "closeWorkspace", Keyboard: true})
		app.Frame()
		if w.dialog == nil || w.dialog.kind != "closeWorkspace" {
			t.Errorf("Home window close did not open the close workflow: %+v", w.dialog)
			return
		}
		if err := app.Click("Cancel"); err != nil {
			t.Error(err)
		}
	})
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("Home document commands changed the hidden document on disk")
	}
}

func TestSystemOpenExistingDocumentLeavesHomeButFocusDoesNot(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, docs, w, app, _, _ := settingsOpenWorkspace(t)
	mygo.RunOnMain(func() { w.shell.closeSettings() })
	nativeDoc := docs.ForWindow(w.win)
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	if nativeDoc == nil {
		t.Fatal("fixture has no retained native document")
	}
	host.DocumentFocused(nativeDoc)
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	host.DocumentOpened(nativeDoc)
	snapshot, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Page != workspace.WindowPageWorkspace || snapshot.ActiveID != nativeDoc.ID() {
		t.Fatalf("explicit system open left service snapshot at %+v", snapshot)
	}
	waitForFeedback(t, func() bool {
		return w.snapshot.Page == workspace.WindowPageWorkspace && w.snapshot.ActiveID == nativeDoc.ID() && !w.shell.settingsOpen
	})
	mygo.RunOnMain(func() {
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleMain, "Document"); !ok {
			t.Error("system-opened document is not visible")
		}
	})
}

func TestShowHomeCommandIsAvailableFromSettingsOpenedAtHome(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
	assertHomePage(t, w, app)
	reopenSettings(w, app)
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type("Show Home")
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleOption, "Show Home"); !ok {
			t.Errorf("Show Home is missing with Settings = %v, page = %q: %v", w.shell.settingsOpen, w.snapshot.Page, app.Texts())
			app.Key(0, ui.KeyEscape)
			return
		}
		app.Key(0, ui.KeyEnter)
	})
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
}

func TestSettingsFromHomeKeepsOrdinaryEmptyWorkspaceSwitch(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	snapshot, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	originalID := selectedWorkspaceID(t, snapshot)
	empty := t.TempDir()
	if err := host.OpenWorkspace(w.ctx, empty); err != nil {
		t.Fatal(err)
	}
	assertWorkspacePage(t, w, app, empty)
	emptySnapshot, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	emptyID := selectedWorkspaceID(t, emptySnapshot)
	if err := host.ActivateWorkspace(w.ctx, originalID); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.ActiveID != "" && w.snapshot.Page == workspace.WindowPageWorkspace })
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	assertHomePage(t, w, app)
	reopenSettings(w, app)
	if err := host.ActivateWorkspace(w.ctx, emptyID); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return fsutil.SameRoot(w.snapshot.Root, empty) && w.snapshot.ActiveID == "" })
	assertSettingsStayOpen(t, app)
}

func TestHomeResumeRestoresResearchDrawer(t *testing.T) {
	model := homeModel()
	model.Feynman = true
	model.Workspace = workspace.WorkspaceSnapshot{
		Page: workspace.WindowPageWorkspace, Root: "/library", Name: "Library", Kind: "folder", ActiveID: "doc",
		Documents: []workspace.DocumentInfo{{ID: "doc", Name: "One.md", ViewMode: "preview"}},
	}
	var shell Shell
	actions := Actions{Resume: func() { model.Workspace.Page = workspace.WindowPageWorkspace }}
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, model, actions, Slots{Research: func(c *ui.Context) { ui.Text(c, "Research draft") }})
	}, 1000, 820)
	app.Frame()
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); !ok {
		t.Fatal("research drawer did not open")
	}
	model.Workspace.Page = workspace.WindowPageHome
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); ok {
		t.Fatal("Home left the research drawer visible")
	}
	if err := app.Click("Resume"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); !ok {
		t.Fatal("Resume did not restore the research drawer")
	}
}

func TestHomeNewDocumentAndWorkspaceMenuResumePreserveUntitled(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, _, _ := settingsOpenWorkspace(t)
	showHomeFromCommand(t, app)
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
	mygo.RunOnMain(func() {
		app.Frame()
		if err := app.Click("New Document"); err != nil {
			t.Error(err)
		}
	})
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageWorkspace && w.Active().Name == "Untitled" })
	var documentID string
	mygo.RunOnMain(func() {
		documentID = w.snapshot.ActiveID
		source := w.Source()
		if err := source.Apply(source.Version(), 0, 0, "", "Untitled draft\n"); err != nil {
			t.Error(err)
		}
		if err := w.publish(documentID, 0); err != nil {
			t.Error(err)
		}
		app.Frame()
		if err := app.Click("Switch workspace"); err != nil {
			t.Error(err)
		}
		if err := app.Click("Show Home"); err != nil {
			t.Error(err)
		}
	})
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && w.snapshot.ActiveID == documentID })
	mygo.RunOnMain(func() {
		app.Frame()
		if app.HasText("Untitled draft") {
			t.Error("Home left the untitled editor visible")
		}
		if got := w.Source().Source(); got != "Untitled draft\n" {
			t.Errorf("Home changed the retained untitled source to %q", got)
		}
		if err := app.Click("Resume"); err != nil {
			t.Error(err)
		}
	})
	waitForFeedback(t, func() bool {
		return w.snapshot.Page == workspace.WindowPageWorkspace && w.snapshot.ActiveID == documentID
	})
	mygo.RunOnMain(func() {
		app.Frame()
		if got := w.Source().Source(); got != "Untitled draft\n" {
			t.Fatalf("untitled source after Resume = %q", got)
		}
		if !w.Source().CanUndo() {
			t.Error("untitled Undo history did not survive Home")
		}
	})
}
