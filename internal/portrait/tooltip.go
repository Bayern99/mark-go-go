package portrait

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	tooltipShadows   = Shadows{out(0, 2, 8, 0, black(0.2))}
	tooltipBaseStyle = s.Of(
		s.MaxWidth(Form.MenuMax),
		s.Padding(Form.LabelGap, Form.PadX),
		s.Radius(Radii.S),
		Type.Meta.Attr(),
		tooltipShadows.Attr(),
	)
	tooltipRowStyle = s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))
)

func Tooltip(anchor ui.Element, text string, keys ...string) ui.Element {
	if text == "" {
		return anchor
	}
	description := text
	if len(keys) != 0 {
		description += " (" + strings.Join(keys, " ") + ")"
	}
	ui.TooltipBase(anchor, description, func(tip ui.Element) {
		tip.Label(text).Style(tooltipStyle(anchor))
		tip.Children(func() {
			if len(keys) == 0 {
				ui.Text(text)
				return
			}
			ui.Row().Style(tooltipRowStyle).Children(func() {
				ui.Text(text).Style(s.MinWidth(0))
				Kbd(keys...).Style(s.NoShrink(true))
			})
		})
	})
	return anchor
}

func DynamicTooltip(anchor ui.Element, text func() string) ui.Element {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Label(text).Style(tooltipStyle(anchor))
		tip.Children(func() {
			ui.Text(text)
		})
	})
	return anchor
}

func tooltipStyle(anchor ui.Element) s.Attr {
	return s.Of(tooltipBaseStyle, DynamicStyle(func(tok *Tokens) s.Attr {
		fill, ink := tok.Theme.Inverse, tok.Theme.InverseText
		if !fill.IsSet() || fill == s.Transparent {
			fill = tok.Colors.Ink
		}
		if !ink.IsSet() || ink == s.Transparent {
			ink = tok.Colors.Paper
		}
		return s.Of(s.Background(fill), s.TextColor(ink))
	}), Overlays.Tooltip.AttrFunc(anchor.FocusVisible))
}
