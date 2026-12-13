package nativeui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const (
	hairlineHeight          = float32(1)
	sidebarVirtualThreshold = 48
)

type navEntriesCache struct {
	root      string
	dir       string
	entries   []workspace.NavEntry
	firstPath string
	lastPath  string
	indices   []int
}

func (s *Shell) sidebar(c *ui.Context, m *Model, a *Actions, docked bool) {
	side := ui.Column(c).Grow(1).MinHeight(collapsible).FillWidth().MinWidth(0).Role(ui.RoleNavigation).Label("Workspace navigation").Gap(6)
	if s.homeEntryPhase.active() {
		s.homeEntrySpace.Paint(side, false)
	}
	edge := portrait.Shell.PageInset
	if docked {
		side.Padding(edge, edge/2, edge, edge)
	} else {
		side.Padding(edge/2, edge, edge, edge)
	}
	side.Children(func() {
		if docked {
			ui.Row(c).Height(portrait.Shell.PageBar).DragWindow()
		}
		s.space(c, *m, *a)
		s.commandField(c, *a)
		navStack := ui.Column(c.Key("nav-stack")).FillWidth().Grow(1).MinHeight(collapsible).Gap(0)
		navStack.Children(func() {
			s.docsFilesSplit(c, m, a, docked)
		})
		if list := c.Resolve(s.sidebarArtList); list.Valid() {
			portrait.SidebarScenery(c, spaceOf(*m), s.sidebarRelief, list)
		}
		s.sidebarFooter(c, *m, *a)
	})
}

func documentsMaxRows() int {
	return int(portrait.Shell.Documents / portrait.Shell.Row)
}

func documentsDividerHeight() float32 {
	return portrait.Shell.PageInset + hairlineHeight
}

func documentsFilesMin() float32 {
	return portrait.Sizes.Large + portrait.Form.Gap + 4*portrait.Sizes.Regular
}

func documentsChrome(docked bool) float32 {
	pad := portrait.Shell.PageInset + portrait.Shell.PageInset/2
	gaps := 3
	chrome := pad + 2*portrait.Shell.Row + portrait.Form.Gap + hairlineHeight + portrait.Sizes.Regular
	if docked {
		pad = 2 * portrait.Shell.PageInset
		gaps = 4
		chrome = pad + portrait.Shell.PageBar + 2*portrait.Shell.Row + portrait.Form.Gap + hairlineHeight + portrait.Sizes.Regular
	} else {
		chrome += portrait.Shell.DrawerEdge + portrait.Sizes.Regular + portrait.Form.PopoverGap
	}
	return chrome + float32(gaps)*portrait.Form.Gap
}

func documentsAvailableHeight(windowHeight float32, docked bool) float32 {
	if docked {
		return windowHeight
	}
	edge := portrait.Shell.DrawerEdge
	return max(10*edge, windowHeight-2*edge)
}

func documentsFitRows(windowHeight float32, docked bool) int {
	avail := documentsAvailableHeight(windowHeight, docked) - documentsChrome(docked) - documentsFilesMin() - documentsDividerHeight()
	rows := int(avail / portrait.Shell.Row)
	if rows < 1 {
		rows = 1
	}
	return rows
}

func documentsVisibleRows(windowHeight float32, docked bool) int {
	rows := documentsFitRows(windowHeight, docked)
	if maxRows := documentsMaxRows(); rows > maxRows {
		rows = maxRows
	}
	return rows
}

func documentsScrollHeight(windowHeight float32, docked bool) float32 {
	return float32(documentsVisibleRows(windowHeight, docked)) * portrait.Shell.Row
}

func documentsChosenHeight(windowHeight float32, docked bool, preferred float32) float32 {
	fit := documentsFitRows(windowHeight, docked)
	rows := documentsVisibleRows(windowHeight, docked)
	if preferred > 0 {
		rows = int(preferred / portrait.Shell.Row)
		if rows < 1 {
			rows = 1
		}
		if rows > fit {
			rows = fit
		}
	}
	return float32(rows) * portrait.Shell.Row
}

