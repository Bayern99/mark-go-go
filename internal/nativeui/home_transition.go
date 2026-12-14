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

func (p entryPhase) String() string {
	switch p {
	case entryIdle:
		return "idle"
	case entryWaiting:
		return "waiting"
	case entryQueued:
		return "queued"
	case entryStart:
		return "start"
	case entryFading:
		return "fading"
	default:
		return "unknown"
	}
}

type homeEntryPlateSnapshot struct {
	plate *ui.Bitmap
	space portrait.Space
	dark  bool
}

type homeEntryState struct {
	phase    entryPhase
	keyboard bool
	plate    *ui.Bitmap
	space    portrait.Space
	dark     bool
	opacity  float32
}

type homeEntryEventKind uint8

const (
	entryEventNoteKeyboard homeEntryEventKind = iota
	entryEventHold
	entryEventQueue
	entryEventPrepare
	entryEventPainted
	entryEventSetOpacity
	entryEventClear
)

type homeEntryOutcome uint8

const (
	entryTransitioned homeEntryOutcome = iota
	entryIgnored
	entryFallbackRelease
	entryFallbackClear
)

type homeEntryAnimAction uint8

const (
	entryAnimNone homeEntryAnimAction = iota
	entryAnimJumpZero
	entryAnimJumpOne
	entryAnimFadeToZero
)

type homeEntryEvent struct {
	kind     homeEntryEventKind
	page     workspace.WindowPage
	keyboard bool
	source   homeEntryPlateSnapshot
	target   portrait.Space
	dark     bool
	allowed  bool
	opacity  float32
	settled  bool
}

type homeEntryResult struct {
	next    homeEntryState
	outcome homeEntryOutcome
	anim    homeEntryAnimAction
}

func homeEntryMatchesTarget(st homeEntryState, target portrait.Space, dark bool, allowed bool) bool {
	return st.plate != nil && st.space.PlateBase != "" && st.space.PlateBase == target.PlateBase && st.dark == dark && allowed
}

