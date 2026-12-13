package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type RowSpec struct {
	Title, Description string
	Reset              func()
	Stacked            bool
	TitleAccessory     func()
}

type Rows struct {
	first bool
}

var (
	settingsGroupColStyle   = s.Of(s.Width(s.Fill), s.Gap(Settings.HeadingGap))
	settingsGroupCardStyle  = s.Of(s.Width(s.Fill), s.Overflow(s.Clip))
	settingsDividerBase     = s.Of(s.Width(s.Fill), s.Height(Hairline))
	settingsRowLabelCol     = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(Form.HelpGap))
	settingsRowTitleLine    = s.Of(s.Width(s.Fill), s.Gap(Form.Gap), s.Align(s.Center))
	settingsRowTitleAccLine = s.Of(settingsRowTitleLine, s.Wrap(true), s.Justify(s.SpaceBetween))
	settingsContentStacked  = s.Of(s.Direction(s.Vertical), s.Gap(Settings.RowPadY), s.Align(s.Start))
	settingsContentInline   = s.Of(s.Direction(s.Horizontal), s.Gap(Settings.RowGap), s.Align(s.Center))
	settingsHolderStacked   = s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Gap(Form.Gap), s.Align(s.Start))
	settingsHolderInline    = s.Of(s.Direction(s.Horizontal), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End))
	settingsStatusRow       = s.Of(s.Gap(Form.HelpGap), s.Align(s.Center))
	settingsStatusDot       = s.Of(s.Width(Settings.StatusDot), s.Height(Settings.StatusDot), s.Radius(Radii.Pill), s.NoShrink(true))
	disclosureTriggerStyle  = s.Of(s.Width(s.Fill), s.Height(Sizes.Regular), s.Gap(Form.Gap), s.Align(s.Center))
	disclosurePanelOuter    = s.Of(s.Width(s.Fill), s.NoShrink(true))
	disclosurePanelFlush    = s.Of(s.Width(s.Fill), s.NoShrink(true), s.Gap(Form.Gap), s.Padding(Form.Gap, 0, 0, 0))
	disclosurePanelPadded   = s.Of(s.Width(s.Fill), s.NoShrink(true), s.Gap(Form.Gap), s.Padding(Form.AreaPadY, Form.PadX), s.PaddingStart(Form.PadX+Form.AreaPadY))
	outputBlockRootBase     = s.Of(s.Width(s.Fill), s.Radius(Radii.M), s.Overflow(s.Clip), s.BorderWidth(Hairline))
	outputBlockHeader       = s.Of(s.Width(s.Fill), s.Padding(Form.Gap, Form.PadX), s.Align(s.Center))
	outputBlockCodeBase     = s.Of(Type.CodeSmall.Attr(), s.Padding(0, Form.PadX, Form.AreaPadY, Form.PadX), s.Wrap(true))
	chipBaseStyle           = s.Of(s.Height(Sizes.Compact), s.Padding(0, Form.Gap), s.Gap(Form.HelpGap), s.Radius(Radii.S), s.Align(s.Center))
	chipLabelStyle          = s.Of(Type.Meta.Attr(), s.MaxLines(1), s.Ellipsis("…"))
	listRowBaseStyle        = s.Of(s.Width(s.Fill), s.MinHeight(Sizes.Regular), s.Padding(Form.HelpGap, Form.PadX), s.Gap(Form.Gap), s.Radius(Radii.M), s.Align(s.Center))
)

func SettingsCardGroup(title string, build func(*Rows)) ui.Element {
	return ui.Column().Style(settingsGroupColStyle).Children(func() {
		if title != "" {
			GroupHeading(title)
		}
		card := RaisedCard().Style(settingsGroupCardStyle)
		rows := Rows{first: true}
		card.Children(func() { build(&rows) })
	})
}

