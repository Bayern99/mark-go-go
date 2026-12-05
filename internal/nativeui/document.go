package nativeui

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) page(c *ui.Context, doc workspace.DocumentInfo, m Model, a Actions, slots Slots) {
	paperPage(c).Role(ui.RoleMain).Label("Document").Children(func() {
		s.pageBar(c, doc, m, a, slots)
		if doc.ID == "" {
			s.welcome(c, m, a)
			return
		}
		ui.Column(c).FillWidth().Padding(0, 12).Gap(6).Children(func() {
			if doc.ActionError != "" {
				portrait.Alert(c, portrait.Tones.Danger, doc.ActionError, "")
			}
			if doc.RestoreError != "" {
				portrait.Alert(c, portrait.Tones.Danger, doc.RestoreError, "")
			}
			if doc.Conflict {
				portrait.Alert(c, portrait.Tones.Warning, "The file changed on disk.", "Choose which version to keep before saving.")
				ui.Row(c).Gap(portrait.Form.Gap).Children(func() {
					if portrait.PrimaryButton(c, "Save Anyway", "Save over the disk version").Clicked() && a.SaveConflict != nil {
						a.SaveConflict(doc.ID)
					}
					if portrait.ButtonWith(c, "Revert to Disk", "Revert to the disk version", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true}).Clicked() && a.RevertConflict != nil {
						a.RevertConflict(doc.ID)
					}
				})
			}
			if doc.Deleted {
				portrait.Alert(c, portrait.Tones.Warning, "The file was deleted on disk. Edits are still available in this window.", "")
			}
			if m.ReturnToGenUI && m.GenUI && slots.GenUI != nil {
				ui.Row(c).Children(func() {
					if portrait.ButtonWith(c, "Back to GenUI", "Back to GenUI", portrait.ButtonSpec{Look: portrait.ActionSecondary, Leading: portrait.IconArrowLeft}).Clicked() && a.SetMode != nil {
						a.SetMode("genui")
					}
				})
			}
		})
		if slots.Review != nil {
			slots.Review(c)
		}
		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			if mode := fallbackMode(doc.ViewMode, m.GenUI); mode == "genui" && slots.GenUI != nil {
				slots.GenUI(c)
			} else if slots.Document != nil {
				slots.Document(c)
			}
		})
	})
}

var (
	viewModeTitles  = [3]string{"Preview", "Markdown", "GenUI"}
	viewModeOptions = [3]string{"preview", "markdown", "genui"}
)

