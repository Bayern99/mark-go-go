package portrait

import "github.com/egoist/mygo/ui"

type RowSpec struct {
	Title, Description string
	Reset              func()
	Stacked            bool
	TitleAccessory     func()
}

type Rows struct {
	context func() *ui.Context
	first   bool
}

func SettingsCardGroup(c *ui.Context, title string, build func(*Rows)) ui.Element {
	return ui.Column(c).FillWidth().Gap(Settings.HeadingGap).Children(func() {
		if title != "" {
			GroupHeading(c, title)
		}
		card := RaisedCard(c).FillWidth().Clip()
		rows := Rows{context: func() *ui.Context { return c }, first: true}
		card.Children(func() { build(&rows) })
	})
}

type rowStack struct {
	stacked bool
	control float32
}

func (r *Rows) Row(spec RowSpec, control func()) ui.Element {
	c := r.context()
	if !r.first {
		ui.Box(c).FillWidth().Height(Editor.Hairline).Background(Colors.Line).AccessHidden(true)
	}
	r.first = false
	minHeight := Settings.RowCompact
	if spec.Description != "" {
		minHeight = Settings.Row
	}
	row := ui.Column(c).FillWidth().MinHeight(minHeight).Padding(Settings.RowPadY, Settings.RowPadX).
		Justify(ui.Center).Role(ui.RoleGroup).Label(spec.Title)
	state := ui.Local(row, "settings-row-stack", func() rowStack { return rowStack{} })
	stacked := spec.Stacked || state.stacked
	row.Children(func() {
		content := ui.Box(c.Key("row-content")).FillWidth()
		content.Children(func() {
			label := ui.Column(c.Key("row-label")).Grow(1).MinWidth(0).Gap(Form.HelpGap)
			if stacked && spec.TitleAccessory != nil {
				label.FillWidth()
			}
			label.Children(func() {
				title := func() {
					Label(c, spec.Title).MaxLines(2).Ellipsis("…")
					if spec.Reset != nil {
						reset := ButtonWith(c, "", "Reset "+spec.Title, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconArrowCounterClockwise})
						if reset.Clicked() {
							spec.Reset()
						}
					}
				}
				line := ui.Row(c).FillWidth().Gap(Form.Gap).AlignItems(ui.Center)
				if spec.TitleAccessory == nil {
					line.Children(title)
				} else {
					line.Wrap().Justify(ui.SpaceBetween).Children(func() {
						ui.Row(c).Gap(Form.Gap).AlignItems(ui.Center).Children(title)
						spec.TitleAccessory()
					})
				}
				if spec.Description != "" {
					Caption(c, spec.Description).MaxWidth(Settings.DescriptionMax).Wrap()
				}
			})
			if control != nil {
				holder := ui.Box(c.Key("row-holder"))
				if !spec.Stacked && !state.stacked {
					if w := holder.Bounds().W; w > 0 {
						state.control = w
					}
				}
				if !spec.Stacked {
					inner := row.Bounds().W - 2*Settings.RowPadX
					want := SettingsRowNeedsStack(c, spec.Title, state.control, inner)
					if state.stacked != want {
						state.stacked = want
						stacked = want
					}
				}
				if stacked {
					holder.Column().FillWidth().Gap(Form.Gap).AlignItems(ui.Start)
				} else {
					holder.Row().Shrink(0).AlignItems(ui.Center).Justify(ui.End)
				}
				holder.Children(control)
			}
		})
		if stacked {
			content.Column().Gap(Settings.RowPadY).AlignItems(ui.Start)
		} else {
			content.Row().Gap(Settings.RowGap).AlignItems(ui.Center)
		}
	})
	return row
}

func SettingsStatus(c *ui.Context, label string, tone Tone) ui.Element {
	ink, dot := Colors.Ink2, Colors.Ink3
	switch tone {
	case Tones.Success, Tones.Warning, Tones.Danger:
		ink, dot = tone.Ink, tone.Solid
	}
	return ui.Row(c).Gap(Form.HelpGap).AlignItems(ui.Center).Role(ui.RoleStatus).Label(label).Children(func() {
		ui.Box(c).Size(Settings.StatusDot, Settings.StatusDot).Radius(Radii.Pill).Background(dot).Shrink(0).AccessHidden(true)
		Type.Meta.Apply(ui.Text(c, label)).TextColor(ink).Wrap()
	})
}

type DisclosureSpec struct {
	Status  string
	Label   string
	Tone    Tone
	Leading Icon
	Instant bool
	Flush   bool
}

type disclosureKey struct{}