func (r *Rows) Row(spec RowSpec, control func()) ui.Element {
	if !r.first {
		ui.Box().Style(settingsDividerBase, BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Line })).AccessHidden(true)
	}
	r.first = false
	minHeight := Settings.RowCompact
	if spec.Description != "" {
		minHeight = Settings.Row
	}
	row := ui.Column().Style(s.Width(s.Fill), s.MinHeight(minHeight), s.Padding(Settings.RowPadY, Settings.RowPadX), s.Justify(s.Center)).Role(ui.RoleGroup).Label(spec.Title)
	stacked := ui.NewSignal(spec.Stacked)
	var holder ui.Element
	row.Children(func() {
		content := ui.Box().Key("row-content").Style(s.Width(s.Fill), s.Dynamic(func() s.Attr {
			if stacked.Get() {
				return settingsContentStacked
			}
			return settingsContentInline
		}))
		content.Children(func() {
			label := ui.Column().Key("row-label").Style(settingsRowLabelCol)
			if spec.TitleAccessory != nil {
				label.Style(s.When(stacked, s.Width(s.Fill)))
			}
			label.Children(func() {
				title := func() {
					Label(spec.Title).Style(s.MaxLines(2), s.Ellipsis("…"))
					if spec.Reset != nil {
						reset := ButtonWith("", "Reset "+spec.Title, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconArrowCounterClockwise})
						reset.OnClick(spec.Reset)
					}
				}
				if spec.TitleAccessory == nil {
					ui.Row().Style(settingsRowTitleLine).Children(title)
				} else {
					ui.Row().Style(settingsRowTitleAccLine).Children(func() {
						ui.Row().Style(s.Gap(Form.Gap), s.Align(s.Center)).Children(title)
						spec.TitleAccessory()
					})
				}
				if spec.Description != "" {
					Caption(spec.Description).Style(s.MaxWidth(Settings.DescriptionMax), s.Wrap(true))
				}
			})
			if control != nil {
				holder = ui.Box().Key("row-holder").Style(s.Dynamic(func() s.Attr {
					if stacked.Get() {
						return settingsHolderStacked
					}
					return settingsHolderInline
				}))
				holder.Children(control)
			}
		})
	})
	if !spec.Stacked && control != nil {
		var ctrlW float32
		rowSize := row.Size()
		holderSize := holder.Size()
		ui.Watch(func() [2]float32 {
			return [2]float32{rowSize.Get().Width, holderSize.Get().Width}
		}, func(dims, _ [2]float32) {
			if !stacked.Peek() && dims[1] > 0 {
				ctrlW = dims[1]
			}
			inner := dims[0] - 2*Settings.RowPadX
			if inner > 0 && ctrlW > 0 {
				stacked.Set(SettingsRowNeedsStack(spec.Title, ctrlW, inner))
			}
		})
	}
	return row
}

func SettingsStatus(label string, tone Tone) ui.Element {
	semantic := tone.kind == toneSuccess || tone.kind == toneWarning || tone.kind == toneDanger
	return ui.Row().Style(settingsStatusRow).Role(ui.RoleStatus).Label(label).Children(func() {
		if semantic {
			ui.Box().Style(settingsStatusDot, s.Background(tone.Solid)).AccessHidden(true)
			ui.Text(label).Style(Type.Meta.Attr(), s.TextColor(tone.Ink), s.Wrap(true))
		} else {
			ui.Box().Style(settingsStatusDot, s.Background(s.Palette.TextMuted)).AccessHidden(true)
			ui.Text(label).Style(Type.Meta.Attr(), ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }), s.Wrap(true))
		}
	})
}

type DisclosureSpec struct {
	Status      string
	Label       string
	Tone        Tone
	Leading     Icon
	Instant     bool
	InstantWhen func() bool
	Flush       bool
}

func Disclosure(title string, open *ui.Signal[bool], spec DisclosureSpec, build func()) ui.Element {
	c := ui.Current()
	root := ui.Column().Style(s.Width(s.Fill))
	progress := ui.NewAnimated(flag(open.Peek()), disclosureSpring)
	ui.Watch(open.Get, func(v, _ bool) {
		target := flag(v)
		instant := spec.Instant || (spec.InstantWhen != nil && spec.InstantWhen())
		if instant || !animatesFor(c, c.KeyboardInput()) {
			progress.Jump(target)
		} else {
			progress.Set(target)
		}
	})
	root.Children(func() {
		label := spec.Label
		if label == "" {
			label = title
		}
		trigger := ui.ButtonBase().Key("disclosure").Role(ui.RoleDisclosure).Expanded(open).
			Style(disclosureTriggerStyle).Label(label)
		trigger.OnClick(func() {
			open.Set(!open.Peek())
		})
		trigger.Children(func() {
			Glyph(IconCaretRight, IconSizes.XS, s.Palette.TextMuted).Style(s.Origin(0.5, 0.5), s.Rotate(func() float32 {
				return 90 * progress.Get()
			}))
			if spec.Leading.Glyph != "" {
				Glyph(spec.Leading, IconSizes.M, s.Color{}).Style(ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }))
			}
			Label(title).Style(s.Grow(1), s.MaxLines(1), s.Ellipsis("…"))
			if spec.Status != "" {
				if spec.Tone != (Tone{}) {
					Badge(spec.Status, spec.Tone)
				} else {
					ui.Text(spec.Status).Style(Type.Meta.Attr(), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
				}
			}
		})
		ui.Show(func() bool { return open.Get() || progress.Get() > 0 }, func() {
			clip := ui.Column().Key("disclosure-panel").Style(disclosurePanelOuter)
			var inner ui.Element
			clip.Children(func() {
				innerStyle := disclosurePanelPadded
				if spec.Flush {
					innerStyle = disclosurePanelFlush
				}
				inner = ui.Column().Style(innerStyle)
				inner.Children(build)
			})
			innerSize := inner.Size()
			clip.Style(s.Dynamic(func() s.Attr {
				p := progress.Get()
				if p >= 1 {
					return s.Attr{}
				}
				return s.Of(s.Overflow(s.ClipY), s.Height(p*innerSize.Get().Height))
			}))
		})
	})
	return root
}

