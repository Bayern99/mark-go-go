package portrait

import "github.com/egoist/mygo/ui"

// SpaceCard is the shared Wu Xing preview and selection control. Without a
// plate it keeps the original gradient preview.
func SpaceCard(c *ui.Context, space Space, selected, dark bool) ui.Element {
	return SpaceCardWithPlate(c, space, selected, dark, nil)
}

// SpaceCardWithPlate adds a pre-generated photographic thumbnail to the
// preview. The name, Chinese element, colour swatches and selection mark stay
// outside the photograph.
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
		if plate != nil && space.Polarity == PolarityHarmony {
			ui.Row(c).FillWidth().MinWidth(0).Gap(Form.PadX).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(Settings.SpaceBannerWidth).Height(Settings.SpaceBannerHeight).Radius(Radii.M).Clip().Shrink(0).Children(func() {
					ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).IgnoreInput(true).AccessHidden(true)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(Form.Gap).Children(func() {
					ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(Form.Gap).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							Label(c, space.Label).FontWeight(600).FillWidth().MinWidth(0).MaxLines(1).Ellipsis("…")
							Caption(c, space.Element).FillWidth().MinWidth(0).MaxLines(1).Ellipsis("…")
						})
						if selected {
							Glyph(c, IconCheckCircle, IconSizes.M, Colors.Accent).Shrink(0)
						}
					})
					spaceCardSwatches(c, sc)
				})
			})
			return
		}
		ui.Column(c).FillWidth().MinWidth(0).Gap(Form.Gap).Children(func() {
			if plate != nil {
				ui.Box(c).FillWidth().MinWidth(0).Height(Settings.SpacePlatePreview).Radius(Radii.M).Clip().Children(func() {
					ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).IgnoreInput(true).AccessHidden(true)
				})
			} else {
				preview := ui.Row(c).FillWidth().MinWidth(0).Height(Settings.SpacePreview).Padding(Form.PopoverPad).Gap(Form.Gap).Radius(Radii.M).Clip().AlignItems(ui.Center)
				space.Preview(preview, dark)
				preview.Children(func() {
					ui.Box(c).Size(IconSizes.XS, IconSizes.XS).Radius(Radii.Pill).Background(sc.Mark).Shrink(0).ZIndex(1)
					ui.Row(c).Grow(1).MinWidth(0).FillHeight().Radius(Radii.S).Background(sc.Paper).Padding(0, Form.PadX).AlignItems(ui.Center).ZIndex(1).Children(func() {
						ui.Box(c).Size(IconSizes.L+Form.PopoverPad/2, Form.PopoverPad-1).Radius(Radii.Pill).Background(sc.Accent)
					})
				})
			}
			ui.Column(c).FillWidth().MinWidth(0).Gap(Form.HelpGap).Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(Form.Gap).Children(func() {
					Label(c, space.Label).FontWeight(600).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
					if selected {
						Glyph(c, IconCheckCircle, IconSizes.M, Colors.Accent).Shrink(0)
					}
				})
				Caption(c, space.Element).FillWidth().MinWidth(0).MaxLines(1).Ellipsis("…")
				if plate != nil {
					spaceCardSwatches(c, sc)
				}
			})
		})
	})
	return card
}

func spaceCardSwatches(c *ui.Context, sc Scheme) {
	ui.Row(c).FillWidth().Gap(Form.PopoverGap).AlignItems(ui.Center).AccessHidden(true).Children(func() {
		ui.Box(c).Size(IconSizes.S, Form.Gap+Form.HelpGap).Radius(Radii.XS).Background(sc.Paper).Border(Editor.Hairline, Colors.Line).Shrink(0)
		ui.Box(c).Size(Form.Gap+Form.HelpGap, Form.Gap+Form.HelpGap).Radius(Radii.Pill).Background(sc.Mark).Shrink(0)
		ui.Box(c).Size(IconSizes.M, Form.PopoverPad-1).Radius(Radii.Pill).Background(sc.Accent).Shrink(0)
	})
}
