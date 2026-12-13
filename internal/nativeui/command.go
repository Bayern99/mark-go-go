package nativeui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/nativekit"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type commandPhase uint8

const (
	commandClosed commandPhase = iota
	commandOpening
	commandActive
)

type commandBar struct {
	phase       commandPhase
	toggled     bool
	query       string
	filter      commandFilter
	selected    commandTarget
	selection   nativekit.CommandSelection
	trigger     ui.Handle
	returnFocus *ui.Handle
}

type commandFilter string

const sidebarFilter commandFilter = ""

func (s *Shell) setCommandFilter(a Actions, next commandFilter) {
	if s.command.filter == next || a.Filter == nil {
		return
	}
	s.command.filter = next
	if next == sidebarFilter {
		a.Filter(s.query)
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

func (bar *commandBar) visible() bool { return bar.phase != commandClosed }

func (bar *commandBar) transition(next commandPhase) {
	switch next {
	case commandOpening:
		if bar.phase != commandClosed {
			return
		}
	case commandActive:
		if bar.phase != commandOpening {
			return
		}
	case commandClosed:
		*bar = commandBar{trigger: bar.trigger}
		return
	}
	bar.phase = next
}

func (s *Shell) toggleCommand(a Actions) {
	if s.command.toggled {
		return
	}
	if s.command.visible() {
		s.closeCommand(a)
	} else {
		s.command.transition(commandOpening)
	}
	s.command.toggled = true
}

func (s *Shell) captureCommandFocus(c *ui.Context, a Actions) {
	bar := &s.command
	if bar.phase != commandOpening {
		return
	}
	capture := func(handle *ui.Handle) {
		if bar.returnFocus != nil || handle == nil || !handle.Focused(c) {
			return
		}
		saved := *handle
		bar.returnFocus = &saved
	}
	capture(&s.settingsSearchFocus)
	if a.CommandFocus != nil {
		capture(a.CommandFocus())
	}
	capture(&s.filterReturn)
	capture(&s.workspaceSearch)
	capture(&bar.trigger)
}

func (s *Shell) closeCommand(a Actions) {
	s.setCommandFilter(a, sidebarFilter)
	returnFocus := s.command.returnFocus
	s.command.transition(commandClosed)
	if returnFocus != nil && s.settingsVisible == s.settingsOpen {
		returnFocus.Focus()
	}
}

func (s *Shell) searchQuery(root string) string {
	if s.command.visible() && root == s.workspaceID && s.command.filter != sidebarFilter {
		return string(s.command.filter)
	}
	return s.queries[root]
}

func (s *Shell) wantsSections() bool { return s.outline || s.command.visible() }

func (s *Shell) commandItems(c *ui.Context, m Model, a Actions, slots Slots, width float32) []commandItem {
	w := m.Workspace
	doc := activeDocument(w)
	if w.Page == workspace.WindowPageHome {
		doc = workspace.DocumentInfo{}
	}
	query := strings.TrimSpace(s.command.query)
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

	labels := tabLabels(w.Documents)
	docs := slices.Clone(w.Documents)
	rank := func(id string) int {
		if id == s.activeID {
			return len(s.history) + len(docs)
		}
		if i := slices.Index(s.history, id); i >= 0 {
			return i
		}
		return len(s.history)
	}
	slices.SortStableFunc(docs, func(a, b workspace.DocumentInfo) int { return rank(a.ID) - rank(b.ID) })
	for _, d := range docs {
		detail := "Open document"
		if d.ID == s.activeID {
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
					if found >= commandSearchLimit {
						break
					}
					if hit.DocumentID == s.activeID && hit.DocumentID != "" {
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
	if a.ShowHome != nil && (w.Page != workspace.WindowPageHome || s.settingsOpen) {
		add(commandItem{icon: portrait.IconArrowLeft, title: "Show Home", detail: "Keep this workspace and its documents open", keywords: "welcome home resume", run: a.ShowHome})
	}
	if doc.ID != "" {
		if a.Save != nil {
			add(commandItem{icon: portrait.IconFileText, title: "Save", detail: labels[doc.ID], keywords: "save document write", keys: shortcutKeys(ui.Cmd, "S"), run: func() { a.Save(doc.ID) }})
		}
		if a.SaveAs != nil {
			add(commandItem{icon: portrait.IconFileText, title: "Save As…", detail: labels[doc.ID], keywords: "save as document copy", run: func() { a.SaveAs(doc.ID) }})
		}
		if a.ExportMarkdown != nil {
			add(commandItem{icon: portrait.IconExport, title: "Export as HTML…", detail: labels[doc.ID], keywords: "export html markdown", run: func() { a.ExportMarkdown("markdown-html") }})
			add(commandItem{icon: portrait.IconExport, title: "Export as PDF…", detail: labels[doc.ID], keywords: "export pdf print", run: func() { a.ExportMarkdown("markdown-pdf") }})
			for _, format := range []struct{ id, title, keywords string }{
				{"markdown-docx", "Export as DOCX…", "export docx word pandoc"},
				{"markdown-pptx", "Export as PPTX…", "export pptx powerpoint pandoc"},
				{"markdown-epub", "Export as EPUB…", "export epub ebook pandoc"},
				{"markdown-rtf", "Export as RTF…", "export rtf rich text pandoc"},
				{"markdown-latex", "Export as LaTeX…", "export latex tex pandoc"},
			} {
				format := format
				add(commandItem{icon: portrait.IconExport, title: format.title, detail: labels[doc.ID], keywords: format.keywords, run: func() { a.ExportMarkdown(format.id) }})
			}
		}
		if a.Rename != nil {
			add(commandItem{icon: portrait.IconPencil, title: "Rename…", detail: labels[doc.ID], keywords: "rename title filename", run: func() { a.Rename(doc.ID) }})
		}
		if a.Move != nil {
			add(commandItem{icon: portrait.IconFolder, title: "Move…", detail: labels[doc.ID], keywords: "move folder relocate", run: func() { a.Move(doc.ID) }})
		}
		if a.Revert != nil {
			add(commandItem{icon: portrait.IconArrowCounterClockwise, title: "Revert", detail: labels[doc.ID], keywords: "revert restore discard changes", run: func() { a.Revert(doc.ID) }})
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
			id, title string
			icon      portrait.Icon
			keys      []string
		}{
			{"preview", "Show Preview", portrait.IconEye, shortcutKeys(ui.Cmd, "E")},
			{"markdown", "Show Markdown", portrait.IconCode, shortcutKeys(ui.Cmd, "E")},
			{"genui", "Show GenUI", portrait.IconSparkle, nil},
		} {
			current := viewMode == mode.id || mode.id == "preview" && viewMode != "markdown" && viewMode != "genui"
			if current || mode.id == "genui" && (!m.GenUI || slots.GenUI == nil) {
				continue
			}
			add(commandItem{icon: mode.icon, title: mode.title, keywords: "view mode", keys: mode.keys, run: func() { a.SetMode(mode.id) }})
		}
	}
	if doc.ID != "" && m.Git && slots.Checkpoints != nil {
		add(commandItem{icon: portrait.IconClockCounterClockwise, title: "Checkpoints", detail: "Compare or restore local versions", run: func() { s.checkpoints = true; s.checkpointsKeys.Flip() }})
	}
	sidebar := "Hide Sidebar"
	if !s.sidebarDocked && s.openDrawer != drawerNavigation {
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
			s.outline = outline
			s.sidebarInstant = true
			s.leftKeys.Flip()
			s.rightKeys.Flip()
			if width < sidebarDocksAt {
				s.showDrawer(drawerNavigation)
			} else {
				s.hideSidebar = false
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
	if doc.ID != "" && a.CloseDocument != nil {
		add(commandItem{icon: portrait.IconX, title: "Close Document", detail: labels[doc.ID], keys: shortcutKeys(ui.Cmd, "W"), run: func() { a.CloseDocument(doc.ID) }})
	}
	if a.ActivateWorkspace != nil {
		for _, root := range w.Workspaces {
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
			item := commandItem{target: commandTarget{"settings", page.route(), 0}, icon: page.Icon, title: "Settings: " + catalog.path(page), keywords: "settings center", run: func() { s.OpenSettings(page.route()) }}
			if page.Plugin != "" {
				item.keywords = "Settings: " + page.Label + " settings center"
			}
			add(item)
		}
		if a.OpenRecent != nil {
			for _, recent := range m.Recents {
				add(commandItem{target: commandTarget{"recent", recent.Root, 0}, icon: portrait.IconFolder, title: "Open " + recent.Name, detail: recent.Root, run: func() { a.OpenRecent(recent.Root) }})
			}
		}
		if a.SetAppearance != nil {
			for _, appearance := range portrait.Appearances {
				add(commandItem{icon: portrait.IconMoon, title: "Appearance: " + string(appearance), keywords: "light, dark or follow the system", run: func() { a.SetAppearance(appearance) }})
			}
		}
		if a.SetSpace != nil {
			for _, space := range portrait.Spaces {
				add(commandItem{icon: portrait.IconPalette, title: "Space: " + space.Label, keywords: spaceKeywordsFor(space, query) + " Colours of this workspace", run: func() {
					s.noteSpaceTrigger(c, false)
					a.SetSpace(space.Name)
				}})
			}
		}
	}
	return items
}

func (s *Shell) commandBar(c *ui.Context, width, height float32, m Model, a Actions, slots Slots) {
	bar := &s.command
	if !bar.visible() {
		bar.toggled = false
		return
	}
	items := s.commandItems(c, m, a, slots, width)
	if bar.selected.kind != "" {
		index := slices.IndexFunc(items, func(item commandItem) bool { return item.target == bar.selected })
		if index < 0 {
			bar.selection.Reset()
			bar.selected = commandTarget{}
		} else if index != bar.selection.Index {
			bar.selection.Index, bar.selection.Moved = index, true
		}
	}
	bar.selection.Clamp(len(items))
	var selectedItem *commandItem
	s.captureCommandFocus(c, a)
	resultsScroll := s.scrollState("command results")
	top := portrait.Shell.CommandDialogTop(height)
	open := true
	panel := portrait.DialogShell(c, "command bar", &open, portrait.DialogSpec{
		Label: "Command Bar", Width: portrait.Shell.CommandWidth, Margin: 2 * portrait.Shell.PageInset,
		Radius: portrait.Radii.XL, Glass: true, Instant: true, Top: top,
	}, func() {
		ui.Row(c).Height(portrait.Shell.CommandInput).Padding(0, 14, 0, 18).Gap(10).AlignItems(ui.Center).Children(func() {
			portrait.Glyph(c, portrait.IconMagnifyingGlass, portrait.IconSizes.L, portrait.Colors.Ink3)
			input := portrait.Type.Reading.Apply(ui.TextInputBase(c.Key("command query"), &bar.query)).FocusRing(false).Grow(1).MinWidth(0).
				Placeholder("Search documents, headings and commands").Label("Search documents, headings and commands")
			if bar.phase == commandOpening {
				resultsScroll.Y = 0
				input.Focus()
				bar.transition(commandActive)
			}
			if input.Changed() {
				bar.selection.Reset()
				resultsScroll.Y = 0
				bar.selected = commandTarget{}
				if m.Workspace.Kind == "folder" {
					s.setCommandFilter(a, commandFilter(strings.TrimSpace(bar.query)))
				}
			} else {
				if bar.selection.Shortcuts(input, len(items)) {
					selectedItem = &items[bar.selection.Index]
				}
				if len(items) > 0 && (bar.selection.Moved || bar.selected.kind == "") {
					bar.selected = items[bar.selection.Index].target
				}
			}
			if input.Shortcut(ui.Cmd, ui.KeyK) || input.Shortcut(ui.Cmd, ui.KeyT) {
				s.toggleCommand(a)
			}
			portrait.KbdTint(c, portrait.Colors.Ink2, portrait.Colors.Fill, "esc")
		})
		switch {
		case bar.selection.Moved:
			resultsScroll.Y = portrait.Shell.CommandResultsScrollY(resultsScroll.Y, bar.selection.Index, top, height)
		case len(items) > 0 && resultsScroll.MaxY > 0 && resultsScroll.Y >= resultsScroll.MaxY-1:
			resultsScroll.Y = portrait.Shell.CommandResultsEndScrollY(len(items), top, height)
		}
		bar.selection.Moved = false
		first, end, above, below := portrait.Shell.CommandResultsWindow(resultsScroll.Y, len(items), top, height)
		const gap = 1
		applyScrollEdgeMask(ui.Scroll(c.Key("command results")).FillWidth().MaxHeight(portrait.Shell.CommandResultsMaxHeight(top, height)).
			Padding(6).Gap(gap).BorderWidth(1, 0, 0, 0).BorderColor(portrait.Colors.Line).Role(ui.RoleListBox).Label("Results").
			TrackScroll(resultsScroll), 180, resultsScroll).Children(func() {
			if above > 0 {
				ui.Box(c).Height(above - gap).Shrink(0).AccessHidden(true)
			}
			for i := first; i < end; i++ {
				if commandResultRow(c, items[i], i, len(items), i == bar.selection.Index).Clicked() {
					selectedItem = &items[i]
				}
			}
			if below > 0 {
				ui.Box(c).Height(below - gap).Shrink(0).AccessHidden(true)
			}
			if len(items) == 0 {
				portrait.Type.UI.Apply(ui.Text(c, "No matching documents or commands")).TextColor(portrait.Colors.Ink3).Padding(10, 10)
			}
		})
	})
	if panel.Valid() {
		portrait.Materials.GlassOverlay.Apply(panel).TransformOrigin(0.5, 0)
	}
	switch {
	case selectedItem != nil:
		s.closeCommand(a)
		selectedItem.run()
	case !open || panel.Dismissed():
		s.closeCommand(a)
	}
	s.command.toggled = false
}

func commandResultRow(c *ui.Context, item commandItem, i, count int, selected bool) ui.Element {
	row := ui.ButtonBase(c.Key(item.target)).Role(ui.RoleOption).Label(item.title).Description(item.detail).AccessSelected(selected).PositionInSet(i+1, count).TabStop(false).
		FillWidth().Height(portrait.Shell.CommandRow).Padding(0, 10).Gap(10).Radius(portrait.Radii.M).AlignItems(ui.Center)
	muted, iconInk := portrait.Colors.Ink3, portrait.Colors.Ink3
	if selected {
		portrait.Materials.GlassCapsule.Apply(row)
		muted, iconInk = portrait.Colors.Ink2, portrait.Colors.Accent
	} else {
		portrait.RowHover(row, row.Hovered())
	}
	row.Children(func() {
		portrait.Glyph(c, item.icon, portrait.IconSizes.M, iconInk).Shrink(0)
		title := portrait.Type.UI.Apply(ui.Text(c, item.title)).TextColor(portrait.Colors.Ink).MaxLines(1).Ellipsis("…").MinWidth(0).Shrink(1)
		if selected {
			title.FontWeight(500)
		}
		portrait.Type.Meta.Apply(ui.Text(c, item.detail)).TextColor(muted).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).AccessHidden(true)
		if selected {
			portrait.Glyph(c, portrait.IconArrowElbowDownLeft, portrait.IconSizes.S, muted).Shrink(0)
		} else if len(item.keys) > 0 {
			portrait.KbdTint(c, portrait.Colors.Ink2, portrait.Clear, item.keys...).Shrink(0).AccessHidden(true)
		}
	})
	return row
}