func Disclosure(c *ui.Context, title string, open *bool, spec DisclosureSpec, build func()) ui.Element {
	root := ui.Column(c).FillWidth()
	root.Children(func() {
		label := spec.Label
		if label == "" {
			label = title
		}
		trigger := ui.ButtonBase(c.Key("disclosure")).Role(ui.RoleDisclosure).Expanded(*open).
			FillWidth().Height(Sizes.Regular).Gap(Form.Gap).
			AlignItems(ui.Center).Label(label)
		if trigger.Clicked() {
			*open = !*open
			trigger.Expanded(*open)
		}
		var progress float32
		if spec.Instant || !Animates(c, c.KeyboardInput()) {
			progress = trigger.Jump(disclosureKey{}, flag(*open))
		} else {
			progress = trigger.AnimateTo(disclosureKey{}, flag(*open), disclosureSpring)
		}
		trigger.Children(func() {
			caret := Glyph(c, IconCaretRight, IconSizes.XS, Colors.Ink3)
			caret.TransformOrigin(0.5, 0.5).Rotate(90 * progress)
			if spec.Leading.Glyph != "" {
				Glyph(c, spec.Leading, IconSizes.M, Colors.Ink2)
			}
			Label(c, title).Grow(1).MaxLines(1).Ellipsis("…")
			if spec.Status != "" {
				if spec.Tone != (Tone{}) {
					Badge(c, spec.Status, spec.Tone)
				} else {
					Type.Meta.Apply(ui.Text(c, spec.Status)).TextColor(Colors.Ink3).MaxLines(1)
				}
			}
		})
		if *open || progress > 0 {
			clip := ui.Column(c.Key("disclosure-panel")).FillWidth().Shrink(0)
			var inner ui.Element
			clip.Children(func() {
				inner = ui.Column(c).FillWidth().Shrink(0).Gap(Form.Gap)
				if spec.Flush {
					inner.Padding(Form.Gap, 0, 0, 0)
				} else {
					inner.Padding(Form.AreaPadY, Form.PadX).PaddingStart(Form.PadX + Form.AreaPadY)
				}
				inner.Children(build)
			})
			if progress < 1 {
				clip.ClipY().Height(progress * inner.Bounds().H)
			}
		}
	})
	return root
}

func OutputBlock(c *ui.Context, title, value string) ui.Element {
	root := ui.Column(c).FillWidth().Radius(Radii.M).Clip().Background(Colors.Code).Border(Editor.Hairline, Colors.Line)
	root.Children(func() {
		ui.Row(c).FillWidth().Padding(Form.Gap, Form.PadX).AlignItems(ui.Center).Children(func() {
			Caption(c, title).Grow(1)
			copy := ButtonWith(c, "Copy", "Copy "+title, ButtonSpec{Look: ActionSecondary, Size: Sizes.Compact, Leading: IconCopy})
			if copy.Clicked() {
				c.WriteClipboard(value)
			}
		})
		ui.Scroll(c.Key("output-scroll")).FillWidth().MaxHeight(Form.ListMax).Children(func() {
			Type.CodeSmall.Apply(ui.Text(c, value)).TextColor(Colors.Ink2).Padding(0, Form.PadX, Form.AreaPadY, Form.PadX).Selectable().Wrap()
		})
	})
	return root
}

func Chip(c *ui.Context, icon Icon, label string, onRemove func()) ui.Element {
	row := ui.ButtonBase(c).Label(label).Height(Sizes.Compact).Padding(0, Form.Gap).Gap(Form.HelpGap).Radius(Radii.S).AlignItems(ui.Center)
	ink := Press(row, ActionSecondary)
	row.Children(func() {
		if icon.Glyph != "" {
			Glyph(c, icon, IconSizes.XS, ink)
		}
		Type.Meta.Apply(ui.Text(c, label)).TextColor(ink).MaxLines(1).Ellipsis("…")
		if onRemove != nil {
			remove := ButtonWith(c, "", "Remove "+label, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconX})
			if remove.Clicked() {
				onRemove()
			}
		}
	})
	return row
}

type ListRowSpec struct {
	Icon          Icon
	Title, Detail string
	Trailing      func()
	Selected      bool
	Highlighted   bool
	Disabled      bool
	Glass         bool
	Group, Label  string
	IconColumn    bool
}

func ListRow(c *ui.Context, spec ListRowSpec) ui.Element {
	label := spec.Label
	if label == "" {
		label = spec.Title
	}
	row := ui.ButtonBase(c).Label(label).FillWidth().MinHeight(Sizes.Regular).Padding(Form.HelpGap, Form.PadX).Gap(Form.Gap).
		Radius(Radii.M).AlignItems(ui.Center).AccessSelected(spec.Selected).Disabled(spec.Disabled)
	iconInk := Colors.Ink2
	if spec.Selected {
		ClearHover(row)
		iconInk = Colors.Accent
		switch {
		case spec.Glass:
			Materials.GlassCapsule.Apply(row)
		case spec.Group == "":
			Materials.PaperCapsule.Apply(row)
		default:
			RowCapsule(c, row, true, spec.Group)
		}
	} else {
		RowHover(row, row.Hovered() || spec.Highlighted)
		if spec.Group != "" {
			row.ZIndex(1)
		}
	}
	row.Children(func() {
		switch {
		case spec.Icon.Glyph != "":
			GlyphWith(c, spec.Icon, IconSizes.M, GlyphSpec{Color: iconInk, Disabled: spec.Disabled}).Shrink(0).ZIndex(1)
		case spec.IconColumn:
			ui.Box(c).Size(IconSizes.M, IconSizes.M).Shrink(0).AccessHidden(true).ZIndex(1)
		}
		ui.Column(c).Grow(1).MinWidth(0).ZIndex(1).Children(func() {
			title := Label(c, spec.Title).MaxLines(1).Ellipsis("…")
			if spec.Selected {
				title.FontWeight(500)
			}
			if spec.Detail != "" {
				Caption(c, spec.Detail).MaxLines(2).Ellipsis("…")
			}
		})
		if spec.Trailing != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).ZIndex(1).Children(spec.Trailing)
		}
	})
	return row
}