func (s *Shell) pageBar(c *ui.Context, doc workspace.DocumentInfo, m Model, a Actions, slots Slots) {
	width, _ := c.Size()
	bar := c.TitleBar()
	lead := float32(8)
	if bar.Left > 0 {
		lead = max(lead, bar.Left+portrait.Shell.PageInset*3/4-s.sidebarEdge-s.sidebarShown)
	}
	barRow := ui.Row(c).Height(portrait.Shell.PageBar).Padding(0, 8, 0, lead).Gap(6).AlignItems(ui.Center).DragWindow()
	if m.DocumentScrollY > 0 {
		barRow.BorderWidth(0, 0, portrait.Editor.Hairline, 0).BorderColor(portrait.Colors.Line)
	}
	barRow.Children(func() {
		if !s.sidebarDocked {
			toggle := portrait.QuietIconButton(c, portrait.IconSidebar, "Show navigation").Expanded(s.leftOpen).Bind(&s.leftToggle)
			toggle.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
					s.leftKeys.Flip()
					s.rightKeys.Flip()
				}
			})
			if toggle.Clicked() {
				s.toggleSidebar(width)
				if width >= sidebarDocksAt {
					s.sidebarInstant = c.KeyboardInput()
					s.persistSidebar(a)
				}
				c.Invalidate()
			}
		}
		ui.Row(c).Grow(1).MinWidth(0).Clip().AlignItems(ui.Center).Gap(2).Padding(0, 0, 0, 4).Children(func() {
			if doc.ID == "" {
				return
			}
			if len(m.Crumbs) == 0 {
				portrait.Type.UI.Apply(ui.Text(c, doc.Name)).FontWeight(500).TextColor(portrait.Colors.Ink).SingleLine().TruncateMiddle().MinWidth(0).Ellipsis("…")
				return
			}
			showAncestors := width >= sidebarDocksAt+portrait.Shell.SidebarMin
			for _, crumb := range m.Crumbs {
				if !crumb.IsFile && !showAncestors {
					continue
				}
				if crumb.IsFile {
					name := portrait.Type.UI.Apply(ui.Text(c, crumb.Name)).FontWeight(500).TextColor(portrait.Colors.Ink).SingleLine().TruncateMiddle().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
					if showAncestors {
						name.MinWidth(portrait.Form.SelectMin)
					}
					continue
				}
				b := ui.ButtonBase(c.Key(portrait.BoxKey(crumb.Path))).Label(portrait.JoinKey("Reveal ", crumb.Name)).Padding(2, 4).Radius(portrait.Radii.S).MinWidth(0).Shrink(1)
				ink := portrait.Press(b, portrait.Link)
				if !b.Hovered() {
					ink = portrait.Colors.Ink3
				}
				b.Children(func() {
					portrait.Type.UI.Apply(ui.Text(c, crumb.Name)).TextColor(ink).SingleLine().TruncateMiddle().MinWidth(0).Ellipsis("…")
				})
				if b.Clicked() && a.RevealPath != nil {
					a.RevealPath(crumb.Path)
				}
				portrait.Glyph(c, portrait.IconCaretRight, portrait.IconSizes.XS, portrait.Colors.Ink4).Shrink(0)
			}
		})
		if doc.ID != "" {
			if state := documentStateText(doc); state != "" {
				portrait.Type.Meta.Apply(ui.Text(c, state)).TextColor(portrait.Colors.Ink3).Role(ui.RoleStatus).MaxLines(1).Shrink(0)
			}
			mode := fallbackMode(doc.ViewMode, m.GenUI)
			portrait.Track(c, "view modes", func(t *portrait.Segments) {
				for i, title := range viewModeTitles {
					option := viewModeOptions[i]
					if option == "genui" && (!m.GenUI || slots.GenUI == nil) {
						continue
					}
					selected := mode == option || (option == "preview" && mode != "genui" && mode != "markdown")
					if t.Segment(c, title, title, selected).Role(ui.RoleTab).AccessSelected(selected).Clicked() && a.SetMode != nil {
						a.SetMode(option)
					}
				}
			}).Label("Document views").Shrink(0)
			if m.Git && slots.Checkpoints != nil {
				b := portrait.QuietIconButton(c, portrait.IconClockCounterClockwise, "Checkpoints").Expanded(s.checkpoints)
				if b.Clicked() {
					s.checkpoints = !s.checkpoints
				}
				portrait.PopoverWithSpec(c, b, &s.checkpoints, portrait.PopoverSpec{Keyboard: s.checkpointsKeys.Live(c)}, func() { slots.Checkpoints(c) })
			}
		}
		if m.Feynman {
			visible := s.rightOpen || s.researchDocked
			toggle := portrait.QuietIconButton(c, portrait.IconSidebar.Mirrored(), "Toggle research").Expanded(visible).KeyShortcuts(ui.Cmd|ui.Alt, ui.Key0).Bind(&s.rightToggle)
			toggle.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
					s.leftKeys.Flip()
					s.rightKeys.Flip()
				}
			})
			if toggle.Clicked() {
				s.toggleResearch(width)
			}
		}
	})
}

