package nativeui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/style"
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

func bindPrefSignal[T comparable](read func() T, write func(T)) *ui.Signal[T] {
	sig := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(v, _ T) {
		sig.Set(v)
	})
	ui.Watch(sig.Get, func(v, prev T) {
		if v != prev && v != ui.Untrack(read) {
			write(v)
		}
	})
	return sig
}

func preferenceValue(prefs map[string]string, key, fallback string) string {
	if value := prefs[key]; value != "" {
		return value
	}
	return fallback
}

func preferenceIntValue(prefs map[string]string, key string, fallback int) int {
	value, err := strconv.Atoi(prefs[key])
	if err != nil {
		return fallback
	}
	return value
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

func (s *Shell) nativeSettingsPages(a Actions, slots Slots) []SettingsPage {
	generalKeys := []string{sidebarHiddenPreference, sidebarViewPreference, defaultViewPreference}
	editorKeys := []string{readingSizePreference, readingWidthPreference, codeSizePreference, lineNumbersPreference}
	dirtyKeys := func(keys ...string) func() bool {
		return func() bool {
			prefs := s.state.Preferences.Get()
			for _, key := range keys {
				if prefs[key] != "" {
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
			Draw: func(q SettingsQuery) {
				if !q.Active() || q.Matches("Show sidebar", "Keep the workspace navigation visible.", "sidebar navigation") || q.Matches("Default navigation view", "Choose Files or Outline for a new window.", "files outline navigation") {
					portrait.SettingsCardGroup("Sidebar", func(rows *portrait.Rows) {
						if q.Match("Show sidebar", "Keep the workspace navigation visible.", "sidebar navigation") {
							rows.Row(portrait.RowSpec{Title: "Show sidebar"}, func() {
								visible := bindPrefSignal(
									func() bool { return preferenceValue(s.state.Preferences.Get(), sidebarHiddenPreference, "") != "on" },
									func(v bool) {
										s.setHideSidebar(!v)
										if v {
											setPreference(a, sidebarHiddenPreference, "")
										} else {
											setPreference(a, sidebarHiddenPreference, "on")
										}
									},
								)
								portrait.Switch(visible).Key("settings-show-sidebar").Label("Show sidebar")
							})
						}
						if q.Match("Default navigation view", "Choose Files or Outline for a new window.", "files outline navigation") {
							rows.Row(portrait.RowSpec{Title: "Default navigation view", Description: "For new windows."}, func() {
								view := bindPrefSignal(
									func() string { return preferenceValue(s.state.Preferences.Get(), sidebarViewPreference, "files") },
									func(v string) {
										s.setOutline(v == "outline")
										setPreference(a, sidebarViewPreference, v)
									},
								)
								portrait.Select(view, []portrait.Option{{Value: "files", Label: "Files"}, {Value: "outline", Label: "Outline"}}, portrait.SelectSpec{Label: "Default navigation view"})
							})
						}
					})
				}
				if !q.Active() || q.Matches("Default view", "Used when a document has no saved view.", "documents preview markdown") {
					portrait.SettingsCardGroup("Documents", func(rows *portrait.Rows) {
						if q.Match("Default view", "Used when a document has no saved view.", "documents preview markdown") {
							rows.Row(portrait.RowSpec{Title: "Default view", Description: "Used when a document has no saved view."}, func() {
								selected := bindPrefSignal(
									func() int {
										if preferenceValue(s.state.Preferences.Get(), defaultViewPreference, "preview") == "markdown" {
											return 1
										}
										return 0
									},
									func(v int) {
										if v >= 0 && v < 2 {
											setPreference(a, defaultViewPreference, []string{"preview", "markdown"}[v])
										}
									},
								)
								portrait.Segmented(selected, []string{"Preview", "Markdown"}, "Default document view")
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
				root := s.state.Workspace.Get().Root
				return s.state.Appearance.Get() != portrait.System || s.state.Spaces.Get()[root] != "" || artworkChoiceFromPrefs(s.state.Preferences.Get()) != artworkTitleAndSidebar
			},
			Reset: func() {
				resetPreferences(a, appearancePreference, spacePreference+s.state.Workspace.Peek().Root, artPreference)
			},
			Draw: func(q SettingsQuery) { s.appearanceSettingsPage(a, q) },
		},
		{
			ID: "editor", Label: "Editor", Icon: portrait.IconFileText, Order: 30,
			Keywords: []string{"editor reading text size line width narrow default wide markdown source code size line numbers folded headings table widths reset", "Reading text size in points.", "Maximum reading column width.", "Markdown source text size in points.", "Show line numbers in Markdown source."},
			Dirty:    dirtyKeys(editorKeys...), Reset: func() { resetPreferences(a, editorKeys...) },
			Draw: func(q SettingsQuery) { s.editorSettingsPage(a, q) },
		},
		{
			ID: "shortcuts", Label: "Shortcuts", Icon: portrait.IconCommand, Order: 40,
			Keywords: shortcutSettingsKeywords(),
			Draw:     func(q SettingsQuery) { shortcutSettings(q) },
		},
		{
			ID: "plugins", Section: "Workspace", Label: "Plugins", Icon: portrait.IconPuzzlePiece, Order: 200,
			Keywords: []string{"plugins feynman research genui generation view git checkpoints enable disable configure"},
			Draw: func(q SettingsQuery) {
				settings := pluginSettings(s.state.PeekModel(), a)
				if q.Active() && !slices.ContainsFunc(settings, func(setting pluginSetting) bool { return setting.matches(q) }) {
					return
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(portrait.Settings.HeadingGap)).Children(func() {
					portrait.GroupHeading("Optional plugins")
					ui.Column().Style(style.Width(style.Fill), style.Gap(portrait.Settings.GroupGap)).Children(func() {
						for _, setting := range settings {
							setting := setting
							if q.Match(setting.title, setting.description, setting.keyword) {
								s.settingsPluginCard(setting, slots)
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
			Draw: func(q SettingsQuery) {
				pdfMatch := q.Matches("Paper size", "Choose the paper size used for PDF export.", "export pdf a4 us letter print")
				pandocMatch := q.Matches("Pandoc path", "Optional absolute path to the Pandoc executable.", "export pandoc path docx pptx epub rtf latex") || q.Matches("Pandoc status", "Test the configured Pandoc installation.", "pandoc test refresh status")
				if q.Active() && !pdfMatch && !pandocMatch {
					return
				}
				if pdfMatch {
					portrait.SettingsCardGroup("PDF", func(rows *portrait.Rows) {
						if !q.Match("Paper size", "Choose the paper size used for PDF export.", "export pdf a4 us letter print") {
							return
						}
						rows.Row(portrait.RowSpec{Title: "Paper size"}, func() {
							selected := bindPrefSignal(
								func() int {
									if PaperSize(s.state.Preferences.Get()[PaperSizePreference]) == pdf.PaperLetter {
										return 1
									}
									return 0
								},
								func(v int) {
									if v >= 0 && v < 2 {
										setPreference(a, PaperSizePreference, []string{"a4", "letter"}[v])
									}
								},
							)
							portrait.Segmented(selected, []string{"A4", "US Letter"}, "Paper size")
						})
					})
				}
				if pandocMatch {
					portrait.SettingsCardGroup("Pandoc", func(rows *portrait.Rows) {
						if q.Match("Pandoc path", "Optional absolute path to the Pandoc executable.", "export pandoc path docx pptx epub rtf latex") {
							rows.Row(portrait.RowSpec{Title: "Pandoc path", Description: "Optional absolute path to the Pandoc executable.", Stacked: true}, func() {
								value := bindPrefSignal(
									func() string { return s.state.Preferences.Get()[PandocPathPreference] },
									func(v string) { setPreference(a, PandocPathPreference, v) },
								)
								field := portrait.TextField(value, portrait.FieldSpec{Label: "Pandoc path", Placeholder: "/opt/homebrew/bin/pandoc"})
								field.Frame().Key("settings-pandoc-path").Style(style.Width(style.Fill))
							})
						}
						if q.Match("Pandoc status", "Test the configured Pandoc installation.", "pandoc test refresh status") {
							rows.Row(portrait.RowSpec{Title: "Pandoc status", Stacked: true}, func() {
								c := ui.Current()
								ui.Row().Style(style.Width(style.Fill), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
									ui.Dynamic(func() {
										status := s.state.Pandoc.Get().Status
										if status == "" {
											status = "Not found"
										}
										portrait.SettingsStatus(status, portrait.TokensOf(c).Tones.Neutral).Style(style.Grow(1), style.MinWidth(0))
									})
									portrait.PrimaryButton("Test & Refresh", "Test and refresh Pandoc status").OnClick(func() {
										if a.RefreshPandoc != nil {
											a.RefreshPandoc()
										}
									})
								})
								open := ui.NewSignal(false)
								ui.Show(func() bool { return s.state.Pandoc.Get().Detail != "" }, func() {
									ui.Column().Key("settings-pandoc-status").Children(func() {
										portrait.Disclosure("Pandoc diagnostics", open, portrait.DisclosureSpec{}, func() {
											ui.Dynamic(func() {
												portrait.OutputBlock("Pandoc self-check", s.state.Pandoc.Get().Detail)
											})
										}).Key("settings-pandoc-diagnostics")
									})
								})
							})
						}
					})
				}
			},
		},
		{
			ID: "diagnostics", Section: "Footer", Label: "Diagnostics", Icon: portrait.IconWrench, Order: 900,
			Keywords: []string{"diagnostics application preferences file reveal finder reset all settings", "Copy the readiness of every external dependency.", "dependencies readiness report bug"},
			Draw: func(q SettingsQuery) {
				prefFile := s.state.PreferenceFile.Peek()
				if q.Active() && !q.Matches("Preferences file", prefFile, "preferences path finder") && !q.Matches("Reset all settings", "Restore every application and research preference.", "reset preferences") && !q.Matches("Copy diagnostics", "Copy the readiness of every external dependency.", "dependencies readiness report bug") {
					return
				}
				portrait.SettingsCardGroup("Application", func(rows *portrait.Rows) {
					if q.Match("Copy diagnostics", "Copy the readiness of every external dependency.", "dependencies readiness report bug") {
						rows.Row(portrait.RowSpec{Title: "Copy diagnostics", Description: "Copy the readiness of every external dependency."}, func() {
							portrait.SecondaryButton("Copy diagnostics", "Copy diagnostics").OnClick(copyDiagnostics)
						})
					}
					if q.Match("Preferences file", prefFile, "preferences path finder") {
						rows.Row(portrait.RowSpec{Title: "Preferences file", Description: prefFile}, func() {
							portrait.SecondaryButton("Reveal in Finder", "Reveal preferences in Finder").OnClick(func() {
								if a.RevealPreferences != nil {
									a.RevealPreferences()
								}
							})
						})
					}
					if q.Match("Reset all settings", "Restore every application and research preference.", "reset preferences") {
						rows.Row(portrait.RowSpec{Title: "Reset all settings", Description: "Restore every application and research preference."}, func() {
							portrait.ButtonWith("Reset all settings", "Reset all settings", portrait.ButtonSpec{
								Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, DangerText: true,
							}).Ref(&s.settingsReset).OnClick(func() {
								s.openSettingsReset("all")
							})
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
			Draw: func(q SettingsQuery) {
				if !q.Active() || q.Matches("Show research panel", "Keep Feynman beside the document when there is room.", "research feynman") || q.Matches("Panel width", "Drag the divider to resize. The default is 376 points.", "research width") {
					portrait.SettingsCardGroup("Research panel", func(rows *portrait.Rows) {
						if q.Match("Show research panel", "Keep Feynman beside the document when there is room.", "research feynman") {
							rows.Row(portrait.RowSpec{Title: "Show research panel"}, func() {
								visible := bindPrefSignal(
									func() bool { return s.researchRequestedSig.Get() },
									func(v bool) { s.setResearchRequested(a, v) },
								)
								portrait.Switch(visible).Key("settings-show-research").Label("Show research panel")
							})
						}
						if q.Match("Panel width", "Drag the divider to resize. The default is 376 points.", "research width") {
							ui.Dynamic(func() {
								prefs := s.state.Preferences.Get()
								spec := portrait.RowSpec{Title: "Panel width", Description: "Drag the divider to resize. The default is 376 points."}
								if prefs[researchWidthPreference] != "" {
									spec.Reset = func() { resetPreferences(a, researchWidthPreference) }
								}
								rows.Row(spec, func() {
									width := preferenceValue(prefs, researchWidthPreference, strconv.Itoa(int(portrait.Shell.ResearchWidth)))
									ui.Text(width+" pt").Style(
										portrait.Type.UI.Attr(),
										portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
									)
								})
							})
						}
					})
				}
			},
		})
	}
	return pages
}

func (s *Shell) settingsPluginCard(setting pluginSetting, slots Slots) {
	c := ui.Current()
	id := setting.id()
	current := slots.PluginReadiness[id]
	onFn := func() bool {
		switch id {
		case "feynman":
			return s.state.Feynman.Get()
		case "genui":
			return s.state.GenUI.Get()
		case "git":
			return s.state.Git.Get()
		default:
			return setting.on
		}
	}
	routeFn := func() string {
		st := setting
		st.on = onFn()
		return st.settingsRoute(slots.Settings)
	}
	type pluginCardKey struct {
		route string
		dark  bool
	}
	ui.DynamicOn(func() pluginCardKey {
		return pluginCardKey{route: routeFn(), dark: themeDark(c)}
	}, func(key pluginCardKey) {
		route := key.route
		tok := tokensPeek(c)
		status, statusTone := "", tok.Tones.Neutral
		if current != nil {
			result, setUp := current()
			status, statusTone = pluginReadinessLook(tok, result.State, setUp)
		}
		card := portrait.RaisedCard().Key(id).Role(ui.RoleGroup).Label(setting.title).Style(style.Width(style.Fill))
		var target, toggle ui.Element
		card.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(portrait.Settings.Row), style.Align(style.Stretch)).Children(func() {
				if route == "" {
					target = ui.Row()
				} else {
					target = ui.ButtonBase().Key("configure").Label("Configure " + setting.title).
						Description(pluginCardDescription(setting.description, status)).Style(style.Radius(portrait.Radii.L))
				}
				target.Style(
					style.Grow(1), style.MinWidth(0),
					style.Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX),
					style.Gap(portrait.Settings.RowGap), style.Align(style.Center),
				).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(portrait.Form.HelpGap)).Children(func() {
						portrait.Label(setting.title).Style(style.MaxLines(2), style.Ellipsis("…"))
						portrait.Caption(setting.description).Style(style.MaxLines(2), style.Ellipsis("…"), style.Wrap(true))
						if current != nil {
							portrait.SettingsStatus(status, statusTone)
						}
					})
					if route != "" {
						portrait.Label("Configure →").Style(
							style.FontWeight(500),
							portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
						)
					}
				})
				ui.Row().Style(style.Padding(0, portrait.Settings.RowPadX, 0, 0), style.Align(style.Center)).Children(func() {
					onSig := bindPrefSignal(onFn, func(v bool) {
						if setting.set != nil {
							setting.set(v)
						}
					})
					toggle = portrait.Switch(onSig).Key("settings-plugin-" + id).Label("Enable " + setting.name)
				})
			})
		})
		focus := toggle
		if route != "" {
			portrait.ClickableCardFeedback(card, target)
			target.OnClick(func() {
				s.OpenSettings(route)
			})
			focus = target
		}
		ui.Effect(func() {
			if s.settingsPluginRowSig.Get() == id {
				focus.Focus(ui.FocusOptions{PreventScroll: true})
				card.ScrollIntoView(ui.ScrollIntoViewOptions{})
				c.Post(func() {
					s.settingsPluginRow = ""
					s.settingsPluginRowSig.Set("")
				})
			}
		})
	})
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

func pluginReadinessLook(tok *portrait.Tokens, state readiness.State, setUp bool) (string, portrait.Tone) {
	if !setUp {
		return "Not set up", tok.Tones.Neutral
	}
	switch state {
	case readiness.Ready:
		return "Ready", tok.Tones.Success
	case readiness.NotInstalled:
		return "Not installed", tok.Tones.Danger
	case readiness.NeedsLogin:
		return "Needs sign-in", tok.Tones.Warning
	case readiness.Outdated:
		return "Update needed", tok.Tones.Danger
	case readiness.Broken:
		return "Not working", tok.Tones.Danger
	case readiness.Unverified:
		return "Unverified", tok.Tones.Neutral
	case readiness.Checking:
		return "Checking…", tok.Tones.Neutral
	default:
		return "Not checked", tok.Tones.Neutral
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

func (s *Shell) appearanceSettingsPage(a Actions, q SettingsQuery) {
	c := ui.Current()
	if !q.Active() || q.Matches("Appearance", "Choose Light, Dark, or follow macOS automatically.", "appearance theme dark light system") || q.Matches("Page artwork", "", artKeywords) {
		portrait.SettingsCardGroup("Theme", func(rows *portrait.Rows) {
			if q.Match("Appearance", "Choose Light, Dark, or follow macOS automatically.", "appearance theme dark light system") {
				rows.Row(portrait.RowSpec{Title: "Appearance"}, func() {
					selected := bindPrefSignal(
						func() int {
							app := s.state.Appearance.Get()
							for i, option := range portrait.Appearances {
								if option == app || (option == portrait.System && app == "") {
									return i
								}
							}
							return 0
						},
						func(v int) {
							if v >= 0 && v < len(portrait.Appearances) && a.SetAppearance != nil {
								a.SetAppearance(portrait.Appearances[v])
							}
						},
					)
					portrait.Segmented(selected, appearanceOptions, "Appearance mode")
				})
			}
			if q.Match("Page artwork", "", artKeywords) {
				s.artworkSetting(rows, a)
			}
		})
	}
	wsName := s.state.Workspace.Peek().Name
	if q.Active() && !q.Matches("Space for this workspace", wsName, spaceFolderKeyword, "space spaces wu xing wuxing 五行 五行境", allSpaceKeywords) {
		return
	}
	portrait.SettingsCardGroup("Wu Xing Space", func(rows *portrait.Rows) {
		if !q.Match("Space for this workspace", wsName, spaceFolderKeyword, "space spaces wu xing wuxing 五行 五行境", allSpaceKeywords) {
			return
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
		ui.DynamicOn(func() string {
			w := s.state.Workspace.Get()
			return w.Name + "\x00" + w.Root
		}, func(_ string) {
			w := s.state.Workspace.Peek()
			root := w.Root
			spec := portrait.RowSpec{Title: "Space for this workspace", Description: w.Name, Stacked: true}
			spec.TitleAccessory = func() {
				ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
					ui.Show(func() bool { return s.state.Spaces.Get()[root] != "" }, func() {
						reset := portrait.ButtonWith("", "Reset Space for this workspace", portrait.ButtonSpec{
							Look: portrait.Quiet, Size: portrait.Sizes.Compact, Leading: portrait.IconArrowCounterClockwise,
						})
						reset.OnClick(func() {
							s.noteSpaceTrigger(false)
							setPreference(a, spacePreference+root, "")
						})
					})
					ui.Dynamic(func() {
						portrait.SpacePigments(s.currentSpace().In(portrait.TokensOf(c).Dark))
					})
				})
			}
			rows.Row(spec, func() { s.spaceGallery(a, groups) })
		})
	})
}

type galleryFocus struct {
	column  int
	focused string
	moved   bool
	pending *ui.Signal[string]
}

func (s *Shell) spaceGallery(a Actions, groups [][]portrait.Space) {
	c := ui.Current()
	grid := ui.Column().Key("space gallery").Style(style.Width(style.Fill), style.Gap(portrait.Settings.SpaceGap))
	gridSize := grid.Size()
	focus := &galleryFocus{pending: ui.NewSignal("")}

	grid.Children(func() {
		type galleryKey struct {
			cols   int
			dark   bool
			thumbs uint64
		}
		ui.DynamicOn(func() galleryKey {
			dark := portrait.TokensOf(c).Dark
			return galleryKey{
				cols:   portrait.SpaceGalleryColumns(gridSize.Get().Width),
				dark:   dark,
				thumbs: s.thumbTick.Get(),
			}
		}, func(k galleryKey) {
			thumbnails := s.appearanceThumbnails(c)
			var rows [][]portrait.Space
			var spans []int
			for _, group := range groups {
				span := k.cols
				if len(group) > 0 && group[0].Polarity == portrait.PolarityHarmony {
					span = 1
				}
				if span < 1 {
					span = 1
				}
				for start := 0; start < len(group); start += span {
					rows = append(rows, group[start:min(start+span, len(group))])
					spans = append(spans, span)
				}
			}
			for y, row := range rows {
				y, row := y, row
				ui.Row().Key(portrait.BoxKey(portrait.JoinKey("space-row-", row[0].Name))).Style(
					style.Width(style.Fill), style.Gap(portrait.Settings.SpaceGap),
				).Children(func() {
					for x, space := range row {
						x, space := x, space
						var thumbnail *ui.Bitmap
						if thumbnails != nil {
							thumbnail, _ = thumbnails.CachedThumb(space, k.dark)
						}
						selected := func() bool { return s.currentSpace().Name == space.Name }
						tile := spaceGalleryCard(space, selected, k.dark, thumbnail)
						tile.OnClick(func() {
							if a.SetSpace != nil {
								s.noteSpaceTrigger(false)
								a.SetSpace(space.Name)
							}
						})
						focus.bind(tile, rows, x, y)
					}
					for extra := len(row); extra < spans[y]; extra++ {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).AccessHidden(true)
					}
				})
			}
		})
	})
}

func spaceGalleryCard(space portrait.Space, selected func() bool, dark bool, plate *ui.Bitmap) ui.Element {
	c := ui.Current()
	scheme := space.In(dark)
	description := fmt.Sprintf("%s. %s. Mark #%02X%02X%02X. Accent #%02X%02X%02X.", space.Element, scheme.PigmentNames(),
		scheme.Mark.R, scheme.Mark.G, scheme.Mark.B, scheme.Accent.R, scheme.Accent.G, scheme.Accent.B)
	card := ui.ButtonBase().Key(portrait.BoxKey(portrait.JoinKey("settings-space-", space.Name))).
		Label(portrait.JoinKey("Space: ", space.Label)).Description(description).AccessSelected(selected).
		Style(style.Grow(1), style.MinWidth(0), style.Radius(portrait.Radii.M))
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	card.OnPress(pressed.Set)
	banner := space.Polarity == portrait.PolarityHarmony
	isHovered := func() bool { return hovered.Get() && c.Preferences().Hover() }
	previewAt := ui.NewSignal(time.Time{})
	ui.Watch(func() [4]bool {
		return [4]bool{card.FocusVisible(), isHovered(), pressed.Get(), selected()}
	}, func(st, _ [4]bool) {
		focusVis, hov, prs, sel := st[0], st[1], st[2], st[3]
		switch {
		case focusVis && !prs:
			previewAt.Set(c.Now().Add(-portrait.Motion.Morph))
		case !hov || prs || sel || c.KeyboardInput():
			previewAt.Set(time.Time{})
		case previewAt.Peek().IsZero():
			previewAt.Set(c.Now().Add(320 * time.Millisecond))
		}
	})
	card.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(portrait.Form.HelpGap)).Children(func() {
			photo := ui.Box().Style(style.Width(style.Fill), style.MinWidth(0), style.Radius(portrait.Radii.M), style.Overflow(style.Clip))
			if banner {
				photo.Style(style.Height(portrait.Settings.SpaceBannerWidth / portrait.Settings.SpaceAspect))
			} else {
				photo.Style(style.AspectRatio(portrait.Settings.SpaceAspect))
			}
			if plate == nil {
				space.Preview(photo, dark)
			}
			photo.Children(func() {
				if plate != nil {
					focalY := space.FocalY
					if banner {
						focalY = 0.72
					}
					ui.Image(plate).Fit(ui.Cover).ObjectPosition(space.FocalX, focalY).Style(style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).AccessHidden(true)
				}
				if banner {
					veil := scheme.From.Mix(scheme.Paper, 0.3)
					ui.Column().Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
						style.Justify(style.Center), style.Align(style.Start), style.Padding(0, portrait.Settings.RowPadX), style.Gap(portrait.Form.HelpGap),
						ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
							{Color: veil.Alpha(0.98)}, {Color: veil.Alpha(0.84), At: 0.22}, {Color: veil.Alpha(0), At: 0.72},
						}}),
					).Children(func() {
						ui.Text(space.Label).Style(portrait.Type.H4.Attr(), style.FixedLineHeight(portrait.Type.UI.Leading+2), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true))
						portrait.Caption(space.Element).Style(portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }), style.SingleLine(true))
						ui.Row().Style(style.Gap(3), style.Padding(portrait.Form.HelpGap, 0, 0, 0)).AccessHidden(true).Children(func() {
							for _, item := range portrait.SpaceGalleryGroups()[1] {
								ui.Box().Style(style.Width(15), style.Height(4), style.Radius(2), style.Background(item.In(dark).Accent))
							}
						})
					})
				}
				ui.Show(func() bool { return !previewAt.Get().IsZero() }, func() {
					box := ui.Box().Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					).IgnoreInput(true).AccessHidden(true)
					var showAt time.Time
					ui.Effect(func() {
						showAt = previewAt.Get()
						box.Repaint()
					})
					box.Draw(func(p *ui.Painter, r ui.Rect) {
						if !showAt.IsZero() {
							paintSpaceGalleryPreview(p, r, scheme, dark, banner, showAt)
						}
					})
				})
				ui.Show(func() bool { return selected() || isHovered() || pressed.Get() }, func() {
					ui.Box().Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(portrait.Radii.M),
						style.Dynamic(func() style.Attr {
							tok := portrait.TokensOf(c)
							var base style.Attr
							if selected() {
								base = style.Of(style.BorderWidth(portrait.Settings.SpaceSelectionRing), style.BorderColor(tok.Colors.Accent), style.Shadow(style.BoxShadow{Spread: 1, Color: tok.Colors.Paper, Inset: true}))
							} else {
								base = style.Of(style.BorderWidth(1), style.BorderColor(tok.Colors.Accent.Alpha(0.78)))
							}
							if pressed.Get() {
								return style.Of(base, style.Background(tok.Colors.Ink.Alpha(0.1)))
							}
							return base
						}),
					).IgnoreInput(true).AccessHidden(true)
					ui.Show(selected, func() {
						ui.Box().Style(
							style.Position(style.Absolute), style.Top(portrait.Form.Gap), style.Right(portrait.Form.Gap),
							style.Radius(portrait.Radii.Pill), style.Width(portrait.IconSizes.L), style.Height(portrait.IconSizes.L),
							style.Background(style.Palette.Accent), style.Align(style.Center), style.Justify(style.Center),
						).IgnoreInput(true).AccessHidden(true).
							Children(func() { portrait.Glyph(portrait.IconCheck, portrait.IconSizes.XS, style.Palette.AccentText) })
					})
				})
			})
			if !banner {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(8), style.Height(8), style.Radius(portrait.Radii.Pill), style.NoShrink(true), style.Background(scheme.Accent)).AccessHidden(true)
					portrait.Label(space.Label).Style(
						style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
						style.Dynamic(func() style.Attr {
							if selected() {
								return style.Of(style.FontWeight(600), style.TextColor(style.Palette.Accent))
							}
							return style.Of(style.FontWeight(400), style.TextColor(style.Palette.Text))
						}),
					)
				})
				portrait.Caption(space.Element).Style(style.Width(style.Fill), style.MaxLines(1), style.Ellipsis("…"))
			}
		})
	})
	return card
}

