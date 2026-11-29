package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func MaterialRoles(c *ui.Context) ui.Element {
	space, dark := portrait.ActiveSpace()
	appearance := "Light"
	if dark {
		appearance = "Dark"
	}
	theme := portrait.Theme()
	return space.Paint(ui.Themed(c, &theme).FillWidth().Padding(32, 44).Gap(22), false).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				materialNote(c, "Portrait Visual Gallery")
				portrait.Type.Display.Apply(ui.Text(c, "Material roles")).TextColor(portrait.Colors.Ink).Role(ui.RoleHeading)
			})
			ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
				portrait.Label(c, space.Label+" · "+appearance)
				materialNote(c, space.Element)
			})
		})
		materialPanel(c, false, func() {
			portrait.GroupHeading(c, "Card and relief reference")
			materialPair(c, func() {
				portrait.SettingsCardGroup(c, "Card", materialRows)
			}, func() {
				portrait.GroupHeading(c, "Raised reference")
				ref := ui.Column(c).FillWidth().Radius(portrait.Radii.L)
				portrait.Materials.Raised.Apply(ref)
				ref.Children(func() {
					materialExampleRow(c, "Reading", "Text size and line width")
					ui.Box(c).FillWidth().Height(portrait.Editor.Hairline).Background(portrait.Colors.Line)
					materialExampleRow(c, "Markdown source", "Code size and line numbers")
				})
			})
		})
		materialPair(c, func() {
			materialPanel(c, false, func() {
				portrait.GroupHeading(c, "Selected on paper")
				materialSelection(c, "Paper selection", portrait.Materials.PaperCapsule)
			})
		}, func() {
			materialPanel(c, true, func() {
				portrait.GroupHeading(c, "Selected on glass")
				materialSelection(c, "Glass selection", portrait.Materials.GlassCapsule)
			})
		})
		materialPanel(c, false, func() {
			portrait.GroupHeading(c, "Text buttons")
			ui.Row(c).Gap(28).Children(func() {
				ui.Column(c).Gap(8).AlignItems(ui.Start).Children(func() {
					materialNote(c, "Primary · AccentRaised")
					portrait.ButtonWith(c, "Open Folder", "Open Folder", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large, Leading: portrait.IconFolderOpen})
				})
				ui.Column(c).Gap(8).AlignItems(ui.Start).Children(func() {
					materialNote(c, "Secondary · Raised")
					portrait.ButtonWith(c, "Cancel", "Cancel", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Large})
				})
			})
		})
	})
}

func materialPanel(c *ui.Context, glass bool, build func()) ui.Element {
	panel := ui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(portrait.Radii.L)
	if glass {
		portrait.Materials.Glass.Apply(panel)
	} else {
		portrait.Materials.Page.Apply(panel)
	}
	return panel.Children(build)
}

func materialPair(c *ui.Context, left, right func()) {
	ui.Row(c).FillWidth().Gap(20).Children(func() {
		for _, column := range []func(){left, right} {
			ui.Column(c).Basis(0).Grow(1).MinWidth(0).Gap(portrait.Settings.HeadingGap).Children(column)
		}
	})
}

func materialRows(rows *portrait.Rows) {
	rows.Row(portrait.RowSpec{Title: "Reading", Description: "Text size and line width"}, nil)
	rows.Row(portrait.RowSpec{Title: "Markdown source", Description: "Code size and line numbers"}, nil)
}

func materialExampleRow(c *ui.Context, title, detail string) {
	ui.Column(c).FillWidth().MinHeight(portrait.Settings.Row).Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX).
		Justify(ui.Center).Gap(portrait.Form.HelpGap).Children(func() {
		portrait.Label(c, title)
		portrait.Caption(c, detail)
	})
}

func materialSelection(c *ui.Context, name string, surface portrait.Surface) {
	row := ui.Row(c).FillWidth().Height(40).Radius(portrait.Radii.M).Padding(0, 12).Gap(8).
		AlignItems(ui.Center).Role(ui.RoleGroup).Label(name)
	surface.Apply(row).Children(func() {
		portrait.Glyph(c, portrait.IconCheck, portrait.IconSizes.M, portrait.Colors.Accent)
		portrait.Label(c, "Field notes").Grow(1)
		materialNote(c, "Current document")
	})
}

func materialNote(c *ui.Context, label string) ui.Element {
	return portrait.Type.Meta.Apply(ui.Text(c, label)).TextColor(portrait.Colors.Ink2)
}
