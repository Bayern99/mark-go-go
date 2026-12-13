package nativeui

import (
	"slices"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type Model struct {
	ReturnToGenUI     bool
	DocumentScrollY   float32
	DocumentOffset    int
	HasDocumentOffset bool
	Crumbs            []workspace.Crumb
	Workspace         workspace.WorkspaceSnapshot
	Navigation        workspace.NavSnapshot
	Sections          []workspace.Section
	Recents           []workspace.RecentWorkspace
	Search            workspace.NavSearchResult
	Feynman, Git      bool
	GenUI             bool
	Message           string
	Spaces            map[string]string
	Appearance        portrait.Appearance
	Preferences       map[string]string
	PreferenceFile    string
	PandocStatus      string
	PandocDetail      string
}

type Actions struct {
	Drop                                                       func([]string)
	RevealPath                                                 func(string)
	Activate, CloseDocument, ActivateWorkspace, CloseWorkspace func(string)
	OpenRecent, ToggleFolder, Filter, SetMode, SetSpace        func(string)
	OpenPath                                                   func(path string, offset int)
	Reveal                                                     func(int)
	NewDocument, OpenFolder                                    func()
	ShowHome, Resume                                           func()
	Save, SaveAs, Rename, Move, Revert                         func(string)
	ExportMarkdown                                             func(formatID string)
	RefreshPandoc                                              func()
	OpenFiles, Find, Undo                                      func()
	CommandFocus                                               func() *ui.Handle
	SetFeynman, SetGit, SetGenUI                               func(bool)
	SetAppearance                                              func(portrait.Appearance)
	SetPreference                                              func(key, value string)
	ResetPreferences                                           func(keys ...string)
	ResetPreferencePrefixes                                    func(prefixes ...string)
	RevealPreferences                                          func()
	SaveConflict, RevertConflict                               func(string)
}

type Slots struct {
	Document, GenUI, Research, Checkpoints, Review func(*ui.Context)
	Settings                                       []SettingsPage
	PluginReadiness                                map[string]func() (readiness.Readiness, bool)
}

type activationSource uint8

const (
	fromFiles activationSource = iota
	fromDocuments
	fromCommand
	fromCycle
)

type activationIntent struct {
	source           activationSource
	documentID, path string
}

func (a *activationIntent) revealsTabs() bool {
	return a != nil && a.source != fromFiles
}

func (a *activationIntent) matches(w workspace.WorkspaceSnapshot) bool {
	if a == nil {
		return false
	}
	if a.documentID != "" {
		return a.documentID == w.ActiveID
	}
	return a.path != "" && activeDocument(w).Path == a.path
}

type drawerKind uint8

const (
	drawerClosed drawerKind = iota
	drawerNavigation
	drawerResearch
)

func (s *Shell) showDrawer(next drawerKind) { s.openDrawer = next }

func (s *Shell) closeDrawer(current drawerKind) {
	if s.openDrawer == current {
		s.showDrawer(drawerClosed)
	}
}

type Shell struct {
	Plates   *plates.Store
	WindowID string

	artRequest      workspaceArtRequest
	artLoad         *plates.WorkspaceLoad
	openingEnabled  bool
	openingPlate    *ui.Bitmap
	sidebarArtwork  bool
	sidebarRelief   *ui.Bitmap
	sidebarArtList  ui.Handle
	workspaceSearch ui.Handle

	ready, outline, navFocus                bool
	openDrawer                              drawerKind
	hideSidebar                             bool
	researchRequested                       bool
	researchPreference                      string
	filterOpen, filterFocus                 bool
	focusedTab, dark                        bool
	checkpoints                             bool
	settingsOpen, workspaceMenu             bool
	windowPage                              workspace.WindowPage
	homeFocus, homeCover                    bool
	settingsResetKeys                       portrait.KeyTrigger
	settingsVisible, settingsEntering       bool
	settingsReturnFocus                     *ui.Handle
	settingsReturnDocument                  string
	settingsSearchFocus                     ui.Handle
	sidebarSettings, welcomeSettings        ui.Handle
	settingsTab, settingsQuery              string
	settingsPluginRow                       string
	settingsSectionFocus                    bool
	settingsMatchedQuery                    string
	settingsMatchedPages                    []string
	settingsSubmitQuery                     string
	settingsFocus, settingsEditing          bool
	settingsResetOpen                       bool
	settingsResetID                         string
	settingsReset, settingsResults          ui.Handle
	settingsNav                             map[string]*ui.Handle
	command                                 commandBar
	commandShortcut                         bool
	workspaceID, activeID, query, tabFocus  string
	tabScroll                               string
	pendingActivation                       *activationIntent
	documentCapsuleGroup                    string
	filterReturn                            ui.Handle
	history                                 []string
	leftWidth, rightWidth, docsSplit        float32
	leftToggle, rightToggle                 ui.Handle
	leftKeys, rightKeys, checkpointsKeys    portrait.KeyTrigger
	queries                                 map[string]string
	drills                                  map[string]string
	scrolls                                 map[string]*ui.ScrollState
	lists                                   map[string]*ui.ListState
	virtualFocus                            map[string]string
	navCache                                navEntriesCache
	tabCacheDocs                            []tabDocKey
	tabCacheLabels                          map[string]string
	spaceMetaRoot                           string
	spaceMetaTotal                          int
	spaceMetaText                           string
	thumbStore                              *plates.Store
	thumbDark, thumbDrawn                   bool
	drawModel                               Model
	drawActions                             Actions
	openCheckpoints                         map[string]bool
	selectedOutline                         map[string]int
	sidebarDocked, researchDocked           bool
	sidebarShown, sidebarEdge               float32
	sidebarInstant, wideReady, lastWide     bool
	splitter                                splitPhase
	researchMotion                          bool
	plate                                   plateState
	plateStore                              *plates.Store
	plateAwaiting                           bool
	platePainted, plateReleased, shownPlate *ui.Bitmap
	workspaceCoverEnabled                   bool
	workspaceCover                          *ui.Bitmap
	workspaceThumbLimit                     ui.Point
	homeEntryKeyboard                       bool
	homeEntryPhase                          entryPhase
	homeEntryOpacity                        float32
	homeEntrySpace                          portrait.Space
	homeEntryDark                           bool
	homeEntryPlate                          *ui.Bitmap

	spaceKeyboard                     bool
	spaceKeys                         portrait.KeyTrigger
	sceneryPhase                      sceneryPhase
	sceneryShownDark, sceneryFromDark bool
	sceneryOpacity                    float32
	sceneryShown, sceneryFrom         portrait.Space
	sceneryFromColors                 portrait.Scenery
	sceneryFromPlate                  *ui.Bitmap
}

type welcomePlateResult struct {
	key plates.Key
	ok  bool
}

type sceneryFadeKey struct{}

const (
	sidebarDocksAt  = 641
	researchDocksAt = 1180
)

func (s *Shell) Draw(c *ui.Context, m Model, a Actions, slots Slots) {
	s.splitter = splitIdle
	s.thumbDrawn = false
	s.drawModel = m
	s.drawActions = a
	s.syncResearchPreference(m.Preferences[researchHiddenPreference])
	defer func() {
		s.drawModel = Model{}
		s.drawActions = Actions{}
		if !s.thumbDrawn && s.thumbStore != nil {
			s.thumbStore.CancelThumbnails(s.WindowID)
			s.thumbStore = nil
		}
	}()
	if !s.ready {
		if s.WindowID == "" {
			s.WindowID = "shell"
		}
		s.queries = map[string]string{}
		s.drills = map[string]string{}
		s.openCheckpoints = map[string]bool{}
		s.selectedOutline = map[string]int{}
		if s.leftWidth == 0 {
			s.leftWidth = portrait.Shell.SidebarWidth
		}
		if s.rightWidth == 0 {
			s.rightWidth = portrait.Shell.ResearchWidth
		}
		s.ready = true
	}
	if m.Workspace.HomePresentationPending {
		s.holdHomeWorkspaceEntry()
	}
	if s.windowPage != m.Workspace.Page {
		s.windowPage = m.Workspace.Page
		if s.windowPage == workspace.WindowPageHome {
			s.homeFocus = true
			s.showDrawer(drawerClosed)
			s.workspaceMenu, s.checkpoints = false, false
			s.closeSettings()
			s.settingsReturnFocus = nil
			if s.command.visible() {
				s.closeCommand(a)
			}
		}
	}
	workspaceChanged := s.workspaceID != m.Workspace.Root
	if workspaceChanged {
		s.workspaceID, s.query = m.Workspace.Root, s.queries[m.Workspace.Root]
		if s.command.visible() {
			s.closeCommand(a)
		}
		s.filterOpen = s.query != ""
		if !s.pendingActivation.revealsTabs() {
			s.pendingActivation = nil
		}
		s.documentCapsuleGroup = ""
	}
	if s.activeID != m.Workspace.ActiveID {
		intent := s.pendingActivation
		matches := intent.matches(m.Workspace)
		s.documentCapsuleGroup = ""
		if matches && intent.source == fromDocuments && !c.KeyboardInput() {
			s.documentCapsuleGroup = "documents"
		}
		s.pendingActivation = nil
		if s.activeID != "" {
			s.openCheckpoints[s.activeID] = s.checkpoints
		}
		previous := s.activeID
		s.activeID = m.Workspace.ActiveID
		if previous == "" || matches && intent.revealsTabs() {
			s.tabScroll = s.activeID
		}
		s.closeDrawer(drawerNavigation)
		s.checkpoints = s.openCheckpoints[s.activeID]
	}
	s.history = slices.DeleteFunc(s.history, func(id string) bool {
		return !slices.ContainsFunc(m.Workspace.Documents, func(d workspace.DocumentInfo) bool { return d.ID == id })
	})
	if s.activeID != "" && (len(s.history) == 0 || s.history[0] != s.activeID) {
		s.history = append([]string{s.activeID}, slices.DeleteFunc(s.history, func(id string) bool { return id == s.activeID })...)
	}
	width, height := c.Size()
	if width >= sidebarDocksAt && s.openDrawer == drawerNavigation || width >= researchDocksAt && s.openDrawer == drawerResearch {
		s.showDrawer(drawerClosed)
		c.DisableAnimations()
	}
	if width < researchDocksAt || !m.Feynman || s.settingsOpen || m.Workspace.Page == workspace.WindowPageHome {
		s.researchMotion = false
	}
	if !m.Git {
		s.checkpoints = false
	}
	doc := activeDocument(m.Workspace)
	if s.plateStore != nil && s.plateStore != s.Plates {
		s.releasePlates()
	}
	if c.Shortcut(ui.Ctrl, ui.KeyTab) || c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab) {
		if len(s.history) > 1 && a.Activate != nil {
			id := s.history[1]
			s.recordActivation(fromCycle, id, "")
			a.Activate(id)
		}
	}
	if !s.settingsOpen && m.Workspace.Page == workspace.WindowPageWorkspace && c.Shortcut(ui.Cmd, ui.KeyE) && doc.ID != "" && a.SetMode != nil {
		if doc.ViewMode == "markdown" {
			a.SetMode("preview")
		} else {
			a.SetMode("markdown")
		}
	}
	if s.canToggleResearch(m.Feynman, m.Workspace.Page) && c.Shortcut(ui.Cmd|ui.Alt, ui.Key0) {
		s.toggleResearch(width, a)
		s.leftKeys.Flip()
		s.rightKeys.Flip()
	}
	if !s.settingsOpen && c.Shortcut(ui.Cmd, ui.Key0) {
		s.toggleSidebar(width)
		s.sidebarInstant = true
		if width >= sidebarDocksAt {
			s.persistSidebar(a)
		}
		s.leftKeys.Flip()
		s.rightKeys.Flip()
	}
	if s.commandShortcut || c.Shortcut(ui.Cmd, ui.KeyK) || c.Shortcut(ui.Cmd, ui.KeyT) {
		s.commandShortcut = false
		s.toggleCommand(a)
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		if s.settingsOpen {
			s.closeSettings()
		} else {
			s.OpenSettings("")
		}
	}

	returning := s.settingsVisible && !s.settingsOpen
	s.settingsEntering = !s.settingsVisible && s.settingsOpen
	if s.settingsEntering {
		c.Invalidate()
		s.captureSettingsFocus(c, a)
		s.workspaceMenu = false
		if s.shownPlate != nil || s.sceneryFromPlate != nil {
			s.clearSceneryFade()
		}
		s.shownPlate = nil
		s.plateAwaiting = false
	}
	if returning {
		c.Invalidate()
		s.sidebarInstant = true
		if s.settingsReturnFocus != nil && s.activeID == s.settingsReturnDocument {
			s.settingsReturnFocus.Focus(c)
		} else if s.windowPage == workspace.WindowPageHome {
			s.homeFocus = true
		}
		s.settingsReturnFocus = nil
	}
	s.settingsVisible = s.settingsOpen
	wide := width >= sidebarDocksAt
	if s.wideReady && wide != s.lastWide {
		s.sidebarInstant = true
	}
	s.wideReady, s.lastWide = true, wide
	research := m.Feynman && m.Workspace.Page != workspace.WindowPageHome && s.researchRequested
	if research && width < researchDocksAt && s.openDrawer != drawerNavigation {
		s.showDrawer(drawerResearch)
	} else {
		s.closeDrawer(drawerResearch)
	}
	sidebarDocked, researchDocked := wide && !s.hideSidebar, research && width >= researchDocksAt
	if researchDocked != s.researchDocked {
		c.Invalidate()
	}
	s.sidebarDocked, s.researchDocked = sidebarDocked, researchDocked
	systemDark := c.Theme().Dark
	s.dark = m.Appearance.IsDark(systemDark)
	s.workspaceCoverEnabled = s.wantsWorkspaceCover(c, m, doc)
	s.workspaceCover = nil
	if !s.workspaceCoverEnabled || s.artRequest.store != s.Plates || s.artRequest.space != spaceOf(m).Name || s.artRequest.dark != s.dark {
		s.workspaceThumbLimit = ui.Point{}
	}
	if m.Workspace.Page == workspace.WindowPageWorkspace {
		s.prepareHomeWorkspaceEntry(c, m)
	} else if s.homeEntryPlate != nil {
		if m.Workspace.Page == workspace.WindowPageHome {
			s.clearHomeWorkspaceEntry()
		} else {
			s.releasePlates()
		}
	} else if s.homeEntryPhase != entryIdle {
		s.clearHomeWorkspaceEntry()
	}
	portrait.Use(spaceOf(m), s.dark)
	t := portrait.ThemePtr()
	translucent := c.Vibrancy() && !portrait.Opaque(c) && s.dark == systemDark
	if translucent {
		c.Root().Background(ui.Transparent)
	}
	root := themed(c, t).Fill()
	if paths := root.DroppedFiles(); len(paths) > 0 && a.Drop != nil {
		a.Drop(slices.Clone(paths))
	}
	var coverPlate *ui.Bitmap
	showCover := false
	s.plateAwaiting = false
	switch {
	case m.Workspace.Page == workspace.WindowPageHome && !s.settingsVisible && m.Message == "" && m.Workspace.RestoreError == "":
		coverPlate = s.welcomePlate(c, m, width, height)
		showCover = coverPlate != nil || s.plateAwaiting
	case s.workspaceCoverEnabled:
		if s.workspaceThumbLimit.X == 0 {
			s.workspaceCover = s.loadFullPlate(c, spaceOf(m))
		}
	case m.Workspace.Page == workspace.WindowPageHome && s.settingsVisible:
		if s.plateStore != nil {
			s.plateStore.SetWindowActive(s.WindowID)
		}
	case s.homeEntryPhase == entryIdle:
		s.releasePlates()
	}
	if showCover && !s.homeCover && !returning {
		s.homeFocus = true
	}
	s.homeCover = showCover
	if m.Workspace.Page != workspace.WindowPageHome && s.homeEntryPhase == entryIdle {
		s.shownPlate, s.sceneryFromPlate = nil, nil
	}
	s.syncWorkspaceArt(c, m, doc)
	root.Children(func() {
		scenery := ui.Column(c).Fill().TextColor(portrait.Colors.Ink).Font(portrait.FontSans)
		if s.settingsOpen && (scenery.Shortcut(0, ui.KeyEscape) || c.Shortcut(0, ui.KeyEscape)) {
			if s.settingsQuery != "" {
				s.settingsQuery, s.settingsSubmitQuery = "", ""
			} else {
				s.closeSettings()
			}
		}
		scenery.Children(func() {
			if showCover {
				space := spaceOf(m)
				if coverPlate == nil {
					s.shownPlate = nil
					s.clearSceneryFade()
				} else {
					space.Paint(scenery, false)
				}
				s.syncScenery(c, space, coverPlate)
				s.stepSceneryFade(scenery)
				s.syncWindowActivePlates(space, coverPlate)
				s.welcomeStage(c, m, a, coverPlate, width, height)
				return
			}
			s.syncScenery(c, spaceOf(m), nil)
			s.stepSceneryFade(scenery)
			homeEntryOpacity := s.stepHomeWorkspaceEntry(scenery)
			if !s.settingsVisible {
				s.syncWindowActivePlates(spaceOf(m), s.workspaceCover)
			}
			s.paintScenery(c, scenery, translucent)
			s.drawHomeWorkspaceEntry(c, homeEntryOpacity)
			if s.settingsVisible {
				s.settings(c, width, m, a, slots)
				return
			}
			if m.Workspace.Page == workspace.WindowPageHome {
				themed(c, t).Fill().Padding(portrait.Shell.PageInset).Children(func() {
					paperPage(c).Role(ui.RoleMain).Label("Document").Children(func() {
						if m.Message != "" || m.Workspace.RestoreError != "" {
							ui.Column(c).FillWidth().Padding(portrait.Shell.PageInset, portrait.Shell.PageInset, 0, portrait.Shell.PageInset).Gap(portrait.Shell.PageInset).Children(func() {
								if m.Message != "" {
									portrait.Alert(c, portrait.Tones.Danger, m.Message, "")
								}
								if m.Workspace.RestoreError != "" {
									portrait.Alert(c, portrait.Tones.Danger, m.Workspace.RestoreError, "")
								}
							})
						}
						s.welcome(c, m, a)
					})
				})
				return
			}
			s.workspacePanes(c, scenery, width, doc, slots)
		})
		if !s.settingsVisible {
			s.drawer(c, true, width, height, m, a, slots, returning)
			s.drawer(c, false, width, height, m, a, slots, returning)
		}
		s.commandBar(c, width, height, m, a, slots)
		if s.settingsVisible != s.settingsOpen {
			c.Invalidate()
		}
		portrait.Toasts(c)
	})
}