func paintSpaceGalleryPreview(p *ui.Painter, r ui.Rect, scheme portrait.Scheme, dark, banner bool, show time.Time) {
	elapsed := p.Now().Sub(show)
	if elapsed < 0 {
		p.RepaintAfter(-elapsed)
		return
	}
	w := min(float32(124), r.W*0.76, r.H*1.4)
	if banner && r.W < 310 {
		return
	}
	x := r.X + (r.W-w)/2
	if banner {
		x = r.X + r.W - w - 36
	}
	h := w * 0.56
	y := r.Y + (r.H-h)/2
	alpha := float32(1)
	if elapsed < portrait.Motion.Morph && !p.Preferences().ReduceMotion {
		alpha = portrait.Motion.EaseOut.Easing()(float32(elapsed) / float32(portrait.Motion.Morph))
		y += 3 * (1 - alpha)
		p.RepaintNext()
	}
	ink := portrait.Resolve(portrait.DefaultSpace, dark).Colors.Ink
	box := ui.Rect{X: x, Y: y, W: w, H: h}
	p.Shadow(box, 5, 0, 2, 5, 0, style.RGBA(0, 0, 0, 0.26*alpha))
	p.FillGradient(box, ui.LinearGradient{From: scheme.From.Alpha(alpha), To: scheme.To.Alpha(alpha), Angle: 158}, 5)
	p.Border(box, ink.Alpha(0.14*alpha), 0.7, 5)
	part := func(left, top, width, height, radius float32, color style.Color) {
		p.Fill(ui.Rect{X: x + left*w, Y: y + top*h, W: width * w, H: height * h}, color.Alpha(alpha), radius)
	}
	part(.28, .06, .68, .88, 3, scheme.Paper)
	part(.04, .2, .20, .13, 2, scheme.Accent)
	part(.06, .43, .15, .046, 1, ink.Alpha(.52))
	part(.06, .56, .11, .046, 1, ink.Alpha(.52))
	part(.36, .22, .29, .078, 1, ink)
	part(.36, .41, .51, .046, 1, ink.Alpha(.48))
	part(.36, .53, .42, .046, 1, ink.Alpha(.48))
	part(.36, .71, .23, .045, 1, scheme.Accent)
}

