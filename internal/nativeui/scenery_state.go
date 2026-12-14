package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

type sceneryPhase uint8

const (
	sceneryUnset sceneryPhase = iota
	sceneryStill
	sceneryFadeStart
	sceneryFading
)

func (p sceneryPhase) String() string {
	switch p {
	case sceneryStill:
		return "still"
	case sceneryFadeStart:
		return "fade start"
	case sceneryFading:
		return "fading"
	default:
		return "unset"
	}
}

func (p sceneryPhase) active() bool {
	return p == sceneryFadeStart || p == sceneryFading
}

type sceneryFadeState struct {
	phase      sceneryPhase
	from       portrait.Space
	fromDark   bool
	fromColors portrait.Scenery
	fromPlate  *ui.Bitmap
	shown      portrait.Space
	shownDark  bool
	opacity    float32
}

type sceneryEventKind uint8

const (
	sceneryEventSync sceneryEventKind = iota
	sceneryEventPainted
	sceneryEventSetOpacity
	sceneryEventClear
	sceneryEventReset
	sceneryEventClearFromPlate
)

type sceneryAnimAction uint8

const (
	sceneryAnimNone sceneryAnimAction = iota
	sceneryAnimJumpZero
	sceneryAnimJumpOne
	sceneryAnimFadeToZero
)

type sceneryEvent struct {
	kind       sceneryEventKind
	space      portrait.Space
	dark       bool
	plate      *ui.Bitmap
	shownPlate *ui.Bitmap
	animate    bool
	opacity    float32
	settled    bool
}

type sceneryResult struct {
	next    sceneryFadeState
	changed bool
	anim    sceneryAnimAction
}

func transitionSceneryFade(cur sceneryFadeState, ev sceneryEvent) sceneryResult {
	switch ev.kind {
	case sceneryEventSync:
		if cur.phase == sceneryUnset {
			return sceneryResult{
				next: sceneryFadeState{
					phase:     sceneryStill,
					shown:     ev.space,
					shownDark: ev.dark,
				},
				changed: true,
			}
		}
		if ev.space == cur.shown && ev.dark == cur.shownDark {
			return sceneryResult{next: cur}
		}
		if !ev.animate || ev.dark != cur.shownDark {
			return sceneryResult{
				next: sceneryFadeState{
					phase:     sceneryStill,
					shown:     ev.space,
					shownDark: ev.dark,
				},
				changed: true,
				anim:    sceneryAnimJumpZero,
			}
		}
		next := cur
		if !cur.phase.active() {
			next.from = cur.shown
			next.fromDark = cur.shownDark
			next.fromPlate = ev.shownPlate
			next.fromColors = cur.shown.Scenery(cur.shownDark)
		} else if ev.plate == nil && ev.shownPlate == nil && cur.fromPlate == nil {
			next.fromColors = cur.fromColors.Mix(cur.shown.Scenery(cur.shownDark), 1-cur.opacity)
		}
		next.phase = sceneryFadeStart
		next.shown = ev.space
		next.shownDark = ev.dark
		next.opacity = 1
		return sceneryResult{
			next:    next,
			changed: true,
			anim:    sceneryAnimJumpOne,
		}

	case sceneryEventPainted:
		if cur.phase != sceneryFadeStart {
			return sceneryResult{next: cur}
		}
		next := cur
		next.phase = sceneryFading
		return sceneryResult{
			next:    next,
			changed: true,
			anim:    sceneryAnimFadeToZero,
		}

	case sceneryEventSetOpacity:
		if !cur.phase.active() {
			return sceneryResult{next: cur}
		}
		if ev.opacity <= 0 && ev.settled {
			return sceneryResult{
				next: sceneryFadeState{
					phase:     sceneryStill,
					shown:     cur.shown,
					shownDark: cur.shownDark,
				},
				changed: true,
				anim:    sceneryAnimJumpZero,
			}
		}
		if cur.opacity == ev.opacity {
			return sceneryResult{next: cur}
		}
		next := cur
		next.opacity = ev.opacity
		return sceneryResult{
			next:    next,
			changed: true,
		}

	case sceneryEventClear:
		if cur.phase == sceneryUnset {
			return sceneryResult{next: cur, anim: sceneryAnimJumpZero}
		}
		next := sceneryFadeState{
			phase:     sceneryStill,
			shown:     cur.shown,
			shownDark: cur.shownDark,
		}
		return sceneryResult{
			next:    next,
			changed: next != cur,
			anim:    sceneryAnimJumpZero,
		}

	case sceneryEventReset:
		next := sceneryFadeState{phase: sceneryUnset}
		return sceneryResult{
			next:    next,
			changed: next != cur,
			anim:    sceneryAnimJumpZero,
		}

	case sceneryEventClearFromPlate:
		if cur.fromPlate == nil {
			return sceneryResult{next: cur}
		}
		next := cur
		next.fromPlate = nil
		return sceneryResult{
			next:    next,
			changed: true,
		}

	default:
		return sceneryResult{next: cur}
	}
}
