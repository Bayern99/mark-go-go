package nativeui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) settings(a Actions, slots Slots) {
	c := ui.Current()
	winSize := c.Size()
	if s.settingsNav == nil {
		s.settingsNav = map[string]*ui.Element{}
	}

	catalogMemo := ui.NewMemoFunc(func() settingsCatalog {
		m := Model{
			Feynman: s.state.Feynman.Get(),
			Git:     s.state.Git.Get(),
			GenUI:   s.state.GenUI.Get(),
		}
		return s.settingsCatalog(m, a, slots)
	}, func(a, b settingsCatalog) bool { return false })

	resolvedMemo := ui.NewMemoFunc(func() SettingsPage {
		catalog := catalogMemo.Get()
		current, _ := catalog.resolve(s.settingsTabSig.Get())
		return current
	}, func(a, b SettingsPage) bool {
		return a.route() == b.route() && a.Plugin == b.Plugin && a.Label == b.Label
	})

	ui.Watch(func() string {
		catalog := catalogMemo.Get()
		tab := s.settingsTabSig.Get()
		current, pluginRow := catalog.resolve(tab)
		return current.route() + "\x00" + pluginRow + "\x00" + current.Plugin
	}, func(_, _ string) {
		catalog := catalogMemo.Peek()
		current, pluginRow := catalog.resolve(s.settingsTabSig.Peek())
		if pluginRow != "" {
			s.settingsPluginRow = pluginRow
			s.settingsPluginRowSig.Set(pluginRow)
			s.settingsQuery = ""
			s.settingsQuerySig.Set("")
		}
		if current.Plugin == "" {
			s.settingsSectionFocus = false
			s.settingsSectionFocusSig.Set(false)
		}
		route := current.route()
		if route != "" && route != s.settingsTabSig.Peek() {
			s.settingsTab = route
			s.settingsTabSig.Set(route)
		}
	})

	ui.Shortcut(0, ui.KeySlash, func() {
		if !s.settingsEditing {
			s.settingsFocus = true
			s.settingsFocusSig.Set(true)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if !s.settingsEditing {
			s.settingsFocus = true
			s.settingsFocusSig.Set(true)
		}
	})

	wideFn := func() bool { return winSize.Get().Width >= portrait.Settings.Collapse }
	inset := portrait.Shell.PageInset

	paper := func(wide bool, paperWidth func() float32) {
		slot := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(collapsible))
		if wide {
			slot.Style(style.Height(style.Fill), style.Padding(inset))
		} else {
			slot.Style(style.Width(style.Fill), style.Padding(0, inset, inset, inset))
		}
		slot.Children(func() {
			paperPage().Role(ui.RoleMain).Label("Settings").Children(func() {
				ui.Show(func() bool { return s.state.Message.Get() != "" }, func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(portrait.Form.PopoverPad, portrait.Form.PadX, 0, portrait.Form.PadX)).Children(func() {
						ui.Dynamic(func() {
							if msg := s.state.Message.Get(); msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
				})
				ui.Show(func() bool { return s.state.Workspace.Get().RestoreError != "" }, func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(portrait.Form.PopoverPad, portrait.Form.PadX, 0, portrait.Form.PadX)).Children(func() {
						ui.Dynamic(func() {
							if msg := s.state.Workspace.Get().RestoreError; msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
				})
				if !wide {
					ui.Row().Style(style.Width(style.Fill), style.Padding(portrait.Form.PadX, portrait.Settings.ColumnPadX, 0, portrait.Settings.ColumnPadX)).Children(func() {
						s.settingsSearch().Frame().Style(style.Grow(1), style.MinWidth(0), style.MaxWidth(portrait.Form.ListMax))
					})
				}
				s.settingsPane(catalogMemo, resolvedMemo, wide, func() bool {
					return portrait.SettingsShowPluginSections(paperWidth())
				})
			})
		})
	}

	ui.DynamicOn(wideFn, func(wide bool) {
		if wide {
			railWidth := func() float32 {
				catalog := catalogMemo.Get()
				labels := make([]string, 0, len(catalog.categories))
				for _, page := range catalog.categories {
					labels = append(labels, page.Label)
				}
				rail := portrait.SettingsCategoryWidth(labels, 2*scrollContentInset)
				return clamp(rail, portrait.Settings.RailPadX*2+portrait.IconSizes.L, min(portrait.Shell.SidebarMax, winSize.Get().Width-2*inset-portrait.Shell.PageMin))
			}
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
				s.settingsRail(railWidth, catalogMemo)
				paper(true, func() float32 { return winSize.Get().Width - railWidth() - 2*inset })
			})
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.settingsTopBar(catalogMemo, resolvedMemo)
			paper(false, func() float32 { return winSize.Get().Width - 2*inset })
		})
	})

	ui.Show(s.settingsResetOpenSig, func() {
		catalog := catalogMemo.Peek()
		page := settingsPageByID(catalog.pages, s.settingsResetID)
		label := page.Label
		if s.settingsResetID == "all" {
			label = "all settings"
		}
		portrait.Confirm(s.settingsResetOpenSig, portrait.ConfirmSpec{
			Title: "Reset " + label + "?", Body: "Restore the defaults for " + label + ".",
			ConfirmLabel: "Reset to defaults", Return: &s.settingsReset, Keyboard: s.settingsResetKeys.Live(),
			OnConfirm: func() {
				if s.settingsResetID == "all" || s.settingsResetID == "appearance" {
					s.noteSpaceTrigger(false)
				}
				if s.settingsResetID == "all" && a.ResetPreferencePrefixes != nil {
					a.ResetPreferencePrefixes("mgo.", "feynman.")
				} else if page.Reset != nil {
					page.Reset()
				}
			},
		})
	})
}

func (s *Shell) openSettingsReset(id string) {
	s.settingsResetID = id
	s.settingsResetOpen = true
	if s.settingsResetOpenSig != nil {
		s.settingsResetOpenSig.Set(true)
	}
	if ui.Current().KeyboardInput() {
		s.settingsResetKeys.Flip()
	}
}

func settingsPageByID(pages []SettingsPage, id string) SettingsPage {
	for _, page := range pages {
		if page.route() == id {
			return page
		}
	}
	return SettingsPage{}
}

func (s *Shell) settingsSearch() portrait.Field {
	c := ui.Current()
	field := portrait.SearchField(s.settingsQuerySig, portrait.SearchSpec{
		Label: "Search settings", Placeholder: "Search", Shortcut: []string{"/"},
		Size: portrait.Sizes.Regular, SingleFocusRing: true,
	})
	field.Frame().Role(ui.RoleGroup).Label("Settings search field")
	input := field.Input()
	input.Ref(&s.settingsSearchFocus).Style(
		portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
			return style.Of(style.TextColor(tok.Colors.Ink), style.PlaceholderColor(tok.Colors.Ink2))
		}),
	)
	input.OnChange(func() {
		s.settingsQuery = s.settingsQuerySig.Peek()
	})
	input.OnFocus(func(in bool) {
		s.settingsEditing = in
	})
	ui.Effect(func() {
		if s.settingsFocusSig.Get() {
			input.Focus()
			c.Post(func() {
				s.settingsFocus = false
				s.settingsFocusSig.Set(false)
			})
		}
	})
	input.OnTextKey(func(key ui.TextKey) bool {
		switch key.Key {
		case ui.KeyEscape:
			if key.Text() != "" {
				key.SetText("")
				s.settingsQuery = ""
				s.settingsQuerySig.Set("")
				return true
			}
			s.closeSettings()
			return true
		case ui.KeyDown:
			if s.settingsResults.Valid() {
				s.settingsResults.Focus()
			}
			return true
		case ui.KeyEnter:
			if s.settingsMatchedQuery == key.Text() && len(s.settingsMatchedPages) > 0 {
				s.selectSettingsPage(s.settingsMatchedPages[0])
				key.SetText("")
				return true
			}
			return false
		}
		return false
	})
	return field
}

