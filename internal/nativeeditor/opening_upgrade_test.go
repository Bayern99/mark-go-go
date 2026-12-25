package nativeeditor_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func solidPlate(w, h int, c color.RGBA) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

func TestOpeningImageUpgradeRepaintsWithoutInput(t *testing.T) {
	source := "# Title\n\nBody.\n"
	doc := nativeeditor.New(source)
	thumb := solidPlate(64, 36, color.RGBA{R: 30, G: 160, B: 40, A: 255})
	full := solidPlate(256, 144, color.RGBA{R: 200, G: 30, B: 160, A: 255})
	doc.SetOpeningImage(true, thumb)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 360)
	app.Frame()
	app.Frame()
	before := app.Image().RGBAAt(700, 75)
	doc.SetOpeningImage(true, full)
	app.Frame()
	if got := app.Image().RGBAAt(700, 75); got == before {
		t.Fatalf("replacing the opening image kept the old pixels %v", got)
	}
}

func stripedPlate(w, h, period int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(40)
			if (x/period)%2 == 0 {
				v = 220
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func boxDownsample(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	for y := range h {
		for x := range w {
			x0, x1 := x*sw/w, max(x*sw/w+1, (x+1)*sw/w)
			y0, y1 := y*sh/h, max(y*sh/h+1, (y+1)*sh/h)
			var sum, n int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					sum += int(src.RGBAAt(sx, sy).R)
					n++
				}
			}
			v := uint8(sum / n)
			dst.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return dst
}

func horizontalDetail(img *image.RGBA, area image.Rectangle) float64 {
	var sum float64
	var n int
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x+1 < area.Max.X; x++ {
			a, b := int(img.RGBAAt(x, y).R), int(img.RGBAAt(x+1, y).R)
			sum += float64(max(a-b, b-a))
			n++
		}
	}
	return sum / float64(n)
}

func TestOpeningFullImageKeepsDetailThatTheThumbnailLoses(t *testing.T) {
	const width, height = 1019, 380
	source := "# T\n\nBody.\n"
	full := stripedPlate(1672, 941, 2)
	plates := map[string]*ui.Bitmap{
		"thumbnail": ui.NewBitmap(boxDownsample(full, 640, 360)),
		"full":      ui.NewBitmap(full),
	}
	for _, scale := range []float32{1, 2} {
		detail := map[string]float64{}
		for name, plate := range plates {
			doc := nativeeditor.New(source)
			doc.SetOpeningImage(true, plate)
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, width, height)
			app.SetScale(scale)
			app.Frame()
			app.Frame()
			title := previewRectBefore(t, doc, source, "T")
			k := float64(scale)
			area := image.Rect(int(0.70*width*k), int((float64(title.Y)+50)*k), int(0.95*width*k), int((float64(title.Y)+75)*k))
			img := app.Image()
			if img.Bounds().Dx() != int(width*k) {
				t.Fatalf("scale %v rendered %d physical pixels across, want %d", scale, img.Bounds().Dx(), int(width*k))
			}
			detail[name] = horizontalDetail(img, area)
		}
		t.Logf("scale %v: thumbnail detail %.2f, full detail %.2f", scale, detail["thumbnail"], detail["full"])
		if detail["full"] < 3*detail["thumbnail"] || detail["full"] < 1 {
			t.Errorf("scale %v: full image detail %.2f, thumbnail %.2f", scale, detail["full"], detail["thumbnail"])
		}
	}
}
