package nativeui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) settings(c *ui.Context, width float32, m Model, a Actions, slots Slots) {
	catalog := s.settingsCatalog(m, a, slots)
	current, pluginRow := catalog.resolve(s.settingsTab)
	if pluginRow != "" {
		s.settingsPluginRow = pluginRow
		s.settingsQuery = ""
	}
	if current.Plugin == "" {
		s.settingsSectionFocus = false
	}
	s.settingsTab = current.route()
	if s.settingsNav == nil {
		s.settingsNav = map[string]*ui.Handle{}
	}
	if !s.settingsEditing && (c.Shortcut(0, ui.KeySlash) || c.Shortcut(ui.Cmd, ui.KeyF)) {
		s.settingsFocus = true
	}
	query := SettingsQuery{Text: s.settingsQuery, state: &settingsSearchState{}}
	wide := width >= portrait.Settings.Collapse
	inset := portrait.Shell.PageInset
	paper := func(w float32) {
		slot := ui.Column(c).Grow(1).MinWidth(0).MinHeight(collapsible).Padding(inset)
		if wide {
			slot.FillHeight()
		} else {
			slot.FillWidth().Padding(0, inset, inset, inset)
		}
		slot.Children(func() {
			paperPage(c).Role(ui.RoleMain).Label("Settings").Children(func() {
				if m.Message != "" {
					ui.Row(c).FillWidth().Padding(portrait.Form.PopoverPad, portrait.Form.PadX, 0, portrait.Form.PadX).Children(func() {
						portrait.Alert(c, portrait.Tones.Danger, m.Message, "")
					})
				}
				if m.Workspace.RestoreError != "" {
					ui.Row(c).FillWidth().Padding(portrait.Form.PopoverPad, portrait.Form.PadX, 0, portrait.Form.PadX).Children(func() {
						portrait.Alert(c, portrait.Tones.Danger, m.Workspace.RestoreError, "")
					})
				}
				if !wide {
					ui.Row(c).FillWidth().Padding(portrait.Form.PadX, portrait.Settings.ColumnPadX, 0, portrait.Settings.ColumnPadX).Children(func() {
						s.settingsSearch(c).Frame().Grow(1).MinWidth(0).MaxWidth(portrait.Form.ListMax)
					})
				}
				s.settingsPane(c, current, catalog, query, wide, portrait.SettingsShowPluginSections(w))
			})
		})
	}
	if wide {
		labels := make([]string, 0, len(catalog.categories))
		for _, page := range catalog.categories {
			labels = append(labels, page.Label)
		}
		rail := portrait.SettingsCategoryWidth(c, labels, 2*scrollContentInset)
		rail = clamp(rail, portrait.Settings.RailPadX*2+portrait.IconSizes.L, min(portrait.Shell.SidebarMax, width-2*inset-portrait.Shell.PageMin))
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			s.settingsRail(c, rail, catalog.categories)
			paper(width - rail - 2*inset)
		})
	} else {
		ui.Column(c).Fill().Children(func() {
			s.settingsTopBar(c, spaceOf(m), current, catalog.categories)
			paper(width - 2*inset)
		})
	}
	resetKeyboard := s.settingsResetKeys.Live(c)
	if s.settingsResetOpen {
		page := settingsPageByID(catalog.pages, s.settingsResetID)
		label := page.Label
		if s.settingsResetID == "all" {
			label = "all settings"
		}
		portrait.Confirm(c, &s.settingsResetOpen, portrait.ConfirmSpec{
			Title: "Reset " + label + "?", Body: "Restore the defaults for " + label + ".",
			ConfirmLabel: "Reset to defaults", Return: &s.settingsReset, Keyboard: resetKeyboard,
			OnConfirm: func() {
				if s.settingsResetID == "all" || s.settingsResetID == "appearance" {
					s.noteSpaceTrigger(c, false)
				}
				if s.settingsResetID == "all" && a.ResetPreferencePrefixes != nil {
					a.ResetPreferencePrefixes("mgo.", "feynman.")
				} else if page.Reset != nil {
					page.Reset()
				}
			},
		})
	}
}

