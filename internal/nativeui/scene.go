package nativeui

import (
	"context"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func SceneWindow(snapshot workspace.WorkspaceSnapshot, navigation workspace.NavSnapshot, folders []workspace.NavEntry, source string, space portrait.Space, dark bool) *Window {
	if space.Name == "" {
		space = portrait.DefaultSpace
	}
	w := &Window{
		snapshot:      snapshot,
		navigation:    navigation,
		documents:     map[string]*openDocument{},
		sceneFolders:  folders,
		ctx:           context.Background(),
		sceneSpace:    space,
		sceneDark:     dark,
		sceneThemeSet: true,
	}
	w.ensureState()
	if snapshot.ActiveID != "" {
		doc := nativeeditor.New(source)
		doc.SetEditorTokens(w.editorTokens.Get)
		w.documents[snapshot.ActiveID] = &openDocument{source: doc, published: doc.Version(), tokensBound: true}
	}
	return w
}

func (w *Window) sceneInfo() workspace.DocumentInfo {
	if w.snapshot.ActiveID != "" {
		return w.documentInfo(w.snapshot.ActiveID)
	}
	if len(w.snapshot.Documents) > 0 {
		return w.snapshot.Documents[0]
	}
	return workspace.DocumentInfo{ID: "untitled", Name: "Untitled"}
}

func (w *Window) SceneDialog(kind string) bool {
	doc := w.sceneInfo()
	w.setDialog(nil)
	switch kind {
	case "unsaved_single":
		w.showDialog(w.closeDecision("closeDocument", w.snapshot.Root, []string{doc.ID}, workspace.ClosePlan{Prompt: []workspace.DocumentInfo{doc}}), false)
	case "unsaved_multi":
		docs := w.snapshot.Documents
		if len(docs) < 2 {
			docs = append(append([]workspace.DocumentInfo(nil), docs...), workspace.DocumentInfo{ID: "untitled", Name: "Untitled 2"})
		}
		ids := infoIDs(docs)
		w.showDialog(w.closeDecision("closeWorkspace", w.snapshot.Root, ids, workspace.ClosePlan{Prompt: docs}), false)
	case "conflict_decision":
		w.openConflict(doc.ID, false)
	case "readonly_decision":
		w.openReadOnly(doc.ID, false)
	case "rename_prompt":
		w.openRename(doc.ID, false)
	case "move_picker":
		w.openMove(doc.ID, false)
	case "revert_confirm":
		w.openRevert(doc.ID, false)
	case "quit_failed":
		w.ShowAlert("Could not quit Mark Go Go", "Mark Go Go could not safely prepare all open documents for quitting.\n\nYour documents are still open. Resolve the issue, then choose Quit again.")
	default:
		return false
	}
	return w.dialog != nil
}

func (w *Window) DrawDialog() {
	c := ui.Current()
	w.ensureState()
	if w.uiCtx == nil {
		w.uiCtx = c
	}
	if w.sceneThemeSet && w.state == nil {
		portrait.SetTheme(w.sceneSpace, w.sceneDark)
	} else if w.sceneThemeSet && w.win == nil && !w.shell.ready {
		portrait.SetTheme(w.sceneSpace, w.sceneDark)
	}
	ui.Watch(w.onDrawTick.Get, func(_, _ uint64) {
		w.runOnDraw()
	})
	type dialogKey struct {
		d    *windowDialog
		tick uint64
	}
	themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(
		s.Position(s.Absolute), s.Width(collapsible), s.Height(collapsible),
	).Children(func() {
		ui.DynamicOn(func() dialogKey {
			return dialogKey{d: w.dialogSig.Get(), tick: w.dialogTick.Get()}
		}, func(k dialogKey) {
			w.mountActiveDialog(k.d)
		})
	})
}

func (w *Window) DialogOpen() bool { return w.dialog != nil }
