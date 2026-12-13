package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	collapsible        float32 = 0
	scrollContentInset float32 = 3
)

var (
	panelBaseStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(portrait.Shell.PageInset),
		s.Gap(6),
		s.Radius(portrait.Shell.PageRadius),
		s.Overflow(s.Clip),
	)
	panelDockedPadStyle = s.Padding(hairlineHeight, portrait.Shell.PageInset, portrait.Shell.PageInset, portrait.Shell.PageInset)
	paperPageBaseStyle  = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Radius(portrait.Shell.PageRadius),
		s.Overflow(s.Clip),
	)
)

func panel(docked bool) ui.Element {
	e := ui.Column().Style(panelBaseStyle)
	if docked {
		e.Style(panelDockedPadStyle, portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface {
			return tok.Materials.Page
		}))
	}
	return e
}

func paperPage() ui.Element {
	return ui.Column().Style(paperPageBaseStyle, portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface {
		return tok.Materials.Page
	}))
}

func toneAlert(c *ui.Context, tone func(*portrait.Tokens) portrait.Tone, title, body string) {
	ui.Dynamic(func() {
		portrait.Alert(tone(portrait.TokensOf(c)), title, body)
	})
}

func tokensPeek(c *ui.Context) *portrait.Tokens {
	return ui.Untrack(func() *portrait.Tokens { return portrait.TokensOf(c) })
}

func themeDark(c *ui.Context) bool {
	return portrait.TokensOf(c).Dark
}

var (
	dynamicTooltipShadows = portrait.Shadows{{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}}
	dynamicTooltipStyle   = s.Of(
		s.MaxWidth(portrait.Form.MenuMax),
		s.Padding(portrait.Form.LabelGap, portrait.Form.PadX),
		s.Radius(portrait.Radii.S),
		portrait.Type.Meta.Attr(),
		dynamicTooltipShadows.Attr(),
	)
)

func dynamicTooltip(anchor ui.Element, text func() string) ui.Element {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Label(text).Style(dynamicTooltipStyle, portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
			fill, ink := tok.Theme.Inverse, tok.Theme.InverseText
			if !fill.IsSet() || fill == s.Transparent {
				fill = tok.Colors.Ink
			}
			if !ink.IsSet() || ink == s.Transparent {
				ink = tok.Colors.Paper
			}
			return s.Of(s.Background(fill), s.TextColor(ink))
		}), portrait.Overlays.Tooltip.AttrFunc(anchor.FocusVisible))
		tip.Children(func() {
			ui.Text(text)
		})
	})
	return anchor
}

const scrollEdgeFade float32 = 0.02

func applyScrollEdgeMask(el ui.Element, angle float32, scroll *ui.ScrollState) ui.Element {
	if scroll == nil {
		return el
	}
	c := ui.Current()
	ui.Effect(func() {
		topFade := scroll.Y() > 1
		bottomFade := scroll.MaxY()-scroll.Y() > 1
		if !topFade && !bottomFade {
			el.Mask()
			return
		}
		tok := portrait.TokensOf(c)
		el.Mask(ui.Mask{Image: scrollEdgeMask(angle, tok.Colors.Paper, topFade, bottomFade)})
	})
	return el
}

type scrollMaskKey struct {
	angle      float32
	paper      s.Color
	topFade    bool
	bottomFade bool
}

var scrollMaskCache = map[scrollMaskKey]ui.LinearGradient{}

func scrollEdgeMask(angle float32, paper s.Color, topFade, bottomFade bool) ui.LinearGradient {
	k := scrollMaskKey{angle: angle, paper: paper, topFade: topFade, bottomFade: bottomFade}
	if cached, ok := scrollMaskCache[k]; ok {
		return cached
	}
	if len(scrollMaskCache) >= 64 {
		clear(scrollMaskCache)
	}
	top, bottom := float32(0), float32(1)
	if topFade {
		top = scrollEdgeFade
	}
	if bottomFade {
		bottom = 1 - scrollEdgeFade
	}
	grad := ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
		{Color: s.Transparent, At: 0},
		{Color: paper, At: top},
		{Color: paper, At: bottom},
		{Color: s.Transparent, At: 1},
	}}
	scrollMaskCache[k] = grad
	return grad
}
