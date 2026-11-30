package portrait

import "github.com/egoist/mygo/ui"

var (
	tileSize      = IconSizes.L
	tileGlyphSize = IconSizes.S
)

const tileHairline = 0.5

type TileSpec struct {
	Color              ui.Color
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

func desaturateColor(c ui.Color) ui.Color {
	l := uint8(0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B) + 0.5)
	return ui.RGBA(l, l, l, float32(c.A)/255)
}

func TileGlyph(c *ui.Context, icon Icon, spec TileSpec) ui.Element {
	if c.Preferences().HighContrast || !icon.SupportsTile() {
		box := ui.Box(c).Size(tileSize, tileSize).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).AccessHidden(true)
		box.Children(func() {
			GlyphWith(c, icon, IconSizes.M, GlyphSpec{Color: spec.Color, Disabled: spec.Disabled})
		})
		return box
	}
	box := ui.Box(c).Size(tileSize, tileSize).Radius(Radii.S).Shrink(0).AccessHidden(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		_, dark := ActiveSpace()
		face := vrect(r.X, r.Y, tileSize, tileSize, Radii.S)
		for _, part := range tileGlyphParts(icon) {
			switch part {
			case tileFace:
				mix := float32(0.06)
				if dark {
					mix = 0.10
				}
				top := Colors.Paper.Mix(Colors.Ink, mix)
				bottom := top
				if spec.Selected {
					top = Colors.Accent.MixOklab(white(1), 0.08)
					bottom = Colors.Accent.MixOklab(black(1), 0.08)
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
				ink := Colors.Ink2
				if spec.Selected {
					ink = Colors.OnAccent
				}
				scale := tileGlyphSize / vectorViewBox
				off := (tileSize - tileGlyphSize) / 2
				transform := ui.Scaling(scale, scale).Then(ui.Translation(r.X+off, r.Y+off))
				if icon.Mirror {
					transform = ui.Translation(vectorViewBox, 0).Then(ui.Scaling(-1, 1)).
						Then(ui.Scaling(scale, scale)).Then(ui.Translation(r.X+off, r.Y+off))
				}
				p.Transform(transform, 0, 0, func() {
					p.FillPath(icon.Vector.bold, ink)
				})
			}
		}
	})
	return box
}
