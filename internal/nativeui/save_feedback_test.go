package nativeui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestRequestSaveOpensConflictAndReadOnlyDecisions(t *testing.T) {
	w := &Window{snapshot: workspace.WorkspaceSnapshot{Documents: []workspace.DocumentInfo{
		{ID: "conflict", Name: "Note.md", Conflict: true},
		{ID: "locked", Name: "Readme.md", ReadOnly: true},
	}}}
	w.requestSave("conflict", false)
	if w.dialog == nil || w.dialog.kind != "conflict" {
		t.Fatalf("conflict save opened %+v", w.dialog)
	}
	w.requestSave("locked", false)
	if w.dialog == nil || w.dialog.kind != "readonly" {
		t.Fatalf("read-only save opened %+v", w.dialog)
	}
}

func TestSaveConflictAndReadOnlyErrorsOpenTheirDecisions(t *testing.T) {
	w := &Window{snapshot: workspace.WorkspaceSnapshot{Documents: []workspace.DocumentInfo{
		{ID: "doc", Name: "Note.md"},
	}}}
	w.actionDialog("Could not save", false, func() error { return workspace.ErrSaveConflict }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if w.dialog == nil || w.dialog.kind != "conflict" {
		t.Fatalf("conflict error opened %+v", w.dialog)
	}
	w.dialog = nil
	w.actionDialog("Could not save", false, func() error { return workspace.ErrSaveReadOnly }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if w.dialog == nil || w.dialog.kind != "readonly" {
		t.Fatalf("read-only error opened %+v", w.dialog)
	}
}

func TestOtherSaveFailureShowsAlert(t *testing.T) {
	w := &Window{}
	w.actionDialog("Could not save", false, func() error { return errors.New("disk full") }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if w.dialog == nil || w.dialog.kind != "alert" || w.dialog.title != "Could not save" || w.dialog.body != "disk full" {
		t.Fatalf("save failure alert = %+v", w.dialog)
	}
	if len(w.toasts) != 0 {
		t.Fatalf("save failure toasted %+v", w.toasts)
	}
}

func TestCanceledSaveIsSilent(t *testing.T) {
	w := &Window{}
	w.actionDialog("Could not save", false, func() error { return mygo.ErrCanceled }, portrait.ToastSpec{ID: "save:doc", Title: "Saved"})
	w.runOnDraw()
	if w.dialog != nil || len(w.toasts) != 0 {
		t.Fatalf("canceled save dialog=%+v toasts=%+v", w.dialog, w.toasts)
	}
}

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
	if decision.kind != "conflict" || decision.id != doc.ID {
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
	mygo.RunOnMain(func() { w.saveConflict(doc.ID, false) })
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
	mygo.RunOnMain(func() { w.failure = "Previous save error" })
}

func clickSaveDecision(t *testing.T, w *Window, label string) {
	t.Helper()
	var err error
	mygo.RunOnMain(func() {
		w.failure = "Previous save error"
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
		if w.failure != "" {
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
