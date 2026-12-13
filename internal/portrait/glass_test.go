package portrait_test

import (
	"image/color"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func materialOverStripes(tok *portrait.Tokens, apply func(ui.Element) ui.Element, prefs ui.Preferences) *ui.Tester {
	tt := ui.NewTesterWith(func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Children(func() {
				for i := range 50 {
					bar := s.Hex("#000000")
					if i%2 == 0 {
						bar = s.Hex("#ff0000")
					}
					ui.Box().Style(s.Width(4), s.Height(s.Fill), s.Background(bar))
				}
			})
			apply(ui.Box().Style(s.Position(s.Absolute), s.Top(40), s.Left(40), s.Width(120), s.Height(80), s.Radius(16)))
		})
	}, 200, 160, ui.TesterOptions{Dark: tok.Dark, Preferences: prefs})
	tt.Frame()
	return tt
}

func rgb(tt *ui.Tester, x, y int) [3]uint8 {
	c := color.NRGBAModel.Convert(tt.Image().At(x, y)).(color.NRGBA)
	return [3]uint8{c.R, c.G, c.B}
}

func rgbColor(c s.Color) [3]uint8 { return [3]uint8{c.R, c.G, c.B} }

func TestGlassBlursAndTintsWhatIsBehindIt(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for name, g := range map[string]portrait.Glass{"glass": tok.Materials.Glass, "overlay": tok.Materials.GlassOverlay} {
		t.Run(name, func(t *testing.T) {
			tt := materialOverStripes(tok, g.Apply, ui.Preferences{})
			lo, hi := 255, 0
			for x := 90; x < 110; x++ {
				r := int(rgb(tt, x, 100)[0])
				lo, hi = min(lo, r), max(hi, r)
			}
			if hi-lo > 24 {
				t.Fatalf("stripes behind the glass are not blurred: red ranges %d..%d", lo, hi)
			}
			c := rgb(tt, 100, 100)
			if name == "glass" && (int(c[0]) <= int(c[1])+8 || c == [3]uint8{255, 255, 255}) {
				t.Fatalf("content behind the glass does not show through: %v", c)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestGlassIsOpaquePaperWhenTransparencyIsReducedOrContrastIncreased(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := portrait.Resolve(portrait.DefaultSpace, dark)
		for _, preference := range []struct {
			name  string
			prefs ui.Preferences
		}{{"ReduceTransparency", ui.Preferences{ReduceTransparency: true}}, {"HighContrast", ui.Preferences{HighContrast: true}}} {
			t.Run(appearanceName(dark)+"/"+preference.name, func(t *testing.T) {
				materials := []struct {
					name  string
					apply func(ui.Element) ui.Element
				}{
					{"Glass", tok.Materials.Glass.Apply},
					{"GlassOverlay", tok.Materials.GlassOverlay.Apply},
				}
				want := rgbColor(tok.Colors.Paper)
				for _, material := range materials {
					t.Run(material.name, func(t *testing.T) {
						tt := materialOverStripes(tok, material.apply, preference.prefs)
						for x := 90; x < 110; x++ {
							if c := rgb(tt, x, 100); c != want {
								t.Fatalf("pixel at x=%d is %v, want opaque paper %v", x, c, want)
							}
						}
						uitest.AssertReactiveClean(t, tt)
					})
				}
			})
		}
	}
}
