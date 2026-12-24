package nativeui

import (
	"context"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type sceneHost struct {
	windowHost
	folders []workspace.NavEntry
}

func (h sceneHost) Folders(context.Context) ([]workspace.NavEntry, error) {
	return h.folders, nil
}
func (sceneHost) SetDocumentScrollY(string, float32)                {}
func (sceneHost) Update(context.Context, string, string) error      { return nil }
func (sceneHost) SetViewMode(context.Context, string, string) error { return nil }

type sceneSurface struct {
	windowSurface
	uiCtx  *ui.Context
	space  portrait.Space
	dark   bool
	drawMu sync.Mutex
	onDraw []func()
}

func (s *sceneSurface) attachContext(c *ui.Context) { s.uiCtx = c }
func (s *sceneSurface) isFocused() bool             { return false }
func (s *sceneSurface) dispatch(fn func()) {
	if s.uiCtx != nil {
		s.uiCtx.Post(fn)
		return
	}
	s.drawMu.Lock()
	s.onDraw = append(s.onDraw, fn)
	s.drawMu.Unlock()
}
func (s *sceneSurface) drainPending() {
	s.drawMu.Lock()
	fns := s.onDraw
	s.onDraw = nil
	s.drawMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}
func (s *sceneSurface) keyboardInput() bool {
	return s.uiCtx != nil && s.uiCtx.KeyboardInput()
}
func (s *sceneSurface) tones() portrait.ToneScale {
	if s.uiCtx != nil {
		return tokensPeek(s.uiCtx).Tones
	}
	return portrait.Resolve(portrait.DefaultSpace, false).Tones
}
func (s *sceneSurface) persistVisualPrefs() bool { return false }

func SceneWindow(snapshot workspace.WorkspaceSnapshot, navigation workspace.NavSnapshot, folders []workspace.NavEntry, source string, space portrait.Space, dark bool) *Window {
	if space.Name == "" {
		space = portrait.DefaultSpace
	}
	w := newWindow(sceneHost{folders: folders}, &sceneSurface{space: space, dark: dark})
	w.snapshot = snapshot
	w.navigation = navigation
	w.ctx = context.Background()
	if snapshot.ActiveID != "" {
		doc := nativeeditor.New(source)
		doc.SetEditorTokens(w.editorTokens.Get)
		w.documents[snapshot.ActiveID] = &openDocument{source: doc, published: doc.Version(), tokensBound: true}
	}
	w.syncSignals()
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
	w.resetDialog()
	switch kind {
	case "unsaved_single":
		w.showDialog(w.closeDecision(dialogCloseDocument, w.snapshot.Root, []string{doc.ID}, workspace.ClosePlan{Prompt: []workspace.DocumentInfo{doc}}), false)
	case "unsaved_multi":
		docs := w.snapshot.Documents
		if len(docs) < 2 {
			docs = append(append([]workspace.DocumentInfo(nil), docs...), workspace.DocumentInfo{ID: "untitled", Name: "Untitled 2"})
		}
		ids := infoIDs(docs)
		w.showDialog(w.closeDecision(dialogCloseWorkspace, w.snapshot.Root, ids, workspace.ClosePlan{Prompt: docs}), false)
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
	return w.activeDialog() != nil
}

func (w *Window) DrawDialog() {
	c := ui.Current()
	w.surface.attachContext(c)
	if surface, ok := w.surface.(*sceneSurface); ok && w.shell.state == nil {
		portrait.SetTheme(surface.space, surface.dark)
	}
	c.Post(w.runOnDraw)
	w.mountDialogLayer(c)
}

func (w *Window) DialogOpen() bool { return w.activeDialog() != nil }
