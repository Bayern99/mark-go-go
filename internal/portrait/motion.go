package portrait

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type CubicBezier struct{ X1, Y1, X2, Y2 float32 }

func easePress(t float32) float32 { return t * (2 - t) }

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
	Press:       45 * time.Millisecond,
	Switch:      210 * time.Millisecond,
	Expand:      210 * time.Millisecond,
	Enter:       120 * time.Millisecond,
	Menu:        200 * time.Millisecond,
	Jump:        420 * time.Millisecond,
	Morph:       100 * time.Millisecond,
	Scenery:     120 * time.Millisecond,
	Hover:       0,
	Celebration: 1600 * time.Millisecond,
	EaseOut:     CubicBezier{0.23, 1, 0.32, 1},
	EaseInOut:   CubicBezier{0.32, 0.72, 0, 1},
}

var (
	capsuleSpring    = ui.Animation{Spring: ui.SpringOptions{Duration: 170 * time.Millisecond, Bounce: 0, Precision: 0.001}, Oklab: true}
	switchSpring     = ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0, Precision: 0.001}, Oklab: true}
	disclosureSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 170 * time.Millisecond, Bounce: 0, Precision: 0.001}}
	drawerSpring     = ui.Animation{Spring: ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001}}
)

func DrawerSpring() ui.Animation { return drawerSpring }

func CapsuleTransition(c *ui.Context, match string) ui.ElementTransition {
	return Transition(c, c.KeyboardInput(), ui.ElementTransition{Match: BoxKey(match), Animation: &capsuleSpring})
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
	Spring       ui.SpringOptions
	Ease         CubicBezier
	From         ui.Motion
	Exit         *ui.Motion
	Exits        bool
}

type OverlayMotions struct {
	DrawerLeft, DrawerRight, Scrim, Popup, Tooltip OverlayMotion
}

var Overlays = OverlayMotions{
	DrawerLeft: OverlayMotion{
		Duration:     190 * time.Millisecond,
		ExitDuration: 120 * time.Millisecond,
		Spring:       ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001},
		Ease:         Motion.EaseInOut,
		From:         ui.Motion{X: -16, Opacity: 1},
		Exit:         &ui.Motion{X: -16, Opacity: 0},
		Exits:        true,
	},
	DrawerRight: OverlayMotion{
		Duration:     190 * time.Millisecond,
		ExitDuration: 120 * time.Millisecond,
		Spring:       ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001},
		Ease:         Motion.EaseInOut,
		From:         ui.Motion{X: 16, Opacity: 1},
		Exit:         &ui.Motion{X: 16, Opacity: 0},
		Exits:        true,
	},
	Scrim: OverlayMotion{Duration: 100 * time.Millisecond, Ease: Motion.EaseOut, From: ui.Motion{}, Exits: true},
	Popup: OverlayMotion{
		Duration:     110 * time.Millisecond,
		ExitDuration: 80 * time.Millisecond,
		Ease:         Motion.EaseOut,
		From:         ui.Motion{Y: -6, Flip: true, Opacity: 1},
		Exit:         &ui.Motion{Y: -4, Flip: true, Opacity: 0},
		Exits:        true,
	},
	Tooltip: OverlayMotion{Duration: 80 * time.Millisecond, Ease: Motion.EaseOut, From: ui.Motion{}, Exits: false},
}

func (o OverlayMotion) Transition(c *ui.Context, keyboard bool) ui.ElementTransition {
	from := o.From
	t := ui.ElementTransition{Duration: o.Duration, Ease: o.Ease.Easing(), Colors: true, Enter: &from}
	if o.Spring.Duration > 0 {
		anim := ui.Animation{Spring: o.Spring, Oklab: true}
		t.Animation = &anim
	}
	if o.Exits {
		exit := from
		if o.Exit != nil {
			exit = *o.Exit
		}
		t.Exit = &exit
		if o.ExitDuration > 0 {
			t.ExitDuration = o.ExitDuration
			t.ExitEase = o.Ease.Easing()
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
