package portrait

import "github.com/egoist/mygo/ui"

// SpaceCard is the shared Wu Xing preview and selection control. Without a
// plate it keeps the original gradient preview.
func SpaceCard(c *ui.Context, space Space, selected, dark bool) ui.Element {
	return SpaceCardWithPlate(c, space, selected, dark, nil)
}

// SpaceCardWithPlate adds a pre-generated photographic thumbnail to the
// preview. The name, Chinese element and selection mark stay outside it.
func SpaceCardWithPlate(c *ui.Context, space Space, selected, dark bool, plate *ui.Bitmap) ui.Element {
	sc := space.In(dark)
	card := ui.ButtonBase(c.Key("settings-space-" + space.Name)).Label("Space: " + space.Label).AccessSelected(selected).
		Grow(1).MinWidth(0).Padding(Form.AreaPadY).Radius(Radii.L).Background(Colors.Paper)
	if selected {
		card.Border(1.5, Colors.Accent)
	} else {
		card.Border(1, Colors.Line)
		if card.Hovered() {
			card.Background(Colors.Fill)
		}
	}
	card.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(Form.Gap).Children(func() {
			previewHeight := Settings.SpacePreview
			if plate != nil {
				previewHeight = Settings.SpacePlatePreview
			}
			preview := ui.Row(c).FillWidth().MinWidth(0).Height(previewHeight).Padding(Form.PopoverPad).Gap(Form.Gap).Radius(Radii.M).Clip()
			if plate == nil {
				preview.AlignItems(ui.Center)
				space.Preview(preview, dark)
			} else {
				preview.AlignItems(ui.End)
			}
			preview.Children(func() {
				if plate != nil {
					ui.Image(c, plate).Absolute().Top(0).Right(0).Bottom(0).Left(0).
						Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).IgnoreInput(true).AccessHidden(true)
					ui.Row(c).Shrink(0).Height(Sizes.Compact).Radius(Radii.S).Background(sc.Paper).Border(1, Colors.Line).
						Padding(0, Form.PopoverPad).Gap(Form.Gap).AlignItems(ui.Center).ZIndex(1).Children(func() {
						ui.Box(c).Size(IconSizes.XS, IconSizes.XS).Radius(Radii.Pill).Background(sc.Mark).Shrink(0)
						ui.Box(c).Size(IconSizes.L, Form.PopoverPad-1).Radius(Radii.Pill).Background(sc.Accent).Shrink(0)
					})
					return
				}
				ui.Box(c).Size(IconSizes.XS, IconSizes.XS).Radius(Radii.Pill).Background(sc.Mark).Shrink(0).ZIndex(1)
				ui.Row(c).Grow(1).MinWidth(0).FillHeight().Radius(Radii.S).Background(sc.Paper).Padding(0, Form.PadX).AlignItems(ui.Center).ZIndex(1).Children(func() {
					ui.Box(c).Size(IconSizes.L+Form.PopoverPad/2, Form.PopoverPad-1).Radius(Radii.Pill).Background(sc.Accent)
				})
			})
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(Form.Gap).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					Label(c, space.Label).FontWeight(600).FillWidth().MinWidth(0).MaxLines(1).Ellipsis("…")
					Caption(c, space.Element).FillWidth().MinWidth(0).MaxLines(1).Ellipsis("…")
				})
				if selected {
					Glyph(c, IconCheckCircle, IconSizes.M, Colors.Accent).Shrink(0)
				}
			})
		})
	})
	return card
}
