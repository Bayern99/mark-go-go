package nativeui_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestPluginCardsHaveRoomToReadAsSeparateGroups(t *testing.T) {
	shell := nativeui.NewShell()
	shell.OpenSettings("plugins")
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	first := mustAccess(t, app, ui.RoleGroup, "Feynman Research").Bounds
	second := mustAccess(t, app, ui.RoleGroup, "GenUI").Bounds
	third := mustAccess(t, app, ui.RoleGroup, "Git Checkpoints").Bounds
	for _, gap := range []float32{second.Y - (first.Y + first.H), third.Y - (second.Y + second.H)} {
		if gap < 32 || gap > 36 {
			t.Errorf("plugin card gap = %v points, want 32–36", gap)
		}
	}
	uitest.AssertReactiveClean(t, app)
}
