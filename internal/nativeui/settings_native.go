package nativeui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarHiddenPreference  = "mgo.sidebar.hidden"
	sidebarViewPreference    = "mgo.sidebar.view"
	sidebarWidthPreference   = "mgo.sidebarWidth"
	sidebarSplitPreference   = "mgo.sidebarSplit"
	researchHiddenPreference = "mgo.research.hidden"
	researchWidthPreference  = "mgo.researchWidth"
	defaultViewPreference    = "mgo.viewMode.default"
	readingSizePreference    = "mgo.editor.readingSize"
	readingWidthPreference   = "mgo.editor.readingWidth"
	codeSizePreference       = "mgo.editor.codeSize"
	lineNumbersPreference    = "mgo.editor.lineNumbers"
	spaceFolderKeyword       = "each folder keeps its own pigment scenery and accent"
)

func preference(m Model, key, fallback string) string {
	if value := m.Preferences[key]; value != "" {
		return value
	}
	return fallback
}

func setPreference(a Actions, key, value string) {
	if a.SetPreference != nil {
		a.SetPreference(key, value)
	}
}

func resetPreferences(a Actions, keys ...string) {
	if a.ResetPreferences != nil {
		a.ResetPreferences(keys...)
	}
}

func (s *Shell) nativeSettingsPages(m Model, a Actions, slots Slots) []SettingsPage {
	generalKeys := []string{sidebarHiddenPreference, sidebarViewPreference, defaultViewPreference}
	editorKeys := []string{readingSizePreference, readingWidthPreference, codeSizePreference, lineNumbersPreference}
	dirtyKeys := func(keys ...string) func() bool {
		return func() bool {
			for _, key := range keys {
				if m.Preferences[key] != "" {
					return true
				}
			}
			return false
		}
	}
	pages := []SettingsPage{
		{
			ID: "general", Label: "General", Icon: portrait.IconSlidersHorizontal, Order: 10,
			Keywords: []string{"sidebar navigation files outline documents default preview markdown", "Keep the workspace navigation visible.", "Choose Files or Outline for a new window."},
			Dirty:    dirtyKeys(generalKeys...), Reset: func() {
				resetPreferences(a, generalKeys...)
			},
			Draw: func(c *ui.Context, q SettingsQuery) {
				if !q.Active() || q.Matches("Show sidebar", "Keep the workspace navigation visible.", "sidebar navigation") || q.Matches("Default navigation view", "Choose Files or Outline for a new window.", "files outline navigation") {
					portrait.SettingsCardGroup(c, "Sidebar", func(rows *portrait.Rows) {
						if q.Match("Show sidebar", "Keep the workspace navigation visible.", "sidebar navigation") {
							rows.Row(portrait.RowSpec{Title: "Show sidebar"}, func() {
								visible := preference(m, sidebarHiddenPreference, "") != "on"
								if portrait.Switch(c.Key("settings-show-sidebar"), &visible).Label("Show sidebar").Changed() {
									s.hideSidebar = !visible
									if visible {
										setPreference(a, sidebarHiddenPreference, "")
									} else {
										setPreference(a, sidebarHiddenPreference, "on")
									}
								}
							})
						}
						if q.Match("Default navigation view", "Choose Files or Outline for a new window.", "files outline navigation") {
							rows.Row(portrait.RowSpec{Title: "Default navigation view", Description: "For new windows."}, func() {
								view := preference(m, sidebarViewPreference, "files")
								before := view
								portrait.Select(c, &view, []portrait.Option{{Value: "files", Label: "Files"}, {Value: "outline", Label: "Outline"}}, portrait.SelectSpec{Label: "Default navigation view"})
								if view != before {
									s.outline = view == "outline"
									setPreference(a, sidebarViewPreference, view)
								}
							})
						}
					})
				}
				if !q.Active() || q.Matches("Default view", "Used when a document has no saved view.", "documents preview markdown") {
					portrait.SettingsCardGroup(c, "Documents", func(rows *portrait.Rows) {
						if q.Match("Default view", "Used when a document has no saved view.", "documents preview markdown") {
							rows.Row(portrait.RowSpec{Title: "Default view", Description: "Used when a document has no saved view."}, func() {
								mode := preference(m, defaultViewPreference, "preview")
								selected := 0
								if mode == "markdown" {
									selected = 1
								}
								before := selected
								portrait.Segmented(c, &selected, []string{"Preview", "Markdown"}, "Default document view")
								if selected != before {
									setPreference(a, defaultViewPreference, []string{"preview", "markdown"}[selected])
								}
							})
						}
					})
				}
			},
		},
		{
			ID: "appearance", Label: "Appearance", Icon: portrait.IconPalette, Order: 20, Gallery: true,
			Keywords: []string{"appearance theme system light dark wu xing wuxing space spaces 五行 五行境 pigment scenery accent workspace", allSpaceKeywords, artKeywords, "Choose Light, Dark, or follow macOS automatically.", spaceFolderKeyword},
			Dirty: func() bool {
				return m.Appearance != portrait.System || m.Spaces[m.Workspace.Root] != "" || artworkChoice(m) != artworkTitleAndSidebar
			},
			Reset: func() { resetPreferences(a, appearancePreference, spacePreference+m.Workspace.Root, artPreference) },
			Draw:  func(c *ui.Context, q SettingsQuery) { s.appearanceSettingsPage(c, m, a, q) },
		},
		{
			ID: "editor", Label: "Editor", Icon: portrait.IconFileText, Order: 30,
			Keywords: []string{"editor reading text size line width narrow default wide markdown source code size line numbers folded headings table widths reset", "Reading text size in points.", "Maximum reading column width.", "Markdown source text size in points.", "Show line numbers in Markdown source."},
			Dirty:    dirtyKeys(editorKeys...), Reset: func() { resetPreferences(a, editorKeys...) },
			Draw: func(c *ui.Context, q SettingsQuery) { s.editorSettingsPage(c, m, a, q) },
		},
		{
			ID: "shortcuts", Label: "Shortcuts", Icon: portrait.IconCommand, Order: 40,
			Keywords: shortcutSettingsKeywords(),
			Draw:     func(c *ui.Context, q SettingsQuery) { shortcutSettings(c, q) },
		},
		{
			ID: "plugins", Section: "Workspace", Label: "Plugins", Icon: portrait.IconPuzzlePiece, Order: 200,
			Keywords: []string{"plugins feynman research genui generation view git checkpoints enable disable configure"},
			Draw: func(c *ui.Context, q SettingsQuery) {
				settings := pluginSettings(m, a)
				if q.Active() && !slices.ContainsFunc(settings, func(setting pluginSetting) bool { return setting.matches(q) }) {
					return
				}
				ui.Column(c).FillWidth().Gap(portrait.Settings.HeadingGap).Children(func() {
					portrait.GroupHeading(c, "Optional plugins")
					ui.Column(c).FillWidth().Gap(portrait.Settings.GroupGap).Children(func() {
						for _, setting := range settings {
							if q.Match(setting.title, setting.description, setting.keyword) {
								s.settingsPluginCard(c.Key(setting.id()), setting, setting.settingsRoute(slots.Settings), slots.PluginReadiness[setting.id()])
							}
						}
					})
				})
			},
		},
		{
			ID: "export", Section: "Workspace", Label: "Export", Icon: portrait.IconExport, Order: 220,
			Keywords: []string{"export pdf paper size a4 us letter print pandoc path docx pptx epub rtf latex", "Choose the paper size used for PDF export."},
			Dirty:    dirtyKeys(PaperSizePreference, PandocPathPreference), Reset: func() { resetPreferences(a, PaperSizePreference, PandocPathPreference) },
			Draw: func(c *ui.Context, q SettingsQuery) {
				pdfMatch := q.Matches("Paper size", "Choose the paper size used for PDF export.", "export pdf a4 us letter print")
				pandocMatch := q.Matches("Pandoc path", "Optional absolute path to the Pandoc executable.", "export pandoc path docx pptx epub rtf latex") || q.Matches("Pandoc status", "Test the configured Pandoc installation.", "pandoc test refresh status")
				if q.Active() && !pdfMatch && !pandocMatch {
					return
				}
				if pdfMatch {
					portrait.SettingsCardGroup(c, "PDF", func(rows *portrait.Rows) {
						if !q.Match("Paper size", "Choose the paper size used for PDF export.", "export pdf a4 us letter print") {
							return
						}
						rows.Row(portrait.RowSpec{Title: "Paper size"}, func() {
							selected := 0
							if PaperSize(m.Preferences[PaperSizePreference]) == pdf.PaperLetter {
								selected = 1
							}
							before := selected
							portrait.Segmented(c, &selected, []string{"A4", "US Letter"}, "Paper size")
							if selected != before {
								setPreference(a, PaperSizePreference, []string{"a4", "letter"}[selected])
							}
						})
					})
				}
				if pandocMatch {
					portrait.SettingsCardGroup(c, "Pandoc", func(rows *portrait.Rows) {
						if q.Match("Pandoc path", "Optional absolute path to the Pandoc executable.", "export pandoc path docx pptx epub rtf latex") {
							rows.Row(portrait.RowSpec{Title: "Pandoc path", Description: "Optional absolute path to the Pandoc executable.", Stacked: true}, func() {
								value := m.Preferences[PandocPathPreference]
								field := portrait.TextField(c.Key("settings-pandoc-path"), &value, portrait.FieldSpec{Label: "Pandoc path", Placeholder: "/opt/homebrew/bin/pandoc"})
								input := field.Input()
								field.Frame().FillWidth()
								if input.Changed() {
									setPreference(a, PandocPathPreference, value)
								}
							})
						}
						if q.Match("Pandoc status", "Test the configured Pandoc installation.", "pandoc test refresh status") {
							status := m.PandocStatus
							if status == "" {
								status = "Not found"
							}
							rows.Row(portrait.RowSpec{Title: "Pandoc status", Stacked: true}, func() {
								ui.Row(c).FillWidth().Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
									portrait.SettingsStatus(c, status, portrait.Tones.Neutral).Grow(1).MinWidth(0)
									if portrait.PrimaryButton(c, "Test & Refresh", "Test and refresh Pandoc status").Clicked() && a.RefreshPandoc != nil {
										a.RefreshPandoc()
									}
								})
								if m.PandocDetail != "" {
									diagnostics := ui.Column(c.Key("settings-pandoc-status"))
									open := ui.Local(diagnostics, "pandoc-diagnostics", func() bool { return false })
									diagnostics.Children(func() {
										portrait.Disclosure(c.Key("settings-pandoc-diagnostics"), "Pandoc diagnostics", open, portrait.DisclosureSpec{}, func() {
											portrait.OutputBlock(c, "Pandoc self-check", m.PandocDetail)
										})
									})
								}
							})
						}
					})
				}
			},
		},
		{
			ID: "diagnostics", Section: "Footer", Label: "Diagnostics", Icon: portrait.IconWrench, Order: 900,
			Keywords: []string{"diagnostics application preferences file reveal finder reset all settings", "Copy the readiness of every external dependency.", "dependencies readiness report bug"},
			Draw: func(c *ui.Context, q SettingsQuery) {
				if q.Active() && !q.Matches("Preferences file", m.PreferenceFile, "preferences path finder") && !q.Matches("Reset all settings", "Restore every application and research preference.", "reset preferences") && !q.Matches("Copy diagnostics", "Copy the readiness of every external dependency.", "dependencies readiness report bug") {
					return
				}
				portrait.SettingsCardGroup(c, "Application", func(rows *portrait.Rows) {
					if q.Match("Copy diagnostics", "Copy the readiness of every external dependency.", "dependencies readiness report bug") {
						rows.Row(portrait.RowSpec{Title: "Copy diagnostics", Description: "Copy the readiness of every external dependency."}, func() {
							if portrait.SecondaryButton(c, "Copy diagnostics", "Copy diagnostics").Clicked() {
								copyDiagnostics(c)
							}
						})
					}
					if q.Match("Preferences file", m.PreferenceFile, "preferences path finder") {
						rows.Row(portrait.RowSpec{Title: "Preferences file", Description: m.PreferenceFile}, func() {
							if portrait.SecondaryButton(c, "Reveal in Finder", "Reveal preferences in Finder").Clicked() && a.RevealPreferences != nil {
								a.RevealPreferences()
							}
						})
					}
					if q.Match("Reset all settings", "Restore every application and research preference.", "reset preferences") {
						rows.Row(portrait.RowSpec{Title: "Reset all settings", Description: "Restore every application and research preference."}, func() {
							reset := portrait.ButtonWith(c, "Reset all settings", "Reset all settings", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, DangerText: true}).Bind(&s.settingsReset)
							if reset.Clicked() {
								s.openSettingsReset(c, "all")
							}
						})
					}
				})
			},
		},
	}
	if slices.ContainsFunc(slots.Settings, func(page SettingsPage) bool { return page.Plugin == "feynman" }) {
		keys := []string{researchHiddenPreference, researchWidthPreference}
		pages = append(pages, SettingsPage{
			ID: "general", Plugin: "feynman", Label: "General", Icon: portrait.IconSlidersHorizontal, Order: 90,
			Keywords: []string{"research feynman panel width divider resize", "Keep Feynman beside the document when there is room."},
			Dirty:    dirtyKeys(keys...),
			Reset: func() {
				resetPreferences(a, keys...)
			},
			Draw: func(c *ui.Context, q SettingsQuery) {
				if !q.Active() || q.Matches("Show research panel", "Keep Feynman beside the document when there is room.", "research feynman") || q.Matches("Panel width", "Drag the divider to resize. The default is 376 points.", "research width") {
					portrait.SettingsCardGroup(c, "Research panel", func(rows *portrait.Rows) {
						if q.Match("Show research panel", "Keep Feynman beside the document when there is room.", "research feynman") {
							rows.Row(portrait.RowSpec{Title: "Show research panel"}, func() {
								visible := s.researchRequested
								if portrait.Switch(c.Key("settings-show-research"), &visible).Label("Show research panel").Changed() {
									s.setResearchRequested(a, visible)
								}
							})
						}
						if q.Match("Panel width", "Drag the divider to resize. The default is 376 points.", "research width") {
							spec := portrait.RowSpec{Title: "Panel width", Description: "Drag the divider to resize. The default is 376 points."}
							if m.Preferences[researchWidthPreference] != "" {
								spec.Reset = func() { resetPreferences(a, researchWidthPreference) }
							}
							rows.Row(spec, func() {
								width := preference(m, researchWidthPreference, strconv.Itoa(int(portrait.Shell.ResearchWidth)))
								portrait.Type.UI.Apply(ui.Text(c, width+" pt")).TextColor(portrait.Colors.Ink2)
							})
						}
					})
				}
			},
		})
	}
	return pages
}