func documentStateText(doc workspace.DocumentInfo) string {
	var parts []string
	if doc.Edited {
		parts = append(parts, "Edited")
	}
	if doc.Conflict {
		parts = append(parts, "Conflict")
	}
	if doc.ReadOnly {
		parts = append(parts, "Read only")
	}
	if doc.Generating {
		parts = append(parts, "Generating…")
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) welcomePlate(c *ui.Context, m Model, availW, availH float32) *ui.Bitmap {
	if s.Plates == nil || availW < portrait.Shell.WelcomeMinWidth || availH < portrait.Shell.WelcomeMinHeight || c.Preferences().HighContrast {
		s.releasePlates()
		return nil
	}
	space := spaceOf(m)
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	if s.plate.done != nil {
		select {
		case result := <-s.plate.done:
			s.plate.finish(result)
		default:
		}
	}
	if bitmap, ok := s.Plates.CachedFull(s.WindowID, space, s.dark); ok {
		s.plate.ready(key)
		s.plateAwaiting = false
		s.plateSlotHeld = true
		return bitmap
	}
	s.plate.resetKey(key)
	if s.plate.phase == plateLoading || s.plate.phase == plateFailed {
		s.plateAwaiting = true
		return nil
	}
	done := make(chan welcomePlateResult, 1)
	services := c.Services()
	s.plateAwaiting = true
	s.plateSlotHeld = true
	s.Plates.SetWindowActive(s.WindowID)
	_, busy := s.Plates.TryPrefetch(s.WindowID, space, s.dark, func(_ *ui.Bitmap, ok bool) {
		done <- welcomePlateResult{key: key, ok: ok}
		services.Invalidate()
	}, func() {
		services.Invalidate()
	})
	if busy {
		s.plate.slotsBusy(key)
		return nil
	}
	s.plate.start(key, done)
	return nil
}

func (s *Shell) welcomeStage(c *ui.Context, m Model, a Actions, plate *ui.Bitmap, width, height float32) {
	space := spaceOf(m)
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	ui.Column(c).Fill().Clip().Role(ui.RoleMain).Label("Document").Children(func() {
		ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).Label(space.Label + " welcome plate").
			DrawOver(func(_ *ui.Painter, _ ui.Rect) {
				s.platePainted = plate
			})
		if s.sceneryOpacity > 0 && s.sceneryFromPlate != nil {
			from := s.sceneryFrom
			ui.Image(c, s.sceneryFromPlate).Fit(ui.Cover).ObjectPosition(from.FocalX, from.FocalY).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Opacity(s.sceneryOpacity).IgnoreInput(true).AccessHidden(true)
		}
		portrait.WelcomeQuietScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true), s.dark)
		portrait.WelcomeEdgeScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true), s.dark)
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			s.welcomeChrome(c, a, width)
			s.welcomeCoverContent(c, m, a, width, height)
			s.welcomeFootnote(c, m, a, width)
		})
	})
	s.releaseDisplayedPlate(c, key, plate)
}

func (s *Shell) welcomeChrome(c *ui.Context, a Actions, width float32) {
	ui.Row(c).Absolute().Top(portrait.Shell.PageInset).Left(0).Right(0).ZIndex(1).Height(portrait.Shell.PageBar).Padding(0, portrait.Shell.PageInset*2, 0, 0).Gap(portrait.Form.Gap).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Row(c).Grow(1)
		search := welcomeIconButton(c, portrait.IconMagnifyingGlass, "Search or run a command").Bind(&s.command.trigger)
		if search.Clicked() {
			s.toggleCommand(c, a)
		}
		if width >= sidebarDocksAt {
			if welcomeIconButton(c, portrait.IconGear, "Settings").KeepFocus().Bind(&s.welcomeSettings).Clicked() {
				s.OpenSettings("")
			}
		}
	})
}

func (s *Shell) welcomeCoverContent(c *ui.Context, m Model, a Actions, width, height float32) {
	title, subtitle := portrait.Shell.WelcomeTitle, portrait.Shell.WelcomeSubtitle
	if width < 960 {
		title, subtitle = portrait.Shell.WelcomeTitleCompact, portrait.Shell.WelcomeSubtitleCompact
	}
	ui.Column(c).Absolute().Top(0).Bottom(height*0.1 + portrait.Shell.WelcomeClusterLift).Left(width * portrait.Shell.WelcomeGutterRatio).Right(0).Justify(ui.Center).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			portrait.Shell.WelcomeKicker.Apply(ui.Text(c, "MARK GO GO")).FontWeight(500).TextColor(portrait.Colors.Ink.Alpha(0.62)).SingleLine().Padding(0, 0, portrait.Shell.WelcomeKickerGap, 0)
			title.Apply(ui.Text(c, "A Place for Your Markdown")).FontWeight(400).TextColor(portrait.Colors.Ink).SingleLine().Padding(0, 0, portrait.Shell.WelcomeSubtitleGap, 0)
			subtitle.Apply(ui.Text(c, "Open a folder to read and write, or start a blank page.")).FontWeight(400).Italic().TextColor(portrait.Colors.Ink.Alpha(0.75)).MaxWidth(width * portrait.Shell.WelcomeSubtitleWidth).Wrap().Pretty()
			ui.Row(c).Padding(portrait.Shell.WelcomeActionsGap, 0, 0, 0).Gap(portrait.Shell.WelcomeActionLinkGap).AlignItems(ui.Center).Children(func() {
				s.homeActionButtons(c, m, a)
			})
		})
	})
}