func (s *Shell) docsFilesSplit(c *ui.Context, m *Model, a *Actions, docked bool) {
	_, height := c.Size()
	minHeight := portrait.Shell.Row
	maxHeight := float32(documentsFitRows(height, docked)) * minHeight
	shown := documentsScrollHeight(height, docked)
	if s.docsSplit > 0 {
		shown = clamp(s.docsSplit, minHeight, maxHeight)
	}
	ui.Column(c.Key("docs-split")).Fill().MinHeight(collapsible).Children(func() {
		t := portrait.ThemePtr()
		paneMin := portrait.QuietThemePtr().Space(10)
		documents := themed(c.Key("documents-pane"), t).FillWidth().Clip()
		divider := ui.Box(c.Key("documents-divider")).FillWidth().Height(documentsDividerHeight()).Shrink(0).ZIndex(1).
			Focusable().Role(ui.RoleSplitter).Label("Divider").Step(splitterStep)
		files := themed(c.Key("files-pane"), t).FillWidth().Grow(1).MinHeight(paneMin).ClipY()
		divider.Children(func() {
			handle := ui.Box(c.Key("documents-divider-handle")).Fill().Cursor(ui.CursorResizeNS)
			next := s.splitterValue(c, divider, handle, splitterSpec{
				preferred: s.docsSplit, shown: shown, min: minHeight, max: maxHeight, direction: 1, vertical: true,
			})
			if next != s.docsSplit {
				s.docsSplit = next
				shown = documentsScrollHeight(height, docked)
				if next > 0 {
					shown = clamp(next, minHeight, maxHeight)
				}
				c.Invalidate()
			}
			divider.Range(float64(minHeight), float64(maxHeight), float64(shown))
		})
		documents.Height(shown).MinHeight(min(shown, paneMin)).Children(func() {
			s.documents(c, *m, *a, documentsChosenHeight(height, docked, s.docsSplit))
		})
		files.Children(func() {
			ui.Column(c.Key("files-area")).FillWidth().Grow(1).MinHeight(collapsible).Gap(6).Children(func() {
				s.navHeader(c, *m, *a)
				if s.outline {
					s.outlineList(c, *m, *a, docked)
				} else {
					s.files(c, m, a, docked)
				}
			})
		})
	})
}

func (s *Shell) recordActivation(source activationSource, documentID, path string) {
	s.pendingActivation = &activationIntent{source: source, documentID: documentID, path: path}
	if documentID != "" && documentID == s.activeID {
		if s.pendingActivation.revealsTabs() {
			s.tabScroll = documentID
		}
		s.pendingActivation = nil
		s.documentCapsuleGroup = ""
	}
}

var navViewTitles = [2]string{"Files", "Outline"}

func (s *Shell) navHeader(c *ui.Context, m Model, a Actions) {
	w := m.Workspace
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		portrait.Track(c, "navigation", func(t *portrait.Segments) {
			for _, title := range navViewTitles {
				outline := title == "Outline"
				button := t.Segment(c, title, title, s.outline == outline).Grow(1).Role(ui.RoleTab).AccessSelected(s.outline == outline)
				if button.Clicked() {
					s.outline = outline
				}
				if button.Focused() && (button.Shortcut(0, ui.KeyLeft) || button.Shortcut(0, ui.KeyRight)) {
					s.outline = !outline
					s.navFocus = true
				}
				if s.navFocus && s.outline == outline {
					button.Focus()
					s.navFocus = false
				}
			}
		}).Label("Navigation views").Grow(1)
		if !s.outline && w.Kind == "folder" {
			active := s.filterOpen || strings.TrimSpace(s.query) != ""
			toggle := portrait.ButtonWith(c.Key("toggle-filter"), "", "Filter files", portrait.ButtonSpec{
				Look:     portrait.Quiet,
				Size:     portrait.Sizes.Regular,
				Leading:  portrait.IconFunnel,
				Selected: active,
			}).Expanded(active)
			if toggle.Clicked() {
				if active {
					s.filterOpen = false
					if s.query != "" {
						s.query = ""
						delete(s.queries, w.Root)
						if a.Filter != nil {
							a.Filter("")
						}
					}
				} else {
					s.filterOpen = true
					s.filterFocus = true
				}
			}
		}
	})
}

func (s *Shell) commandField(c *ui.Context, a Actions) {
	field := ui.ButtonBase(c.Key("command field")).Label("Search or run a command").FillWidth().Height(portrait.Shell.Row).Padding(0, 10).Gap(8).Radius(portrait.Radii.M).AlignItems(ui.Center).Expanded(s.command.visible()).Bind(&s.command.trigger)
	portrait.Materials.Sunken.Apply(field)
	if s.command.visible() {
		portrait.ClearHover(field)
	} else {
		portrait.RowHover(field, field.Hovered())
	}
	field.Children(func() {
		portrait.Glyph(c, portrait.IconMagnifyingGlass, portrait.IconSizes.S, portrait.Colors.Ink2)
		portrait.Type.UI.Apply(ui.Text(c, "Search or jump to…")).TextColor(portrait.Colors.Ink2).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		shortcutKbd(c, ui.Cmd, "K").AccessHidden(true)
	})
	if field.Clicked() {
		s.toggleCommand(a)
	}
}

