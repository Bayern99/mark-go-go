package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
		sendAnimCmd(s.homeEntryAnimCmd, 0, true)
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
	if s.homeEntryPhaseSig != nil {
		s.homeEntryPhaseSig.Set(next)
	}
	if s.homeEntryPlateSig != nil {
		s.homeEntryPlateSig.Set(s.homeEntryPlate)
	}
}

func (s *Shell) noteHomeWorkspaceTrigger(keyboard bool) {
	s.homeEntryKeyboard = keyboard
}

func (s *Shell) holdHomeWorkspaceEntry() { s.transitionEntry(entryWaiting) }

func (s *Shell) queueHomeWorkspaceEntry() { s.transitionEntry(entryQueued) }

func (s *Shell) prepareHomeWorkspaceEntry(c *ui.Context, space portrait.Space) {
	if s.homeEntryPhase.active() {
		if !s.homeWorkspaceEntryAllowed(space, false) {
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
		if s.homeEntryPlateSig != nil {
			s.homeEntryPlateSig.Set(s.homeEntryPlate)
		}
	}
	if !s.homeWorkspaceEntryAllowed(space, s.homeEntryKeyboard) {
		if s.homeEntrySpace.PlateBase != "" && s.homeEntrySpace.PlateBase != space.PlateBase {
			s.clearHomeWorkspaceEntry()
			return
		}
		s.finishHomeWorkspaceEntry()
		return
	}
	s.homeEntryOpacity = 1
	sendAnimCmd(s.homeEntryAnimCmd, 1, true)
	if s.homeEntryPhase == entryQueued {
		s.transitionEntry(entryStart)
		if s.homeEntryAnimCmd != nil {
			sendAnimCmd(s.homeEntryAnimCmd, 1, true)
			c.After(0, func() {
				if s.homeEntryPhase == entryStart {
					s.transitionEntry(entryFading)
					sendAnimCmd(s.homeEntryAnimCmd, 0, false)
				}
			})
		}
	}
}

func (s *Shell) homeWorkspaceEntryAllowed(space portrait.Space, keyboard bool) bool {
	base := s.homeEntrySpace.PlateBase
	return s.homeEntryPlate != nil && base != "" && base == space.PlateBase && s.homeEntryDark == s.dark &&
		!s.isSettingsOpen() && portrait.Animates(keyboard) && !portrait.Opaque()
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

func (s *Shell) mountHomeWorkspaceEntry(homeEntryAnim *ui.Animated) {
	ui.Show(func() bool {
		phase := s.homeEntryPhaseSig.Get()
		plate := s.homeEntryPlateSig.Get()
		if plate == nil {
			return false
		}
		if phase == entryWaiting {
			return s.homeEntryOpacity > 0
		}
		return phase.active() && homeEntryAnim.Get() > 0
	}, func() {
		plate := s.homeEntryPlate
		space := s.homeEntrySpace
		dark := s.homeEntryDark
		if plate == nil {
			return
		}
		ui.Column().Key("home-workspace-entry").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.ZIndex(-1), style.Overflow(style.Clip),
			ui.LiveOpacity(homeEntryAnim),
		).IgnoreInput(true).AccessHidden(true).Children(func() {
			img := ui.Image(plate).Fit(ui.Cover).ObjectPosition(space.WelcomeFocalX(), space.FocalY)
			img.Style(style.Width(style.Fill), style.Height(style.Fill)).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
				if s.platePainted != plate {
					s.platePainted = plate
					s.releaseDisplayedPlate(plates.Key{Base: space.PlateBase, Dark: dark}, plate)
				}
			})
			portrait.WelcomeQuietScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)), dark)
			portrait.WelcomeEdgeScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)), dark)
		})
	})
}
