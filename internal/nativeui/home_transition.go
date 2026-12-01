package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type homeWorkspaceEntryKey struct{}

func (s *Shell) noteHomeWorkspaceTrigger(keyboard bool) {
	s.homeEntryKeyboard = keyboard
}

func (s *Shell) holdHomeWorkspaceEntry() {
	if s.windowPage == workspace.WindowPageHome || s.homeEntryHold {
		s.homeEntryHold = true
	}
}

func (s *Shell) queueHomeWorkspaceEntry() {
	if s.windowPage == workspace.WindowPageHome || s.homeEntryHold {
		s.homeEntryPending = true
	}
}

func (s *Shell) prepareHomeWorkspaceEntry(c *ui.Context, m Model) {
	if s.homeEntryPhase.active() {
		s.homeEntryHold = false
		to := spaceOf(m)
		if to.PlateBase != s.homeEntrySpace.PlateBase || s.dark != s.homeEntryDark || s.settingsOpen || !portrait.Animates(c, false) || c.Preferences().HighContrast {
			s.releasePlates()
		}
		return
	}
	if !s.homeEntryPending {
		return
	}
	s.homeEntryHold = false
	s.homeEntryPending = false
	keyboard := s.homeEntryKeyboard
	s.homeEntryKeyboard = false
	plate := s.shownPlate
	from := s.sceneryShown
	to := spaceOf(m)
	if plate == nil || from.PlateBase == "" || from.PlateBase != to.PlateBase || s.sceneryShownDark != s.dark || !portrait.Animates(c, keyboard) || c.Preferences().HighContrast {
		s.releasePlates()
		return
	}
	s.homeEntrySpace = from
	s.homeEntryDark = s.sceneryShownDark
	s.homeEntryPlate = plate
	s.homeEntryOpacity = 1
	s.homeEntryPhase = sceneryFadeStart
}

func (s *Shell) stepHomeWorkspaceEntry(host ui.Element) float32 {
	if !s.homeEntryPhase.active() {
		s.homeEntryOpacity = 0
		return 0
	}
	if s.homeEntryPhase == sceneryFadeStart {
		host.Jump(homeWorkspaceEntryKey{}, 1)
		s.homeEntryPhase = s.homeEntryPhase.step()
	}
	opacity := host.AnimateTo(homeWorkspaceEntryKey{}, 0, ui.Animation{
		Duration: portrait.Motion.Scenery,
		Ease:     portrait.Motion.EaseOut.Easing(),
	})
	if opacity <= 0 {
		s.releasePlates()
		return 0
	}
	s.homeEntryOpacity = opacity
	return opacity
}

func (s *Shell) drawHomeWorkspaceEntry(c *ui.Context, opacity float32) {
	if opacity <= 0 || s.homeEntryPlate == nil {
		return
	}
	plate := s.homeEntryPlate
	space := s.homeEntrySpace
	ui.Column(c.Key("home-workspace-entry")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).Clip().Opacity(opacity).IgnoreInput(true).AccessHidden(true).Children(func() {
		ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			s.platePainted = plate
		})
		portrait.WelcomeQuietScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0), s.homeEntryDark)
		portrait.WelcomeEdgeScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0), s.homeEntryDark)
	})
	s.releaseDisplayedPlate(c, plates.Key{Base: space.PlateBase, Dark: s.homeEntryDark}, plate)
}