func (s *Shell) space(c *ui.Context, m Model, a Actions) {
	w := m.Workspace
	name := w.Name
	if name == "" {
		name = "Untitled"
	}
	meta := "Untitled window"
	if w.Kind == "folder" {
		if s.spaceMetaText == "" || s.spaceMetaRoot != w.Root || s.spaceMetaTotal != m.Navigation.Total {
			s.spaceMetaRoot = w.Root
			s.spaceMetaTotal = m.Navigation.Total
			s.spaceMetaText = fmt.Sprintf("%s · %d files", w.Root, m.Navigation.Total)
		}
		meta = s.spaceMetaText
	}
	space := spaceOf(m)
	switcher := portrait.Menu(c, &s.workspaceMenu, func(menu *portrait.MenuBuilder) {
		var current string
		menu.Section("Workspaces")
		for _, root := range w.Workspaces {
			root := root
			selected := root.Root == w.Root
			if selected {
				current = root.ID
			}
			if menu.Check(portrait.MenuItemSpec{Label: root.Name, Icon: portrait.IconFolder}, selected).Clicked() && a.ActivateWorkspace != nil {
				a.ActivateWorkspace(root.ID)
			}
		}
		menu.Separator()
		if menu.Item(portrait.MenuItemSpec{Label: "Show Home", Icon: portrait.IconArrowLeft}).Clicked() && a.ShowHome != nil {
			a.ShowHome()
		}
		if menu.Item(portrait.MenuItemSpec{Label: "Open Folder…", Icon: portrait.IconFolderOpen, Shortcut: shortcutKeys(ui.Cmd|ui.Shift, "O")}).Clicked() && a.OpenFolder != nil {
			a.OpenFolder()
		}
		if w.Kind == "folder" && current != "" && menu.Item(portrait.MenuItemSpec{Label: "Close Workspace", Icon: portrait.IconFolderMinus}).Clicked() && a.CloseWorkspace != nil {
			a.CloseWorkspace(current)
		}
		menu.Separator()
		if menu.Item(portrait.MenuItemSpec{Label: "Settings…", Icon: portrait.IconGear, Shortcut: shortcutKeys(ui.Cmd, ",")}).Clicked() {
			s.OpenSettings("")
		}
	})
	switcher = portrait.Tooltip(c, switcher.Label("Switch workspace").Value(name), meta).FillWidth().Height(portrait.Shell.Row).Padding(0, 8).Gap(8).Radius(portrait.Radii.M).AlignItems(ui.Center)
	if switcher.Hovered() {
		switcher.Background(portrait.Materials.GlassHover)
	}
	switcher.Children(func() {
		space.Swatch(ui.Box(c).Size(portrait.Shell.Swatch, portrait.Shell.Swatch).Radius(portrait.Radii.XS).Shrink(0).AccessHidden(true))
		portrait.Shell.WorkspaceName.Apply(ui.Text(c, name)).FontWeight(600).TextColor(portrait.Colors.Ink).SingleLine().TruncateMiddle().Ellipsis("…").MinWidth(0).Shrink(1)
		ui.Row(c).Grow(1)
		portrait.Glyph(c, portrait.IconCaretDown, portrait.IconSizes.XS, portrait.Colors.Ink2)
	})
}

func activeSectionStart(sections []workspace.Section, offset int) (int, bool) {
	found := false
	active := -1
	for _, section := range sections {
		if section.Start <= offset && (!found || section.Start >= active) {
			active = section.Start
			found = true
		}
	}
	return active, found
}

func (s *Shell) drawOutlineRow(c *ui.Context, activeID, outlineGroup string, section workspace.Section, activeStart int, hasActive bool, a Actions) ui.Element {
	selected := hasActive && section.Start == activeStart
	weight := 400
	ink := portrait.Colors.Ink2
	if section.Level <= 1 {
		weight, ink = 600, portrait.Colors.Ink
	} else if section.Level == 2 {
		weight, ink = 500, portrait.Colors.Ink
	}
	if selected && weight < 500 {
		weight = 500
	}
	current := ui.CurrentNone
	if selected {
		current = ui.CurrentLocation
	}
	row := navRow(c, navItem{
		key:      fmt.Sprintf("heading-%d", section.Start),
		title:    section.Heading,
		selected: selected,
		icon:     portrait.IconHash,
		group:    outlineGroup,
		weight:   weight,
		ink:      ink,
		role:     ui.RoleRow,
		current:  current,
	})
	if row.Clicked() {
		if s.selectedOutline == nil {
			s.selectedOutline = map[string]int{}
		}
		s.selectedOutline[activeID] = section.Start
		s.closeDrawer(drawerNavigation)
		if a.Reveal != nil {
			a.Reveal(section.Start)
		}
	}
	return row
}

func (s *Shell) bindVirtualRowNav(c *ui.Context, listKey string, listState *ui.ListState, row ui.Element, index, total int, keyAt func(int) string) {
	if s.virtualFocus != nil && s.virtualFocus[listKey] == keyAt(index) {
		row.Focus()
		delete(s.virtualFocus, listKey)
	}
	if !row.Focused() || total == 0 {
		return
	}
	target := -1
	switch {
	case row.Shortcut(0, ui.KeyHome):
		target = 0
		listState.ScrollTo(0, ui.Start)
	case row.Shortcut(0, ui.KeyEnd):
		target = total - 1
		listState.ScrollToEnd()
	case row.Shortcut(0, ui.KeyDown) && index+1 < total:
		target = index + 1
		listState.ScrollIntoView(target)
	case row.Shortcut(0, ui.KeyUp) && index > 0:
		target = index - 1
		listState.ScrollIntoView(target)
	}
	if target >= 0 {
		if s.virtualFocus == nil {
			s.virtualFocus = map[string]string{}
		}
		s.virtualFocus[listKey] = keyAt(target)
		c.Invalidate()
	}
}

