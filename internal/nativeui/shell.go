package nativeui

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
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
	CheckForUpdates                                            func()
	UpdateCommandLabel                                         func() string
	OpenFiles, Find, Undo                                      func()
	CommandFocus                                               func() *ui.Element
	SetFeynman, SetGit, SetGenUI                               func(bool)
	ToggleFocus                                                func()
	SetAppearance                                              func(portrait.Appearance)
	SetPreference                                              func(key, value string)
	ResetPreferences                                           func(keys ...string)
	ResetPreferencePrefixes                                    func(prefixes ...string)
	RevealPreferences                                          func()
	SaveConflict, RevertConflict                               func(string)
}

type Slots struct {
	PrepareGenUIReturn                             func() func()
	Document, GenUI, Research, Checkpoints, Review func()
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

func (s *Shell) showDrawer(next drawerKind) {
	s.openDrawer.Set(next)
}

func (s *Shell) closeDrawer(current drawerKind) {
	if s.openDrawer.Peek() == current {
		s.openDrawer.Set(drawerClosed)
	}
}

type Shell struct {
	opticalLimit func() float32
	Plates       *plates.Store
	WindowID     string

	state            *ShellState
	actions          Actions
	slots            Slots
	onSplitCommit    func()
	onSettingsChange func(bool)

	artRequest           workspaceArtRequest
	artLoad              *plates.WorkspaceLoad
	artGen               uint64
	openingEnabled       *ui.Signal[bool]
	activeOpeningHeading *ui.Signal[bool]
	openingPlate         *ui.Signal[*ui.Bitmap]
	openingArt           *ui.Signal[*ui.Bitmap]
	sidebarArtwork       *ui.Signal[bool]
	sidebarRelief        *ui.Signal[*ui.Bitmap]
	sidebarArtList       ui.Element
	workspaceSearch      ui.Element

	outline, navFocus                       *ui.Signal[bool]
	openDrawer                              *ui.Signal[drawerKind]
	hideSidebar                             *ui.Signal[bool]
	researchRequested                       *ui.Signal[bool]
	researchPreference                      string
	filterOpen, filterFocus                 *ui.Signal[bool]
	dark                                    bool
	sourceFocus                             *ui.Signal[sourceFocusState]
	checkpoints                             *ui.Signal[bool]
	settingsPanel                           *ui.Signal[settingsState]
	workspaceMenu                           *ui.Signal[bool]
	windowPage                              workspace.WindowPage
	homeFocus, showCover                    *ui.Signal[bool]
	settingsResetKeys                       portrait.KeyTrigger
	settingsSearchFocus                     ui.Element
	sidebarSettings, welcomeSettings        ui.Element
	settingsTab, settingsQuery              *ui.Signal[string]
	settingsPluginRow                       *ui.Signal[string]
	settingsSectionFocus                    *ui.Signal[bool]
	settingsMatchedQuery                    string
	settingsMatchedPages                    []string
	settingsEditing                         bool
	settingsFocus                           *ui.Signal[bool]
	settingsResetOpen                       *ui.Signal[bool]
	settingsResetID                         string
	settingsReset, settingsResults          ui.Element
	settingsNav                             map[string]*ui.Element
	command                                 commandBar
	commandShortcut                         bool
	workspaceID                             string
	activeID, query, tabFocus               *ui.Signal[string]
	tabScroll                               *ui.Signal[string]
	pendingActivation                       *activationIntent
	documentCapsuleGroup                    *ui.Signal[string]
	filterReturn                            ui.Element
	history                                 []string
	leftWidth, rightWidth, docsSplit        *ui.Signal[float32]
	leftToggle, rightToggle                 ui.Element
	leftKeys, rightKeys, checkpointsKeys    portrait.KeyTrigger
	queries                                 map[string]string
	drills                                  *ui.Signal[map[string]string]
	scrolls                                 map[string]*ui.ScrollState
	virtualFocus                            *ui.Signal[virtualFocusTarget]
	navCache                                navEntriesCache
	tabCacheDocs                            []tabDocKey
	tabCacheLabels                          map[string]string
	spaceMetaRoot                           string
	spaceMetaTotal                          int
	spaceMetaText                           string
	thumbStore                              *plates.Store
	thumbDark, thumbDrawn                   bool
	thumbs                                  *ui.Signal[map[plates.Key]*ui.Bitmap]
	openCheckpoints                         map[string]bool
	selectedOutline                         *ui.Signal[map[string]int]
	sidebarDocked, researchDocked           ui.Reader[bool]
	leftAnimCmd, rightAnimCmd               *ui.Signal[animCmd]
	mount                                   *shellMount
	suppressHomeFocus                       bool
	welcomeSettingsFocus                    *ui.Signal[bool]
	sidebarShown, sidebarEdge               float32
	sidebarInstant, wideReady, lastWide     bool
	splitter                                splitPhase
	researchMotion                          bool
	plate                                   plateState
	plateStore                              *plates.Store
	plateAwaiting                           *ui.Signal[bool]
	platePainted, plateReleased, shownPlate *ui.Bitmap
	coverPlate                              *ui.Signal[*ui.Bitmap]
	workspaceCoverEnabled                   ui.Reader[bool]
	workspaceCover                          *ui.Signal[*ui.Bitmap]
	workspaceThumbLimit                     *ui.Signal[ui.Point]
	homeEntry                               *ui.Signal[homeEntryState]
	homeEntryAnimCmd                        *ui.Signal[animCmd]

	spaceKeyboard  bool
	spaceKeys      portrait.KeyTrigger
	sceneryFade    *ui.Signal[sceneryFadeState]
	sceneryAnimCmd *ui.Signal[animCmd]
}

type virtualFocusTarget struct {
	listKey string
	itemKey string
}

type animCmd struct {
	seq   uint64
	value float32
	jump  bool
}

func sendAnimCmd(sig *ui.Signal[animCmd], value float32, jump bool) {
	prev := sig.Peek()
	sig.Set(animCmd{seq: prev.seq + 1, value: value, jump: jump})
}

func bindAnimCmd(sig *ui.Signal[animCmd], anim *ui.Animated) {
	ui.Watch(sig.Get, func(cmd, prev animCmd) {
		if cmd.seq == prev.seq {
			return
		}
		if cmd.jump {
			anim.Jump(cmd.value)
		} else {
			anim.Set(cmd.value)
		}
	})
}

type welcomePlateResult struct {
	key plates.Key
	ok  bool
}

const (
	sidebarDocksAt  = 641
	researchDocksAt = 1180
)

func NewShell() *Shell {
	s := &Shell{}
	initShell(s)
	return s
}

func initShell(s *Shell) {
	if s.WindowID == "" {
		s.WindowID = "shell"
	}
	s.queries = map[string]string{}
	s.drills = ui.NewSignalFunc(map[string]string{}, maps.Equal)
	s.openCheckpoints = map[string]bool{}
	s.selectedOutline = ui.NewSignalFunc(map[string]int{}, maps.Equal)
	s.virtualFocus = ui.NewSignal(virtualFocusTarget{})
	s.thumbs = ui.NewSignalFunc(map[plates.Key]*ui.Bitmap{}, maps.Equal)
	s.outline = ui.NewSignal(false)
	s.navFocus = ui.NewSignal(false)
	s.openDrawer = ui.NewSignal(drawerClosed)
	s.hideSidebar = ui.NewSignal(false)
	s.researchRequested = ui.NewSignal(false)
	s.filterOpen = ui.NewSignal(false)
	s.filterFocus = ui.NewSignal(false)
	s.sourceFocus = ui.NewSignal(sourceFocusIdle)
	s.checkpoints = ui.NewSignal(false)
	s.settingsPanel = ui.NewSignal(settingsState{})
	s.workspaceMenu = ui.NewSignal(false)
	s.homeFocus = ui.NewSignal(false)
	s.showCover = ui.NewSignal(false)
	s.settingsTab = ui.NewSignal("")
	s.settingsQuery = ui.NewSignal("")
	s.settingsPluginRow = ui.NewSignal("")
	s.settingsSectionFocus = ui.NewSignal(false)
	s.settingsFocus = ui.NewSignal(false)
	s.settingsResetOpen = ui.NewSignal(false)
	s.activeID = ui.NewSignal("")
	s.query = ui.NewSignal("")
	s.tabFocus = ui.NewSignal("")
	s.tabScroll = ui.NewSignal("")
	s.documentCapsuleGroup = ui.NewSignal("documents")
	s.leftWidth = ui.NewSignal(portrait.Shell.SidebarWidth)
	s.rightWidth = ui.NewSignal(portrait.Shell.ResearchWidth)
	s.docsSplit = ui.NewSignal(float32(0))
	s.sidebarDocked = ui.NewSignal(false)
	s.researchDocked = ui.NewSignal(false)
	s.openingEnabled = ui.NewSignal(false)
	s.activeOpeningHeading = ui.NewSignal(false)
	s.openingPlate = ui.NewSignal[*ui.Bitmap](nil)
	s.openingArt = ui.NewSignal[*ui.Bitmap](nil)
	s.sidebarArtwork = ui.NewSignal(false)
	s.sidebarRelief = ui.NewSignal[*ui.Bitmap](nil)
	s.plateAwaiting = ui.NewSignal(false)
	s.coverPlate = ui.NewSignal[*ui.Bitmap](nil)
	s.workspaceCoverEnabled = ui.NewSignal(false)
	s.workspaceCover = ui.NewSignal[*ui.Bitmap](nil)
	s.workspaceThumbLimit = ui.NewSignal(ui.Point{})
	s.homeEntry = ui.NewSignal(homeEntryState{})
	s.sceneryFade = ui.NewSignal(sceneryFadeState{})
	s.leftAnimCmd = ui.NewSignal(animCmd{})
	s.rightAnimCmd = ui.NewSignal(animCmd{})
	s.sceneryAnimCmd = ui.NewSignal(animCmd{})
	s.homeEntryAnimCmd = ui.NewSignal(animCmd{})
	s.welcomeSettingsFocus = ui.NewSignal(false)
	initCommandBar(&s.command)
}

func (s *Shell) isSettingsOpen() bool {
	return s.settingsPanel.Peek().phase.open()
}

func (s *Shell) setOutline(v bool) {
	s.outline.Set(v)
}

func (s *Shell) setHideSidebar(v bool) {
	s.hideSidebar.Set(v)
}

func (s *Shell) setFilterOpen(v bool) {
	s.filterOpen.Set(v)
}

func (s *Shell) setQuery(v string) {
	s.query.Set(v)
}

func (s *Shell) setCheckpoints(v bool) {
	s.checkpoints.Set(v)
}

func (s *Shell) focusModeActive() bool {
	return s.state.Preferences.Get()[focusModePreference] == "on"
}

func (s *Shell) toggleFocusMode(a Actions) {
	if a.ToggleFocus != nil {
		a.ToggleFocus()
		return
	}
	value := "on"
	if s.focusModeActive() {
		value = ""
	}
	if a.SetPreference != nil {
		setPreference(a, focusModePreference, value)
		return
	}
	prefs := maps.Clone(s.state.Preferences.Peek())
	if prefs == nil {
		prefs = map[string]string{}
	}
	if value == "" {
		delete(prefs, focusModePreference)
	} else {
		prefs[focusModePreference] = value
	}
	s.state.Preferences.Set(prefs)
}

func (s *Shell) setDocumentCapsuleGroup(v string) {
	s.documentCapsuleGroup.Set(v)
}

func (s *Shell) setSelectedOutline(docID string, start int) {
	next := maps.Clone(s.selectedOutline.Peek())
	if next == nil {
		next = map[string]int{}
	}
	next[docID] = start
	s.selectedOutline.Set(next)
}

func (s *Shell) deleteSelectedOutline(docID string) {
	cur := s.selectedOutline.Peek()
	if _, ok := cur[docID]; !ok {
		return
	}
	next := maps.Clone(cur)
	delete(next, docID)
	s.selectedOutline.Set(next)
}

func (s *Shell) clearSceneryFromPlate() {
	s.applySceneryFade(sceneryEvent{kind: sceneryEventClearFromPlate})
}

func (s *Shell) currentSpace() portrait.Space {
	root := s.state.Workspace.Get().Root
	return portrait.ResolveSpace(root, s.state.Spaces.Get()[root])
}

func (s *Shell) currentSpacePeek() portrait.Space {
	root := s.state.Workspace.Peek().Root
	return portrait.ResolveSpace(root, s.state.Spaces.Peek()[root])
}

func (s *Shell) MountModel(m Model, a Actions, slots Slots) *ShellState {
	state := NewShellState(m)
	s.Mount(state, a, slots)
	return state
}

type shellMount struct {
	ctx       *ui.Context
	active    *ui.Signal[bool]
	cancelled atomic.Bool
}

func (m *shellMount) cancel() {
	if m != nil {
		m.cancelled.Store(true)
	}
}

func (m *shellMount) dispose() {
	if m == nil || m.cancelled.Swap(true) {
		return
	}
	m.active.Set(false)
}

func (m *shellMount) post(fn func()) bool {
	if m == nil || m.cancelled.Load() {
		return false
	}
	m.ctx.Post(func() {
		if m.cancelled.Load() {
			return
		}
		fn()
	})
	return true
}

func (s *Shell) Mount(state *ShellState, a Actions, slots Slots) {
	c := ui.Current()
	if s.mount != nil {
		s.mount.dispose()
	}
	m := &shellMount{
		ctx:    c,
		active: ui.NewSignal(true).OwnedWrite(),
	}
	s.mount = m
	s.forgetWorkspaceArt()
	ui.OnCleanup(func() {
		m.cancel()
		if s.mount == m {
			s.mount = nil
			s.forgetWorkspaceArt()
			s.publishWorkspaceArt(nil)
		}
	})
	ui.Show(m.active, func() {
		s.mountBody(m, state, a, slots)
	})
}

func (s *Shell) mountBody(m *shellMount, state *ShellState, a Actions, slots Slots) {
	c := m.ctx
	s.state = state
	s.actions = a
	s.slots = slots

	leftAnim := ui.NewAnimated(s.leftAnimCmd.Peek().value, portrait.DrawerSpring())
	rightAnim := ui.NewAnimated(s.rightAnimCmd.Peek().value, portrait.DrawerSpring())
	sceneryAnim := ui.NewAnimated(s.sceneryAnimCmd.Peek().value, ui.Animation{
		Duration: portrait.Motion.Scenery,
		Ease:     portrait.Motion.EaseOut.Easing(),
	})
	homeEntryAnim := ui.NewAnimated(s.homeEntryAnimCmd.Peek().value, ui.Animation{
		Duration: portrait.Motion.Scenery,
		Ease:     portrait.Motion.EaseOut.Easing(),
	})
	bindAnimCmd(s.leftAnimCmd, leftAnim)
	bindAnimCmd(s.rightAnimCmd, rightAnim)
	bindAnimCmd(s.sceneryAnimCmd, sceneryAnim)
	bindAnimCmd(s.homeEntryAnimCmd, homeEntryAnim)

	portrait.ApplyWindowTheme(s.currentSpace, state.Appearance.Get)

	winSize := c.Size()
	vibrancy := c.Vibrancy()

	wide := ui.NewMemo(func() bool { return winSize.Get().Width >= sidebarDocksAt })
	s.sidebarDocked = ui.NewMemo(func() bool { return wide.Get() && !s.hideSidebar.Get() })
	researchWanted := ui.NewMemo(func() bool {
		return state.Feynman.Get() && state.Page.Get() != workspace.WindowPageHome && s.researchRequested.Get()
	})
	s.researchDocked = ui.NewMemo(func() bool {
		return researchWanted.Get() && winSize.Get().Width >= researchDocksAt
	})
	s.workspaceCoverEnabled = ui.NewMemo(func() bool {
		w := state.Workspace.Get()
		w.Page = state.Page.Get()
		return s.wantsWorkspaceCover(w, state.Preferences.Get(), activeDocument(w), s.settingsPanel.Get().phase.open(), c.Preferences())
	})

	ui.Watch(func() bool { return portrait.TokensOf(c).Dark }, func(dark, _ bool) {
		s.dark = dark
	})

	ui.Watch(func() string { return state.Preferences.Get()[researchHiddenPreference] }, func(pref, _ string) {
		s.syncResearchPreference(pref)
	})

	ui.Watch(func() bool { return state.Workspace.Get().HomePresentationPending }, func(pending, _ bool) {
		if pending {
			s.holdHomeWorkspaceEntry()
		}
	})

	ui.Watch(state.Page.Get, func(page, _ workspace.WindowPage) {
		s.syncWindowPage(page, a)
	})

	ui.Watch(func() string { return state.Workspace.Get().Root }, func(root, _ string) {
		s.syncWorkspaceRoot(root, a)
	})

	ui.WatchFunc(state.Workspace.Get, func(w, _ workspace.WorkspaceSnapshot) {
		s.syncActiveDocument(c, w)
	}, nil)

	ui.Watch(state.Git.Get, func(gitOn, _ bool) {
		if !gitOn {
			s.setCheckpoints(false)
		}
	})

	if s.commandShortcut {
		s.commandShortcut = false
		m.post(func() {
			s.toggleCommand(a)
		})
	}

	ui.Watch(wide.Get, func(isWide, _ bool) {
		if s.wideReady && isWide != s.lastWide {
			s.sidebarInstant = true
		}
		s.wideReady, s.lastWide = true, isWide
		if isWide && s.openDrawer.Peek() == drawerNavigation {
			s.showDrawer(drawerClosed)
			c.DisableAnimations()
		}
	})

	type researchDrawerKey struct {
		wanted   bool
		canDock  bool
		navOpen  bool
		feynman  bool
		settings bool
		inHome   bool
	}
	ui.Watch(func() researchDrawerKey {
		return researchDrawerKey{
			wanted:   researchWanted.Get(),
			canDock:  winSize.Get().Width >= researchDocksAt,
			navOpen:  s.openDrawer.Get() == drawerNavigation,
			feynman:  state.Feynman.Get(),
			settings: s.settingsPanel.Get().phase.open(),
			inHome:   state.Page.Get() == workspace.WindowPageHome,
		}
	}, func(k, _ researchDrawerKey) {
		if k.canDock && s.openDrawer.Peek() == drawerResearch {
			s.showDrawer(drawerClosed)
			c.DisableAnimations()
		}
		if !k.canDock || !k.feynman || k.settings || k.inHome {
			s.researchMotion = false
		}
		if k.wanted && !k.canDock && !k.navOpen {
			s.showDrawer(drawerResearch)
		} else {
			s.closeDrawer(drawerResearch)
		}
	})

	firstLeft := true
	ui.Watch(s.sidebarDocked.Get, func(docked, _ bool) {
		initial := firstLeft
		firstLeft = false
		target := float32(0)
		if docked {
			target = 1
		}
		sendAnimCmd(s.leftAnimCmd, target, initial || s.sidebarInstant || !portrait.Animates(false))
		s.sidebarInstant = false
	})

	firstRight := true
	ui.Watch(s.researchDocked.Get, func(docked, _ bool) {
		initial := firstRight
		firstRight = false
		target := float32(0)
		if docked {
			target = 1
		}
		sendAnimCmd(s.rightAnimCmd, target, initial || !s.researchMotion || !portrait.Animates(false))
	})

	type thumbResetKey struct {
		coverEnabled bool
		spaceName    string
		dark         bool
	}
	ui.Watch(func() thumbResetKey {
		return thumbResetKey{
			coverEnabled: s.workspaceCoverEnabled.Get(),
			spaceName:    s.currentSpace().Name,
			dark:         portrait.TokensOf(c).Dark,
		}
	}, func(k, _ thumbResetKey) {
		if !k.coverEnabled || s.artRequest.store != s.Plates || s.artRequest.space != k.spaceName || s.artRequest.dark != k.dark {
			s.workspaceThumbLimit.Set(ui.Point{})
		}
	})

	type homeEntryKey struct {
		page         workspace.WindowPage
		spaceName    string
		dark         bool
		settingsOpen bool
		sysPrefs     ui.Preferences
		phase        entryPhase
	}
	ui.Watch(func() homeEntryKey {
		return homeEntryKey{
			page:         state.Page.Get(),
			spaceName:    s.currentSpace().Name,
			dark:         portrait.TokensOf(c).Dark,
			settingsOpen: s.settingsPanel.Get().phase.open(),
			sysPrefs:     c.Preferences(),
			phase:        s.homeEntry.Get().phase,
		}
	}, func(k, _ homeEntryKey) {
		s.dark = k.dark
		s.syncHomeEntry(c, k.page, s.currentSpacePeek())
	})

	type plateSyncKey struct {
		page                  workspace.WindowPage
		kind, root, activeID  string
		docMode               string
		restoreErr, msg       string
		genui                 bool
		artPref               string
		spaceName             string
		dark                  bool
		sysPrefs              ui.Preferences
		settingsOpen          bool
		sidebarDocked         bool
		workspaceCoverEnabled bool
		openingHeading        bool
		thumbLimit            ui.Point
		welcomeFits           bool
		entryIdle             bool
	}
	ui.Watch(func() plateSyncKey {
		w := state.Workspace.Get()
		doc := activeDocument(w)
		sz := winSize.Get()
		return plateSyncKey{
			page:                  state.Page.Get(),
			kind:                  w.Kind,
			root:                  w.Root,
			activeID:              w.ActiveID,
			docMode:               doc.ViewMode,
			restoreErr:            w.RestoreError,
			msg:                   state.Message.Get(),
			genui:                 state.GenUI.Get(),
			artPref:               state.Preferences.Get()[artPreference],
			spaceName:             s.currentSpace().Name,
			dark:                  portrait.TokensOf(c).Dark,
			sysPrefs:              c.Preferences(),
			settingsOpen:          s.settingsPanel.Get().phase.open(),
			sidebarDocked:         s.sidebarDocked.Get(),
			workspaceCoverEnabled: s.workspaceCoverEnabled.Get(),
			openingHeading:        s.activeOpeningHeading.Get(),
			thumbLimit:            s.workspaceThumbLimit.Get(),
			welcomeFits:           sz.Width >= portrait.Shell.WelcomeMinWidth && sz.Height >= portrait.Shell.WelcomeMinHeight,
			entryIdle:             s.homeEntry.Get().phase == entryIdle,
		}
	}, func(_, _ plateSyncKey) {
		s.syncPlates(c)
	})

	ui.Watch(sceneryAnim.Get, func(op, _ float32) {
		if !s.sceneryFade.Peek().phase.active() {
			return
		}
		s.applySceneryFade(sceneryEvent{
			kind:    sceneryEventSetOpacity,
			opacity: op,
			settled: sceneryAnim.Settled(),
		})
	})

	ui.Watch(homeEntryAnim.Get, func(op, _ float32) {
		if !s.homeEntry.Peek().phase.active() {
			return
		}
		s.applyHomeEntry(homeEntryEvent{
			kind:    entryEventSetOpacity,
			opacity: op,
			settled: homeEntryAnim.Settled(),
		})
	})

	ui.Watch(rightAnim.Get, func(v, _ float32) {
		docked := s.researchDocked.Peek()
		if docked && v >= 0.999 || !docked && v <= 0.001 {
			s.researchMotion = false
		}
	})

	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { s.cyclePreviousDocument(a) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { s.cyclePreviousDocument(a) })
	ui.Shortcut(ui.Cmd, ui.KeyE, func() {
		if s.isSettingsOpen() || state.Page.Peek() != workspace.WindowPageWorkspace || a.SetMode == nil {
			return
		}
		doc := activeDocument(state.Workspace.Peek())
		if doc.ID == "" {
			return
		}
		if canonicalViewMode(doc.ViewMode) == "markdown" {
			a.SetMode("preview")
		} else {
			a.SetMode("markdown")
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyF, func() {
		if s.isSettingsOpen() || state.Page.Peek() != workspace.WindowPageWorkspace {
			return
		}
		doc := activeDocument(state.Workspace.Peek())
		if doc.ID == "" {
			return
		}
		mode := fallbackMode(doc.ViewMode, state.GenUI.Peek())
		if mode == "read" || mode == "preview" {
			s.toggleFocusMode(a)
		}
	})
	ui.Shortcut(ui.Cmd|ui.Alt, ui.Key0, func() {
		if !s.canToggleResearch(state.Feynman.Peek(), state.Page.Peek()) {
			return
		}
		s.toggleResearch(winSize.Peek().Width, a)
		s.leftKeys.Flip()
		s.rightKeys.Flip()
	})
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		if s.isSettingsOpen() {
			return
		}
		w := winSize.Peek().Width
		s.toggleSidebar(w)
		s.sidebarInstant = true
		if w >= sidebarDocksAt {
			s.persistSidebar(a)
		}
		s.leftKeys.Flip()
		s.rightKeys.Flip()
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		s.toggleCommand(a)
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() {
		s.toggleCommand(a)
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		if s.isSettingsOpen() {
			s.closeSettings()
		} else {
			s.OpenSettings("")
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !s.isSettingsOpen() {
			return
		}
		if s.settingsQuery.Peek() != "" {
			s.settingsQuery.Set("")
		} else {
			s.closeSettings()
		}
	})

	translucentFn := func() bool {
		tok := portrait.TokensOf(c)
		app := state.Appearance.Get()
		return vibrancy.Get() && !portrait.OpaqueFor(c) && app.IsDark(tok.Dark) == tok.Dark
	}
	ui.Effect(func() {
		if translucentFn() {
			c.Root().Style(style.Background(style.Transparent))
		}
	})

	root := themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(style.Width(style.Fill), style.Height(style.Fill))
	if a.Drop != nil {
		root.OnFileDrop(func(paths []string) {
			if len(paths) > 0 {
				a.Drop(slices.Clone(paths))
			}
		})
	}
	root.Children(func() {
		scenery := ui.Column().Style(
			style.Width(style.Fill), style.Height(style.Fill),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			style.Font(portrait.FontSans),
			style.Dynamic(func() style.Attr {
				fade := s.sceneryFade.Get()
				translucent := translucentFn()
				if s.showCover.Get() {
					if s.coverPlate.Get() != nil {
						sp := s.currentSpace()
						tok := portrait.Resolve(sp, portrait.TokensOf(c).Dark)
						return tok.Space.Scenery(tok.Dark).Attr(false)
					}
					return ui.GradientFill(nil)
				}
				if fade.phase.active() && fade.fromPlate == nil {
					op := sceneryAnim.Get()
					if op > 0 {
						return fade.fromColors.Mix(fade.shown.Scenery(s.dark), 1-op).Attr(translucent)
					}
				}
				sp := s.currentSpace()
				tok := portrait.Resolve(sp, portrait.TokensOf(c).Dark)
				return tok.Space.Scenery(tok.Dark).Attr(translucent)
			}),
		)
		ui.Effect(func() {
			if s.sceneryFade.Get().phase == sceneryFadeStart {
				scenery.Repaint()
			}
		})
		scenery.DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			if s.sceneryFade.Peek().phase == sceneryFadeStart {
				m.post(s.startSceneryFade)
			}
		})
		scenery.Children(func() {
			ui.Show(func() bool {
				fade := s.sceneryFade.Get()
				return !s.showCover.Get() && fade.phase.active() && fade.fromPlate != nil && sceneryAnim.Get() > 0
			}, func() {
				fade := s.sceneryFade.Peek()
				ui.Box().Key("scenery-fade").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.ZIndex(-1),
					fade.from.Scenery(fade.fromDark).Attr(false),
					ui.LiveOpacity(sceneryAnim),
				).IgnoreInput(true).AccessHidden(true)
			})
			s.mountHomeWorkspaceEntry(homeEntryAnim)

			type shellBodyKind uint8
			const (
				bodyCover shellBodyKind = iota
				bodySettings
				bodyHomeFallback
				bodyWorkspace
			)
			bodyMode := func() shellBodyKind {
				if s.showCover.Get() {
					return bodyCover
				}
				if s.settingsPanel.Get().phase.open() {
					return bodySettings
				}
				if state.Page.Get() == workspace.WindowPageHome {
					return bodyHomeFallback
				}
				return bodyWorkspace
			}
			ui.DynamicOn(bodyMode, func(kind shellBodyKind) {
				switch kind {
				case bodyCover:
					s.welcomeStage(a, sceneryAnim)
				case bodySettings:
					s.settings(a, slots)
				case bodyHomeFallback:
					themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(
						style.Width(style.Fill), style.Height(style.Fill), style.Padding(portrait.Shell.PageInset),
					).Children(func() {
						paperPage().Role(ui.RoleMain).Label("Document").Children(func() {
							ui.Show(func() bool {
								return state.Message.Get() != "" || state.Workspace.Get().RestoreError != ""
							}, func() {
								ui.Column().Style(
									style.Width(style.Fill),
									style.Padding(portrait.Shell.PageInset, portrait.Shell.PageInset, 0, portrait.Shell.PageInset),
									style.Gap(portrait.Shell.PageInset),
								).Children(func() {
									ui.Show(func() bool { return state.Message.Get() != "" }, func() {
										ui.Dynamic(func() {
											if msg := state.Message.Get(); msg != "" {
												portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
											}
										})
									})
									ui.Show(func() bool { return state.Workspace.Get().RestoreError != "" }, func() {
										ui.Dynamic(func() {
											if msg := state.Workspace.Get().RestoreError; msg != "" {
												portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
											}
										})
									})
								})
							})
							s.welcome(a)
						})
					})
				case bodyWorkspace:
					s.workspacePanes(a, slots, leftAnim, rightAnim)
				}
			})
		})
		s.mountDrawer(true, a, slots)
		s.mountDrawer(false, a, slots)
		s.mountCommandBar(a, slots)
		portrait.Toasts()
	})
}

