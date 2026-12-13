package nativeui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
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

var (
	sidebarRootBaseStyle = style.Of(
		style.Grow(1), style.MinHeight(collapsible), style.Width(style.Fill), style.MinWidth(0), style.Gap(6),
	)
	sidebarDockedPadStyle   = style.Padding(portrait.Shell.PageInset, portrait.Shell.PageInset/2, portrait.Shell.PageInset, portrait.Shell.PageInset)
	sidebarUndockedPadStyle = style.Padding(portrait.Shell.PageInset/2, portrait.Shell.PageInset, portrait.Shell.PageInset, portrait.Shell.PageInset)
	navRowBaseStyle         = style.Of(
		style.Width(style.Fill),
		style.MinHeight(portrait.Sizes.Regular),
		style.Padding(4, 8),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
	)
	navRowInnerStyle = style.Of(
		style.Width(style.Fill),
		style.Gap(7),
		style.Align(style.Center),
		style.ZIndex(1),
	)
	navTitleColStyle = style.Of(style.MinWidth(0), style.Grow(1), style.Align(style.Start))
	navTitleBase     = style.Of(portrait.Type.Meta.Attr(), style.SingleLine(true), style.MinWidth(0), style.Ellipsis("…"))
	navExcerptBase   = style.Of(portrait.Type.Meta.Attr(), style.MaxLines(2), style.Ellipsis("…"))
	navTrailingBadge = style.Of(style.NoShrink(true), style.Radius(portrait.Radii.XS), style.Padding(0, portrait.Form.HelpGap))
	navTrailingText  = style.Of(portrait.Type.Meta.Attr(), style.FontFeatures("tnum"))
)

func (s *Shell) sidebar(a Actions, docked bool) {
	c := ui.Current()
	side := ui.Column().Role(ui.RoleNavigation).Label("Workspace navigation").Style(
		sidebarRootBaseStyle,
		style.ZIndex(0),
		style.Dynamic(func() style.Attr {
			if s.homeEntryPhaseSig.Get().active() {
				tok := portrait.Resolve(s.homeEntrySpace, portrait.TokensOf(c).Dark)
				return tok.Space.Scenery(tok.Dark).Attr(false)
			}
			return ui.GradientFill(nil)
		}),
	)
	if docked {
		side.Style(sidebarDockedPadStyle)
	} else {
		side.Style(sidebarUndockedPadStyle)
	}
	side.Children(func() {
		if docked {
			ui.Row().Style(style.Height(portrait.Shell.PageBar)).DragWindow()
		}
		s.space(a)
		s.commandField(a)
		ui.Column().Key("nav-stack").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible), style.Gap(0)).Children(func() {
			s.docsFilesSplit(a, docked)
		})
		type sceneryArtKey struct {
			enabled bool
			space   string
			relief  *ui.Bitmap
			listH   int
		}
		ui.DynamicOn(func() sceneryArtKey {
			if !s.hasSidebarScenery(c, docked) {
				return sceneryArtKey{}
			}
			var listH int
			if s.sidebarArtList.Valid() {
				listH = int(s.sidebarArtList.Size().Get().Height)
			}
			return sceneryArtKey{
				enabled: true,
				space:   s.currentSpace().Name,
				relief:  s.sidebarReliefSig.Get(),
				listH:   listH,
			}
		}, func(k sceneryArtKey) {
			if !k.enabled || k.relief == nil || !s.sidebarArtList.Valid() {
				return
			}
			sp, _ := portrait.SpaceNamed(k.space)
			portrait.SidebarScenery(sp, k.relief, s.sidebarArtList)
		})
		s.sidebarFooter(a)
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

func (s *Shell) docsFilesSplit(a Actions, docked bool) {
	c := ui.Current()
	winSize := c.Size()
	minHeight := portrait.Shell.Row
	maxHeightFn := func() float32 {
		return float32(documentsFitRows(winSize.Get().Height, docked)) * minHeight
	}
	shownFn := func() float32 {
		h := winSize.Get().Height
		pref := s.docsSplitSig.Get()
		if pref > 0 {
			return clamp(pref, minHeight, maxHeightFn())
		}
		return documentsScrollHeight(h, docked)
	}
	chosenFn := func() float32 {
		return documentsChosenHeight(winSize.Get().Height, docked, s.docsSplitSig.Get())
	}

	ui.Column().Key("docs-split").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(collapsible)).Children(func() {
		paneMin := func() float32 { return portrait.TokensOf(c).QuietTheme.Space(10) }
		documents := themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Key("documents-pane").Style(
			style.Width(style.Fill),
			style.Overflow(style.Clip),
			style.Height(func() style.Length { return style.Px(shownFn()) }),
			style.MinHeight(func() style.Length { return style.Px(min(shownFn(), paneMin())) }),
		)
		documents.Children(func() {
			s.documents(a, chosenFn)
		})

		divider := ui.Box().Key("documents-divider").Style(
			style.Width(style.Fill), style.Height(documentsDividerHeight()), style.NoShrink(true), style.ZIndex(1),
		).Focusable().Role(ui.RoleSplitter).Label("Divider").Step(splitterStep)
		ui.Effect(func() {
			divider.Range(float64(minHeight), float64(maxHeightFn()), float64(shownFn()))
		})
		divider.Children(func() {
			handle := ui.Box().Key("documents-divider-handle").Style(
				style.Width(style.Fill), style.Height(style.Fill), style.Cursor(style.CursorResizeNS),
			)
			s.bindSplitter(divider, handle, splitterSpec{
				preferred: s.docsSplitSig.Peek,
				shown:     shownFn,
				min:       func() float32 { return minHeight },
				max:       maxHeightFn,
				reset:     0,
				direction: func() float32 { return 1 },
				vertical:  true,
				onChange: func(v float32) {
					s.docsSplit = v
					s.docsSplitSig.Set(v)
				},
				onCommit: func(v float32) {
					s.docsSplit = v
					s.docsSplitSig.Set(v)
					if s.onSplitCommit != nil {
						s.onSplitCommit()
					}
				},
				onCancel: func(v float32) {
					s.docsSplit = v
					s.docsSplitSig.Set(v)
				},
			})
		})

		files := themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Key("files-pane").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(func() style.Length { return style.Px(paneMin()) }),
			style.Overflow(style.ClipY),
		)
		files.Children(func() {
			ui.Column().Key("files-area").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible), style.Gap(6)).Children(func() {
				s.navHeader(a)
				ui.Show(s.outlineSig, func() {
					s.outlineList(a, docked)
				}, func() {
					s.files(a, docked)
				})
			})
		})
	})
}