func (s *Shell) settingsPluginCard(c *ui.Context, setting pluginSetting, route string, current func() (readiness.Readiness, bool)) {
	locate := s.settingsPluginRow == setting.id()
	status, statusTone := "", portrait.Tones.Neutral
	if current != nil {
		result, setUp := current()
		status, statusTone = pluginReadinessLook(result.State, setUp)
	}
	card := portrait.RaisedCard(c).FillWidth().Role(ui.RoleGroup).Label(setting.title)
	var target, toggle ui.Element
	card.Children(func() {
		ui.Row(c).FillWidth().MinHeight(portrait.Settings.Row).AlignItems(ui.Stretch).Children(func() {
			if route == "" {
				target = ui.Row(c)
			} else {
				target = ui.ButtonBase(c.Key("configure")).Label("Configure " + setting.title).
					Description(pluginCardDescription(setting.description, status)).Radius(portrait.Radii.L)
			}
			target.Grow(1).MinWidth(0).Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX).
				Gap(portrait.Settings.RowGap).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(portrait.Form.HelpGap).Children(func() {
					portrait.Label(c, setting.title).MaxLines(2).Ellipsis("…")
					portrait.Caption(c, setting.description).MaxLines(2).Ellipsis("…").Wrap()
					if current != nil {
						portrait.SettingsStatus(c, status, statusTone)
					}
				})
				if route != "" {
					portrait.Label(c, "Configure →").FontWeight(500).TextColor(portrait.Colors.Ink2)
				}
			})
			ui.Row(c).Padding(0, portrait.Settings.RowPadX, 0, 0).AlignItems(ui.Center).Children(func() {
				on := setting.on
				toggle = portrait.Switch(c.Key("settings-plugin-"+setting.id()), &on).Label("Enable " + setting.name)
				if toggle.Changed() && setting.set != nil {
					setting.set(on)
				}
			})
		})
	})
	focus := toggle
	if route != "" {
		portrait.ClickableCardFeedback(c, card, target)
		if target.Clicked() {
			s.OpenSettings(route)
		}
		focus = target
	}
	if locate {
		s.settingsPluginRow = ""
		focus.Focus(ui.FocusOptions{PreventScroll: true})
		card.ScrollIntoView()
	}
}