func (s *Shell) cyclePreviousDocument(a Actions) {
	if len(s.history) > 1 && a.Activate != nil {
		id := s.history[1]
		s.recordActivation(fromCycle, id, "")
		a.Activate(id)
	}
}

func (s *Shell) syncWindowPage(page workspace.WindowPage, a Actions) {
	if s.windowPage == page {
		return
	}
	prevPage := s.windowPage
	s.windowPage = page
	if s.windowPage == workspace.WindowPageHome {
		s.homeFocus.Set(true)
		s.showDrawer(drawerClosed)
		s.workspaceMenu.Set(false)
		s.setCheckpoints(false)
		s.closeSettingsWithoutFocus()
		if s.command.visible() {
			s.closeCommand(a)
		}
	} else if prevPage == workspace.WindowPageHome {
		s.sidebarInstant = true
	}
}

func (s *Shell) syncWorkspaceRoot(root string, a Actions) {
	if s.workspaceID == root {
		return
	}
	s.workspaceID = root
	s.setQuery(s.queries[root])
	if s.command.visible() {
		s.closeCommand(a)
	}
	s.setFilterOpen(s.query.Peek() != "")
	if !s.pendingActivation.revealsTabs() {
		s.pendingActivation = nil
	}
	s.setDocumentCapsuleGroup("")
}