func (s *Shell) OpenSettings(tab string) {
	if tab == "tools" {
		tab = "mcp"
	}
	if tab == "" {
		tab = s.settingsTab
		if tab == "" || tab == "tools" {
			tab = "general"
		}
	}
	s.selectSettingsPage(tab)
	s.settingsOpen = true
}

func (s *Shell) closeSettings() {
	s.settingsOpen, s.settingsResetOpen = false, false
	s.settingsEditing, s.settingsFocus = false, false
}

func (s *Shell) captureSettingsFocus(c *ui.Context, a Actions) {
	s.settingsReturnDocument = s.activeID
	handles := []*ui.Handle{&s.sidebarSettings, &s.welcomeSettings, &s.command.trigger, &s.filterReturn, &s.rightToggle, &s.leftToggle}
	if a.CommandFocus != nil {
		handles = append(handles, a.CommandFocus())
	}
	for _, handle := range handles {
		if handle != nil && handle.Focused(c) {
			s.settingsReturnFocus = handle
			return
		}
	}
	if a.CommandFocus != nil && s.windowPage != workspace.WindowPageHome {
		if handle := a.CommandFocus(); handle != nil && s.activeID != "" {
			s.settingsReturnFocus = handle
		}
	}
}

func (s *Shell) selectSettingsPage(route string) {
	s.settingsTab, s.settingsQuery = route, ""
	s.settingsPluginRow = ""
	s.settingsSectionFocus = true
}