func (s *Shell) outlineList(c *ui.Context, m Model, a Actions, docked bool) {
	w := m.Workspace
	activeStart, hasActive := -1, false
	if m.HasDocumentOffset {
		activeStart, hasActive = activeSectionStart(m.Sections, m.DocumentOffset)
	} else if s.selectedOutline != nil {
		if start, ok := s.selectedOutline[w.ActiveID]; ok {
			activeStart, hasActive = start, true
		}
	}
	outlineGroup := "outline:" + w.ActiveID
	scroll := s.scrollState(outlineGroup)
	if len(m.Sections) > sidebarVirtualThreshold {
		listState := s.listState(outlineGroup)
		keyAt := func(i int) string { return fmt.Sprintf("heading-%d", m.Sections[i].Start) }
		list := ui.List(c.Key(outlineGroup), listState, len(m.Sections)).
			FillWidth().Grow(1).MinHeight(collapsible).Role(ui.RoleTree).TrackScroll(scroll).Label("Document outline").
			ItemKey(func(i int) any { return m.Sections[i].Start }).
			Rows(func(r ui.ListRow) {
				row := s.drawOutlineRow(r.Context, w.ActiveID, outlineGroup, m.Sections[r.Index], activeStart, hasActive, a)
				s.bindVirtualRowNav(r.Context, outlineGroup, listState, row, r.Index, len(m.Sections), keyAt)
			})
		applyScrollEdgeMask(list, 180, scroll)
		return
	}
	s.sidebarList(c, docked, func() ui.Element {
		return applyScrollEdgeMask(ui.Scroll(c.Key(outlineGroup)).FillWidth().MinHeight(collapsible).Role(ui.RoleTree).FocusGroup(ui.Vertical).TrackScroll(scroll).Label("Document outline"), 180, scroll).Children(func() {
			for _, section := range m.Sections {
				s.drawOutlineRow(c, w.ActiveID, outlineGroup, section, activeStart, hasActive, a)
			}
			if len(m.Sections) == 0 {
				sidebarNote(c, "No headings")
			}
		})
	})
}

func (s *Shell) hasSidebarScenery(c *ui.Context, docked bool) bool {
	prefs := c.Preferences()
	return docked && s.sidebarArtwork && s.sidebarRelief != nil && !prefs.HighContrast && !prefs.ReduceTransparency
}

func (s *Shell) sidebarList(c *ui.Context, docked bool, list func() ui.Element) {
	ui.Column(c.Key("sidebar-list")).FillWidth().Grow(1).MinHeight(collapsible).Children(func() {
		view := list()
		if s.hasSidebarScenery(c, docked) {
			view.Bind(&s.sidebarArtList)
		} else {
			view.Grow(1)
		}
	})
}

func (s *Shell) currentDir(root string) string {
	if root == "" || s.drills == nil {
		return ""
	}
	dir := s.drills[root]
	if dir == "" {
		return ""
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		delete(s.drills, root)
		return ""
	}
	return filepath.Clean(dir)
}

func (s *Shell) visibleNavIndices(root, dir string, entries []workspace.NavEntry) []int {
	cache := &s.navCache
	firstPath, lastPath := "", ""
	sameSlice := len(cache.entries) == len(entries)
	if len(entries) > 0 {
		firstPath = entries[0].Path
		lastPath = entries[len(entries)-1].Path
		if sameSlice && &cache.entries[0] != &entries[0] {
			sameSlice = false
		}
	}
	if sameSlice && cache.root == root && cache.dir == dir && cache.firstPath == firstPath && cache.lastPath == lastPath {
		return cache.indices
	}
	target := filepath.Clean(root)
	if dir != "" {
		target = filepath.Clean(dir)
	}
	out := cache.indices[:0]
	for i, entry := range entries {
		if entry.Path != "" && filepath.Clean(filepath.Dir(entry.Path)) == target {
			out = append(out, i)
		} else if dir == "" && entry.Depth == 0 && (entry.Path == "" || root == "") {
			out = append(out, i)
		}
	}
	cache.root = root
	cache.dir = dir
	cache.entries = entries
	cache.firstPath = firstPath
	cache.lastPath = lastPath
	cache.indices = out
	return out
}

