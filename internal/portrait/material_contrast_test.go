//go:build premerge && !race

package portrait_test

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSpacePaintDarkensAllThreeLightStops(t *testing.T) {
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			tok := portrait.Resolve(space, dark)
			for _, translucent := range []bool{false, true} {
				scheme := space.In(dark)
				stops := []s.Color{scheme.From.Mix(scheme.To, 0.22), scheme.From.Mix(scheme.To, 0.64), scheme.To}
				if !dark {
					for i := range stops {
						stops[i] = stops[i].Mix(tok.Colors.Ink, 0.06)
					}
				}
				if translucent {
					for i := range stops {
						stops[i] = stops[i].Alpha(0.92)
					}
				}
				render := func(paint func(ui.Element) ui.Element) *image.RGBA {
					app := ui.NewTesterWith(func() {
						portrait.SetTheme(space, dark)
						paint(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)))
					}, 80, 80, ui.TesterOptions{Dark: dark})
					app.Frame()
					return app.Image()
				}
				actual := render(func(e ui.Element) ui.Element { return space.Paint(e, translucent) })
				expected := render(func(e ui.Element) ui.Element {
					return e.Style(ui.GradientFill(ui.LinearGradient{Angle: 160, Oklab: true, Stops: []ui.GradientStop{
						{Color: stops[0], At: 0}, {Color: stops[1], At: 0.56}, {Color: stops[2], At: 1},
					}}))
				})
				if !bytes.Equal(actual.Pix, expected.Pix) {
					t.Errorf("%s dark=%v translucent=%v does not paint the locked scenery stops", space.Name, dark, translucent)
				}
			}
		}
	}
}

func TestCompositedDarkCapsulesMeetContrastAcrossSpaces(t *testing.T) {
	for _, space := range portrait.Spaces {
		tok := portrait.Resolve(space, true)
		scheme := space.Dark
		backgrounds := []struct {
			name  string
			color s.Color
		}{
			{"From", scheme.From},
			{"mid", scheme.From.Mix(scheme.To, 0.5)},
			{"To", scheme.To},
			{"Paper", scheme.Paper},
		}
		for _, background := range backgrounds {
			t.Run(space.Name+"/"+background.name, func(t *testing.T) {
				app := ui.NewTesterWith(func() {
					portrait.SetTheme(space, true)
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(background.color)).Children(func() {
						overlay := ui.Row().Style(s.Position(s.Absolute), s.Top(20), s.Left(20), s.Width(140), s.Height(120), s.Radius(portrait.Radii.XL))
						tok.Materials.GlassOverlay.Apply(overlay).Children(func() {
							capsule := ui.Row().Style(s.Position(s.Absolute), s.Top(40), s.Left(20), s.Width(100), s.Height(40), s.Radius(portrait.Radii.Pill))
							tok.Materials.GlassCapsule.Apply(capsule)
						})
						paper := ui.Row().Style(s.Position(s.Absolute), s.Top(60), s.Left(200), s.Width(100), s.Height(40), s.Radius(portrait.Radii.Pill))
						tok.Materials.PaperCapsule.Apply(paper)
					})
				}, 340, 160, ui.TesterOptions{Dark: true})
				app.SetScale(2)
				app.Frame()
				img := app.Image()
				for _, sample := range []struct {
					name string
					x, y int
				}{{"GlassOverlay + GlassCapsule", 90, 80}, {"PaperCapsule", 250, 80}} {
					pixel := img.RGBAAt(2*sample.x, 2*sample.y)
					face := wcagColor(s.RGB(pixel.R, pixel.G, pixel.B))
					for _, check := range []struct {
						name  string
						ink   s.Color
						limit float64
					}{{"Ink", tok.Colors.Ink, 7}, {"Ink2", tok.Colors.Ink2, 4.5}, {"Accent", tok.Colors.Accent, 3}} {
						ratio := wcagContrast(wcagColor(check.ink), face)
						if ratio < check.limit {
							t.Errorf("%s %s contrast = %.4f, want at least %.1f; composited face = %+v", sample.name, check.name, ratio, check.limit, pixel)
						}
					}
				}
			})
		}
	}
}

