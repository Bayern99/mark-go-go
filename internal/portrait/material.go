package portrait

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Shadow struct {
	Inset              bool
	X, Y, Blur, Spread float32
	Color              s.Color
}

func (sh Shadow) BoxShadow() s.BoxShadow {
	return s.BoxShadow{Inset: sh.Inset, X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}
}

type Shadows []Shadow

func (sh Shadows) BoxShadows() []s.BoxShadow {
	if len(sh) == 0 {
		return nil
	}
	out := make([]s.BoxShadow, len(sh))
	for i := range sh {
		out[i] = sh[len(sh)-1-i].BoxShadow()
	}
	return out
}

func (sh Shadows) Attr() s.Attr {
	if len(sh) == 0 {
		return s.Shadow(s.BoxShadow{})
	}
	return s.Shadow(sh.BoxShadows())
}

func (sh Shadows) Apply(e ui.Element) ui.Element {
	return e.Style(sh.Attr())
}

type Surface struct {
	From, To s.Color
	Shadows  Shadows
	material ui.Material
}

func (sf Surface) Attr() s.Attr {
	if sf.From == sf.To {
		return s.Of(ui.GradientFill(nil), s.Background(sf.From), sf.Shadows.Attr())
	}
	return s.Of(ui.GradientFill(ui.LinearGradient{From: sf.From, To: sf.To, Angle: 180}), sf.Shadows.Attr())
}

func (sf Surface) Apply(e ui.Element) ui.Element {
	if sf.material != nil {
		return e.Material(sf.material).Style(sf.Shadows.Attr())
	}
	return e.Style(sf.Attr())
}

type Glass struct {
	Tint     s.Color
	Fallback s.Color
	Blur     float32
	Rim      Shadows
	optical  bool
}

type glassFill struct {
	Tint     s.Color
	Fallback s.Color
	Blur     float32
	optical  bool
}

type glassAttached struct {
	fill  glassFill
	inner ui.Material
}

func (g Glass) fill() glassFill {
	return glassFill{Tint: g.Tint, Fallback: g.Fallback, Blur: g.Blur, optical: g.optical}
}

func (g Glass) Material() ui.Material {
	return g.fill()
}

func (g Glass) Apply(e ui.Element) ui.Element {
	return e.Material(g.fill()).Style(g.Rim.Attr())
}

func ApplyGlass(e ui.Element, pick func(*Tokens) Glass) ui.Element {
	c := ui.Current()
	return e.MaterialFunc(func() ui.Material {
		return pick(TokensOf(c)).fill()
	}).Style(s.Dynamic(func() s.Attr {
		return pick(TokensOf(c)).Rim.Attr()
	}))
}

func (g Glass) AttachMaterial(el ui.Element) ui.Material {
	return g.fill().AttachMaterial(el)
}

func (g Glass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	g.fill().PaintMaterial(p, box, radii)
}

func (f glassFill) AttachMaterial(el ui.Element) ui.Material {
	if f.optical {
		return glassAttached{
			fill:  f,
			inner: glass.Glass{Style: glass.Regular, Tint: f.Tint}.AttachMaterial(el),
		}
	}
	return f
}

func (f glassFill) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if prefs := p.Preferences(); prefs.ReduceTransparency || prefs.HighContrast {
		f.paintFallback(p, box, radii)
		return
	}
	if f.optical {
		glass.Glass{Style: glass.Regular, Tint: f.Tint}.PaintMaterial(p, box, radii)
		return
	}
	glass.Blur{Radius: f.Blur}.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, f.Tint)
}

func (a glassAttached) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if prefs := p.Preferences(); prefs.ReduceTransparency || prefs.HighContrast {
		a.fill.paintFallback(p, box, radii)
		return
	}
	a.inner.PaintMaterial(p, box, radii)
}

func (f glassFill) paintFallback(p *ui.Painter, box ui.Rect, radii [4]float32) {
	fill := f.Fallback
	if !fill.IsSet() || fill == s.Transparent {
		fill = TokensIn(p).Colors.Paper
	}
	p.FillRadii(box, radii, fill)
}

