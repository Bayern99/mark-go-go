package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestToastActionIsAboveDrawerAndPopover(t *testing.T) {
	shell := NewShell()
	model := Model{Git: true, Workspace: workspace.WorkspaceSnapshot{
		ActiveID:  "a",
		Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md", ViewMode: "preview"}},
	}}
	notify := ui.NewSignal[*portrait.ToastSpec](nil)
	app := ui.NewTester(func() {
		ui.Watch(notify.Get, func(spec, _ *portrait.ToastSpec) {
			if spec != nil {
				portrait.Notify(*spec)
			}
		})
		shell.MountModel(model, Actions{}, Slots{Checkpoints: func() {
			ui.Text("Checkpoint history").Style(s.Padding(8))
		}})
	}, 480, 360)
	shell.showDrawer(drawerNavigation)
	shell.setCheckpoints(true)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleDialog, "Navigation"); !ok {
		t.Fatal("navigation drawer is not open")
	}
	if !app.HasText("Checkpoint history") {
		t.Fatal("checkpoint popover is not open")
	}
	called := 0
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	notify.Set(&portrait.ToastSpec{
		ID: "restore:a", Tone: tok.Tones.Success, Title: "Restored", Action: "Undo", Timeout: -1,
		OnAction: func(bool) { called++ },
	})
	app.Frame()
	app.Advance(portrait.Motion.Enter)
	if err := app.Click("Undo"); err != nil {
		t.Fatalf("toast action was not clickable above drawer and popover: %v", err)
	}
	if called != 1 {
		t.Fatalf("toast action called %d times, want once", called)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAllSevenAlertsUseWarningForDiskState(t *testing.T) {
	const conflict = "The file changed on disk."
	const deleted = "The file was deleted on disk. Edits are still available in this window."
	shell := NewShell()
	model := Model{
		Message: "Window action failed",
		Workspace: workspace.WorkspaceSnapshot{
			Kind: "folder", Root: "/notes", Name: "Notes", ActiveID: "a", RestoreError: "Session restore failed",
			Documents: []workspace.DocumentInfo{{
				ID: "a", Name: "Paper.md", Path: "/notes/Paper.md", ViewMode: "preview",
				ActionError: "Document action failed", RestoreError: "Document restore failed", Conflict: true, Deleted: true,
			}},
		},
		Navigation: workspace.NavSnapshot{Error: "Index failed"},
	}
	app := ui.NewTester(func() { shell.MountModel(model, Actions{}, Slots{}) }, 1280, 820)
	app.Frame()
	alerts := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleAlert {
			alerts++
		}
	}
	if alerts != 7 {
		t.Fatalf("found %d alerts, want all seven banner replacements", alerts)
	}
	warning, ok := app.AccessByRole(ui.RoleAlert, conflict)
	if !ok {
		t.Fatal("disk-conflict alert is missing")
	}
	if _, ok := app.AccessByRole(ui.RoleAlert, deleted); !ok {
		t.Fatal("disk-deletion alert is missing")
	}
	danger, ok := app.AccessByRole(ui.RoleAlert, "Document action failed")
	if !ok {
		t.Fatal("action-error alert is missing")
	}
	img := app.Image()
	warningBorder := img.RGBAAt(int(warning.Bounds.X+warning.Bounds.W/2), int(warning.Bounds.Y))
	dangerBorder := img.RGBAAt(int(danger.Bounds.X+danger.Bounds.W/2), int(danger.Bounds.Y))
	if warningBorder == dangerBorder {
		t.Fatal("disk warning and true error still use the same tone")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestGenerationAndCopyFeedback(t *testing.T) {
	shell := NewShell()
	model := Model{Workspace: workspace.WorkspaceSnapshot{
		ActiveID:  "a",
		Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md", ViewMode: "preview", Generating: true}},
	}}
	state := NewShellState(model)
	text := ui.NewSignal("selected")
	notify := ui.NewSignal[*portrait.ToastSpec](nil)
	app := ui.NewTester(func() {
		ui.Watch(notify.Get, func(spec, _ *portrait.ToastSpec) {
			if spec != nil {
				portrait.Notify(*spec)
			}
		})
		shell.Mount(state, Actions{}, Slots{Document: func() {
			ui.TextInputBase(text).Label("Document source").AutoFocus()
		}})
	}, 1280, 820)
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	notify.Set(&portrait.ToastSpec{ID: "generation:a", Tone: tok.Tones.Info, Title: "Generating…", Timeout: -1})
	app.Frame()
	if !app.HasText("Generating…") {
		t.Fatal("generation did not show its persistent progress toast")
	}
	model.Workspace.Documents[0].Generating = false
	state.Apply(model)
	app.Frame()
	if app.HasText("Generated") {
		t.Fatalf("clearing Generating blindly reported Generated: %q", app.Texts())
	}
	notify.Set(&portrait.ToastSpec{ID: "generation:a", Tone: tok.Tones.Danger, Title: "Generation failed"})
	app.Frame()
	if app.HasText("Generating…") || !app.HasText("Generation failed") {
		t.Fatalf("generation toast did not update in place on failure: %q", app.Texts())
	}
	if err := app.Click("Document source"); err != nil {
		t.Fatal(err)
	}
	app.Command("copy")
	app.Frame()
	app.Advance(portrait.Motion.Enter)
	if app.HasText("Copied") {
		t.Fatal("copy command with no selection fabricated Copied toast")
	}
	uitest.AssertReactiveClean(t, app)
}