func TestEchoStatesAreDistinguishableAcrossSpaces(t *testing.T) {
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			tok := portrait.Resolve(space, dark)
			scheme := space.In(dark)
			grounds := []s.Color{scheme.From, scheme.From.Mix(scheme.To, 0.64), scheme.To}
			if !dark {
				for i := range grounds {
					grounds[i] = grounds[i].Mix(tok.Colors.Ink, 0.06)
				}
			}
			threshold := 1.10
			if dark {
				threshold = 1.15
			}
			for _, ground := range grounds {
				app := ui.NewTesterWith(func() {
					portrait.SetTheme(space, dark)
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(ground)).Children(func() {
						ui.Row().Style(s.Position(s.Absolute), s.Top(20), s.Left(10), s.Width(40), s.Height(32))
						hover := ui.Row().Style(s.Position(s.Absolute), s.Top(20), s.Left(70), s.Width(40), s.Height(32), s.Radius(portrait.Radii.M))
						portrait.RowFeedback(hover, func() bool { return true }, nil)
						echo := ui.Row().Style(s.Position(s.Absolute), s.Top(20), s.Left(130), s.Width(40), s.Height(32), s.Radius(portrait.Radii.M))
						echo.Children(func() { portrait.RowWash(echo, func() bool { return true }, "") })
						hoveredEcho := ui.Row().Key("hovered-echo").Style(s.Position(s.Absolute), s.Top(20), s.Left(190), s.Width(40), s.Height(32), s.Radius(portrait.Radii.M))
						hoveredEcho.Children(func() { portrait.RowWash(hoveredEcho, func() bool { return true }, "") })
					})
				}, 250, 80, ui.TesterOptions{Dark: dark})
				app.MoveTo(ui.Point{X: 210, Y: 36})
				app.Advance(time.Second)
				img := app.Image()
				colors := make([][4]float64, 4)
				for i, x := range []int{30, 90, 150, 210} {
					pixel := img.RGBAAt(x, 36)
					colors[i] = wcagColor(s.RGB(pixel.R, pixel.G, pixel.B))
				}
				for _, check := range []struct {
					name                   string
					foreground, background int
				}{
					{"echo/normal", 2, 0},
					{"echo/hover", 2, 1},
					{"hovered-echo/echo", 3, 2},
				} {
					if ratio := wcagContrast(colors[check.foreground], colors[check.background]); ratio < threshold {
						t.Errorf("%s dark=%v ground=%+v %s contrast = %.4f, want at least %.2f", space.Name, dark, ground, check.name, ratio, threshold)
					}
				}
			}
		}
	}
}

func TestDarkenedLightSceneryAndOpaquePageAcrossSpaces(t *testing.T) {
	for _, space := range portrait.Spaces {
		t.Run(space.Name, func(t *testing.T) {
			tok := portrait.Resolve(space, false)
			app := ui.NewTester(func() {
				portrait.SetTheme(space, false)
				space.Paint(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)), false).Children(func() {
					page := ui.Row().Style(s.Position(s.Absolute), s.Top(60), s.Left(90), s.Width(120), s.Height(100), s.Radius(portrait.Shell.PageRadius))
					tok.Materials.Page.Apply(page)
				})
			}, 300, 220)
			app.Frame()
			img := app.Image()
			for _, point := range [][2]int{{30, 30}, {150, 30}, {270, 30}, {30, 110}, {270, 110}, {30, 190}, {150, 190}, {270, 190}} {
				pixel := img.RGBAAt(point[0], point[1])
				face := wcagColor(s.RGB(pixel.R, pixel.G, pixel.B))
				assertWCAGContrast(t, "scenery Ink2", wcagContrast(wcagColor(tok.Colors.Ink2), face), 4.5)
				assertWCAGContrast(t, "scenery Accent", wcagContrast(wcagColor(tok.Colors.Accent), face), 3)
			}
			pixel := img.RGBAAt(150, 110)
			if got, want := s.RGB(pixel.R, pixel.G, pixel.B), tok.Colors.Paper; got != want {
				t.Fatalf("Page center = %+v, want opaque Paper %+v", got, want)
			}
		})
	}
}