func (s *Shell) drawNavEntry(c *ui.Context, w *workspace.WorkspaceSnapshot, a *Actions, entry workspace.NavEntry) ui.Element {
	folder := entry.Kind == "folder"
	detail := entry.Parent
	if detail == "" {
		detail = entry.Path
	}
	status := stateLabel(entry.Edited, entry.Conflict, entry.Deleted, false, false)
	if status != "" {
		detail = status
	}
	trailing := ""
	var trailingColor ui.Color
	if folder {
		detail = fmt.Sprintf("%d files", entry.MarkdownCount)
		trailing = fmt.Sprint(entry.MarkdownCount)
	} else if status != "" {
		trailing = status
		if entry.Conflict || entry.Deleted {
			trailingColor = portrait.Colors.Danger
		} else if entry.Edited {
			trailingColor = portrait.Colors.Warn
		}
	}
	icon := portrait.IconFileText
	if folder {
		icon = portrait.IconFolder
	}
	button := navRow(c, navItem{
		key:           entry.ID,
		title:         entry.Name,
		detail:        detail,
		trailing:      trailing,
		trailingColor: trailingColor,
		chevron:       folder,
		selected:      entry.DocumentID != "" && entry.DocumentID == w.ActiveID,
		icon:          icon,
		echo:          true,
	})
	if folder {
		button.Expanded(entry.FolderState == workspace.FolderOpen)
	}
	contextOpen := ui.Local(button, "Portrait context menu", func() bool { return false })
	if menu, ok := portrait.OpenContextMenu(c, button, contextOpen); ok {
		menu.Popup(func(menu *portrait.MenuBuilder) {
			if menu.Item(portrait.MenuItemSpec{Label: "Open", Icon: icon}).Clicked() {
				if folder {
					s.drillTo(w.Root, entry.Path)
				} else if entry.DocumentID != "" && a.Activate != nil {
					s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
					a.Activate(entry.DocumentID)
				} else if a.OpenPath != nil {
					s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
					a.OpenPath(entry.Path, -1)
				}
			}
			if entry.DocumentID != "" && menu.Item(portrait.MenuItemSpec{Label: "Close Document", Icon: portrait.IconX}).Clicked() && a.CloseDocument != nil {
				s.pendingActivation = nil
				s.documentCapsuleGroup = ""
				a.CloseDocument(entry.DocumentID)
			}
		})
	}
	if button.Clicked() {
		if folder {
			s.drillTo(w.Root, entry.Path)
			if entry.FolderState != workspace.FolderOpen {
				if rel, err := filepath.Rel(w.Root, entry.Path); err == nil && a.ToggleFolder != nil {
					a.ToggleFolder(filepath.ToSlash(rel))
				}
			}
		} else if entry.DocumentID != "" && a.Activate != nil && slices.ContainsFunc(w.Documents, func(doc workspace.DocumentInfo) bool {
			return doc.ID == entry.DocumentID
		}) {
			s.closeDrawer(drawerNavigation)
			s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
			a.Activate(entry.DocumentID)
		} else if a.OpenPath != nil {
			s.closeDrawer(drawerNavigation)
			s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
			a.OpenPath(entry.Path, -1)
		}
	}
	return button
}

func (s *Shell) drillAncestors(c *ui.Context, root, name, dir string) {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." {
		return
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	rootName := name
	if rootName == "" {
		rootName = filepath.Base(root)
	}
	ui.Column(c.Key("drill-ancestors")).FillWidth().Gap(1).Padding(0, 0, 4, 0).BorderWidth(0, 0, 1, 0).BorderColor(portrait.Colors.Line).Children(func() {
		ancestorButton := func(key, label, target string) {
			b := ui.ButtonBase(c.Key(key)).FillWidth().Height(portrait.Sizes.Compact).Padding(0, 8).Gap(4).Radius(portrait.Radii.S).AlignItems(ui.Center).Justify(ui.Start).Label("Go to " + label)
			if b.Hovered() {
				b.Background(portrait.Materials.GlassHover)
			}
			ink := portrait.Colors.Ink2
			if b.Hovered() {
				ink = portrait.Colors.Ink
			}
			b.Children(func() {
				portrait.Glyph(c, portrait.IconCaretLeft, portrait.Type.Meta.Size, ink).Shrink(0)
				portrait.Type.Meta.Apply(ui.Text(c, label)).TextColor(ink).SingleLine().TruncateMiddle().Ellipsis("…").MinWidth(0)
			})
			if b.Clicked() {
				s.drillTo(root, target)
			}
		}
		ancestorButton("anc-root", rootName, "")
		if len(parts) > 2 {
			parentRel := strings.Join(parts[:len(parts)-1], "/")
			parentPath := filepath.Join(root, filepath.FromSlash(parentRel))
			ancestorButton("anc-parent", "… / "+parts[len(parts)-2], parentPath)
		} else if len(parts) == 2 {
			ancestorButton("anc-parent", parts[0], filepath.Join(root, parts[0]))
		}
		current := parts[len(parts)-1]
		ui.Row(c.Key("anc-current")).FillWidth().Height(portrait.Sizes.Compact).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			portrait.Glyph(c, portrait.IconFolderOpen, portrait.Type.Small.Size, portrait.Colors.Ink).Shrink(0)
			portrait.Type.Meta.Apply(ui.Text(c, current)).FontWeight(600).TextColor(portrait.Colors.Ink).SingleLine().TruncateMiddle().Ellipsis("…").MinWidth(0)
		})
	})
}

