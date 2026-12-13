package portrait

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestLookSurfacesMeetWCAGAA(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			t.Run(space.Name, func(t *testing.T) { lookSurfacesMeetWCAGAA(t, tok) })
		}
	}
}

func TestSettingsControlsMeetWCAGAA(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			t.Run(space.Name, func(t *testing.T) {
				paper := lookRGBA(tok.Colors.Paper)
				card := lookOver(lookRGBA(tok.Colors.Fill), paper)
				for _, check := range []struct {
					name string
					fg   s.Color
					bg   [4]float64
				}{
					{"SettingsRow title", tok.Colors.Ink, card},
					{"SettingsRow description", tok.Colors.Ink3, card},
					{"Select text", tok.Colors.Ink, lookOver(lookRGBA(tok.Materials.Raised.From), paper)},
					{"Menu item", tok.Colors.Ink, lookOver(lookRGBA(tok.Materials.GlassOverlay.Tint), paper)},
					{"TextField text", tok.Colors.Ink, paper},
					{"Stepper value", tok.Colors.Ink, paper},
					{"AccentSoft pill", tok.Colors.Accent, lookOver(lookRGBA(tok.Colors.AccentSoft), paper)},
				} {
					if ratio := lookContrast(lookRGBA(check.fg), check.bg); ratio < 4.5 {
						t.Errorf("%s contrast %.4f, want >= 4.5", check.name, ratio)
					}
				}
			})
		}
	}
}

func lookSurfacesMeetWCAGAA(t *testing.T, tok *Tokens) {
	paper := lookRGBA(tok.Colors.Paper)
	for _, tc := range []struct {
		name string
		look Look
	}{
		{"Raised", Raised},
		{"Accent", Accent},
		{"ActionPrimary", ActionPrimary},
		{"ActionSecondary", ActionSecondary},
		{"Danger", Danger},
		{"Link", Link},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tok.looks[tc.look]
			for _, state := range []struct {
				name string
				surf Surface
				ink  s.Color
			}{
				{"rest", f.rest, f.ink},
				{"hover", f.hover, f.hoverInk},
				{"press", f.press, f.hoverInk},
			} {
				for _, edge := range []struct {
					name  string
					color s.Color
				}{
					{"from", state.surf.From},
					{"to", state.surf.To},
				} {
					bg := lookOver(lookRGBA(edge.color), paper)
					ratio := lookContrast(lookRGBA(state.ink), bg)
					if ratio < 4.5 {
						t.Errorf("%s %s (%s) contrast = %.4f, want >= 4.5", tc.name, state.name, edge.name, ratio)
					}
				}
			}
		})
	}
}

func TestSampleActionTextReachesSevenToOne(t *testing.T) {
	for _, name := range []string{"JiaWood", "BingFire", "WuEarth", "MetalWater"} {
		space, ok := SpaceNamed(name)
		if !ok {
			t.Fatalf("unknown Space %q", name)
		}
		for _, appearance := range []Appearance{Light, Dark} {
			t.Run(name+"/"+string(appearance), func(t *testing.T) {
				tok := Resolve(space, appearance == Dark)
				for _, action := range []struct {
					name string
					look Look
				}{{"primary", ActionPrimary}, {"secondary", ActionSecondary}} {
					f := tok.looks[action.look]
					for _, state := range []struct {
						name string
						face Surface
						ink  s.Color
					}{{"rest", f.rest, f.ink}, {"hover", f.hover, f.hoverInk}, {"press", f.press, f.hoverInk}} {
						for _, color := range []s.Color{state.face.From, state.face.To} {
							if got := lookContrast(lookRGBA(state.ink), lookRGBA(color)); got < 7 {
								t.Errorf("%s %s contrast %.2f, want at least 7", action.name, state.name, got)
							}
						}
					}
				}
			})
		}
	}
}

func lookRGBA(c s.Color) [4]float64 {
	return [4]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
}

func lookOver(fg, bg [4]float64) [4]float64 {
	a := fg[3] + bg[3]*(1-fg[3])
	if a == 0 {
		return [4]float64{}
	}
	var out [4]float64
	for i := 0; i < 3; i++ {
		out[i] = (fg[i]*fg[3] + bg[i]*bg[3]*(1-fg[3])) / a
	}
	out[3] = a
	return out
}

func lookContrast(fg, bg [4]float64) float64 {
	fg = lookOver(fg, bg)
	l1, l2 := lookLuminance(fg), lookLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func lookLuminance(c [4]float64) float64 {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}