func transitionHomeEntry(cur homeEntryState, ev homeEntryEvent) homeEntryResult {
	switch ev.kind {
	case entryEventNoteKeyboard:
		if cur.phase.active() {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		next := cur
		next.keyboard = ev.keyboard
		return homeEntryResult{next: next, outcome: entryTransitioned}

	case entryEventHold:
		if ev.page != workspace.WindowPageHome || cur.phase != entryIdle {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		return homeEntryResult{
			next:    homeEntryState{phase: entryWaiting, keyboard: cur.keyboard},
			outcome: entryTransitioned,
		}

	case entryEventQueue:
		if cur.phase != entryWaiting && (cur.phase != entryIdle || ev.page != workspace.WindowPageHome) {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		next := cur
		next.phase = entryQueued
		return homeEntryResult{next: next, outcome: entryTransitioned}

	case entryEventPrepare:
		if cur.phase == entryIdle {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		if cur.phase.active() {
			if !homeEntryMatchesTarget(cur, ev.target, ev.dark, ev.allowed) {
				return homeEntryResult{
					next:    homeEntryState{},
					outcome: entryFallbackRelease,
					anim:    entryAnimJumpZero,
				}
			}
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		next := cur
		if next.plate == nil && ev.source.plate != nil {
			next.plate = ev.source.plate
			next.space = ev.source.space
			next.dark = ev.source.dark
		}
		if !homeEntryMatchesTarget(next, ev.target, ev.dark, ev.allowed) {
			if next.space.PlateBase != "" && next.space.PlateBase != ev.target.PlateBase {
				return homeEntryResult{
					next:    homeEntryState{},
					outcome: entryFallbackClear,
					anim:    entryAnimJumpZero,
				}
			}
			return homeEntryResult{
				next:    homeEntryState{},
				outcome: entryFallbackRelease,
				anim:    entryAnimJumpZero,
			}
		}
		next.opacity = 1
		if next.phase == entryQueued {
			next.phase = entryStart
			next.keyboard = false
		}
		return homeEntryResult{
			next:    next,
			outcome: entryTransitioned,
			anim:    entryAnimJumpOne,
		}

	case entryEventPainted:
		if cur.phase != entryStart {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		next := cur
		next.phase = entryFading
		return homeEntryResult{
			next:    next,
			outcome: entryTransitioned,
			anim:    entryAnimFadeToZero,
		}

	case entryEventSetOpacity:
		if !cur.phase.active() {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		if ev.opacity <= 0 && ev.settled {
			return homeEntryResult{
				next:    homeEntryState{},
				outcome: entryFallbackRelease,
				anim:    entryAnimJumpZero,
			}
		}
		next := cur
		next.opacity = ev.opacity
		return homeEntryResult{next: next, outcome: entryTransitioned}

	case entryEventClear:
		if cur == (homeEntryState{}) {
			return homeEntryResult{next: cur, outcome: entryIgnored}
		}
		return homeEntryResult{
			next:    homeEntryState{},
			outcome: entryTransitioned,
			anim:    entryAnimJumpZero,
		}

	default:
		return homeEntryResult{next: cur, outcome: entryIgnored}
	}
}

func (s *Shell) applyHomeEntry(ev homeEntryEvent) homeEntryOutcome {
	res := transitionHomeEntry(s.homeEntry.Peek(), ev)
	if res.next != s.homeEntry.Peek() {
		s.homeEntry.Set(res.next)
	}
	switch res.anim {
	case entryAnimJumpZero:
		sendAnimCmd(s.homeEntryAnimCmd, 0, true)
	case entryAnimJumpOne:
		sendAnimCmd(s.homeEntryAnimCmd, 1, true)
	case entryAnimFadeToZero:
		sendAnimCmd(s.homeEntryAnimCmd, 0, false)
	}
	if res.outcome == entryFallbackRelease {
		s.finishHomeWorkspaceEntry()
	}
	return res.outcome
}

func (s *Shell) noteHomeWorkspaceTrigger(keyboard bool) {
	s.applyHomeEntry(homeEntryEvent{kind: entryEventNoteKeyboard, keyboard: keyboard})
}

func (s *Shell) holdHomeWorkspaceEntry() {
	s.applyHomeEntry(homeEntryEvent{kind: entryEventHold, page: s.windowPage})
}

func (s *Shell) queueHomeWorkspaceEntry() {
	s.applyHomeEntry(homeEntryEvent{kind: entryEventQueue, page: s.windowPage})
}

func (s *Shell) startHomeWorkspaceFade() {
	s.applyHomeEntry(homeEntryEvent{kind: entryEventPainted})
}

func (s *Shell) prepareHomeWorkspaceEntry(c *ui.Context, space portrait.Space) {
	cur := s.homeEntry.Peek()
	keyboard := cur.keyboard
	if cur.phase.active() {
		keyboard = false
	}
	fade := s.sceneryFade.Peek()
	allowed := !s.isSettingsOpen() && portrait.Animates(keyboard) && !portrait.Opaque()
	s.applyHomeEntry(homeEntryEvent{
		kind:    entryEventPrepare,
		source:  homeEntryPlateSnapshot{plate: s.shownPlate, space: fade.shown, dark: fade.shownDark},
		target:  space,
		dark:    s.dark,
		allowed: allowed,
	})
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

func (s *Shell) clearHomeWorkspaceEntry() {
	s.applyHomeEntry(homeEntryEvent{kind: entryEventClear})
}

func (s *Shell) mountHomeWorkspaceEntry(homeEntryAnim *ui.Animated) {
	c := ui.Current()
	ui.Show(func() bool {
		st := s.homeEntry.Get()
		if st.plate == nil {
			return false
		}
		if st.phase == entryWaiting {
			return st.opacity > 0
		}
		return st.phase.active() && homeEntryAnim.Get() > 0
	}, func() {
		st := s.homeEntry.Peek()
		plate := st.plate
		space := st.space
		dark := st.dark
		if plate == nil {
			return
		}
		ui.Column().Key("home-workspace-entry").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.ZIndex(-1), style.Overflow(style.Clip),
			ui.LiveOpacity(homeEntryAnim),
		).IgnoreInput(true).AccessHidden(true).Children(func() {
			img := ui.Image(plate).Fit(ui.Cover).ObjectPosition(space.WelcomeFocalX(), space.FocalY)
			ui.Effect(func() {
				if s.homeEntry.Get().phase == entryStart {
					img.Repaint()
				}
			})
			img.Style(style.Width(style.Fill), style.Height(style.Fill)).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
				if s.platePainted != plate {
					s.platePainted = plate
					s.releaseDisplayedPlate(plates.Key{Base: space.PlateBase, Dark: dark}, plate)
				}
				if s.homeEntry.Peek().phase == entryStart {
					c.Post(func() {
						if s.mountedCtx == c {
							s.startHomeWorkspaceFade()
						}
					})
				}
			})
			portrait.WelcomeQuietScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)), dark)
			portrait.WelcomeEdgeScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)), dark)
		})
	})
}
