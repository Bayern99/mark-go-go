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

type Shell struct {
	Plates   *plates.Store
	WindowID string

	ready, outline, navFocus                       bool
	leftOpen, rightOpen, hideResearch, hideSidebar bool
	filterOpen, filterFocus                        bool
	focusedTab, dark                               bool
	checkpoints                                    bool
	settingsOpen, workspaceMenu                    bool
	windowPage                                     workspace.WindowPage
	homeFocus, homeRightOpen, homeCover            bool
	settingsResetKeys                              portrait.KeyTrigger
	settingsVisible, settingsEntering              bool
	settingsReturnFocus                            *ui.Handle
	settingsReturnDocument                         string
	settingsSearchFocus                            ui.Handle
	sidebarSettings, welcomeSettings               ui.Handle
	settingsTab, settingsQuery                     string
	settingsPluginRow                              string
	settingsSectionFocus                           bool
	settingsMatchedQuery                           string
	settingsMatchedPages                           []string
	settingsSubmitQuery                            string
	settingsFocus, settingsEditing                 bool
	settingsResetOpen                              bool
	settingsResetID                                string
	settingsReset, settingsResults                 ui.Handle
	settingsNav                                    map[string]*ui.Handle
	command                                        commandBar
	commandShortcut                                bool
	workspaceID, activeID, query, tabFocus         string
	tabScroll                                      string
	pendingActivation                              *activationIntent
	documentCapsuleGroup                           string
	filterReturn                                   ui.Handle
	history                                        []string
	leftWidth, rightWidth, docsSplit               float32
	sidebarDragOvershoot, docsSplitShown           float32
	leftToggle, rightToggle                        ui.Handle
	leftKeys, rightKeys, checkpointsKeys           portrait.KeyTrigger
	queries                                        map[string]string
	drills                                         map[string]string
	scrolls                                        map[string]*ui.ScrollState
	lists                                          map[string]*ui.ListState
	virtualFocus                                   map[string]string
	navCache                                       navEntriesCache
	tabCacheDocs                                   []tabDocKey
	tabCacheLabels                                 map[string]string
	spaceMetaRoot                                  string
	spaceMetaTotal                                 int
	spaceMetaText                                  string
	thumbWarmStore                                 *plates.Store
	thumbWarmMask                                  uint8
	drawModel                                      Model
	drawActions                                    Actions
	openCheckpoints                                map[string]bool
	selectedOutline                                map[string]int
	sidebarDocked, researchDocked                  bool
	sidebarShown, sidebarEdge                      float32
	sidebarInstant, wideReady, lastWide            bool
	sidebarAnimating                               bool
	settle                                         int
	plate                                          plateState
	plateSlotHeld                                  bool
	plateAwaiting                                  bool
	platePainted, plateReleased, shownPlate        *ui.Bitmap
	homeEntryPending, homeEntryKeyboard            bool
	homeEntryHold                                  bool

	homeEntryPhase   sceneryPhase
	homeEntryOpacity float32
	homeEntrySpace   portrait.Space
	homeEntryDark    bool
	homeEntryPlate   *ui.Bitmap

	spaceKeyboard                     bool
	spaceKeys                         portrait.KeyTrigger
	sceneryPhase                      sceneryPhase
	sceneryShownDark, sceneryFromDark bool
	sceneryOpacity                    float32
	sceneryShown, sceneryFrom         portrait.Space
	sceneryFromPlate                  *ui.Bitmap
}

type welcomePlateResult struct {
	key plates.Key
	ok  bool
}

type sidebarMotionKey struct{}

type sceneryFadeKey struct{}

const (
	sidebarDocksAt  = 641
	researchDocksAt = 1180
)

