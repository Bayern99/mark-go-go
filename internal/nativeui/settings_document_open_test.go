//go:build darwin

package nativeui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/mcp"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestDroppingADocumentReplacesSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, root, _ := settingsOpenWorkspace(t)
	path := feedbackFile(t, root, "Dropped.md", "# Dropped document\n")
	mygo.RunOnMain(func() { app.DropFiles(640, 300, filepath.Join(filepath.Dir(path), "Missing.md")) })
	waitForFeedback(t, func() bool { return w.failure != "" })
	assertSettingsStayOpen(t, app)
	mygo.RunOnMain(func() {
		if !app.DropFiles(640, 300, path) {
			t.Error("Settings window rejected the file drop")
		}
	})
	assertSettingsPresentedDocument(t, w, app, "Dropped.md")
}

const unexpectedSettingsPickerCall = "settings picker called unexpectedly: no reply queued"

type settingsOpenReply struct {
	paths  []string
	err    error
	picked chan struct{}
}

func settingsOpenWorkspace(t *testing.T) (*workspace.Service, *mygo.Documents[string], *Window, *ui.Tester, string, chan<- settingsOpenReply) {
	t.Helper()
	host := workspace.NewService()
	openReplies := make(chan settingsOpenReply, 1)
	host.OpenFilePanel = func(mygo.OpenDialogOptions) ([]string, error) {
		var reply settingsOpenReply
		select {
		case reply = <-openReplies:
		default:
			return nil, errors.New(unexpectedSettingsPickerCall)
		}
		if reply.picked != nil {
			close(reply.picked)
		}
		return reply.paths, reply.err
	}
	host.SetAutosave(mygo.AutosaveOff)
	docs := mygo.NewDocuments(mygo.DocumentsOptions[string]{
		Types: []mygo.DocumentType{{Name: "Markdown", Extensions: []string{"md"}}},
		Read: func(r io.Reader) (string, error) {
			b, err := io.ReadAll(r)
			return string(b), err
		},
		Write:    func(w io.Writer, text string) error { _, err := io.WriteString(w, text); return err },
		Equal:    func(a, b string) bool { return a == b },
		Autosave: mygo.AutosaveOff, NoUntitled: true,
		Window: host.OpenWindow, DocumentFocused: host.DocumentFocused, DocumentOpened: host.DocumentOpened,
	})
	host.SetDocuments(docs)
	host.CreateWindow = func(opts mygo.WindowOptions) *mygo.Window {
		opts.Hidden = true
		return NewWindow(host, opts)
	}
	path := feedbackFile(t, t.TempDir(), "Original.md", "# Original document\n")
	d, err := docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mygo.RunOnMain(func() {
			for _, win := range append([]*mygo.Window(nil), windowOrder...) {
				win.Destroy()
			}
		})
		waitForSessionWrites(t, host)
		host.CloseAgentCache()
	})
	var w *Window
	var app *ui.Tester
	var root string
	mygo.RunOnMain(func() {
		w = WindowFor(d.Window())
		w.refresh()
		app = ui.NewTester(w.View, 1280, 820)
		w.OpenSettings("general", false)
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); !ok {
			t.Error("Settings did not open")
		}
		root = w.snapshot.Root
	})
	return host, docs, w, app, root, openReplies
}

func queueSettingsOpenReply(t *testing.T, replies chan<- settingsOpenReply, reply settingsOpenReply) {
	t.Helper()
	select {
	case replies <- reply:
	default:
		t.Fatal("settings open reply queued while another was unconsumed")
	}
}

func assertSettingsPresentedDocument(t *testing.T, w *Window, app *ui.Tester, name string) {
	t.Helper()
	waitForFeedback(t, func() bool { return w.Active().Name == name && !w.shell.settingsOpen })
	mygo.RunOnMain(func() {
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
			t.Errorf("%s opened behind Settings", name)
		}
		if _, ok := app.AccessByRole(ui.RoleMain, "Document"); !ok {
			t.Errorf("%s is not visible on the first frame", name)
		}
	})
}

func TestOpeningDocumentsThroughMyGoReplacesSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, docs, w, app, root, _ := settingsOpenWorkspace(t)
	path := feedbackFile(t, root, "Finder.md", "# From Finder\n")
	if _, err := docs.Open(path); err != nil {
		t.Fatal(err)
	}
	assertSettingsPresentedDocument(t, w, app, "Finder.md")
	for _, step := range []struct {
		name string
		open func()
	}{
		{"Finder.md", func() {
			if _, err := docs.Open(path); err != nil {
				t.Fatal(err)
			}
		}},
		{"Untitled", func() { docs.New() }},
	} {
		reopenSettings(w, app)
		step.open()
		assertSettingsPresentedDocument(t, w, app, step.name)
	}
	reopenSettings(w, app)
	var activeID string
	mygo.RunOnMain(func() { activeID = w.snapshot.ActiveID })
	copied, err := w.host.Duplicate(w.ctx, activeID)
	if err != nil {
		t.Fatal(err)
	}
	assertSettingsPresentedDocument(t, w, app, copied.Name)
}

