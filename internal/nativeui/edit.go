package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

type menuSignature struct {
	page     workspace.WindowPage
	activeID string
	canUndo  bool
	canRedo  bool
	viewMode string
	feynman  bool
	git      bool
	genui    bool
}

func (w *Window) updateMenu() {
	if w.win == nil || !w.win.IsFocused() {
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
			undo, redo = w.win.CanEditContent("undo"), w.win.CanEditContent("redo")
		}
	}
	sig := menuSignature{
		page:     w.snapshot.Page,
		activeID: w.snapshot.ActiveID,
		canUndo:  undo,
		canRedo:  redo,
		viewMode: viewMode,
		feynman:  w.PluginEnabled("feynman"),
		git:      w.PluginEnabled("git"),
		genui:    w.PluginEnabled("genui"),
	}
	if w.menuKnown && w.menuSig == sig {
		return
	}
	workspace.ApplyNativeEditMenu(undo, redo)
	w.menuKnown = true
	w.menuSig = sig
}

func (w *Window) editCommand(cmd string, d *openDocument) {
	if d == nil || w.viewMode(w.Active()) == "genui" || !d.source.Focused() {
		if w.win.CanEditContent(cmd) {
			w.win.EditContent(cmd)
		}
		return
	}
	if cmd == "undo" {
		d.source.Undo()
	} else {
		d.source.Redo()
	}
}
