package nativeui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/nativekit"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type commandEvent uint8

const (
	commandEventOpen commandEvent = iota
	commandEventClose
	commandEventToggle
)

type commandTransition struct {
	nextOpen bool
	changed  bool
	opened   bool
	closed   bool
}

func transitionCommandBar(open bool, ev commandEvent) commandTransition {
	switch ev {
	case commandEventOpen:
		if open {
			return commandTransition{nextOpen: true}
		}
		return commandTransition{nextOpen: true, changed: true, opened: true}
	case commandEventClose:
		if !open {
			return commandTransition{nextOpen: false}
		}
		return commandTransition{nextOpen: false, changed: true, closed: true}
	case commandEventToggle:
		if open {
			return commandTransition{nextOpen: false, changed: true, closed: true}
		}
		return commandTransition{nextOpen: true, changed: true, opened: true}
	default:
		return commandTransition{nextOpen: open}
	}
}

type commandBar struct {
	open          *ui.Signal[bool]
	query         *ui.Signal[string]
	selectedIndex *ui.Signal[int]
	filter        commandFilter
	selected      commandTarget
	selection     nativekit.CommandSelection
	trigger       ui.Element
	returnFocus   ui.Element
}

type commandFilter string

const sidebarFilter commandFilter = ""

func initCommandBar(bar *commandBar) {
	bar.open = ui.NewSignal(false)
	bar.query = ui.NewSignal("")
	bar.selectedIndex = ui.NewSignal(0)
}

func (s *Shell) setCommandFilter(a Actions, next commandFilter) {
	if s.command.filter == next || a.Filter == nil {
		return
	}
	s.command.filter = next
	if next == sidebarFilter {
		a.Filter(s.query.Peek())
	} else {
		a.Filter(string(next))
	}
}

type commandTarget struct {
	kind, id string
	offset   int
}

type commandItem struct {
	target                  commandTarget
	icon                    portrait.Icon
	title, detail, keywords string
	keys                    []string
	run                     func()
}

const commandSearchLimit = 24

func (bar *commandBar) visible() bool {
	return bar.open.Peek()
}

func (bar *commandBar) visibleReactive() bool {
	return bar.open.Get()
}

func (bar *commandBar) resetClosed() ui.Element {
	returnFocus := bar.returnFocus
	bar.filter = sidebarFilter
	bar.selected = commandTarget{}
	bar.selection.Reset()
	bar.returnFocus = ui.Element{}
	bar.query.Set("")
	bar.selectedIndex.Set(0)
	return returnFocus
}

func (s *Shell) openCommand(a Actions) {
	tr := transitionCommandBar(s.command.open.Peek(), commandEventOpen)
	if !tr.opened {
		return
	}
	s.captureCommandFocus(a)
	s.command.open.Set(true)
}

func (s *Shell) toggleCommand(a Actions) {
	tr := transitionCommandBar(s.command.open.Peek(), commandEventToggle)
	if tr.opened {
		s.captureCommandFocus(a)
		s.command.open.Set(true)
		return
	}
	if tr.closed {
		s.closeCommand(a)
	}
}

func (s *Shell) captureCommandFocus(a Actions) {
	bar := &s.command
	if bar.returnFocus.Valid() {
		return
	}
	capture := func(el ui.Element) {
		if bar.returnFocus.Valid() || !el.Valid() || !el.Focused() {
			return
		}
		bar.returnFocus = el
	}
	capture(s.settingsSearchFocus)
	if a.CommandFocus != nil {
		if el := a.CommandFocus(); el != nil {
			capture(*el)
		}
	}
	capture(s.filterReturn)
	capture(s.workspaceSearch)
	capture(bar.trigger)
}

func (s *Shell) closeCommand(a Actions) {
	tr := transitionCommandBar(s.command.open.Peek(), commandEventClose)
	if !tr.closed {
		return
	}
	s.command.open.Set(false)
	s.finishCommandClose(a)
}

