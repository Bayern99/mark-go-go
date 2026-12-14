package nativeui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
)

func TestOpenFilesFailureAlertFollowsMenuInput(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			host, w := feedbackWorkspace(t, 0o600)
			path := filepath.Join(t.TempDir(), "Missing.md")
			host.OpenFilePanel = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
			w.OpenFiles(keyboard)
			assertAlertMotionOnMain(t, awaitDialog(t, w), "Could not open document", keyboard)
		})
	}
}

func assertAlertMotionOnMain(t *testing.T, dialog *windowDialog, title string, instant bool) {
	t.Helper()
	var err error
	mygo.RunOnMain(func() {
		err = checkAlertMotion(t, dialog, title, instant)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func awaitDialog(t *testing.T, w *Window) *windowDialog {
	t.Helper()
	var alert windowDialog
	waitForFeedback(t, func() bool {
		d := w.activeDialog()
		if d == nil {
			return false
		}
		alert = *d
		return true
	})
	return &alert
}

func TestOpenRecentFailureAlertFollowsMenuInput(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			_, w := feedbackWorkspace(t, 0o600)
			w.OpenRecentDocument(filepath.Join(t.TempDir(), "Missing.md"), keyboard)
			assertAlertMotionOnMain(t, awaitDialog(t, w), "Could not open recent document", keyboard)
		})
	}
}

func TestQuitSessionFailureAlertFollowsMenuInput(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			host, w := feedbackWorkspace(t, 0o600)
			session := filepath.Join(host.UserDataDir(), "session.json")
			if err := os.Mkdir(session, 0o700); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(session); err != nil {
					t.Error(err)
				}
			})
			event := &mygo.QuitEvent{Keyboard: keyboard}
			mygo.RunOnMain(func() {
				w.listenForCommands()
				host.OnBeforeQuit(event)
			})
			if !event.DefaultPrevented() {
				t.Fatal("Quit did not wait for the session write")
			}
			assertAlertMotionOnMain(t, awaitDialog(t, w), "Could not quit Mark Go Go", keyboard)
		})
	}
}

func TestCommandBarOpenFilesFailureAlertFollowsActionInput(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			host, w := feedbackWorkspace(t, 0o600)
			path := filepath.Join(t.TempDir(), "Missing.md")
			host.OpenFilePanel = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
			var err error
			mygo.RunOnMain(func() {
				app := ui.NewTester(w.View, 1100, 720)
				app.Frame()
				app.Key(ui.Cmd, ui.KeyK)
				app.Type("open file")
				if keyboard {
					app.Key(0, ui.KeyEnter)
				} else {
					err = app.Click("Open…")
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			assertAlertMotionOnMain(t, awaitDialog(t, w), "Could not open document", keyboard)
		})
	}
}