func pluginCardDescription(description, status string) string {
	if status == "" {
		return description
	}
	if description == "" {
		return status
	}
	return description + " · " + status
}

func pluginReadinessLook(state readiness.State, setUp bool) (string, portrait.Tone) {
	if !setUp {
		return "Not set up", portrait.Tones.Neutral
	}
	switch state {
	case readiness.Ready:
		return "Ready", portrait.Tones.Success
	case readiness.NotInstalled:
		return "Not installed", portrait.Tones.Danger
	case readiness.NeedsLogin:
		return "Needs sign-in", portrait.Tones.Warning
	case readiness.Outdated:
		return "Update needed", portrait.Tones.Danger
	case readiness.Broken:
		return "Not working", portrait.Tones.Danger
	case readiness.Unverified:
		return "Unverified", portrait.Tones.Neutral
	case readiness.Checking:
		return "Checking…", portrait.Tones.Neutral
	default:
		return "Not checked", portrait.Tones.Neutral
	}
}

var (
	spaceSearchIndex, allSpaceKeywords = buildSpaceSearchIndex()
	appearanceOptions                  = []string{string(portrait.System), string(portrait.Light), string(portrait.Dark)}
)

func buildSpaceSearchIndex() (map[string]string, string) {
	index := make(map[string]string, len(portrait.Spaces))
	parts := make([]string, len(portrait.Spaces))
	for i, space := range portrait.Spaces {
		parts[i] = space.SearchKeywords() + " " + space.Light.PigmentNames() + " " + space.Dark.PigmentNames()
		index[space.Name] = parts[i]
	}
	return index, strings.Join(parts, " ")
}