func (s *Shell) finishCommandClose(a Actions) {
	s.setCommandFilter(a, sidebarFilter)
	returnFocus := s.command.resetClosed()
	if returnFocus.Valid() && !s.settingsPanel.Peek().phase.transitioning() {
		returnFocus.Focus()
	}
}

func (s *Shell) searchQuery(root string) string {
	if s.command.visible() && root == s.workspaceID && s.command.filter != sidebarFilter {
		return string(s.command.filter)
	}
	return s.queries[root]
}

func (s *Shell) wantsSections() bool {
	return s.outline.Peek() || s.command.visible()
}

func (s *Shell) commandItems(m Model, a Actions, slots Slots, width float32) []commandItem {
	w := m.Workspace
	doc := activeDocument(w)
	if w.Page == workspace.WindowPageHome {
		doc = workspace.DocumentInfo{}
	}
	query := strings.TrimSpace(s.command.query.Get())
	needle := strings.ToLower(query)
	var items []commandItem
	add := func(item commandItem) {
		if needle == "" || strings.Contains(strings.ToLower(item.title+" "+item.detail+" "+item.keywords), needle) {
			if item.target.kind == "" {
				item.target = commandTarget{kind: "action", id: item.title}
			}
			items = append(items, item)
		}
	}

	activeID := s.activeID.Peek()
	labels := tabLabels(w.Documents)
	docs := slices.Clone(w.Documents)
	rank := func(id string) int {
		if id == activeID {
			return len(s.history) + len(docs)
		}
		if i := slices.Index(s.history, id); i >= 0 {
			return i
		}
		return len(s.history)
	}
	slices.SortStableFunc(docs, func(a, b workspace.DocumentInfo) int { return rank(a.ID) - rank(b.ID) })
	for _, d := range docs {
		d := d
		detail := "Open document"
		if d.ID == activeID {
			detail = "Current document"
		}
		if status := stateLabel(d.Edited, d.Conflict, d.Deleted, d.ReadOnly, d.Generating); status != "" {
			detail += " · " + status
		}
		add(commandItem{target: commandTarget{"document", d.ID, 0}, icon: portrait.IconFileText, title: labels[d.ID], detail: detail, run: func() {
			if a.Activate != nil {
				s.recordActivation(fromCommand, d.ID, d.Path)
				a.Activate(d.ID)
			}
		}})
	}

	if needle != "" {
		headingDetail := "Heading in " + doc.Name
		for _, section := range m.Sections {
			start := section.Start
			add(commandItem{target: commandTarget{"section", doc.ID, start}, icon: portrait.IconHash, title: section.Heading, detail: headingDetail, run: func() {
				if a.Reveal != nil {
					a.Reveal(start)
				}
			}})
		}
		if w.Kind == "folder" && m.Search.Query == query && a.OpenPath != nil {
			found := 0
			for _, hit := range m.Search.Hits {
				hit := hit
				if found >= commandSearchLimit {
					break
				}
				open := slices.ContainsFunc(w.Documents, func(d workspace.DocumentInfo) bool { return d.ID == hit.DocumentID && hit.DocumentID != "" })
				if !open {
					folder := "File"
					if rel, err := filepath.Rel(w.Root, filepath.Dir(hit.Path)); err == nil && rel != "." {
						folder = filepath.ToSlash(rel)
					}
					items = append(items, commandItem{target: commandTarget{"path", hit.Path, -1}, icon: portrait.IconFileText, title: hit.Name, detail: folder, run: func() {
						s.recordActivation(fromCommand, hit.DocumentID, hit.Path)
						a.OpenPath(hit.Path, -1)
					}})
					found++
				}
				for _, heading := range hit.Headings {
					heading := heading
					if found >= commandSearchLimit {
						break
					}
					if hit.DocumentID == activeID && hit.DocumentID != "" {
						continue
					}
					items = append(items, commandItem{target: commandTarget{"path", hit.Path, heading.Offset}, icon: portrait.IconHash, title: heading.Text, detail: "Heading in " + hit.Name, run: func() {
						s.recordActivation(fromCommand, hit.DocumentID, hit.Path)
						a.OpenPath(hit.Path, heading.Offset)
					}})
					found++
				}
			}
		}
	}

	if a.NewDocument != nil {
		add(commandItem{icon: portrait.IconPlus, title: "New Document", keywords: "start an untitled document", run: a.NewDocument})
	}
	if a.OpenFiles != nil {
		add(commandItem{icon: portrait.IconFileText, title: "Open…", keywords: "open file document Open Markdown files", keys: shortcutKeys(ui.Cmd, "O"), run: a.OpenFiles})
	}
	if a.OpenFolder != nil {
		add(commandItem{icon: portrait.IconFolderPlus, title: "Open Folder…", detail: "Add a workspace to this window", keywords: "open folder workspace", keys: shortcutKeys(ui.Cmd|ui.Shift, "O"), run: a.OpenFolder})
	}
	if a.ShowHome != nil && (w.Page != workspace.WindowPageHome || s.isSettingsOpen()) {
		add(commandItem{icon: portrait.IconArrowLeft, title: "Show Home", detail: "Keep this workspace and its documents open", keywords: "welcome home resume", run: a.ShowHome})
	}
	if doc.ID != "" {
		docID := doc.ID
		if a.Save != nil {
			add(commandItem{icon: portrait.IconFileText, title: "Save", detail: labels[docID], keywords: "save document write", keys: shortcutKeys(ui.Cmd, "S"), run: func() { a.Save(docID) }})
		}
		if a.SaveAs != nil {
			add(commandItem{icon: portrait.IconFileText, title: "Save As…", detail: labels[docID], keywords: "save as document copy", run: func() { a.SaveAs(docID) }})
		}
		if a.ExportMarkdown != nil {
			add(commandItem{icon: portrait.IconExport, title: "Export as HTML…", detail: labels[docID], keywords: "export html markdown", run: func() { a.ExportMarkdown("markdown-html") }})
			add(commandItem{icon: portrait.IconExport, title: "Export as PDF…", detail: labels[docID], keywords: "export pdf print", run: func() { a.ExportMarkdown("markdown-pdf") }})
			for _, format := range []struct{ id, title, keywords string }{
				{"markdown-docx", "Export as DOCX…", "export docx word pandoc"},
				{"markdown-pptx", "Export as PPTX…", "export pptx powerpoint pandoc"},
				{"markdown-epub", "Export as EPUB…", "export epub ebook pandoc"},
				{"markdown-rtf", "Export as RTF…", "export rtf rich text pandoc"},
				{"markdown-latex", "Export as LaTeX…", "export latex tex pandoc"},
			} {
				format := format
				add(commandItem{icon: portrait.IconExport, title: format.title, detail: labels[docID], keywords: format.keywords, run: func() { a.ExportMarkdown(format.id) }})
			}
		}
		if a.Rename != nil {
			add(commandItem{icon: portrait.IconPencil, title: "Rename…", detail: labels[docID], keywords: "rename title filename", run: func() { a.Rename(docID) }})
		}
		if a.Move != nil {
			add(commandItem{icon: portrait.IconFolder, title: "Move…", detail: labels[docID], keywords: "move folder relocate", run: func() { a.Move(docID) }})
		}
		if a.Revert != nil {
			add(commandItem{icon: portrait.IconArrowCounterClockwise, title: "Revert", detail: labels[docID], keywords: "revert restore discard changes", run: func() { a.Revert(docID) }})
		}
		if a.Find != nil {
			add(commandItem{icon: portrait.IconMagnifyingGlass, title: "Find", keywords: "find search text Find in the current document", keys: shortcutKeys(ui.Cmd, "F"), run: a.Find})
		}
		if a.Undo != nil {
			add(commandItem{icon: portrait.IconArrowCounterClockwise, title: "Undo", keywords: "undo edit Undo the last edit", keys: shortcutKeys(ui.Cmd, "Z"), run: a.Undo})
		}
	}
	if doc.ID != "" && a.SetMode != nil {
		viewMode := fallbackMode(doc.ViewMode, m.GenUI)
		for _, mode := range []struct {
			id, title, keywords string
			icon                portrait.Icon
			keys                []string
		}{
			{"read", "Show Read", "view mode read reader", portrait.IconEye, nil},
			{"preview", "Show Edit", "view mode preview edit", portrait.IconPencil, shortcutKeys(ui.Cmd, "E")},
			{"markdown", "Show Source", "view mode markdown source", portrait.IconCode, shortcutKeys(ui.Cmd, "E")},
			{"genui", "Show GenUI", "view mode genui", portrait.IconSparkle, nil},
		} {
			mode := mode
			current := viewMode == mode.id || (mode.id == "preview" && viewMode != "read" && viewMode != "markdown" && viewMode != "genui")
			if current || mode.id == "genui" && (!m.GenUI || slots.GenUI == nil) {
				continue
			}
			add(commandItem{icon: mode.icon, title: mode.title, keywords: mode.keywords, keys: mode.keys, run: func() { a.SetMode(mode.id) }})
		}
	}
	if doc.ID != "" && m.Git && slots.Checkpoints != nil {
		add(commandItem{icon: portrait.IconClockCounterClockwise, title: "Checkpoints", detail: "Compare or restore local versions", run: func() { s.setCheckpoints(true); s.checkpointsKeys.Flip() }})
	}
	sidebar := "Hide Sidebar"
	if !s.sidebarDocked.Get() && s.openDrawer.Get() != drawerNavigation {
		sidebar = "Show Sidebar"
	}
	add(commandItem{icon: portrait.IconSidebar, title: sidebar, keywords: "navigation", keys: shortcutKeys(ui.Cmd, "0"), run: func() {
		s.toggleSidebar(width)
		s.sidebarInstant = true
		s.leftKeys.Flip()
		s.rightKeys.Flip()
		s.persistSidebar(a)
	}})
	show := func(outline bool) func() {
		return func() {
			s.setOutline(outline)
			s.sidebarInstant = true
			s.leftKeys.Flip()
			s.rightKeys.Flip()
			if width < sidebarDocksAt {
				s.showDrawer(drawerNavigation)
			} else {
				s.setHideSidebar(false)
			}
		}
	}
	add(commandItem{icon: portrait.IconHash, title: "Show Outline", keywords: "navigation", run: show(true)})
	add(commandItem{icon: portrait.IconFolder, title: "Show Files", keywords: "navigation", run: show(false)})
	if s.canToggleResearch(m.Feynman, w.Page) {
		add(commandItem{icon: portrait.IconAtom, title: "Toggle Research Panel", keywords: "feynman", keys: shortcutKeys(ui.Cmd|ui.Alt, "0"), run: func() {
			s.toggleResearch(width, a)
			s.leftKeys.Flip()
			s.rightKeys.Flip()
		}})
	}
	for _, plugin := range pluginSettings(m, a) {
		plugin := plugin
		if plugin.set == nil {
			continue
		}
		title := "Enable " + plugin.name
		if plugin.on {
			title = "Disable " + plugin.name
		}
		add(commandItem{icon: portrait.IconPlugs, title: title, keywords: "plugin", run: func() { plugin.set(!plugin.on) }})
	}
	if a.SetAppearance != nil {
		next, icon := portrait.Dark, portrait.IconMoon
		if s.dark {
			next, icon = portrait.Light, portrait.IconSun
		}
		add(commandItem{icon: icon, title: "Toggle Dark Mode", keywords: "color colour theme appearance appearance", run: func() { a.SetAppearance(next) }})
	}
	add(commandItem{icon: portrait.IconGear, title: "Open Settings…", keywords: "preferences settings keyboard shortcut color colour theme General, Appearance, Editor, Plugins", keys: shortcutKeys(ui.Cmd, ","), run: func() { s.OpenSettings("") }})
	if a.CheckForUpdates != nil {
		title := "Check for Updates…"
		if a.UpdateCommandLabel != nil {
			if custom := strings.TrimSpace(a.UpdateCommandLabel()); custom != "" {
				title = custom
			}
		}
		add(commandItem{icon: portrait.IconArrowCounterClockwise, title: title, keywords: "update upgrade software version release changelog restart", run: a.CheckForUpdates})
	}
	if doc.ID != "" && a.CloseDocument != nil {
		docID := doc.ID
		add(commandItem{icon: portrait.IconX, title: "Close Document", detail: labels[docID], keys: shortcutKeys(ui.Cmd, "W"), run: func() { a.CloseDocument(docID) }})
	}
	if a.ActivateWorkspace != nil {
		for _, root := range w.Workspaces {
			root := root
			if root.Root != w.Root {
				add(commandItem{target: commandTarget{"workspace", root.ID, 0}, icon: portrait.IconFolderOpen, title: "Switch to " + root.Name, detail: "Workspace", run: func() { a.ActivateWorkspace(root.ID) }})
			}
		}
	}
	if needle != "" {
		catalog := s.settingsCatalog(m, a, slots)
		for _, plugin := range pluginSettings(m, a) {
			route := pluginSettingsRoute(plugin.id())
			if page, _ := catalog.resolve(route); page.Plugin != "" {
				add(commandItem{target: commandTarget{"plugin", route, 0}, icon: portrait.IconPuzzlePiece, title: "Settings: " + plugin.name, detail: "Plugin settings", run: func() { s.OpenSettings(route) }})
			}
		}
		for _, page := range catalog.pages {
			page := page
			route := page.route()
			item := commandItem{target: commandTarget{"settings", route, 0}, icon: page.Icon, title: "Settings: " + catalog.path(page), keywords: "settings center", run: func() { s.OpenSettings(route) }}
			if page.Plugin != "" {
				item.keywords = "Settings: " + page.Label + " settings center"
			}
			add(item)
		}
		if a.OpenRecent != nil {
			for _, recent := range m.Recents {
				recent := recent
				add(commandItem{target: commandTarget{"recent", recent.Root, 0}, icon: portrait.IconFolder, title: "Open " + recent.Name, detail: recent.Root, run: func() { a.OpenRecent(recent.Root) }})
			}
		}
		if a.SetAppearance != nil {
			for _, appearance := range portrait.Appearances {
				appearance := appearance
				add(commandItem{icon: portrait.IconMoon, title: "Appearance: " + string(appearance), keywords: "light, dark or follow the system", run: func() { a.SetAppearance(appearance) }})
			}
		}
		if a.SetSpace != nil {
			for _, space := range portrait.Spaces {
				space := space
				add(commandItem{icon: portrait.IconPalette, title: "Space: " + space.Label, keywords: spaceKeywordsFor(space, query) + " Colours of this workspace", run: func() {
					s.noteSpaceTrigger(false)
					a.SetSpace(space.Name)
				}})
			}
		}
	}
	if doc.ID != "" && a.SetMode != nil {
		viewMode := fallbackMode(doc.ViewMode, m.GenUI)
		if viewMode == "read" || viewMode == "preview" {
			add(commandItem{icon: portrait.IconEye, title: "Toggle Focus Mode", keywords: "focus spotlight dim reading", keys: shortcutKeys(ui.Cmd|ui.Shift, "F"), run: func() { s.toggleFocusMode(a) }})
		}
	}
	return items
}

