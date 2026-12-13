package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func luma(tt *ui.Tester, x, y int) uint32 {
	r, g, b, _ := tt.Image().At(x, y).RGBA()
	return r + g + b
}

func TestRaisedSurfaceHasASubtleGradientAndCastsAShadow(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	tt := ui.NewTester(func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(40)).Children(func() {
			tok.Materials.Raised.Apply(ui.Row().Style(s.Width(120), s.Height(60), s.Radius(8)))
		})
	}, 200, 160)
	tt.Frame()
	if top, bottom := luma(tt, 100, 43), luma(tt, 100, 96); top <= bottom {
		t.Fatalf("top %d is not lighter than bottom %d; the raised surface lost its vertical gradient", top, bottom)
	}
	if face, chrome := luma(tt, 100, 70), luma(tt, 100, 150); face <= chrome {
		t.Fatalf("raised face %d is not lighter than the chrome %d", face, chrome)
	}
	if below, chrome := luma(tt, 100, 101), luma(tt, 100, 150); below >= chrome {
		t.Fatalf("no shadow under the surface: %d vs chrome %d", below, chrome)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestMaterialHairlinesRemainVisibleAtOneAndTwoX(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for _, tc := range []struct {
		name    string
		surface portrait.Surface
	}{
		{"Raised", tok.Materials.Raised},
		{"Pop", tok.Materials.Pop},
		{"Sheet", tok.Materials.Sheet},
		{"Page", tok.Materials.Page},
		{"Sunken", tok.Materials.Sunken},
	} {
		t.Run(tc.name, func(t *testing.T) { assertMaterialHairline(t, tok, tc.surface) })
	}
}

func TestCardHairlineRemainsVisibleAcrossSpaces(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		assertMaterialHairline(t, tok, tok.Materials.Card)
	})
}

func assertMaterialHairline(t *testing.T, tok *portrait.Tokens, surface portrait.Surface) {
	t.Helper()
	for _, scale := range []float32{1, 2} {
		tt := ui.NewTester(func() {
			portrait.SetTheme(tok.Space, tok.Dark)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(40)).Children(func() {
				surface.Apply(ui.Row().Style(s.Width(120), s.Height(60), s.Radius(8))).Label("Sample surface")
			})
		}, 200, 160)
		tt.SetScale(scale)
		tt.Frame()
		info, ok := tt.AccessNamed("Sample surface")
		if !ok || info.Bounds.W != 120 || info.Bounds.H != 60 {
			t.Fatalf("surface bounds = %+v, found %v", info.Bounds, ok)
		}
		x, y := int(info.Bounds.X*scale), int((info.Bounds.Y+info.Bounds.H/2)*scale)
		img := tt.Image()
		edge := img.RGBAAt(x, y)
		face := img.RGBAAt(x+int(2*scale), y)
		chrome := img.RGBAAt(int(10*scale), y)
		if edge == face || edge == chrome {
			t.Fatalf("scale %v: edge %v, face %v, chrome %v; hairline is not visible", scale, edge, face, chrome)
		}
	}
}

func TestSampleCardsAndPaperSelectionsKeepTheirInkReadable(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		p, m := tok.Colors, tok.Materials
		check := func(name string, face [4]float64) {
			assertWCAGContrast(t, name+" Ink", wcagContrast(wcagColor(p.Ink), face), 7)
			assertWCAGContrast(t, name+" Ink2", wcagContrast(wcagColor(p.Ink2), face), 4.5)
		}
		for _, c := range []s.Color{m.Card.From, m.Card.To} {
			face := wcagColor(c)
			check("Card", face)
			assertWCAGContrast(t, "Card caption", wcagContrast(wcagColor(p.Ink3), face), 4.5)
		}
		check("Paper selection", wcagColor(m.PaperCapsule.From))
	})
}

func TestPageIsPaperFloatingOverEveryScenery(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		tt := ui.NewTester(func() {
			portrait.SetTheme(tok.Space, tok.Dark)
			tok.Space.Paint(ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40)), false).Children(func() {
				tok.Materials.Page.Apply(ui.Row().Style(s.Width(120), s.Height(60), s.Radius(portrait.Shell.PageRadius)))
			})
		}, 200, 160)
		tt.Frame()
		r, g, b, _ := tt.Image().At(100, 70).RGBA()
		if p := tok.Colors.Paper; r>>8 != uint32(p.R) || g>>8 != uint32(p.G) || b>>8 != uint32(p.B) {
			t.Errorf("%s: page face is %d,%d,%d, want opaque paper %+v", tok.Space.Name, r>>8, g>>8, b>>8, p)
		}
		if below, scenery := luma(tt, 100, 102), luma(tt, 100, 150); below >= scenery {
			t.Errorf("%s: no shadow under the page: %d vs scenery %d", tok.Space.Name, below, scenery)
		}
	})
}

func TestPaperSelectionCastsAShortShadow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			space, ok := portrait.SpaceNamed("JiaWood")
			if dark {
				space, ok = portrait.SpaceNamed("MetalWater")
			}
			if !ok {
				t.Fatal("missing test Space")
			}
			tok := portrait.Resolve(space, dark)
			shadow := func(glass bool) (edge, ground uint32) {
				tt := ui.NewTester(func() {
					portrait.SetTheme(space, dark)
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Paper), s.Padding(40)).Children(func() {
						row := ui.Row().Style(s.Width(120), s.Height(32), s.Radius(portrait.Radii.M))
						if glass {
							tok.Materials.GlassCapsule.Apply(row)
						} else {
							row.Children(func() { portrait.RowCapsule(row, func() bool { return true }, "") })
						}
					})
				}, 200, 160)
				tt.Frame()
				return luma(tt, 100, 73), luma(tt, 100, 84)
			}
			paper, ground := shadow(false)
			glass, _ := shadow(true)
			if glass >= ground || paper > glass {
				t.Fatalf("luminance under paper %d, under glass %d, bare paper %d; paper selection should cast at least as strong a short shadow", paper, glass, ground)
			}
		})
	}
}