func (s *Shell) recordActivation(source activationSource, documentID, path string) {
	s.pendingActivation = &activationIntent{source: source, documentID: documentID, path: path}
	if documentID != "" && documentID == s.activeID {
		if s.pendingActivation.revealsTabs() {
			s.tabScroll = documentID
			if s.tabScrollSig != nil {
				s.tabScrollSig.Set(documentID)
			}
		}
		s.pendingActivation = nil
		s.setDocumentCapsuleGroup("")
	}
}

var navViewTitles = [2]string{"Files", "Outline"}

func (s *Shell) navHeader(a Actions) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
		portrait.Track("navigation", func(t *portrait.Segments) {
			for _, title := range navViewTitles {
				outline := title == "Outline"
				selected := func() bool { return s.outlineSig.Get() == outline }
				button := t.Segment(title, title, selected).Style(style.Grow(1))
				button.OnClick(func() {
					s.setOutline(outline)
				})
				button.OnKey(func(ev ui.KeyEvent) bool {
					if ev.Mods != 0 {
						return false
					}
					if ev.Key == ui.KeyLeft || ev.Key == ui.KeyRight {
						s.setOutline(!outline)
						s.navFocusSig.Set(true)
						return true
					}
					return false
				})
				ui.Effect(func() {
					if s.navFocusSig.Get() && selected() {
						button.Focus()
						ui.Current().Post(func() { s.navFocusSig.Set(false) })
					}
				})
			}
		}).Label("Navigation views").Style(style.Grow(1))

		ui.Show(func() bool {
			return !s.outlineSig.Get() && s.state.Workspace.Get().Kind == "folder"
		}, func() {
			c := ui.Current()
			active := func() bool {
				return s.filterOpenSig.Get() || strings.TrimSpace(s.querySig.Get()) != ""
			}
			toggle := portrait.ButtonWith("", "Filter files", portrait.ButtonSpec{
				Look:    portrait.Quiet,
				Size:    portrait.Sizes.Regular,
				Leading: portrait.IconFunnel,
			}).Key("toggle-filter").Expanded(active).Style(
				style.Dynamic(func() style.Attr {
					if active() {
						return portrait.TokensOf(c).Materials.GlassCapsule.Attr()
					}
					return style.Attr{}
				}),
			)
			toggle.OnClick(func() {
				root := s.state.Workspace.Peek().Root
				if active() {
					s.setFilterOpen(false)
					if s.query != "" {
						s.setQuery("")
						delete(s.queries, root)
						if a.Filter != nil {
							a.Filter("")
						}
					}
				} else {
					s.setFilterOpen(true)
					s.filterFocusSig.Set(true)
				}
			})
		})
	})
}

var (
	commandFieldBaseStyle = style.Of(
		style.Width(style.Fill),
		style.Height(portrait.Shell.Row),
		style.Padding(0, 10),
		style.Gap(8),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
	)
	spaceSwitcherBaseStyle = style.Of(
		style.Width(style.Fill),
		style.Height(portrait.Shell.Row),
		style.Padding(0, 8),
		style.Gap(8),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
	)
)

func (s *Shell) commandField(a Actions) {
	c := ui.Current()
	s.command.ensureSignals()
	visible := func() bool { return s.command.open.Get() }
	field := ui.ButtonBase().Key("command field").Label("Search or run a command").Expanded(visible).Ref(&s.command.trigger).
		Style(
			commandFieldBaseStyle,
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				base := tok.Materials.Sunken.Attr()
				if visible() {
					return base
				}
				return style.Of(base, style.Hover(tok.Materials.Row.Attr()))
			}),
		)
	field.Children(func() {
		portrait.Glyph(portrait.IconMagnifyingGlass, portrait.IconSizes.S, style.Palette.TextMuted).Style(
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
		)
		ui.Text("Search or jump to…").Style(
			portrait.Type.UI.Attr(),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
			style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
		)
		shortcutKbd(ui.Cmd, "K").AccessHidden(true)
	})
	field.OnClick(func() {
		s.toggleCommand(a)
	})
}

