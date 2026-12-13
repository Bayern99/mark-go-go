package ui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestClipPathDoesNotTruncateWhenItsRasterScaleIsLimited(t *testing.T) {
	ink := style.RGBA(0x02, 0x85, 0xff, 1)
	want := color.RGBA{R: 0x02, G: 0x85, B: 0xff, A: 0xff}
	tt := NewTester(func() {
		Box().Style(style.Size(120, 120)).Draw(func(p *Painter, r Rect) {
			path := new(Path).MoveTo(r.X, r.Y).LineTo(r.X+100, r.Y).LineTo(r.X+100, r.Y+1).LineTo(r.X, r.Y+1).Close()
			p.Transform(Scaling(1, 100).Around(r.X, r.Y), func() {
				p.ClipPath(path, func() {
					p.Fill(Rect{X: r.X, Y: r.Y, W: 100, H: 1}, ink, 0)
				})
			})
		})
	}, 120, 120)
	tt.SetScale(2)
	img := tt.Image()
	// At 2x DPR the transformed clip covers 200 physical pixels.
	for _, x := range []int{10, 190} {
		if got := img.RGBAAt(x, 100); got != want {
			t.Errorf("the transformed clip at physical x %d is %v, want %v", x, got, want)
		}
	}
}

func TestLargeCoordinatesTranslatedIntoViewportStillDraw(t *testing.T) {
	ink := style.RGBA(0x02, 0x85, 0xff, 1)
	want := color.RGBA{R: 0x02, G: 0x85, B: 0xff, A: 0xff}
	const offset = float32(1 << 20)
	path := new(Path).MoveTo(offset, 0).LineTo(offset+524288, 0).LineTo(offset+524288, 10).LineTo(offset, 10).Close()
	tt := NewTester(func() {
		Box().Style(style.Size(120, 50)).Draw(func(p *Painter, r Rect) {
			p.Transform(Translation(-offset, 0).Then(Scaling(4, 4)).Around(r.X, r.Y), func() {
				p.FillPath(path, ink)
			})
		})
	}, 120, 50)
	tt.SetScale(2)
	if got := tt.Image().RGBAAt(120, 20); got != want {
		t.Fatalf("the translated large path's viewport center is %v, want %v", got, want)
	}
}