func (s *Shell) settingsBack() {
	back := portrait.QuietIconButton(portrait.IconArrowLeft, "Close settings")
	back.OnClick(func() {
		s.closeSettings()
	})
	back.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			s.closeSettings()
			return true
		}
		return false
	})
	if s.settingsEntering && !s.settingsSectionFocus {
		back.AutoFocus()
	}
}

func (s *Shell) settingsRail(widthFn func() float32, catalogMemo *ui.Memo[settingsCatalog]) {
	pad := portrait.Settings.RailPadX
	ui.Column().Role(ui.RoleNavigation).Label("Settings navigation").Style(
		style.Width(func() style.Length { return style.Px(widthFn()) }),
		style.Height(style.Fill), style.NoShrink(true), style.Padding(portrait.Shell.PageInset, 0),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(portrait.Shell.PageBar)).DragWindow()
		ui.Row().DragWindow().Style(
			style.Width(style.Fill), style.Height(portrait.Shell.Row),
			style.Margin(portrait.Form.Gap, 0, 0, 0), style.Padding(0, pad),
			style.Align(style.Center), style.Gap(portrait.Form.Gap),
		).Children(func() {
			s.settingsBack()
			portrait.Label("Settings").Style(style.FontWeight(600))
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			s.settingsSearch().Frame().Style(
				style.Grow(1),
				style.Margin(portrait.Settings.RailSearchPad, pad, portrait.Settings.RailSearchPad, pad),
			)
		})
		ui.Column().Role(ui.RoleTabList).Label("Settings categories").Style(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible), style.Padding(0, pad, 0, pad),
		).Children(func() {
			ui.Dynamic(func() {
				pages := catalogMemo.Get().categories
				ui.ScrollView().Style(
					style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible),
					style.Padding(scrollContentInset, 0), style.Gap(portrait.Settings.RailNavGap),
				).Children(func() {
					hadCore, splitInserted := false, false
					for i, page := range pages {
						if page.Section == "Footer" {
							continue
						}
						var topMargin float32
						if page.Order < 100 {
							hadCore = true
						} else if hadCore && !splitInserted {
							topMargin = portrait.Settings.RailGroupGap - portrait.Settings.RailNavGap
							splitInserted = true
						}
						item := s.settingsNavItem(pages, i, page)
						if topMargin > 0 {
							item.Style(style.Margin(topMargin, 0, 0, 0))
						}
					}
				})
				for i, page := range pages {
					if page.Section == "Footer" {
						ui.Column().Style(style.Width(style.Fill), style.Padding(scrollContentInset, 0)).Children(func() {
							s.settingsNavItem(pages, i, page)
						})
					}
				}
			})
		})
	})
}

