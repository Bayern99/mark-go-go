package nativeui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestRevealFromGenUIUnfoldsTheTargetInPreview(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	_, w := feedbackWorkspace(t, 0o644)
	mygo.RunOnMain(func() {
		w.documents = map[string]*openDocument{}
		w.refresh()
		doc := w.Active()
		source := w.Source()
		if source == nil {
			t.Error("fixture has no editor")
			return
		}
		const content = "# Findings\n\nThe selected source passage.\n"
		offset := strings.Index(content, "The selected")
		if err := source.Apply(source.Version(), 0, len(source.Source()), source.Source(), content); err != nil {
			t.Error(err)
			return
		}
		app := ui.NewTesterWith(func() { source.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 720, 540,
			ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		if err := app.Click("Fold Findings"); err != nil {
			t.Error(err)
			return
		}
		if _, folded := app.AccessByRole(ui.RoleButton, "Expand Findings"); !folded {
			t.Error("fixture did not fold the target section")
			return
		}
		w.SetMode("markdown")
		w.SetMode("genui")
		w.Reveal(offset)
		app.Frame()
		if _, expanded := app.AccessByRole(ui.RoleButton, "Fold Findings"); !expanded {
			t.Error("revealing the source left its target section folded")
		}
		if anchor, head := source.SelectionUTF16(); anchor != offset || head != offset {
			t.Errorf("source selection = %d..%d, want %d", anchor, head, offset)
		}
		if w.viewMode(w.Active()) != "preview" || !w.documents[doc.ID].returnToGenUI {
			t.Error("the source opened without the Preview mode and return action")
		}
		w.SetMode("genui")
		if !w.GenUIOpen(doc.ID) {
			t.Error("GenUIOpen should report true in genui mode")
		}
		w.RevealMarkdown(offset)
		if w.viewMode(w.Active()) != "markdown" || !w.documents[doc.ID].returnToGenUI || !w.GenUIOpen(doc.ID) {
			t.Errorf("RevealMarkdown lost returnToGenUI or marked GenUI closed: mode=%s return=%v open=%v",
				w.viewMode(w.Active()), w.documents[doc.ID].returnToGenUI, w.GenUIOpen(doc.ID))
		}
		w.SetMode("markdown")
		if w.documents[doc.ID].returnToGenUI || w.GenUIOpen(doc.ID) {
			t.Errorf("explicit SetMode(markdown) did not close GenUI session: return=%v open=%v",
				w.documents[doc.ID].returnToGenUI, w.GenUIOpen(doc.ID))
		}
	})
}
