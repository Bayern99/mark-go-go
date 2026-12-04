package nativeui_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/egoist/mygo/ui"
)

func TestDiagnosticsCopiesTheReportForABugReport(t *testing.T) {
	var shell nativeui.Shell
	shell.OpenSettings("diagnostics")
	reads := 0
	nativeui.DiagnosticsReport = func() string {
		reads++
		return "{\n  \"source\": \"app\",\n  \"dependencies\": []\n}\n"
	}
	t.Cleanup(func() { nativeui.DiagnosticsReport = nil })
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()

	button := mustAccess(t, app, ui.RoleButton, "Copy diagnostics")
	app.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
	app.Frame()

	if reads != 1 {
		t.Fatalf("the report was read %d times, want 1", reads)
	}
	copied := app.Clipboard()
	if !strings.Contains(copied, `"source": "app"`) || !strings.Contains(copied, `"dependencies"`) {
		t.Fatalf("clipboard = %q", copied)
	}
	if _, ok := app.Access("Copied diagnostics"); !ok {
		t.Fatalf("no confirmation toast: %v", app.Texts())
	}
}

func TestDiagnosticsCopyDoesNothingWithoutAProvider(t *testing.T) {
	var shell nativeui.Shell
	shell.OpenSettings("diagnostics")
	nativeui.DiagnosticsReport = nil
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	app.SetClipboard("keep me")

	button := mustAccess(t, app, ui.RoleButton, "Copy diagnostics")
	app.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
	app.Frame()
	if got := app.Clipboard(); got != "keep me" {
		t.Fatalf("clipboard = %q, want the previous contents", got)
	}
}
