package nativeui_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestDiagnosticsCopiesTheReportForABugReport(t *testing.T) {
	shell := nativeui.NewShell()
	shell.OpenSettings("diagnostics")
	reads := 0
	nativeui.DiagnosticsReport = func() string {
		reads++
		return "{\n  \"source\": \"app\",\n  \"dependencies\": []\n}\n"
	}
	t.Cleanup(func() { nativeui.DiagnosticsReport = nil })
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()

	button := mustAccess(t, app, ui.RoleButton, "Copy diagnostics")
	app.ClickAt(ui.Point{X: button.Bounds.X + button.Bounds.W/2, Y: button.Bounds.Y + button.Bounds.H/2})
	app.Frame()

	if reads != 1 {
		t.Fatalf("the report was read %d times, want 1", reads)
	}
	copied := app.Clipboard()
	if !strings.Contains(copied, `"source": "app"`) || !strings.Contains(copied, `"dependencies"`) {
		t.Fatalf("clipboard = %q", copied)
	}
	if _, ok := app.AccessNamed("Copied diagnostics"); !ok {
		t.Fatalf("no confirmation toast: %v", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestDiagnosticsCopyDoesNothingWithoutAProvider(t *testing.T) {
	shell := nativeui.NewShell()
	shell.OpenSettings("diagnostics")
	nativeui.DiagnosticsReport = nil
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	app.SetClipboard("keep me")

	button := mustAccess(t, app, ui.RoleButton, "Copy diagnostics")
	app.ClickAt(ui.Point{X: button.Bounds.X + button.Bounds.W/2, Y: button.Bounds.Y + button.Bounds.H/2})
	app.Frame()
	if got := app.Clipboard(); got != "keep me" {
		t.Fatalf("clipboard = %q, want the previous contents", got)
	}
	uitest.AssertReactiveClean(t, app)
}