func (s *Shell) space(a Actions) {
	c := ui.Current()
	nameFn := func() string {
		if n := s.state.Workspace.Get().Name; n != "" {
			return n
		}
		return "Untitled"
	}
	metaFn := func() string {
		w := s.state.Workspace.Get()
		if w.Kind != "folder" {
			return "Untitled window"
		}
		total := s.state.Navigation.Get().Total
		if s.spaceMetaText == "" || s.spaceMetaRoot != w.Root || s.spaceMetaTotal != total {
			s.spaceMetaRoot = w.Root
			s.spaceMetaTotal = total
			s.spaceMetaText = fmt.Sprintf("%s · %d files", w.Root, total)
		}
		return s.spaceMetaText
	}
	switcher := portrait.Menu(s.workspaceMenuSig, func(menu *portrait.MenuBuilder) {
		w := s.state.Workspace.Peek()
		var current string
		menu.Section("Workspaces")
		for _, root := range w.Workspaces {
			root := root
			selected := root.Root == w.Root
			if selected {
				current = root.ID
			}
			menu.Check(portrait.MenuItemSpec{Label: root.Name, Icon: portrait.IconFolder}, selected).OnClick(func() {
				if a.ActivateWorkspace != nil {
					a.ActivateWorkspace(root.ID)
				}
			})
		}
		menu.Separator()
		menu.Item(portrait.MenuItemSpec{Label: "Show Home", Icon: portrait.IconArrowLeft}).OnClick(func() {
			if a.ShowHome != nil {
				a.ShowHome()
			}
		})
		menu.Item(portrait.MenuItemSpec{Label: "Open Folder…", Icon: portrait.IconFolderOpen, Shortcut: shortcutKeys(ui.Cmd|ui.Shift, "O")}).OnClick(func() {
			if a.OpenFolder != nil {
				a.OpenFolder()
			}
		})
		if w.Kind == "folder" && current != "" {
			curID := current
			menu.Item(portrait.MenuItemSpec{Label: "Close Workspace", Icon: portrait.IconFolderMinus}).OnClick(func() {
				if a.CloseWorkspace == nil {
					return
				}
				cur := s.state.Workspace.Peek()
				for _, root := range cur.Workspaces {
					if root.Root == cur.Root && root.ID != "" {
						a.CloseWorkspace(root.ID)
						return
					}
				}
				a.CloseWorkspace(curID)
			})
		}
		menu.Separator()
		menu.Item(portrait.MenuItemSpec{Label: "Settings…", Icon: portrait.IconGear, Shortcut: shortcutKeys(ui.Cmd, ",")}).OnClick(func() {
			s.OpenSettings("")
		})
	})
	switcher.Label("Switch workspace").Value(nameFn).Style(
		spaceSwitcherBaseStyle,
		portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
			return style.Hover(style.Background(tok.Materials.GlassHover))
		}),
	)
	dynamicTooltip(switcher, metaFn)
	switcher.Children(func() {
		ui.Box().Style(
			style.Width(portrait.Shell.Swatch), style.Height(portrait.Shell.Swatch), style.Radius(portrait.Radii.XS), style.NoShrink(true),
			style.Dynamic(func() style.Attr {
				sp := s.currentSpace()
				sc := sp.In(portrait.TokensOf(c).Dark)
				return ui.GradientFill(ui.LinearGradient{From: sc.Mark.Mix(sc.Paper, 0.28), To: sc.Mark, Angle: 160})
			}),
		).AccessHidden(true)
		ui.Text(nameFn).TruncateMiddle().Style(
			portrait.Shell.WorkspaceName.Attr(), style.FontWeight(600),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1),
		)
		ui.Row().Style(style.Grow(1))
		portrait.Glyph(portrait.IconCaretDown, portrait.IconSizes.XS, style.Palette.TextMuted).Style(
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
		)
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

func (s *Shell) drawOutlineRow(section workspace.Section, outlineGroup string, activeStart func() (int, bool), a Actions) ui.Element {
	selected := func() bool {
		start, ok := activeStart()
		return ok && section.Start == start
	}
	weight := 400
	baseInk := func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }
	if section.Level <= 1 {
		weight = 600
		baseInk = func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }
	} else if section.Level == 2 {
		weight = 500
		baseInk = func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }
	}
	row := navRow(navItem{
		key:      fmt.Sprintf("heading-%d", section.Start),
		title:    section.Heading,
		selected: selected,
		icon:     portrait.IconHash,
		group:    outlineGroup,
		weight:   weight,
		inkFn:    baseInk,
		role:     ui.RoleRow,
		currentFn: func() ui.AccessCurrent {
			if selected() {
				return ui.CurrentLocation
			}
			return ui.CurrentNone
		},
	})
	row.OnClick(func() {
		activeID := s.state.Workspace.Peek().ActiveID
		if s.selectedOutline == nil {
			s.selectedOutline = map[string]int{}
		}
		s.selectedOutline[activeID] = section.Start
		s.selectedOutlineTick.Update(func(v uint64) uint64 { return v + 1 })
		s.closeDrawer(drawerNavigation)
		if a.Reveal != nil {
			a.Reveal(section.Start)
		}
	})
	return row
}

func (s *Shell) bindVirtualRowNav(listKey string, scrollTo func(int), scrollToEnd func(), row ui.Element, indexFn func() int, total func() int, keyAt func(int) string) {
	c := ui.Current()
	ui.Effect(func() {
		_ = s.virtualFocusTick.Get()
		myKey := keyAt(indexFn())
		if s.virtualFocus != nil && s.virtualFocus[listKey] == myKey {
			row.Focus()
			c.Post(func() {
				if s.virtualFocus != nil && s.virtualFocus[listKey] == myKey {
					delete(s.virtualFocus, listKey)
				}
			})
		}
	})
	row.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		n := total()
		if n == 0 {
			return false
		}
		index := indexFn()
		target := -1
		switch ev.Key {
		case ui.KeyHome:
			target = 0
			scrollTo(0)
		case ui.KeyEnd:
			target = n - 1
			scrollToEnd()
		case ui.KeyDown:
			if index+1 < n {
				target = index + 1
				scrollTo(target)
			}
		case ui.KeyUp:
			if index > 0 {
				target = index - 1
				scrollTo(target)
			}
		}
		if target >= 0 {
			if s.virtualFocus == nil {
				s.virtualFocus = map[string]string{}
			}
			s.virtualFocus[listKey] = keyAt(target)
			s.virtualFocusTick.Update(func(v uint64) uint64 { return v + 1 })
			return true
		}
		return false
	})
}

