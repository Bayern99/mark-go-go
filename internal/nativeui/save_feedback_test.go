package nativeui

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

func TestOrdinarySaveSuccessDoesNotToast(t *testing.T) {
	w := &Window{}
	w.actionDialog("Could not save", false, func() error { return nil }, portrait.ToastSpec{ID: "save:doc"})
	if len(w.toasts) != 0 {
		t.Fatalf("ordinary save toasted %+v", w.toasts)
	}
}

func TestSaveAnywayAndSaveAsStillToastSaved(t *testing.T) {
	w := &Window{}
	spec := portrait.ToastSpec{ID: "save:doc", Tone: portrait.Tones.Success, Title: "Saved"}
	w.actionDialog("Could not save the document", false, func() error { return nil }, spec)
	if len(w.toasts) != 1 || w.toasts[0].Title != "Saved" || w.toasts[0].ID != "save:doc" {
		t.Fatalf("decision save toasted %+v", w.toasts)
	}
}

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
	if w.dialog == nil || w.dialog.kind != "conflict" {
		t.Fatalf("conflict error opened %+v", w.dialog)
	}
	w.dialog = nil
	w.actionDialog("Could not save", false, func() error { return workspace.ErrSaveReadOnly }, portrait.ToastSpec{ID: "save:doc"})
	if w.dialog == nil || w.dialog.kind != "readonly" {
		t.Fatalf("read-only error opened %+v", w.dialog)
	}
}

func TestOtherSaveFailureShowsAlert(t *testing.T) {
	w := &Window{}
	w.actionDialog("Could not save", false, func() error { return errors.New("disk full") }, portrait.ToastSpec{ID: "save:doc"})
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
	if w.dialog != nil || len(w.toasts) != 0 {
		t.Fatalf("canceled save dialog=%+v toasts=%+v", w.dialog, w.toasts)
	}
}

func TestOrdinarySaveKeepsTheSaveIDWithoutASavedToast(t *testing.T) {
	src, err := os.ReadFile("dialogs.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `go w.actionDialog("Could not save", keyboard, func() error { return w.host.Save(w.ctx, id) }, portrait.ToastSpec{ID: "save:" + id})`) {
		t.Fatal("ordinary save must keep save: ID routing without a Saved title")
	}
	if !strings.Contains(string(src), `Title: "Saved"`) {
		t.Fatal("Save Anyway and Save As must still toast Saved")
	}
	window, err := os.ReadFile("window.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(window), `Title: "Saved"`) {
		t.Fatal("the Save As command path must still toast Saved")
	}
}
