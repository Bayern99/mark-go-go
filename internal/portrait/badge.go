package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	badgeBaseStyle = s.Of(s.Height(Sizes.Compact), s.Padding(0, 7), s.Gap(4), s.Radius(Radii.Pill), s.BorderWidth(0.5), s.Align(s.Center), s.MinWidth(0))
	badgeTextStyle = s.Of(Type.Meta.Attr(), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
)

func Badge(text string, tone Tone) ui.Element {
	return badge(Icon{}, text, tone)
}

func BadgeLeadingIcon(icon Icon, text string, tone Tone) ui.Element {
	return badge(icon, text, tone)
}

func badge(icon Icon, text string, tone Tone) ui.Element {
	b := ui.Row().Style(badgeBaseStyle, s.Background(tone.Soft), s.BorderColor(tone.Border)).
		Role(ui.RoleText).Label(text)
	b.Children(func() {
		if icon.Glyph != "" {
			Glyph(icon, Type.Meta.Size, tone.Ink).Style(s.NoShrink(true))
		}
		ui.Text(text).Style(badgeTextStyle, s.TextColor(tone.Ink))
	})
	return b
}