var (
	commandInputRowStyle = style.Of(
		style.Height(portrait.Shell.CommandInput),
		style.Padding(0, 14, 0, 18),
		style.Gap(10),
		style.Align(style.Center),
	)
	commandInputFieldStyle = style.Of(
		portrait.Type.Reading.Attr(),
		style.Grow(1),
		style.MinWidth(0),
	)
	commandResultsBaseStyle = style.Of(
		style.Width(style.Fill),
		style.Padding(6),
		style.Gap(1),
		style.BorderWidth(1, 0, 0, 0),
	)
	commandRowBaseStyle = style.Of(
		style.Width(style.Fill),
		style.Height(portrait.Shell.CommandRow),
		style.Padding(0, 10),
		style.Gap(10),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
	)
	commandTitleBaseStyle = style.Of(
		portrait.Type.UI.Attr(),
		style.MaxLines(1),
		style.Ellipsis("…"),
		style.MinWidth(0),
		style.Shrink(1),
	)
	commandDetailBaseStyle = style.Of(
		portrait.Type.Meta.Attr(),
		style.MaxLines(1),
		style.Ellipsis("…"),
		style.Grow(1),
		style.MinWidth(0),
	)
)

func (s *Shell) mountCommandBar(a Actions, slots Slots) {
	c := ui.Current()
	winSize := c.Size()
	bar := &s.command

	ui.Watch(bar.open.Get, func(open, prev bool) {
		if open && !prev {
			s.scrollState("command results").ScrollTo(0, 0)
			bar.selection.Reset()
			bar.selected = commandTarget{}
			bar.selectedIndex.Set(0)
		}
		if !open && prev {
			s.finishCommandClose(a)
		}
	})

	ui.Show(bar.open, func() {
		resultsScroll := s.scrollState("command results")
		scrollHint := ui.NewSignal(float32(-1))

		itemsMemo := ui.NewMemoFunc(func() []commandItem {
			m := s.state.Model()
			return s.commandItems(m, a, slots, winSize.Get().Width)
		}, equalCommandItems)

		scrollToY := func(y float32) {
			if y == resultsScroll.Y() {
				scrollHint.Set(-1)
				return
			}
			scrollHint.Set(y)
			resultsScroll.ScrollTo(0, y)
		}

		ui.Watch(resultsScroll.Y, func(y, prev float32) {
			if y != prev && scrollHint.Peek() >= 0 {
				scrollHint.Set(-1)
			}
		})

		ui.WatchFunc(func() []commandItem { return itemsMemo.Get() }, func(items, _ []commandItem) {
			if bar.selected.kind != "" {
				index := slices.IndexFunc(items, func(item commandItem) bool { return item.target == bar.selected })
				if index < 0 {
					bar.selection.Reset()
					bar.selected = commandTarget{}
				} else if index != bar.selection.Index {
					bar.selection.Index = index
					h := winSize.Peek().Height
					top := portrait.Shell.CommandDialogTop(h)
					scrollToY(portrait.Shell.CommandResultsScrollY(resultsScroll.Y(), index, top, h))
				}
			}
			bar.selection.Clamp(len(items))
			if len(items) > 0 && bar.selected.kind == "" {
				bar.selected = items[bar.selection.Index].target
			}
			bar.selectedIndex.Set(bar.selection.Index)
			if len(items) > 0 && resultsScroll.MaxY() > 0 && resultsScroll.Y() >= resultsScroll.MaxY()-1 {
				h := winSize.Peek().Height
				top := portrait.Shell.CommandDialogTop(h)
				scrollToY(portrait.Shell.CommandResultsEndScrollY(len(items), top, h))
			}
		}, equalCommandItems)

		h0 := winSize.Peek().Height
		top0 := portrait.Shell.CommandDialogTop(h0)
		portrait.DialogShell("command bar", bar.open, portrait.DialogSpec{
			Label:   "Command Bar",
			Width:   portrait.Shell.CommandWidth,
			Margin:  2 * portrait.Shell.PageInset,
			Radius:  portrait.Radii.XL,
			Glass:   true,
			Instant: true,
			Top:     top0,
			OnPanel: func(panel ui.Element) {
				portrait.ApplyGlass(panel, func(tok *portrait.Tokens) portrait.Glass { return tok.Materials.GlassOverlay })
				panel.Style(
					style.Origin(0.5, 0),
					style.Dynamic(func() style.Attr {
						top := portrait.Shell.CommandDialogTop(winSize.Get().Height)
						return style.Margin(top, 0, 0, 0)
					}),
				)
			},
		}, func() {
			ui.Row().Style(commandInputRowStyle).Children(func() {
				portrait.GlyphDynamic(portrait.IconMagnifyingGlass, portrait.IconSizes.L, func(tok *portrait.Tokens) style.Color {
					return tok.Colors.Ink3
				})
				input := ui.TextInputBase(bar.query).Placeholder("Search documents, headings and commands")
				input.Key("command query").FocusRing(false).AutoFocus().
					Label("Search documents, headings and commands").
					Style(commandInputFieldStyle)

				input.OnChange(func() {
					bar.selection.Reset()
					bar.selectedIndex.Set(0)
					bar.selected = commandTarget{}
					scrollToY(0)
					if s.state.Workspace.Peek().Kind == "folder" {
						s.setCommandFilter(a, commandFilter(strings.TrimSpace(bar.query.Peek())))
					}
				})
				bar.selection.Bind(input,
					func() int { return len(itemsMemo.Peek()) },
					func(index int) {
						items := itemsMemo.Peek()
						if index >= 0 && index < len(items) {
							bar.selected = items[index].target
							bar.selectedIndex.Set(index)
							h := winSize.Peek().Height
							top := portrait.Shell.CommandDialogTop(h)
							curY := resultsScroll.Y()
							if hint := scrollHint.Peek(); hint >= 0 {
								curY = hint
							}
							scrollToY(portrait.Shell.CommandResultsScrollY(curY, index, top, h))
						}
					},
					func(index int) {
						items := itemsMemo.Peek()
						if index >= 0 && index < len(items) {
							run := items[index].run
							s.closeCommand(a)
							if run != nil {
								run()
							}
						}
					},
				)
				input.OnShortcut(ui.Cmd, ui.KeyK, func() {
					s.toggleCommand(a)
				})
				input.OnShortcut(ui.Cmd, ui.KeyT, func() {
					s.toggleCommand(a)
				})
				reactiveKbd(true, "esc")
			})

			const gap = 1
			type commandWindow struct {
				first, end   int
				above, below float32
			}
			windowMemo := ui.NewMemo(func() commandWindow {
				h := winSize.Get().Height
				top := portrait.Shell.CommandDialogTop(h)
				items := itemsMemo.Get()
				y := resultsScroll.Y()
				if hint := scrollHint.Get(); hint >= 0 {
					y = hint
				}
				first, end, above, below := portrait.Shell.CommandResultsWindow(y, len(items), top, h)
				return commandWindow{first: first, end: end, above: above, below: below}
			})

			sv := ui.ScrollView().Key("command results").Role(ui.RoleListBox).Label("Results").TrackScroll(resultsScroll).
				Style(
					commandResultsBaseStyle,
					portrait.BorderColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
					style.MaxHeight(func() style.Length {
						h := winSize.Get().Height
						top := portrait.Shell.CommandDialogTop(h)
						return style.Px(portrait.Shell.CommandResultsMaxHeight(top, h))
					}),
				)
			applyScrollEdgeMask(sv, 180, resultsScroll)
			sv.OnScroll(func(ev ui.ScrollEvent) bool {
				cur := resultsScroll.Y()
				if hint := scrollHint.Peek(); hint >= 0 {
					cur = hint
				}
				next := clamp(cur+ev.DY, 0, resultsScroll.MaxY())
				if next == cur {
					return false
				}
				scrollToY(next)
				return true
			})
			sv.Children(func() {
				ui.Show(func() bool { return windowMemo.Get().above > 0 }, func() {
					aboveHeight := func() style.Length { return style.Px(max(0, windowMemo.Get().above-gap)) }
					ui.Box().Style(
						style.Height(aboveHeight),
						style.NoShrink(true),
					).AccessHidden(true)
				})
				type indexedCommand struct {
					index int
					item  commandItem
					count int
				}
				visibleRows := ui.NewMemoFunc(func() []indexedCommand {
					items := itemsMemo.Get()
					win := windowMemo.Get()
					if win.first >= win.end || len(items) == 0 {
						return nil
					}
					first := max(0, min(win.first, len(items)))
					end := max(first, min(win.end, len(items)))
					out := make([]indexedCommand, 0, end-first)
					for i := first; i < end; i++ {
						out = append(out, indexedCommand{index: i, item: items[i], count: len(items)})
					}
					return out
				}, func(a, b []indexedCommand) bool {
					if len(a) != len(b) {
						return false
					}
					for i := range a {
						if a[i].index != b[i].index || a[i].count != b[i].count || a[i].item.target != b[i].item.target || a[i].item.title != b[i].item.title || a[i].item.detail != b[i].item.detail {
							return false
						}
					}
					return true
				})
				ui.For(visibleRows, func(r indexedCommand) commandTarget { return r.item.target }, func(r indexedCommand) {
					selected := func() bool { return bar.selectedIndex.Get() == r.index }
					row := commandResultRow(r.item, r.index, r.count, selected)
					row.OnClick(func() {
						run := r.item.run
						s.closeCommand(a)
						if run != nil {
							run()
						}
					})
				})
				ui.Show(func() bool { return windowMemo.Get().below > 0 }, func() {
					belowHeight := func() style.Length { return style.Px(max(0, windowMemo.Get().below-gap)) }
					ui.Box().Style(
						style.Height(belowHeight),
						style.NoShrink(true),
					).AccessHidden(true)
				})
				ui.Show(func() bool { return len(itemsMemo.Get()) == 0 }, func() {
					ui.Text("No matching documents or commands").Style(
						portrait.Type.UI.Attr(),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
						style.Padding(10, 10),
					)
				})
			})
		})
	})
}

