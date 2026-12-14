package nativeui

import (
	"context"
	"errors"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var errHostUnbound = errors.New("window host unbound")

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

type noopWindowHost struct {
	folders []workspace.NavEntry
}

func (noopWindowHost) Snapshot(context.Context) (workspace.WorkspaceSnapshot, error) {
	return workspace.WorkspaceSnapshot{}, errHostUnbound
}
func (noopWindowHost) NavSnapshot(context.Context) (workspace.NavSnapshot, error) {
	return workspace.NavSnapshot{}, nil
}
func (noopWindowHost) SetFilter(context.Context, string) (workspace.NavSearchResult, error) {
	return workspace.NavSearchResult{}, nil
}
func (noopWindowHost) RecentWorkspaces(context.Context) ([]workspace.RecentWorkspace, error) {
	return nil, nil
}
func (noopWindowHost) Load(context.Context, string) (workspace.Snapshot, error) {
	return workspace.Snapshot{}, errHostUnbound
}
func (noopWindowHost) SetDocumentScrollY(string, float32)                   {}
func (noopWindowHost) Update(context.Context, string, string) error         { return nil }
func (noopWindowHost) FlushQuit(context.Context, string, string, int) error { return nil }
func (noopWindowHost) PrepareQuit(context.Context, int, string) error       { return nil }
func (noopWindowHost) Save(context.Context, string) error                   { return nil }
func (noopWindowHost) SaveAs(context.Context, string) error                 { return nil }
func (noopWindowHost) SaveAnyway(context.Context, string) error             { return nil }
func (noopWindowHost) Duplicate(context.Context, string) (workspace.DocumentInfo, error) {
	return workspace.DocumentInfo{}, nil
}
func (noopWindowHost) ShowHome(context.Context) error              { return nil }
func (noopWindowHost) Resume(context.Context) error                { return nil }
func (noopWindowHost) OpenWorkspace(context.Context, string) error { return nil }
func (noopWindowHost) Open(context.Context, string) (workspace.DocumentInfo, error) {
	return workspace.DocumentInfo{}, nil
}
func (noopWindowHost) OpenFiles(context.Context) error                 { return nil }
func (noopWindowHost) RevealDocument(string, int) error                { return nil }
func (noopWindowHost) RevealPath(context.Context, string) error        { return nil }
func (noopWindowHost) Activate(context.Context, string) error          { return nil }
func (noopWindowHost) ActivateWorkspace(context.Context, string) error { return nil }
func (noopWindowHost) PickFolder(context.Context) (string, error) {
	return "", nil
}
func (noopWindowHost) New(context.Context) (workspace.DocumentInfo, error) {
	return workspace.DocumentInfo{}, nil
}
func (noopWindowHost) ToggleFolder(context.Context, string) error        { return nil }
func (noopWindowHost) SetViewMode(context.Context, string, string) error { return nil }
func (noopWindowHost) ClosePreflight(context.Context, []string) (workspace.ClosePlan, error) {
	return workspace.ClosePlan{}, nil
}
func (noopWindowHost) CloseTargetIDs(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (noopWindowHost) ResolveClose(context.Context, workspace.CloseSelection) ([]workspace.DocumentInfo, error) {
	return nil, nil
}
func (noopWindowHost) CommitClose(context.Context, workspace.CloseSelection) error { return nil }
func (noopWindowHost) RestoreDirty(context.Context, []string)                      {}
func (noopWindowHost) CloseDocument(context.Context, string) (workspace.CloseResult, error) {
	return workspace.CloseResult{}, nil
}
func (noopWindowHost) CloseWorkspace(context.Context) (workspace.CloseResult, error) {
	return workspace.CloseResult{}, nil
}
func (noopWindowHost) CloseWorkspaceRootIDs(context.Context, string, []string) (workspace.CloseResult, error) {
	return workspace.CloseResult{}, nil
}
func (h noopWindowHost) Folders(context.Context) ([]workspace.NavEntry, error) {
	return h.folders, nil
}
func (noopWindowHost) MoveToFolder(context.Context, string, string, bool) error { return nil }
func (noopWindowHost) RenameTo(context.Context, string, string) error           { return nil }
func (noopWindowHost) Revert(context.Context, string) error                     { return nil }
func (noopWindowHost) ChooseFolder(context.Context) (string, error)             { return "", nil }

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
	applySceneTheme(bool, bool, portrait.Space, bool)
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
func (s *nativeWindowSurface) persistVisualPrefs() bool                         { return true }
func (s *nativeWindowSurface) applySceneTheme(bool, bool, portrait.Space, bool) {}

type headlessWindowSurface struct {
	uiCtx    *ui.Context
	drawMu   sync.Mutex
	onDraw   []func()
	noticeMu sync.Mutex
	notices  []toastNotice
}

func (s *headlessWindowSurface) attachContext(c *ui.Context)         { s.uiCtx = c }
func (s *headlessWindowSurface) isCurrentContext(c *ui.Context) bool { return s.uiCtx == c }
func (s *headlessWindowSurface) contentWidth() (float32, bool) {
	if s.uiCtx == nil {
		return 0, false
	}
	return s.uiCtx.Size().Peek().Width, true
}
func (s *headlessWindowSurface) isFocused() bool            { return false }
func (s *headlessWindowSurface) canEditContent(string) bool { return false }
func (s *headlessWindowSurface) editContent(string)         {}
func (s *headlessWindowSurface) dispatch(fn func()) {
	if s.uiCtx != nil {
		s.uiCtx.Post(fn)
		return
	}
	s.drawMu.Lock()
	s.onDraw = append(s.onDraw, fn)
	s.drawMu.Unlock()
}
func (s *headlessWindowSurface) drainPending() {
	s.drawMu.Lock()
	fns := s.onDraw
	s.onDraw = nil
	s.drawMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}
func (s *headlessWindowSurface) dispatchNotice(notice toastNotice, show func(toastNotice)) {
	if s.uiCtx != nil {
		s.uiCtx.Post(func() { show(notice) })
		return
	}
	s.noticeMu.Lock()
	s.notices = append(s.notices, notice)
	s.noticeMu.Unlock()
}
func (s *headlessWindowSurface) drainNotices(show func(toastNotice)) {
	s.noticeMu.Lock()
	notices := s.notices
	s.notices = nil
	s.noticeMu.Unlock()
	for _, notice := range notices {
		show(notice)
	}
}
func (s *headlessWindowSurface) postUI(fn func()) bool {
	if s.uiCtx == nil {
		return false
	}
	s.uiCtx.Post(fn)
	return true
}
func (s *headlessWindowSurface) postOrUpdate(fn func()) bool {
	return s.postUI(fn)
}
func (s *headlessWindowSurface) keyboardInput() bool {
	return s.uiCtx != nil && s.uiCtx.KeyboardInput()
}
func (s *headlessWindowSurface) tones() portrait.ToneScale {
	if s.uiCtx != nil {
		return tokensPeek(s.uiCtx).Tones
	}
	return portrait.Resolve(portrait.DefaultSpace, false).Tones
}
func (s *headlessWindowSurface) persistVisualPrefs() bool { return false }
func (s *headlessWindowSurface) applySceneTheme(themeSet, hasShell bool, space portrait.Space, dark bool) {
	if themeSet && !hasShell {
		portrait.SetTheme(space, dark)
	}
}
