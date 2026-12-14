package portrait_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestOpeningImageKeepsItsThemeWhenTheActiveSpaceChanges(t *testing.T) {
	original := portrait.DefaultSpace
	recolored := original
	recolored.Light.From = s.Hex("#2038C0")
	const width, height = 220, 120
	bitmap := image.NewRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(bitmap, bitmap.Bounds(), image.NewUniform(color.RGBA{R: 156, G: 173, B: 123, A: 255}), image.Point{}, draw.Src)
	plate := ui.NewBitmap(bitmap)

	spaceSig := ui.NewSignal(original)
	openingSig := ui.NewSignal(portrait.NewOpeningImage(portrait.Resolve(original, false), plate))
	app := ui.NewTester(func() {
		portrait.ApplyWindowTheme(spaceSig.Get, func() portrait.Appearance { return portrait.Light })
		var cur portrait.OpeningImage
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		ui.Effect(func() {
			cur = openingSig.Get()
			box.Repaint()
		})
		box.Draw(func(p *ui.Painter, rect ui.Rect) {
			cur.Paint(p, rect, 125)
		})
	}, width, height)
	app.Frame()
	sample := func() color.RGBA { return app.Image().RGBAAt(52, 62) }
	start := sample()

	spaceSig.Set(recolored)
	app.Frame()
	if got := sample(); got != start {
		t.Fatalf("changing the active space recolored existing artwork from %v to %v", start, got)
	}

	openingSig.Set(portrait.NewOpeningImage(portrait.Resolve(recolored, false), plate))
	app.Frame()
	if got := sample(); got == start {
		t.Fatalf("artwork for the recolored space retained the old blend %v", start)
	}

	spaceSig.Set(original)
	openingSig.Set(portrait.NewOpeningImage(portrait.Resolve(original, false), plate))
	app.Frame()
	if got := sample(); got != start {
		t.Fatalf("restoring the original space painted %v, want %v", got, start)
	}
	uitest.AssertReactiveClean(t, app)
}
