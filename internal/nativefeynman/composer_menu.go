package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const actionsLabel = "Browse workflows, skills and extensions"

func bindMenuActivate(button ui.Element, onActivate func()) {
	suppressClick := false
	button.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				suppressClick = true
				onActivate()
			}
		case ui.PointerCancel:
			suppressClick = false
		case ui.PointerRelease:
			if ev.Button == 0 {
				r := button.Bounds()
				if ev.X < 0 || ev.Y < 0 || ev.X > r.W || ev.Y > r.H {
					suppressClick = false
				}
			}
		}
	})
	button.OnClick(func() {
		if suppressClick {
			suppressClick = false
			return
		}
		onActivate()
	})
}

func composerMenuPlacement(container, trigger ui.Element, width, chrome float32) (composerMenuGeometry, ui.Placement) {
	geometry := composerMenuLayout(container, trigger, width, chrome)
	side := ui.SideTop
	if geometry.below {
		side = ui.SideBottom
	}
	align := s.Start
	anchor, bounds := trigger.Bounds(), container.Bounds()
	if bounds.W > 0 {
		if anchor.X+geometry.width > bounds.X+bounds.W+0.5 {
			if anchor.X+anchor.W-geometry.width >= bounds.X-0.5 {
				align = s.End
			} else {
				align = s.Center
			}
		}
	}
	place := ui.Placement{
		Side:       side,
		Align:      align,
		Offset:     geometry.gap,
		EdgeMargin: portrait.Shell.PageInset,
	}
	return geometry, place
}

func composerMenu(trigger ui.Element, open *ui.Signal[bool], geometry composerMenuGeometry, place ui.Placement, title string, build func(ui.Element)) {
	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		panel.Label(title).Style(
			s.Width(geometry.width),
			s.Padding(portrait.Form.PopoverPad),
			s.Radius(portrait.Radii.L),
			s.Gap(portrait.Form.PopoverGap),
			portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Pop }),
		)
		build(panel)
	}, place)
}

func menuTrigger(key, label string, title func() string, hint func() string, icon func() portrait.Icon, open, disabled func() bool) ui.Element {
	c := ui.Current()
	b := ui.ButtonBase().Key(key).Label(label).Value(title).Expanded(open).Disabled(disabled).
		Style(
			s.Height(portrait.Sizes.Regular),
			s.Radius(portrait.Radii.M),
			s.MinWidth(0),
			s.Padding(0, 6),
			s.Gap(4),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				tok := portrait.TokensOf(c)
				if disabled() {
					return s.TextColor(tok.Colors.Ink2)
				}
				if open() {
					return s.Of(s.Background(tok.Colors.AccentSoft), s.TextColor(tok.Colors.Accent))
				}
				return s.Of(
					s.TextColor(tok.Colors.Ink2),
					s.Hover(tok.Materials.Row.Attr(), s.TextColor(tok.Colors.Ink)),
					s.Pressed(s.Background(tok.Colors.AccentSoft), s.TextColor(tok.Colors.Accent)),
				)
			}),
		)
	if hint != nil {
		portrait.DynamicTooltip(b, func() string {
			if open() {
				return ""
			}
			return hint()
		})
	}
	b.Children(func() {
		ui.Show(func() bool { return icon() != portrait.IconNone }, func() {
			ui.Dynamic(func() {
				portrait.Glyph(icon(), portrait.IconSizes.S, s.Color{}).Style(s.NoShrink(true))
			})
		})
		ui.Show(func() bool { return title() != "" }, func() {
			ui.Text(title).Style(portrait.Type.UI.Attr(), s.FontWeight(500), s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
			portrait.Glyph(portrait.IconCaretUp, portrait.IconSizes.XS, s.Color{}).Style(s.NoShrink(true))
		})
	})
	return b
}

type composerToolbarRefs struct {
	actions  *ui.Element
	triggers map[string]*ui.Element
}