func (s *Shell) outlineList(a Actions, docked bool) {
	activeStart := func() (int, bool) {
		_ = s.selectedOutlineTick.Get()
		sections := s.state.Sections.Get()
		if s.state.HasDocumentOffset.Get() {
			return activeSectionStart(sections, s.state.DocumentOffset.Get())
		}
		activeID := s.state.Workspace.Get().ActiveID
		if s.selectedOutline != nil {
			if start, ok := s.selectedOutline[activeID]; ok {
				return start, true
			}
		}
		return -1, false
	}
	type outlineModeKey struct {
		activeID string
		virtual  bool
	}
	ui.DynamicOn(func() outlineModeKey {
		return outlineModeKey{
			activeID: s.state.Workspace.Get().ActiveID,
			virtual:  len(s.state.Sections.Get()) > sidebarVirtualThreshold,
		}
	}, func(k outlineModeKey) {
		outlineGroup := "outline:" + k.activeID
		scroll := s.scrollState(outlineGroup)
		if k.virtual {
			var list *ui.ListElement[workspace.Section, int]
			list = ui.List(s.state.Sections, func(sec workspace.Section) int { return sec.Start }, func(sec workspace.Section, r ui.ListRow) {
				row := s.drawOutlineRow(sec, outlineGroup, activeStart, a)
				s.bindVirtualRowNav(
					outlineGroup,
					func(i int) { list.ScrollTo(i, style.Start) },
					func() { list.ScrollToEnd() },
					row, r.Index,
					func() int { return len(s.state.Sections.Peek()) },
					func(i int) string {
						secs := s.state.Sections.Peek()
						if i < 0 || i >= len(secs) {
							return ""
						}
						return fmt.Sprintf("heading-%d", secs[i].Start)
					},
				)
			}).Role(ui.RoleTree).Label("Document outline").RowHeight(portrait.Sizes.Regular).
				Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible))
			list.Key(outlineGroup).TrackScroll(scroll)
			applyScrollEdgeMask(list.Element, 180, scroll)
			return
		}
		s.sidebarList(docked, func() ui.Element {
			sv := ui.ScrollView().Key(outlineGroup).Role(ui.RoleTree).FocusGroup(ui.Vertical).TrackScroll(scroll).Label("Document outline").
				Style(style.Width(style.Fill), style.MinHeight(collapsible))
			applyScrollEdgeMask(sv, 180, scroll)
			sv.Children(func() {
				ui.For(s.state.Sections, func(sec workspace.Section) int { return sec.Start }, func(sec workspace.Section) {
					s.drawOutlineRow(sec, outlineGroup, activeStart, a)
				})
				ui.Show(func() bool { return len(s.state.Sections.Get()) == 0 }, func() {
					sidebarNote("No headings")
				})
			})
			return sv
		})
	})
}

func (s *Shell) hasSidebarScenery(c *ui.Context, docked bool) bool {
	prefs := c.Preferences()
	return docked && s.sidebarArtworkSig.Get() && s.sidebarReliefSig.Get() != nil && !prefs.HighContrast && !prefs.ReduceTransparency
}