func (s *Shell) files(c *ui.Context, m *Model, a *Actions, docked bool) {
	w := &m.Workspace
	if w.Kind == "folder" && (s.filterOpen || strings.TrimSpace(s.query) != "") {
		field := portrait.SearchField(c.Key("filter-field:"+w.Root), &s.query, portrait.SearchSpec{Label: "Filter files and headings", Placeholder: "Filter files and headings", ClearLabel: "Clear filter", Size: portrait.Sizes.Regular, OnClear: func() {
			delete(s.queries, w.Root)
			if a.Filter != nil {
				a.Filter("")
			}
		}})
		filter := field.Input().Bind(&s.filterReturn)
		if s.filterFocus {
			filter.Focus()
			s.filterFocus = false
		}
		if filter.Changed() && a.Filter != nil {
			s.queries[w.Root] = s.query
			a.Filter(s.query)
		}
		filter.OnTextKey(func(key ui.TextKey) bool {
			if key.Key != ui.KeyEscape {
				return false
			}
			s.filterOpen = false
			if key.Text() != "" {
				key.SetText("")
				delete(s.queries, w.Root)
				if a.Filter != nil {
					a.Filter("")
				}
			}
			return true
		})
	}
	dir := s.currentDir(w.Root)
	query := strings.TrimSpace(s.query)
	scrollKey := portrait.JoinKey(portrait.JoinKey("workspace:", w.Root), portrait.JoinKey(":", dir))
	if query != "" {
		scrollKey = portrait.JoinKey("filter:", w.Root)
	}
	scroll := s.scrollState(scrollKey)
	if query == "" && w.Kind == "folder" {
		visible := s.visibleNavIndices(w.Root, dir, m.Navigation.Entries)
		if dir != "" && len(visible) == 0 && len(m.Navigation.Entries) > 0 {
			hasDir := slices.ContainsFunc(m.Navigation.Entries, func(e workspace.NavEntry) bool { return e.Kind == "folder" && filepath.Clean(e.Path) == dir })
			if !hasDir {
				s.drillTo(w.Root, "")
				dir = ""
				scrollKey = portrait.JoinKey(portrait.JoinKey("workspace:", w.Root), ":")
				scroll = s.scrollState(scrollKey)
				visible = s.visibleNavIndices(w.Root, "", m.Navigation.Entries)
			}
		}
		if len(visible) > sidebarVirtualThreshold {
			if dir != "" {
				s.drillAncestors(c, w.Root, w.Name, dir)
			}
			entries := m.Navigation.Entries
			listState := s.listState(scrollKey)
			keyAt := func(i int) string { return entries[visible[i]].ID }
			list := ui.List(c.Key(portrait.BoxKey(scrollKey)), listState, len(visible)).
				Grow(1).MinHeight(collapsible).FillWidth().
				Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset).
				Role(ui.RoleTree).Label("Workspace files").TrackScroll(scroll).
				ItemKey(func(i int) any { return portrait.BoxKey(entries[visible[i]].ID) }).
				Rows(func(r ui.ListRow) {
					row := s.drawNavEntry(r.Context, w, a, entries[visible[r.Index]])
					s.bindVirtualRowNav(r.Context, scrollKey, listState, row, r.Index, len(visible), keyAt)
				})
			applyScrollEdgeMask(list, 180, scroll)
			if m.Navigation.Error != "" {
				portrait.Alert(c, portrait.Tones.Danger, m.Navigation.Error, "")
			} else if m.Navigation.Status == workspace.IndexScanning || m.Navigation.Status == workspace.IndexIndexing {
				sidebarNote(c, fmt.Sprintf("Indexing %d of %d files", m.Navigation.Indexed, m.Navigation.Total)).Role(ui.RoleStatus)
			}
			return
		}
		s.sidebarList(c, docked && !s.filterOpen, func() ui.Element {
			return applyScrollEdgeMask(ui.Scroll(c.Key(portrait.BoxKey(scrollKey))).MinHeight(collapsible).FillWidth().Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset).Role(ui.RoleTree).FocusGroup(ui.Vertical).Label("Workspace files").TrackScroll(scroll), 180, scroll).Children(func() {
				if dir != "" {
					s.drillAncestors(c, w.Root, w.Name, dir)
				}
				for _, idx := range visible {
					s.drawNavEntry(c, w, a, m.Navigation.Entries[idx])
				}
				if m.Navigation.Error != "" {
					portrait.Alert(c, portrait.Tones.Danger, m.Navigation.Error, "")
				} else if m.Navigation.Status == workspace.IndexScanning || m.Navigation.Status == workspace.IndexIndexing {
					sidebarNote(c, fmt.Sprintf("Indexing %d of %d files", m.Navigation.Indexed, m.Navigation.Total)).Role(ui.RoleStatus)
				} else if len(visible) == 0 {
					sidebarNote(c, "No Markdown files")
				}
			})
		})
		return
	}
	applyScrollEdgeMask(ui.Scroll(c.Key(scrollKey)).Grow(1).MinHeight(collapsible).FillWidth().Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset).Role(ui.RoleTree).FocusGroup(ui.Vertical).Label("Workspace files").TrackScroll(scroll), 180, scroll).Children(func() {
		if query != "" {
			if query != m.Search.Query {
				return
			}
			for _, hit := range m.Search.Hits {
				if navRow(c, navItem{key: hit.Path, title: hit.Name, detail: hit.Excerpt, excerpt: hit.Excerpt, selected: hit.DocumentID != "" && hit.DocumentID == w.ActiveID, icon: portrait.IconFileText, echo: true}).Clicked() && a.OpenPath != nil {
					s.closeDrawer(drawerNavigation)
					s.recordActivation(fromFiles, hit.DocumentID, hit.Path)
					a.OpenPath(hit.Path, -1)
				}
				for _, heading := range hit.Headings {
					if navRow(c, navItem{key: fmt.Sprintf("%s-%d", hit.Path, heading.Offset), title: heading.Text, icon: portrait.IconHash}).Clicked() && a.OpenPath != nil {
						s.closeDrawer(drawerNavigation)
						s.recordActivation(fromFiles, hit.DocumentID, hit.Path)
						a.OpenPath(hit.Path, heading.Offset)
					}
				}
			}
			if len(m.Search.Hits) == 0 {
				sidebarNote(c, "No matching files or headings")
			}
			return
		}
		sidebarNote(c, "Open a folder to browse its Markdown files here.")
		if portrait.ButtonWith(c, "Open Folder…", "Open a folder", portrait.ButtonSpec{Look: portrait.ActionSecondary, Leading: portrait.IconFolderPlus}).Margin(2, 8).Clicked() && a.OpenFolder != nil {
			a.OpenFolder()
		}
	})
}

