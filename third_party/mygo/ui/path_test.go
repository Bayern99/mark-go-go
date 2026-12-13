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

func TestTransformedPathFlattensAtScaledDeviceResolution(t *testing.T) {
	ink := style.RGBA(0x02, 0x85, 0xff, 1)
	want := color.RGBA{R: 0x02, G: 0x85, B: 0xff, A: 0xff}
	line := new(Path).MoveTo(10, 40).LineTo(40, 10)
	tt := NewTester(func() {
		Box().Style(style.Size(500, 250)).Draw(func(p *Painter, r Rect) {
			p.Transform(Scaling(5, 5).Then(Translation(r.X, r.Y)).Around(0, 0), func() {
				p.StrokePath(line, 1, ink)
			})
		})
	}, 500, 250)
	tt.SetScale(2)
	img := tt.Image()
	bg := img.RGBAAt(0, 0)
	x := 250
	transition, hitBg, hitInk := 0, false, false
	for y := 200; y <= 300; y++ {
		c := img.RGBAAt(x, y)
		switch c {
		case bg:
			hitBg = true
		case want:
			hitInk = true
		default:
			transition++
		}
	}
	if !hitBg || !hitInk {
		t.Fatalf("scan line hit bg=%t ink=%t, want both", hitBg, hitInk)
	}
	if transition > 4 {
		t.Fatalf("scaled stroke edge spans %d partial pixels, want at most 4", transition)
	}
}
