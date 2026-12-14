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
	cur := s.homeEntryPhase.Peek()
	switch next {
	case entryIdle:
		s.homeEntryKeyboard = false
		s.homeEntryOpacity = 0
		s.homeEntrySpace = portrait.Space{}
		s.homeEntryDark = false
		s.homeEntryPlate.Set(nil)
		sendAnimCmd(s.homeEntryAnimCmd, 0, true)
	case entryWaiting:
		if s.windowPage != workspace.WindowPageHome || cur != entryIdle {
			return
		}
	case entryQueued:
		if cur != entryWaiting && (cur != entryIdle || s.windowPage != workspace.WindowPageHome) {
			return
		}
	case entryStart:
		if cur != entryQueued {
			return
		}
		s.homeEntryKeyboard = false
	case entryFading:
		if cur != entryStart {
			return
		}
	}
	s.homeEntryPhase.Set(next)
}

func (s *Shell) noteHomeWorkspaceTrigger(keyboard bool) {
	s.homeEntryKeyboard = keyboard
}

func (s *Shell) holdHomeWorkspaceEntry() { s.transitionEntry(entryWaiting) }

func (s *Shell) queueHomeWorkspaceEntry() { s.transitionEntry(entryQueued) }

func (s *Shell) prepareHomeWorkspaceEntry(c *ui.Context, space portrait.Space) {
	phase := s.homeEntryPhase.Peek()
	if phase.active() {
		if !s.homeWorkspaceEntryAllowed(space, false) {
			s.finishHomeWorkspaceEntry()
		}
		return
	}
	if phase == entryIdle {
		return
	}
	if s.homeEntryPlate.Peek() == nil {
		fade := s.sceneryFade.Peek()
		s.homeEntryPlate.Set(s.shownPlate)
		s.homeEntrySpace = fade.shown
		s.homeEntryDark = fade.shownDark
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
	if phase == entryQueued {
		s.transitionEntry(entryStart)
		sendAnimCmd(s.homeEntryAnimCmd, 1, true)
		c.After(0, func() {
			if s.homeEntryPhase.Peek() == entryStart {
				s.transitionEntry(entryFading)
				sendAnimCmd(s.homeEntryAnimCmd, 0, false)
			}
		})
	}
}

func (s *Shell) homeWorkspaceEntryAllowed(space portrait.Space, keyboard bool) bool {
	base := s.homeEntrySpace.PlateBase
	return s.homeEntryPlate.Peek() != nil && base != "" && base == space.PlateBase && s.homeEntryDark == s.dark &&
		!s.isSettingsOpen() && portrait.Animates(keyboard) && !portrait.Opaque()
}

func (s *Shell) finishHomeWorkspaceEntry() {
	if s.workspaceCoverEnabled.Peek() {
		s.shownPlate = nil
		s.clearSceneryFromPlate()
		s.clearHomeWorkspaceEntry()
		return
	}
	s.releasePlates()
}

func (s *Shell) clearHomeWorkspaceEntry() { s.transitionEntry(entryIdle) }

func (s *Shell) mountHomeWorkspaceEntry(homeEntryAnim *ui.Animated) {
	ui.Show(func() bool {
		phase := s.homeEntryPhase.Get()
		plate := s.homeEntryPlate.Get()
		if plate == nil {
			return false
		}
		if phase == entryWaiting {
			return s.homeEntryOpacity > 0
		}
		return phase.active() && homeEntryAnim.Get() > 0
	}, func() {
		plate := s.homeEntryPlate.Peek()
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