func (s *Shell) syncActiveDocument(c *ui.Context, w workspace.WorkspaceSnapshot) {
	curActiveID := s.activeID.Peek()
	if curActiveID != w.ActiveID {
		intent := s.pendingActivation
		matches := intent.matches(w)
		previous := curActiveID
		if previous == "" || matches && intent.source == fromDocuments && !c.KeyboardInput() {
			s.setDocumentCapsuleGroup("documents")
		} else {
			s.setDocumentCapsuleGroup("")
		}
		s.pendingActivation = nil
		if curActiveID != "" {
			s.openCheckpoints[curActiveID] = s.checkpoints.Peek()
		}
		curActiveID = w.ActiveID
		s.activeID.Set(curActiveID)
		if previous == "" || matches && intent.revealsTabs() {
			s.tabScroll.Set(curActiveID)
		}
		s.closeDrawer(drawerNavigation)
		s.setCheckpoints(s.openCheckpoints[curActiveID])
	}
	s.history = slices.DeleteFunc(s.history, func(id string) bool {
		return !slices.ContainsFunc(w.Documents, func(d workspace.DocumentInfo) bool { return d.ID == id })
	})
	if curActiveID != "" && (len(s.history) == 0 || s.history[0] != curActiveID) {
		s.history = append([]string{curActiveID}, slices.DeleteFunc(s.history, func(id string) bool { return id == curActiveID })...)
	}
}

