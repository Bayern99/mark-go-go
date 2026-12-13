package nativeui

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) page(c *ui.Context, doc workspace.DocumentInfo, m Model, a Actions, slots Slots, width float32) {
	paperPage(c).Role(ui.RoleMain).Label("Document").Children(func() {
		folder := doc.ID == "" && m.Workspace.Kind == "folder"
		if folder {
			s.workspaceBackdrop(c, m)
		}
		s.pageBar(c, doc, m, a, slots)
		if folder {
			s.workspaceLanding(c, m, a, width)
			return
		}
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
	lead := portrait.Shell.PageInset
	if m.Message == "" && m.Workspace.RestoreError == "" {
		lead = max(lead, navigationContentStart(c)-s.sidebarEdge-s.sidebarShown)
	}
	barRow := ui.Row(c).Height(portrait.Shell.PageBar).Padding(0, 8, 0, lead).Gap(6).AlignItems(ui.Center).DragWindow()
	if m.DocumentScrollY > 0 && fallbackMode(doc.ViewMode, m.GenUI) != "genui" {
		line := portrait.Colors.Line.Alpha(min(1, m.DocumentScrollY/portrait.Type.UI.Leading))
		if c.Preferences().HighContrast {
			line = portrait.Colors.LineStrong
		}
		barRow.InsetShadow(0, -portrait.Editor.Hairline, 0, 0, line)
	}
	barRow.Children(func() {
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
			visible := s.openDrawer == drawerResearch || s.researchDocked
			toggle := portrait.ButtonWith(c, "", "Toggle research", portrait.ButtonSpec{
				Look: portrait.Quiet, Leading: portrait.IconSidebar.Mirrored(), Selected: visible,
			}).Expanded(visible).KeyShortcuts(ui.Cmd|ui.Alt, ui.Key0).Bind(&s.rightToggle)
			toggle.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
					s.leftKeys.Flip()
					s.rightKeys.Flip()
				}
			})
			if toggle.Clicked() {
				s.toggleResearch(width, a)
				if width >= researchDocksAt {
					s.researchMotion = portrait.Animates(c, c.KeyboardInput())
				}
				c.Invalidate()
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
	bitmap := s.loadFullPlate(c, spaceOf(m))
	s.plateAwaiting = bitmap == nil
	return bitmap
}

func (s *Shell) loadFullPlate(c *ui.Context, space portrait.Space) *ui.Bitmap {
	store := s.Plates
	s.plateStore = store
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	if s.plate.done != nil {
		select {
		case result := <-s.plate.done:
			s.plate.finish(result)
		default:
		}
	}
	if bitmap, ok := store.CachedFull(s.WindowID, space, s.dark); ok {
		s.plate.ready(key)
		return bitmap
	}
	s.plate.resetKey(key)
	if s.plate.phase == plateLoading || s.plate.phase == plateFailed {
		return nil
	}
	done := make(chan welcomePlateResult, 1)
	services := c.Services()
	store.SetWindowActive(s.WindowID)
	_, busy := store.TryPrefetch(s.WindowID, space, s.dark, func(_ *ui.Bitmap, ok bool) {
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
	stage := ui.Column(c).Fill().Clip().Role(ui.RoleMain).Label("Document")
	if plate == nil {
		stage.Background(portrait.Colors.Paper)
	}
	stage.Children(func() {
		if plate != nil {
			ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.WelcomeFocalX(), space.FocalY).Label(space.Label + " welcome plate").
				DrawOver(func(_ *ui.Painter, _ ui.Rect) {
					s.platePainted = plate
				})
			if s.sceneryOpacity > 0 && s.sceneryFromPlate != nil {
				from := s.sceneryFrom
				ui.Image(c, s.sceneryFromPlate).Fit(ui.Cover).ObjectPosition(from.WelcomeFocalX(), from.FocalY).
					Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Opacity(s.sceneryOpacity).IgnoreInput(true).AccessHidden(true)
			}
			portrait.WelcomeQuietScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true), s.dark)
			portrait.WelcomeEdgeScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true), s.dark)
		}
		ui.Column(c.Key("welcome contents")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			s.welcomeChrome(c, a, true)
			s.welcomeCoverContent(c, m, a, width, height)
			s.welcomeFootnote(c, m, a, width)
		})
	})
	if plate != nil {
		s.releaseDisplayedPlate(c, plates.Key{Base: space.PlateBase, Dark: s.dark}, plate)
	}
}

