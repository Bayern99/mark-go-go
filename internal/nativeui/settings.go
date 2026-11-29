package nativeui

import (
	"sort"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) settingsDialog(c *ui.Context, width, height float32, m Model, a Actions, slots Slots) {
	pages := mergeSettingsPages(append(s.nativeSettingsPages(m, a, slots), settingsPages(slots)...))
	visible := make([]SettingsPage, 0, len(pages))
	for _, page := range pages {
		if page.Visible == nil || page.Visible() {
			visible = append(visible, page)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool { return visible[i].Order < visible[j].Order })
	if len(visible) == 0 {
		s.settingsOpen = false
		return
	}
	if !settingsPageVisible(visible, s.settingsTab) {
		s.settingsTab = visible[0].ID
	}
	if s.settingsNav == nil {
		s.settingsNav = map[string]*ui.Handle{}
	}
	if s.settingsOpen && !s.settingsEditing && (c.Shortcut(0, ui.KeySlash) || c.Shortcut(ui.Cmd, ui.KeyF)) {
		s.settingsFocus = true
	}
	searchState := &settingsSearchState{}
	query := SettingsQuery{Text: s.settingsQuery, state: searchState}
	current := settingsPageByID(visible, s.settingsTab)
	portrait.DialogShell(c, "settings dialog", &s.settingsOpen, portrait.DialogSpec{
		Label: "Settings", Width: portrait.Settings.Width, Height: portrait.Settings.Height,
		Margin: portrait.Settings.Margin, Radius: portrait.Settings.Radius, Glass: true, Keyboard: s.settingsKeys.Live(c),
	}, func() {
		sheetWidth := min(portrait.Settings.Width, max(0, width-2*portrait.Settings.Margin))
		ui.Column(c).Fill().MinWidth(0).Children(func() {
			if m.Message != "" {
				ui.Row(c).FillWidth().Padding(portrait.Form.PopoverPad, portrait.Form.PadX, 0, portrait.Form.PadX).Children(func() {
					portrait.Alert(c, portrait.Tones.Danger, m.Message, "")
				})
			}
			root := ui.Row(c).FillWidth().Grow(1).MinHeight(collapsible).MinWidth(0)
			root.Children(func() {
				if sheetWidth >= portrait.Settings.Collapse {
					railButtons := map[string]ui.Element{}
					s.settingsRail(c, visible, railButtons)
					s.settingsPane(c, current, visible, query, searchState, true)
					if query.Active() {
						for _, page := range visible {
							button, ok := railButtons[page.ID]
							if !ok {
								continue
							}
							if searchState.hits(page.ID) > 0 {
								button.Background(portrait.Colors.AccentSoft)
							} else {
								// Unmatched destinations stay fully legible and clickable;
								// only the matched surface treatment changes.
								button.Background(portrait.Clear)
							}
						}
					}
				} else {
					ui.Column(c).Fill().MinWidth(0).Children(func() {
						ui.Row(c).FillWidth().Height(portrait.Settings.Header).Padding(0, portrait.Form.PadX).Gap(portrait.Form.Gap).
							BorderWidth(0, 0, portrait.Editor.Hairline, 0).BorderColor(portrait.Colors.Line).AlignItems(ui.Center).Children(func() {
							selected := s.settingsTab
							options := make([]portrait.Option, 0, len(visible))
							for _, page := range visible {
								options = append(options, portrait.Option{Value: page.ID, Label: page.Label})
							}
							before := selected
							portrait.Select(c, &selected, options, portrait.SelectSpec{Label: "Settings category", Width: portrait.Form.MenuMin})
							if selected != before {
								s.settingsTab, s.settingsQuery = selected, ""
							}
							s.settingsSearch(c, visible).Frame().Grow(1).MinWidth(0)
							if !query.Active() && current.Reset != nil && current.Dirty != nil && current.Dirty() {
								reset := portrait.QuietIconButton(c, portrait.IconArrowCounterClockwise, "Reset "+current.Label+" to defaults").Bind(&s.settingsReset)
								if reset.Clicked() {
									s.openSettingsReset(c, current.ID)
								}
							}
							if portrait.QuietIconButton(c, portrait.IconX, "Close settings").Clicked() {
								s.settingsOpen = false
							}
						})
						s.settingsPane(c, current, visible, query, searchState, false)
					})
				}
			})
		})
	})
	resetKeyboard := s.settingsResetKeys.Live(c)
	if s.settingsResetOpen {
		page := settingsPageByID(visible, s.settingsResetID)
		label := page.Label
		if s.settingsResetID == "all" {
			label = "all settings"
		}
		settingsResetConfirm(c, &s.settingsResetOpen, portrait.ConfirmSpec{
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

// settingsResetConfirm keeps Confirm's focus contract while using the
// nested DialogShell scrim required above the Settings sheet.
func settingsResetConfirm(c *ui.Context, open *bool, spec portrait.ConfirmSpec) ui.Element {
	owner := ui.Box(c.Key("confirm:"+spec.Title)).Absolute().Size(0, 0)
	wasOpen := ui.Local(owner, "was open", func() bool { return false })
	returned := ui.Local(owner, "returned", func() bool { return false })
	if *returned {
		spec.Return.CancelFocus(c)
		*returned = false
	}
	var panel ui.Element
	owner.Children(func() {
		panel = portrait.DialogShell(c, "confirm dialog", open, portrait.DialogSpec{
			Label: spec.Title, Width: portrait.Form.DialogWidth, Role: ui.RoleAlertDialog, Glass: true, Nested: true, Keyboard: spec.Keyboard,
		}, func() {
			portrait.Type.Title.Apply(ui.Text(c, spec.Title)).FontWeight(600).TextColor(portrait.Colors.Ink).MinWidth(0).Wrap().AccessHidden(true)
			portrait.Type.Small.Apply(ui.Text(c, spec.Body)).TextColor(portrait.Colors.Ink2).MinWidth(0).Wrap().Pretty().AccessHidden(true)
			ui.Row(c).Justify(ui.End).AlignItems(ui.Center).Gap(portrait.Form.DialogGap).Wrap().Children(func() {
				if portrait.QuietButton(c, "Cancel", "Cancel").AutoFocus().Clicked() {
					*open = false
				}
				if portrait.ButtonWith(c, spec.ConfirmLabel, spec.ConfirmLabel, portrait.ButtonSpec{Look: portrait.Danger}).Clicked() {
					*open = false
					if spec.OnConfirm != nil {
						spec.OnConfirm()
					}
				}
			})
		})
		if panel.Valid() {
			panel.Padding(portrait.Form.DialogPad).Gap(portrait.Form.DialogGap).Description(spec.Body)
			portrait.Materials.Sheet.Apply(panel)
		}
	})
	if *wasOpen && !*open {
		if target := c.Resolve(*spec.Return); target.Valid() {
			spec.Return.Focus(c)
			*returned = true
		} else {
			spec.Return.CancelFocus(c)
		}
	}
	*wasOpen = *open
	return panel
}

func settingsPageVisible(pages []SettingsPage, id string) bool {
	for _, page := range pages {
		if page.ID == id {
			return true
		}
	}
	return false
}

func settingsPageByID(pages []SettingsPage, id string) SettingsPage {
	for _, page := range pages {
		if page.ID == id {
			return page
		}
	}
	return SettingsPage{}
}

func (s *Shell) settingsSearch(c *ui.Context, _ []SettingsPage) portrait.Field {
	field := portrait.SearchField(c, &s.settingsQuery, portrait.SearchSpec{Label: "Search settings", Placeholder: "Search", Shortcut: []string{"/"}, Size: portrait.Sizes.Regular, SingleFocusRing: true})
	field.Frame().Margin(portrait.Form.MenuPad, portrait.Form.PadX)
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
					s.settingsTab = s.settingsMatchedPages[0]
					key.SetText("")
					return true
				}
				return false
			}
			if strings.TrimSpace(key.Text()) != "" {
				// Consume Enter once this frame computes the matching rows.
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

func (s *Shell) settingsRail(c *ui.Context, pages []SettingsPage, buttons map[string]ui.Element) {
	rail := ui.Column(c).Width(portrait.Settings.Rail).FillHeight().Background(portrait.Colors.Fill).
		BorderWidth(0, 1, 0, 0).BorderColor(portrait.Colors.Line)
	rail.Children(func() {
		ui.Row(c).FillWidth().Height(portrait.Settings.Header).AlignItems(ui.Center).Children(func() { s.settingsSearch(c, pages) })
		nav := ui.Column(c).FillWidth().Grow(1).Padding(0, portrait.Form.PadX, portrait.Form.PadX, portrait.Form.PadX).Gap(portrait.Form.PopoverGap).
			Role(ui.RoleTabList).Label("Settings categories")
		nav.Children(func() {
			lastSection := ""
			for i, page := range pages {
				if page.Section == "Footer" {
					continue
				}
				if page.Section != "" && page.Section != lastSection {
					portrait.SectionLabel(c, strings.ToUpper(page.Section)).Padding(portrait.Settings.NavSectionGap, portrait.Form.PadX, portrait.Form.HelpGap, portrait.Form.PadX)
				}
				lastSection = page.Section
				buttons[page.ID] = s.settingsNavItem(c, pages, i, page)
			}
			ui.Spacer(c)
			for i, page := range pages {
				if page.Section == "Footer" {
					buttons[page.ID] = s.settingsNavItem(c, pages, i, page)
				}
			}
		})
	})
}

func (s *Shell) settingsNavItem(c *ui.Context, pages []SettingsPage, index int, page SettingsPage) ui.Element {
	selected := s.settingsTab == page.ID && s.settingsQuery == ""
	button := ui.ButtonBase(c.Key("settings-page-"+page.ID)).Role(ui.RoleTab).Label(page.Label).AccessSelected(selected).
		FillWidth().Height(portrait.Settings.NavRow).Padding(0, portrait.Form.PadX).Gap(portrait.Form.Gap).Radius(portrait.Radii.M).AlignItems(ui.Center).Justify(ui.Start).
		Bind(settingsHandle(s.settingsNav, page.ID))
	ink := portrait.Colors.Ink2
	if selected {
		button.Background(portrait.Colors.AccentSoft)
		ink = portrait.Colors.Accent
	} else if button.Hovered() {
		button.Background(portrait.Colors.FillHover)
		ink = portrait.Colors.Ink
	}
	button.Children(func() {
		portrait.Glyph(c, page.Icon, portrait.IconSizes.M, ink).Shrink(0)
		text := portrait.Type.UI.Apply(ui.Text(c, page.Label)).TextColor(ink).MaxLines(1).Ellipsis("…")
		if selected {
			text.FontWeight(500)
		}
	})
	if button.Clicked() {
		s.settingsTab, s.settingsQuery = page.ID, ""
	}
	if button.Focused() {
		next := -1
		switch {
		case button.Shortcut(0, ui.KeyDown):
			next = s.nextSettingsNav(pages, index, 1)
		case button.Shortcut(0, ui.KeyUp):
			next = s.nextSettingsNav(pages, index, -1)
		case button.Shortcut(0, ui.KeyHome):
			next = 0
		case button.Shortcut(0, ui.KeyEnd):
			next = len(pages) - 1
		}
		if next >= 0 && next < len(pages) {
			handle := s.settingsNav[pages[next].ID]
			if handle != nil {
				handle.Focus(c)
			}
		}
	}
	return button
}

func settingsHandle(handles map[string]*ui.Handle, id string) *ui.Handle {
	if handles[id] == nil {
		handles[id] = new(ui.Handle)
	}
	return handles[id]
}

func (s *Shell) nextSettingsNav(pages []SettingsPage, index, delta int) int {
	for next := index + delta; next >= 0 && next < len(pages); next += delta {
		if pages[next].Section != "Footer" || delta > 0 {
			return next
		}
	}
	return -1
}

func (s *Shell) settingsPane(c *ui.Context, current SettingsPage, pages []SettingsPage, query SettingsQuery, searchState *settingsSearchState, withRail bool) {
	pane := ui.Column(c).Grow(1).MinWidth(0).FillHeight()
	if !withRail {
		pane.FillWidth()
	}
	pane.Children(func() {
		scroll := s.scrollState("settings:" + s.settingsTab)
		if withRail {
			header := ui.Row(c).FillWidth().Height(portrait.Settings.Header).Padding(0, portrait.Settings.ColumnPadX/2).Gap(portrait.Form.Gap).AlignItems(ui.Center)
			if scroll.Y > 0 {
				header.BorderWidth(0, 0, portrait.Editor.Hairline, 0).BorderColor(portrait.Colors.Line)
			}
			header.Children(func() {
				if !withRail {
					ui.Spacer(c)
				} else if query.Active() {
					// The search header names what is on screen, not a
					// "Settings / Search" path into a page.
					portrait.Type.UI.Apply(ui.Text(c, "Search results")).FontWeight(600).TextColor(portrait.Colors.Ink).Role(ui.RoleHeading).Grow(1)
				} else {
					portrait.Type.UI.Apply(ui.Text(c, "Settings")).TextColor(portrait.Colors.Ink3)
					portrait.Type.UI.Apply(ui.Text(c, "/")).TextColor(portrait.Colors.Ink4)
					portrait.Type.UI.Apply(ui.Text(c, current.Label)).FontWeight(600).TextColor(portrait.Colors.Ink).Role(ui.RoleHeading).Grow(1)
				}
				if !query.Active() && current.Reset != nil && current.Dirty != nil && current.Dirty() {
					reset := portrait.ButtonWith(c, "Reset to defaults", "Reset "+current.Label+" to defaults", portrait.ButtonSpec{Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconArrowCounterClockwise}).Bind(&s.settingsReset)
					if reset.Clicked() {
						s.openSettingsReset(c, current.ID)
					}
				}
				if portrait.QuietIconButton(c, portrait.IconX, "Close settings").Clicked() {
					s.settingsOpen = false
				}
			})
		}
		ui.Scroll(c.Key("settings-body-" + s.settingsTab)).Grow(1).MinHeight(collapsible).FillWidth().TrackScroll(scroll).
			Label("Settings content").Bind(&s.settingsResults).Focusable().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				gap := portrait.Settings.GroupGap
				if query.Active() {
					gap = collapsible
				}
				ui.Column(c).FillWidth().MaxWidth(portrait.Settings.Column).Padding(portrait.Settings.ColumnPadTop, portrait.Settings.ColumnPadX, portrait.Settings.ColumnPadBottom, portrait.Settings.ColumnPadX).
					Gap(gap).Children(func() {
					if !query.Active() {
						s.settingsMatchedQuery, s.settingsMatchedPages = "", nil
						current.Draw(c, query)
						return
					}
					match := SettingsQuery{Text: query.Text}
					var matchedPages []string
					for _, page := range pages {
						if !match.PageMatch(page) {
							continue
						}
						// A page's link is drawn above its rows, but a keyword can
						// match the page's own name while none of its settings do.
						// The link is therefore filled in only once the page drew a
						// row, so a search never leaves an orphan heading or empty gap.
						block := ui.Column(c.Key("search-page-" + page.ID)).FillWidth()
						var heading ui.Element
						block.Children(func() {
							heading = ui.Column(c.Key("search-page-heading-" + page.ID)).FillWidth()
						})
						block.Children(func() {
							searchState.page = page.ID
							page.Draw(c, query)
							searchState.page = ""
						})
						if searchState.hits(page.ID) == 0 {
							continue
						}
						if len(matchedPages) > 0 {
							block.Padding(portrait.Settings.GroupGap, 0, 0, 0)
						}
						matchedPages = append(matchedPages, page.ID)
						heading.Children(func() {
							ui.Column(c).FillWidth().Padding(0, 0, portrait.Settings.HeadingGap, 0).Children(func() {
								// A link's text starts at the group headings' x, not
								// its button padding's.
								link := portrait.ButtonWith(c, page.Label, "Open "+page.Label, portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Regular}).AlignSelf(ui.Start).Justify(ui.Start).Padding(0)
								if link.Clicked() {
									s.settingsTab, s.settingsQuery = page.ID, ""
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
							s.settingsTab, s.settingsQuery = matchedPages[0], ""
							c.Invalidate()
						}
					}
					if searchState.matches == 0 {
						portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconMagnifyingGlass, Title: "No settings match “" + query.Text + "”", Description: "Try a different setting name or keyword."})
					}
				})
			})
		})
	})
}