func (p *panel) composerToolbar(composer ui.Element, refs *composerToolbarRefs) {
	sState := p.state
	configRev := sState.configRevSignal()
	statusSig := sState.statusSignal()
	cliRev := sState.cliRevSignal()
	originSig := sState.actionsOriginSignal()
	composerSize := composer.Size()
	widthFn := func() float32 { return composerSize.Get().Width }
	ui.Column().Key("research-tools").Style(s.Width(s.Fill), s.Gap(portrait.Form.PopoverGap)).Children(func() {
		ui.Dynamic(func() {
			_ = configRev.Get()
			_ = statusSig.Get()
			_ = cliRev.Get()
			pickers := p.researchConfigPickers()
			ui.Row().Key("research-controls").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(researchComposerGap)).Children(func() {
				for _, picker := range pickers {
					if picker.key != "model" && picker.key != "thinking" {
						continue
					}
					picker := picker
					b := p.pickerButton(picker, widthFn)
					if picker.key == "model" {
						b.Style(s.Grow(1), s.Justify(s.Start))
					} else {
						b.Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
							thinkingWidth := float32(94)
							if widthFn() >= wideComposerTools {
								thinkingWidth += portrait.IconSizes.S + portrait.Form.HelpGap
							}
							return s.Width(thinkingWidth)
						}))
					}
					slot := refs.triggers[picker.key]
					if slot == nil {
						slot = new(ui.Element)
						refs.triggers[picker.key] = slot
					}
					b.Ref(slot)
				}
				if len(pickers) == 0 || pickers[0].key != "model" {
					ui.Box().Style(s.Grow(1))
				}
				manyPickers := len(pickers) > 1
				titleFn := func() string {
					if w := widthFn(); w > 0 && w < researchComposerNarrow && manyPickers {
						return ""
					}
					return "Actions"
				}
				iconFn := func() portrait.Icon {
					if w := widthFn(); w > 0 && w < researchComposerNarrow && manyPickers {
						return portrait.IconSparkle
					}
					return portrait.IconNone
				}
				disabled := len(sState.commands) == 0
				actions := menuTrigger(
					"research-actions-trigger",
					actionsLabel,
					titleFn,
					func() string { return actionsLabel },
					iconFn,
					func() bool { return actionsOriginOpen(originSig.Get()) },
					func() bool { return disabled },
				).Style(s.NoShrink(true))
				actions.Ref(refs.actions)
				bindMenuActivate(actions, func() {
					if disabled {
						return
					}
					if sState.actionsOpen() {
						p.dismissActions()
					} else {
						p.openActions(actionsFromButton, "")
					}
				})
			})
			if len(pickers) > 0 && strings.HasPrefix(pickers[len(pickers)-1].key, "config-") {
				ui.Row().Key("research-extra-controls").Style(s.Width(s.Fill), s.Wrap(true), s.Gap(researchComposerGap)).Children(func() {
					for _, picker := range pickers {
						if !strings.HasPrefix(picker.key, "config-") {
							continue
						}
						picker := picker
						b := p.pickerButton(picker, widthFn).Style(s.Dynamic(func() s.Attr {
							maxW := portrait.Form.SelectMax
							if w := widthFn(); w > 0 {
								maxW = min(w, portrait.Form.SelectMax)
							}
							return s.MaxWidth(maxW)
						}))
						slot := refs.triggers[picker.key]
						if slot == nil {
							slot = new(ui.Element)
							refs.triggers[picker.key] = slot
						}
						b.Ref(slot)
					}
				})
			}
		})
	})
}

func (p *panel) composerChooser(container ui.Element, refs *composerToolbarRefs, draftEditor **ui.TextAreaElement) {
	sState := p.state
	originSig := sState.actionsOriginSignal()
	pickerKeySig := p.pickerKeySignal()
	configRev := sState.configRevSignal()
	statusSig := sState.statusSignal()
	cliRev := sState.cliRevSignal()

	ui.Dynamic(func() {
		if actionsOriginOpen(originSig.Get()) {
			actions := *refs.actions
			if !actions.Valid() {
				return
			}
			openSig := ui.NewSignal(true)
			fromButton := sState.actionsOrigin == actionsFromButton
			var pressedOut bool
			geometry, place := composerMenuPlacement(container, actions, portrait.Form.MenuMax, portrait.Form.FieldCompact+portrait.Form.PopoverGap)
			composerMenu(actions, openSig, geometry, place, "Research actions", func(panel ui.Element) {
				panel.OnPressOutside(func() {
					pressedOut = true
				})
				p.commandList(geometry.listHeight)
			})
			ui.Watch(openSig.Get, func(now, was bool) {
				if was && !now {
					if sState.actionsOpen() {
						p.dismissActions()
					}
					if !pressedOut {
						if fromButton {
							if actions.Valid() {
								actions.Focus(ui.FocusOptions{PreventScroll: true})
							}
						} else if draftEditor != nil && *draftEditor != nil && (*draftEditor).Valid() {
							(*draftEditor).Focus(ui.FocusOptions{PreventScroll: true})
						}
					}
					pressedOut = false
				}
			})
			return
		}
		key := pickerKeySig.Get()
		if key == "" {
			return
		}
		_ = configRev.Get()
		_ = statusSig.Get()
		_ = cliRev.Get()
		var picker researchPicker
		found := false
		for _, candidate := range p.researchConfigPickers() {
			if candidate.key == key {
				picker, found = candidate, true
				break
			}
		}
		slot := refs.triggers[key]
		if !found || slot == nil || !slot.Valid() || picker.disabled {
			ui.Current().Post(p.closeResearchPickers)
			return
		}
		p.pickerMenu(container, *slot, picker)
	})
}

func optionHeight(detail string) float32 {
	if detail == "" {
		return portrait.Sizes.Regular
	}
	return portrait.Form.AreaCompact
}

func menuOption(key, label, title, detail, suffix string, checked bool, cursor func() bool) ui.Element {
	c := ui.Current()
	row := ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill),
		s.Height(optionHeight(detail)),
		s.Radius(portrait.Form.MenuRadius),
		s.Padding(0, portrait.Form.PadX),
		s.Gap(portrait.Form.Gap),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			tok := portrait.TokensOf(c)
			if c.KeyboardInput() {
				if cursor != nil && cursor() {
					return s.Background(tok.Colors.AccentSoft)
				}
				return s.Pressed(s.Background(tok.Colors.AccentSoft))
			}
			return s.Of(
				s.Hover(s.Background(tok.Colors.AccentSoft)),
				s.Pressed(s.Background(tok.Colors.AccentSoft)),
			)
		}),
	)
	row.Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			name := portrait.Label(title).Style(s.FontWeight(400), s.SingleLine(true), s.Ellipsis("…"))
			if checked {
				name.Style(s.FontWeight(500))
			}
			if detail != "" {
				portrait.Caption(detail).Style(s.SingleLine(true), s.Ellipsis("…"))
			}
		})
		if suffix != "" {
			portrait.Caption(suffix).Style(s.MaxWidth(portrait.Form.SelectMin), s.SingleLine(true), s.Ellipsis("…"))
		}
		if checked {
			portrait.Glyph(portrait.IconCheck, portrait.IconSizes.S, s.Palette.Accent).Style(s.NoShrink(true))
		}
	})
	return row
}