func (s *Shell) sidebarList(docked bool, list func() ui.Element) {
	c := ui.Current()
	ui.Column().Key("sidebar-list").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible)).Children(func() {
		view := list()
		view.Ref(&s.sidebarArtList).Style(style.Dynamic(func() style.Attr {
			if s.hasSidebarScenery(c, docked) {
				return style.Grow(0)
			}
			return style.Grow(1)
		}))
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

func (s *Shell) drawNavEntryByID(a Actions, visibleMemo *ui.Memo[[]workspace.NavEntry], id string) ui.Element {
	lookup := func(track bool) workspace.NavEntry {
		var entries []workspace.NavEntry
		if track {
			entries = visibleMemo.Get()
		} else {
			entries = visibleMemo.Peek()
		}
		for _, e := range entries {
			if e.ID == id {
				return e
			}
		}
		return workspace.NavEntry{ID: id}
	}
	initial := lookup(false)
	folder := initial.Kind == "folder"
	detail := initial.Parent
	if detail == "" {
		detail = initial.Path
	}
	status := stateLabel(initial.Edited, initial.Conflict, initial.Deleted, false, false)
	if status != "" {
		detail = status
	}
	trailing := ""
	var trailingColorFn func(*portrait.Tokens) style.Color
	if folder {
		detail = fmt.Sprintf("%d files", initial.MarkdownCount)
		trailing = fmt.Sprint(initial.MarkdownCount)
	} else if status != "" {
		trailing = status
		if initial.Conflict || initial.Deleted {
			trailingColorFn = func(tok *portrait.Tokens) style.Color { return tok.Colors.Danger }
		} else if initial.Edited {
			trailingColorFn = func(tok *portrait.Tokens) style.Color { return tok.Colors.Warn }
		}
	}
	icon := portrait.IconFileText
	if folder {
		icon = portrait.IconFolder
	}
	selected := func() bool {
		e := lookup(true)
		return e.DocumentID != "" && e.DocumentID == s.activeIDSig.Get()
	}
	button := navRow(navItem{
		key:             id,
		title:           initial.Name,
		detail:          detail,
		trailing:        trailing,
		trailingColorFn: trailingColorFn,
		chevron:         folder,
		selected:        selected,
		icon:            icon,
		echo:            true,
	})
	if folder {
		button.Expanded(func() bool { return lookup(true).FolderState == workspace.FolderOpen })
	}
	contextOpen := ui.NewSignal(false)
	portrait.OpenContextMenu(button, contextOpen).Popup(func(menu *portrait.MenuBuilder) {
		entry := lookup(false)
		menu.Item(portrait.MenuItemSpec{Label: "Open", Icon: icon}).OnClick(func() {
			w := s.state.Workspace.Peek()
			e := lookup(false)
			if folder {
				s.drillTo(w.Root, e.Path)
			} else if e.DocumentID != "" && a.Activate != nil {
				s.recordActivation(fromFiles, e.DocumentID, e.Path)
				a.Activate(e.DocumentID)
			} else if a.OpenPath != nil {
				s.recordActivation(fromFiles, e.DocumentID, e.Path)
				a.OpenPath(e.Path, -1)
			}
		})
		if entry.DocumentID != "" {
			menu.Item(portrait.MenuItemSpec{Label: "Close Document", Icon: portrait.IconX}).OnClick(func() {
				e := lookup(false)
				if a.CloseDocument != nil && e.DocumentID != "" {
					s.pendingActivation = nil
					s.setDocumentCapsuleGroup("")
					a.CloseDocument(e.DocumentID)
				}
			})
		}
	})
	button.OnClick(func() {
		w := s.state.Workspace.Peek()
		entry := lookup(false)
		if !folder {
			button.Focus()
		}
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
	})
	return button
}

func (s *Shell) drawNavEntry(a Actions, entry workspace.NavEntry) ui.Element {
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
	var trailingColorFn func(*portrait.Tokens) style.Color
	if folder {
		detail = fmt.Sprintf("%d files", entry.MarkdownCount)
		trailing = fmt.Sprint(entry.MarkdownCount)
	} else if status != "" {
		trailing = status
		if entry.Conflict || entry.Deleted {
			trailingColorFn = func(tok *portrait.Tokens) style.Color { return tok.Colors.Danger }
		} else if entry.Edited {
			trailingColorFn = func(tok *portrait.Tokens) style.Color { return tok.Colors.Warn }
		}
	}
	icon := portrait.IconFileText
	if folder {
		icon = portrait.IconFolder
	}
	selected := func() bool {
		return entry.DocumentID != "" && entry.DocumentID == s.activeIDSig.Get()
	}
	button := navRow(navItem{
		key:             entry.ID,
		title:           entry.Name,
		detail:          detail,
		trailing:        trailing,
		trailingColorFn: trailingColorFn,
		chevron:         folder,
		selected:        selected,
		icon:            icon,
		echo:            true,
	})
	if folder {
		button.Expanded(entry.FolderState == workspace.FolderOpen)
	}
	contextOpen := ui.NewSignal(false)
	portrait.OpenContextMenu(button, contextOpen).Popup(func(menu *portrait.MenuBuilder) {
		menu.Item(portrait.MenuItemSpec{Label: "Open", Icon: icon}).OnClick(func() {
			w := s.state.Workspace.Peek()
			if folder {
				s.drillTo(w.Root, entry.Path)
			} else if entry.DocumentID != "" && a.Activate != nil {
				s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
				a.Activate(entry.DocumentID)
			} else if a.OpenPath != nil {
				s.recordActivation(fromFiles, entry.DocumentID, entry.Path)
				a.OpenPath(entry.Path, -1)
			}
		})
		if entry.DocumentID != "" {
			menu.Item(portrait.MenuItemSpec{Label: "Close Document", Icon: portrait.IconX}).OnClick(func() {
				if a.CloseDocument != nil {
					s.pendingActivation = nil
					s.setDocumentCapsuleGroup("")
					a.CloseDocument(entry.DocumentID)
				}
			})
		}
	})
	button.OnClick(func() {
		w := s.state.Workspace.Peek()
		if !folder {
			button.Focus()
		}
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
	})
	return button
}

func (s *Shell) drillAncestors(root, name, dir string) {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." {
		return
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	rootName := name
	if rootName == "" {
		rootName = filepath.Base(root)
	}
	ui.Column().Key("drill-ancestors").Style(
		style.Width(style.Fill), style.Gap(1), style.Padding(0, 0, 4, 0),
		style.BorderWidth(0, 0, 1, 0),
		portrait.BorderColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
	).Children(func() {
		ancestorButton := func(key, label, target string) {
			b := ui.ButtonBase().Key(key).Group().Label("Go to "+label).Style(
				style.Width(style.Fill), style.Height(portrait.Sizes.Compact), style.Padding(0, 8), style.Gap(4),
				style.Radius(portrait.Radii.S), style.Align(style.Center), style.Justify(style.Start),
				portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
					return style.Hover(style.Background(tok.Materials.GlassHover))
				}),
			)
			inkStyle := portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
				return style.Of(style.TextColor(tok.Colors.Ink2), style.GroupHover(style.TextColor(tok.Colors.Ink)))
			})
			b.Children(func() {
				portrait.Glyph(portrait.IconCaretLeft, portrait.Type.Meta.Size, style.Palette.TextMuted).Style(style.NoShrink(true), inkStyle)
				ui.Text(label).TruncateMiddle().Style(navTitleBase, inkStyle)
			})
			b.OnClick(func() {
				s.drillTo(root, target)
			})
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
		ui.Row().Key("anc-current").Style(
			style.Width(style.Fill), style.Height(portrait.Sizes.Compact), style.Padding(0, 8), style.Gap(6), style.Align(style.Center),
		).Children(func() {
			portrait.Glyph(portrait.IconFolderOpen, portrait.Type.Small.Size, style.Palette.Text).Style(
				style.NoShrink(true),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			)
			ui.Text(current).TruncateMiddle().Style(
				navTitleBase, style.FontWeight(600),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			)
		})
	})
}

