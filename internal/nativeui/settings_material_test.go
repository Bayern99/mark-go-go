package nativeui_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestSettingsMaterialSampleGroupsCastAShortShadow(t *testing.T) {
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		for _, page := range []struct{ name, lastRow string }{
			{"general", "Default view"},
			{"plugins", "Git Checkpoints"},
		} {
			t.Run(string(appearance)+"/"+page.name, func(t *testing.T) {
				model := libraryModel()
				model.Appearance = appearance
				shell := nativeui.NewShell()
				shell.OpenSettings(page.name)
				app := ui.NewTester(func() {
					shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
				}, 1280, 820)
				app.SetScale(2)
				app.Advance(time.Second)
				row, ok := app.AccessByRole(ui.RoleGroup, page.lastRow)
				if !ok {
					t.Fatalf("missing settings row %q", page.lastRow)
				}
				img := app.Image()
				x := int(2 * (row.Bounds.X + row.Bounds.W/2))
				bottom := int(2 * (row.Bounds.Y + row.Bounds.H))
				luma := func(y int) int {
					p := img.RGBAAt(x, y)
					return int(p.R) + int(p.G) + int(p.B)
				}
				if near, far := luma(bottom+4), luma(bottom+24); near >= far-6 {
					t.Errorf("the surface did not cast a visible short shadow: near %d, far %d", near, far)
				}
				uitest.AssertReactiveClean(t, app)
			})
		}
	}
}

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