func (s *Shell) sidebarFooter(c *ui.Context, m Model, a Actions) {
	w := m.Workspace
	ui.Column(c).FillWidth().Shrink(0).Gap(4).Padding(6, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(portrait.Colors.Line).Children(func() {
		ui.Row(c).FillWidth().Height(portrait.Sizes.Regular).Gap(2).AlignItems(ui.Center).Children(func() {
			if len(w.Workspaces) > 1 {
				ui.Row(c).Role(ui.RoleTabList).Label("Workspaces").Gap(2).AlignItems(ui.Center).MinWidth(0).Shrink(1).Clip().Children(func() {
					for _, root := range w.Workspaces {
						selected := root.Root == w.Root
						dot := portrait.Tooltip(c, ui.ButtonBase(c.Key(portrait.BoxKey(portrait.JoinKey("space:", root.ID)))).Role(ui.RoleTab).Label(portrait.JoinKey("Show ", root.Name)), root.Root).Size(portrait.Sizes.Compact, portrait.Sizes.Compact).Radius(portrait.Radii.S).AlignItems(ui.Center).Justify(ui.Center).AccessSelected(selected).Shrink(0)
						portrait.Press(dot, portrait.Quiet)
						if selected && !dot.Pressed() {
							portrait.Materials.GlassCapsule.Apply(dot)
						}
						dot.Children(func() {
							mark := spaceNamed(m, root.Root).Swatch(ui.Box(c).Size(portrait.Type.Meta.Size, portrait.Type.Meta.Size).Radius(portrait.Radii.XS).AccessHidden(true))
							if !selected {
								mark.Opacity(0.72)
							}
						})
						if dot.Clicked() && !selected && a.ActivateWorkspace != nil {
							a.ActivateWorkspace(root.ID)
						}
					}
				})
			}
			ui.Row(c).Grow(1)
			if portrait.QuietIconButton(c, portrait.IconGear, "Settings").KeepFocus().Bind(&s.sidebarSettings).Clicked() {
				s.OpenSettings("")
			}
			if portrait.QuietIconButton(c, portrait.IconPlus, "New document").Clicked() && a.NewDocument != nil {
				a.NewDocument()
			}
		})
	})
}

func spaceNamed(m Model, root string) portrait.Space {
	return portrait.ResolveSpace(root, m.Spaces[root])
}

func sidebarNote(c *ui.Context, text string) ui.Element {
	return portrait.Type.UI.Apply(ui.Text(c, text)).TextColor(portrait.Colors.Ink2).Padding(6, 8).Wrap()
}

func (s *Shell) scrollState(key string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	if s.scrolls[key] == nil {
		s.scrolls[key] = &ui.ScrollState{}
	}
	return s.scrolls[key]
}

func (s *Shell) listState(key string) *ui.ListState {
	if s.lists == nil {
		s.lists = map[string]*ui.ListState{}
	}
	if s.lists[key] == nil {
		s.lists[key] = &ui.ListState{}
	}
	return s.lists[key]
}

func (s *Shell) DocumentsScrollY() float32 {
	return s.scrollState("documents").Y
}

func (s *Shell) DocumentsSplit() float32 {
	return s.docsSplit
}

type navItem struct {
	key, title, detail, trailing, excerpt string
	trailingColor                         ui.Color
	chevron                               bool
	selected                              bool
	icon                                  portrait.Icon
	group                                 string
	weight                                int
	ink                                   ui.Color
	role                                  ui.Role
	current                               ui.Current
	echo                                  bool
}

func navRow(c *ui.Context, item navItem) ui.Element {
	role := item.role
	if role == 0 {
		role = ui.RoleTreeItem
	}
	row := ui.ButtonBase(c.Key(portrait.BoxKey(item.key))).FillWidth().Role(role).Label(item.title).Description(item.detail).AccessSelected(item.selected).MinHeight(portrait.Sizes.Regular).Padding(4, 8).Radius(portrait.Radii.M).AlignItems(ui.Center)
	if item.current != ui.CurrentNone {
		row.Current(item.current)
	}
	if item.selected {
		portrait.ClearHover(row)
	} else {
		portrait.RowHover(row, row.Hovered())
		if item.group != "" {
			row.ZIndex(1)
		}
	}
	ink := item.ink
	if ink == (ui.Color{}) {
		ink = portrait.Colors.Ink2
	}
	if item.selected || row.Hovered() {
		ink = portrait.Colors.Ink
	}
	weight := item.weight
	if weight == 0 && item.selected {
		weight = 500
	}
	iconColor := portrait.Colors.Ink3
	if item.icon == portrait.IconFolder {
		iconColor = portrait.Colors.Ink2
	}
	if item.selected && !item.echo {
		iconColor = portrait.Colors.Accent
	}
	row.Children(func() {
		if item.echo {
			portrait.RowWash(c, row, item.selected, "")
		} else {
			portrait.RowCapsule(c, row, item.selected, item.group)
		}
		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).ZIndex(1).Children(func() {
			portrait.Glyph(c, item.icon, portrait.Type.Small.Size, iconColor).Shrink(0)
			ui.Column(c).MinWidth(0).Grow(1).AlignItems(ui.Start).Children(func() {
				navTitle(c, item.title, ink, weight, item.icon == portrait.IconFileText)
				if item.excerpt != "" {
					portrait.Type.Meta.Apply(ui.Text(c, item.excerpt)).MaxLines(2).Ellipsis("…").TextColor(portrait.Colors.Ink2)
				}
			})
			if item.trailing != "" {
				if item.trailingColor != (ui.Color{}) {
					ui.Box(c).Shrink(0).Background(portrait.Colors.Paper).Radius(portrait.Radii.XS).Padding(0, portrait.Form.HelpGap).Children(func() {
						portrait.Type.Meta.Apply(ui.Text(c, item.trailing)).TextColor(item.trailingColor).FontFeatures("tnum").AccessHidden(true)
					})
				} else {
					portrait.Type.Meta.Apply(ui.Text(c, item.trailing)).TextColor(portrait.Colors.Ink2).FontFeatures("tnum").Shrink(0).AccessHidden(true)
				}
			}
			if item.chevron {
				portrait.Glyph(c, portrait.IconCaretRight, portrait.IconSizes.XS, portrait.Colors.Ink3).Shrink(0)
			}
		})
	})
	focusReveal := ui.Local(row, "navigation focus reveal", func() bool { return false })
	if row.FocusVisible() && c.KeyboardInput() && !*focusReveal {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		*focusReveal = true
	} else if !row.FocusVisible() {
		*focusReveal = false
	}
	return row
}

func hasSuffixFold(s, suffix string) bool {
	if len(s) <= len(suffix) {
		return false
	}
	return strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

func navTitle(c *ui.Context, title string, ink ui.Color, weight int, file bool) {
	stem, suffix := title, ""
	if file {
		switch {
		case hasSuffixFold(title, ".markdown"):
			stem, suffix = title[:len(title)-9], title[len(title)-9:]
		case hasSuffixFold(title, ".md"):
			stem, suffix = title[:len(title)-3], title[len(title)-3:]
		}
	}
	text := portrait.Type.Meta.Apply(ui.Text(c, stem)).SingleLine().TruncateMiddle().MinWidth(0).Ellipsis("…").TextColor(ink)
	if weight != 0 {
		text.FontWeight(weight)
	}
	if suffix == "" {
		return
	}
	text.Children(func() {
		portrait.Type.Meta.Apply(ui.Text(c, suffix)).TextColor(portrait.Colors.Ink2)
	})
}