func spaceKeywordsFor(space portrait.Space, query string) string {
	switch strings.TrimSpace(query) {
	case "阳", "阴":
		return space.SearchKeywords()
	}
	return spaceSearchIndex[space.Name]
}

func isSpaceCategoryQuery(query string) bool {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(query))), " ")
	switch normalized {
	case "wu xing", "wuxing", "wu xing space", "wuxing space", "space", "spaces", "五行", "五行境":
		return true
	default:
		return false
	}
}

func (s *Shell) appearanceSettingsPage(c *ui.Context, m Model, a Actions, q SettingsQuery) {
	if !q.Active() || q.Matches("Appearance", "Choose Light, Dark, or follow macOS automatically.", "appearance theme dark light system") || q.Matches("Page artwork", "", artKeywords) {
		portrait.SettingsCardGroup(c, "Theme", func(rows *portrait.Rows) {
			if q.Match("Appearance", "Choose Light, Dark, or follow macOS automatically.", "appearance theme dark light system") {
				rows.Row(portrait.RowSpec{Title: "Appearance"}, func() {
					selected := 0
					for i, option := range portrait.Appearances {
						if option == m.Appearance || (option == portrait.System && m.Appearance == "") {
							selected = i
							break
						}
					}
					before := selected
					portrait.Segmented(c, &selected, appearanceOptions, "Appearance mode")
					if selected != before && a.SetAppearance != nil {
						a.SetAppearance(portrait.Appearances[selected])
					}
				})
			}
			if q.Match("Page artwork", "", artKeywords) {
				artworkSetting(c, rows, m, a)
			}
		})
	}
	if q.Active() && !q.Matches("Space for this workspace", m.Workspace.Name, spaceFolderKeyword, "space spaces wu xing wuxing 五行 五行境", allSpaceKeywords) {
		return
	}
	portrait.SettingsCardGroup(c, "Wu Xing Space", func(rows *portrait.Rows) {
		if !q.Match("Space for this workspace", m.Workspace.Name, spaceFolderKeyword, "space spaces wu xing wuxing 五行 五行境", allSpaceKeywords) {
			return
		}
		spec := portrait.RowSpec{Title: "Space for this workspace", Description: m.Workspace.Name, Stacked: true}
		spec.TitleAccessory = func() { portrait.SpacePigments(c, spaceOf(m).In(s.dark)) }
		if m.Spaces[m.Workspace.Root] != "" {
			spec.Reset = func() {
				s.noteSpaceTrigger(c, false)
				setPreference(a, spacePreference+m.Workspace.Root, "")
			}
		}
		groups := portrait.SpaceGalleryGroups()
		if q.Active() && !isSpaceCategoryQuery(q.Text) {
			filtered := make([][]portrait.Space, 0, len(groups))
			for _, group := range groups {
				var matched []portrait.Space
				for _, space := range group {
					if q.Matches(space.Label, space.Element, spaceKeywordsFor(space, q.Text)) {
						matched = append(matched, space)
					}
				}
				if len(matched) > 0 {
					filtered = append(filtered, matched)
				}
			}
			if len(filtered) > 0 {
				groups = filtered
			}
		}
		rows.Row(spec, func() { s.spaceGallery(c, m, a, groups) })
	})
}