func (s *Shell) welcomeChrome(c *ui.Context, a Actions, cover bool) {
	bar := ui.Row(c).FillWidth().Shrink(0).Height(portrait.Shell.PageBar).AlignItems(ui.Center).DragWindow()
	if cover {
		bar.Absolute().Top(portrait.Shell.PageInset).Left(0).ZIndex(1).
			Padding(0, portrait.Shell.PageInset*2-portrait.Form.HelpGap, 0, 0)
	} else {
		bar.Padding(0, portrait.Shell.PageInset, 0, 0)
	}
	bar.Children(func() {
		ui.Row(c).Grow(1)
		portrait.WelcomeTools(c).Children(func() {
			search := welcomeIconButton(c, portrait.IconMagnifyingGlass, "Search or run a command").Bind(&s.command.trigger)
			if search.Clicked() {
				s.toggleCommand(a)
			}
			if welcomeIconButton(c, portrait.IconGear, "Settings").KeepFocus().Bind(&s.welcomeSettings).Clicked() {
				s.OpenSettings("")
			}
		})
	})
}

func (s *Shell) welcomeCoverContent(c *ui.Context, m Model, a Actions, width, height float32) {
	title, subtitle := portrait.Shell.WelcomeType(width)
	ui.Column(c).Absolute().Top(0).Bottom(portrait.Shell.WelcomeBottomInset(width, height)).Left(width * portrait.Shell.WelcomeGutterRatio).Right(0).Justify(ui.Center).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			portrait.WelcomeSignature(c)
			title.Apply(ui.Text(c, "A Place for Your Markdown")).FontWeight(400).TextColor(portrait.Colors.Ink).SingleLine().Padding(0, 0, portrait.Shell.WelcomeSubtitleGap, 0)
			subtitle.Apply(ui.Text(c, "Open a folder to read and write, or start a blank page.")).FontWeight(400).Italic().TextColor(portrait.Colors.Ink.Alpha(0.75)).MaxWidth(width * portrait.Shell.WelcomeSubtitleWidth).Wrap().Pretty()
			ui.Row(c).Padding(portrait.Shell.WelcomeActionsGap, 0, 0, 0).Gap(portrait.Shell.WelcomeActionLinkGap).AlignItems(ui.Center).Children(func() {
				s.homeActionButtons(c, m, a, true)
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

func (s *Shell) homeActionButtons(c *ui.Context, m Model, a Actions, cover bool) {
	button := func(title string, look portrait.Look, icon portrait.Icon) ui.Element {
		spec := portrait.ButtonSpec{Look: look, Size: portrait.Sizes.Large}
		if cover {
			spec.Leading = icon
		}
		return portrait.ButtonWith(c, title, title, spec)
	}
	_, resume := homeResume(m)
	if resume {
		resumeButton := button("Resume", portrait.ActionPrimary, portrait.IconArrowRight).Description(homeResumeTarget(m))
		s.focusHomeAction(resumeButton)
		if resumeButton.Clicked() && a.Resume != nil {
			a.Resume()
		}
	}
	look := portrait.ActionPrimary
	if resume {
		look = portrait.ActionSecondary
	}
	open := button("Open Folder", look, portrait.IconFolderOpen)
	if !resume {
		s.focusHomeAction(open)
	}
	if open.Clicked() && a.OpenFolder != nil {
		a.OpenFolder()
	}
	if button("New Document", portrait.ActionSecondary, portrait.IconPlus).Clicked() && a.NewDocument != nil {
		a.NewDocument()
	}
}

type homeWorkspaceLink struct {
	name, root, workspaceID string
}

func homeWorkspaceLinks(m Model) []homeWorkspaceLink {
	links := make([]homeWorkspaceLink, 0, len(m.Workspace.Workspaces)+len(m.Recents))
	for _, w := range m.Workspace.Workspaces {
		if m.Workspace.Page == workspace.WindowPageHome && w.Root != "" {
			links = append(links, homeWorkspaceLink{name: w.Name, root: w.Root, workspaceID: w.ID})
		}
	}
	for _, r := range m.Recents {
		open := slices.ContainsFunc(links, func(link homeWorkspaceLink) bool { return link.root == r.Root })
		if !open {
			links = append(links, homeWorkspaceLink{name: r.Name, root: r.Root})
		}
	}
	return links
}

func (link homeWorkspaceLink) open(a Actions) {
	if link.workspaceID != "" && a.ActivateWorkspace != nil {
		a.ActivateWorkspace(link.workspaceID)
	} else if a.OpenRecent != nil {
		a.OpenRecent(link.root)
	}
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
	inset := width * portrait.Shell.WelcomeGutterRatio
	links = links[:min(4, len(links))]
	style := portrait.Shell.WelcomeRecentName
	labelWidth, _ := c.MeasureText(0, ui.Span{Text: label, Font: style.Family, Size: style.Size, Weight: 500})
	room := width - 2*inset - labelWidth - 1 - float32(len(links)+3)*portrait.Form.Gap
	maxLinkWidth := room / float32(len(links))
	ui.Row(c).Absolute().Left(inset).Right(inset).Bottom(portrait.Shell.WelcomeFootnoteBottom).
		Height(portrait.Sizes.Large).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
		style.Apply(ui.Text(c, label)).FontWeight(500).TextColor(portrait.Colors.Ink.Alpha(0.90)).SingleLine().Shrink(0)
		ui.Box(c).Size(1, portrait.IconSizes.M).Background(portrait.Colors.Ink.Alpha(0.22)).Margin(0, portrait.Form.Gap).AccessHidden(true)
		for _, link := range links {
			row := ui.ButtonBase(c.Key(link.root)).Label(link.name+" — "+link.root).Height(portrait.Sizes.Large).
				AlignItems(ui.Center).Padding(0, portrait.Shell.PageInset).Gap(portrait.Form.Gap).
				Radius(portrait.Radii.M).MaxWidth(maxLinkWidth).Shrink(1)
			portrait.RowHover(row, row.Hovered())
			row.Children(func() {
				portrait.WorkspaceFolder(c, spaceNamed(m, link.root), row)
				style.Apply(ui.Text(c, link.name)).TextColor(portrait.Colors.Ink).FontWeight(500).MaxLines(1).Ellipsis("…").MinWidth(0).Shrink(1)
			})
			if row.Clicked() {
				link.open(a)
			}
		}
	})
}

func welcomeIconButton(c *ui.Context, icon portrait.Icon, label string) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Label(label).Size(portrait.Sizes.Regular, portrait.Sizes.Regular).Radius(portrait.Radii.Pill).AlignItems(ui.Center).Justify(ui.Center)
	ink := portrait.Press(button, portrait.Quiet)
	button.Children(func() {
		portrait.Glyph(c, icon, portrait.IconSizes.M, ink)
	})
	return button
}

