package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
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

func CapsuleTransition(match string) s.Attr {
	c := ui.Current()
	tr := &ui.Transition{Match: BoxKey(match), Animation: capsuleSpring, Position: true, Size: true, Colors: true, Radius: true, Shadow: true}
	anim := ui.Animate(tr)
	return s.Dynamic(func() s.Attr {
		if animatesFor(c, c.KeyboardInput()) {
			return anim
		}
		return s.Attr{}
	})
}

func animatesFor(c *ui.Context, keyboard bool) bool {
	return !keyboard && !c.Preferences().ReduceMotion
}

func LoopsFor(c *ui.Context) bool {
	return !c.Preferences().ReduceMotion
}

func Animates(keyboard bool) bool {
	return animatesFor(ui.Current(), keyboard)
}

func Loops() bool { return LoopsFor(ui.Current()) }

func Transition(keyboard bool, t ui.Transition) ui.Transition {
	return TransitionFor(ui.Current(), keyboard, t)
}

func TransitionFor(c *ui.Context, keyboard bool, t ui.Transition) ui.Transition {
	if animatesFor(c, keyboard) {
		return t
	}
	t.Animation = ui.Animation{Duration: -1}
	t.ExitDuration = -1
	return t
}

type OverlayPose struct {
	X, Y    float32
	Opacity float32
	Flip    bool
}

func (p OverlayPose) attr() s.Attr {
	var attrs [3]s.Attr
	n := 0
	if p.X != 0 {
		attrs[n] = s.X(p.X)
		n++
	}
	if p.Y != 0 {
		attrs[n] = s.Y(p.Y)
		n++
	}
	if p.Opacity != 1 {
		attrs[n] = s.Opacity(p.Opacity)
		n++
	}
	if n == 0 {
		return s.Attr{}
	}
	return s.Of(attrs[:n]...)
}

type OverlayMotion struct {
	Duration     time.Duration
	ExitDuration time.Duration
	Spring       ui.SpringOptions
	Ease         CubicBezier
	From         OverlayPose
	Exit         *OverlayPose
	Exits        bool
	animAttr     s.Attr
}

type OverlayMotions struct {
	DrawerLeft, DrawerRight, Scrim, Popup, Tooltip OverlayMotion
}

var Overlays = func() OverlayMotions {
	o := OverlayMotions{
		DrawerLeft: OverlayMotion{
			Duration:     190 * time.Millisecond,
			ExitDuration: 120 * time.Millisecond,
			Spring:       ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001},
			Ease:         Motion.EaseInOut,
			From:         OverlayPose{X: -16, Opacity: 1},
			Exit:         &OverlayPose{X: -16, Opacity: 0},
			Exits:        true,
		},
		DrawerRight: OverlayMotion{
			Duration:     190 * time.Millisecond,
			ExitDuration: 120 * time.Millisecond,
			Spring:       ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001},
			Ease:         Motion.EaseInOut,
			From:         OverlayPose{X: 16, Opacity: 1},
			Exit:         &OverlayPose{X: 16, Opacity: 0},
			Exits:        true,
		},
		Scrim: OverlayMotion{Duration: 100 * time.Millisecond, Ease: Motion.EaseOut, From: OverlayPose{}, Exits: true},
		Popup: OverlayMotion{
			Duration:     110 * time.Millisecond,
			ExitDuration: 80 * time.Millisecond,
			Ease:         Motion.EaseOut,
			From:         OverlayPose{Y: -6, Flip: true, Opacity: 1},
			Exit:         &OverlayPose{Y: -4, Flip: true, Opacity: 0},
			Exits:        true,
		},
		Tooltip: OverlayMotion{Duration: 80 * time.Millisecond, Ease: Motion.EaseOut, From: OverlayPose{}, Exits: false},
	}
	o.DrawerLeft.animAttr = o.DrawerLeft.buildAnimAttr()
	o.DrawerRight.animAttr = o.DrawerRight.buildAnimAttr()
	o.Scrim.animAttr = o.Scrim.buildAnimAttr()
	o.Popup.animAttr = o.Popup.buildAnimAttr()
	o.Tooltip.animAttr = o.Tooltip.buildAnimAttr()
	return o
}()

func (o OverlayMotion) transitionSpec() ui.Transition {
	anim := ui.Animation{Duration: o.Duration, Ease: o.Ease.Easing()}
	if o.Spring.Duration > 0 {
		anim = ui.Animation{Spring: o.Spring, Oklab: true}
	}
	t := ui.Transition{
		Animation: anim,
		Opacity:   true,
		Pose:      true,
		Flip:      o.From.Flip,
	}
	if o.Exits && o.ExitDuration > 0 {
		t.ExitDuration = o.ExitDuration
		t.ExitEase = o.Ease.Easing()
	}
	return t
}

func (o OverlayMotion) buildAnimAttr() s.Attr {
	tr := o.transitionSpec()
	enter := s.Enter(o.From.attr())
	if !o.Exits {
		return s.Of(enter, ui.Animate(&tr))
	}
	exitPose := o.From
	if o.Exit != nil {
		exitPose = *o.Exit
	}
	return s.Of(enter, s.Exit(exitPose.attr()), ui.Animate(&tr))
}

func (o OverlayMotion) Transition(keyboard bool) ui.Transition {
	return Transition(keyboard, o.transitionSpec())
}

func (o OverlayMotion) Attr(keyboard bool) s.Attr {
	return o.AttrFunc(func() bool { return keyboard })
}

func (o OverlayMotion) AttrFunc(keyboard func() bool) s.Attr {
	c := ui.Current()
	anim := o.animAttr
	if anim == (s.Attr{}) {
		anim = o.buildAnimAttr()
	}
	return s.Dynamic(func() s.Attr {
		if animatesFor(c, keyboard()) {
			return anim
		}
		return s.Attr{}
	})
}

type KeyTrigger struct {
	flip, dismiss bool
	at            time.Time
}

func (k *KeyTrigger) Flip() { k.flip = true }

func (k *KeyTrigger) ObserveKey(ev ui.KeyEvent) {
	if ev.Key == ui.KeyEscape || ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
		k.dismiss = true
	}
}

func (k *KeyTrigger) Live() bool {
	if !k.flip && !k.dismiss {
		return false
	}
	c := ui.Current()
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