type MaterialSet struct {
	Raised, RaisedHover, RaisedPress                   Surface
	AccentRaised, AccentRaisedHover, AccentRaisedPress Surface
	Card, PaperCapsule, GlassCapsule                   Surface
	Row, Sunken, Track, Sheet, Pop, Page               Surface
	Glass, GlassOverlay, Backdrop                      Glass
	GlassSelected, GlassHover, Echo                    s.Color
}

func in(x, y, blur, spread float32, c s.Color) Shadow {
	return Shadow{Inset: true, X: x, Y: y, Blur: blur, Spread: spread, Color: c}
}

func out(x, y, blur, spread float32, c s.Color) Shadow {
	return Shadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c}
}

func flat(c s.Color, shadows ...Shadow) Surface { return Surface{From: c, To: c, Shadows: shadows} }

func materialsFor(p Palette, dark bool) MaterialSet {
	glow := func(a float32) s.Color { return p.Accent.Alpha(a) }
	edge := func(a float32) s.Color { return p.Accent.Mix(black(1), 0.35).Alpha(a) }
	if !dark {
		glassSelected := white(0.85)
		return MaterialSet{
			Raised: Surface{From: p.Paper, To: p.Paper.Mix(p.Ink, 0.02), Shadows: Shadows{
				in(0, 1, 0.5, 0, white(0.90)), in(0, 0, 0, 0.5, black(0.11)), out(0, 1, 2, 0, black(0.05)), out(0, 2, 6, -2, black(0.04)),
			}},
			PaperCapsule: Surface{From: p.Paper, To: p.Paper.Mix(p.Ink, 0.012), Shadows: Shadows{
				in(0, 1, 0, 0, white(0.95)), in(0, 0, 0, 0.5, black(0.10)), out(0, 1.5, 4, -0.5, black(0.12)),
			}},
			RaisedHover: Surface{From: p.Paper, To: p.Paper.Mix(p.Ink, 0.015), Shadows: Shadows{
				in(0, 1, 0.5, 0, white(0.95)), in(0, 0, 0, 0.5, black(0.14)), out(0, 1, 3, 0, black(0.07)), out(0, 4, 10, -3, black(0.07)),
			}},
			RaisedPress: flat(p.Paper.Mix(p.Ink, 0.07),
				in(0, 1, 0.5, 0, s.Transparent), in(0, 0, 0, 0.5, black(0.18)), out(0, 0.5, 1, 0, black(0.03)), out(0, 0, 0, 0, s.Transparent)),
			AccentRaised: flat(p.Accent,
				in(0, 1, 0, 0, white(0.18)), in(0, 0, 0, 0.5, edge(0.5)), out(0, 1, 2, 0, glow(0.25)), out(0, 4, 12, -4, glow(0.35))),
			AccentRaisedHover: flat(p.Accent.Mix(p.OnAccent, 0.08),
				in(0, 1, 0, 0, white(0.22)), in(0, 0, 0, 0.5, edge(0.5)), out(0, 2, 4, 0, glow(0.28)), out(0, 6, 16, -4, glow(0.42))),
			AccentRaisedPress: flat(p.Accent.Mix(black(1), 0.1),
				in(0, 1, 2, 0, black(0.22)), in(0, 0, 0, 0.5, edge(0.55)), out(0, 0.5, 1, 0, glow(0.2)), out(0, 0, 0, 0, s.Transparent)),
			Card: Surface{From: p.Paper.Mix(p.Accent, 0.018), To: p.Paper.Mix(p.Accent, 0.035), Shadows: Shadows{
				in(0, 1, 0.5, 0, white(0.94)), in(0, 0, 0, 0.5, black(0.16)), out(0, 2, 6, -1, black(0.10)),
			}},
			Row:    flat(black(0.055)),
			Sunken: flat(black(0.05), in(0, 0, 0, 0.5, black(0.05))),
			Track:  flat(black(0.085)),
			Sheet: flat(p.Paper,
				in(0, 0, 0, 0.5, black(0.08)), out(0, 1, 2, 0, black(0.04))),
			Pop: flat(p.Paper,
				in(0, 0, 0, 0.5, black(0.10)), out(0, 4, 14, 0, black(0.08)), out(0, 18, 44, -10, black(0.16))),
			Page: flat(p.Paper,
				in(0, 0, 0, 0.5, black(0.10)), out(0, 1, 2, 0, black(0.05)), out(0, 6, 20, -6, black(0.10))),
			Glass: Glass{Fallback: p.Paper, optical: true, Rim: Shadows{
				out(0, 0, 0, 0.5, black(0.08)), out(0, 8, 32, -8, black(0.14))}},
			GlassOverlay: Glass{Fallback: p.Paper, optical: true, Rim: Shadows{
				out(0, 0, 0, 0.5, black(0.10)), out(0, 4, 12, 0, black(0.06)), out(0, 24, 60, -12, black(0.22))}},
			GlassSelected: glassSelected,
			GlassCapsule: flat(white(0.94),
				in(0, 1, 0, 0, white(0.95)), in(0, 0, 0, 0.5, black(0.10)), out(0, 1.5, 4, -0.5, black(0.10))),
			GlassHover: white(0.50),
			Echo:       white(0.50),
			Backdrop:   Glass{Tint: p.ModalScrim, Fallback: p.ModalScrim, Blur: 12},
		}
	}
	lift := func(t float32) s.Color { return p.Paper.Mix(p.Ink, t) }
	glassSelected := p.Paper.Alpha(0.85)
	return MaterialSet{
		Raised: Surface{From: lift(0.085), To: lift(0.055), Shadows: Shadows{
			in(0, 1, 0.5, 0, white(0.12)), in(0, 0, 0, 0.5, white(0.10)), out(0, 1, 2, 0, black(0.30)), out(0, 2, 6, -2, black(0.24)),
		}},
		PaperCapsule: Surface{From: lift(0.06), To: lift(0.03), Shadows: Shadows{
			in(0, 1, 0, 0, white(0.14)), in(0, 0, 0, 0.5, white(0.08)), out(0, 1.5, 4, -0.5, black(0.42)),
		}},
		RaisedHover: Surface{From: lift(0.115), To: lift(0.085), Shadows: Shadows{
			in(0, 1, 0.5, 0, white(0.16)), in(0, 0, 0, 0.5, white(0.14)), out(0, 1, 3, 0, black(0.34)), out(0, 4, 10, -3, black(0.30)),
		}},
		RaisedPress: Surface{From: lift(0.045), To: lift(0.035), Shadows: Shadows{
			in(0, 1, 0.5, 0, s.Transparent), in(0, 0, 0, 0.5, white(0.12)), out(0, 0.5, 1, 0, black(0.20)), out(0, 0, 0, 0, s.Transparent),
		}},
		AccentRaised: flat(p.Accent,
			in(0, 1, 0, 0, white(0.24)), in(0, 0, 0, 0.5, edge(0.6)), out(0, 1, 2, 0, black(0.30)), out(0, 4, 12, -4, glow(0.18))),
		AccentRaisedHover: flat(p.Accent.Mix(p.OnAccent, 0.08),
			in(0, 1, 0, 0, white(0.28)), in(0, 0, 0, 0.5, edge(0.6)), out(0, 2, 4, 0, black(0.34)), out(0, 6, 16, -4, glow(0.24))),
		AccentRaisedPress: flat(p.Accent.Mix(black(1), 0.1),
			in(0, 1, 2, 0, black(0.22)), in(0, 0, 0, 0.5, edge(0.65)), out(0, 0.5, 1, 0, black(0.20)), out(0, 0, 0, 0, s.Transparent)),
		Card: Surface{From: p.Paper.Mix(p.Accent, 0.095), To: p.Paper.Mix(p.Accent, 0.055), Shadows: Shadows{
			in(0, 1, 0.5, 0, white(0.12)), in(0, 0, 0, 0.5, white(0.05)), out(0, 2, 6, -1, black(0.40)),
		}},
		Row:    flat(white(0.075)),
		Sunken: flat(black(0.22), in(0, 0, 0, 0.5, white(0.08))),
		Track:  flat(white(0.07)),
		Sheet: flat(p.Paper,
			in(0, 0, 0, 0.5, white(0.10)), out(0, 1, 2, 0, black(0.24))),
		Pop: flat(lift(0.04),
			in(0, 1, 0.5, 0, white(0.12)), in(0, 0, 0, 0.5, white(0.06)), out(0, 4, 14, 0, black(0.30)), out(0, 18, 44, -10, black(0.50))),
		Page: flat(p.Paper,
			in(0, 1, 0.5, 0, white(0.08)), in(0, 0, 0, 0.5, white(0.04)), out(0, 1, 2, 0, black(0.30)), out(0, 6, 20, -6, black(0.36))),
		Glass: Glass{Tint: p.Paper.Alpha(0.72), Fallback: p.Paper, optical: true, Rim: Shadows{
			out(0, 0, 0, 0.5, black(0.40)), out(0, 8, 32, -8, black(0.40))}},
		GlassOverlay: Glass{Tint: p.Paper.Alpha(0.36), Fallback: p.Paper, optical: true, Rim: Shadows{
			out(0, 0, 0, 0.5, black(0.50)), out(0, 4, 12, 0, black(0.24)), out(0, 24, 60, -12, black(0.55))}},
		GlassSelected: glassSelected,
		GlassCapsule: Surface{From: white(0.10), To: white(0.065), Shadows: Shadows{
			in(0, 1, 0.5, 0, white(0.18)), in(0, 0, 0, 0.5, white(0.05)), out(0, 1.5, 4, -0.5, black(0.32)),
		}},
		GlassHover: white(0.06),
		Echo:       white(0.14),
		Backdrop:   Glass{Tint: p.ModalScrim, Fallback: p.ModalScrim, Blur: 12},
	}
}