func (f *galleryFocus) bind(tile ui.Element, rows [][]portrait.Space, x, y int) {
	c := ui.Current()
	name := rows[y][x].Name
	harmony := rows[y][x].Polarity == portrait.PolarityHarmony
	ui.Effect(func() {
		if f.pending.Get() == name {
			tile.Focus()
			tile.ScrollIntoView(ui.ScrollIntoViewOptions{})
			c.Post(func() {
				if f.pending.Peek() == name {
					f.pending.Set("")
				}
			})
		}
	})
	tile.OnFocus(func(in bool) {
		if in {
			f.focused = name
			if !harmony {
				f.column = x
			}
		} else if f.focused == name {
			f.focused = ""
		}
	})
	tile.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		if !harmony {
			f.column = x
		}
		nextX, nextY := x, y
		switch ev.Key {
		case ui.KeyLeft:
			nextX = max(0, x-1)
		case ui.KeyRight:
			nextX = min(len(rows[y])-1, x+1)
		case ui.KeyHome:
			nextX = 0
		case ui.KeyEnd:
			nextX = len(rows[y]) - 1
		case ui.KeyUp:
			nextY = max(0, y-1)
		case ui.KeyDown:
			nextY = min(len(rows)-1, y+1)
		default:
			return false
		}
		if nextY != y {
			nextX = min(f.column, len(rows[nextY])-1)
		}
		if nextX != x || nextY != y {
			f.moved = true
			f.pending.Set(rows[nextY][nextX].Name)
			return true
		}
		return false
	})
}

