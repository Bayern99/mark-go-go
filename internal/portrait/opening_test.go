package portrait_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestOpeningImageKeepsItsThemeWhenTheActiveSpaceChanges(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	original := portrait.DefaultSpace
	recolored := original
	recolored.Light.From = ui.Hex("#2038C0")
	const width, height = 220, 120
	bitmap := image.NewRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(bitmap, bitmap.Bounds(), image.NewUniform(color.RGBA{R: 156, G: 173, B: 123, A: 255}), image.Point{}, draw.Src)
	plate := ui.NewBitmap(bitmap)
	portrait.Use(original, false)
	opening := portrait.NewOpeningImage(plate)
	paint := func() *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, box ui.Rect) { opening.Paint(p, box, 125) })
		}, width, height)
	}
	app := paint()
	sample := func() color.RGBA { return app.Image().RGBAAt(52, 62) }
	start := sample()
	portrait.Use(recolored, false)
	app.Frame()
	if got := sample(); got != start {
		t.Fatalf("changing the active space recolored existing artwork from %v to %v", start, got)
	}
	opening = portrait.NewOpeningImage(plate)
	app.Frame()
	if got := sample(); got == start {
		t.Fatalf("artwork for the recolored space retained the old blend %v", start)
	}
	portrait.Use(original, false)
	opening = portrait.NewOpeningImage(plate)
	app.Frame()
	if got := sample(); got != start {
		t.Fatalf("restoring the original space painted %v, want %v", got, start)
	}
}
