package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) workspaceBackdrop(c *ui.Context, m Model) {
	if !s.workspaceCoverEnabled {
		return
	}
	space := spaceOf(m)
	full := s.workspaceCover
	bg := ui.Box(c.Key("workspace-backdrop")).Absolute().Top(0).Bottom(0).Left(0).Right(0).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
	if full == nil && s.openingPlate == nil {
		sc := space.In(s.dark)
		bg.Gradient(sc.Paper.Mix(sc.From, .4), sc.To.Mix(sc.Paper, .24), 155)
		return
	}
	art := portrait.NewWorkspacePlate(space, full, s.openingPlate)
	services := c.Services()
	load, store, key := s.artLoad, s.plateStore, s.plate.key
	bg.Draw(func(p *ui.Painter, r ui.Rect) {
		if !s.workspaceCoverEnabled || s.artLoad != load || s.workspaceCover != full ||
			full != nil && (store == nil || s.plateStore != store || s.plate.key != key) {
			return
		}
		painted := art.Paint(p, r)
		switch {
		case full != nil && painted == full && s.platePainted != full:
			s.platePainted = full
			services.Invalidate()
		case full != nil && painted != nil && painted != full && s.homeEntryPhase == entryIdle:
			w, h := full.Size()
			s.workspaceThumbLimit = ui.Point{X: float32(w) / 2, Y: float32(h) / 2}
			s.workspaceCover = nil
			store.SetWindowActive(s.WindowID)
			services.Invalidate()
		case full == nil && s.workspaceThumbLimit.X > 0 && (r.W*p.Scale() > s.workspaceThumbLimit.X || r.H*p.Scale() > s.workspaceThumbLimit.Y):
			s.workspaceThumbLimit = ui.Point{}
			services.Invalidate()
		}
	})
	if full != nil && s.platePainted == full {
		s.releaseWorkspaceCover(c)
	}
}

func (s *Shell) workspaceLanding(c *ui.Context, m Model, a Actions, width float32) {
	_, height := c.Size()
	height -= 2 * portrait.Shell.PageInset
	title, lede := portrait.WorkspaceType(width, height)
	inset := max(20, min(130, width*.083))
	top := max(8, min(height*.31-84, (height-296)*.47))
	compact := height < 520
	gap := portrait.Shell.WelcomeActionsGap
	if compact {
		gap = portrait.Shell.WelcomeSubtitleGap
	}
	ui.Scroll(c.Key("workspace-landing")).FillWidth().Grow(1).MinHeight(collapsible).Children(func() {
		ui.Column(c).FillWidth().Padding(top, inset, 24, inset).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(portrait.Shell.CommandWidth + portrait.Shell.PageBar).Children(func() {
				ui.Row(c).Gap(portrait.Shell.PageInset).AlignItems(ui.Center).Padding(0, 0, portrait.Shell.WelcomeKickerGap, 0).Children(func() {
					ink := portrait.Colors.Ink.Alpha(.74)
					portrait.Glyph(c, portrait.IconFolderOpen, portrait.IconSizes.M, ink).AccessHidden(true)
					portrait.Shell.WelcomeKicker.Apply(ui.Text(c, "WORKSPACE")).FontWeight(600).TextColor(ink).SingleLine()
				})
				name := m.Workspace.Name
				title.Apply(ui.Text(c, name)).Label(name).Role(ui.RoleHeading).FontWeight(400).TextColor(portrait.Colors.Ink).
					FillWidth().Wrap().MaxLines(2).Ellipsis("…").Padding(0, 0, portrait.Shell.PageInset, 0)
				lede.Apply(ui.Text(c, "Open a Markdown file from this folder.")).Italic().TextColor(portrait.Colors.Ink.Alpha(.82)).Wrap().Pretty()
				ui.Row(c).FillWidth().Wrap().Gap(portrait.Shell.WelcomeActionLinkGap).Padding(gap, 0, portrait.Form.HelpGap, 0).AlignItems(ui.Center).Children(func() {
					newDoc := portrait.ButtonWith(c, "New Document", "New Document", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Large, Leading: portrait.IconPlus})
					if newDoc.Clicked() && a.NewDocument != nil {
						a.NewDocument()
					}
					s.workspaceSearchButton(c, a)
				})
			})
		})
	})
}

func (s *Shell) workspaceSearchButton(c *ui.Context, a Actions) {
	hint := ui.ButtonBase(c.Key("command hint")).Label("Open the Command Bar").Bind(&s.workspaceSearch).KeyShortcuts(ui.Cmd, ui.KeyK).
		Height(portrait.Sizes.Large).Padding(0, portrait.Form.PadX).Gap(portrait.Form.Gap).Radius(portrait.Radii.M).AlignItems(ui.Center)
	ink := portrait.Press(hint, portrait.ActionSecondary)
	hint.Children(func() {
		portrait.Type.UI.Apply(ui.Text(c, "Search and commands")).TextColor(ink).SingleLine()
		shortcutKbd(c, ui.Cmd, "K")
	})
	if hint.Clicked() {
		s.toggleCommand(a)
	}
}