func (s *Shell) applySettingsEvent(ev settingsEvent) {
	cur := s.settingsPanel.Peek()
	var captured settingsReturnTarget
	if ev == settingsEventOpen && !cur.phase.open() && s.mount != nil {
		captured = s.captureSettingsFocus(s.actions)
	}
	tr := transitionSettings(cur, ev, captured)
	if !tr.changed {
		return
	}
	s.settingsPanel.Set(tr.next)
	if tr.enter {
		s.workspaceMenu.Set(false)
		if s.shownPlate != nil || s.sceneryFade.Peek().fromPlate != nil {
			s.clearSceneryFade()
		}
		s.shownPlate = nil
		s.plateAwaiting.Set(false)
	}
	if tr.restore {
		s.sidebarInstant = true
		s.suppressHomeFocus = true
		s.restoreSettingsFocus(tr.restoreTarget)
		if s.thumbStore != nil {
			s.thumbStore.CancelThumbnails(s.WindowID)
			s.thumbStore = nil
		}
		if !s.mount.post(func() {
			s.applySettingsEvent(settingsEventReturned)
		}) {
			s.settingsPanel.Set(settingsState{phase: settingsClosed})
		}
	}
	if tr.visibilitySet && s.onSettingsChange != nil {
		s.onSettingsChange(tr.visible)
	}
}

