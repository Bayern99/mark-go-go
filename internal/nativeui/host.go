package nativeui

import (
	"context"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type windowHost interface {
	Snapshot(context.Context) (workspace.WorkspaceSnapshot, error)
	NavSnapshot(context.Context) (workspace.NavSnapshot, error)
	SetFilter(context.Context, string) (workspace.NavSearchResult, error)
	RecentWorkspaces(context.Context) ([]workspace.RecentWorkspace, error)
	Load(context.Context, string) (workspace.Snapshot, error)
	SetDocumentScrollY(string, float32)
	Update(context.Context, string, string) error
	FlushQuit(context.Context, string, string, int) error
	PrepareQuit(context.Context, int, string) error
	Save(context.Context, string) error
	SaveAs(context.Context, string) error
	SaveAnyway(context.Context, string) error
	Duplicate(context.Context, string) (workspace.DocumentInfo, error)
	ShowHome(context.Context) error
	Resume(context.Context) error
	OpenWorkspace(context.Context, string) error
	Open(context.Context, string) (workspace.DocumentInfo, error)
	OpenFiles(context.Context) error
	RevealDocument(string, int) error
	RevealPath(context.Context, string) error
	Activate(context.Context, string) error
	ActivateWorkspace(context.Context, string) error
	PickFolder(context.Context) (string, error)
	New(context.Context) (workspace.DocumentInfo, error)
	ToggleFolder(context.Context, string) error
	SetViewMode(context.Context, string, string) error
	ClosePreflight(context.Context, []string) (workspace.ClosePlan, error)
	CloseTargetIDs(context.Context, string, string) ([]string, error)
	ResolveClose(context.Context, workspace.CloseSelection) ([]workspace.DocumentInfo, error)
	CommitClose(context.Context, workspace.CloseSelection) error
	RestoreDirty(context.Context, []string)
	CloseDocument(context.Context, string) (workspace.CloseResult, error)
	CloseWorkspace(context.Context) (workspace.CloseResult, error)
	CloseWorkspaceRootIDs(context.Context, string, []string) (workspace.CloseResult, error)
	Folders(context.Context) ([]workspace.NavEntry, error)
	MoveToFolder(context.Context, string, string, bool) error
	RenameTo(context.Context, string, string) error
	Revert(context.Context, string) error
	ChooseFolder(context.Context) (string, error)
}

var _ windowHost = (*workspace.Service)(nil)

type windowSurface interface {
	attachContext(*ui.Context)
	isCurrentContext(*ui.Context) bool
	contentWidth() (float32, bool)
	isFocused() bool
	canEditContent(string) bool
	editContent(string)
	dispatch(func())
	drainPending()
	dispatchNotice(toastNotice, func(toastNotice))
	drainNotices(func(toastNotice))
	postUI(func()) bool
	postOrUpdate(func()) bool
	keyboardInput() bool
	tones() portrait.ToneScale
	persistVisualPrefs() bool
}

type nativeWindowSurface struct {
	win   *mygo.Window
	uiCtx *ui.Context
}

func (s *nativeWindowSurface) attachContext(c *ui.Context)         { s.uiCtx = c }
func (s *nativeWindowSurface) isCurrentContext(c *ui.Context) bool { return s.uiCtx == c }
func (s *nativeWindowSurface) contentWidth() (float32, bool) {
	ww, _ := s.win.ContentSize()
	return float32(ww), true
}
func (s *nativeWindowSurface) isFocused() bool                { return s.win.IsFocused() }
func (s *nativeWindowSurface) canEditContent(cmd string) bool { return s.win.CanEditContent(cmd) }
func (s *nativeWindowSurface) editContent(cmd string)         { s.win.EditContent(cmd) }
func (s *nativeWindowSurface) dispatch(fn func())             { s.win.Update(fn) }
func (s *nativeWindowSurface) drainPending()                  {}
func (s *nativeWindowSurface) dispatchNotice(notice toastNotice, show func(toastNotice)) {
	s.win.Update(func() { show(notice) })
}
func (s *nativeWindowSurface) drainNotices(func(toastNotice)) {}
func (s *nativeWindowSurface) postUI(fn func()) bool {
	if s.uiCtx == nil {
		return false
	}
	s.uiCtx.Post(fn)
	return true
}
func (s *nativeWindowSurface) postOrUpdate(fn func()) bool {
	s.win.Update(fn)
	return true
}
func (s *nativeWindowSurface) keyboardInput() bool {
	return s.uiCtx != nil && s.uiCtx.KeyboardInput()
}
func (s *nativeWindowSurface) tones() portrait.ToneScale {
	if s.uiCtx != nil {
		return tokensPeek(s.uiCtx).Tones
	}
	return portrait.Resolve(portrait.DefaultSpace, false).Tones
}
func (s *nativeWindowSurface) persistVisualPrefs() bool { return true }
