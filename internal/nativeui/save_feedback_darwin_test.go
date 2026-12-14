package nativeui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestRequestSaveWritesSilentlyAndRoutesDiskConflict(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, w := feedbackWorkspace(t, 0o600)
	doc := mainActive(w)
	editFeedbackDocument(t, host, w, "ordinary edit")
	mygo.RunOnMain(func() { w.requestSave(doc.ID, true) })
	assertSavedFeedback(t, host, w, doc.Path, "ordinary edit", false)

	editFeedbackDocument(t, host, w, "my version of the document")
	feedbackFile(t, filepath.Dir(doc.Path), filepath.Base(doc.Path), "someone else's edit")
	mygo.RunOnMain(func() { w.requestSave(doc.ID, true) })
	decision := awaitDialog(t, w)
	if decision.kind != dialogConflict || decision.id != doc.ID {
		t.Fatalf("conflicting save opened %+v, want a decision for %s", decision, doc.ID)
	}
	assertFileText(t, doc.Path, "someone else's edit")

	clickSaveDecision(t, w, "Save Anyway")
	assertSavedFeedback(t, host, w, doc.Path, "my version of the document", true)
}

func TestInlineSaveAnywayWritesAndConfirmsSaved(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, w := feedbackWorkspace(t, 0o600)
	doc := mainActive(w)
	editFeedbackDocument(t, host, w, "keep my version")
	feedbackFile(t, filepath.Dir(doc.Path), filepath.Base(doc.Path), "external change")
	var clickErr error
	mygo.RunOnMain(func() {
		w.snapshot.Documents[0].Conflict = true
		app := ui.NewTester(w.View, 1100, 720)
		app.Frame()
		clickErr = app.Click("Save Anyway")
	})
	if clickErr != nil {
		t.Fatal(clickErr)
	}
	assertSavedFeedback(t, host, w, doc.Path, "keep my version", true)
}

func TestSaveAsWritesChosenFileAndConfirmsSaved(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	for _, tc := range []struct {
		name string
		mode os.FileMode
	}{
		{"command", 0o600},
		{"read-only decision", 0o400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, w := feedbackWorkspace(t, tc.mode)
			doc := mainActive(w)
			target := filepath.Join(filepath.Dir(doc.Path), "Copy.md")
			host.SaveFilePanel = func(mygo.SaveDialogOptions) (string, error) { return target, nil }
			editFeedbackDocument(t, host, w, "new copy")
			if tc.mode == 0o400 {
				if !doc.ReadOnly {
					t.Fatal("fixture did not open as read only")
				}
				mygo.RunOnMain(func() { w.requestSave(doc.ID, true) })
				clickSaveDecision(t, w, "Save As…")
			} else {
				mygo.RunOnMain(func() {
					w.command(workspace.NativeCommand{Command: "saveAs", ID: doc.ID, Keyboard: true})
				})
			}
			assertSavedFeedback(t, host, w, target, "new copy", true)
			assertFileText(t, doc.Path, "original")
		})
	}
}

func editFeedbackDocument(t *testing.T, host *workspace.Service, w *Window, text string) {
	t.Helper()
	if err := host.Update(w.ctx, mainActive(w).ID, text); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { w.setFailure("Previous save error") })
}

func clickSaveDecision(t *testing.T, w *Window, label string) {
	t.Helper()
	var err error
	mygo.RunOnMain(func() {
		w.setFailure("Previous save error")
		app := ui.NewTester(w.DrawDialog, 640, 480)
		app.Frame()
		err = app.Click(label)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func assertSavedFeedback(t *testing.T, host *workspace.Service, w *Window, path, text string, toast bool) {
	t.Helper()
	var notices []portrait.ToastSpec
	waitForFeedback(t, func() bool {
		if w.state.Message.Peek() != "" {
			return false
		}
		notices = append(notices[:0], w.toasts...)
		return true
	})
	id := mainActive(w).ID
	if toast {
		if len(notices) != 1 || notices[0].ID != "save:"+id || notices[0].Title != "Saved" {
			t.Fatalf("save feedback = %+v, want Saved under save:%s", notices, id)
		}
	} else if len(notices) != 0 {
		t.Fatalf("ordinary save showed %+v", notices)
	}
	saved, err := host.Load(w.ctx, id)
	if err != nil || saved.State.Edited || saved.State.Path != path {
		t.Fatalf("saved state = %+v, %v, want unedited document at %s", saved.State, err, path)
	}
	assertFileText(t, path, text)
}

func assertFileText(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s = %q, %v, want %q", path, got, err, want)
	}
}
