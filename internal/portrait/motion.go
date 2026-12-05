package portrait

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type CubicBezier struct{ X1, Y1, X2, Y2 float32 }

var (
	easeOutFn   = ui.CubicBezier(0.23, 1, 0.32, 1)
	easeInOutFn = ui.CubicBezier(0.32, 0.72, 0, 1)
)

func (b CubicBezier) Easing() ui.Easing {
	switch b {
	case CubicBezier{0.23, 1, 0.32, 1}:
		return easeOutFn
	case CubicBezier{0.32, 0.72, 0, 1}:
		return easeInOutFn
	default:
		return ui.CubicBezier(b.X1, b.Y1, b.X2, b.Y2)
	}
}

type MotionTokens struct {
	Press, Switch, Expand, Enter, Menu, Jump, Morph, Scenery, Hover time.Duration
	Celebration                                                     time.Duration
	EaseOut, EaseInOut                                              CubicBezier
}

var Motion = MotionTokens{
	Press:       60 * time.Millisecond,
	Switch:      90 * time.Millisecond,
	Expand:      90 * time.Millisecond,
	Enter:       120 * time.Millisecond,
	Menu:        80 * time.Millisecond,
	Jump:        420 * time.Millisecond,
	Morph:       100 * time.Millisecond,
	Scenery:     120 * time.Millisecond,
	Hover:       0,
	Celebration: 1600 * time.Millisecond,
	EaseOut:     CubicBezier{0.23, 1, 0.32, 1},
	EaseInOut:   CubicBezier{0.32, 0.72, 0, 1},
}

func Animates(c *ui.Context, keyboard bool) bool {
	return !keyboard && !c.Preferences().ReduceMotion
}

func Loops(c *ui.Context) bool { return !c.Preferences().ReduceMotion }

func Transition(c *ui.Context, keyboard bool, t ui.ElementTransition) ui.ElementTransition {
	if Animates(c, keyboard) {
		return t
	}
	t.Duration, t.ExitDuration, t.Animation = -1, -1, nil
	return t
}

type OverlayMotion struct {
	Duration     time.Duration
	ExitDuration time.Duration
	Ease         CubicBezier
	From         ui.Motion
	Exits        bool
}

type OverlayMotions struct {
	DrawerLeft, DrawerRight, Scrim, Popup, Tooltip OverlayMotion
}

var Overlays = OverlayMotions{
	DrawerLeft:  OverlayMotion{Duration: 110 * time.Millisecond, Ease: Motion.EaseInOut, From: ui.Motion{X: -14, Scale: 0.99, Opacity: 1}, Exits: true},
	DrawerRight: OverlayMotion{Duration: 110 * time.Millisecond, Ease: Motion.EaseInOut, From: ui.Motion{X: 14, Scale: 0.99, Opacity: 1}, Exits: true},
	Scrim:       OverlayMotion{Duration: 100 * time.Millisecond, Ease: Motion.EaseOut, From: ui.Motion{}, Exits: true},
	Popup:       OverlayMotion{Duration: Motion.Menu, ExitDuration: 60 * time.Millisecond, Ease: Motion.EaseOut, From: ui.Motion{Scale: 0.98, Opacity: 1}, Exits: true},
	Tooltip:     OverlayMotion{Duration: 80 * time.Millisecond, Ease: Motion.EaseOut, From: ui.Motion{Scale: 0.98}, Exits: false},
}

func (o OverlayMotion) Transition(c *ui.Context, keyboard bool) ui.ElementTransition {
	from := o.From
	t := ui.ElementTransition{Duration: o.Duration, Ease: o.Ease.Easing(), Colors: true, Enter: &from}
	if o.Exits {
		t.Exit = &from
		if o.ExitDuration > 0 {
			t.ExitDuration = o.ExitDuration
		}
	}
	return Transition(c, keyboard, t)
}

type KeyTrigger struct {
	flip, dismiss bool
	at            time.Time
}

func (k *KeyTrigger) Flip() { k.flip = true }

func (k *KeyTrigger) Observe(ev ui.InputEvent) {
	if ev.Kind != ui.InputKeyDown {
		return
	}
	if ev.Key == ui.KeyEscape || ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
		k.dismiss = true
	}
}

func (k *KeyTrigger) Live(c *ui.Context) bool {
	if !k.flip && !k.dismiss {
		return false
	}
	now := c.Now()
	if k.at.IsZero() {
		k.at = now
	} else if !k.at.Equal(now) {
		*k = KeyTrigger{}
		return false
	}
	c.DisableAnimations()
	return true
}
