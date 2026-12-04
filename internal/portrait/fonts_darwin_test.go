//go:build darwin

package portrait_test

import (
	"image"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const glyphScale = 4

func glyphInk(t *testing.T, family, glyph string) (image.Rectangle, int) {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.Hex("#ffffff")).Padding(20).Children(func() {
			ui.Text(c, glyph).Font(family).FontSize(16).TextColor(ui.Hex("#1d1d1f"))
		})
	}, 200, 120)
	tt.SetScale(glyphScale)
	tt.Frame()
	r, ok := tt.Find(glyph)
	if !ok {
		t.Fatalf("%q is not drawn in %s", glyph, family)
	}
	img := tt.Image()
	box, ink := image.Rectangle{}, 0
	for y := int(r.Y * glyphScale); y < int((r.Y+r.H)*glyphScale); y++ {
		for x := int(r.X * glyphScale); x < int((r.X+r.W)*glyphScale); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*160 {
				ink += 255*3 - int(c.R) - int(c.G) - int(c.B)
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box.Sub(box.Min), ink
}

func TestMacOSDrawsHanInPingFangSC(t *testing.T) {
	for _, name := range ui.FontFamilies() {
		if name.Name == "IBM Plex Sans SC" {
			t.Skip("the system has IBM Plex Sans SC installed, so it wins the stack before PingFang SC")
		}
	}
	pingfang := false
	for _, name := range ui.FontFamilies() {
		if name.Name == "PingFang SC" {
			pingfang = true
		}
	}
	if !pingfang {
		t.Skip("PingFang SC is not installed")
	}
	got, gotInk := glyphInk(t, portrait.FontSans, "写")
	want, wantInk := glyphInk(t, "PingFang SC", "写")
	if got.Dx() != want.Dx() || got.Dy() != want.Dy() || gotInk < wantInk*9/10 || gotInk > wantInk*11/10 {
		t.Fatalf("汉 in the sans stack has ink box %v (%d), want PingFang SC %v (%d)", got, gotInk, want, wantInk)
	}
}
