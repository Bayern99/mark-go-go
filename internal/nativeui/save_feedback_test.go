package nativeui

import (
	"errors"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

func TestRequestSaveOpensConflictAndReadOnlyDecisions(t *testing.T) {
	w := newTestWindow()
	w.snapshot = workspace.WorkspaceSnapshot{Documents: []workspace.DocumentInfo{
		{ID: "conflict", Name: "Note.md", Conflict: true},
		{ID: "locked", Name: "Readme.md", ReadOnly: true},
	}}
	w.requestSave("conflict", false)
	if d := w.activeDialog(); d == nil || d.kind != dialogConflict {
		t.Fatalf("conflict save opened %+v", d)
	}
	w.requestSave("locked", false)
	if d := w.activeDialog(); d == nil || d.kind != dialogReadOnly {
		t.Fatalf("read-only save opened %+v", d)
	}
}

func TestSaveConflictAndReadOnlyErrorsOpenTheirDecisions(t *testing.T) {
	w := newTestWindow()
	w.snapshot = workspace.WorkspaceSnapshot{Documents: []workspace.DocumentInfo{
		{ID: "doc", Name: "Note.md"},
	}}
	w.actionDialog("Could not save", false, func() error { return workspace.ErrSaveConflict }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if d := w.activeDialog(); d == nil || d.kind != dialogConflict {
		t.Fatalf("conflict error opened %+v", d)
	}
	w.resetDialog()
	w.actionDialog("Could not save", false, func() error { return workspace.ErrSaveReadOnly }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if d := w.activeDialog(); d == nil || d.kind != dialogReadOnly {
		t.Fatalf("read-only error opened %+v", d)
	}
}

func TestOtherSaveFailureShowsAlert(t *testing.T) {
	w := newTestWindow()
	w.actionDialog("Could not save", false, func() error { return errors.New("disk full") }, portrait.ToastSpec{ID: "save:doc"})
	w.runOnDraw()
	if d := w.activeDialog(); d == nil || d.kind != dialogAlert || d.title != "Could not save" || d.body != "disk full" {
		t.Fatalf("save failure alert = %+v", d)
	}
	if len(w.toasts) != 0 {
		t.Fatalf("save failure toasted %+v", w.toasts)
	}
}

func TestCanceledSaveIsSilent(t *testing.T) {
	w := newTestWindow()
	w.actionDialog("Could not save", false, func() error { return mygo.ErrCanceled }, portrait.ToastSpec{ID: "save:doc", Title: "Saved"})
	w.runOnDraw()
	if d := w.activeDialog(); d != nil || len(w.toasts) != 0 {
		t.Fatalf("canceled save dialog=%+v toasts=%+v", d, w.toasts)
	}
}