func equalCommandItems(a, b []commandItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].target != b[i].target || a[i].title != b[i].title || a[i].detail != b[i].detail || a[i].icon != b[i].icon || !slices.Equal(a[i].keys, b[i].keys) {
			return false
		}
	}
	return true
}

func commandResultRow(item commandItem, i, count int, selected func() bool) ui.Element {
	c := ui.Current()
	row := ui.ButtonBase().Key(item.target).Role(ui.RoleOption).Label(item.title).Description(item.detail).
		AccessSelected(selected).PositionInSet(i+1, count).TabStop(false).
		Style(
			commandRowBaseStyle,
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return tok.Materials.GlassCapsule.Attr()
				}
				return style.Hover(tok.Materials.Row.Attr())
			}),
		)
	row.Children(func() {
		portrait.GlyphDynamic(item.icon, portrait.IconSizes.M, func(tok *portrait.Tokens) style.Color {
			if selected() {
				return tok.Colors.Accent
			}
			return tok.Colors.Ink3
		}).Style(style.NoShrink(true))
		ui.Text(item.title).Style(
			commandTitleBaseStyle,
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			style.FontWeight(func() style.Weight {
				if selected() {
					return style.Medium
				}
				return style.Regular
			}),
		)
		ui.Text(item.detail).Style(
			commandDetailBaseStyle,
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
				if selected() {
					return tok.Colors.Ink2
				}
				return tok.Colors.Ink3
			}),
		).AccessHidden(true)
		ui.Show(selected, func() {
			portrait.Glyph(portrait.IconArrowElbowDownLeft, portrait.IconSizes.S, style.Palette.TextMuted).Style(
				style.NoShrink(true),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
			)
		}, func() {
			if len(item.keys) > 0 {
				reactiveKbd(false, item.keys...).Style(style.NoShrink(true)).AccessHidden(true)
			}
		})
	})
	return row
}