func TestMenuOpenAndOpenRecentReplaceSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, root, openReplies := settingsOpenWorkspace(t)
	path := feedbackFile(t, root, "Picked.md", "# Picked document\n")
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{path}})
	w.OpenFiles(true)
	assertSettingsPresentedDocument(t, w, app, "Picked.md")
	reopenSettings(w, app)
	w.OpenRecentDocument(filepath.Join(root, "Original.md"), false)
	assertSettingsPresentedDocument(t, w, app, "Original.md")
}

func TestCanceledOrFailedOpenKeepsSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, root, openReplies := settingsOpenWorkspace(t)
	missing := filepath.Join(root, "Missing.md")
	for _, entry := range []struct {
		name   string
		invoke func()
	}{
		{"menu Open", func() { w.OpenFiles(true) }},
		{"command bar Open", func() { runSettingsCommand(app, "open file") }},
	} {
		if !t.Run(entry.name, func(t *testing.T) {
			picked := make(chan struct{})
			queueSettingsOpenReply(t, openReplies, settingsOpenReply{err: mygo.ErrCanceled, picked: picked})
			entry.invoke()
			waitForFeedbackEvent(t, picked, "open panel was not requested")
			assertSettingsStayOpen(t, app)

			queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{missing}})
			entry.invoke()
			dismissSettingsOpenAlert(t, w, app, "Could not open document")
		}) {
			return
		}
	}
	w.OpenRecentDocument(missing, false)
	dismissSettingsOpenAlert(t, w, app, "Could not open recent document")
}

func dismissSettingsOpenAlert(t *testing.T, w *Window, app *ui.Tester, title string) {
	t.Helper()
	alert := awaitDialog(t, w)
	if alert.title != title {
		t.Fatalf("failure alert = %q, want %q", alert.title, title)
	}
	if strings.Contains(alert.body, unexpectedSettingsPickerCall) {
		t.Fatalf("settings picker called unexpectedly: %s", alert.body)
	}
	mygo.RunOnMain(func() {
		app.Frame()
		app.Advance(portrait.Motion.Enter)
		if err := app.Click("Dismiss alert"); err != nil {
			t.Error(err)
		}
	})
	waitForFeedback(t, func() bool { return w.dialog == nil })
	assertSettingsStayOpen(t, app)
}

func TestCommandBarAndControlTabPresentDocumentsFromSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, root, openReplies := settingsOpenWorkspace(t)
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		if _, ok := app.AccessByRole(ui.RoleDialog, "Command Bar"); !ok {
			t.Error("the command bar did not open over Settings")
		}
		app.Key(0, ui.KeyEscape)
	})
	assertSettingsStayOpen(t, app)

	runSettingsCommand(app, "Original.md")
	assertSettingsPresentedDocument(t, w, app, "Original.md")

	reopenSettings(w, app)
	runSettingsCommand(app, "Original document")
	assertSettingsPresentedDocument(t, w, app, "Original.md")

	reopenSettings(w, app)
	runSettingsCommand(app, "new document")
	assertSettingsPresentedDocument(t, w, app, "Untitled")

	reopenSettings(w, app)
	mygo.RunOnMain(func() { app.Key(ui.Ctrl, ui.KeyTab) })
	assertSettingsPresentedDocument(t, w, app, "Original.md")

	reopenSettings(w, app)
	path := feedbackFile(t, root, "FromPicker.md", "# From picker\n")
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{path}})
	runSettingsCommand(app, "open file")
	assertSettingsPresentedDocument(t, w, app, "FromPicker.md")

	reopenSettings(w, app)
	path = feedbackFile(t, root, "UniqueSearchResult.md", "# From workspace search\n")
	const query = "UniqueSearchResult.md"
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type(query)
	})
	waitForFeedback(t, func() bool {
		if w.search.Query != query {
			return false
		}
		for _, hit := range w.search.Hits {
			if hit.Name == query {
				return true
			}
		}
		return false
	})
	var resultVisible bool
	mygo.RunOnMain(func() {
		app.Frame()
		_, resultVisible = app.AccessByRole(ui.RoleOption, query)
	})
	if !resultVisible {
		t.Fatalf("workspace search result %q is not visible", query)
	}
	mygo.RunOnMain(func() { app.Key(0, ui.KeyEnter) })
	assertSettingsPresentedDocument(t, w, app, filepath.Base(path))
}