func (s *Shell) Draw(c *ui.Context, m Model, a Actions, slots Slots) {
	s.drawModel = m
	s.drawActions = a
	defer func() {
		s.drawModel = Model{}
		s.drawActions = Actions{}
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
			s.homeRightOpen = s.rightOpen
			s.leftOpen, s.rightOpen = false, false
			s.workspaceMenu, s.checkpoints = false, false
			s.closeSettings()
			s.settingsReturnFocus = nil
			if s.command.visible() {
				s.closeCommand(a)
			}
		} else {
			s.rightOpen = s.homeRightOpen
			s.homeRightOpen = false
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
		s.leftOpen, s.checkpoints = false, s.openCheckpoints[s.activeID]
	}
	s.history = slices.DeleteFunc(s.history, func(id string) bool {
		return !slices.ContainsFunc(m.Workspace.Documents, func(d workspace.DocumentInfo) bool { return d.ID == id })
	})
	if s.activeID != "" && (len(s.history) == 0 || s.history[0] != s.activeID) {
		s.history = append([]string{s.activeID}, slices.DeleteFunc(s.history, func(id string) bool { return id == s.activeID })...)
	}
	width, height := c.Size()
	if width >= sidebarDocksAt {
		s.leftOpen = false
	}
	if width >= researchDocksAt || !m.Feynman {
		s.rightOpen = false
	}
	if !m.Git {
		s.checkpoints = false
	}
	doc := activeDocument(m.Workspace)
	if m.Workspace.Page != workspace.WindowPageHome && !s.homeEntryPending && !s.homeEntryHold && !s.homeEntryPhase.active() && (s.plateSlotHeld || s.plate.phase == plateLoading) {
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
	if !s.settingsOpen && c.Shortcut(ui.Cmd|ui.Alt, ui.Key0) && m.Feynman {
		s.toggleResearch(width)
		if width >= researchDocksAt {
			s.persistResearch(a)
		}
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
		s.clearSceneryFade()
		s.shownPlate = nil
		s.plateAwaiting = false
	}
	if returning {
		c.Invalidate()
		s.sidebarInstant = true
		if s.windowPage == workspace.WindowPageHome {
			s.homeFocus = true
		} else if s.settingsReturnFocus != nil && s.activeID == s.settingsReturnDocument {
			s.settingsReturnFocus.Focus(c)
		}
		s.settingsReturnFocus = nil
	}
	s.settingsVisible = s.settingsOpen
	wide := width >= sidebarDocksAt
	if s.wideReady && wide != s.lastWide {
		s.sidebarInstant = true
	}
	s.wideReady, s.lastWide = true, wide
	sidebarDocked, researchDocked := wide && !s.hideSidebar, m.Feynman && !s.hideResearch && width >= researchDocksAt
	if researchDocked != s.researchDocked {
		s.settle = 1
	}
	s.sidebarDocked, s.researchDocked = sidebarDocked, researchDocked
	if s.settle > 0 {
		s.settle--
		c.Invalidate()
	}
	systemDark := c.Theme().Dark
	s.dark = m.Appearance.IsDark(systemDark)
	if m.Workspace.Page == workspace.WindowPageWorkspace {
		s.prepareHomeWorkspaceEntry(c, m)
	} else {
		s.homeEntryPending = false
		s.homeEntryHold = false
		if s.homeEntryPhase.active() {
			s.releasePlates()
		}
	}
	portrait.Use(spaceOf(m), s.dark)
	if s.settingsVisible && s.Plates != nil && s.settingsTab != "appearance" {
		s.warmAppearanceThumbs(s.dark)
	}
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
	if !s.settingsVisible {
		if m.Workspace.Page == workspace.WindowPageHome && m.Message == "" && m.Workspace.RestoreError == "" {
			coverPlate = s.welcomePlate(c, m, width, height)
		} else if !s.homeEntryPhase.active() && !s.homeEntryHold {
			s.releasePlates()
		}
	}
	if coverPlate != nil && !s.homeCover {
		s.homeFocus = true
	}
	s.homeCover = coverPlate != nil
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
			if coverPlate != nil {
				s.syncScenery(c, spaceOf(m), coverPlate)
				s.stepSceneryFade(scenery)
				s.syncWindowActivePlates(spaceOf(m), coverPlate)
				spaceOf(m).Paint(scenery, false)
				s.welcomeStage(c, m, a, coverPlate, width, height)
				return
			}
			s.syncScenery(c, spaceOf(m), nil)
			sceneryOpacity := s.stepSceneryFade(scenery)
			homeEntryOpacity := s.stepHomeWorkspaceEntry(scenery)
			if !s.settingsVisible {
				s.syncWindowActivePlates(spaceOf(m), nil)
			}
			spaceOf(m).Paint(scenery, translucent)
			if sceneryOpacity > 0 {
				veil := ui.Box(c.Key("scenery-fade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
				s.sceneryFrom.Paint(veil, translucent && s.sceneryFromPlate == nil)
				veil.Opacity(sceneryOpacity)
			}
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
			target := float32(0)
			if s.sidebarDocked {
				target = 1
			}
			var progress float32
			if s.sidebarInstant || !portrait.Animates(c, false) {
				progress = scenery.Jump(sidebarMotionKey{}, target)
				s.sidebarInstant = false
			} else {
				progress = scenery.AnimateTo(sidebarMotionKey{}, target, portrait.DrawerSpring())
			}
			settledHidden := !s.sidebarDocked && progress <= 0.001
			settledDocked := s.sidebarDocked && progress >= 0.999
			animating := !settledHidden && !settledDocked
			s.sidebarAnimating = animating
			if settledHidden {
				progress = 0
			} else if settledDocked {
				progress = 1
			}
			room := width - 2*portrait.Shell.PageInset
			maxLeft := min(portrait.Shell.SidebarMax, room-portrait.Shell.PageMin)
			left := clamp(s.leftWidth, portrait.Shell.SidebarMin, maxLeft)
			right := clamp(s.rightWidth, portrait.Shell.ResearchMin, min(portrait.Shell.ResearchMax, width*0.56))
			if (s.sidebarDocked || progress > 0) && s.researchDocked {
				maxLeft = min(maxLeft, max(portrait.Shell.SidebarMin, room-portrait.Shell.PageMin-right-16))
				left = min(left, maxLeft)
				right = min(right, max(portrait.Shell.ResearchMin, room-portrait.Shell.PageMin-left-16))
			}
			shownWidth := (left + 1) * progress
			if settledHidden {
				shownWidth = 0
			} else if settledDocked {
				shownWidth = left + 1
			}
			s.sidebarShown = shownWidth
			inset := portrait.Shell.PageInset
			edge := inset - (inset/2)*progress
			s.sidebarEdge = edge

			remaining := max(0, width-shownWidth)
			first := remaining
			pageRightInset := inset
			if s.researchDocked {
				first = remaining - right - 1
				pageRightInset = inset / 2
			}
			stage := func() {
				themed(c, t).Fill().MinWidth(0).Children(func() {
					if m.Message != "" || m.Workspace.RestoreError != "" {
						ui.Column(c).FillWidth().Padding(inset, inset, 0, edge).Gap(inset).Children(func() {
							if m.Message != "" {
								portrait.Alert(c, portrait.Tones.Danger, m.Message, "")
							}
							if m.Workspace.RestoreError != "" {
								portrait.Alert(c, portrait.Tones.Danger, m.Workspace.RestoreError, "")
							}
						})
					}
					page := func() { s.page(c, doc, m, a, slots) }
					if !s.researchDocked {
						ui.Column(c).Grow(1).MinHeight(0).FillWidth().Padding(inset, inset, inset, edge).Children(page)
						return
					}
					quietSplit(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
						if ui.Split(c.Key("research-split"), &first,
							func() { themed(c, t).Fill().Padding(inset, pageRightInset, inset, edge).Children(page) },
							func() {
								themed(c, t).Fill().Padding(inset, inset, inset, inset/2).Children(func() { s.research(c, slots, true) })
							}).Fill().SplitReset(remaining - portrait.Shell.ResearchWidth - 1).Changed() {
							s.rightWidth = clamp(remaining-first-1, portrait.Shell.ResearchMin, min(portrait.Shell.ResearchMax, width*0.56))
						}
					})
				})
			}
			sidebarSlotW := min(left, shownWidth)
			dividerW := max(0, shownWidth-left)
			ui.Row(c.Key("library-shell")).Fill().AlignItems(ui.Stretch).Children(func() {
				slot := ui.Box(c.Key("sidebar-slot")).Width(sidebarSlotW).FillHeight().Shrink(0).Clip()
				if !s.sidebarDocked {
					slot.AccessHidden(true).IgnoreInput(true)
				}
				var sidebarPane ui.Element
				if !settledHidden {
					slot.Children(func() {
						sidebarPane = themed(c, t).Width(left).FillHeight().Absolute().Top(0).Left(sidebarSlotW - left)
						sidebarPane.Children(func() {
							s.sidebar(c, &s.drawModel, &s.drawActions, true)
						})
					})
				}
				div := ui.Box(c.Key("library-divider")).Width(dividerW).FillHeight().Shrink(0)
				if settledDocked {
					div.Focusable().Role(ui.RoleSplitter).Label("Divider")
				} else {
					div.AccessHidden(true).IgnoreInput(true)
				}
				ui.Box(c.Key("stage-slot")).Grow(1).MinWidth(0).FillHeight().Clip().Children(stage)
				if settledDocked {
					grip := float32(6)
					handle := ui.Box(c.Key("library-divider-handle")).Absolute().Top(0).Bottom(0).Left(left - (grip-1)/2).Width(grip).Cursor(ui.CursorResizeEW).ZIndex(1)
					dx, _, held := handle.Dragged()
					changed := false
					if div.Focused() {
						step := float32(10)
						if div.Shortcut(0, ui.KeyLeft) {
							if next := clamp(left-step, portrait.Shell.SidebarMin, maxLeft); next != s.leftWidth {
								s.leftWidth = next
								changed = true
							}
						}
						if div.Shortcut(0, ui.KeyRight) {
							if next := clamp(left+step, portrait.Shell.SidebarMin, maxLeft); next != s.leftWidth {
								s.leftWidth = next
								changed = true
							}
						}
					}
					if handle.DoubleClicked() {
						div.Focus()
						s.sidebarDragOvershoot = 0
						if s.leftWidth != portrait.Shell.SidebarWidth {
							s.leftWidth = portrait.Shell.SidebarWidth
							changed = true
						}
					} else if held {
						div.Focus()
						if dx != 0 {
							if c.Direction() == ui.RightToLeft {
								dx = -dx
							}
							want := left + dx + s.sidebarDragOvershoot
							clamped := clamp(want, portrait.Shell.SidebarMin, maxLeft)
							s.sidebarDragOvershoot = want - clamped
							if clamped != s.leftWidth {
								s.leftWidth = clamped
								changed = true
							}
						}
					} else {
						s.sidebarDragOvershoot = 0
						if handle.Clicked() {
							div.Focus()
						}
					}
					if held || handle.Hovered() {
						div.Background(portrait.Colors.Accent)
					}
					if changed {
						newLeft := clamp(s.leftWidth, portrait.Shell.SidebarMin, maxLeft)
						slot.Width(newLeft)
						if sidebarPane.Valid() {
							sidebarPane.Width(newLeft).Left(0)
						}
						handle.Left(newLeft - (grip-1)/2)
						s.sidebarShown = newLeft + 1
						c.Invalidate()
					}
				} else {
					s.sidebarDragOvershoot = 0
				}
			})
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

func quietSplit(c *ui.Context) ui.Element {
	return themed(c, portrait.QuietThemePtr())
}

func (s *Shell) warmAppearanceThumbs(dark bool) {
	store := s.Plates
	bit := uint8(1)
	if dark {
		bit = 2
	}
	if s.thumbWarmStore != store {
		s.thumbWarmStore = store
		s.thumbWarmMask = 0
	}
	if s.thumbWarmMask&bit != 0 {
		return
	}
	s.thumbWarmMask |= bit
	go func() {
		for _, space := range portrait.Spaces {
			store.Thumb(space, dark)
		}
	}()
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
	}
	s.sceneryPhase = s.sceneryPhase.beginFade()
	s.sceneryShown, s.sceneryShownDark, s.shownPlate = space, s.dark, plate
}

func (s *Shell) stepSceneryFade(host ui.Element) float32 {
	if !s.sceneryPhase.active() {
		s.sceneryOpacity = 0
		return 0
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
		return 0
	}
	s.sceneryOpacity = opacity
	return opacity
}

func (s *Shell) clearSceneryFade() {
	s.sceneryPhase = s.sceneryPhase.clear()
	s.sceneryOpacity = 0
	s.sceneryFrom = portrait.Space{}
	s.sceneryFromDark = false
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

func (s *Shell) persistResearch(a Actions) {
	value := ""
	if s.hideResearch {
		value = "on"
	}
	setPreference(a, researchHiddenPreference, value)
}

func (s *Shell) toggleResearch(width float32) {
	if width < researchDocksAt {
		s.rightOpen = !s.rightOpen
		s.leftOpen = false
	} else {
		s.hideResearch = !s.hideResearch
	}
}

func (s *Shell) toggleSidebar(width float32) {
	if width < sidebarDocksAt {
		s.leftOpen = !s.leftOpen
		s.rightOpen = false
	} else {
		s.hideSidebar = !s.hideSidebar
	}
}

func (s *Shell) drawer(c *ui.Context, left bool, width, height float32, m Model, a Actions, slots Slots, returning bool) {
	open, anchor, name, keys := &s.rightOpen, &s.rightToggle, "Research", &s.rightKeys
	if left {
		open, anchor, name, keys = &s.leftOpen, &s.leftToggle, "Navigation", &s.leftKeys
	}
	keyboard := keys.Live(c) || returning
	if !*open {
		return
	}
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
	panel := portrait.DialogShell(c, name+" drawer", open, portrait.DialogSpec{
		Label: name, Width: w, Height: tall, Margin: edge, Top: edge, Radius: portrait.Radii.XL,
		PlainScrim: true, Drawer: true, DrawerRight: !left, DrawerMotion: slide, Keyboard: keyboard, OriginX: origin,
	}, func() {
		ui.Row(c).Padding(edge, portrait.Form.PadX, portrait.Form.PopoverGap, portrait.Form.PadX+portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
			if left {
				portrait.PanelTitle(c, name).Grow(1)
			} else {
				ui.Row(c).Grow(1)
			}
			close := portrait.QuietIconButton(c, portrait.IconX, "Close "+name)
			close.AutoFocus()
			if close.Clicked() {
				*open = false
				anchor.Focus(c)
			}
		})
		if c.Shortcut(ui.Cmd, ui.KeyComma) {
			s.OpenSettings("")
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
}

func (s *Shell) research(c *ui.Context, slots Slots, docked bool) {
	panel(c, docked).Role(ui.RoleComplementary).Label("Feynman research").Children(func() {
		if slots.Research != nil {
			slots.Research(c)
		}
	})
}