type galleryFocus struct {
	column  int
	pending string
}

func (s *Shell) spaceGallery(c *ui.Context, m Model, a Actions, groups [][]portrait.Space) {
	active := spaceOf(m)
	thumbnails := s.appearanceThumbnails(c)
	grid := ui.Column(c.Key("space gallery")).FillWidth().Gap(portrait.Settings.SpaceGap)
	focus := ui.Local(grid, "keyboard position", func() galleryFocus { return galleryFocus{} })
	width := grid.Bounds().W
	if width <= 0 {
		c.Invalidate()
	}
	var rows [][]portrait.Space
	var spans []int
	for _, group := range groups {
		span := portrait.SpaceGallerySpan(group, width)
		for start := 0; start < len(group); start += span {
			rows = append(rows, group[start:min(start+span, len(group))])
			spans = append(spans, span)
		}
	}
	grid.Children(func() {
		for y, row := range rows {
			ui.Row(c.Key(portrait.BoxKey(portrait.JoinKey("space-row-", row[0].Name)))).FillWidth().Gap(portrait.Settings.SpaceGap).Children(func() {
				for x, space := range row {
					var thumbnail *ui.Bitmap
					if thumbnails != nil {
						thumbnail, _ = thumbnails.CachedThumb(space, s.dark)
					}
					tile := portrait.SpaceCardWithPlate(c, space, space.Name == active.Name, s.dark, thumbnail)
					if tile.Clicked() && a.SetSpace != nil {
						s.noteSpaceTrigger(c, false)
						a.SetSpace(space.Name)
					}
					focus.move(c, tile, rows, x, y)
				}
				for extra := len(row); extra < spans[y]; extra++ {
					ui.Box(c).Grow(1).MinWidth(0).AccessHidden(true)
				}
			})
		}
	})
}

