package portrait

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOpeningSourceRectKeepsTheFramingAndRaisesSourceDensity(t *testing.T) {
	bitmaps := map[[2]int]*ui.Bitmap{}
	plate := func(w, h int) *ui.Bitmap {
		if b := bitmaps[[2]int{w, h}]; b != nil {
			return b
		}
		b := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, w, h)))
		bitmaps[[2]int{w, h}] = b
		return b
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	for _, space := range Spaces {
		fullW, fullH := 1672, 941
		if space.Name == "DingFire" {
			fullW, fullH = 1536, 864
		}
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			thumb, full := NewOpeningImage(tok, plate(640, 360)), NewOpeningImage(tok, plate(fullW, fullH))
			for _, width := range []float32{720, 1019, 1280, 1600} {
				box := ui.Rect{W: width, H: OpeningImageHeight}
				a, b := thumb.sourceRect(box), full.sourceRect(box)
				if !near(a.X/640, b.X/float32(fullW)) || !near(a.Y/360, b.Y/float32(fullH)) ||
					!near(a.W/640, b.W/float32(fullW)) || !near(a.H/360, b.H/float32(fullH)) {
					t.Fatalf("%s dark=%v width %v: thumbnail crop %v and full crop %v frame different parts", space.Name, dark, width, a, b)
				}
				if !near(b.W/b.H, box.W/box.H) {
					t.Fatalf("%s width %v: crop %v distorts the %v box", space.Name, width, b, box)
				}
				for _, scale := range []float32{1, 2} {
					physical := box.W * scale
					thumbStretch, fullStretch := physical/a.W, physical/b.W
					if !near(thumbStretch/fullStretch, float32(fullW)/640) {
						t.Fatalf("%s width %v scale %v: stretch %v vs %v", space.Name, width, scale, thumbStretch, fullStretch)
					}
					if width == 1019 && scale == 2 && (thumbStretch < 3 || fullStretch > 1.35) {
						t.Fatalf("%s at 1019pt on a 2x screen: thumbnail stretch %.2f, full stretch %.2f", space.Name, thumbStretch, fullStretch)
					}
				}
			}
		}
	}
}