func (s *Shell) files(a Actions, docked bool) {
	c := ui.Current()
	showFilter := func() bool {
		return s.state.Workspace.Get().Kind == "folder" && (s.filterOpenSig.Get() || strings.TrimSpace(s.querySig.Get()) != "")
	}
	ui.Show(showFilter, func() {
		ui.DynamicOn(func() string { return s.state.Workspace.Get().Root }, func(root string) {
			field := portrait.SearchField(s.querySig, portrait.SearchSpec{
				Label: "Filter files and headings", Placeholder: "Filter files and headings",
				ClearLabel: "Clear filter", Size: portrait.Sizes.Regular,
				OnClear: func() {
					s.query = ""
					delete(s.queries, root)
					if a.Filter != nil {
						a.Filter("")
					}
				},
			})
			field.Frame().Key("filter-field:" + root)
			filter := field.Input()
			filter.Ref(&s.filterReturn)
			ui.Effect(func() {
				if s.filterFocusSig.Get() {
					filter.Focus()
					c.Post(func() { s.filterFocusSig.Set(false) })
				}
			})
			filter.OnChange(func() {
				q := s.querySig.Peek()
				s.query = q
				s.queries[root] = q
				if a.Filter != nil {
					a.Filter(q)
				}
			})
			filter.OnTextKey(func(key ui.TextKey) bool {
				if key.Key != ui.KeyEscape {
					return false
				}
				s.setFilterOpen(false)
				if key.Text() != "" {
					key.SetText("")
					s.setQuery("")
					delete(s.queries, root)
					if a.Filter != nil {
						a.Filter("")
					}
				}
				return true
			})
		})
	})

	visibleMemo := ui.NewMemoFunc(func() []workspace.NavEntry {
		_ = s.drillTick.Get()
		w := s.state.Workspace.Get()
		nav := s.state.Navigation.Get()
		if w.Kind != "folder" || strings.TrimSpace(s.querySig.Get()) != "" {
			return nil
		}
		dir := s.currentDir(w.Root)
		indices := s.visibleNavIndices(w.Root, dir, nav.Entries)
		if dir != "" && len(indices) == 0 && len(nav.Entries) > 0 {
			hasDir := slices.ContainsFunc(nav.Entries, func(e workspace.NavEntry) bool { return e.Kind == "folder" && filepath.Clean(e.Path) == dir })
			if !hasDir {
				indices = s.visibleNavIndices(w.Root, "", nav.Entries)
			}
		}
		out := make([]workspace.NavEntry, len(indices))
		for i, idx := range indices {
			out[i] = nav.Entries[idx]
		}
		return out
	}, slices.Equal)

	ui.Watch(func() bool {
		_ = s.drillTick.Get()
		w := s.state.Workspace.Get()
		nav := s.state.Navigation.Get()
		if w.Kind != "folder" {
			return false
		}
		dir := s.currentDir(w.Root)
		if dir == "" || len(nav.Entries) == 0 {
			return false
		}
		indices := s.visibleNavIndices(w.Root, dir, nav.Entries)
		if len(indices) > 0 {
			return false
		}
		return !slices.ContainsFunc(nav.Entries, func(e workspace.NavEntry) bool { return e.Kind == "folder" && filepath.Clean(e.Path) == dir })
	}, func(stale, _ bool) {
		if stale {
			s.drillTo(s.state.Workspace.Peek().Root, "")
		}
	})

	visibleIDs := ui.NewMemoFunc(func() []string {
		entries := visibleMemo.Get()
		ids := make([]string, len(entries))
		for i, e := range entries {
			ids[i] = e.ID
		}
		return ids
	}, slices.Equal)

	type filesModeKey struct {
		kind    string
		root    string
		dir     string
		hasQ    bool
		virtual bool
	}
	ui.DynamicOn(func() filesModeKey {
		_ = s.drillTick.Get()
		w := s.state.Workspace.Get()
		hasQ := strings.TrimSpace(s.querySig.Get()) != ""
		dir := ""
		virtual := false
		if w.Kind == "folder" && !hasQ {
			dir = s.currentDir(w.Root)
			virtual = len(visibleMemo.Get()) > sidebarVirtualThreshold
		}
		return filesModeKey{kind: w.Kind, root: w.Root, dir: dir, hasQ: hasQ, virtual: virtual}
	}, func(k filesModeKey) {
		scrollKey := portrait.JoinKey(portrait.JoinKey("workspace:", k.root), portrait.JoinKey(":", k.dir))
		if k.hasQ {
			scrollKey = portrait.JoinKey("filter:", k.root)
		}
		scroll := s.scrollState(scrollKey)
		if !k.hasQ && k.kind == "folder" {
			if k.virtual {
				if k.dir != "" {
					s.drillAncestors(k.root, s.state.Workspace.Peek().Name, k.dir)
				}
				var list *ui.ListElement[workspace.NavEntry, string]
				list = ui.List(visibleMemo, func(e workspace.NavEntry) string { return e.ID }, func(entry workspace.NavEntry, r ui.ListRow) {
					row := s.drawNavEntry(a, entry)
					s.bindVirtualRowNav(
						scrollKey,
						func(i int) { list.ScrollTo(i, style.Start) },
						func() { list.ScrollToEnd() },
						row, r.Index,
						func() int { return len(visibleMemo.Peek()) },
						func(i int) string {
							entries := visibleMemo.Peek()
							if i < 0 || i >= len(entries) {
								return ""
							}
							return entries[i].ID
						},
					)
				}).Role(ui.RoleTree).Label("Workspace files").RowHeight(portrait.Sizes.Regular).
					Style(
						style.Grow(1), style.MinHeight(collapsible), style.Width(style.Fill),
						style.Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset),
					)
				list.Key(portrait.BoxKey(scrollKey)).TrackScroll(scroll)
				applyScrollEdgeMask(list.Element, 180, scroll)
				s.navIndexStatus(false)
				return
			}
			s.sidebarList(docked && !s.filterOpenSig.Peek(), func() ui.Element {
				sv := ui.ScrollView().Key(portrait.BoxKey(scrollKey)).Role(ui.RoleTree).FocusGroup(ui.Vertical).Label("Workspace files").TrackScroll(scroll).
					Style(
						style.MinHeight(collapsible), style.Width(style.Fill),
						style.Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset),
					)
				applyScrollEdgeMask(sv, 180, scroll)
				sv.Children(func() {
					if k.dir != "" {
						s.drillAncestors(k.root, s.state.Workspace.Peek().Name, k.dir)
					}
					ui.For(visibleIDs, func(id string) string { return id }, func(id string) {
						s.drawNavEntryByID(a, visibleMemo, id)
					})
					s.navIndexStatus(true)
				})
				return sv
			})
			return
		}
		sv := ui.ScrollView().Key(scrollKey).Role(ui.RoleTree).FocusGroup(ui.Vertical).Label("Workspace files").TrackScroll(scroll).
			Style(
				style.Grow(1), style.MinHeight(collapsible), style.Width(style.Fill),
				style.Padding(scrollContentInset, scrollContentInset, portrait.Sizes.Regular, scrollContentInset),
			)
		applyScrollEdgeMask(sv, 180, scroll)
		sv.Children(func() {
			if k.hasQ {
				ui.Dynamic(func() {
					query := strings.TrimSpace(s.querySig.Get())
					search := s.state.Search.Get()
					if query != search.Query {
						return
					}
					for _, hit := range search.Hits {
						hit := hit
						selected := func() bool {
							return hit.DocumentID != "" && hit.DocumentID == s.activeIDSig.Get()
						}
						row := navRow(navItem{
							key: hit.Path, title: hit.Name, detail: hit.Excerpt, excerpt: hit.Excerpt,
							selected: selected, icon: portrait.IconFileText, echo: true,
						})
						row.OnClick(func() {
							if a.OpenPath != nil {
								s.closeDrawer(drawerNavigation)
								s.recordActivation(fromFiles, hit.DocumentID, hit.Path)
								a.OpenPath(hit.Path, -1)
							}
						})
						for _, heading := range hit.Headings {
							heading := heading
							hRow := navRow(navItem{
								key: fmt.Sprintf("%s-%d", hit.Path, heading.Offset), title: heading.Text, icon: portrait.IconHash,
							})
							hRow.OnClick(func() {
								if a.OpenPath != nil {
									s.closeDrawer(drawerNavigation)
									s.recordActivation(fromFiles, hit.DocumentID, hit.Path)
									a.OpenPath(hit.Path, heading.Offset)
								}
							})
						}
					}
					if len(search.Hits) == 0 {
						sidebarNote("No matching files or headings")
					}
				})
				return
			}
			sidebarNote("Open a folder to browse its Markdown files here.")
			portrait.ButtonWith("Open Folder…", "Open a folder", portrait.ButtonSpec{
				Look: portrait.ActionSecondary, Leading: portrait.IconFolderPlus,
			}).Style(style.Margin(2, 8)).OnClick(func() {
				if a.OpenFolder != nil {
					a.OpenFolder()
				}
			})
		})
	})
}

