package nativeui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortraitDialogAndMenuSourceContract(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if src := read("window.go"); !strings.Contains(src, "c.SetMenuPresentation(ui.PopoverMenus)") {
		t.Fatal("Window.View must opt every text/editor menu into in-window popover menus")
	}
	forbidden := []string{"mygo.Dialog.Message", "doc.Save()", "doc.Close()", `doc.Rename("")`, `doc.MoveTo("")`}
	err := filepath.Walk("..", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src := read(path)
		clean := filepath.Clean(path)
		for _, token := range forbidden {
			audited := clean == filepath.Clean("../workspace/restore_host.go") && token == "mygo.Dialog.Message"
			if !audited && strings.Contains(src, token) {
				t.Errorf("%s contains forbidden interactive native call %s", path, token)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	host := read("../workspace/documenthost.go")
	if !strings.Contains(host, "return ErrSaveConflict") || !strings.Contains(host, "return ErrSaveReadOnly") {
		t.Fatal("interactive Save must be pre-empted by Portrait conflict/read-only decisions")
	}
	moves := read("../workspace/document_decisions.go")
	if strings.Contains(moves, "os.Remove(target)") {
		t.Fatal("a move must never remove its destination before the move committed")
	}
	if !strings.Contains(moves, "displaceFile(") || !strings.Contains(moves, "restoreFile(") {
		t.Fatal("a move replacement must displace the destination and restore it on failure")
	}
}

func TestCloseDialogOwnsItsDocumentsUntilItResolves(t *testing.T) {
	w := newTestWindow()
	w.showDialog(newWindowDialog(windowDialog{kind: dialogCloseWorkspace, ids: []string{"a", "b"}}), false)

	w.ShowAlert("Could not quit", "The document is still open.")
	if d := w.activeDialog(); d == nil || d.kind != dialogCloseWorkspace {
		t.Fatalf("the alert replaced the close sheet: %+v", d)
	}
	if len(w.dialogs.alerts) != 1 {
		t.Fatalf("queued alerts = %d, want 1", len(w.dialogs.alerts))
	}
	if !w.dialogs.isClosing("a") || !w.dialogs.isClosing("b") {
		t.Fatal("the queued alert dropped the close's closing flags")
	}

	if got := w.showDialog(newWindowDialog(windowDialog{kind: dialogRename, id: "a"}), false); got != dialogRefused {
		t.Fatalf("rename during close dialog outcome = %v, want refused", got)
	}
	if w.activeDialog().kind != dialogCloseWorkspace {
		t.Fatalf("a rename replaced the close sheet: %+v", w.activeDialog())
	}

	w.cancelDialog()
	if w.dialogs.isClosing("a") || w.dialogs.isClosing("b") {
		t.Fatal("cancel left documents marked closing")
	}
	if d := w.activeDialog(); d == nil || d.kind != dialogAlert {
		t.Fatalf("queued alert not shown after the sheet: %+v", d)
	}
}

func TestReplacingAPromptNeverClearsCloseFlags(t *testing.T) {
	w := newTestWindow()
	w.dialogs.setClosing([]string{"a"}, true)
	w.showDialog(newWindowDialog(windowDialog{kind: dialogRename, id: "a"}), false)
	w.showDialog(newWindowDialog(windowDialog{kind: dialogMove, id: "a"}), false)
	if d := w.activeDialog(); d == nil || d.kind != dialogMove {
		t.Fatalf("dialog = %+v, want the move prompt", d)
	}
	if !w.dialogs.isClosing("a") {
		t.Fatal("replacing a non-close dialog dropped a close's protection")
	}
	w.cancelDialog()
}