func homeResume(m Model) (workspace.DocumentInfo, bool) {
	if m.Workspace.Page != workspace.WindowPageHome || m.Workspace.Root == "" && m.Workspace.ActiveID == "" {
		return workspace.DocumentInfo{}, false
	}
	return activeDocument(m.Workspace), true
}

func homeResumeTarget(m Model) string {
	doc, ok := homeResume(m)
	if !ok {
		return ""
	}
	target := m.Workspace.Name
	if target == "" {
		target = "Untitled"
	}
	if doc.ID != "" && doc.Name != "" {
		target += " · " + doc.Name
	}
	return target
}

func (s *Shell) focusHomeAction(button ui.Element) {
	if s.homeFocus {
		button.Focus()
		s.homeFocus = false
	}
}

func (s *Shell) homeActionButtons(c *ui.Context, m Model, a Actions) {
	_, resume := homeResume(m)
	if resume {
		button := portrait.ButtonWith(c, "Resume", "Resume", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large}).Description(homeResumeTarget(m))
		s.focusHomeAction(button)
		if button.Clicked() && a.Resume != nil {
			a.Resume()
		}
	}
	look := portrait.ActionPrimary
	if resume {
		look = portrait.ActionSecondary
	}
	open := portrait.ButtonWith(c, "Open Folder", "Open Folder", portrait.ButtonSpec{Look: look, Size: portrait.Sizes.Large})
	if !resume {
		s.focusHomeAction(open)
	}
	if open.Clicked() && a.OpenFolder != nil {
		a.OpenFolder()
	}
	if portrait.ButtonWith(c, "New Document", "New Document", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Large}).Clicked() && a.NewDocument != nil {
		a.NewDocument()
	}
}

type homeWorkspaceLink struct {
	name, root, workspaceID string
}

func homeWorkspaceLinks(m Model) []homeWorkspaceLink {
	links := make([]homeWorkspaceLink, 0, len(m.Workspace.Workspaces)+len(m.Recents))
	for _, w := range m.Workspace.Workspaces {
		if w.Root != "" {
			links = append(links, homeWorkspaceLink{name: w.Name, root: w.Root, workspaceID: w.ID})
		}
	}
	for _, r := range m.Recents {
		open := slices.ContainsFunc(links, func(link homeWorkspaceLink) bool { return fsutil.SameRoot(link.root, r.Root) })
		if !open {
			links = append(links, homeWorkspaceLink{name: r.Name, root: r.Root})
		}
	}
	return links
}

func (s *Shell) welcomeFootnote(c *ui.Context, m Model, a Actions, width float32) {
	links := homeWorkspaceLinks(m)
	if len(links) == 0 {
		return
	}
	label := "Recent"
	if links[0].workspaceID != "" {
		label = "Workspaces"
	}
	ui.Row(c).Absolute().Left(width * portrait.Shell.WelcomeGutterRatio).Bottom(portrait.Shell.WelcomeFootnoteBottom).
		Height(portrait.Shell.WelcomeRecentRow).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
		portrait.Shell.WelcomeRecentName.Apply(ui.Text(c, label)).TextColor(portrait.Colors.Ink.Alpha(0.55)).SingleLine().Shrink(0)
		for i, link := range links {
			if i == 4 {
				break
			}
			row := ui.ButtonBase(c.Key(link.root)).Label(link.name + " — " + link.root).Height(portrait.Shell.WelcomeRecentRow).AlignItems(ui.Center).Shrink(0)
			row.Children(func() {
				portrait.Shell.WelcomeRecentName.Apply(ui.Text(c, link.name)).TextColor(portrait.Colors.Ink).SingleLine()
			})
			if row.Clicked() && a.OpenRecent != nil {
				a.OpenRecent(link.root)
			}
			if i < min(4, len(links))-1 {
				portrait.Shell.WelcomeRecentName.Apply(ui.Text(c, "·")).TextColor(portrait.Colors.Ink.Alpha(0.55)).SingleLine().AccessHidden(true)
			}
		}
	})
}

