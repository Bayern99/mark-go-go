package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type homeWorkspaceEntryKey struct{}

type entryPhase uint8

const (
	entryIdle entryPhase = iota
	entryWaiting
	entryQueued
	entryStart
	entryFading
)

func (p entryPhase) active() bool { return p == entryStart || p == entryFading }

func (s *Shell) transitionEntry(next entryPhase) {
	switch next {
	case entryIdle:
		s.homeEntryKeyboard = false
		s.homeEntryOpacity = 0
		s.homeEntrySpace = portrait.Space{}
		s.homeEntryDark = false
		s.homeEntryPlate = nil
	case entryWaiting:
		if s.windowPage != workspace.WindowPageHome || s.homeEntryPhase != entryIdle {
			return
		}
	case entryQueued:
		if s.homeEntryPhase != entryWaiting && (s.homeEntryPhase != entryIdle || s.windowPage != workspace.WindowPageHome) {
			return
		}
	case entryStart:
		if s.homeEntryPhase != entryQueued {
			return
		}
		s.homeEntryKeyboard = false
	case entryFading:
		if s.homeEntryPhase != entryStart {
			return
		}
	}
	s.homeEntryPhase = next
}

func (s *Shell) noteHomeWorkspaceTrigger(keyboard bool) {
	s.homeEntryKeyboard = keyboard
}

func (s *Shell) holdHomeWorkspaceEntry() { s.transitionEntry(entryWaiting) }

func (s *Shell) queueHomeWorkspaceEntry() { s.transitionEntry(entryQueued) }

func (s *Shell) prepareHomeWorkspaceEntry(c *ui.Context, m Model) {
	if s.homeEntryPhase.active() {
		if !s.homeWorkspaceEntryAllowed(c, m, false) {
			s.finishHomeWorkspaceEntry()
		}
		return
	}
	if s.homeEntryPhase == entryIdle {
		return
	}
	if s.homeEntryPlate == nil {
		s.homeEntryPlate = s.shownPlate
		s.homeEntrySpace = s.sceneryShown
		s.homeEntryDark = s.sceneryShownDark
	}
	if !s.homeWorkspaceEntryAllowed(c, m, s.homeEntryKeyboard) {
		s.finishHomeWorkspaceEntry()
		return
	}
	s.homeEntryOpacity = 1
	if s.homeEntryPhase == entryQueued {
		s.transitionEntry(entryStart)
	}
}

func (s *Shell) homeWorkspaceEntryAllowed(c *ui.Context, m Model, keyboard bool) bool {
	base := s.homeEntrySpace.PlateBase
	return s.homeEntryPlate != nil && base != "" && base == spaceOf(m).PlateBase && s.homeEntryDark == s.dark &&
		!s.settingsOpen && portrait.Animates(c, keyboard) && !portrait.Opaque(c)
}

func (s *Shell) finishHomeWorkspaceEntry() {
	if s.workspaceCoverEnabled {
		s.shownPlate, s.sceneryFromPlate = nil, nil
		s.clearHomeWorkspaceEntry()
		return
	}
	s.releasePlates()
}

func (s *Shell) clearHomeWorkspaceEntry() { s.transitionEntry(entryIdle) }

func (s *Shell) stepHomeWorkspaceEntry(host ui.Element) float32 {
	if s.homeEntryPhase == entryWaiting {
		return s.homeEntryOpacity
	}
	if !s.homeEntryPhase.active() {
		s.homeEntryOpacity = 0
		return 0
	}
	if s.homeEntryPhase == entryStart {
		host.Jump(homeWorkspaceEntryKey{}, 1)
		s.transitionEntry(entryFading)
	}
	opacity := host.AnimateTo(homeWorkspaceEntryKey{}, 0, ui.Animation{
		Duration: portrait.Motion.Scenery,
		Ease:     portrait.Motion.EaseOut.Easing(),
	})
	if opacity <= 0 {
		s.finishHomeWorkspaceEntry()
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
		ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.WelcomeFocalX(), space.FocalY).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			s.platePainted = plate
		})
		portrait.WelcomeQuietScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0), s.homeEntryDark)
		portrait.WelcomeEdgeScrim(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0), s.homeEntryDark)
	})
	s.releaseDisplayedPlate(c, plates.Key{Base: space.PlateBase, Dark: s.homeEntryDark}, plate)
}
