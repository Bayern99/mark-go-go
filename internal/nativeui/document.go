package nativeui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) page(c *ui.Context, doc workspace.DocumentInfo, m Model, a Actions, slots Slots, plate *ui.Bitmap, availW, availH float32) {
	sheet(c).Role(ui.RoleMain).Label("Document").Children(func() {
		s.pageBar(c, doc, m, a, slots)
		if doc.ID == "" {
			if plate != nil {
				s.welcomeStage(c, m, a, plate, availW, availH)
			} else {
				s.welcome(c, m, a)
			}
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
					if portrait.AccentButton(c, "Save Anyway", "Save over the disk version").Clicked() && a.SaveConflict != nil {
						a.SaveConflict(doc.ID)
					}
					if portrait.ButtonWith(c, "Revert to Disk", "Revert to the disk version", portrait.ButtonSpec{Look: portrait.DangerOutline}).Clicked() && a.RevertConflict != nil {
						a.RevertConflict(doc.ID)
					}
				})
			}
			if doc.Deleted {
				portrait.Alert(c, portrait.Tones.Warning, "The file was deleted on disk. Edits are still available in this window.", "")
			}
			if m.ReturnToGenUI && m.GenUI && slots.GenUI != nil {
				ui.Row(c).Children(func() {
					if portrait.ButtonLeadingIcon(c, portrait.IconArrowLeft, "Back to GenUI", "Back to GenUI").Clicked() && a.SetMode != nil {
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
				b := ui.ButtonBase(c.Key(crumb.Path)).Label("Reveal "+crumb.Name).Padding(2, 4).Radius(portrait.Radii.S).MinWidth(0).Shrink(1)
				ink := portrait.Press(b, portrait.Quiet)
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
				for i, title := range []string{"Preview", "Markdown", "GenUI"} {
					option := []string{"preview", "markdown", "genui"}[i]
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
				portrait.Popover(c, b, &s.checkpoints, func() { slots.Checkpoints(c) })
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

// welcomePlate resolves the five stage gates and returns only a decoded,
// cached image. Misses load off the UI thread and invalidate this window when
// the current generation finishes; loading, missing and damaged assets all
// leave the ordinary paper welcome in place.
func (s *Shell) welcomePlate(c *ui.Context, m Model, availW, availH float32) *ui.Bitmap {
	if s.Plates == nil || s.researchDocked || availW < portrait.Shell.WelcomeMinWidth || availH < portrait.Shell.WelcomeMinHeight || c.Preferences().HighContrast {
		s.releasePlates()
		return nil
	}
	space := spaceOf(m)
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	if s.plateDone != nil {
		select {
		case result := <-s.plateDone:
			if result.key == s.plateRequest {
				s.platePending = false
				s.plateFailed = !result.ok
			}
		default:
		}
	}
	if bitmap, ok := s.Plates.CachedFull(s.WindowID, space, s.dark); ok {
		s.plateRequest = key
		s.platePending, s.plateFailed, s.plateBusy, s.plateAwaiting = false, false, false, false
		s.plateDone = nil
		s.plateWindowActive = true
		return bitmap
	}
	if s.plateRequest != key {
		s.plateRequest = key
		s.platePending, s.plateFailed, s.plateBusy = false, false, false
		s.plateDone = nil
	}
	if s.platePending || s.plateFailed {
		s.plateAwaiting = true
		return nil
	}
	done := make(chan welcomePlateResult, 1)
	services := c.Services()
	s.plateAwaiting = true
	s.plateWindowActive = true
	s.Plates.SetWindowActive(s.WindowID)
	_, busy := s.Plates.TryPrefetch(s.WindowID, space, s.dark, func(_ *ui.Bitmap, ok bool) {
		done <- welcomePlateResult{key: key, ok: ok}
		services.Invalidate()
	}, func() {
		services.Invalidate()
	})
	if busy {
		// All process slots are currently pinned by other welcome windows.
		// Stay on plain paper without latching a permanent failure; onSlotFree
		// invalidates this window as soon as capacity returns.
		s.plateBusy = true
		s.platePending = false
		s.plateDone = nil
		return nil
	}
	s.plateBusy = false
	s.plateDone = done
	s.platePending = true
	return nil
}

func (s *Shell) welcomeStage(c *ui.Context, m Model, a Actions, plate *ui.Bitmap, availW, availH float32) {
	space := spaceOf(m)
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	slipWidth := min(portrait.Shell.WelcomeCardMax, max(0, availW/2))
	slipPad := 2 * portrait.Form.DialogPad
	ui.Row(c).Grow(1).MinHeight(collapsible).MaxHeight(availH).FillWidth().AlignItems(ui.Stretch).Clip().Children(func() {
		slip := ui.Column(c).Width(slipWidth).FillHeight().Shrink(0).Background(portrait.Colors.Paper).
			BorderWidth(0, portrait.Editor.Hairline, 0, 0).BorderColor(portrait.Colors.Line).Role(ui.RoleGroup).Label("Welcome slip")
		slip.Children(func() {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().MinHeight(availH).Justify(ui.Center).Padding(slipPad).Children(func() {
					s.welcomeContent(c, m, a, portrait.Type.Display, portrait.Type.Reading, portrait.Form.DialogPad, false)
				})
			})
		})
		ui.Box(c).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() {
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
		})
	})
	s.releaseDisplayedPlate(c, key, plate)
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
	// After(0) schedules one follow-up frame once the current paint pass has
	// uploaded this bitmap to the renderer. Tracking pointer identity avoids
	// releasing before paint on multi-pass build frames and still releases if
	// the same key is later evicted and re-decoded.
	c.After(0)
}

func (s *Shell) syncWindowActivePlates(space portrait.Space, plate *ui.Bitmap) {
	if s.Plates == nil || (!s.plateWindowActive && !s.platePending) {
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
	s.Plates.SetWindowActive(s.WindowID, active[:count]...)
}

func (s *Shell) releasePlates() {
	s.shownPlate = nil
	s.sceneryFromPlate = nil
	s.platePainted = nil
	s.plateReleased = nil
	s.plateAwaiting = false
	if !s.plateWindowActive && !s.platePending {
		return
	}
	if s.Plates != nil {
		s.Plates.ReleaseWindow(s.WindowID)
	}
	s.plateWindowActive, s.platePending, s.plateFailed, s.plateBusy = false, false, false, false
	s.plateRequest = plates.Key{}
	s.plateDone = nil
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
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		if m.Workspace.Kind == "folder" {
			title.In(portrait.FontDisplay).Apply(ui.Text(c, m.Workspace.Name)).FontWeight(600).TextColor(portrait.Colors.Ink)
			lede.Apply(ui.Text(c, "Open a Markdown file from this folder.")).TextColor(portrait.Colors.Ink3).Wrap().Pretty()
		} else {
			title.In(portrait.FontDisplay).Apply(ui.Text(c, "Welcome")).FontWeight(600).TextColor(portrait.Colors.Ink)
			lede.Apply(ui.Text(c, "Open a folder to browse Markdown files, or start an untitled document.")).TextColor(portrait.Colors.Ink3).Wrap().Pretty()
		}
		ui.Row(c).Padding(top/4, 0, 6, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			if m.Workspace.Kind != "folder" {
				if portrait.ButtonWith(c, "Open Folder", "Open Folder", portrait.ButtonSpec{Look: portrait.Accent, Size: portrait.Sizes.Large}).Clicked() && a.OpenFolder != nil {
					a.OpenFolder()
				}
			}
			if portrait.ButtonWith(c, "New Document", "New Document", portrait.ButtonSpec{Size: portrait.Sizes.Large}).Clicked() && a.NewDocument != nil {
				a.NewDocument()
			}
			if !showHint {
				return
			}
			ui.Row(c).Grow(1)
			hint := ui.ButtonBase(c.Key("command hint")).Label("Open the Command Bar").Height(portrait.Sizes.Large).Padding(0, 8).Gap(6).Radius(portrait.Radii.M).AlignItems(ui.Center)
			portrait.Press(hint, portrait.Quiet)
			hint.Children(func() {
				portrait.Type.UI.Apply(ui.Text(c, "Search and commands")).TextColor(portrait.Colors.Ink3)
				shortcutKbd(c, ui.Cmd, "K")
			})
			if hint.Clicked() {
				s.toggleCommand(c, a)
			}
		})
		if m.Workspace.Kind == "folder" {
			return
		}
		portrait.Shell.Section.Apply(ui.Text(c, "Recent workspaces")).Label("Recent Workspaces").Role(ui.RoleHeading).FontWeight(600).TextColor(portrait.Colors.Ink3).Padding(top/3, 0, 2, 0)
		if len(m.Recents) == 0 {
			portrait.Type.UI.Apply(ui.Text(c, "No recent workspaces yet.")).TextColor(portrait.Colors.Ink3)
		}
		for _, r := range m.Recents {
			row := portrait.Tooltip(c, ui.ButtonBase(c.Key(r.Root)).Label(r.Name), r.Root).FillWidth().Height(portrait.Shell.CommandRow).Padding(0, 10).Gap(10).Radius(portrait.Radii.M).AlignItems(ui.Center)
			ink := portrait.Press(row, portrait.Quiet)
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
