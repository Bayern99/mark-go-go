//go:build premerge && !race

package portrait

import (
	"bytes"
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