func (s *Shell) settingsTopBar(catalogMemo *ui.Memo[settingsCatalog], resolvedMemo *ui.Memo[SettingsPage]) {
	c := ui.Current()
	inset := portrait.Shell.PageInset
	ui.Row().DragWindow().Role(ui.RoleNavigation).Label("Settings navigation").Style(
		style.Width(style.Fill), style.Height(portrait.Settings.TopBar),
		style.Align(style.Center), style.Gap(portrait.Form.Gap),
		style.Dynamic(func() style.Attr {
			return style.Padding(0, inset*2, 0, max(inset*2, c.TitleBar().Get().Left))
		}),
	).Children(func() {
		s.settingsBack()
		ui.Box().Style(
			style.Width(portrait.Shell.Swatch), style.Height(portrait.Shell.Swatch), style.Radius(portrait.Radii.XS),
			style.Dynamic(func() style.Attr {
				sp := s.currentSpace()
				sc := sp.In(portrait.TokensOf(c).Dark)
				return ui.GradientFill(ui.LinearGradient{From: sc.Mark.Mix(sc.Paper, 0.28), To: sc.Mark, Angle: 160})
			}),
		).AccessHidden(true)
		ui.Text(func() string { return "Space · " + s.currentSpace().Label }).Style(
			portrait.Type.UI.Attr(), style.FontWeight(500),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
		)
		ui.Dynamic(func() {
			pages := catalogMemo.Get().categories
			options := make([]portrait.Option, 0, len(pages))
			for _, page := range pages {
				options = append(options, portrait.Option{Value: page.ID, Label: page.Label})
			}
			selected := bindPrefSignal(
				func() string { return resolvedMemo.Get().category() },
				func(v string) { s.selectSettingsPage(v) },
			)
			portrait.Select(selected, options, portrait.SelectSpec{Label: "Settings category", Width: portrait.Form.MenuMin})
		})
	})
}

