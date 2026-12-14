package portrait

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func iconSheetImage(t *testing.T, view func(), width, height int, scale float32, opts ui.TesterOptions) *image.RGBA {
	t.Helper()
	tt := ui.NewTesterWith(view, float32(width), float32(height), opts)
	if scale != 1 {
		tt.SetScale(scale)
	}
	tt.Frame()
	return tt.Image()
}

func iconRowView(tok *Tokens, icons []Icon, size float32, draw func(icon Icon)) func() {
	return func() {
		SetTheme(tok.Space, tok.Dark)
		ui.Box().Style(s.Width(float32(len(icons))*size), s.Height(size), s.Background(tok.Colors.Paper)).Children(func() {
			ui.Row().Style(s.Gap(0)).Children(func() {
				for _, icon := range icons {
					draw(icon)
				}
			})
		})
	}
}

func contrastCoverage(img *image.RGBA, x, y, w, h int, paper s.Color) float64 {
	bg := lookRGBA(paper)
	covered := 0
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			c := img.RGBAAt(px, py)
			fg := lookRGBA(s.RGBA(c.R, c.G, c.B, float32(c.A)/255))
			if lookContrast(fg, bg) >= 1.3 {
				covered++
			}
		}
	}
	return float64(covered) / float64(w*h)
}

func uiColorToRGBA(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func differsFromPaper(c color.RGBA, paper s.Color) bool {
	return int(c.R)-int(paper.R) > 12 || int(c.R)-int(paper.R) < -12 ||
		int(c.G)-int(paper.G) > 12 || int(c.G)-int(paper.G) < -12 ||
		int(c.B)-int(paper.B) > 12 || int(c.B)-int(paper.B) < -12
}

var duotoneIcons = []Icon{
	IconFolder, IconFileText, IconMagnifyingGlass, IconGear, IconTrash, IconStar,
	IconSlidersHorizontal, IconPalette, IconKeyboard, IconPuzzlePiece, IconPlugs, IconWrench, IconSparkle, IconAtom,
	IconFolderOpen, IconFolderPlus, IconFolderMinus, IconCopy, IconPaperclip, IconPencil, IconPushPin, IconLightbulb, IconEye, IconPaperPlaneRight, IconCube, IconExport, IconNote, IconClockCounterClockwise, IconCode, IconCommand,
}

var duotoneIconNames = []string{
	"IconFolder", "IconFileText", "IconMagnifyingGlass", "IconGear", "IconTrash", "IconStar",
	"IconSlidersHorizontal", "IconPalette", "IconKeyboard", "IconPuzzlePiece", "IconPlugs", "IconWrench", "IconSparkle", "IconAtom",
	"IconFolderOpen", "IconFolderPlus", "IconFolderMinus", "IconCopy", "IconPaperclip", "IconPencil", "IconPushPin", "IconLightbulb", "IconEye", "IconPaperPlaneRight", "IconCube", "IconExport", "IconNote", "IconClockCounterClockwise", "IconCode", "IconCommand",
}

func renderVectorPath(t *testing.T, tok *Tokens, icon Icon, path *ui.Path, size float32, scale float32, ink s.Color) *image.RGBA {
	t.Helper()
	return iconSheetImage(t, func() {
		SetTheme(tok.Space, tok.Dark)
		box := ui.Box().Style(s.Width(size), s.Height(size), s.Background(tok.Colors.Paper))
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			scale := r.W / vectorViewBox
			transform := ui.Scaling(scale, scale).Then(ui.Translation(r.X, r.Y))
			if icon.Mirror {
				transform = ui.Translation(vectorViewBox, 0).Then(ui.Scaling(-1, 1)).
					Then(ui.Scaling(scale, scale)).Then(ui.Translation(r.X, r.Y))
			}
			p.Transform(transform.Around(0, 0), func() {
				p.FillPath(path, ink)
			})
		})
	}, int(size), int(size), scale, ui.TesterOptions{Dark: tok.Dark})
}

func silhouetteBounds(img *image.RGBA, paper s.Color) (x0, y0, x1, y1 int, n int) {
	b := img.Bounds()
	x0, y0, x1, y1 = b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !differsFromPaper(img.RGBAAt(x, y), paper) {
				continue
			}
			n++
			if x < x0 {
				x0 = x
			}
			if x > x1 {
				x1 = x
			}
			if y < y0 {
				y0 = y
			}
			if y > y1 {
				y1 = y
			}
		}
	}
	return
}

