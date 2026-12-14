//go:build premerge || race

package nativeui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
		_, resultVisible = app.AccessByRole(ui.RoleListItem, query)
	})
	if !resultVisible {
		t.Fatalf("workspace search result %q is not visible", query)
	}
	mygo.RunOnMain(func() { app.Key(0, ui.KeyEnter) })
	assertSettingsPresentedDocument(t, w, app, filepath.Base(path))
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
	waitForFeedback(t, func() bool { return w.state.Message.Peek() != "" })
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
				w.shell.setHideSidebar(probe.hideSidebar)
				w.shell.setOutline(probe.outline)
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

func runHomeCommand(app *ui.Tester, query string) {
	mygo.RunOnMain(func() {
		app.Key(ui.Cmd, ui.KeyK)
		app.Type(query)
		app.Key(0, ui.KeyEnter)
	})
}