func TestOpenWorkspaceReplacesSettingsWithoutADocument(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	empty := t.TempDir()
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			reopenSettings(w, app)
		}
		if err := host.OpenWorkspace(w.ctx, empty); err != nil {
			t.Fatal(err)
		}
		assertWorkspacePage(t, w, app, empty)
	}
}

func TestActivatingEmptyWorkspaceKeepsSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	before, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	beforeID := selectedWorkspaceID(t, before)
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
	if err := host.ActivateWorkspace(w.ctx, beforeID); err != nil {
		t.Fatal(err)
	}
	assertSettingsPresentedDocument(t, w, app, "Original.md")

	reopenSettings(w, app)
	if err := host.ActivateWorkspace(w.ctx, emptyID); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return fsutil.SameRoot(w.snapshot.Root, empty) && w.snapshot.ActiveID == "" })
	assertSettingsStayOpen(t, app)
	runSettingsCommand(app, "Switch to "+before.Name)
	assertSettingsPresentedDocument(t, w, app, "Original.md")
}

func TestOpenFolderPickerOutcomesFromSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, _, w, app, root, openReplies := settingsOpenWorkspace(t)
	picked := make(chan struct{})
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{err: mygo.ErrCanceled, picked: picked})
	runSettingsCommand(app, "open folder")
	waitForFeedbackEvent(t, picked, "folder panel was not requested")
	assertSettingsStayOpen(t, app)
	if !fsutil.SameRoot(mainSnapshot(w).Root, root) {
		t.Fatal("canceling Open Folder changed the workspace")
	}

	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{filepath.Join(root, "Missing")}})
	runSettingsCommand(app, "open folder")
	waitForFeedback(t, func() bool { return w.failure != "" })
	assertSettingsStayOpen(t, app)
	if !fsutil.SameRoot(mainSnapshot(w).Root, root) {
		t.Fatal("failed Open Folder changed the workspace")
	}

	empty := t.TempDir()
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{empty}})
	runSettingsCommand(app, "open folder")
	assertWorkspacePage(t, w, app, empty)
}

func TestOpenFolderPickerOutcomesFromHome(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, openReplies := settingsOpenWorkspace(t)
	showHomeFromSettings(t, host, w, app)

	picked := make(chan struct{})
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{err: mygo.ErrCanceled, picked: picked})
	runHomeCommand(app, "open folder")
	waitForFeedbackEvent(t, picked, "folder panel was not requested")
	assertHomePage(t, w, app)

	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{filepath.Join(t.TempDir(), "Missing")}})
	runHomeCommand(app, "open folder")
	waitForFeedback(t, func() bool { return w.failure != "" })
	assertHomePage(t, w, app)

	root := t.TempDir()
	feedbackFile(t, root, "Notes.md", "# Notes\n")
	queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{root}})
	runHomeCommand(app, "open folder")
	assertWorkspacePage(t, w, app, root)
	waitForFeedback(t, func() bool {
		return slices.ContainsFunc(w.navigation.Entries, func(entry workspace.NavEntry) bool { return entry.Name == "Notes.md" })
	})
	mygo.RunOnMain(func() {
		app.Frame()
		if !app.HasText("Notes.md") {
			t.Error("opened folder did not expose its Markdown file in Files")
		}
	})
}

func TestOpenFolderRevealsFilesFromHome(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for _, probe := range []struct {
		name         string
		hideSidebar  bool
		outline      bool
		documentName string
	}{
		{name: "collapsed sidebar and empty folder", hideSidebar: true},
		{name: "Outline and Markdown file", outline: true, documentName: "Fresh.md"},
	} {
		t.Run(probe.name, func(t *testing.T) {
			_, _, w, app, _, openReplies := settingsOpenWorkspace(t)
			host := w.host
			showHomeFromSettings(t, host, w, app)
			mygo.RunOnMain(func() {
				w.shell.hideSidebar = probe.hideSidebar
				w.shell.outline = probe.outline
			})
			root := t.TempDir()
			if probe.documentName != "" {
				feedbackFile(t, root, probe.documentName, "# Fresh\n")
			}
			queueSettingsOpenReply(t, openReplies, settingsOpenReply{paths: []string{root}})
			runHomeCommand(app, "open folder")
			assertWorkspacePage(t, w, app, root)
			if probe.documentName != "" {
				waitForFeedback(t, func() bool {
					return slices.ContainsFunc(w.navigation.Entries, func(entry workspace.NavEntry) bool { return entry.Name == probe.documentName })
				})
			}
			mygo.RunOnMain(func() {
				app.Frame()
				files, ok := app.AccessByRole(ui.RoleTab, "Files")
				if !ok || !files.Selected {
					t.Errorf("Files is not selected after Open Folder: %+v, found %v", files, ok)
				}
				if probe.documentName != "" {
					if err := app.Click(probe.documentName); err != nil {
						t.Errorf("opened file is not actionable in Files: %v", err)
					}
				}
			})
			if probe.documentName != "" {
				assertSettingsPresentedDocument(t, w, app, probe.documentName)
			}
		})
	}
}