func (s *Shell) openSettingsReset(c *ui.Context, id string) {
	s.settingsResetID, s.settingsResetOpen = id, true
	if c.KeyboardInput() {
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

func (s *Shell) settingsSearch(c *ui.Context) portrait.Field {
	field := portrait.SearchField(c, &s.settingsQuery, portrait.SearchSpec{Label: "Search settings", Placeholder: "Search", Shortcut: []string{"/"}, Size: portrait.Sizes.Regular, SingleFocusRing: true})
	field.Frame().Role(ui.RoleGroup).Label("Settings search field")
	field.Input().TextColor(portrait.Colors.Ink).PlaceholderColor(portrait.Colors.Ink2).Bind(&s.settingsSearchFocus)
	if s.settingsFocus {
		field.Input().Focus()
		s.settingsFocus = false
	}
	field.Input().OnTextKey(func(key ui.TextKey) bool {
		switch key.Key {
		case ui.KeyEscape:
			if key.Text() != "" {
				key.SetText("")
				return true
			}
		case ui.KeyDown:
			s.settingsResults.Focus(c)
			return true
		case ui.KeyEnter:
			if s.settingsMatchedQuery == key.Text() {
				s.settingsSubmitQuery = ""
				if len(s.settingsMatchedPages) > 0 {
					s.selectSettingsPage(s.settingsMatchedPages[0])
					key.SetText("")
					return true
				}
				return false
			}
			if strings.TrimSpace(key.Text()) != "" {
				s.settingsSubmitQuery = key.Text()
				return true
			}
			return false
		}
		return false
	})
	s.settingsEditing = field.Frame().FocusWithin()
	return field
}

func (s *Shell) settingsBack(c *ui.Context) {
	back := portrait.QuietIconButton(c, portrait.IconArrowLeft, "Close settings")
	if back.Clicked() {
		s.closeSettings()
		c.Invalidate()
	}
	if s.settingsEntering {
		back.Focus()
	}
}

func (s *Shell) settingsRail(c *ui.Context, width float32, pages []SettingsPage) {
	pad := portrait.Settings.RailPadX
	ui.Column(c).Width(width).FillHeight().Shrink(0).Padding(portrait.Shell.PageInset, 0).
		Role(ui.RoleNavigation).Label("Settings navigation").Children(func() {
		ui.Row(c).FillWidth().Height(portrait.Shell.PageBar).DragWindow()
		ui.Row(c).FillWidth().Height(portrait.Shell.Row).Margin(portrait.Form.Gap, 0, 0, 0).Padding(0, pad).
			AlignItems(ui.Center).Gap(portrait.Form.Gap).DragWindow().Children(func() {
			s.settingsBack(c)
			portrait.Label(c, "Settings").FontWeight(600)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			s.settingsSearch(c).Frame().Grow(1).Margin(portrait.Settings.RailSearchPad, pad, portrait.Settings.RailSearchPad, pad)
		})
		ui.Column(c).FillWidth().Grow(1).MinHeight(collapsible).Padding(0, pad, 0, pad).
			Role(ui.RoleTabList).Label("Settings categories").Children(func() {
			ui.Scroll(c).FillWidth().Grow(1).MinHeight(collapsible).Padding(scrollContentInset, 0).Gap(portrait.Settings.RailNavGap).Children(func() {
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
					item := s.settingsNavItem(c, pages, i, page)
					if topMargin > 0 {
						item.Margin(topMargin, 0, 0, 0)
					}
				}
			})
			for i, page := range pages {
				if page.Section == "Footer" {
					ui.Column(c).FillWidth().Padding(scrollContentInset, 0).Children(func() { s.settingsNavItem(c, pages, i, page) })
				}
			}
		})
	})
}

func (s *Shell) settingsTopBar(c *ui.Context, space portrait.Space, current SettingsPage, pages []SettingsPage) {
	inset := portrait.Shell.PageInset
	ui.Row(c).FillWidth().Height(portrait.Settings.TopBar).Padding(0, inset*2, 0, max(inset*2, c.TitleBar().Left)).
		AlignItems(ui.Center).Gap(portrait.Form.Gap).DragWindow().Role(ui.RoleNavigation).Label("Settings navigation").Children(func() {
		s.settingsBack(c)
		space.Swatch(ui.Box(c).Size(portrait.Shell.Swatch, portrait.Shell.Swatch).Radius(portrait.Radii.XS).AccessHidden(true))
		portrait.Label(c, "Space · "+space.Label).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		selected := current.category()
		options := make([]portrait.Option, 0, len(pages))
		for _, page := range pages {
			options = append(options, portrait.Option{Value: page.ID, Label: page.Label})
		}
		portrait.Select(c, &selected, options, portrait.SelectSpec{Label: "Settings category", Width: portrait.Form.MenuMin})
		if selected != current.category() {
			s.selectSettingsPage(selected)
		}
	})
}

func (s *Shell) settingsNavItem(c *ui.Context, pages []SettingsPage, index int, page SettingsPage) ui.Element {
	route := page.route()
	selected := (s.settingsTab == route || page.ID == "plugins" && strings.HasPrefix(s.settingsTab, "plugins/")) && s.settingsQuery == ""
	button := ui.ButtonBase(c.Key(portrait.BoxKey(portrait.JoinKey("settings-page-", route)))).Role(ui.RoleTab).Label(page.Label).AccessSelected(selected).
		FillWidth().Height(portrait.Settings.NavRow).Padding(0, portrait.Form.PadX).Gap(portrait.Settings.NavIconGap).Radius(portrait.Radii.M).AlignItems(ui.Center).Justify(ui.Start).
		Bind(settingsHandle(s.settingsNav, route))
	if selected {
		portrait.ClearHover(button)
	} else {
		portrait.RowHover(button, button.Hovered())
		button.ZIndex(1)
	}
	ink, iconInk := portrait.Colors.Ink2, portrait.Colors.Ink2
	if selected {
		ink, iconInk = portrait.Colors.Ink, portrait.Colors.Accent
	} else if button.Hovered() {
		ink, iconInk = portrait.Colors.Ink, portrait.Colors.Ink
	}
	button.Children(func() {
		portrait.RowCapsule(c, button, selected, "settings-nav")
		if page.Plugin == "" {
			portrait.TileGlyph(c, page.Icon, portrait.TileSpec{Color: iconInk, Selected: selected}).Shrink(0).ZIndex(1)
		}
		text := portrait.Type.UI.Apply(ui.Text(c, page.Label)).TextColor(ink).ZIndex(1).MaxLines(1).Ellipsis("…")
		if selected {
			text.FontWeight(500)
		}
	})
	if button.Clicked() {
		s.selectSettingsPage(route)
	}
	if page.Plugin != "" && selected && s.settingsSectionFocus {
		s.settingsSectionFocus = false
		button.Focus()
	}
	s.handleSettingsNavKeys(c, button, pages, index)
	return button
}

func (s *Shell) settingsSubNavItem(c *ui.Context, pages []SettingsPage, index int, page SettingsPage) {
	route := page.route()
	selected := s.settingsTab == route && s.settingsQuery == ""
	button := ui.ButtonBase(c.Key(portrait.BoxKey(portrait.JoinKey("settings-page-", route)))).Role(ui.RoleTab).Label(page.Label).AccessSelected(selected).
		FillWidth().Height(portrait.Settings.NavRow).Padding(0, portrait.Form.PadX).Gap(portrait.Settings.NavIconGap).Radius(portrait.Radii.M).AlignItems(ui.Center).Justify(ui.Start).
		Bind(settingsHandle(s.settingsNav, route))
	if selected {
		portrait.ClearHover(button)
	} else {
		portrait.RowHover(button, button.Hovered())
		button.ZIndex(1)
	}
	ink, iconInk := portrait.Colors.Ink2, portrait.Colors.Ink2
	if selected {
		ink, iconInk = portrait.Colors.Ink, portrait.Colors.Accent
	} else if button.Hovered() {
		ink, iconInk = portrait.Colors.Ink, portrait.Colors.Ink
	}
	button.Children(func() {
		if selected {
			pill := ui.Box(c.Key("sub-active-pill")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Radius(portrait.Radii.M).Background(portrait.Colors.AccentSoft).AccessHidden(true).IgnoreInput(true)
			pill.Transition(portrait.CapsuleTransition(c, portrait.JoinKey("capsule:settings-sub-", page.Plugin)))
			pill.Children(func() {
				ui.Box(c.Key("sub-active-bar")).Width(portrait.Settings.SubRailBar).Height(portrait.IconSizes.M).
					Absolute().Left(0).Top((portrait.Settings.NavRow - portrait.IconSizes.M) / 2).
					Radius(portrait.Radii.Pill).Background(portrait.Colors.Accent).AccessHidden(true).IgnoreInput(true)
			})
		}
		if page.Icon != portrait.IconNone {
			portrait.Glyph(c, page.Icon, portrait.IconSizes.M, iconInk).Shrink(0).ZIndex(1)
		}
		text := portrait.Type.UI.Apply(ui.Text(c, page.Label)).TextColor(ink).ZIndex(1).MaxLines(1).Ellipsis("…")
		if selected {
			text.FontWeight(600)
		}
	})
	if button.Clicked() {
		s.selectSettingsPage(route)
	}
	if page.Plugin != "" && selected && s.settingsSectionFocus {
		s.settingsSectionFocus = false
		button.Focus()
	}
	s.handleSettingsNavKeys(c, button, pages, index)
}

func (s *Shell) handleSettingsNavKeys(c *ui.Context, button ui.Element, pages []SettingsPage, index int) {
	if !button.Focused() {
		return
	}
	next := -1
	switch {
	case button.Shortcut(0, ui.KeyDown):
		next = index + 1
	case button.Shortcut(0, ui.KeyUp):
		next = index - 1
	case button.Shortcut(0, ui.KeyHome):
		next = 0
	case button.Shortcut(0, ui.KeyEnd):
		next = len(pages) - 1
	}
	if next >= 0 && next < len(pages) {
		handle := s.settingsNav[pages[next].route()]
		if handle != nil {
			handle.Focus(c)
		}
	}
}

func settingsHandle(handles map[string]*ui.Handle, id string) *ui.Handle {
	if handles[id] == nil {
		handles[id] = new(ui.Handle)
	}
	return handles[id]
}

func (s *Shell) settingsPane(c *ui.Context, current SettingsPage, catalog settingsCatalog, query SettingsQuery, wide, withSections bool) {
	pane := ui.Column(c).Grow(1).MinWidth(0).MinHeight(collapsible).FillWidth()
	pane.Children(func() {
		scroll := s.scrollState(portrait.JoinKey("settings:", current.route()))
		detail := current.Plugin != "" && !query.Active()
		var sections []SettingsPage
		if detail {
			sections = catalog.sections(current.Plugin)
		}
		showSubRail := detail && len(sections) > 1 && withSections
		if wide || detail || query.Active() || current.Reset != nil && current.Dirty != nil && current.Dirty() {
			pad := portrait.Settings.ColumnPadX / 2
			if !wide {
				pad = portrait.Settings.ColumnPadX
			}
			header := ui.Row(c).FillWidth().Height(portrait.Shell.PageBar).Padding(0, pad).Gap(portrait.Form.Gap).AlignItems(ui.Center).DragWindow()
			if scroll.Y > 0 || showSubRail {
				header.BorderWidth(0, 0, portrait.Editor.Hairline, 0).BorderColor(portrait.Colors.Line)
			}
			header.Children(func() {
				if query.Active() {
					portrait.Type.UI.Apply(ui.Text(c, "Search results")).FontWeight(600).TextColor(portrait.Colors.Ink).Role(ui.RoleHeading).Grow(1)
				} else {
					portrait.Type.UI.Apply(ui.Text(c, "Settings")).TextColor(portrait.Colors.Ink3)
					portrait.Type.UI.Apply(ui.Text(c, "/")).TextColor(portrait.Colors.Ink4)
					label := current.Label
					if detail {
						back := portrait.ButtonWith(c, "Plugins", "Back to Plugins", portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Regular}).Padding(0)
						if back.Clicked() {
							s.OpenSettings("plugins")
							s.settingsPluginRow = current.Plugin
						}
						portrait.Type.UI.Apply(ui.Text(c, "/")).TextColor(portrait.Colors.Ink4)
						label = catalog.plugins[current.Plugin]
					}
					portrait.Type.UI.Apply(ui.Text(c, label)).FontWeight(600).TextColor(portrait.Colors.Ink).Role(ui.RoleHeading).Grow(1)
				}
				if !query.Active() && current.Reset != nil && current.Dirty != nil && current.Dirty() {
					reset := portrait.ButtonWith(c, "Reset to defaults", "Reset "+current.Label+" to defaults", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconArrowCounterClockwise, DangerText: true}).Bind(&s.settingsReset)
					if reset.Clicked() {
						s.openSettingsReset(c, current.route())
					}
				}
			})
		}
		if detail {
			if len(sections) > 1 {
				if withSections {
					ui.Row(c).FillWidth().Grow(1).MinHeight(collapsible).AlignItems(ui.Stretch).Children(func() {
						ui.Scroll(c.Key(portrait.BoxKey(portrait.JoinKey("settings-sections-", current.Plugin)))).Width(portrait.Settings.SubRailWidth).Shrink(0).FillHeight().
							Background(portrait.Colors.Fill).BorderWidth(0, portrait.Editor.Hairline, 0, 0).BorderColor(portrait.Colors.Line).Children(func() {
							ui.Column(c).FillWidth().Padding(portrait.Settings.SubRailPadY, portrait.Settings.SubRailPadX, portrait.Settings.SubRailPadY, portrait.Settings.SubRailPadX).Gap(portrait.Settings.SubRailGap).
								Role(ui.RoleTabList).Label(catalog.plugins[current.Plugin] + " sections").Children(func() {
								for i, section := range sections {
									s.settingsSubNavItem(c, sections, i, section)
								}
							})
						})
						ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
							s.settingsBody(c, current, catalog, query, scroll, true)
						})
					})
					return
				}
				ui.Row(c).FillWidth().Padding(0, portrait.Settings.ColumnPadX).Children(func() {
					selected := current.route()
					options := make([]portrait.Option, 0, len(sections))
					for _, section := range sections {
						options = append(options, portrait.Option{Value: section.route(), Label: section.Label})
					}
					selectSection := portrait.Select(c.Key("settings-section-"+current.Plugin), &selected, options,
						portrait.SelectSpec{Label: catalog.plugins[current.Plugin] + " section", Width: portrait.Form.MenuMin})
					if s.settingsSectionFocus {
						s.settingsSectionFocus = false
						selectSection.Focus()
					}
					if selected != current.route() {
						s.selectSettingsPage(selected)
					}
				})
			} else {
				s.settingsSectionFocus = false
			}
		}
		s.settingsBody(c, current, catalog, query, scroll, false)
	})
}