var settingsNavRowBase = style.Of(
	style.Width(style.Fill), style.Height(portrait.Settings.NavRow),
	style.Padding(0, portrait.Form.PadX), style.Gap(portrait.Settings.NavIconGap),
	style.Radius(portrait.Radii.M), style.Align(style.Center), style.Justify(style.Start),
)

func (s *Shell) settingsNavItem(pages []SettingsPage, index int, page SettingsPage) ui.Element {
	c := ui.Current()
	route := page.route()
	selected := func() bool {
		tab := s.settingsTabSig.Get()
		return (tab == route || page.ID == "plugins" && strings.HasPrefix(tab, "plugins/")) && s.settingsQuerySig.Get() == ""
	}
	button := ui.ButtonBase().Key(portrait.BoxKey(portrait.JoinKey("settings-page-", route))).Group().
		Role(ui.RoleTab).Label(page.Label).AccessSelected(selected).
		Ref(settingsElemRef(s.settingsNav, route)).
		Style(
			settingsNavRowBase,
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return style.Of(style.ZIndex(0), ui.GradientFill(nil), style.Background(style.Transparent))
				}
				return style.Of(style.ZIndex(1), style.Hover(tok.Materials.Row.Attr()))
			}),
		)
	button.Children(func() {
		portrait.RowCapsule(button, selected, "settings-nav")
		if page.Plugin == "" {
			ui.DynamicOn(selected, func(sel bool) {
				color := style.Palette.TextMuted
				if sel {
					color = style.Palette.Accent
				}
				tile := portrait.TileGlyph(page.Icon, portrait.TileSpec{Color: color, Selected: sel}).Style(style.NoShrink(true), style.ZIndex(1))
				if !sel {
					tile.Style(portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
						return style.Of(style.TextColor(tok.Colors.Ink2), style.GroupHover(style.TextColor(tok.Colors.Ink)))
					}))
				}
			})
		}
		ui.Text(page.Label).Style(
			portrait.Type.UI.Attr(), style.ZIndex(1), style.MaxLines(1), style.Ellipsis("…"),
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return style.Of(style.FontWeight(500), style.TextColor(tok.Colors.Ink))
				}
				return style.Of(style.FontWeight(400), style.TextColor(tok.Colors.Ink2), style.GroupHover(style.TextColor(tok.Colors.Ink)))
			}),
		)
	})
	button.OnClick(func() {
		s.selectSettingsPage(route)
	})
	if page.Plugin != "" {
		ui.Effect(func() {
			if selected() && s.settingsSectionFocusSig.Get() {
				button.Focus()
				c.Post(func() {
					s.settingsSectionFocus = false
					s.settingsSectionFocusSig.Set(false)
				})
			}
		})
	}
	s.handleSettingsNavKeys(button, pages, index)
	return button
}

