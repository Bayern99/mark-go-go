package portrait_test

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestSpacePaintDarkensAllThreeLightStops(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			for _, translucent := range []bool{false, true} {
				portrait.Use(space, dark)
				scheme := space.In(dark)
				stops := []ui.Color{scheme.From.Mix(scheme.To, 0.22), scheme.From.Mix(scheme.To, 0.64), scheme.To}
				if !dark {
					for i := range stops {
						stops[i] = stops[i].Mix(portrait.Colors.Ink, 0.06)
					}
				}
				if translucent {
					for i := range stops {
						stops[i] = stops[i].Alpha(0.92)
					}
				}
				render := func(paint func(ui.Element) ui.Element) *image.RGBA {
					app := ui.NewTesterWith(func(c *ui.Context) { paint(ui.Box(c).Fill()) }, 80, 80, ui.TesterOptions{Dark: dark})
					app.Frame()
					return app.Image()
				}
				actual := render(func(e ui.Element) ui.Element { return space.Paint(e, translucent) })
				expected := render(func(e ui.Element) ui.Element {
					return e.LinearGradient(ui.LinearGradient{Angle: 160, Oklab: true, Stops: []ui.GradientStop{
						{Color: stops[0], At: 0}, {Color: stops[1], At: 0.56}, {Color: stops[2], At: 1},
					}})
				})
				if !bytes.Equal(actual.Pix, expected.Pix) {
					t.Errorf("%s dark=%v translucent=%v does not paint the locked scenery stops", space.Name, dark, translucent)
				}
			}
		}
	}
}

func TestCompositedDarkCapsulesMeetContrastAcrossSpaces(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		scheme := space.Dark
		backgrounds := []struct {
			name  string
			color ui.Color
		}{
			{"From", scheme.From},
			{"mid", scheme.From.Mix(scheme.To, 0.5)},
			{"To", scheme.To},
			{"Paper", scheme.Paper},
		}
		for _, background := range backgrounds {
			t.Run(space.Name+"/"+background.name, func(t *testing.T) {
				portrait.Use(space, true)
				app := ui.NewTesterWith(func(c *ui.Context) {
					ui.Box(c).Fill().Background(background.color).Children(func() {
						overlay := ui.Row(c).Absolute().Top(20).Left(20).Size(140, 120).Radius(portrait.Radii.XL)
						portrait.Materials.GlassOverlay.Apply(overlay).Children(func() {
							capsule := ui.Row(c).Absolute().Top(40).Left(20).Size(100, 40).Radius(portrait.Radii.Pill)
							portrait.Materials.GlassCapsule.Apply(capsule)
						})
						paper := ui.Row(c).Absolute().Top(60).Left(200).Size(100, 40).Radius(portrait.Radii.Pill)
						portrait.Materials.PaperCapsule.Apply(paper)
					})
				}, 340, 160, ui.TesterOptions{Dark: true})
				app.SetScale(2)
				app.Frame()
				for _, sample := range []struct {
					name string
					x, y int
				}{{"GlassOverlay + GlassCapsule", 90, 80}, {"PaperCapsule", 250, 80}} {
					pixel := app.Image().RGBAAt(2*sample.x, 2*sample.y)
					face := wcagColor(ui.RGB(pixel.R, pixel.G, pixel.B))
					for _, check := range []struct {
						name  string
						ink   ui.Color
						limit float64
					}{{"Ink", portrait.Colors.Ink, 7}, {"Ink2", portrait.Colors.Ink2, 4.5}, {"Accent", portrait.Colors.Accent, 3}} {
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
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			portrait.Use(space, dark)
			scheme := space.In(dark)
			grounds := []ui.Color{scheme.From, scheme.From.Mix(scheme.To, 0.64), scheme.To}
			if !dark {
				for i := range grounds {
					grounds[i] = grounds[i].Mix(portrait.Colors.Ink, 0.06)
				}
			}
			threshold := 1.10
			if dark {
				threshold = 1.15
			}
			for _, ground := range grounds {
				app := ui.NewTesterWith(func(c *ui.Context) {
					ui.Box(c).Fill().Background(ground).Children(func() {
						ui.Row(c).Absolute().Top(20).Left(10).Size(40, 32)
						hover := ui.Row(c).Absolute().Top(20).Left(70).Size(40, 32).Radius(portrait.Radii.M)
						portrait.RowHover(hover, true)
						echo := ui.Row(c).Absolute().Top(20).Left(130).Size(40, 32).Radius(portrait.Radii.M)
						echo.Children(func() { portrait.RowWash(c, echo, true, "") })
						hoveredEcho := ui.Row(c.Key("hovered-echo")).Absolute().Top(20).Left(190).Size(40, 32).Radius(portrait.Radii.M)
						hoveredEcho.Children(func() { portrait.RowWash(c, hoveredEcho, true, "") })
					})
				}, 250, 80, ui.TesterOptions{Dark: dark})
				app.Move(210, 36)
				app.Advance(time.Second)
				colors := make([][4]float64, 4)
				for i, x := range []int{30, 90, 150, 210} {
					pixel := app.Image().RGBAAt(x, 36)
					colors[i] = wcagColor(ui.RGB(pixel.R, pixel.G, pixel.B))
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
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		t.Run(space.Name, func(t *testing.T) {
			portrait.Use(space, false)
			app := ui.NewTester(func(c *ui.Context) {
				space.Paint(ui.Box(c).Fill(), false).Children(func() {
					page := ui.Row(c).Absolute().Top(60).Left(90).Size(120, 100).Radius(portrait.Shell.PageRadius)
					portrait.Materials.Page.Apply(page)
				})
			}, 300, 220)
			app.Frame()
			for _, point := range [][2]int{{30, 30}, {150, 30}, {270, 30}, {30, 110}, {270, 110}, {30, 190}, {150, 190}, {270, 190}} {
				pixel := app.Image().RGBAAt(point[0], point[1])
				face := wcagColor(ui.RGB(pixel.R, pixel.G, pixel.B))
				assertWCAGContrast(t, "scenery Ink2", wcagContrast(wcagColor(portrait.Colors.Ink2), face), 4.5)
				assertWCAGContrast(t, "scenery Accent", wcagContrast(wcagColor(portrait.Colors.Accent), face), 3)
			}
			pixel := app.Image().RGBAAt(150, 110)
			if got, want := (ui.RGB(pixel.R, pixel.G, pixel.B)), portrait.Colors.Paper; got != want {
				t.Fatalf("Page center = %+v, want opaque Paper %+v", got, want)
			}
		})
	}
}