func (s *Shell) restoreSettingsFocus(target settingsReturnTarget) {
	curActiveID := s.activeID.Peek()
	switch target.kind {
	case settingsReturnHomeSettings:
		if s.windowPage == workspace.WindowPageHome {
			s.welcomeSettingsFocus.Set(true)
			return
		}
	case settingsReturnEditor:
		a := s.actions
		if curActiveID == target.documentID && s.mount.post(func() {
			if a.CommandFocus != nil {
				if el := a.CommandFocus(); el != nil && el.Valid() {
					el.Focus()
				}
			}
		}) {
			return
		}
	case settingsReturnElement:
		if target.element.Valid() && curActiveID == target.documentID {
			target.element.Focus()
			return
		}
	}
	if s.windowPage == workspace.WindowPageHome {
		s.homeFocus.Set(true)
	}
}

func (s *Shell) syncHomeEntry(c *ui.Context, page workspace.WindowPage, space portrait.Space) {
	if page == workspace.WindowPageWorkspace {
		s.prepareHomeWorkspaceEntry(c, space)
	} else if st := s.homeEntry.Peek(); st.plate != nil {
		if page == workspace.WindowPageHome {
			s.clearHomeWorkspaceEntry()
		} else {
			s.releasePlates()
		}
	} else if st.phase != entryIdle && (page != workspace.WindowPageHome || st.phase.active()) {
		s.clearHomeWorkspaceEntry()
	}
}

