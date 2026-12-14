package nativeui

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

var errHostUnbound = errors.New("window host unbound")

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

func newTestWindow() *Window {
	return newWindow(noopWindowHost{}, &headlessWindowSurface{})
}

func TestNewWindowRequiresExplicitHostAndSurface(t *testing.T) {
	for _, tc := range []struct {
		name    string
		host    windowHost
		surface windowSurface
	}{
		{name: "nil host", surface: &headlessWindowSurface{}},
		{name: "nil surface", host: noopWindowHost{}},
		{name: "both nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("newWindow(%v, %v) did not panic", tc.host, tc.surface)
				}
			}()
			newWindow(tc.host, tc.surface)
		})
	}
}
