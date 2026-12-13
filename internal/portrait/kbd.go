package portrait

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	kbdGroupStyle = s.Of(s.Gap(3), s.Align(s.Center), s.MinWidth(0))
	kbdCapBase    = s.Of(s.Height(Sizes.Compact), s.MinWidth(Sizes.Compact), s.Padding(0, 4), s.Radius(Radii.S), s.BorderWidth(0.5), s.Align(s.Center), s.Justify(s.Center))
	kbdTextBase   = s.Of(Type.Meta.Attr(), s.MaxLines(1))
)

func Kbd(keys ...string) ui.Element {
	c := ui.Current()
	group := ui.Row().Style(kbdGroupStyle).Role(ui.RoleText).Label(strings.Join(keys, " "))
	capStyle := s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		ink, fill := tok.Colors.Ink3, tok.Colors.Fill
		base := s.Of(s.Background(fill), s.BorderColor(ink.Alpha(0.35)))
		if fill.A != 0 && !c.Preferences().HighContrast {
			return s.Of(base, s.Shadow(s.BoxShadow{Y: -1, Color: ink.Alpha(0.15), Inset: true}))
		}
		return base
	})
	group.Children(func() {
		for _, key := range keys {
			cap := ui.Row().Style(kbdCapBase, capStyle).Role(ui.RoleNone)
			cap.Children(func() {
				ui.Text(key).Style(kbdTextBase, s.TextColor(s.Palette.TextMuted))
			})
		}
	})
	return group
}

func KbdTint(ink, fill s.Color, keys ...string) ui.Element {
	c := ui.Current()
	group := ui.Row().Style(kbdGroupStyle).Role(ui.RoleText).Label(strings.Join(keys, " "))
	base := s.Of(s.Background(fill), s.BorderColor(ink.Alpha(0.35)))
	withShadow := s.Of(base, s.Shadow(s.BoxShadow{Y: -1, Color: ink.Alpha(0.15), Inset: true}))
	capStyle := s.Dynamic(func() s.Attr {
		if fill.A != 0 && !c.Preferences().HighContrast {
			return withShadow
		}
		return base
	})
	group.Children(func() {
		for _, key := range keys {
			cap := ui.Row().Style(kbdCapBase, capStyle).Role(ui.RoleNone)
			cap.Children(func() {
				ui.Text(key).Style(kbdTextBase, s.TextColor(ink))
			})
		}
	})
	return group
}

func KbdDynamic(colors func(*Tokens) (ink, fill s.Color), keys ...string) ui.Element {
	c := ui.Current()
	group := ui.Row().Style(kbdGroupStyle).Role(ui.RoleText).Label(strings.Join(keys, " "))
	capStyle := s.Dynamic(func() s.Attr {
		ink, fill := colors(TokensOf(c))
		base := s.Of(s.Background(fill), s.BorderColor(ink.Alpha(0.35)))
		if fill.A != 0 && !c.Preferences().HighContrast {
			return s.Of(base, s.Shadow(s.BoxShadow{Y: -1, Color: ink.Alpha(0.15), Inset: true}))
		}
		return base
	})
	textColor := ColorStyle(func(tok *Tokens) s.Color {
		ink, _ := colors(tok)
		return ink
	})
	group.Children(func() {
		for _, key := range keys {
			cap := ui.Row().Style(kbdCapBase, capStyle).Role(ui.RoleNone)
			cap.Children(func() {
				ui.Text(key).Style(kbdTextBase, textColor)
			})
		}
	})
	return group
}
