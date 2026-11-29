package nativeui

import (
	"fmt"
	"image"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const settingsPixelScale = 2

func TestSettingsContrastOnPaintedSurfaces(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
			t.Run(space.Name+"/"+string(appearance), func(t *testing.T) {
				model := Model{Appearance: appearance, Spaces: map[string]string{"": space.Name}}
				var shell Shell
				shell.OpenSettings("general")
				app := ui.NewTester(func(c *ui.Context) {
					shell.Draw(c, model, Actions{}, Slots{})
				}, 1280, 820)
				app.SetScale(settingsPixelScale)
				rest := app.Image()
				if active, dark := portrait.ActiveSpace(); active.Name != space.Name || dark != (appearance == portrait.Dark) {
					t.Fatalf("drew Settings in %s dark=%v, want %s %s", active.Name, dark, space.Name, appearance)
				}
				for _, category := range []string{"General", "Appearance", "Diagnostics"} {
					tab := settingsAccess(t, app, ui.RoleTab, category)
					ink, threshold := portrait.Colors.Ink2, 4.5
					if tab.Selected != (category == "General") {
						t.Fatalf("category %q has unexpected selection %v", category, tab.Selected)
					}
					if tab.Selected {
						ink, threshold = portrait.Colors.Ink, 7
					}
					assertSettingsNavInk(t, app, rest, tab, ink, threshold)
				}
				assertSettingsSearchInk(t, app, rest, "placeholder", portrait.Colors.Ink2, 4.5)

				hover := settingsAccess(t, app, ui.RoleTab, "Appearance")
				app.Move(hover.Bounds.X+hover.Bounds.W/2, hover.Bounds.Y+hover.Bounds.H/2)
				assertSettingsNavInk(t, app, app.Image(), hover, portrait.Colors.Ink, 7)

				app.Key(0, ui.KeySlash)
				app.Type("Line numbers")
				assertSettingsSearchInk(t, app, app.Image(), "query", portrait.Colors.Ink, 7)
			})
		}
	}
}

func TestSettingsInkRejectsWrongTextBesideAnUnchangedIcon(t *testing.T) {
	portrait.Use(portrait.DefaultSpace, false)
	ink, wrong := portrait.Colors.Ink, portrait.Colors.Ink3
	textInk := ink
	app := ui.NewTester(func(c *ui.Context) {
		row := ui.Row(c).Role(ui.RoleGroup).Label("Sample").Size(200, 32).AlignItems(ui.Center).Gap(portrait.Form.Gap)
		portrait.Materials.PaperCapsule.Apply(row)
		row.Children(func() {
			portrait.Glyph(c, portrait.IconGear, portrait.IconSizes.M, ink)
			portrait.Type.UI.Apply(ui.Text(c, "General")).TextColor(textInk)
		})
	}, 220, 50)
	app.SetScale(settingsPixelScale)
	app.Frame()
	surface := settingsAccess(t, app, ui.RoleGroup, "Sample").Bounds
	text := settingsTextBounds(t, app, "General")
	backdropX := text.X + text.W + 2
	if err := settingsInkError(app.Image(), text, surface, backdropX, ui.Rect{}, ink, 7); err != nil {
		t.Fatalf("correct text was rejected: %v", err)
	}
	textInk = wrong
	app.Frame()
	if err := settingsInkError(app.Image(), text, surface, backdropX, ui.Rect{}, ink, 7); err == nil {
		t.Fatal("the icon let incorrect text pass")
	}
}

func settingsAccess(t *testing.T, app *ui.Tester, role ui.Role, name string) ui.AccessInfo {
	t.Helper()
	node, ok := app.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %q (role %v)", name, role)
	}
	return node
}