func silhouetteIoU(a, b *image.RGBA, paper s.Color) float64 {
	if a.Bounds() != b.Bounds() {
		return 0
	}
	inter, union := 0, 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			da := differsFromPaper(a.RGBAAt(x, y), paper)
			db := differsFromPaper(b.RGBAAt(x, y), paper)
			if da && db {
				inter++
			}
			if da || db {
				union++
			}
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func TestDuotoneLineMatchesRegularGlyph(t *testing.T) {
	tok := Resolve(DefaultSpace, false)
	for i, icon := range duotoneIcons {
		name := duotoneIconNames[i]
		regular, ok := phosphorRegularPaths[name]
		if !ok {
			t.Fatalf("%s: no Regular reference path", name)
		}
		line := renderVectorPath(t, tok, icon, icon.Vector.line, 32, 2, tok.Colors.Ink2)
		ref := renderVectorPath(t, tok, icon, vpath(regular), 32, 2, tok.Colors.Ink2)
		got := silhouetteIoU(line, ref, tok.Colors.Paper)
		if got < 0.90 {
			lx0, ly0, lx1, ly1, ln := silhouetteBounds(line, tok.Colors.Paper)
			gx0, gy0, gx1, gy1, gn := silhouetteBounds(ref, tok.Colors.Paper)
			t.Errorf("%s: line-vs-Regular IoU %.3f, want at least 0.90 (line bounds %d,%d-%d,%d %dpx; Regular bounds %d,%d-%d,%d %dpx)",
				name, got, lx0, ly0, lx1, ly1, ln, gx0, gy0, gx1, gy1, gn)
		}
	}
}

func TestVectorIconsHighContrastDrawsGlyph(t *testing.T) {
	tok := Resolve(DefaultSpace, false)
	ink := s.Hex("#1D4ED8")
	for i, icon := range duotoneIcons {
		got := iconSheetImage(t, iconRowView(tok, []Icon{icon}, 16, func(ic Icon) {
			GlyphWith(ic, 16, GlyphSpec{Color: ink, Disabled: true})
		}), 16, 16, 1, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: true}})
		want := iconSheetImage(t, iconRowView(tok, []Icon{icon}, 16, func(ic Icon) {
			ic.Apply(ui.Text(ic.Glyph), 16).Style(s.TextColor(ink)).AccessHidden(true)
		}), 16, 16, 1, ui.TesterOptions{})
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%s: high-contrast render differs from the Phosphor glyph", duotoneIconNames[i])
		}
		if contrastCoverage(got, 0, 0, 16, 16, tok.Colors.Paper) == 0 {
			t.Errorf("%s: high-contrast render drew nothing", duotoneIconNames[i])
		}
	}
}

func TestTileGlyphHighContrastDrawsGlyph(t *testing.T) {
	tok := Resolve(DefaultSpace, false)
	ink := s.Hex("#1D4ED8")
	for name, icon := range settingsTileIcons {
		for _, disabled := range []bool{false, true} {
			got := iconSheetImage(t, func() {
				SetTheme(DefaultSpace, false)
				ui.Box().Style(s.Width(tileSize), s.Height(tileSize), s.Background(tok.Colors.Paper)).Children(func() {
					TileGlyph(icon, TileSpec{Color: ink, Selected: true, Disabled: disabled})
				})
			}, int(tileSize), int(tileSize), 1, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: true}})
			want := iconSheetImage(t, func() {
				SetTheme(DefaultSpace, false)
				ui.Box().Style(s.Width(tileSize), s.Height(tileSize), s.Background(tok.Colors.Paper), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					icon.Apply(ui.Text(icon.Glyph), IconSizes.M).Style(s.TextColor(ink)).AccessHidden(true)
				})
			}, int(tileSize), int(tileSize), 1, ui.TesterOptions{})
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("%s disabled=%v: high-contrast tile differs from the centered Phosphor glyph", name, disabled)
			}
			if contrastCoverage(got, 0, 0, int(tileSize), int(tileSize), tok.Colors.Paper) == 0 {
				t.Errorf("%s disabled=%v: high-contrast tile drew nothing", name, disabled)
			}
		}
	}
}

func TestSettingsTileIconsDrawTiles(t *testing.T) {
	tok := Resolve(DefaultSpace, false)
	for name, icon := range settingsTileIcons {
		if len(tileGlyphParts(icon)) == 0 {
			t.Errorf("%s: tile took the fallback path", name)
			continue
		}
		render := func(selected bool, opts ui.TesterOptions) *image.RGBA {
			return iconSheetImage(t, func() {
				SetTheme(DefaultSpace, false)
				ui.Box().Style(s.Width(tileSize), s.Height(tileSize), s.Background(tok.Colors.Paper)).Children(func() {
					TileGlyph(icon, TileSpec{Color: tok.Colors.Ink2, Selected: selected})
				})
			}, int(tileSize), int(tileSize), 2, opts)
		}
		unselected := render(false, ui.TesterOptions{})
		selected := render(true, ui.TesterOptions{})
		highContrast := render(true, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: true}})
		if bytes.Equal(unselected.Pix, highContrast.Pix) {
			t.Errorf("%s: normal tile is indistinguishable from its fallback", name)
		}
		if bytes.Equal(unselected.Pix, selected.Pix) {
			t.Errorf("%s: selected and unselected tiles are identical", name)
		}
	}
}

