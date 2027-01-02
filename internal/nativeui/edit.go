package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

const (
	ResearchMenuID = "view.research"
	FocusMenuID    = "view.focus"
)

type menuSignature struct {
	page     workspace.WindowPage
	activeID string
	canUndo  bool
	canRedo  bool
	viewMode string
	research bool
	git      bool
	genui    bool
	focusOn  bool
	canFocus bool
}

func (w *Window) canToggleResearch() bool {
	return w.snapshot.Page == workspace.WindowPageWorkspace && w.shell.canToggleResearch(w.PluginEnabled("feynman"), w.snapshot.Page)
}

func (w *Window) canToggleFocus() bool {
	if w == nil || w.snapshot.Page != workspace.WindowPageWorkspace {
		return false
	}
	mode := w.viewMode(w.Active())
	return mode == "read" || mode == "preview"
}

func (w *Window) FocusMode() bool {
	if w == nil {
		return false
	}
	return w.focusMode
}

func (w *Window) SetFocusMode(on bool) {
	if w == nil {
		return
	}
	if on {
		w.setPreference(focusModePreference, "on")
	} else {
		w.setPreference(focusModePreference, "")
	}
	w.updateMenu()
}

func (w *Window) ToggleFocusMode() {
	if !w.canToggleFocus() {
		return
	}
	w.SetFocusMode(!w.FocusMode())
}

func (w *Window) updateMenu() {
	if !w.surface.isFocused() {
		return
	}
	var undo, redo bool
	var viewMode string
	if w.snapshot.Page != workspace.WindowPageHome {
		doc := w.Active()
		viewMode = w.viewMode(doc)
		d := w.documents[w.snapshot.ActiveID]
		if d != nil && viewMode != "genui" && d.source.Focused() {
			undo, redo = d.source.CanUndo(), d.source.CanRedo()
		} else {
			undo, redo = w.surface.canEditContent("undo"), w.surface.canEditContent("redo")
		}
	}
	sig := menuSignature{
		page:     w.snapshot.Page,
		activeID: w.snapshot.ActiveID,
		canUndo:  undo,
		canRedo:  redo,
		viewMode: viewMode,
		research: w.canToggleResearch(),
		git:      w.PluginEnabled("git"),
		genui:    w.PluginEnabled("genui"),
		focusOn:  w.FocusMode(),
		canFocus: w.canToggleFocus(),
	}
	if w.menuKnown && w.menuSig == sig {
		return
	}
	workspace.ApplyNativeEditMenu(undo, redo)
	if menu := mygo.App.Menu(); menu != nil {
		if item := menu.ItemByID(ResearchMenuID); item != nil && item.IsEnabled() != sig.research {
			item.SetEnabled(sig.research)
		}
		if item := menu.ItemByID(FocusMenuID); item != nil {
			if item.IsEnabled() != sig.canFocus {
				item.SetEnabled(sig.canFocus)
			}
			if item.IsChecked() != sig.focusOn {
				item.SetChecked(sig.focusOn)
			}
		}
	}
	w.menuKnown = true
	w.menuSig = sig
}

func (w *Window) editCommand(cmd string, d *openDocument) {
	if d == nil || w.viewMode(w.Active()) == "genui" || !d.source.Focused() {
		if w.surface.canEditContent(cmd) {
			w.surface.editContent(cmd)
		}
		return
	}
	if cmd == "undo" {
		d.source.Undo()
	} else {
		d.source.Redo()
	}
}
