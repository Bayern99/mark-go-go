package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type GroupBuilder struct {
	add func(ui.Element)
}

func (g *GroupBuilder) Add(button ui.Element) ui.Element {
	if g.add != nil {
		g.add(button)
	}
	return button
}

var (
	groupRootStyle     = s.Of(s.Align(s.Stretch), s.Radius(Radii.M), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	groupButtonReset   = s.Of(s.Shadow(s.BoxShadow{}), s.BorderWidth(0))
	groupRadiusOnly    = s.Radius(Radii.M)
	groupRadiusFirst   = s.Radius(Radii.M, 0, 0, Radii.M)
	groupRadiusLast    = s.Radius(0, Radii.M, Radii.M, 0)
	groupRadiusMiddle  = s.Radius(0)
	groupButtonDivider = s.Of(s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border))
)

func Group(label string, build func(*GroupBuilder)) ui.Element {
	group := ui.Row().Role(ui.RoleGroup).Label(label).Style(groupRootStyle)
	var buttons []ui.Element
	builder := &GroupBuilder{add: func(button ui.Element) { buttons = append(buttons, button) }}
	group.Children(func() { build(builder) })
	for i, button := range buttons {
		button.Style(groupButtonReset)
		switch {
		case len(buttons) == 1:
			button.Style(groupRadiusOnly)
		case i == 0:
			button.Style(groupRadiusFirst)
		case i == len(buttons)-1:
			button.Style(groupRadiusLast)
		default:
			button.Style(groupRadiusMiddle)
		}
		if i > 0 {
			button.Style(groupButtonDivider)
		}
	}
	return group
}
