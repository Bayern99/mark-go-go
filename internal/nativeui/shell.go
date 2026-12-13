package nativeui

import (
	"slices"
	"time"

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
	OpenFiles, Find, Undo                                      func()
	CommandFocus                                               func() *ui.Element
	SetFeynman, SetGit, SetGenUI                               func(bool)
	SetAppearance                                              func(portrait.Appearance)
	SetPreference                                              func(key, value string)
	ResetPreferences                                           func(keys ...string)
	ResetPreferencePrefixes                                    func(prefixes ...string)
	RevealPreferences                                          func()
	SaveConflict, RevertConflict                               func(string)
}

type Slots struct {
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
	s.openDrawer = next
	if s.openDrawerSig != nil {
		s.openDrawerSig.Set(next)
	}
}

func (s *Shell) closeDrawer(current drawerKind) {
	if s.openDrawer == current {
		s.showDrawer(drawerClosed)
	}
}

type Shell struct {
	Plates   *plates.Store
	WindowID string

	state            *ShellState
	actions          Actions
	slots            Slots
	onSplitCommit    func()
	onSettingsChange func(bool)

	artRequest        workspaceArtRequest
	artLoad           *plates.WorkspaceLoad
	openingEnabled    bool
	openingPlate      *ui.Bitmap
	sidebarArtwork    bool
	sidebarRelief     *ui.Bitmap
	openingEnabledSig *ui.Signal[bool]
	openingPlateSig   *ui.Signal[*ui.Bitmap]
	sidebarArtworkSig *ui.Signal[bool]
	sidebarReliefSig  *ui.Signal[*ui.Bitmap]
	artTick           *ui.Signal[uint64]
	sidebarArtList    ui.Element
	workspaceSearch   ui.Element

	ready, outline, navFocus                bool
	outlineSig, navFocusSig                 *ui.Signal[bool]
	openDrawer                              drawerKind
	openDrawerSig                           *ui.Signal[drawerKind]
	hideSidebar                             bool
	hideSidebarSig                          *ui.Signal[bool]
	researchRequested                       bool
	researchRequestedSig                    *ui.Signal[bool]
	researchPreference                      string
	filterOpen, filterFocus                 bool
	filterOpenSig, filterFocusSig           *ui.Signal[bool]
	focusedTab, dark                        bool
	checkpoints                             bool
	checkpointsSig                          *ui.Signal[bool]
	settingsOpen, workspaceMenu             bool
	settingsOpenSig, workspaceMenuSig       *ui.Signal[bool]
	windowPage                              workspace.WindowPage
	homeFocus, homeCover                    bool
	homeFocusSig, showCoverSig              *ui.Signal[bool]
	settingsResetKeys                       portrait.KeyTrigger
	settingsVisible, settingsEntering       bool
	settingsReturnFocus                     ui.Element
	settingsReturnDocument                  string
	settingsSearchFocus                     ui.Element
	sidebarSettings, welcomeSettings        ui.Element
	settingsTab, settingsQuery              string
	settingsTabSig, settingsQuerySig        *ui.Signal[string]
	settingsPluginRow                       string
	settingsPluginRowSig                    *ui.Signal[string]
	settingsSectionFocus                    bool
	settingsSectionFocusSig                 *ui.Signal[bool]
	settingsMatchedQuery                    string
	settingsMatchedPages                    []string
	settingsFocus, settingsEditing          bool
	settingsFocusSig                        *ui.Signal[bool]
	settingsResetOpen                       bool
	settingsResetOpenSig                    *ui.Signal[bool]
	settingsResetID                         string
	settingsReset, settingsResults          ui.Element
	settingsNav                             map[string]*ui.Element
	command                                 commandBar
	commandOpenedAt                         time.Time
	commandShortcut                         bool
	workspaceID, activeID, query, tabFocus  string
	activeIDSig, querySig, tabFocusSig      *ui.Signal[string]
	tabScroll                               string
	tabScrollSig                            *ui.Signal[string]
	pendingActivation                       *activationIntent
	documentCapsuleGroup                    string
	documentCapsuleGroupSig                 *ui.Signal[string]
	filterReturn                            ui.Element
	history                                 []string
	leftWidth, rightWidth, docsSplit        float32
	leftWidthSig, rightWidthSig             *ui.Signal[float32]
	docsSplitSig                            *ui.Signal[float32]
	leftToggle, rightToggle                 ui.Element
	leftKeys, rightKeys, checkpointsKeys    portrait.KeyTrigger
	queries                                 map[string]string
	drills                                  map[string]string
	drillTick                               *ui.Signal[uint64]
	scrolls                                 map[string]*ui.ScrollState
	virtualFocus                            map[string]string
	virtualFocusTick                        *ui.Signal[uint64]
	navCache                                navEntriesCache
	tabCacheDocs                            []tabDocKey
	tabCacheLabels                          map[string]string
	spaceMetaRoot                           string
	spaceMetaTotal                          int
	spaceMetaText                           string
	thumbStore                              *plates.Store
	thumbDark, thumbDrawn                   bool
	thumbTick                               *ui.Signal[uint64]
	openCheckpoints                         map[string]bool
	selectedOutline                         map[string]int
	selectedOutlineTick                     *ui.Signal[uint64]
	sidebarDocked, researchDocked           bool
	sidebarDockedSig, researchDockedSig     *ui.Signal[bool]
	leftAnimCmd, rightAnimCmd               *ui.Signal[animCmd]
	mountedCtx                              *ui.Context
	settingsReturnHomeSettings              bool
	settingsReturnEditor                    bool
	welcomeSettingsFocusSig                 *ui.Signal[bool]
	sidebarShown, sidebarEdge               float32
	sidebarInstant, wideReady, lastWide     bool
	splitter                                splitPhase
	researchMotion                          bool
	plate                                   plateState
	plateStore                              *plates.Store
	plateAwaiting                           bool
	plateAwaitingSig                        *ui.Signal[bool]
	platePainted, plateReleased, shownPlate *ui.Bitmap
	coverPlateSig                           *ui.Signal[*ui.Bitmap]
	plateTick                               *ui.Signal[uint64]
	workspaceCoverEnabled                   bool
	workspaceCoverEnabledSig                *ui.Signal[bool]
	workspaceCover                          *ui.Bitmap
	workspaceCoverSig                       *ui.Signal[*ui.Bitmap]
	workspaceThumbLimit                     ui.Point
	homeEntryKeyboard                       bool
	homeEntryPhase                          entryPhase
	homeEntryPhaseSig                       *ui.Signal[entryPhase]
	homeEntryOpacity                        float32
	homeEntrySpace                          portrait.Space
	homeEntryDark                           bool
	homeEntryPlate                          *ui.Bitmap
	homeEntryPlateSig                       *ui.Signal[*ui.Bitmap]
	homeEntryAnimCmd                        *ui.Signal[animCmd]

	spaceKeyboard                     bool
	spaceKeys                         portrait.KeyTrigger
	sceneryPhase                      sceneryPhase
	sceneryShownDark, sceneryFromDark bool
	sceneryOpacity                    float32
	sceneryShown, sceneryFrom         portrait.Space
	sceneryFromColors                 portrait.Scenery
	sceneryFromPlate                  *ui.Bitmap
	sceneryFadeActive                 *ui.Signal[bool]
	sceneryAnimCmd                    *ui.Signal[animCmd]
	sceneryTick                       *ui.Signal[uint64]
}

