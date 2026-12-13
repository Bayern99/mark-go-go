package nativeui

import (
	"fmt"
	"image"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const settingsPixelScale = 2

func applyTestTheme(space portrait.Space, appearance portrait.Appearance) {
	spaceSig, appearanceSig := ui.NewSignal(space), ui.NewSignal(appearance)
	portrait.ApplyWindowTheme(spaceSig.Get, appearanceSig.Get)
}

func TestSettingsInkRejectsWrongTextBesideAnUnchangedIcon(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	ink, wrong := tok.Colors.Ink, tok.Colors.Ink3
	textInk := ui.NewSignal(ink)
	app := ui.NewTester(func() {
		applyTestTheme(portrait.DefaultSpace, portrait.Light)
		row := ui.Row().Role(ui.RoleGroup).Label("Sample").Style(s.Width(200), s.Height(32), s.Align(s.Center), s.Gap(portrait.Form.Gap))
		tok.Materials.PaperCapsule.Apply(row)
		row.Children(func() {
			portrait.Glyph(portrait.IconGear, portrait.IconSizes.M, ink)
			portrait.Type.UI.Apply(ui.Text("General")).Style(s.TextColor(textInk.Get))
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
	textInk.Set(wrong)
	app.Frame()
	if err := settingsInkError(app.Image(), text, surface, backdropX, ui.Rect{}, ink, 7); err == nil {
		t.Fatal("the icon let incorrect text pass")
	}
	uitest.AssertReactiveClean(t, app)
}

func settingsAccess(t *testing.T, app *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	node, ok := app.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %q (role %v)", name, role)
	}
	return node
}

func settingsTextBounds(t *testing.T, app *ui.Tester, name string) ui.Rect {
	t.Helper()
	bounds, ok := app.FindText(name)
	if !ok {
		t.Fatalf("missing text node %q", name)
	}
	return bounds
}

func settingsInkError(img *image.RGBA, text, face ui.Rect, backdropX float32, caret ui.Rect, ink s.Color, want float64) error {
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

func settingsPixel(img *image.RGBA, x, y int) s.Color {
	p := img.RGBAAt(x, y)
	return s.RGB(p.R, p.G, p.B)
}

func nearSettingsInk(a, b s.Color) bool {
	near := func(a, b uint8) bool { return int(max(a, b))-int(min(a, b)) <= 5 }
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}
