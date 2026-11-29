package portrait

import "github.com/egoist/mygo/ui"

// SpaceGridTokens sizes the compact two-dimensional Space picker.
type SpaceGridTokens struct {
	OptionWidth, OptionHeight float32
	Dot                       float32
}

var SpaceGrid = SpaceGridTokens{
	OptionWidth: 96, OptionHeight: 64,
	Dot: 16,
}

// SpaceGridOption is one directly selectable Wu Xing Space. Its accessible
// name stays distinct from the footer trigger while its description carries
// the Chinese element and character.
func SpaceGridOption(c *ui.Context, space Space, selected bool) ui.Element {
	option := ui.ButtonBase(c.Key("space-popover-"+space.Name)).Role(ui.RoleRadio).
		Label("Space: "+space.Label).Description(space.Element).AccessSelected(selected).
		Height(SpaceGrid.OptionHeight).Padding(Form.PopoverPad, Form.PopoverGap).Radius(Radii.M)
	if selected {
		option.Background(Colors.AccentSoft).Border(1.5, Colors.Accent)
	} else {
		option.Border(1, Colors.Line)
		RowHover(option, option.Hovered())
	}
	option.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(Form.PopoverGap).Children(func() {
			ui.Row(c).FillWidth().Height(SpaceGrid.Dot).AlignItems(ui.Center).Children(func() {
				space.Dot(ui.Box(c).Size(SpaceGrid.Dot, SpaceGrid.Dot).Radius(Radii.XS).AccessHidden(true))
				ui.Row(c).Grow(1)
				if selected {
					Glyph(c, IconCheck, IconSizes.XS, Colors.Accent).AccessHidden(true)
				}
			})
			Type.Meta.Apply(ui.Text(c, space.Label)).TextColor(Colors.Ink).MinWidth(0).MaxLines(1).Ellipsis("…")
			Type.Meta.Apply(ui.Text(c, space.Element)).TextColor(Colors.Ink2).MinWidth(0).MaxLines(1).Ellipsis("…")
		})
	})
	return option
}