func welcomeIconButton(c *ui.Context, icon portrait.Icon, label string) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Label(label).Size(portrait.Sizes.Regular, portrait.Sizes.Regular).Radius(portrait.Radii.M).AlignItems(ui.Center).Justify(ui.Center)
	portrait.Press(button, portrait.Quiet)
	button.Children(func() {
		portrait.Glyph(c, icon, portrait.IconSizes.M, portrait.Colors.Ink.Alpha(0.55))
	})
	return button
}

func (s *Shell) releaseDisplayedPlate(c *ui.Context, key plates.Key, plate *ui.Bitmap) {
	if s.Plates == nil || plate == nil || s.plateReleased == plate {
		return
	}
	if s.platePainted == plate {
		s.Plates.ReleaseDisplayed(s.WindowID, key)
		s.plateReleased = plate
		return
	}
	c.After(0)
}

func (s *Shell) syncWindowActivePlates(space portrait.Space, plate *ui.Bitmap) {
	if s.Plates == nil || (!s.plateSlotHeld && s.plate.phase != plateLoading) {
		return
	}
	var active [2]plates.Key
	count := 0
	if plate != nil {
		active[count] = plates.Key{Base: space.PlateBase, Dark: s.dark}
		count++
	}
	if s.sceneryOpacity > 0 && s.sceneryFromPlate != nil {
		active[count] = plates.Key{Base: s.sceneryFrom.PlateBase, Dark: s.sceneryFromDark}
		count++
	}
	if s.homeEntryOpacity > 0 && s.homeEntryPlate != nil && count < len(active) {
		active[count] = plates.Key{Base: s.homeEntrySpace.PlateBase, Dark: s.homeEntryDark}
		count++
	}
	s.Plates.SetWindowActive(s.WindowID, active[:count]...)
}

func (s *Shell) releasePlates() {
	s.shownPlate = nil
	s.sceneryFromPlate = nil
	s.platePainted = nil
	s.plateReleased = nil
	s.plateAwaiting = false
	s.homeEntryPending = false
	s.homeEntryHold = false
	s.homeEntryKeyboard = false
	s.homeEntryPhase = s.homeEntryPhase.clear()
	s.homeEntryOpacity = 0
	s.homeEntrySpace = portrait.Space{}
	s.homeEntryDark = false
	s.homeEntryPlate = nil
	if !s.plateSlotHeld && s.plate.phase != plateLoading {
		return
	}
	if s.Plates != nil {
		s.Plates.ReleaseWindow(s.WindowID)
	}
	s.plateSlotHeld = false
	s.plate.reset()
}

func (s *Shell) welcome(c *ui.Context, m Model, a Actions) {
	width, height := c.Size()
	compact := height < 560 || width < sidebarDocksAt
	title, lede, top := portrait.Type.Display, portrait.Type.Reading, float32(56)
	if compact {
		title, lede, top = portrait.Type.Title, portrait.Type.UI, 12
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(top, 24, 24, 24).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(portrait.Shell.CommandWidth - 160).Children(func() {
				s.welcomeContent(c, m, a, title, lede, top, !compact)
			})
		})
	})
}

