package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type sidebarMotionKey struct{}
type researchMotionKey struct{}

func dockProgress(host ui.Element, key any, open, animate bool) float32 {
	var target float32
	if open {
		target = 1
	}
	if !animate {
		return host.Jump(key, target)
	}
	v := host.AnimateTo(key, target, portrait.DrawerSpring())
	if open && v >= 0.999 || !open && v <= 0.001 {
		return target
	}
	return clamp(v, 0, 1)
}

func navigationToggleX(c *ui.Context) float32 {
	return max(2*portrait.Shell.PageInset, c.TitleBar().Left+portrait.Shell.PageInset)
}

func navigationContentStart(c *ui.Context) float32 {
	return navigationToggleX(c) + portrait.Sizes.Regular + portrait.Form.Gap
}

func (s *Shell) navigationToggle(c *ui.Context, width float32, a Actions) {
	label, hint := "Show navigation", "Show navigation"
	if s.sidebarDocked {
		label = "Hide sidebar"
		hint = portrait.JoinKey("Hide sidebar · ", shortcutText(ui.Cmd, "0"))
	}
	visible := s.sidebarDocked || s.openDrawer == drawerNavigation
	top := portrait.Shell.PageInset + (portrait.Shell.PageBar-portrait.Sizes.Regular)/2
	toggle := portrait.ButtonWith(c, "", "Toggle sidebar", portrait.ButtonSpec{
		Look: portrait.Quiet, Leading: portrait.IconSidebar, Selected: visible, Hint: hint,
	}).Label(label).Expanded(visible).KeyShortcuts(ui.Cmd, ui.Key0).Bind(&s.leftToggle).
		Absolute().Left(navigationToggleX(c)).Top(top).ZIndex(2)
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

func (s *Shell) workspacePanes(c *ui.Context, host ui.Element, width float32, doc workspace.DocumentInfo, slots Slots) {
	left := dockProgress(host, sidebarMotionKey{}, s.sidebarDocked, !s.sidebarInstant && portrait.Animates(c, false))
	right := dockProgress(host, researchMotionKey{}, s.researchDocked, s.researchMotion && portrait.Animates(c, false))
	s.sidebarInstant = false
	if s.researchDocked && right == 1 || !s.researchDocked && right == 0 {
		s.researchMotion = false
	}

	inset := portrait.Shell.PageInset
	room := width - 2*inset - portrait.Shell.PageMin
	maxLeft := min(portrait.Shell.SidebarMax, room)
	maxRight := min(portrait.Shell.ResearchMax, width*0.56)
	if right > 0 && left > 0 {
		available := room - 2*inset
		sharedLeft := min(maxLeft, max(portrait.Shell.SidebarMin, available-clamp(s.rightWidth, portrait.Shell.ResearchMin, maxRight)))
		sharedRight := min(maxRight, max(portrait.Shell.ResearchMin, available-clamp(s.leftWidth, portrait.Shell.SidebarMin, sharedLeft)))
		maxLeft += (sharedLeft - maxLeft) * right
		maxRight += (sharedRight - maxRight) * left
	}
	s.sidebarEdge = inset * (1 - left/2)
	m, a := &s.drawModel, &s.drawActions
	ui.Row(c.Key("library-shell")).Fill().AlignItems(ui.Stretch).Children(func() {
		s.navigationToggle(c, width, *a)
		s.dockPane(c, dockSpec{
			open: s.sidebarDocked, progress: left, preferred: &s.leftWidth,
			min: portrait.Shell.SidebarMin, max: maxLeft, reset: portrait.Shell.SidebarWidth,
		}, func() { s.sidebar(c, m, a, true) })
		themed(c.Key("stage-slot"), portrait.ThemePtr()).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() {
			if m.Message != "" || m.Workspace.RestoreError != "" {
				lead := max(s.sidebarEdge, navigationContentStart(c)-s.sidebarShown)
				ui.Column(c).FillWidth().Padding(inset, inset, 0, lead).Gap(inset).Children(func() {
					if m.Message != "" {
						portrait.Alert(c, portrait.Tones.Danger, m.Message, "")
					}
					if m.Workspace.RestoreError != "" {
						portrait.Alert(c, portrait.Tones.Danger, m.Workspace.RestoreError, "")
					}
				})
			}
			ui.Row(c.Key("document-stage")).Grow(1).MinHeight(collapsible).FillWidth().AlignItems(ui.Stretch).Children(func() {
				ui.Column(c.Key("document-pane")).Grow(1).MinWidth(0).FillHeight().Padding(inset, inset*(1-right/2), inset, s.sidebarEdge).Children(func() {
					rightShown := (clamp(s.rightWidth, portrait.Shell.ResearchMin, maxRight) + 1) * right
					pageWidth := width - s.sidebarShown - s.sidebarEdge - rightShown - inset*(1-right/2)
					s.page(c, doc, *m, *a, slots, pageWidth)
				})
				s.dockPane(c, dockSpec{
					trailing: true, open: s.researchDocked, progress: right, preferred: &s.rightWidth,
					min: portrait.Shell.ResearchMin, max: maxRight, reset: portrait.Shell.ResearchWidth,
				}, func() {
					themed(c, portrait.ThemePtr()).Fill().Padding(inset, inset, inset, inset/2).Children(func() { s.research(c, slots, true) })
				})
			})
		})
	})
}

