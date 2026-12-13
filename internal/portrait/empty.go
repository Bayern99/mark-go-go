package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type EmptySpec struct {
	Icon        Icon
	Title       string
	Description string
	Action      func() ui.Element
}

var (
	emptyRootStyle  = s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))
	emptyMediaBase  = s.Of(s.Width(Sizes.Large), s.Height(Sizes.Large), s.Radius(Radii.M), s.Align(s.Center), s.Justify(s.Center))
	emptyTitleStyle = s.Of(Type.Small.Attr(), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Width(s.Fill), s.MinWidth(0), s.Wrap(true), s.TextAlign(s.Center))
	emptyDescStyle  = s.Of(Type.Meta.Attr(), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.MinWidth(0), s.Wrap(true), s.TextAlign(s.Center))
)

func Empty(spec EmptySpec) ui.Element {
	e := ui.Column().Style(emptyRootStyle).
		Role(ui.RoleGroup).Label(spec.Title).Description(spec.Description)
	e.Children(func() {
		if spec.Icon.Glyph != "" {
			media := ui.Row().Style(emptyMediaBase, BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Fill })).Role(ui.RoleNone)
			media.Children(func() { Glyph(spec.Icon, Type.Reading.Size, s.Palette.TextMuted) })
		}
		if spec.Title != "" {
			ui.Text(spec.Title).Style(emptyTitleStyle)
		}
		if spec.Description != "" {
			ui.Text(spec.Description).Style(emptyDescStyle)
		}
		if spec.Action != nil {
			spec.Action()
		}
	})
	return e
}