func (s *Shell) editorSettingsPage(a Actions, q SettingsQuery) {
	if !q.Active() || q.Matches("Text size", "Reading text size in points.", "editor reading text size") || q.Matches("Line width", "Maximum reading column width.", "line width narrow default wide") {
		portrait.SettingsCardGroup("Reading", func(rows *portrait.Rows) {
			if q.Match("Text size", "Reading text size in points.", "editor reading text size") {
				rows.Row(portrait.RowSpec{Title: "Text size"}, func() {
					value := bindPrefSignal(
						func() float32 {
							return float32(preferenceIntValue(s.state.Preferences.Get(), readingSizePreference, 16))
						},
						func(v float32) { setPreference(a, readingSizePreference, strconv.Itoa(int(v))) },
					)
					portrait.Stepper(value, 15, 18, 1, func(v float32) string { return fmt.Sprintf("%.0f pt", v) })
				})
			}
			if q.Match("Line width", "Maximum reading column width.", "line width narrow default wide") {
				rows.Row(portrait.RowSpec{Title: "Line width"}, func() {
					defaultWidth := int(portrait.DefaultReadingWidth)
					widths := []int{560, defaultWidth, 720}
					selected := bindPrefSignal(
						func() int {
							width := preferenceIntValue(s.state.Preferences.Get(), readingWidthPreference, defaultWidth)
							for i, option := range widths {
								if width == option {
									return i
								}
							}
							return 1
						},
						func(v int) {
							if v >= 0 && v < len(widths) {
								setPreference(a, readingWidthPreference, strconv.Itoa(widths[v]))
							}
						},
					)
					portrait.Segmented(selected, []string{"Narrow", "Default", "Wide"}, "Reading line width")
				})
			}
		})
	}
	if !q.Active() || q.Matches("Code size", "Markdown source text size in points.", "code size markdown") || q.Matches("Line numbers", "Show line numbers in Markdown source.", "line numbers source") {
		portrait.SettingsCardGroup("Markdown source", func(rows *portrait.Rows) {
			if q.Match("Code size", "Markdown source text size in points.", "code size markdown") {
				rows.Row(portrait.RowSpec{Title: "Code size"}, func() {
					value := bindPrefSignal(
						func() float32 { return float32(preferenceIntValue(s.state.Preferences.Get(), codeSizePreference, 13)) },
						func(v float32) { setPreference(a, codeSizePreference, strconv.Itoa(int(v))) },
					)
					portrait.Stepper(value, 12, 14, 1, func(v float32) string { return fmt.Sprintf("%.0f pt", v) })
				})
			}
			if q.Match("Line numbers", "Show line numbers in Markdown source.", "line numbers source") {
				rows.Row(portrait.RowSpec{Title: "Line numbers"}, func() {
					on := bindPrefSignal(
						func() bool { return preferenceValue(s.state.Preferences.Get(), lineNumbersPreference, "on") != "off" },
						func(v bool) {
							if v {
								setPreference(a, lineNumbersPreference, "")
							} else {
								setPreference(a, lineNumbersPreference, "off")
							}
						},
					)
					portrait.Switch(on).Key("settings-line-numbers").Label("Line numbers")
				})
			}
		})
	}
	if q.Active() && !q.Matches("Reset reading state", "Reset folded headings and table widths for this document", "folded headings table widths") {
		return
	}
	portrait.SettingsCardGroup("Maintenance", func(rows *portrait.Rows) {
		if !q.Match("Reset reading state", "Reset folded headings and table widths for this document", "folded headings table widths") {
			return
		}
		rows.Row(portrait.RowSpec{Title: "Reset reading state", Description: "Reset folded headings and table widths for this document."}, func() {
			button := portrait.ButtonWith("Reset reading state", "Reset folded headings and table widths", portrait.ButtonSpec{
				Look: portrait.ActionSecondary, DangerText: true,
			}).Disabled(func() bool { return s.state.Workspace.Get().ActiveID == "" })
			button.OnClick(func() {
				if a.ResetPreferencePrefixes != nil {
					w := s.state.Workspace.Peek()
					key := activeDocument(w).Path
					if key == "" {
						key = w.ActiveID
					}
					a.ResetPreferencePrefixes("mgo.folds:"+key, "mgo.table-widths:"+key)
				}
			})
		})
	})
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

func shortcutSettings(q SettingsQuery) {
	matched := make([]shortcutRow, 0, 16)
	for _, shortcut := range shortcutRows() {
		if q.Match(shortcut.title, shortcut.detail, shortcutSearchKeys(shortcut)...) {
			matched = append(matched, shortcut)
		}
	}
	if len(matched) == 0 {
		return
	}
	portrait.SettingsCardGroup("Keyboard shortcuts", func(rows *portrait.Rows) {
		for _, shortcut := range matched {
			shortcut := shortcut
			rows.Row(portrait.RowSpec{Title: shortcut.title}, func() { shortcutRowKeys(shortcut.chords) })
		}
	})
}

func shortcutRowKeys(chords []shortcutChord) {
	if len(chords) == 1 {
		shortcutKbd(chords[0].mods, chords[0].keys...)
		return
	}
	ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
		for i, chord := range chords {
			if i > 0 {
				ui.Text("/").Style(
					portrait.Type.Meta.Attr(),
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
				).AccessHidden(true)
			}
			shortcutKbd(chord.mods, chord.keys...)
		}
	})
}
