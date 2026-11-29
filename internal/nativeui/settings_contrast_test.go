package nativeui

import (
	"image"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestSettingsContrastOnPaintedSurfaces(t *testing.T) {
	for _, space := range portrait.Spaces {
		for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
			t.Run(space.Name+"/"+string(appearance), func(t *testing.T) {
				shell, model, app := newSceneryApp(t, space.Name, ui.Preferences{})
				model.Appearance = appearance
				app.SetScale(2)
				shell.OpenSettings("general")
				app.Frame()
				for _, category := range []string{"General", "Appearance", "Diagnostics"} {
					tab, ok := app.AccessByRole(ui.RoleTab, category)
					if !ok {
						t.Fatalf("missing navigation category %q", category)
					}
					ink, threshold := portrait.Colors.Ink2, 4.5
					if tab.Selected != (category == "General") {
						t.Fatalf("category %q has unexpected selection %v", category, tab.Selected)
					}
					if tab.Selected {
						ink, threshold = portrait.Colors.Ink, 7
					}
					assertSettingsInk(t, app.Image(), category, tab.Bounds, ink, threshold)
				}
				hover, _ := app.AccessByRole(ui.RoleTab, "Appearance")
				app.Move(hover.Bounds.X+hover.Bounds.W/2, hover.Bounds.Y+hover.Bounds.H/2)
				assertSettingsInk(t, app.Image(), "hovered category", hover.Bounds, portrait.Colors.Ink, 7)

				search, ok := app.AccessByRole(ui.RoleTextField, "Search settings")
				if !ok {
					t.Fatal("missing Settings search")
				}
				assertSettingsInk(t, app.Image(), "search placeholder", search.Bounds, portrait.Colors.Ink2, 4.5)
				app.Key(0, ui.KeySlash)
				app.Type("Line numbers")
				assertSettingsInk(t, app.Image(), "search query", search.Bounds, portrait.Colors.Ink, 7)
			})
		}
	}
}

func assertSettingsInk(t *testing.T, img *image.RGBA, label string, bounds ui.Rect, ink ui.Color, want float64) {
	t.Helper()
	foreground := func(x, y int) ui.Color {
		p := img.RGBAAt(x, y)
		return ui.RGB(p.R, p.G, p.B)
	}
	best, lowest := 0.0, 21.0
	right := int(2 * (bounds.X + bounds.W - 12))
	for y := int(2 * (bounds.Y + 3)); y < int(2*(bounds.Y+bounds.H-3)); y++ {
		background := foreground(right, y)
		lowest = min(lowest, tokenContrast(ink, background))
		for x := int(2 * bounds.X); x < right; x++ {
			best = max(best, tokenContrast(foreground(x, y), background))
		}
	}
	if lowest < want || best < want {
		t.Errorf("%s contrast on the rendered background: ink %.2f, painted %.2f, want at least %.1f", label, lowest, best, want)
	}
}
