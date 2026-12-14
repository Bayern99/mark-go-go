package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestShellRemountDisposesPreviousMountWatches(t *testing.T) {
	shell := NewShell()
	model := Model{
		Workspace: workspace.WorkspaceSnapshot{
			Page: workspace.WindowPageWorkspace, Kind: "folder", Name: "Notes", Root: "/notes",
			ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md", ViewMode: "preview"}},
		},
	}
	state := NewShellState(model)

	first := ui.NewTester(func() {
		shell.Mount(state, Actions{}, Slots{})
	}, 1280, 820)
	first.Frame()
	if !shell.sidebarDocked.Peek() {
		t.Fatal("first wide mount did not dock sidebar")
	}

	second := ui.NewTester(func() {
		shell.Mount(state, Actions{}, Slots{})
	}, 640, 820)
	second.Frame()
	if shell.sidebarDocked.Peek() {
		t.Fatal("second narrow mount kept sidebar docked")
	}

	first.Resize(1400, 820)
	first.Frame()
	if shell.sidebarDocked.Peek() {
		t.Fatal("disposed first mount resized shell back to docked sidebar")
	}
	if shell.leftAnimCmd.Peek().value != 0 {
		t.Fatalf("disposed first mount sent leftAnimCmd = %+v", shell.leftAnimCmd.Peek())
	}

	uitest.AssertReactiveClean(t, first)
	uitest.AssertReactiveClean(t, second)
}