func TestVectorIconsDisabledDropsOnlyFill(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			for i, icon := range duotoneIcons {
				got := iconSheetImage(t, iconRowView(tok, []Icon{icon}, 16, func(ic Icon) {
					GlyphWith(ic, 16, GlyphSpec{Color: tok.Colors.Ink2, Disabled: true})
				}), 16, 16, 2, ui.TesterOptions{Dark: dark})
				want := renderVectorPath(t, tok, icon, icon.Vector.line, 16, 2, tok.Colors.Ink2)
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Errorf("%s dark=%v %s: disabled rendering is not the unmodified caller-colored stroke", space.Name, dark, duotoneIconNames[i])
				}
			}
		}
	}
}

func TestTileGlyphDisabledDesaturatesOnlyFace(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			for name, icon := range settingsTileIcons {
				render := func(disabled bool) *image.RGBA {
					return iconSheetImage(t, func() {
						SetTheme(space, dark)
						ui.Box().Style(s.Width(tileSize), s.Height(tileSize), s.Background(tok.Colors.Paper)).Children(func() {
							TileGlyph(icon, TileSpec{Color: tok.Colors.Ink2, Selected: true, Disabled: disabled})
						})
					}, int(tileSize), int(tileSize), 2, ui.TesterOptions{Dark: dark})
				}
				enabled := render(false)
				disabled := render(true)
				matches := 0
				for y := 0; y < disabled.Bounds().Dy(); y++ {
					for x := 0; x < disabled.Bounds().Dx(); x++ {
						on := uiColorToRGBA(tok.Colors.OnAccent)
						if enabled.RGBAAt(x, y) == on {
							matches++
							if got := disabled.RGBAAt(x, y); got != on {
								t.Fatalf("%s dark=%v %s: disabled glyph pixel = %v, want unmodified %v", space.Name, dark, name, got, on)
							}
						}
					}
				}
				if matches == 0 {
					t.Errorf("%s dark=%v %s: no solid Bold glyph pixels found", space.Name, dark, name)
				}
				if bytes.Equal(enabled.Pix, disabled.Pix) {
					t.Errorf("%s dark=%v %s: selected tile face was not desaturated", space.Name, dark, name)
				}
			}
		}
	}
}

func TestTileGlyphContrast(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			top := tok.Colors.Accent.MixOklab(white(1), 0.08)
			bottom := tok.Colors.Accent.MixOklab(black(1), 0.08)
			for name := range settingsTileIcons {
				for _, stop := range []s.Color{top, bottom} {
					if got := vectorContrast(tok.Colors.OnAccent, stop); got < 3 {
						t.Errorf("%s dark=%v %s: OnAccent on selected stop %v contrasts %.2f:1, want at least 3:1", space.Name, dark, name, stop, got)
					}
				}
			}
		}
	}
}

func TestSelectedTileCompositingOnCapsulesAndScenery(t *testing.T) {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := Resolve(space, dark)
			render := func(surface string) *image.RGBA {
				return iconSheetImage(t, func() {
					SetTheme(space, dark)
					background := ui.Box().Style(s.Width(60), s.Height(60), s.Background(tok.Colors.Paper))
					if surface == "scenery" {
						space.Paint(background, false)
					}
					background.Children(func() {
						capsule := ui.Box().Style(s.Width(60), s.Height(60))
						switch surface {
						case "paper":
							tok.Materials.PaperCapsule.Apply(capsule)
						case "glass":
							tok.Materials.GlassCapsule.Apply(capsule)
						}
						capsule.Children(func() {
							ui.Box().Style(s.Width(60), s.Height(60), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								TileGlyph(IconSlidersHorizontal, TileSpec{Color: tok.Colors.Ink2, Selected: true})
							})
						})
					})
				}, 60, 60, 2, ui.TesterOptions{Dark: dark})
			}
			for _, surface := range []string{"paper", "glass", "scenery"} {
				img := render(surface)
				face := img.RGBAAt(44, 60)
				if face == img.RGBAAt(10, 10) {
					t.Errorf("%s dark=%v %s: selected tile did not composite over its surface", space.Name, dark, surface)
				}
				if got := vectorContrast(tok.Colors.OnAccent, s.RGB(face.R, face.G, face.B)); got < 3 {
					t.Errorf("%s dark=%v %s: composited OnAccent/face contrast = %.2f:1, want at least 3:1", space.Name, dark, surface, got)
				}
				solidGlyph := 0
				on := uiColorToRGBA(tok.Colors.OnAccent)
				for y := 46; y < 76; y++ {
					for x := 46; x < 76; x++ {
						if img.RGBAAt(x, y) == on {
							solidGlyph++
						}
					}
				}
				if solidGlyph == 0 {
					t.Errorf("%s dark=%v %s: selected Bold glyph is missing", space.Name, dark, surface)
				}
			}
		}
	}
}