func (s *Shell) navIndexStatus(showEmpty bool) {
	c := ui.Current()
	ui.Dynamic(func() {
		nav := s.state.Navigation.Get()
		if nav.Error != "" {
			portrait.Alert(portrait.TokensOf(c).Tones.Danger, nav.Error, "")
		} else if nav.Status == workspace.IndexScanning || nav.Status == workspace.IndexIndexing {
			sidebarNote(fmt.Sprintf("Indexing %d of %d files", nav.Indexed, nav.Total)).Role(ui.RoleStatus)
		} else if showEmpty && len(nav.Entries) == 0 {
			sidebarNote("No Markdown files")
		}
	})
}

func (s *Shell) sidebarFooter(a Actions) {
	c := ui.Current()
	workspacesMemo := ui.NewMemoFunc(func() []workspace.WorkspaceSummary {
		return s.state.Workspace.Get().Workspaces
	}, slices.Equal)
	ui.Column().Style(
		style.Width(style.Fill), style.NoShrink(true), style.Gap(4), style.Padding(6, 0, 0, 0),
		style.BorderWidth(1, 0, 0, 0),
		portrait.BorderColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(portrait.Sizes.Regular), style.Gap(2), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return len(workspacesMemo.Get()) > 1 }, func() {
				ui.Row().Role(ui.RoleTabList).Label("Workspaces").Style(
					style.Gap(2), style.Align(style.Center), style.MinWidth(0), style.Shrink(1), style.Overflow(style.Clip),
				).Children(func() {
					ui.For(workspacesMemo, func(root workspace.WorkspaceSummary) string { return root.ID }, func(root workspace.WorkspaceSummary) {
						selected := func() bool { return root.Root == s.state.Workspace.Get().Root }
						dot := ui.ButtonBase().Key(portrait.BoxKey(portrait.JoinKey("space:", root.ID))).
							Role(ui.RoleTab).Label(portrait.JoinKey("Show ", root.Name)).AccessSelected(selected).
							Style(
								style.Width(portrait.Sizes.Compact), style.Height(portrait.Sizes.Compact),
								style.Radius(portrait.Radii.S), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
							)
						portrait.Tooltip(dot, root.Root)
						portrait.Press(dot, portrait.Quiet)
						dot.Style(style.Dynamic(func() style.Attr {
							if selected() {
								return portrait.TokensOf(c).Materials.GlassCapsule.Attr()
							}
							return style.Attr{}
						}))
						dot.Children(func() {
							ui.Box().Style(
								style.Width(portrait.Type.Meta.Size), style.Height(portrait.Type.Meta.Size), style.Radius(portrait.Radii.XS),
								style.Dynamic(func() style.Attr {
									sp := portrait.ResolveSpace(root.Root, s.state.Spaces.Get()[root.Root])
									sc := sp.In(portrait.TokensOf(c).Dark)
									grad := ui.GradientFill(ui.LinearGradient{From: sc.Mark.Mix(sc.Paper, 0.28), To: sc.Mark, Angle: 160})
									if selected() {
										return style.Of(grad, style.Opacity(1))
									}
									return style.Of(grad, style.Opacity(0.72))
								}),
							).AccessHidden(true)
						})
						dot.OnClick(func() {
							if !selected() && a.ActivateWorkspace != nil {
								a.ActivateWorkspace(root.ID)
							}
						})
					})
				})
			})
			ui.Row().Style(style.Grow(1))
			portrait.QuietIconButton(portrait.IconGear, "Settings").KeepFocus().Ref(&s.sidebarSettings).OnClick(func() {
				s.OpenSettings("")
			})
			portrait.QuietIconButton(portrait.IconPlus, "New document").OnClick(func() {
				if a.NewDocument != nil {
					a.NewDocument()
				}
			})
		})
	})
}