type dockSpec struct {
	trailing, open            bool
	progress, min, max, reset float32
	preferred                 *float32
}

func (s *Shell) dockPane(c *ui.Context, d dockSpec, content func()) {
	if !d.trailing {
		s.sidebarShown = 0
	}
	if d.progress == 0 && !d.open {
		return
	}
	width := clamp(*d.preferred, d.min, d.max)
	shown := width * d.progress
	full := d.open && d.progress == 1
	var divider ui.Element
	makeDivider := func() {
		divider = ui.Box(c.Key("dock-divider")).Width(d.progress).FillHeight().Shrink(0)
		if full {
			divider.Focusable().Role(ui.RoleSplitter).Label("Divider")
		} else {
			divider.AccessHidden(true).IgnoreInput(true)
		}
	}
	if d.trailing {
		makeDivider()
	}
	slot := ui.Box(c.Key("dock-viewport")).Width(shown).FillHeight().Shrink(0).Clip()
	if !d.open || shown == 0 {
		slot.IgnoreInput(true).AccessHidden(true)
	}
	if !d.trailing {
		makeDivider()
	}
	if full {
		width = s.dockWidth(c, d, divider, width)
		shown = width
		slot.Width(width)
	}
	if !d.trailing {
		s.sidebarShown = shown + d.progress
	}
	slot.Children(func() {
		pane := themed(c, portrait.ThemePtr()).Width(width).FillHeight().Absolute().Top(0)
		if d.trailing {
			pane.Start(0)
		} else {
			pane.End(0)
		}
		pane.Children(content)
	})
}

func (s *Shell) dockWidth(c *ui.Context, d dockSpec, divider ui.Element, width float32) float32 {
	handle := ui.Box(c.Key("dock-handle")).Absolute().Top(0).Bottom(0).Width(splitterGrip).Cursor(ui.CursorResizeEW).ZIndex(1)
	sign := float32(1)
	if d.trailing {
		sign = -1
	}
	if c.Direction() == ui.RightToLeft {
		sign = -sign
	}
	next := s.splitterValue(c, divider, handle, splitterSpec{
		preferred: *d.preferred, shown: width, min: d.min, max: d.max, reset: d.reset, direction: sign,
	})
	if next != *d.preferred {
		*d.preferred = next
		c.Invalidate()
	}
	width = clamp(next, d.min, d.max)
	lo, hi, pos := d.min, d.max, width
	x := width - (splitterGrip-1)/2.0
	if d.trailing {
		stage, _ := c.Size()
		room := stage - s.sidebarShown - 1
		lo, hi, pos = room-d.max, room-d.min, room-width
		handle.End(x)
	} else {
		handle.Start(x)
	}
	divider.Range(float64(lo), float64(hi), float64(pos)).Step(splitterStep)
	return width
}
