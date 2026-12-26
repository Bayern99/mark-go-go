package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func MaterialRoles() ui.Element {
	c := ui.Current()
	root := ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(32, 44),
		s.Gap(22),
		portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
			return tok.Space.Scenery(tok.Dark).Attr(false)
		}),
	)
	root.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				materialNote("Portrait Visual Gallery")
				ui.Text("Material roles").Style(portrait.Type.Display.Attr(), s.TextColor(s.Palette.Text)).Role(ui.RoleHeading)
			})
			ui.Column().Style(s.Align(s.End), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					tok := portrait.TokensOf(c)
					appearance := "Light"
					if tok.Dark {
						appearance = "Dark"
					}
					return tok.Space.Label + " · " + appearance
				}).Style(portrait.Type.UI.Attr(), s.FontWeight(500), s.TextColor(s.Palette.Text))
				ui.Text(func() string {
					return portrait.TokensOf(c).Space.Element
				}).Style(portrait.Type.Meta.Attr(), portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }))
			})
		})
		materialPanel(false, func() {
			portrait.GroupHeading("Card and relief reference")
			materialPair(func() {
				portrait.SettingsCardGroup("Card", materialRows)
			}, func() {
				portrait.GroupHeading("Raised reference")
				ref := ui.Column().Style(s.Width(s.Fill), s.Radius(portrait.Radii.L), portrait.SurfaceStyle(func(t *portrait.Tokens) portrait.Surface { return t.Materials.Raised }))
				ref.Children(func() {
					materialExampleRow("Reading", "Text size and line width")
					ui.Box().Style(s.Width(s.Fill), s.Height(portrait.Hairline), portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Line }))
					materialExampleRow("Markdown source", "Code size and line numbers")
				})
			})
		})
		materialPair(func() {
			materialPanel(false, func() {
				portrait.GroupHeading("Selected on paper")
				materialSelection("Paper selection", func(t *portrait.Tokens) portrait.Surface { return t.Materials.PaperCapsule })
			})
		}, func() {
			materialPanel(true, func() {
				portrait.GroupHeading("Selected on glass")
				materialSelection("Glass selection", func(t *portrait.Tokens) portrait.Surface { return t.Materials.GlassCapsule })
			})
		})
		materialPanel(false, func() {
			portrait.GroupHeading("Text buttons")
			ui.Row().Style(s.Gap(28)).Children(func() {
				ui.Column().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
					materialNote("Primary · AccentRaised")
					portrait.ButtonWith("Open Folder", "Open Folder", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large, Leading: portrait.IconFolderOpen})
				})
				ui.Column().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
					materialNote("Secondary · Raised")
					portrait.ButtonWith("Cancel", "Cancel", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Large})
				})
			})
		})
	})
	return root
}

func materialPanel(glass bool, build func()) ui.Element {
	panel := ui.Column().Style(s.Width(s.Fill), s.Padding(18, 22), s.Gap(12), s.Radius(portrait.Radii.L))
	if glass {
		portrait.ApplyGlass(panel, func(t *portrait.Tokens) portrait.Glass { return t.Materials.Glass })
	} else {
		panel.Style(portrait.SurfaceStyle(func(t *portrait.Tokens) portrait.Surface { return t.Materials.Page }))
	}
	return panel.Children(build)
}

func materialPair(left, right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
		colStyle := s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(portrait.Settings.HeadingGap))
		ui.Column().Style(colStyle).Children(left)
		ui.Column().Style(colStyle).Children(right)
	})
}

func materialRows(rows *portrait.Rows) {
	rows.Row(portrait.RowSpec{Title: "Reading", Description: "Text size and line width"}, nil)
	rows.Row(portrait.RowSpec{Title: "Markdown source", Description: "Code size and line numbers"}, nil)
}

func materialExampleRow(title, detail string) {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(portrait.Settings.Row), s.Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX), s.Justify(s.Center), s.Gap(portrait.Form.HelpGap)).Children(func() {
		portrait.Label(title)
		portrait.Caption(detail)
	})
}

func materialSelection(name string, surface func(*portrait.Tokens) portrait.Surface) {
	row := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Radius(portrait.Radii.M), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), portrait.SurfaceStyle(surface)).
		Role(ui.RoleGroup).Label(name)
	row.Children(func() {
		portrait.Glyph(portrait.IconCheck, portrait.IconSizes.M, s.Palette.Accent)
		portrait.Label("Field notes").Style(s.Grow(1))
		materialNote("Current document")
	})
}

func materialNote(label string) ui.Element {
	return ui.Text(label).Style(portrait.Type.Meta.Attr(), portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }))
}