func TestTileGlyphHasNoOuterShadow(t *testing.T) {
	tok := Resolve(DefaultSpace, false)
	img := iconSheetImage(t, func() {
		SetTheme(DefaultSpace, false)
		ui.Box().Style(s.Width(28), s.Height(28), s.Background(tok.Colors.Paper)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(4), s.Left(4)).Children(func() {
				TileGlyph(IconCommand, TileSpec{Color: tok.Colors.Ink2, Selected: true})
			})
		})
	}, 28, 28, 2, ui.TesterOptions{})
	background := uiColorToRGBA(tok.Colors.Paper)
	for y := 0; y < 56; y++ {
		for x := 0; x < 56; x++ {
			if x >= 8 && x < 48 && y >= 8 && y < 48 {
				continue
			}
			if got := img.RGBAAt(x, y); got != background {
				t.Fatalf("outer pixel (%d,%d) = %v, want unshadowed background %v", x, y, got, background)
			}
		}
	}
}

func channelDelta(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func dominantRegionInk(img *image.RGBA, bounds image.Rectangle) color.RGBA {
	counts := map[color.RGBA]int{}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			counts[img.RGBAAt(x, y)]++
		}
	}
	var background color.RGBA
	backgroundCount := 0
	for c, count := range counts {
		if count > backgroundCount {
			background, backgroundCount = c, count
		}
	}
	var ink color.RGBA
	inkCount := 0
	for c, count := range counts {
		distance := channelDelta(c.R, background.R) + channelDelta(c.G, background.G) + channelDelta(c.B, background.B)
		if distance > 36 && count > inkCount {
			ink, inkCount = c, count
		}
	}
	return ink
}

func TestDisabledMenuIconAndTextShareOpacity(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := Resolve(DefaultSpace, dark)
		open := ui.NewSignal(true)
		app := ui.NewTesterWith(func() {
			SetTheme(DefaultSpace, dark)
			ui.Box().Style(s.Width(280), s.Height(100), s.Background(tok.Colors.Paper)).Children(func() {
				Menu(open, func(menu *MenuBuilder) {
					menu.Item(MenuItemSpec{Label: "Disabled action", Icon: IconCopy, Disabled: true})
				})
			})
		}, 280, 100, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceTransparency: true}})
		app.SetScale(2)
		app.Frame()
		item, ok := app.AccessByRole(ui.RoleMenuItem, "Disabled action")
		if !ok {
			t.Fatal("disabled menu item is missing")
		}
		img := app.Image()
		x := 2 * (item.Bounds.X + Form.PadX)
		y := 2 * item.Bounds.Y
		height := 2 * item.Bounds.H
		icon := dominantRegionInk(img, image.Rect(int(x), int(y), int(x+2*IconSizes.M), int(y+height)))
		textX := x + 2*(IconSizes.M+Form.Gap)
		text := dominantRegionInk(img, image.Rect(int(textX), int(y), int(textX+140), int(y+height)))
		if icon != text {
			t.Errorf("dark=%v: disabled icon ink %v differs from adjacent text ink %v", dark, icon, text)
		}
	}
}

func TestDuotoneAccentInvariance(t *testing.T) {
	caller := s.Hex("#375A7F")
	background := s.Hex("#F4F1EB")
	render := func(space Space, dark bool) *image.RGBA {
		return iconSheetImage(t, func() {
			SetTheme(space, dark)
			ui.Box().Style(s.Width(float32(len(duotoneIcons))*16), s.Height(16), s.Background(background)).Children(func() {
				ui.Row().Children(func() {
					for _, icon := range duotoneIcons {
						Glyph(icon, 16, caller)
					}
				})
			})
		}, len(duotoneIcons)*16, 16, 2, ui.TesterOptions{Dark: dark})
	}
	for _, dark := range []bool{false, true} {
		base := render(DefaultSpace, dark)
		for _, space := range Spaces {
			got := render(space, dark)
			if !bytes.Equal(got.Pix, base.Pix) {
				t.Errorf("%s dark=%v: changing Accent changed an unselected caller-tinted rendering", space.Name, dark)
			}
		}
	}
}