func assertSettingsNavInk(t *testing.T, app *ui.Tester, img *image.RGBA, tab ui.AccessInfo, ink ui.Color, want float64) {
	t.Helper()
	text := settingsTextBounds(t, app, tab.Name)
	if tab.Selected {
		assertSettingsSurface(t, img, tab.Bounds, text.X+text.W+2, portrait.Materials.PaperCapsule.From)
	}
	if err := settingsInkError(img, text, tab.Bounds, text.X+text.W+2, ui.Rect{}, ink, want); err != nil {
		t.Errorf("navigation %s: %v", tab.Name, err)
	}
}

func settingsTextBounds(t *testing.T, app *ui.Tester, name string) ui.Rect {
	t.Helper()
	bounds, ok := app.FindText(name)
	if !ok {
		t.Fatalf("missing text node %q", name)
	}
	return bounds
}

func assertSettingsSearchInk(t *testing.T, app *ui.Tester, img *image.RGBA, state string, ink ui.Color, want float64) {
	t.Helper()
	surface := settingsAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
	text := settingsAccess(t, app, ui.RoleTextField, "Search settings").Bounds
	caret, _ := app.TextCaret()
	backdropX := text.X + text.W - 4
	text.W -= 6
	assertSettingsSurface(t, img, surface, backdropX, portrait.Colors.Paper)
	if err := settingsInkError(img, text, surface, backdropX, caret, ink, want); err != nil {
		t.Errorf("search %s: %v", state, err)
	}
}

func assertSettingsSurface(t *testing.T, img *image.RGBA, face ui.Rect, x float32, want ui.Color) {
	t.Helper()
	got := settingsPixel(img, int(settingsPixelScale*x), int(settingsPixelScale*(face.Y+face.H/2)))
	if !nearSettingsInk(got, want) {
		t.Errorf("painted face at x=%.1f in %v: got %v, want %v", x, face, got, want)
	}
}

func settingsInkError(img *image.RGBA, text, face ui.Rect, backdropX float32, caret ui.Rect, ink ui.Color, want float64) error {
	if text.W <= 0 || text.H <= 0 || text.X < face.X || text.X+text.W > face.X+face.W ||
		text.Y < face.Y || text.Y+text.H > face.Y+face.H ||
		backdropX < face.X+3 || backdropX >= face.X+face.W-3 {
		return fmt.Errorf("text %v or sample x=%.1f outside the interior of %v", text, backdropX, face)
	}
	best, expected := 0.0, 21.0
	matching, legible := 0, 0
	for y := int(settingsPixelScale * text.Y); y < int(settingsPixelScale*(text.Y+text.H)); y++ {
		background := settingsPixel(img, int(settingsPixelScale*backdropX), y)
		expected = min(expected, tokenContrast(ink, background))
		for x := int(settingsPixelScale * text.X); x < int(settingsPixelScale*(text.X+text.W)); x++ {
			dipX, dipY := float32(x)/settingsPixelScale, float32(y)/settingsPixelScale
			if caret.W > 0 && dipX >= caret.X-1 && dipX <= caret.X+caret.W+1 && dipY >= caret.Y-1 && dipY <= caret.Y+caret.H+1 {
				continue
			}
			pixel := settingsPixel(img, x, y)
			if !nearSettingsInk(pixel, ink) {
				continue
			}
			matching++
			ratio := tokenContrast(pixel, background)
			best = max(best, ratio)
			if ratio >= want {
				legible++
			}
		}
	}
	const minGlyphPixels = 8
	if expected < want || legible < minGlyphPixels {
		return fmt.Errorf("%d glyph pixels near %v, %d at target (need %d); ink contrast %.2f, painted contrast up to %.2f, want at least %.1f", matching, ink, legible, minGlyphPixels, expected, best, want)
	}
	return nil
}

func settingsPixel(img *image.RGBA, x, y int) ui.Color {
	p := img.RGBAAt(x, y)
	return ui.RGB(p.R, p.G, p.B)
}

func nearSettingsInk(a, b ui.Color) bool {
	near := func(a, b uint8) bool { return int(max(a, b))-int(min(a, b)) <= 5 }
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