func (s *Shell) settingsSubNavItem(pages []SettingsPage, index int, page SettingsPage) {
	c := ui.Current()
	route := page.route()
	selected := func() bool {
		return s.settingsTabSig.Get() == route && s.settingsQuerySig.Get() == ""
	}
	button := ui.ButtonBase().Key(portrait.BoxKey(portrait.JoinKey("settings-page-", route))).Group().
		Role(ui.RoleTab).Label(page.Label).AccessSelected(selected).
		Ref(settingsElemRef(s.settingsNav, route)).
		Style(
			settingsNavRowBase,
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return style.Of(style.ZIndex(0), ui.GradientFill(nil), style.Background(style.Transparent))
				}
				return style.Of(style.ZIndex(1), style.Hover(tok.Materials.Row.Attr()))
			}),
		)
	button.Children(func() {
		ui.Show(selected, func() {
			pill := ui.Box().Key("sub-active-pill").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(portrait.Radii.M),
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.AccentSoft }),
				portrait.CapsuleTransition(portrait.JoinKey("capsule:settings-sub-", page.Plugin)),
			).AccessHidden(true).IgnoreInput(true)
			pill.Children(func() {
				ui.Box().Key("sub-active-bar").Style(
					style.Width(portrait.Settings.SubRailBar), style.Height(portrait.IconSizes.M),
					style.Position(style.Absolute), style.Left(0), style.Top((portrait.Settings.NavRow-portrait.IconSizes.M)/2),
					style.Radius(portrait.Radii.Pill),
					portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Accent }),
				).AccessHidden(true).IgnoreInput(true)
			})
		})
		if page.Icon != portrait.IconNone {
			portrait.Glyph(page.Icon, portrait.IconSizes.M, style.Palette.TextMuted).Style(
				style.NoShrink(true), style.ZIndex(1),
				style.Dynamic(func() style.Attr {
					tok := portrait.TokensOf(c)
					if selected() {
						return style.TextColor(tok.Colors.Accent)
					}
					return style.Of(style.TextColor(tok.Colors.Ink2), style.GroupHover(style.TextColor(tok.Colors.Ink)))
				}),
			)
		}
		ui.Text(page.Label).Style(
			portrait.Type.UI.Attr(), style.ZIndex(1), style.MaxLines(1), style.Ellipsis("…"),
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return style.Of(style.FontWeight(600), style.TextColor(tok.Colors.Ink))
				}
				return style.Of(style.FontWeight(400), style.TextColor(tok.Colors.Ink2), style.GroupHover(style.TextColor(tok.Colors.Ink)))
			}),
		)
	})
	button.OnClick(func() {
		s.selectSettingsPage(route)
	})
	if page.Plugin != "" {
		ui.Effect(func() {
			if selected() && s.settingsSectionFocusSig.Get() {
				button.Focus()
				c.Post(func() {
					s.settingsSectionFocus = false
					s.settingsSectionFocusSig.Set(false)
				})
			}
		})
	}
	s.handleSettingsNavKeys(button, pages, index)
}

func (s *Shell) handleSettingsNavKeys(button ui.Element, pages []SettingsPage, index int) {
	button.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		next := -1
		switch ev.Key {
		case ui.KeyDown:
			next = index + 1
		case ui.KeyUp:
			next = index - 1
		case ui.KeyHome:
			next = 0
		case ui.KeyEnd:
			next = len(pages) - 1
		default:
			return false
		}
		if next >= 0 && next < len(pages) {
			if el := s.settingsNav[pages[next].route()]; el != nil && el.Valid() {
				el.Focus()
				return true
			}
		}
		return false
	})
}

func settingsElemRef(refs map[string]*ui.Element, id string) *ui.Element {
	if refs[id] == nil {
		refs[id] = new(ui.Element)
	}
	return refs[id]
}