func (s *Shell) syncPlates(c *ui.Context) {
	if s.state == nil || c == nil {
		return
	}
	if s.plateStore != nil && s.plateStore != s.Plates {
		s.releasePlates()
	}
	w := s.state.Workspace.Peek()
	page := s.state.Page.Peek()
	prefs := s.state.Preferences.Peek()
	msg := s.state.Message.Peek()
	genui := s.state.GenUI.Peek()
	size := c.Size().Peek()
	width, height := size.Width, size.Height
	s.dark = portrait.TokensOf(c).Dark
	space := s.currentSpacePeek()
	doc := activeDocument(w)
	workspaceCoverEnabled := s.workspaceCoverEnabled.Peek()
	var workspaceCover *ui.Bitmap
	var coverPlate *ui.Bitmap
	showCover := false
	plateAwaiting := false
	settingsOpen := s.isSettingsOpen()
	switch {
	case page == workspace.WindowPageHome && !settingsOpen && msg == "" && w.RestoreError == "":
		coverPlate = s.welcomePlate(c, space, width, height)
		plateAwaiting = s.plateAwaiting.Peek()
		showCover = coverPlate != nil || plateAwaiting
	case workspaceCoverEnabled:
		if s.workspaceThumbLimit.Peek().X == 0 {
			workspaceCover = s.loadFullPlate(c, space)
		}
	case page == workspace.WindowPageHome && settingsOpen:
		if s.plateStore != nil {
			s.plateStore.SetWindowActive(s.WindowID)
		}
	case s.homeEntry.Peek().phase == entryIdle:
		s.releasePlates()
	}
	s.plateAwaiting.Set(plateAwaiting)
	s.coverPlate.Set(coverPlate)
	s.workspaceCover.Set(workspaceCover)
	returning := s.suppressHomeFocus
	s.suppressHomeFocus = false
	if showCover && !s.showCover.Peek() && !returning {
		s.homeFocus.Set(true)
	}
	s.showCover.Set(showCover)
	if page != workspace.WindowPageHome && s.homeEntry.Peek().phase == entryIdle {
		s.shownPlate = nil
		s.clearSceneryFromPlate()
	}
	s.syncWorkspaceArt(page, space, doc, genui, prefs)

	if showCover {
		if coverPlate == nil {
			s.shownPlate = nil
			s.clearSceneryFade()
		}
		s.syncScenery(space, coverPlate)
		s.syncWindowActivePlates(space, coverPlate)
	} else {
		s.syncScenery(space, nil)
		if !settingsOpen {
			s.syncWindowActivePlates(space, workspaceCover)
		}
	}
}