func spaceNamed(m Model, root string) portrait.Space {
	return portrait.ResolveSpace(root, m.Spaces[root])
}

func sidebarNote(text string) ui.Element {
	return ui.Text(text).Style(
		portrait.Type.UI.Attr(),
		portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
		style.Padding(6, 8), style.Wrap(true),
	)
}

func (s *Shell) scrollState(key string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	if s.scrolls[key] == nil {
		s.scrolls[key] = ui.NewScrollState()
	}
	return s.scrolls[key]
}

func (s *Shell) DocumentsScrollY() float32 {
	return s.scrollState("documents").Y()
}

func (s *Shell) DocumentsSplit() float32 {
	if s.docsSplitSig != nil {
		return s.docsSplitSig.Peek()
	}
	return s.docsSplit
}

type navItem struct {
	key, title, detail, trailing, excerpt string
	trailingColorFn                       func(*portrait.Tokens) style.Color
	chevron                               bool
	selected                              func() bool
	icon                                  portrait.Icon
	group                                 string
	weight                                int
	inkFn                                 func(*portrait.Tokens) style.Color
	role                                  ui.AccessRole
	currentFn                             func() ui.AccessCurrent
	echo                                  bool
}

func navRow(item navItem) ui.Element {
	c := ui.Current()
	role := item.role
	if role == 0 {
		role = ui.RoleTreeItem
	}
	selected := item.selected
	if selected == nil {
		selected = func() bool { return false }
	}
	row := ui.ButtonBase().Key(portrait.BoxKey(item.key)).Group().Role(role).Label(item.title).Description(item.detail).
		AccessSelected(selected).
		Style(
			navRowBaseStyle,
			style.Dynamic(func() style.Attr {
				tok := portrait.TokensOf(c)
				if selected() {
					return style.Of(style.ZIndex(0), ui.GradientFill(nil), style.Background(style.Transparent))
				}
				base := style.Hover(tok.Materials.Row.Attr())
				if item.group != "" {
					return style.Of(base, style.ZIndex(1))
				}
				return base
			}),
		)
	if item.currentFn != nil {
		ui.Effect(func() {
			row.Current(item.currentFn())
		})
	}
	row.Children(func() {
		if item.echo {
			portrait.RowWash(row, selected, "")
		} else {
			portrait.RowCapsule(row, selected, item.group)
		}
		ui.Row().Style(navRowInnerStyle).Children(func() {
			portrait.Glyph(item.icon, portrait.Type.Small.Size, style.Palette.TextMuted).Style(
				style.NoShrink(true),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
					if selected() && !item.echo {
						return tok.Colors.Accent
					}
					if item.icon == portrait.IconFolder {
						return tok.Colors.Ink2
					}
					return tok.Colors.Ink3
				}),
			)
			ui.Column().Style(navTitleColStyle).Children(func() {
				navTitle(item.title, item.inkFn, item.weight, selected, item.icon == portrait.IconFileText)
				if item.excerpt != "" {
					ui.Text(item.excerpt).Style(
						navExcerptBase,
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
					)
				}
			})
			if item.trailing != "" {
				if item.trailingColorFn != nil {
					ui.Box().Style(
						navTrailingBadge,
						portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Paper }),
					).Children(func() {
						ui.Text(item.trailing).Style(navTrailingText, portrait.ColorStyle(item.trailingColorFn)).AccessHidden(true)
					})
				} else {
					ui.Text(item.trailing).Style(
						navTrailingText,
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
						style.NoShrink(true),
					).AccessHidden(true)
				}
			}
			if item.chevron {
				portrait.Glyph(portrait.IconCaretRight, portrait.IconSizes.XS, style.Palette.TextMuted).Style(
					style.NoShrink(true),
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
				)
			}
		})
	})
	row.OnFocus(func(in bool) {
		if in && row.FocusVisible() && c.KeyboardInput() {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		}
	})
	return row
}

func hasSuffixFold(s, suffix string) bool {
	if len(s) <= len(suffix) {
		return false
	}
	return strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

func navTitle(title string, inkFn func(*portrait.Tokens) style.Color, baseWeight int, selected func() bool, file bool) {
	c := ui.Current()
	stem, suffix := title, ""
	if file {
		switch {
		case hasSuffixFold(title, ".markdown"):
			stem, suffix = title[:len(title)-9], title[len(title)-9:]
		case hasSuffixFold(title, ".md"):
			stem, suffix = title[:len(title)-3], title[len(title)-3:]
		}
	}
	titleStyle := style.Dynamic(func() style.Attr {
		tok := portrait.TokensOf(c)
		sel := selected()
		w := baseWeight
		if w == 0 && sel {
			w = 500
		} else if sel && w < 500 {
			w = 500
		}
		var ink style.Color
		if sel {
			ink = tok.Colors.Ink
		} else if inkFn != nil {
			ink = inkFn(tok)
		} else {
			ink = tok.Colors.Ink2
		}
		attrs := style.Of(style.TextColor(ink), style.GroupHover(style.TextColor(tok.Colors.Ink)))
		if w != 0 {
			return style.Of(attrs, style.FontWeight(style.Weight(w)))
		}
		return attrs
	})
	if suffix == "" {
		ui.Text(stem).TruncateMiddle().Style(navTitleBase, titleStyle)
		return
	}
	ui.RichText(func() {
		ui.Text(stem)
		ui.Text(suffix).Style(
			portrait.Type.Meta.Attr(),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
		)
	}).TruncateMiddle().Style(navTitleBase, titleStyle)
}