func (s *Shell) settingsPane(catalogMemo *ui.Memo[settingsCatalog], resolvedMemo *ui.Memo[SettingsPage], wide bool, withSectionsFn func() bool) {
	c := ui.Current()
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(collapsible), style.Width(style.Fill)).Children(func() {
		type paneKey struct {
			route        string
			plugin       string
			queryActive  bool
			withSections bool
			sectionCount int
		}
		ui.DynamicOn(func() paneKey {
			current := resolvedMemo.Get()
			catalog := catalogMemo.Get()
			qa := strings.TrimSpace(s.settingsQuerySig.Get()) != ""
			detail := current.Plugin != "" && !qa
			sections := 0
			if detail {
				sections = len(catalog.sections(current.Plugin))
			}
			return paneKey{
				route:        current.route(),
				plugin:       current.Plugin,
				queryActive:  qa,
				withSections: withSectionsFn(),
				sectionCount: sections,
			}
		}, func(k paneKey) {
			catalog := catalogMemo.Peek()
			current := resolvedMemo.Peek()
			scroll := s.scrollState(portrait.JoinKey("settings:", k.route))
			detail := k.plugin != "" && !k.queryActive
			var sections []SettingsPage
			if detail {
				sections = catalog.sections(k.plugin)
			}
			showSubRail := detail && len(sections) > 1 && k.withSections
			dirtyFn := func() bool {
				_ = s.state.Preferences.Get()
				_ = s.state.Appearance.Get()
				_ = s.state.Spaces.Get()
				return current.Reset != nil && current.Dirty != nil && current.Dirty()
			}
			showHeader := func() bool {
				return wide || detail || k.queryActive || dirtyFn()
			}
			ui.Show(showHeader, func() {
				pad := portrait.Settings.ColumnPadX / 2
				if !wide {
					pad = portrait.Settings.ColumnPadX
				}
				ui.Row().DragWindow().Style(
					style.Width(style.Fill), style.Height(portrait.Shell.PageBar), style.Padding(0, pad),
					style.Gap(portrait.Form.Gap), style.Align(style.Center),
					style.Dynamic(func() style.Attr {
						if scroll.Y() > 0 || showSubRail {
							return style.Of(style.BorderWidth(0, 0, portrait.Hairline, 0), style.BorderColor(portrait.TokensOf(c).Colors.Line))
						}
						return style.BorderWidth(0)
					}),
				).Children(func() {
					if k.queryActive {
						ui.Text("Search results").Role(ui.RoleHeading).Style(
							portrait.Type.UI.Attr(), style.FontWeight(600),
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
							style.Grow(1),
						)
					} else {
						ui.Text("Settings").Style(
							portrait.Type.UI.Attr(),
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
						)
						ui.Text("/").Style(
							portrait.Type.UI.Attr(),
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink4 }),
						)
						label := current.Label
						if detail {
							portrait.ButtonWith("Plugins", "Back to Plugins", portrait.ButtonSpec{
								Look: portrait.Link, Size: portrait.Sizes.Regular,
							}).Style(style.Padding(0)).OnClick(func() {
								s.OpenSettings("plugins")
								s.settingsPluginRow = current.Plugin
								s.settingsPluginRowSig.Set(current.Plugin)
							})
							ui.Text("/").Style(
								portrait.Type.UI.Attr(),
								portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink4 }),
							)
							label = catalog.plugins[current.Plugin]
						}
						ui.Text(label).Role(ui.RoleHeading).Style(
							portrait.Type.UI.Attr(), style.FontWeight(600),
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
							style.Grow(1),
						)
					}
					ui.Show(func() bool { return !k.queryActive && dirtyFn() }, func() {
						portrait.ButtonWith("Reset to defaults", "Reset "+current.Label+" to defaults", portrait.ButtonSpec{
							Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular,
							Leading: portrait.IconArrowCounterClockwise, DangerText: true,
						}).Ref(&s.settingsReset).OnClick(func() {
							s.openSettingsReset(current.route())
						})
					})
				})
			})
			if detail && len(sections) > 1 {
				if k.withSections {
					ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible), style.Align(style.Stretch)).Children(func() {
						ui.ScrollView().Key(portrait.BoxKey(portrait.JoinKey("settings-sections-", current.Plugin))).Style(
							style.Width(portrait.Settings.SubRailWidth), style.NoShrink(true), style.Height(style.Fill),
							portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Fill }),
							style.BorderWidth(0, portrait.Hairline, 0, 0),
							portrait.BorderColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
						).Children(func() {
							ui.Column().Role(ui.RoleTabList).Label(catalog.plugins[current.Plugin]+" sections").Style(
								style.Width(style.Fill),
								style.Padding(portrait.Settings.SubRailPadY, portrait.Settings.SubRailPadX, portrait.Settings.SubRailPadY, portrait.Settings.SubRailPadX),
								style.Gap(portrait.Settings.SubRailGap),
							).Children(func() {
								for i, section := range sections {
									s.settingsSubNavItem(sections, i, section)
								}
							})
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
							s.settingsBody(current, catalog, k.queryActive, scroll, true)
						})
					})
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Padding(0, portrait.Settings.ColumnPadX)).Children(func() {
					options := make([]portrait.Option, 0, len(sections))
					for _, section := range sections {
						options = append(options, portrait.Option{Value: section.route(), Label: section.Label})
					}
					selected := bindPrefSignal(
						func() string { return resolvedMemo.Get().route() },
						func(v string) { s.selectSettingsPage(v) },
					)
					selectSection := portrait.Select(selected, options,
						portrait.SelectSpec{Label: catalog.plugins[current.Plugin] + " section", Width: portrait.Form.MenuMin})
					selectSection.Key("settings-section-" + current.Plugin)
					ui.Effect(func() {
						if s.settingsSectionFocusSig.Get() {
							selectSection.Focus()
							c.Post(func() {
								s.settingsSectionFocus = false
								s.settingsSectionFocusSig.Set(false)
							})
						}
					})
				})
			} else if detail {
				c.Post(func() {
					s.settingsSectionFocus = false
					s.settingsSectionFocusSig.Set(false)
				})
			}
			s.settingsBody(current, catalog, k.queryActive, scroll, false)
		})
	})
}

