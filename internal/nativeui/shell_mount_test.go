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

func TestShellUnmountCancelsPostedCallbacks(t *testing.T) {
	model := Model{
		Workspace: workspace.WorkspaceSnapshot{
			Page: workspace.WindowPageWorkspace, Kind: "folder", Name: "Notes", Root: "/notes",
			ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md", ViewMode: "preview"}},
		},
	}

	t.Run("owner cleanup", func(t *testing.T) {
		shell := NewShell()
		state := NewShellState(model)
		mounted := ui.NewSignal(true)

		app := ui.NewTester(func() {
			ui.Show(mounted, func() {
				shell.Mount(state, Actions{}, Slots{})
			})
		}, 1280, 820)
		app.Frame()

		shell.OpenSettings("general")
		app.Frame()
		if got := shell.settingsPanel.Peek().phase; got != settingsOpen {
			t.Fatalf("settings phase before close = %s, want open", got)
		}

		ran := 0
		firstMount := shell.mount
		if !firstMount.post(func() { ran++ }) {
			t.Fatal("active mount refused posted callback")
		}
		shell.closeSettings()
		if got := shell.settingsPanel.Peek().phase; got != settingsReturning {
			t.Fatalf("settings phase after close = %s, want returning", got)
		}

		mounted.Set(false)
		if shell.mount != nil {
			t.Fatal("unmounting shell did not clear active mount")
		}
		if firstMount.post(func() { ran++ }) {
			t.Fatal("cancelled mount accepted a new callback")
		}

		app.Frame()
		if ran != 0 {
			t.Fatalf("callback posted before unmount ran %d times", ran)
		}
		if got := shell.settingsPanel.Peek().phase; got != settingsReturning {
			t.Fatalf("stale settings callback ran after unmount: phase = %s", got)
		}
		uitest.AssertReactiveClean(t, app)
	})

	t.Run("remount cancels prior mount callbacks", func(t *testing.T) {
		shell := NewShell()
		state := NewShellState(model)

		first := ui.NewTester(func() {
			shell.Mount(state, Actions{}, Slots{})
		}, 1280, 820)
		first.Frame()

		ran := 0
		firstMount := shell.mount
		if !firstMount.post(func() { ran++ }) {
			t.Fatal("first mount refused posted callback")
		}

		second := ui.NewTester(func() {
			shell.Mount(state, Actions{}, Slots{})
		}, 1280, 820)
		second.Frame()

		first.Frame()
		if ran != 0 {
			t.Fatalf("callback posted before remount ran %d times", ran)
		}
		uitest.AssertReactiveClean(t, first)
		uitest.AssertReactiveClean(t, second)
	})
}