func (f *galleryFocus) move(c *ui.Context, tile ui.Element, rows [][]portrait.Space, x, y int) {
	if f.pending == rows[y][x].Name {
		tile.Focus().ScrollIntoView()
		f.pending = ""
	}
	if !tile.Focused() {
		return
	}
	harmony := rows[y][x].Polarity == portrait.PolarityHarmony
	if !harmony {
		f.column = x
	}
	nextX, nextY := x, y
	switch {
	case tile.Shortcut(0, ui.KeyLeft):
		nextX = max(0, x-1)
	case tile.Shortcut(0, ui.KeyRight):
		nextX = min(len(rows[y])-1, x+1)
	case tile.Shortcut(0, ui.KeyHome):
		nextX = 0
	case tile.Shortcut(0, ui.KeyEnd):
		nextX = len(rows[y]) - 1
	case tile.Shortcut(0, ui.KeyUp):
		nextY = max(0, y-1)
	case tile.Shortcut(0, ui.KeyDown):
		nextY = min(len(rows)-1, y+1)
	default:
		return
	}
	if nextY != y {
		nextX = min(f.column, len(rows[nextY])-1)
	}
	if nextX != x || nextY != y {
		f.pending = rows[nextY][nextX].Name
		c.Invalidate()
	}
}

func (s *Shell) editorSettingsPage(c *ui.Context, m Model, a Actions, q SettingsQuery) {
	if !q.Active() || q.Matches("Text size", "Reading text size in points.", "editor reading text size") || q.Matches("Line width", "Maximum reading column width.", "line width narrow default wide") {
		portrait.SettingsCardGroup(c, "Reading", func(rows *portrait.Rows) {
			if q.Match("Text size", "Reading text size in points.", "editor reading text size") {
				rows.Row(portrait.RowSpec{Title: "Text size"}, func() {
					value := float32(preferenceInt(m, readingSizePreference, 16))
					before := value
					portrait.Stepper(c, &value, 15, 18, 1, func(v float32) string { return fmt.Sprintf("%.0f pt", v) })
					if value != before {
						setPreference(a, readingSizePreference, strconv.Itoa(int(value)))
					}
				})
			}
			if q.Match("Line width", "Maximum reading column width.", "line width narrow default wide") {
				rows.Row(portrait.RowSpec{Title: "Line width"}, func() {
					width := preferenceInt(m, readingWidthPreference, portrait.DefaultReadingWidth)
					widths := []int{560, portrait.DefaultReadingWidth, 720}
					selected := 1
					for i, option := range widths {
						if width == option {
							selected = i
						}
					}
					before := selected
					portrait.Segmented(c, &selected, []string{"Narrow", "Default", "Wide"}, "Reading line width")
					if selected != before {
						setPreference(a, readingWidthPreference, strconv.Itoa(widths[selected]))
					}
				})
			}
		})
	}
	if !q.Active() || q.Matches("Code size", "Markdown source text size in points.", "code size markdown") || q.Matches("Line numbers", "Show line numbers in Markdown source.", "line numbers source") {
		portrait.SettingsCardGroup(c, "Markdown source", func(rows *portrait.Rows) {
			if q.Match("Code size", "Markdown source text size in points.", "code size markdown") {
				rows.Row(portrait.RowSpec{Title: "Code size"}, func() {
					value := float32(preferenceInt(m, codeSizePreference, 13))
					before := value
					portrait.Stepper(c, &value, 12, 14, 1, func(v float32) string { return fmt.Sprintf("%.0f pt", v) })
					if value != before {
						setPreference(a, codeSizePreference, strconv.Itoa(int(value)))
					}
				})
			}
			if q.Match("Line numbers", "Show line numbers in Markdown source.", "line numbers source") {
				rows.Row(portrait.RowSpec{Title: "Line numbers"}, func() {
					on := preference(m, lineNumbersPreference, "on") != "off"
					if portrait.Switch(c.Key("settings-line-numbers"), &on).Label("Line numbers").Changed() {
						if on {
							setPreference(a, lineNumbersPreference, "")
						} else {
							setPreference(a, lineNumbersPreference, "off")
						}
					}
				})
			}
		})
	}
	if q.Active() && !q.Matches("Reset reading state", "Reset folded headings and table widths for this document", "folded headings table widths") {
		return
	}
	portrait.SettingsCardGroup(c, "Maintenance", func(rows *portrait.Rows) {
		if !q.Match("Reset reading state", "Reset folded headings and table widths for this document", "folded headings table widths") {
			return
		}
		rows.Row(portrait.RowSpec{Title: "Reset reading state", Description: "Reset folded headings and table widths for this document."}, func() {
			button := portrait.ButtonWith(c, "Reset reading state", "Reset folded headings and table widths", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true, Disabled: m.Workspace.ActiveID == ""})
			if button.Clicked() && a.ResetPreferencePrefixes != nil {
				key := activeDocument(m.Workspace).Path
				if key == "" {
					key = m.Workspace.ActiveID
				}
				a.ResetPreferencePrefixes("mgo.folds:"+key, "mgo.table-widths:"+key)
			}
		})
	})
}