func (s *Shell) releaseDisplayedPlate(c *ui.Context, key plates.Key, plate *ui.Bitmap) {
	if s.plateStore == nil || plate == nil || s.plateReleased == plate {
		return
	}
	if s.platePainted == plate {
		s.plateStore.ReleaseDisplayed(s.WindowID, key)
		s.plateReleased = plate
		return
	}
	c.After(0)
}

func (s *Shell) syncWindowActivePlates(space portrait.Space, plate *ui.Bitmap) {
	if s.plateStore == nil {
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
	s.plateStore.SetWindowActive(s.WindowID, active[:count]...)
}

func (s *Shell) releasePlates() {
	s.shownPlate = nil
	s.sceneryFromPlate = nil
	s.workspaceCover = nil
	s.platePainted = nil
	s.plateReleased = nil
	s.plateAwaiting = false
	s.clearHomeWorkspaceEntry()
	if s.plateStore != nil {
		s.plateStore.ReleaseWelcome(s.WindowID)
		s.plateStore = nil
	}
	s.plate.reset()
}

func (s *Shell) welcome(c *ui.Context, m Model, a Actions) {
	width, height := c.Size()
	if m.Workspace.Page == workspace.WindowPageHome {
		s.welcomeChrome(c, a, false)
	}
	compact := height < 560 || width < sidebarDocksAt
	title, lede, top := portrait.Type.Display, portrait.Type.Reading, float32(56)
	if compact {
		title, lede, top = portrait.Type.Title, portrait.Type.UI, 12
	}
	ui.Scroll(c).FillWidth().Grow(1).MinHeight(collapsible).Children(func() {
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
		if home {
			portrait.WelcomeSignature(c)
		}
		title.In(portrait.FontDisplay).Apply(ui.Text(c, "Welcome")).FontWeight(600).TextColor(portrait.Colors.Ink)
		lede.Apply(ui.Text(c, "Open a folder to browse Markdown files, or start an untitled document.")).TextColor(portrait.Colors.Ink3).Wrap().Pretty()
		ui.Row(c).FillWidth().Wrap().Padding(top/4, 0, 6, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			if home {
				s.homeActionButtons(c, m, a, false)
			} else {
				if portrait.ButtonWith(c, "Open Folder", "Open Folder", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large}).Clicked() && a.OpenFolder != nil {
					a.OpenFolder()
				}
				if portrait.ButtonWith(c, "New Document", "New Document", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Large}).Clicked() && a.NewDocument != nil {
					a.NewDocument()
				}
			}
			if !showHint || home {
				return
			}
			ui.Row(c).Grow(1)
			s.workspaceSearchButton(c, a)
		})
		links := homeWorkspaceLinks(m)
		if len(links) == 0 {
			portrait.Type.UI.Apply(ui.Text(c, "No recent workspaces yet.")).TextColor(portrait.Colors.Ink3)
		}
		for i, link := range links {
			open := link.workspaceID != ""
			if i == 0 || open != (links[i-1].workspaceID != "") {
				title, label := "Recent workspaces", "Recent Workspaces"
				if open {
					title, label = "Open workspaces", "Open Workspaces"
				}
				portrait.Shell.Section.Apply(ui.Text(c, title)).Label(label).Role(ui.RoleHeading).FontWeight(600).TextColor(portrait.Colors.Ink2).Padding(top/3, 0, 2, 0)
			}
			row := portrait.Tooltip(c, ui.ButtonBase(c.Key(link.root)).Label(link.name), link.root).
				FillWidth().Height(portrait.Shell.CommandRow).Padding(0, portrait.Form.PadX).Gap(portrait.Form.PadX).Radius(portrait.Radii.M).AlignItems(ui.Center)
			portrait.RowHover(row, row.Hovered())
			row.Children(func() {
				if home {
					portrait.WorkspaceFolder(c, spaceNamed(m, link.root), row)
				} else {
					spaceNamed(m, link.root).Swatch(ui.Box(c).Size(portrait.Shell.Swatch, portrait.Shell.Swatch).Radius(portrait.Radii.XS).Shrink(0).AccessHidden(true))
				}
				portrait.Type.UI.Apply(ui.Text(c, link.name)).FontWeight(500).TextColor(portrait.Colors.Ink).MaxLines(1).Ellipsis("…").MinWidth(0).Shrink(1)
				portrait.Type.Meta.Apply(ui.Text(c, link.root)).TextColor(portrait.Colors.Ink3).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).AccessHidden(true)
			})
			if row.Clicked() {
				link.open(a)
			}
		}
	})
}