type animCmd struct {
	seq   uint64
	value float32
	jump  bool
}

func sendAnimCmd(sig *ui.Signal[animCmd], value float32, jump bool) {
	if sig == nil {
		return
	}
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

func (s *Shell) ensureSignals() {
	if s.WindowID == "" {
		s.WindowID = "shell"
	}
	if s.queries == nil {
		s.queries = map[string]string{}
	}
	if s.drills == nil {
		s.drills = map[string]string{}
	}
	if s.openCheckpoints == nil {
		s.openCheckpoints = map[string]bool{}
	}
	if s.selectedOutline == nil {
		s.selectedOutline = map[string]int{}
	}
	if s.leftWidth == 0 {
		s.leftWidth = portrait.Shell.SidebarWidth
	}
	if s.rightWidth == 0 {
		s.rightWidth = portrait.Shell.ResearchWidth
	}
	if s.outlineSig == nil {
		s.outlineSig = ui.NewSignal(s.outline)
		s.navFocusSig = ui.NewSignal(s.navFocus)
		s.openDrawerSig = ui.NewSignal(s.openDrawer)
		s.hideSidebarSig = ui.NewSignal(s.hideSidebar)
		s.researchRequestedSig = ui.NewSignal(s.researchRequested)
		s.filterOpenSig = ui.NewSignal(s.filterOpen)
		s.filterFocusSig = ui.NewSignal(s.filterFocus)
		s.checkpointsSig = ui.NewSignal(s.checkpoints)
		s.settingsOpenSig = ui.NewSignal(s.settingsOpen)
		s.workspaceMenuSig = ui.NewSignal(s.workspaceMenu)
		s.homeFocusSig = ui.NewSignal(s.homeFocus)
		s.showCoverSig = ui.NewSignal(s.homeCover)
		s.settingsTabSig = ui.NewSignal(s.settingsTab)
		s.settingsQuerySig = ui.NewSignal(s.settingsQuery)
		s.settingsPluginRowSig = ui.NewSignal(s.settingsPluginRow)
		s.settingsSectionFocusSig = ui.NewSignal(s.settingsSectionFocus)
		s.settingsFocusSig = ui.NewSignal(s.settingsFocus)
		s.settingsResetOpenSig = ui.NewSignal(s.settingsResetOpen)
		s.activeIDSig = ui.NewSignal(s.activeID)
		s.querySig = ui.NewSignal(s.query)
		s.tabFocusSig = ui.NewSignal(s.tabFocus)
		s.tabScrollSig = ui.NewSignal(s.tabScroll)
		if s.documentCapsuleGroup == "" {
			s.documentCapsuleGroup = "documents"
		}
		s.documentCapsuleGroupSig = ui.NewSignal(s.documentCapsuleGroup)
		s.leftWidthSig = ui.NewSignal(s.leftWidth)
		s.rightWidthSig = ui.NewSignal(s.rightWidth)
		s.docsSplitSig = ui.NewSignal(s.docsSplit)
		s.drillTick = ui.NewSignal(uint64(0))
		s.virtualFocusTick = ui.NewSignal(uint64(0))
		s.selectedOutlineTick = ui.NewSignal(uint64(0))
		s.sidebarDockedSig = ui.NewSignal(s.sidebarDocked)
		s.researchDockedSig = ui.NewSignal(s.researchDocked)
		s.openingEnabledSig = ui.NewSignal(s.openingEnabled)
		s.openingPlateSig = ui.NewSignal(s.openingPlate)
		s.sidebarArtworkSig = ui.NewSignal(s.sidebarArtwork)
		s.sidebarReliefSig = ui.NewSignal(s.sidebarRelief)
		s.artTick = ui.NewSignal(uint64(0))
		s.thumbTick = ui.NewSignal(uint64(0))
		s.plateAwaitingSig = ui.NewSignal(s.plateAwaiting)
		s.coverPlateSig = ui.NewSignal[*ui.Bitmap](nil)
		s.plateTick = ui.NewSignal(uint64(0))
		s.workspaceCoverEnabledSig = ui.NewSignal(s.workspaceCoverEnabled)
		s.workspaceCoverSig = ui.NewSignal(s.workspaceCover)
		s.homeEntryPhaseSig = ui.NewSignal(s.homeEntryPhase)
		s.homeEntryPlateSig = ui.NewSignal(s.homeEntryPlate)
		s.sceneryFadeActive = ui.NewSignal(false)
		s.sceneryTick = ui.NewSignal(uint64(0))
		s.leftAnimCmd = ui.NewSignal(animCmd{})
		s.rightAnimCmd = ui.NewSignal(animCmd{})
		s.sceneryAnimCmd = ui.NewSignal(animCmd{})
		s.homeEntryAnimCmd = ui.NewSignal(animCmd{})
		s.welcomeSettingsFocusSig = ui.NewSignal(false)
	}
	s.command.ensureSignals()
	s.ready = true
}

func (s *Shell) isSettingsOpen() bool {
	if s.settingsOpenSig != nil {
		return s.settingsOpenSig.Peek()
	}
	return s.settingsOpen
}

func (s *Shell) setOutline(v bool) {
	s.outline = v
	if s.outlineSig != nil {
		s.outlineSig.Set(v)
	}
}

func (s *Shell) setHideSidebar(v bool) {
	s.hideSidebar = v
	if s.hideSidebarSig != nil {
		s.hideSidebarSig.Set(v)
	}
}

func (s *Shell) setFilterOpen(v bool) {
	s.filterOpen = v
	if s.filterOpenSig != nil {
		s.filterOpenSig.Set(v)
	}
}

func (s *Shell) setQuery(v string) {
	s.query = v
	if s.querySig != nil {
		s.querySig.Set(v)
	}
}

func (s *Shell) setCheckpoints(v bool) {
	s.checkpoints = v
	if s.checkpointsSig != nil {
		s.checkpointsSig.Set(v)
	}
}

func (s *Shell) setDocumentCapsuleGroup(v string) {
	s.documentCapsuleGroup = v
	if s.documentCapsuleGroupSig != nil {
		s.documentCapsuleGroupSig.Set(v)
	}
}

func (s *Shell) bumpPlateTick() {
	if s.plateTick != nil {
		s.plateTick.Update(func(v uint64) uint64 { return v + 1 })
	}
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

func (s *Shell) Mount(state *ShellState, a Actions, slots Slots) {
	c := ui.Current()
	s.ensureSignals()
	s.state = state
	s.actions = a
	s.slots = slots

	s.mountedCtx = c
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

	var syncRev uint64
	ui.Watch(func() uint64 {
		_ = state.Page.Get()
		_ = state.Workspace.Get()
		_ = state.Preferences.Get()
		_ = state.Feynman.Get()
		_ = state.Git.Get()
		_ = state.GenUI.Get()
		_ = state.Message.Get()
		_ = state.Spaces.Get()
		_ = state.Appearance.Get()
		_ = portrait.TokensOf(c).Dark
		_ = c.Preferences()
		_ = s.settingsOpenSig.Get()
		_ = s.hideSidebarSig.Get()
		_ = s.researchRequestedSig.Get()
		_ = s.openDrawerSig.Get()
		_ = s.plateTick.Get()
		_ = s.artTick.Get()
		_ = s.homeEntryPhaseSig.Get()
		_ = winSize.Get()
		syncRev++
		return syncRev
	}, func(_, prev uint64) {
		if s.mountedCtx != c {
			return
		}
		s.syncShellState(c, state, a, winSize.Peek(), prev == 0)
	})

	ui.Watch(sceneryAnim.Get, func(op, _ float32) {
		if s.mountedCtx != c || !s.sceneryPhase.active() {
			return
		}
		s.sceneryOpacity = op
		if op <= 0 && sceneryAnim.Settled() {
			s.clearSceneryFade()
		}
	})

	ui.Watch(homeEntryAnim.Get, func(op, _ float32) {
		if s.mountedCtx != c || !s.homeEntryPhase.active() {
			return
		}
		s.homeEntryOpacity = op
		if op <= 0 && homeEntryAnim.Settled() {
			s.finishHomeWorkspaceEntry()
		}
	})

	ui.Watch(rightAnim.Get, func(v, _ float32) {
		if s.mountedCtx != c {
			return
		}
		if s.researchDocked && v >= 0.999 || !s.researchDocked && v <= 0.001 {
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
		if doc.ViewMode == "markdown" {
			a.SetMode("preview")
		} else {
			a.SetMode("markdown")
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
		if !s.commandOpenedAt.IsZero() && s.commandOpenedAt.Equal(c.Now()) {
			return
		}
		s.toggleCommand(a)
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() {
		if !s.commandOpenedAt.IsZero() && s.commandOpenedAt.Equal(c.Now()) {
			return
		}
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
		if s.settingsQuerySig.Peek() != "" {
			s.settingsQuery = ""
			s.settingsQuerySig.Set("")
		} else {
			s.closeSettings()
		}
	})

	translucentFn := func() bool {
		tok := portrait.TokensOf(c)
		app := state.Appearance.Get()
		return vibrancy.Get() && !portrait.Opaque() && app.IsDark(tok.Dark) == tok.Dark
	}
	ui.Effect(func() {
		if translucentFn() {
			c.Root().Style(style.Background(style.Transparent))
		}
	})

	root := themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(style.Width(style.Fill), style.Height(style.Fill))
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputKeyDown && ev.Mods == ui.Cmd && (ev.Key == ui.KeyK || ev.Key == ui.KeyT) && !s.command.visible() {
			s.commandOpenedAt = c.Now()
			s.toggleCommand(a)
		}
	})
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
				_ = s.sceneryTick.Get()
				translucent := translucentFn()
				if s.showCoverSig.Get() {
					if s.coverPlateSig.Get() != nil {
						sp := s.currentSpace()
						tok := portrait.Resolve(sp, portrait.TokensOf(c).Dark)
						return tok.Space.Scenery(tok.Dark).Attr(false)
					}
					return ui.GradientFill(nil)
				}
				if s.sceneryFadeActive.Get() && s.sceneryFromPlate == nil {
					op := sceneryAnim.Get()
					if op > 0 {
						return s.sceneryFromColors.Mix(s.sceneryShown.Scenery(s.dark), 1-op).Attr(translucent)
					}
				}
				sp := s.currentSpace()
				tok := portrait.Resolve(sp, portrait.TokensOf(c).Dark)
				return tok.Space.Scenery(tok.Dark).Attr(translucent)
			}),
		)
		scenery.Children(func() {
			ui.Show(func() bool {
				return !s.showCoverSig.Get() && s.sceneryFadeActive.Get() && s.sceneryFromPlate != nil && sceneryAnim.Get() > 0
			}, func() {
				from := s.sceneryFrom
				fromDark := s.sceneryFromDark
				ui.Box().Key("scenery-fade").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.ZIndex(-1),
					from.Scenery(fromDark).Attr(false),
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
				if s.showCoverSig.Get() {
					return bodyCover
				}
				if s.settingsOpenSig.Get() {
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

func (s *Shell) syncShellState(c *ui.Context, state *ShellState, a Actions, sz ui.Size, initial bool) {
	w := state.Workspace.Peek()
	page := state.Page.Peek()
	w.Page = page
	prefs := state.Preferences.Peek()
	feynman := state.Feynman.Peek()
	gitOn := state.Git.Peek()
	genui := state.GenUI.Peek()
	msg := state.Message.Peek()
	space := s.currentSpacePeek()
	s.dark = portrait.TokensOf(c).Dark

	s.syncResearchPreference(prefs[researchHiddenPreference])

	if w.HomePresentationPending {
		s.holdHomeWorkspaceEntry()
	}
	if s.windowPage != page {
		prevPage := s.windowPage
		s.windowPage = page
		if s.windowPage == workspace.WindowPageHome {
			s.homeFocus = true
			s.homeFocusSig.Set(true)
			s.showDrawer(drawerClosed)
			s.workspaceMenu = false
			s.workspaceMenuSig.Set(false)
			s.setCheckpoints(false)
			s.closeSettings()
			s.settingsReturnFocus = ui.Element{}
			if s.command.visible() {
				s.closeCommand(a)
			}
		} else if prevPage == workspace.WindowPageHome {
			s.sidebarInstant = true
		}
	}
	if s.workspaceID != w.Root {
		s.workspaceID = w.Root
		s.setQuery(s.queries[w.Root])
		if s.command.visible() {
			s.closeCommand(a)
		}
		s.setFilterOpen(s.query != "")
		if !s.pendingActivation.revealsTabs() {
			s.pendingActivation = nil
		}
		s.setDocumentCapsuleGroup("")
	}
	if s.activeID != w.ActiveID {
		intent := s.pendingActivation
		matches := intent.matches(w)
		previous := s.activeID
		if previous == "" || matches && intent.source == fromDocuments && !c.KeyboardInput() {
			s.setDocumentCapsuleGroup("documents")
		} else {
			s.setDocumentCapsuleGroup("")
		}
		s.pendingActivation = nil
		if s.activeID != "" {
			s.openCheckpoints[s.activeID] = s.checkpoints
		}
		s.activeID = w.ActiveID
		s.activeIDSig.Set(s.activeID)
		if previous == "" || matches && intent.revealsTabs() {
			s.tabScroll = s.activeID
			s.tabScrollSig.Set(s.activeID)
		}
		s.closeDrawer(drawerNavigation)
		s.setCheckpoints(s.openCheckpoints[s.activeID])
	}
	s.history = slices.DeleteFunc(s.history, func(id string) bool {
		return !slices.ContainsFunc(w.Documents, func(d workspace.DocumentInfo) bool { return d.ID == id })
	})
	if s.activeID != "" && (len(s.history) == 0 || s.history[0] != s.activeID) {
		s.history = append([]string{s.activeID}, slices.DeleteFunc(s.history, func(id string) bool { return id == s.activeID })...)
	}

	width, height := sz.Width, sz.Height
	if width >= sidebarDocksAt && s.openDrawer == drawerNavigation || width >= researchDocksAt && s.openDrawer == drawerResearch {
		s.showDrawer(drawerClosed)
		c.DisableAnimations()
	}
	if width < researchDocksAt || !feynman || s.isSettingsOpen() || page == workspace.WindowPageHome {
		s.researchMotion = false
	}
	if !gitOn {
		s.setCheckpoints(false)
	}
	if s.plateStore != nil && s.plateStore != s.Plates {
		s.releasePlates()
	}
	if s.commandShortcut {
		s.commandShortcut = false
		s.toggleCommand(a)
	}

	openNow := s.isSettingsOpen()
	returning := s.settingsVisible && !openNow
	s.settingsEntering = !s.settingsVisible && openNow
	if s.settingsEntering {
		s.captureSettingsFocus(a)
		s.workspaceMenu = false
		s.workspaceMenuSig.Set(false)
		if s.shownPlate != nil || s.sceneryFromPlate != nil {
			s.clearSceneryFade()
		}
		s.shownPlate = nil
		s.plateAwaiting = false
		s.plateAwaitingSig.Set(false)
	}
	if returning {
		s.sidebarInstant = true
		if s.settingsReturnHomeSettings && s.windowPage == workspace.WindowPageHome {
			s.welcomeSettingsFocusSig.Set(true)
		} else if s.settingsReturnEditor && s.activeID == s.settingsReturnDocument {
			c.Post(func() {
				if a.CommandFocus != nil {
					if el := a.CommandFocus(); el != nil && el.Valid() {
						el.Focus()
					}
				}
			})
		} else if s.settingsReturnFocus.Valid() && s.activeID == s.settingsReturnDocument {
			s.settingsReturnFocus.Focus()
		} else if s.windowPage == workspace.WindowPageHome {
			s.homeFocus = true
			s.homeFocusSig.Set(true)
		}
		s.settingsReturnHomeSettings = false
		s.settingsReturnEditor = false
		s.settingsReturnFocus = ui.Element{}
	}
	if s.settingsVisible != openNow {
		s.settingsVisible = openNow
		if s.onSettingsChange != nil {
			s.onSettingsChange(openNow)
		}
	}
	if !openNow && s.thumbStore != nil {
		s.thumbStore.CancelThumbnails(s.WindowID)
		s.thumbStore = nil
	}

	wide := width >= sidebarDocksAt
	if s.wideReady && wide != s.lastWide {
		s.sidebarInstant = true
	}
	s.wideReady, s.lastWide = true, wide
	research := feynman && page != workspace.WindowPageHome && s.researchRequested
	if research && width < researchDocksAt && s.openDrawer != drawerNavigation {
		s.showDrawer(drawerResearch)
	} else {
		s.closeDrawer(drawerResearch)
	}
	sidebarDocked, researchDocked := wide && !s.hideSidebar, research && width >= researchDocksAt
	if initial || sidebarDocked != s.sidebarDocked {
		s.sidebarDocked = sidebarDocked
		s.sidebarDockedSig.Set(sidebarDocked)
		target := float32(0)
		if sidebarDocked {
			target = 1
		}
		sendAnimCmd(s.leftAnimCmd, target, initial || s.sidebarInstant || !portrait.Animates(false))
		s.sidebarInstant = false
	}
	if initial || researchDocked != s.researchDocked {
		s.researchDocked = researchDocked
		s.researchDockedSig.Set(researchDocked)
		target := float32(0)
		if researchDocked {
			target = 1
		}
		sendAnimCmd(s.rightAnimCmd, target, initial || !s.researchMotion || !portrait.Animates(false))
	}

	doc := activeDocument(w)
	s.workspaceCoverEnabled = s.wantsWorkspaceCover(w, prefs, doc)
	s.workspaceCoverEnabledSig.Set(s.workspaceCoverEnabled)
	s.workspaceCover = nil
	if !s.workspaceCoverEnabled || s.artRequest.store != s.Plates || s.artRequest.space != space.Name || s.artRequest.dark != s.dark {
		s.workspaceThumbLimit = ui.Point{}
	}
	if page == workspace.WindowPageWorkspace {
		s.prepareHomeWorkspaceEntry(c, space)
	} else if s.homeEntryPlate != nil {
		if page == workspace.WindowPageHome {
			s.clearHomeWorkspaceEntry()
		} else {
			s.releasePlates()
		}
	} else if s.homeEntryPhase != entryIdle && (page != workspace.WindowPageHome || s.homeEntryPhase.active()) {
		s.clearHomeWorkspaceEntry()
	}

	var coverPlate *ui.Bitmap
	showCover := false
	s.plateAwaiting = false
	switch {
	case page == workspace.WindowPageHome && !s.settingsVisible && msg == "" && w.RestoreError == "":
		coverPlate = s.welcomePlate(c, space, width, height)
		showCover = coverPlate != nil || s.plateAwaiting
	case s.workspaceCoverEnabled:
		if s.workspaceThumbLimit.X == 0 {
			s.workspaceCover = s.loadFullPlate(c, space)
		}
	case page == workspace.WindowPageHome && s.settingsVisible:
		if s.plateStore != nil {
			s.plateStore.SetWindowActive(s.WindowID)
		}
	case s.homeEntryPhase == entryIdle:
		s.releasePlates()
	}
	s.plateAwaitingSig.Set(s.plateAwaiting)
	s.coverPlateSig.Set(coverPlate)
	s.workspaceCoverSig.Set(s.workspaceCover)
	if showCover && !s.homeCover && !returning {
		s.homeFocus = true
		s.homeFocusSig.Set(true)
	}
	s.homeCover = showCover
	s.showCoverSig.Set(showCover)
	if page != workspace.WindowPageHome && s.homeEntryPhase == entryIdle {
		s.shownPlate, s.sceneryFromPlate = nil, nil
	}
	s.syncWorkspaceArt(c, page, space, doc, genui, prefs)

	if showCover {
		if coverPlate == nil {
			s.shownPlate = nil
			s.clearSceneryFade()
		}
		s.syncScenery(c, space, coverPlate)
		s.syncWindowActivePlates(space, coverPlate)
	} else {
		s.syncScenery(c, space, nil)
		if !s.settingsVisible {
			s.syncWindowActivePlates(space, s.workspaceCover)
		}
	}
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
	if s.settingsOpenSig != nil {
		s.settingsOpenSig.Set(true)
	}
}

func (s *Shell) closeSettings() {
	s.settingsOpen, s.settingsResetOpen = false, false
	s.settingsEditing, s.settingsFocus = false, false
	if s.settingsOpenSig != nil {
		s.settingsOpenSig.Set(false)
	}
	if s.settingsResetOpenSig != nil {
		s.settingsResetOpenSig.Set(false)
	}
	if s.settingsFocusSig != nil {
		s.settingsFocusSig.Set(false)
	}
}

func (s *Shell) captureSettingsFocus(a Actions) {
	s.settingsReturnDocument = s.activeID
	s.settingsReturnHomeSettings = s.welcomeSettings.Valid() && s.welcomeSettings.Focused()
	s.settingsReturnEditor = false
	if a.CommandFocus != nil {
		if el := a.CommandFocus(); el != nil && el.Valid() && el.Focused() {
			s.settingsReturnEditor = true
			s.settingsReturnFocus = *el
			return
		}
	}
	elements := []ui.Element{s.sidebarSettings, s.welcomeSettings, s.command.trigger, s.filterReturn, s.rightToggle, s.leftToggle}
	for _, el := range elements {
		if el.Valid() && el.Focused() {
			s.settingsReturnFocus = el
			return
		}
	}
	if a.CommandFocus != nil && s.windowPage != workspace.WindowPageHome {
		if el := a.CommandFocus(); el != nil && el.Valid() && s.activeID != "" {
			s.settingsReturnEditor = true
			s.settingsReturnFocus = *el
		}
	}
}

func (s *Shell) selectSettingsPage(route string) {
	s.settingsTab, s.settingsQuery = route, ""
	s.settingsPluginRow = ""
	s.settingsSectionFocus = true
	if s.settingsTabSig != nil {
		s.settingsTabSig.Set(route)
	}
	if s.settingsQuerySig != nil {
		s.settingsQuerySig.Set("")
	}
	if s.settingsPluginRowSig != nil {
		s.settingsPluginRowSig.Set("")
	}
	if s.settingsSectionFocusSig != nil {
		s.settingsSectionFocusSig.Set(true)
	}
}

func (s *Shell) drillTo(root, dir string) {
	if s.drills == nil {
		s.drills = map[string]string{}
	}
	if root == "" || dir == "" || dir == root {
		delete(s.drills, root)
	} else {
		s.drills[root] = dir
	}
	if s.drillTick != nil {
		s.drillTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func themed(t func() *ui.Theme) ui.Element {
	return ui.Themed(t).Style(style.Background(portrait.Clear))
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
	store.PrefetchThumbnails(s.WindowID, s.dark, func() {
		c.Post(func() {
			if s.thumbTick != nil {
				s.thumbTick.Update(func(v uint64) uint64 { return v + 1 })
			}
		})
	})
	return store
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
	if s.spaceKeys.Live() || s.leftKeys.Live() || s.rightKeys.Live() {
		keyboard = true
	}
	if !portrait.Animates(keyboard) || s.dark != s.sceneryShownDark || s.plateAwaiting {
		s.clearSceneryFade()
		s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
		return
	}
	if !s.sceneryPhase.active() {
		s.sceneryFrom, s.sceneryFromDark, s.sceneryFromPlate = s.sceneryShown, s.sceneryShownDark, s.shownPlate
		s.sceneryFromColors = s.sceneryShown.Scenery(s.sceneryShownDark)
	} else if plate == nil && s.shownPlate == nil && s.sceneryFromPlate == nil {
		s.sceneryFromColors = s.sceneryColors()
		s.sceneryPhase = sceneryFadeStart
	}
	s.sceneryPhase = s.sceneryPhase.beginFade()
	s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
	if s.sceneryAnimCmd != nil {
		sendAnimCmd(s.sceneryAnimCmd, 1, true)
		s.sceneryOpacity = 1
		s.sceneryFadeActive.Set(true)
		c.After(0, func() {
			if s.sceneryPhase == sceneryFadeStart {
				s.sceneryPhase = s.sceneryPhase.step()
				sendAnimCmd(s.sceneryAnimCmd, 0, false)
			}
		})
	}
	if s.sceneryTick != nil {
		s.sceneryTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (s *Shell) sceneryColors() portrait.Scenery {
	return s.sceneryFromColors.Mix(s.sceneryShown.Scenery(s.dark), 1-s.sceneryOpacity)
}

func (s *Shell) clearSceneryFade() {
	s.sceneryPhase = s.sceneryPhase.clear()
	s.sceneryOpacity = 0
	s.sceneryFrom = portrait.Space{}
	s.sceneryFromDark = false
	s.sceneryFromColors = portrait.Scenery{}
	s.sceneryFromPlate = nil
	sendAnimCmd(s.sceneryAnimCmd, 0, true)
	if s.sceneryFadeActive != nil {
		s.sceneryFadeActive.Set(false)
	}
	if s.sceneryTick != nil {
		s.sceneryTick.Update(func(v uint64) uint64 { return v + 1 })
	}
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
		if s.researchRequestedSig != nil {
			s.researchRequestedSig.Set(s.researchRequested)
		}
	}
}

func (s *Shell) setResearchRequested(a Actions, show bool) {
	s.researchRequested = show
	if s.researchRequestedSig != nil {
		s.researchRequestedSig.Set(show)
	}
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
		s.setHideSidebar(!s.hideSidebar)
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
		return !s.settingsOpenSig.Get() && s.openDrawerSig.Get() == kind
	}, func(want, prev bool) {
		if want && !prev {
			drawerKeyboard.Set(keys.Live() || c.KeyboardInput())
		}
		drawerOpen.Set(want)
	})

	ui.Watch(drawerOpen.Get, func(open, prev bool) {
		if !open && prev && !s.settingsOpenSig.Peek() {
			anchor := s.rightToggle
			if left {
				anchor = s.leftToggle
			}
			if anchor.Valid() {
				anchor.Focus()
			}
			if s.openDrawer == kind {
				s.closeDrawer(kind)
				if !left {
					s.setResearchRequested(a, false)
				}
			}
		}
	})

	edge := portrait.Shell.DrawerEdge
	sz0 := winSize.Peek()
	pref0 := s.rightWidth
	if left {
		pref0 = s.leftWidth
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
					prefW := s.rightWidthSig.Get()
					if left {
						prefW = s.leftWidthSig.Get()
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
