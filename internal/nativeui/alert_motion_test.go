package nativeui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/export"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
)

func assertAlertMotion(t *testing.T, w *Window, title string, instant bool) {
	t.Helper()
	mounted := false
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(portrait.Colors.Paper)
		if mounted {
			w.DrawDialog(c)
		}
	}, 640, 480)
	app.Frame()
	mounted = true
	app.Frame()
	if !app.HasText(title) {
		t.Fatalf("alert %q did not open: %v", title, app.Texts())
	}
	first := app.Image()
	app.Advance(32 * time.Millisecond)
	middle := app.Image()
	app.Advance(portrait.Overlays.Scrim.Duration)
	last := app.Image()
	if instant {
		if !bytes.Equal(first.Pix, last.Pix) || !bytes.Equal(middle.Pix, last.Pix) {
			t.Fatalf("instant alert changed across frames (scrim: %v → %v → %v)", first.RGBAAt(630, 470), middle.RGBAAt(630, 470), last.RGBAAt(630, 470))
		}
		return
	}
	a, b, c := first.RGBAAt(630, 470), middle.RGBAAt(630, 470), last.RGBAAt(630, 470)
	if a == b || b == c || a == c {
		t.Fatalf("pointer alert scrim skipped its transition: %v → %v → %v", a, b, c)
	}
}

func TestExportWarningDetailsAlertFollowsActionInput(t *testing.T) {
	for name, keyboard := range map[string]bool{"keyboard": true, "pointer": false} {
		t.Run(name, func(t *testing.T) {
			w := &Window{}
			w.exportDone(export.Result{Warnings: []string{"Remote image omitted"}}, filepath.Join(t.TempDir(), "Guide.docx"), nil, !keyboard)
			app := ui.NewTester(func(c *ui.Context) {
				w.showNotices()
				for _, toast := range w.toasts {
					portrait.Notify(c, toast)
				}
				w.toasts = nil
				portrait.Toasts(c)
			}, 640, 480)
			app.Frame()
			app.Advance(portrait.Motion.Enter)
			if keyboard {
				app.Key(0, ui.KeyTab)
				app.Key(0, ui.KeyEnter)
			} else if err := app.Click("Details"); err != nil {
				t.Fatal(err)
			}
			assertAlertMotion(t, w, "Export warnings", keyboard)
		})
	}
}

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
			assertAlertMotion(t, &Window{dialog: awaitDialog(t, w)}, "Could not open document", keyboard)
		})
	}
}

func awaitDialog(t *testing.T, w *Window) *windowDialog {
	t.Helper()
	var alert windowDialog
	waitForFeedback(t, func() bool {
		if w.dialog == nil {
			return false
		}
		alert = *w.dialog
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
			assertAlertMotion(t, &Window{dialog: awaitDialog(t, w)}, "Could not open recent document", keyboard)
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
			assertAlertMotion(t, &Window{dialog: awaitDialog(t, w)}, "Could not quit Mark Go Go", keyboard)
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
			assertAlertMotion(t, &Window{dialog: awaitDialog(t, w)}, "Could not open document", keyboard)
		})
	}
}