func selectedWorkspaceID(t *testing.T, snapshot workspace.WorkspaceSnapshot) string {
	t.Helper()
	for _, item := range snapshot.Workspaces {
		if fsutil.SameRoot(item.Root, snapshot.Root) {
			return item.ID
		}
	}
	t.Fatalf("selected workspace %q is missing from %+v", snapshot.Root, snapshot.Workspaces)
	return ""
}

func assertWorkspacePage(t *testing.T, w *Window, app *ui.Tester, root string) {
	t.Helper()
	waitForFeedback(t, func() bool {
		return w.snapshot.Page == workspace.WindowPageWorkspace && fsutil.SameRoot(w.snapshot.Root, root) && !w.shell.settingsOpen
	})
	mygo.RunOnMain(func() {
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
			t.Error("Workspace opened behind Settings")
		}
		if _, ok := app.AccessByRole(ui.RoleNavigation, "Workspace navigation"); !ok {
			t.Error("Workspace navigation is not visible")
		}
		if _, ok := app.AccessByRole(ui.RoleTab, "Files"); !ok {
			t.Error("Files is not visible")
		}
		if _, ok := app.AccessByRole(ui.RoleButton, "New Document"); !ok {
			t.Error("folder empty state has no New Document action")
		}
		if app.HasText("A Place for Your Markdown") {
			t.Error("Workspace returned to the photographic Home cover")
		}
	})
}

func showHomeFromSettings(t *testing.T, host *workspace.Service, w *Window, app *ui.Tester) {
	t.Helper()
	snapshot, err := host.Snapshot(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := host.CloseWorkspaceRoot(w.ctx, selectedWorkspaceID(t, snapshot))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Closed {
		t.Fatal("fixture workspace did not close")
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome })
	mygo.RunOnMain(func() { w.shell.closeSettings() })
	assertHomePage(t, w, app)
}

func assertHomePage(t *testing.T, w *Window, app *ui.Tester) {
	t.Helper()
	mygo.RunOnMain(func() {
		app.Frame()
		if w.snapshot.Page != workspace.WindowPageHome || w.shell.settingsOpen {
			t.Errorf("page = %q settings = %v, want Home", w.snapshot.Page, w.shell.settingsOpen)
		}
		if !app.HasText("Welcome") {
			t.Error("Home fallback content is not visible")
		}
	})
}

func runHomeCommand(app *ui.Tester, query string) {
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type(query)
		app.Key(0, ui.KeyEnter)
	})
}

func TestExternalOpenAndCreateWithOpenReplaceSettings(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	dir, err := os.MkdirTemp("/tmp", "mgg-settings-ipc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	mygo.App.SetPath(mygo.PathUserData, dir)
	host, _, w, app, root, _ := settingsOpenWorkspace(t)
	server := mcp.NewExternalServer(mcp.Dependencies{Workspace: host, Review: review.NewService()})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	client := ipc.Client{SocketPath: server.SocketPath(), CWD: root, Name: "markgogo-cli"}
	call := func(name string, args map[string]any) {
		t.Helper()
		client.Timeout = feedbackTimeout(t)
		if _, err := client.ToolCall(name, args); err != nil {
			t.Fatal(err)
		}
	}

	call("create_document", map[string]any{"path": "Existing.md", "content": "# Created", "open": false})
	assertSettingsStayOpen(t, app)
	call("open_document", map[string]any{"path": "Existing.md"})
	assertSettingsPresentedDocument(t, w, app, "Existing.md")
	reopenSettings(w, app)
	call("open_document", map[string]any{"path": "Existing.md"})
	assertSettingsPresentedDocument(t, w, app, "Existing.md")
	reopenSettings(w, app)
	call("create_document", map[string]any{"path": "CreatedAndOpened.md", "content": "# Created and opened", "open": true})
	assertSettingsPresentedDocument(t, w, app, "CreatedAndOpened.md")
}

func runSettingsCommand(app *ui.Tester, query string) {
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type(query)
		app.Key(0, ui.KeyEnter)
	})
}

func reopenSettings(w *Window, app *ui.Tester) {
	mygo.RunOnMain(func() {
		w.OpenSettings("general", false)
		app.Frame()
	})
}

func assertSettingsStayOpen(t *testing.T, app *ui.Tester) {
	t.Helper()
	mygo.RunOnMain(func() {
		app.Frame()
		if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); !ok {
			t.Error("Settings closed without presenting a document")
		}
	})
}