func (s *Shell) OpenSettings(tab string) {
	if tab == "tools" {
		tab = "mcp"
	}
	if tab == "" {
		tab = s.settingsTab.Peek()
		if tab == "" || tab == "tools" {
			tab = "general"
		}
	}
	s.selectSettingsPage(tab)
	s.applySettingsEvent(settingsEventOpen)
}

func (s *Shell) closeSettings() {
	s.settingsResetOpen.Set(false)
	s.settingsEditing = false
	s.settingsFocus.Set(false)
	s.applySettingsEvent(settingsEventClose)
}

func (s *Shell) closeSettingsWithoutFocus() {
	s.settingsResetOpen.Set(false)
	s.settingsEditing = false
	s.settingsFocus.Set(false)
	s.applySettingsEvent(settingsEventCloseDiscardFocus)
}

func (s *Shell) captureSettingsFocus(a Actions) settingsReturnTarget {
	docID := s.activeID.Peek()
	if s.welcomeSettings.Valid() && s.welcomeSettings.Focused() {
		return returnHomeSettings()
	}
	if a.CommandFocus != nil {
		if el := a.CommandFocus(); el != nil && el.Valid() && el.Focused() {
			return returnEditor(docID)
		}
	}
	elements := []ui.Element{s.sidebarSettings, s.welcomeSettings, s.command.trigger, s.filterReturn, s.rightToggle, s.leftToggle}
	for _, el := range elements {
		if el.Valid() && el.Focused() {
			return returnElement(docID, el)
		}
	}
	if a.CommandFocus != nil && s.windowPage != workspace.WindowPageHome {
		if el := a.CommandFocus(); el != nil && el.Valid() && docID != "" {
			return returnEditor(docID)
		}
	}
	return settingsReturnTarget{}
}

func (s *Shell) selectSettingsPage(route string) {
	s.settingsTab.Set(route)
	s.settingsQuery.Set("")
	s.settingsPluginRow.Set("")
	s.settingsSectionFocus.Set(true)
}

func (s *Shell) drillTo(root, dir string) {
	next := maps.Clone(s.drills.Peek())
	if next == nil {
		next = map[string]string{}
	}
	if root == "" || dir == "" || dir == root {
		delete(next, root)
	} else if rel, err := filepath.Rel(root, dir); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		delete(next, root)
	} else {
		next[root] = filepath.Clean(dir)
	}
	s.drills.Set(next)
}

func themed(t func() *ui.Theme) ui.Element {
	return ui.Themed(t).Style(style.Background(portrait.Clear))
}

func (s *Shell) cachedThumb(space portrait.Space, dark bool) *ui.Bitmap {
	key := plates.Key{Base: space.PlateBase, Dark: dark}
	if bmp := s.thumbs.Get()[key]; bmp != nil {
		return bmp
	}
	if s.Plates != nil {
		bmp, _ := s.Plates.CachedThumb(space, dark)
		return bmp
	}
	return nil
}

func (s *Shell) appearanceThumbnails(c *ui.Context, dark bool) {
	store := s.Plates
	if store == nil {
		return
	}
	s.thumbDrawn = true
	if s.thumbStore == store && s.thumbDark == dark {
		return
	}
	if s.thumbStore != nil && s.thumbStore != store {
		s.thumbStore.CancelThumbnails(s.WindowID)
	}
	s.thumbStore, s.thumbDark = store, dark
	m := s.mount
	store.PrefetchThumbnails(s.WindowID, dark, func() {
		m.post(func() {
			next := maps.Clone(s.thumbs.Peek())
			if next == nil {
				next = map[plates.Key]*ui.Bitmap{}
			}
			for _, sp := range portrait.Spaces {
				if bmp, ok := store.CachedThumb(sp, dark); ok && bmp != nil {
					next[plates.Key{Base: sp.PlateBase, Dark: dark}] = bmp
				}
			}
			s.thumbs.Set(next)
		})
	})
}

func spaceOf(m Model) portrait.Space { return spaceNamed(m, m.Workspace.Root) }

func (s *Shell) noteSpaceTrigger(keyboard bool) {
	if keyboard || ui.Current().KeyboardInput() {
		s.spaceKeyboard = true
		s.spaceKeys.Flip()
		return
	}
	s.spaceKeyboard = false
	s.spaceKeys = portrait.KeyTrigger{}
}

func (s *Shell) applySceneryFade(ev sceneryEvent) {
	res := transitionSceneryFade(s.sceneryFade.Peek(), ev)
	if res.changed {
		s.sceneryFade.Set(res.next)
	}
	switch res.anim {
	case sceneryAnimJumpZero:
		sendAnimCmd(s.sceneryAnimCmd, 0, true)
	case sceneryAnimJumpOne:
		sendAnimCmd(s.sceneryAnimCmd, 1, true)
	case sceneryAnimFadeToZero:
		sendAnimCmd(s.sceneryAnimCmd, 0, false)
	}
}

func (s *Shell) startSceneryFade() {
	s.applySceneryFade(sceneryEvent{kind: sceneryEventPainted})
}

func (s *Shell) syncScenery(space portrait.Space, plate *ui.Bitmap) {
	cur := s.sceneryFade.Peek()
	if cur.phase == sceneryUnset {
		s.shownPlate = plate
		s.applySceneryFade(sceneryEvent{kind: sceneryEventSync, space: space, dark: s.dark, plate: plate})
		return
	}
	if space == cur.shown && s.dark == cur.shownDark {
		if plate != nil {
			s.shownPlate = plate
		}
		return
	}
	keyboard := s.spaceKeyboard
	s.spaceKeyboard = false
	if s.spaceKeys.Live() || s.leftKeys.Live() || s.rightKeys.Live() {
		keyboard = true
	}
	animate := portrait.Animates(keyboard) && !s.plateAwaiting.Peek()
	prevPlate := s.shownPlate
	s.shownPlate = plate
	s.applySceneryFade(sceneryEvent{
		kind:       sceneryEventSync,
		space:      space,
		dark:       s.dark,
		plate:      plate,
		shownPlate: prevPlate,
		animate:    animate,
	})
}