func preferenceInt(m Model, key string, fallback int) int {
	value, err := strconv.Atoi(m.Preferences[key])
	if err != nil {
		return fallback
	}
	return value
}

type shortcutChord struct {
	mods ui.Modifiers
	keys []string
}

type shortcutRow struct {
	title, detail string
	chords        []shortcutChord
}

var shortcutRowsData = []shortcutRow{
	{"Command Bar", "Search files and run commands", []shortcutChord{{ui.Cmd, []string{"K"}}, {ui.Cmd, []string{"T"}}}},
	{"Settings", "Open the Settings Center", []shortcutChord{{ui.Cmd, []string{","}}}},
	{"Sidebar", "Show or hide navigation", []shortcutChord{{ui.Cmd, []string{"0"}}}},
	{"Research", "Show or hide research", []shortcutChord{{ui.Cmd | ui.Alt, []string{"0"}}}},
	{"Preview ↔ Markdown", "Switch the document mode", []shortcutChord{{ui.Cmd, []string{"E"}}}},
	{"Previous document", "Return to the previous tab", []shortcutChord{{ui.Ctrl, []string{"Tab"}}}},
	{"Close document", "Close the current document", []shortcutChord{{ui.Cmd, []string{"W"}}}},
	{"Open document", "Open Markdown files", []shortcutChord{{ui.Cmd, []string{"O"}}}},
	{"Open folder", "Open a workspace folder", []shortcutChord{{ui.Cmd | ui.Shift, []string{"O"}}}},
	{"Save", "Save the current document", []shortcutChord{{ui.Cmd, []string{"S"}}}},
	{"Find", "Find in the current document", []shortcutChord{{ui.Cmd, []string{"F"}}}},
	{"Duplicate", "Duplicate the current document", []shortcutChord{{ui.Cmd, []string{"D"}}}},
	{"Save note or block", "Commit the active draft", []shortcutChord{{ui.Cmd, []string{"↩"}}}},
	{"Cancel", "Cancel the active decision", []shortcutChord{{ui.Cmd, []string{"."}}}},
	{"Dismiss", "Close the active surface", []shortcutChord{{0, []string{"Esc"}}}},
	{"Search settings", "Focus Settings search", []shortcutChord{{0, []string{"/"}}}},
}