func (s *Shell) drillTo(root, dir string) {
	if s.drills == nil {
		s.drills = map[string]string{}
	}
	if root == "" || dir == "" || dir == root {
		delete(s.drills, root)
		return
	}
	s.drills[root] = dir
}

func themed(c *ui.Context, t *ui.Theme) ui.Element {
	return ui.Themed(c, t).Background(portrait.Clear)
}

func (s *Shell) appearanceThumbnails(c *ui.Context) *plates.Store {
	store := s.Plates
	if store == nil {
		return nil
	}
	s.thumbDrawn = true
	if s.thumbStore == store && s.thumbDark == s.dark {
		return store
	}
	if s.thumbStore != nil && s.thumbStore != store {
		s.thumbStore.CancelThumbnails(s.WindowID)
	}
	s.thumbStore, s.thumbDark = store, s.dark
	store.PrefetchThumbnails(s.WindowID, s.dark, c.Services().Invalidate)
	return store
}

func spaceOf(m Model) portrait.Space { return spaceNamed(m, m.Workspace.Root) }

func (s *Shell) noteSpaceTrigger(c *ui.Context, keyboard bool) {
	if keyboard || c.KeyboardInput() {
		s.spaceKeyboard = true
		s.spaceKeys.Flip()
		return
	}
	s.spaceKeyboard = false
	s.spaceKeys = portrait.KeyTrigger{}
}