func (s *Shell) welcomeContent(c *ui.Context, m Model, a Actions, title, lede portrait.TypeStyle, top float32, showHint bool) {
	home := m.Workspace.Page == workspace.WindowPageHome
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		if !home && m.Workspace.Kind == "folder" {
			title.In(portrait.FontDisplay).Apply(ui.Text(c, m.Workspace.Name)).FontWeight(600).TextColor(portrait.Colors.Ink)
			lede.Apply(ui.Text(c, "Open a Markdown file from this folder.")).TextColor(portrait.Colors.Ink3).Wrap().Pretty()
		} else {
			title.In(portrait.FontDisplay).Apply(ui.Text(c, "Welcome")).FontWeight(600).TextColor(portrait.Colors.Ink)
			lede.Apply(ui.Text(c, "Open a folder to browse Markdown files, or start an untitled document.")).TextColor(portrait.Colors.Ink3).Wrap().Pretty()
		}
		ui.Row(c).Padding(top/4, 0, 6, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			if home {
				s.homeActionButtons(c, m, a)
			} else {
				if m.Workspace.Kind != "folder" {
					if portrait.ButtonWith(c, "Open Folder", "Open Folder", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large}).Clicked() && a.OpenFolder != nil {
						a.OpenFolder()
					}
				}
				if portrait.ButtonWith(c, "New Document", "New Document", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Large}).Clicked() && a.NewDocument != nil {
					a.NewDocument()
				}
			}
			if !showHint {
				return
			}
			ui.Row(c).Grow(1)
			hint := ui.ButtonBase(c.Key("command hint")).Label("Open the Command Bar").Height(portrait.Sizes.Large).Padding(0, 8).Gap(6).Radius(portrait.Radii.M).AlignItems(ui.Center)
			ink := portrait.Press(hint, portrait.ActionSecondary)
			hint.Children(func() {
				portrait.Type.UI.Apply(ui.Text(c, "Search and commands")).TextColor(ink)
				shortcutKbd(c, ui.Cmd, "K")
			})
			if hint.Clicked() {
				s.toggleCommand(c, a)
			}
		})
		if !home && m.Workspace.Kind == "folder" {
			return
		}
		if home {
			var open []workspace.WorkspaceSummary
			for _, item := range m.Workspace.Workspaces {
				if item.Root != "" {
					open = append(open, item)
				}
			}
			if len(open) > 0 {
				portrait.Shell.Section.Apply(ui.Text(c, "Open workspaces")).Label("Open Workspaces").Role(ui.RoleHeading).FontWeight(600).TextColor(portrait.Colors.Ink3).Padding(top/3, 0, 2, 0)
				for _, item := range open {
					row := portrait.Tooltip(c, ui.ButtonBase(c.Key("open:"+item.ID)).Label(item.Name), item.Root).FillWidth().Height(portrait.Shell.CommandRow).Padding(0, 10).Gap(10).Radius(portrait.Radii.M).AlignItems(ui.Center)
					ink := portrait.Press(row, portrait.ActionSecondary)
					row.Children(func() {
						portrait.ResolveSpace(item.Root, m.Spaces[item.Root]).Swatch(ui.Box(c).Size(portrait.Shell.Swatch, portrait.Shell.Swatch).Radius(portrait.Radii.XS).Shrink(0).AccessHidden(true))
						portrait.Type.UI.Apply(ui.Text(c, item.Name)).FontWeight(500).TextColor(ink).MaxLines(1).Shrink(0)
						portrait.Type.Meta.Apply(ui.Text(c, item.Root)).TextColor(portrait.Colors.Ink3).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).AccessHidden(true)
					})
					if row.Clicked() && a.ActivateWorkspace != nil {
						a.ActivateWorkspace(item.ID)
					}
				}
			}
		}
		portrait.Shell.Section.Apply(ui.Text(c, "Recent workspaces")).Label("Recent Workspaces").Role(ui.RoleHeading).FontWeight(600).TextColor(portrait.Colors.Ink3).Padding(top/3, 0, 2, 0)
		if len(m.Recents) == 0 {
			portrait.Type.UI.Apply(ui.Text(c, "No recent workspaces yet.")).TextColor(portrait.Colors.Ink3)
		}
		for _, r := range m.Recents {
			row := portrait.Tooltip(c, ui.ButtonBase(c.Key(r.Root)).Label(r.Name), r.Root).FillWidth().Height(portrait.Shell.CommandRow).Padding(0, 10).Gap(10).Radius(portrait.Radii.M).AlignItems(ui.Center)
			ink := portrait.Press(row, portrait.ActionSecondary)
			row.Children(func() {
				portrait.ResolveSpace(r.Root, m.Spaces[r.Root]).Swatch(ui.Box(c).Size(portrait.Shell.Swatch, portrait.Shell.Swatch).Radius(portrait.Radii.XS).Shrink(0).AccessHidden(true))
				portrait.Type.UI.Apply(ui.Text(c, r.Name)).FontWeight(500).TextColor(ink).MaxLines(1).Shrink(0)
				portrait.Type.Meta.Apply(ui.Text(c, r.Root)).TextColor(portrait.Colors.Ink3).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).AccessHidden(true)
			})
			if row.Clicked() && a.OpenRecent != nil {
				a.OpenRecent(r.Root)
			}
		}
	})
}
