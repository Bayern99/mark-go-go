package portrait

import "github.com/egoist/mygo/ui"

type GroupBuilder struct {
	add func(ui.Element)
}

func (g *GroupBuilder) Add(button ui.Element) ui.Element {
	if g.add != nil {
		g.add(button)
	}
	return button
}

func Group(c *ui.Context, label string, build func(*GroupBuilder)) ui.Element {
	group := ui.Row(c).Role(ui.RoleGroup).Label(label).AlignItems(ui.Stretch).Radius(Radii.M).Border(1, Colors.LineStrong).Clip()
	var buttons []ui.Element
	builder := &GroupBuilder{add: func(button ui.Element) { buttons = append(buttons, button) }}
	group.Children(func() { build(builder) })
	for i, button := range buttons {
		button.NoShadow().BorderWidth(0)
		switch {
		case len(buttons) == 1:
			button.Radius(Radii.M)
		case i == 0:
			button.Radius(Radii.M, 0, 0, Radii.M)
		case i == len(buttons)-1:
			button.Radius(0, Radii.M, Radii.M, 0)
		default:
			button.Radius(0)
		}
		if i > 0 {
			button.BorderWidth(0, 0, 0, 1).BorderColor(Colors.LineStrong)
		}
	}
	return group
}
