package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
)

func TestRevealMarkdownKeepsGenUIAndNotifiesOnce(t *testing.T) {
	w := genuiWindow(map[string]string{}, "genui")
	w.syncSignals()
	doc := w.Active()
	changed := 0
	w.changed = []func(){func() { changed++ }}

	w.RevealMarkdown(2)

	if got := w.viewMode(w.Active()); got != "markdown" {
		t.Fatalf("view mode = %q, want markdown", got)
	}
	if !w.documents[doc.ID].returnToGenUI {
		t.Fatal("RevealMarkdown cleared returnToGenUI")
	}
	if !w.GenUIOpen(doc.ID) {
		t.Fatal("RevealMarkdown closed the GenUI session")
	}
	if !w.state.ReturnToGenUI.Get() {
		t.Fatal("ReturnToGenUI signal is false after RevealMarkdown")
	}
	if changed != 1 {
		t.Fatalf("changed notifications = %d, want 1", changed)
	}
	if anchor, head := w.Source().SelectionUTF16(); anchor != 2 || head != 2 {
		t.Fatalf("selection = %d..%d, want 2..2", anchor, head)
	}
}

func TestRevealMarkdownFailureRestoresGenUIState(t *testing.T) {
	t.Run("from genui", func(t *testing.T) {
		w := genuiWindow(map[string]string{}, "genui")
		source := w.documents[w.Active().ID].source
		source.SetMode(nativeeditor.Preview)
		w.syncSignals()
		changed := 0
		w.changed = []func(){func() { changed++ }}

		w.RevealMarkdown(-1)

		if got := w.viewMode(w.Active()); got != "genui" {
			t.Fatalf("view mode = %q, want genui", got)
		}
		if w.documents[w.Active().ID].returnToGenUI {
			t.Fatal("failed reveal set returnToGenUI")
		}
		if !w.GenUIOpen(w.Active().ID) {
			t.Fatal("failed reveal closed the GenUI session")
		}
		if w.state.ReturnToGenUI.Get() {
			t.Fatal("ReturnToGenUI signal is true after failed reveal")
		}
		if got := source.Mode(); got != nativeeditor.Preview {
			t.Fatalf("source mode = %v, want Preview", got)
		}
		if w.state.Message.Peek() == "" {
			t.Fatal("failed reveal did not report the error")
		}
		if changed != 0 {
			t.Fatalf("changed notifications = %d, want 0 on failed reveal", changed)
		}
	})

	t.Run("returning from markdown", func(t *testing.T) {
		w := genuiWindow(map[string]string{}, "markdown")
		w.documents[w.Active().ID].returnToGenUI = true
		w.syncSignals()

		w.RevealMarkdown(999)

		if got := w.viewMode(w.Active()); got != "markdown" {
			t.Fatalf("view mode = %q, want markdown", got)
		}
		if !w.documents[w.Active().ID].returnToGenUI {
			t.Fatal("failed reveal lost existing returnToGenUI")
		}
		if !w.GenUIOpen(w.Active().ID) {
			t.Fatal("failed reveal closed an open GenUI session")
		}
		if !w.state.ReturnToGenUI.Get() {
			t.Fatal("ReturnToGenUI signal lost after failed reveal")
		}
		if w.state.Message.Peek() == "" {
			t.Fatal("failed reveal did not report the error")
		}
	})
}

func TestExplicitSetModeMarkdownClosesGenUIAfterRevealMarkdown(t *testing.T) {
	w := genuiWindow(map[string]string{}, "genui")
	w.syncSignals()
	id := w.Active().ID
	w.RevealMarkdown(2)
	if !w.documents[id].returnToGenUI || !w.GenUIOpen(id) {
		t.Fatal("fixture did not keep GenUI session after RevealMarkdown")
	}

	w.SetMode("markdown")

	if w.documents[id].returnToGenUI || w.GenUIOpen(id) {
		t.Fatalf("explicit SetMode(markdown) did not close GenUI: return=%v open=%v",
			w.documents[id].returnToGenUI, w.GenUIOpen(id))
	}
}

func TestInstallGenUIReturn(t *testing.T) {
	w := genuiWindow(map[string]string{}, "genui")
	called := false
	w.install(Panels{GenUI: func() {}, PrepareGenUIReturn: func() func() { called = true; return nil }})
	if w.slots.PrepareGenUIReturn == nil {
		t.Fatal("missing return hook")
	}
	w.slots.PrepareGenUIReturn()
	if !called {
		t.Fatal("return hook was not forwarded")
	}
}