func OpaqueFor(c *ui.Context) bool {
	p := c.Preferences()
	return p.ReduceTransparency || p.HighContrast
}

func Opaque() bool {
	return OpaqueFor(ui.Current())
}

func actionRelief(base feedback, primary, dark bool) feedback {
	lip, cast, highlight := float32(0.16), float32(0.14), float32(0.90)
	if dark {
		lip, cast, highlight = 0.42, 0.44, 0.14
	}
	if primary {
		lip, highlight = 0.30, 0.16
		if dark {
			lip, highlight = 0.42, 0.22
			base.hover.From = base.hover.From.Mix(white(1), 0.18)
			base.press.To = base.press.To.Mix(white(1), 0.07)
		} else {
			hoverFace := base.rest.From.Mix(base.ink, 0.012)
			base.hover.From, base.hover.To = hoverFace, base.rest.From
			base.press.From = base.press.From.Mix(black(1), 0.08)
		}
	} else {
		base.rest.To = base.rest.To.Mix(black(1), 0.022)
		base.press.From = base.press.From.Mix(black(1), 0.035)
	}
	shape := func(sf Surface, thickness, rise, blur, opacity, topAlpha float32) Surface {
		top := white(topAlpha)
		if topAlpha == 0 {
			top = black(lip * 0.55)
		}
		sf.Shadows = Shadows{
			in(0, 1, 0, 0, top),
			in(0, -thickness, 0.5, 0, black(lip)),
			out(0, rise, blur, -1, black(opacity)),
		}
		return sf
	}
	base.rest = shape(base.rest, 1.5, 2, 5, cast, highlight)
	base.hover = shape(base.hover, 1.5, 3, 6, cast+0.05, highlight)
	base.press = shape(base.press, 0.5, 0.5, 2, cast*0.4, 0)
	return base
}