func (s *Shell) clearSceneryFade() {
	s.applySceneryFade(sceneryEvent{kind: sceneryEventClear})
}

func (s *Shell) resetSceneryFade() {
	s.applySceneryFade(sceneryEvent{kind: sceneryEventReset})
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
	if s.hideSidebar.Peek() {
		value = "on"
	}
	setPreference(a, sidebarHiddenPreference, value)
}

func (s *Shell) syncResearchPreference(value string) {
	if s.researchPreference != value {
		s.researchPreference = value
		s.researchRequested.Set(researchPanelRequested(value))
	}
}

func (s *Shell) setResearchRequested(a Actions, show bool) {
	s.researchRequested.Set(show)
	value := "on"
	if show {
		value = "off"
	}
	setPreference(a, researchHiddenPreference, value)
}

func (s *Shell) canToggleResearch(pluginEnabled bool, page workspace.WindowPage) bool {
	return pluginEnabled && page != workspace.WindowPageHome && !s.isSettingsOpen()
}

func (s *Shell) toggleResearch(width float32, a Actions) {
	s.researchMotion = false
	show := !s.researchRequested.Peek() || width < researchDocksAt && s.openDrawer.Peek() == drawerNavigation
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
		if s.openDrawer.Peek() == drawerNavigation {
			s.showDrawer(drawerClosed)
		} else {
			s.showDrawer(drawerNavigation)
		}
	} else {
		s.setHideSidebar(!s.hideSidebar.Peek())
	}
}

func (s *Shell) mountDrawer(left bool, a Actions, slots Slots) {
	c := ui.Current()
	winSize := c.Size()
	kind, name, keys := drawerResearch, "Research", &s.rightKeys
	slide, origin := portrait.Overlays.DrawerRight, float32(1)
	if left {
		kind, name, keys = drawerNavigation, "Navigation", &s.leftKeys
		slide, origin = portrait.Overlays.DrawerLeft, 0
	}
	drawerOpen := ui.NewSignal(false)
	drawerKeyboard := ui.NewSignal(false)

	ui.Watch(func() bool {
		return !s.settingsPanel.Get().phase.open() && s.openDrawer.Get() == kind
	}, func(want, prev bool) {
		if want && !prev {
			drawerKeyboard.Set(keys.Live() || c.KeyboardInput())
		}
		drawerOpen.Set(want)
	})

	ui.Watch(drawerOpen.Get, func(open, prev bool) {
		if !open && prev && !s.isSettingsOpen() {
			anchor := s.rightToggle
			if left {
				anchor = s.leftToggle
			}
			if anchor.Valid() {
				anchor.Focus()
			}
			if s.openDrawer.Peek() == kind {
				s.closeDrawer(kind)
				if !left {
					s.setResearchRequested(a, false)
				}
			}
		}
	})

	edge := portrait.Shell.DrawerEdge
	sz0 := winSize.Peek()
	pref0 := s.rightWidth.Peek()
	if left {
		pref0 = s.leftWidth.Peek()
	}
	w0 := min(sz0.Width-3*edge, pref0)
	tall0 := max(10*edge, sz0.Height-2*edge)
	ui.DynamicOn(drawerKeyboard.Get, func(kb bool) {
		portrait.DialogShell(name+" drawer", drawerOpen, portrait.DialogSpec{
			Label: name, Width: w0, Height: tall0, Margin: edge, Top: edge, Radius: portrait.Radii.XL,
			PlainScrim: true, Drawer: true, DrawerRight: !left, DrawerMotion: slide, Keyboard: kb, OriginX: origin,
			OnPanel: func(panel ui.Element) {
				panel.Style(style.Dynamic(func() style.Attr {
					sz := winSize.Get()
					prefW := s.rightWidth.Get()
					if left {
						prefW = s.leftWidth.Get()
					}
					w := min(sz.Width-3*edge, prefW)
					tall := max(10*edge, sz.Height-2*edge)
					return style.Of(
						style.Width(w),
						style.Height(tall),
					)
				}))
				panel.ObserveInput(func(ev ui.InputEvent) {
					if ev.Kind == ui.InputKeyDown {
						keys.ObserveKey(ui.KeyEvent{Key: ev.Key, Mods: ev.Mods})
					}
				})
				portrait.ApplyGlass(panel, func(tok *portrait.Tokens) portrait.Glass { return tok.Materials.GlassOverlay })
			},
		}, func() {
			ui.Row().Style(
				style.Padding(edge, portrait.Form.PadX, portrait.Form.PopoverGap, portrait.Form.PadX+portrait.Form.Gap),
				style.Align(style.Center),
			).Children(func() {
				if left {
					portrait.PanelTitle(name).Style(style.Grow(1))
				} else {
					ui.Row().Style(style.Grow(1))
				}
				closeBtn := portrait.ButtonWith("", "Close "+name, portrait.ButtonSpec{
					Look: portrait.Quiet, Leading: portrait.IconX, NoTooltip: true,
				}).AutoFocus()
				closeBtn.OnClick(func() {
					drawerOpen.Set(false)
				})
			})
			ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
				s.OpenSettings("")
			})
			ui.Shortcut(ui.Cmd|ui.Alt, ui.Key0, func() {
				if !s.state.Feynman.Peek() {
					return
				}
				s.leftKeys.Flip()
				s.rightKeys.Flip()
				if left {
					s.toggleResearch(winSize.Peek().Width, a)
				} else {
					drawerOpen.Set(false)
				}
			})
			if left {
				s.sidebar(a, false)
			} else {
				s.research(slots, false)
			}
		})
	})
}

func (s *Shell) research(slots Slots, docked bool) {
	panel(docked).Role(ui.RoleComplementary).Label("Feynman research").Children(func() {
		if slots.Research != nil {
			slots.Research()
		}
	})
}