func OutputBlock(title, value string) ui.Element {
	c := ui.Current()
	root := ui.Column().Style(outputBlockRootBase, BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Code }), BorderColorStyle(func(t *Tokens) s.Color { return t.Colors.Line }))
	root.Children(func() {
		ui.Row().Style(outputBlockHeader).Children(func() {
			Caption(title).Style(s.Grow(1))
			copyBtn := ButtonWith("Copy", "Copy "+title, ButtonSpec{Look: ActionSecondary, Size: Sizes.Compact, Leading: IconCopy})
			copyBtn.OnClick(func() {
				c.WriteClipboard(value)
			})
		})
		ui.ScrollView().Key("output-scroll").Style(s.Width(s.Fill), s.MaxHeight(Form.ListMax)).Children(func() {
			ui.Text(value).Style(outputBlockCodeBase, ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 })).Selectable()
		})
	})
	return root
}

func Chip(icon Icon, label string, onRemove func()) ui.Element {
	row := ui.ButtonBase().Label(label).Style(chipBaseStyle)
	ink := Press(row, ActionSecondary)
	row.Children(func() {
		if icon.Glyph != "" {
			Glyph(icon, IconSizes.XS, ink)
		}
		ui.Text(label).Style(chipLabelStyle, s.TextColor(ink))
		if onRemove != nil {
			remove := ButtonWith("", "Remove "+label, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconX})
			remove.OnClick(onRemove)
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

func ListRow(spec ListRowSpec) ui.Element {
	label := spec.Label
	if label == "" {
		label = spec.Title
	}
	row := ui.ButtonBase().Label(label).Style(listRowBaseStyle).AccessSelected(spec.Selected).Disabled(spec.Disabled)
	if spec.Selected {
		switch {
		case spec.Glass:
			row.Style(DynamicStyle(func(t *Tokens) s.Attr { return t.glassCapsuleAttr }))
		case spec.Group == "":
			row.Style(DynamicStyle(func(t *Tokens) s.Attr { return t.paperCapsuleAttr }))
		}
	} else {
		if spec.Highlighted {
			row.Style(DynamicStyle(func(t *Tokens) s.Attr {
				return s.Of(t.Materials.Row.Attr(), s.Pressed(t.rowPressAttr))
			}))
		} else {
			RowHover(row)
		}
		if spec.Group != "" {
			row.Style(s.ZIndex(1))
		}
	}
	row.Children(func() {
		if spec.Selected && !spec.Glass && spec.Group != "" {
			RowCapsule(row, func() bool { return true }, spec.Group)
		}
		switch {
		case spec.Icon.Glyph != "":
			if spec.Selected {
				GlyphWith(spec.Icon, IconSizes.M, GlyphSpec{Color: s.Palette.Accent, Disabled: spec.Disabled}).Style(s.NoShrink(true), s.ZIndex(1))
			} else {
				GlyphWith(spec.Icon, IconSizes.M, GlyphSpec{Disabled: spec.Disabled}).Style(s.NoShrink(true), s.ZIndex(1), ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }))
			}
		case spec.IconColumn:
			ui.Box().Style(s.Width(IconSizes.M), s.Height(IconSizes.M), s.NoShrink(true), s.ZIndex(1)).AccessHidden(true)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.ZIndex(1)).Children(func() {
			title := Label(spec.Title).Style(s.MaxLines(1), s.Ellipsis("…"))
			if spec.Selected {
				title.Style(s.FontWeight(500))
			}
			if spec.Detail != "" {
				Caption(spec.Detail).Style(s.MaxLines(2), s.Ellipsis("…"))
			}
		})
		if spec.Trailing != nil {
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.ZIndex(1)).Children(spec.Trailing)
		}
	})
	return row
}
