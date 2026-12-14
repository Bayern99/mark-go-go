package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	tileSize      = IconSizes.L
	tileGlyphSize = IconSizes.S
)

const tileHairline = 0.5

type TileSpec struct {
	Color              s.Color
	Selected, Disabled bool
}

type tilePart int

const (
	tileFace tilePart = iota
	tileHairlinePart
	tileHighlight
	tileBoldGlyph
)

func tileGlyphParts(icon Icon) []tilePart {
	if !icon.SupportsTile() {
		return nil
	}
	return []tilePart{tileFace, tileHairlinePart, tileHighlight, tileBoldGlyph}
}

func desaturateColor(c s.Color) s.Color {
	l := uint8(0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B) + 0.5)
	return s.RGBA(l, l, l, float32(c.A)/255)
}

var (
	tileFallbackStyle = s.Of(s.Width(tileSize), s.Height(tileSize), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	tileBoxStyle      = s.Of(s.Width(tileSize), s.Height(tileSize), s.Radius(Radii.S), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
)

func TileGlyph(icon Icon, spec TileSpec) ui.Element {
	if !icon.SupportsTile() {
		box := ui.Box().Style(tileFallbackStyle).AccessHidden(true)
		box.Children(func() {
			GlyphWith(icon, IconSizes.M, GlyphSpec{Color: spec.Color, Disabled: spec.Disabled})
		})
		return box
	}
	c := ui.Current()
	box := ui.Box().Style(tileBoxStyle).AccessHidden(true)
	box.Children(func() {
		ui.Show(func() bool { return c.Preferences().HighContrast }, func() {
			GlyphWith(icon, IconSizes.M, GlyphSpec{Color: spec.Color, Disabled: spec.Disabled})
		})
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 || p.Preferences().HighContrast {
			return
		}
		tok := TokensIn(p)
		dark := tok.Dark
		face := vrect(r.X, r.Y, tileSize, tileSize, Radii.S)
		for _, part := range tileGlyphParts(icon) {
			switch part {
			case tileFace:
				mixAmt := float32(0.06)
				if dark {
					mixAmt = 0.10
				}
				top := tok.Colors.Paper.Mix(tok.Colors.Ink, mixAmt)
				bottom := top
				if spec.Selected {
					top = tok.Colors.Accent.MixOklab(white(1), 0.08)
					bottom = tok.Colors.Accent.MixOklab(black(1), 0.08)
				}
				if spec.Disabled {
					top = desaturateColor(top)
					bottom = desaturateColor(bottom)
				}
				p.FillPathGradient(face, ui.LinearGradient{From: top, To: bottom, Angle: 180, Oklab: true})
			case tileHairlinePart:
				edge := black(0.10)
				if dark {
					edge = white(0.10)
				}
				inset := float32(tileHairline / 2)
				outline := vrect(r.X+inset, r.Y+inset, tileSize-2*inset, tileSize-2*inset, Radii.S-inset)
				p.StrokePath(outline, tileHairline, edge)
			case tileHighlight:
				alpha := float32(0.25)
				if dark {
					alpha = 0.12
				}
				p.ClipPath(face, func() {
					p.FillPath(vrect(r.X, r.Y, tileSize, 1, 0), white(alpha))
				})
			case tileBoldGlyph:
				ink := tok.Colors.Ink2
				if spec.Selected {
					ink = tok.Colors.OnAccent
				}
				scale := tileGlyphSize / vectorViewBox
				off := (tileSize - tileGlyphSize) / 2
				transform := ui.Scaling(scale, scale).Then(ui.Translation(r.X+off, r.Y+off))
				if icon.Mirror {
					transform = ui.Translation(vectorViewBox, 0).Then(ui.Scaling(-1, 1)).
						Then(ui.Scaling(scale, scale)).Then(ui.Translation(r.X+off, r.Y+off))
				}
				p.Transform(transform.Around(0, 0), func() {
					p.FillPath(icon.Vector.bold, ink)
				})
			}
		}
	})
	return box
}