func (s *Shell) syncScenery(c *ui.Context, space portrait.Space, plate *ui.Bitmap) {
	if s.sceneryPhase == sceneryUnset {
		s.sceneryPhase = sceneryStill
		s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
		return
	}
	if space == s.sceneryShown && s.dark == s.sceneryShownDark {
		if plate != nil {
			s.shownPlate = plate
		}
		return
	}
	keyboard := s.spaceKeyboard
	s.spaceKeyboard = false
	if s.spaceKeys.Live(c) || s.leftKeys.Live(c) || s.rightKeys.Live(c) {
		keyboard = true
	}
	if !portrait.Animates(c, keyboard) || s.dark != s.sceneryShownDark || s.plateAwaiting {
		s.clearSceneryFade()
		s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
		return
	}
	if !s.sceneryPhase.active() {
		s.sceneryFrom, s.sceneryFromDark, s.sceneryFromPlate = s.sceneryShown, s.sceneryShownDark, s.shownPlate
		s.sceneryFromColors = s.sceneryShown.Scenery()
	} else if plate == nil && s.shownPlate == nil && s.sceneryFromPlate == nil {
		s.sceneryFromColors = s.sceneryColors()
		s.sceneryPhase = sceneryFadeStart
	}
	s.sceneryPhase = s.sceneryPhase.beginFade()
	s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
}

