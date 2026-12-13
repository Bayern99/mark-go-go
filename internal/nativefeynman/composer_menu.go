package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const actionsLabel = "Browse workflows, skills and extensions"

func menuActivated(button ui.Element) bool {
	held := ui.Local(button, "menu press", func() bool { return false })
	which, down := button.PressedButton()
	down = down && which == 0
	click := button.Clicked()
	activate := !*held && (down || click)
	*held = down
	return activate
}

func composerMenu(c *ui.Context, trigger ui.Element, geometry composerMenuGeometry, title string, build func(ui.Element)) ui.Element {
	open := true
	return ui.PopoverBase(c, trigger, &open, func(panel ui.Element) {
		panel.Label(title).Width(geometry.width).Padding(portrait.Form.PopoverPad).Radius(portrait.Radii.L).Gap(portrait.Form.PopoverGap)
		if geometry.below {
			panel.Margin(geometry.gap, 0, 0, geometry.offsetX).AttachTo(trigger, ui.AnchorBottomStart, ui.AnchorTopStart)
		} else {
			panel.Margin(0, 0, geometry.gap, geometry.offsetX).AttachTo(trigger, ui.AnchorTopStart, ui.AnchorBottomStart)
		}
		portrait.Materials.Pop.Apply(panel)
		build(panel)
	})
}

func menuTrigger(c *ui.Context, label, title, hint string, icon portrait.Icon, open, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Label(label).Value(title).Expanded(open).Disabled(disabled).
		Height(portrait.Sizes.Regular).Radius(portrait.Radii.M).MinWidth(0).Padding(0, 6).Gap(4).AlignItems(ui.Center)
	ink := portrait.Colors.Ink2
	switch {
	case disabled:
	case open || b.Pressed():
		b.Background(portrait.Colors.AccentSoft)
		ink = portrait.Colors.Accent
	case b.Hovered():
		portrait.Materials.Row.Apply(b)
		ink = portrait.Colors.Ink
	}
	if open {
		b.Description(hint)
	} else {
		portrait.Tooltip(c, b, hint)
	}
	b.Children(func() {
		if icon != portrait.IconNone {
			portrait.Glyph(c, icon, portrait.IconSizes.S, ink).Shrink(0)
		}
		if title != "" {
			portrait.Label(c, title).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0)
			portrait.Glyph(c, portrait.IconCaretUp, portrait.IconSizes.XS, ink).Shrink(0)
		}
	})
	return b
}

func (p *panel) composerToolbar(c *ui.Context, composer ui.Element) (actions, trigger ui.Element, activePicker researchPicker) {
	pickers := p.researchConfigPickers()
	width := composer.Bounds().W
	ui.Column(c.Key("research-tools")).FillWidth().Gap(portrait.Form.PopoverGap).Children(func() {
		ui.Row(c.Key("research-controls")).FillWidth().AlignItems(ui.Center).Gap(researchComposerGap).Children(func() {
			for _, picker := range pickers {
				if picker.key != "model" && picker.key != "thinking" {
					continue
				}
				b := p.pickerButton(c, picker, width)
				if picker.key == "model" {
					b.Grow(1).Justify(ui.Start)
				} else {
					thinkingWidth := float32(94)
					if width >= wideComposerTools {
						thinkingWidth += portrait.IconSizes.S + portrait.Form.HelpGap
					}
					b.Shrink(0).Width(thinkingWidth)
				}
				if p.pickerKey == picker.key {
					activePicker, trigger = picker, b
				}
			}
			if len(pickers) == 0 || pickers[0].key != "model" {
				ui.Box(c).Grow(1)
			}
			title, icon := "Actions", portrait.IconNone
			if width > 0 && width < researchComposerNarrow && len(pickers) > 1 {
				title, icon = "", portrait.IconSparkle
			}
			actions = menuTrigger(c.Key("research-actions"), actionsLabel, title, actionsLabel, icon, p.state.actionsOpen(), len(p.state.commands) == 0).Shrink(0)
			if menuActivated(actions) {
				if p.state.actionsOpen() {
					p.dismissActions()
				} else {
					p.openActions(actionsFromButton, "")
				}
			}
		})
		if len(pickers) > 0 && strings.HasPrefix(pickers[len(pickers)-1].key, "config-") {
			ui.Row(c.Key("research-extra-controls")).FillWidth().Wrap().Gap(researchComposerGap).Children(func() {
				for _, picker := range pickers {
					if !strings.HasPrefix(picker.key, "config-") {
						continue
					}
					b := p.pickerButton(c, picker, width).MaxWidth(min(width, portrait.Form.SelectMax))
					if p.pickerKey == picker.key {
						activePicker, trigger = picker, b
					}
				}
			})
		}
	})
	return actions, trigger, activePicker
}

func (p *panel) composerChooser(c *ui.Context, container, actions, trigger, editor ui.Element, picker researchPicker) {
	if p.state.actionsOpen() {
		menu := composerMenuLayout(c, container, actions, portrait.Form.MenuMax, portrait.Form.FieldCompact+portrait.Form.PopoverGap)
		popup := composerMenu(c, actions, menu, "Research actions", func(ui.Element) {
			p.commandList(c, menu.listHeight)
		})
		if popup.Dismissed() {
			fromButton := p.state.actionsOrigin == actionsFromButton
			p.dismissActions()
			if !popup.PressedInside() && !popup.PressedOutside() {
				if fromButton {
					actions.Focus(ui.FocusOptions{PreventScroll: true})
				} else {
					editor.Focus(ui.FocusOptions{PreventScroll: true})
				}
			}
		}
	} else if p.pickerKey != "" {
		if !trigger.Valid() || picker.disabled {
			p.closeResearchPickers()
			return
		}
		p.pickerMenu(c, container, trigger, picker)
	}
}

func optionHeight(detail string) float32 {
	if detail == "" {
		return portrait.Sizes.Regular
	}
	return portrait.Form.AreaCompact
}

func menuOption(c *ui.Context, label, title, detail, suffix string, checked, cursor bool) ui.Element {
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(optionHeight(detail)).Radius(portrait.Form.MenuRadius).
		Padding(0, portrait.Form.PadX).Gap(portrait.Form.Gap).AlignItems(ui.Center)
	highlight := row.Hovered()
	if c.KeyboardInput() {
		highlight = cursor
	}
	if highlight || row.Pressed() {
		row.Background(portrait.Colors.AccentSoft)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			name := portrait.Label(c, title).FontWeight(400).SingleLine().Ellipsis("…")
			if checked {
				name.FontWeight(500)
			}
			if detail != "" {
				portrait.Caption(c, detail).SingleLine().Ellipsis("…")
			}
		})
		if suffix != "" {
			portrait.Caption(c, suffix).MaxWidth(portrait.Form.SelectMin).SingleLine().Ellipsis("…")
		}
		if checked {
			portrait.Glyph(c, portrait.IconCheck, portrait.IconSizes.S, portrait.Colors.Accent).Shrink(0)
		}
	})
	return row
}
