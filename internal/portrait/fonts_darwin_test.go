//go:build darwin

package portrait_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const glyphScale = 4

func glyphInk(t *testing.T, family, glyph string) (image.Rectangle, int) {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(20)).Children(func() {
			ui.Text(glyph).Style(s.Font(family), s.FontSize(16), s.TextColor(s.Hex("#1d1d1f")))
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

func TestMacOSDrawsHanInTheFirstAvailableFamily(t *testing.T) {
	installed := map[string]bool{}
	for _, family := range ui.FontFamilies() {
		installed[strings.ToLower(family.Name)] = true
	}
	expected := ui.LightTheme().Font
	for _, family := range strings.Split(portrait.FontHan, ", ") {
		if installed[strings.ToLower(family)] {
			expected = family
			break
		}
	}
	got, gotInk := glyphInk(t, portrait.FontSans, "写")
	want, wantInk := glyphInk(t, expected, "写")
	if got.Empty() || want.Empty() || got.Dx() != want.Dx() || got.Dy() != want.Dy() || gotInk < wantInk*9/10 || gotInk > wantInk*11/10 {
		t.Fatalf("写 in the sans stack has ink box %v (%d), want %q %v (%d)", got, gotInk, expected, want, wantInk)
	}
}