func (s *Shell) stepSceneryFade(host ui.Element) {
	if !s.sceneryPhase.active() {
		s.sceneryOpacity = 0
		return
	}
	if s.sceneryPhase == sceneryFadeStart {
		host.Jump(sceneryFadeKey{}, 1)
		s.sceneryPhase = s.sceneryPhase.step()
	}
	opacity := host.AnimateTo(sceneryFadeKey{}, 0, ui.Animation{
		Duration: portrait.Motion.Scenery,
		Ease:     portrait.Motion.EaseOut.Easing(),
	})
	if opacity <= 0 {
		s.clearSceneryFade()
		return
	}
	s.sceneryOpacity = opacity
}

func (s *Shell) sceneryColors() portrait.Scenery {
	return s.sceneryFromColors.Mix(s.sceneryShown.Scenery(), 1-s.sceneryOpacity)
}

func (s *Shell) paintScenery(c *ui.Context, host ui.Element, translucent bool) {
	if s.sceneryOpacity > 0 && s.sceneryFromPlate == nil {
		s.sceneryColors().Paint(host, translucent)
		return
	}
	s.sceneryShown.Paint(host, translucent)
	if s.sceneryOpacity > 0 {
		veil := ui.Box(c.Key("scenery-fade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
		s.sceneryFrom.Paint(veil, false).Opacity(s.sceneryOpacity)
	}
}

func (s *Shell) clearSceneryFade() {
	s.sceneryPhase = s.sceneryPhase.clear()
	s.sceneryOpacity = 0
	s.sceneryFrom = portrait.Space{}
	s.sceneryFromDark = false
	s.sceneryFromColors = portrait.Scenery{}
	s.sceneryFromPlate = nil
}

func clamp(value, low, high float32) float32 { return max(low, min(value, high)) }

func activeDocument(w workspace.WorkspaceSnapshot) workspace.DocumentInfo {
	for _, d := range w.Documents {
		if d.ID == w.ActiveID {
			return d
		}
	}
	return workspace.DocumentInfo{}
}

func (s *Shell) persistSidebar(a Actions) {
	value := ""
	if s.hideSidebar {
		value = "on"
	}
	setPreference(a, sidebarHiddenPreference, value)
}

func (s *Shell) syncResearchPreference(value string) {
	if s.researchPreference != value {
		s.researchPreference = value
		s.researchRequested = researchPanelRequested(value)
	}
}

func (s *Shell) setResearchRequested(a Actions, show bool) {
	s.researchRequested = show
	value := "on"
	if show {
		value = "off"
	}
	setPreference(a, researchHiddenPreference, value)
}

func (s *Shell) canToggleResearch(pluginEnabled bool, page workspace.WindowPage) bool {
	return pluginEnabled && page != workspace.WindowPageHome && !s.settingsOpen
}

func (s *Shell) toggleResearch(width float32, a Actions) {
	s.researchMotion = false
	show := !s.researchRequested || width < researchDocksAt && s.openDrawer == drawerNavigation
	s.setResearchRequested(a, show)
	if width < researchDocksAt {
		if show {
			s.showDrawer(drawerResearch)
		} else {
			s.showDrawer(drawerClosed)
		}
	}
}

func (s *Shell) toggleSidebar(width float32) {
	if width < sidebarDocksAt {
		if s.openDrawer == drawerNavigation {
			s.showDrawer(drawerClosed)
		} else {
			s.showDrawer(drawerNavigation)
		}
	} else {
		s.hideSidebar = !s.hideSidebar
	}
}

func (s *Shell) drawer(c *ui.Context, left bool, width, height float32, m Model, a Actions, slots Slots, returning bool) {
	kind, anchor, name, keys := drawerResearch, &s.rightToggle, "Research", &s.rightKeys
	if left {
		kind, anchor, name, keys = drawerNavigation, &s.leftToggle, "Navigation", &s.leftKeys
	}
	keyboard := keys.Live(c) || returning
	if s.openDrawer != kind {
		return
	}
	open := true
	slide, origin := portrait.Overlays.DrawerRight, float32(1)
	if left {
		slide, origin = portrait.Overlays.DrawerLeft, 0
	}
	edge := portrait.Shell.DrawerEdge
	w := min(width-3*edge, s.rightWidth)
	if left {
		w = min(width-3*edge, s.leftWidth)
	}
	tall := max(10*edge, height-2*edge)
	panel := portrait.DialogShell(c, name+" drawer", &open, portrait.DialogSpec{
		Label: name, Width: w, Height: tall, Margin: edge, Top: edge, Radius: portrait.Radii.XL,
		PlainScrim: true, Drawer: true, DrawerRight: !left, DrawerMotion: slide, Keyboard: keyboard, OriginX: origin,
	}, func() {
		ui.Row(c).Padding(edge, portrait.Form.PadX, portrait.Form.PopoverGap, portrait.Form.PadX+portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
			if left {
				portrait.PanelTitle(c, name).Grow(1)
			} else {
				ui.Row(c).Grow(1)
			}
			close := portrait.ButtonWith(c, "", "Close "+name, portrait.ButtonSpec{Look: portrait.Quiet, Leading: portrait.IconX, NoTooltip: true})
			close.AutoFocus()
			if close.Clicked() {
				open = false
				anchor.Focus(c)
			}
		})
		if c.Shortcut(ui.Cmd, ui.KeyComma) {
			s.OpenSettings("")
		}
		if m.Feynman && c.Shortcut(ui.Cmd|ui.Alt, ui.Key0) {
			s.leftKeys.Flip()
			s.rightKeys.Flip()
			if left {
				s.toggleResearch(width, a)
			} else {
				open = false
				anchor.Focus(c)
			}
		}
		if left {
			s.sidebar(c, &s.drawModel, &s.drawActions, false)
		} else {
			s.research(c, slots, false)
		}
	})
	if panel.Valid() {
		panel.ObserveInput(keys.Observe)
		portrait.Materials.GlassOverlay.Apply(panel)
	}
	if panel.Dismissed() {
		anchor.Focus(c)
	}
	if !open && s.openDrawer == kind {
		s.closeDrawer(kind)
		if !left {
			s.setResearchRequested(a, false)
		}
	}
}

func (s *Shell) research(c *ui.Context, slots Slots, docked bool) {
	panel(c, docked).Role(ui.RoleComplementary).Label("Feynman research").Children(func() {
		if slots.Research != nil {
			slots.Research(c)
		}
	})
}