var shortcutKeywordsCache = map[string][]string{}

func shortcutRows() []shortcutRow {
	return shortcutRowsData
}

func shortcutSettingsKeywords() []string {
	if cached, ok := shortcutKeywordsCache[shortcutPlatform]; ok {
		return cached
	}
	keywords := []string{"shortcuts keyboard keys command bar settings sidebar research preview markdown previous document close open folder save cancel search"}
	for _, shortcut := range shortcutRowsData {
		keywords = append(keywords, shortcut.detail)
		keywords = append(keywords, shortcutSearchKeys(shortcut)...)
	}
	shortcutKeywordsCache[shortcutPlatform] = keywords
	return keywords
}

func shortcutSearchKeys(shortcut shortcutRow) []string {
	keys := make([]string, 0, 2*len(shortcut.chords))
	for _, chord := range shortcut.chords {
		keys = append(keys, strings.Join(shortcutKeys(chord.mods, chord.keys...), " "), shortcutText(chord.mods, chord.keys...))
	}
	return keys
}

func shortcutSettings(c *ui.Context, q SettingsQuery) {
	matched := make([]shortcutRow, 0, 16)
	for _, shortcut := range shortcutRows() {
		if q.Match(shortcut.title, shortcut.detail, shortcutSearchKeys(shortcut)...) {
			matched = append(matched, shortcut)
		}
	}
	if len(matched) == 0 {
		return
	}
	portrait.SettingsCardGroup(c, "Keyboard shortcuts", func(rows *portrait.Rows) {
		for _, shortcut := range matched {
			shortcut := shortcut
			rows.Row(portrait.RowSpec{Title: shortcut.title}, func() { shortcutRowKeys(c, shortcut.chords) })
		}
	})
}

func shortcutRowKeys(c *ui.Context, chords []shortcutChord) {
	if len(chords) == 1 {
		shortcutKbd(c, chords[0].mods, chords[0].keys...)
		return
	}
	ui.Row(c).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
		for i, chord := range chords {
			if i > 0 {
				portrait.Type.Meta.Apply(ui.Text(c, "/")).TextColor(portrait.Colors.Ink3).AccessHidden(true)
			}
			shortcutKbd(c, chord.mods, chord.keys...)
		}
	})
}