func (s *Shell) settingsBody(c *ui.Context, current SettingsPage, catalog settingsCatalog, query SettingsQuery, scroll *ui.ScrollState, flushLeft bool) {
	searchState := query.state
	ui.Scroll(c.Key(portrait.BoxKey(portrait.JoinKey("settings-body-", current.route())))).Grow(1).MinWidth(0).MinHeight(collapsible).FillWidth().TrackScroll(scroll).
		Label("Settings content").Bind(&s.settingsResults).Focusable().Children(func() {
		align := ui.Center
		padX := portrait.Settings.ColumnPadX
		if flushLeft {
			align = ui.Start
			padX = portrait.Settings.SubRailPadX
		}
		ui.Column(c).FillWidth().AlignItems(align).Children(func() {
			gap := portrait.Settings.GroupGap
			if query.Active() {
				gap = collapsible
			}
			ui.Column(c).FillWidth().MaxWidth(portrait.SettingsContentMax(!query.Active() && current.Gallery)).Padding(portrait.Settings.ColumnPadTop, padX, portrait.Settings.ColumnPadBottom, padX).
				Gap(gap).Children(func() {
				if !query.Active() {
					s.settingsMatchedQuery, s.settingsMatchedPages = "", nil
					if current.DrawHead != nil {
						current.DrawHead(c, query)
					}
					current.Draw(c, query)
					return
				}
				match := SettingsQuery{Text: query.Text}
				var matchedPages []string
				headDrawn := map[string]bool{}
				for _, page := range catalog.pages {
					if !match.PageMatch(page) {
						continue
					}
					block := ui.Column(c.Key("search-page-" + page.route())).FillWidth()
					var heading ui.Element
					block.Children(func() {
						heading = ui.Column(c.Key("search-page-heading-" + page.route())).FillWidth()
					})
					block.Children(func() {
						ui.Column(c).FillWidth().Gap(portrait.Settings.GroupGap).Children(func() {
							searchState.page = page.route()
							if page.DrawHead != nil && (page.Plugin == "" || !headDrawn[page.Plugin]) {
								headDrawn[page.Plugin] = true
								page.DrawHead(c, query)
							}
							page.Draw(c, query)
							searchState.page = ""
						})
					})
					if searchState.hits(page.route()) == 0 {
						continue
					}
					if len(matchedPages) > 0 {
						block.Padding(portrait.Settings.GroupGap, 0, 0, 0)
					}
					matchedPages = append(matchedPages, page.route())
					heading.Children(func() {
						ui.Column(c).FillWidth().Padding(0, 0, portrait.Settings.HeadingGap, 0).Children(func() {
							path := catalog.path(page)
							link := portrait.ButtonWith(c, path, "Open "+path, portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Regular}).AlignSelf(ui.Start).Justify(ui.Start).Padding(0)
							if link.Clicked() {
								s.selectSettingsPage(page.route())
							}
						})
					})
				}
				s.settingsMatchedQuery = query.Text
				s.settingsMatchedPages = matchedPages
				if s.settingsSubmitQuery != "" {
					pending := s.settingsSubmitQuery
					s.settingsSubmitQuery = ""
					if pending == query.Text && len(matchedPages) > 0 {
						s.selectSettingsPage(matchedPages[0])
						c.Invalidate()
					}
				}
				if searchState.matches == 0 {
					portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconMagnifyingGlass, Title: "No settings match “" + query.Text + "”"})
				}
			})
		})
	})
}