func (s *Shell) settingsBody(current SettingsPage, catalog settingsCatalog, queryActive bool, scroll *ui.ScrollState, flushLeft bool) {
	ui.ScrollView().Key(portrait.BoxKey(portrait.JoinKey("settings-body-", current.route()))).
		TrackScroll(scroll).Label("Settings content").Ref(&s.settingsResults).Focusable().
		Style(style.Grow(1), style.MinWidth(0), style.MinHeight(collapsible), style.Width(style.Fill)).
		Children(func() {
			align := style.Center
			padX := portrait.Settings.ColumnPadX
			if flushLeft {
				align = style.Start
				padX = portrait.Settings.SubRailPadX
			}
			ui.Column().Style(style.Width(style.Fill), style.Align(align)).Children(func() {
				gap := portrait.Settings.GroupGap
				if queryActive {
					gap = collapsible
				}
				ui.Column().Style(
					style.Width(style.Fill),
					style.MaxWidth(portrait.SettingsContentMax(!queryActive && current.Gallery)),
					style.Padding(portrait.Settings.ColumnPadTop, padX, portrait.Settings.ColumnPadBottom, padX),
					style.Gap(gap),
				).Children(func() {
					if !queryActive {
						s.settingsMatchedQuery, s.settingsMatchedPages = "", nil
						q := SettingsQuery{}
						if current.DrawHead != nil {
							current.DrawHead(q)
						}
						if current.Draw != nil {
							current.Draw(q)
						}
						return
					}
					ui.Dynamic(func() {
						text := s.settingsQuerySig.Get()
						searchState := &settingsSearchState{}
						query := SettingsQuery{Text: text, state: searchState}
						match := SettingsQuery{Text: text}
						var matchedPages []string
						headDrawn := map[string]bool{}
						for _, page := range catalog.pages {
							page := page
							if !match.PageMatch(page) {
								continue
							}
							block := ui.Column().Key("search-page-" + page.route()).Style(style.Width(style.Fill))
							var heading ui.Element
							block.Children(func() {
								heading = ui.Column().Key("search-page-heading-" + page.route()).Style(style.Width(style.Fill))
							})
							block.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Gap(portrait.Settings.GroupGap)).Children(func() {
									searchState.page = page.route()
									if page.DrawHead != nil && (page.Plugin == "" || !headDrawn[page.Plugin]) {
										headDrawn[page.Plugin] = true
										page.DrawHead(query)
									}
									page.Draw(query)
									searchState.page = ""
								})
							})
							if searchState.hits(page.route()) == 0 {
								continue
							}
							if len(matchedPages) > 0 {
								block.Style(style.Padding(portrait.Settings.GroupGap, 0, 0, 0))
							}
							matchedPages = append(matchedPages, page.route())
							heading.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, portrait.Settings.HeadingGap, 0)).Children(func() {
									path := catalog.path(page)
									portrait.ButtonWith(path, "Open "+path, portrait.ButtonSpec{
										Look: portrait.Link, Size: portrait.Sizes.Regular,
									}).Style(style.AlignSelf(style.Start), style.Justify(style.Start), style.Padding(0)).OnClick(func() {
										s.selectSettingsPage(page.route())
									})
								})
							})
						}
						s.settingsMatchedQuery = text
						s.settingsMatchedPages = matchedPages
						if searchState.matches == 0 {
							portrait.Empty(portrait.EmptySpec{Icon: portrait.IconMagnifyingGlass, Title: "No settings match “" + text + "”"})
						}
					})
				})
			})
		})
}
