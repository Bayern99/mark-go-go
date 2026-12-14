package nativeui

import (
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const (
	splitterGrip      = 6
	splitterStep      = 10
	splitterDwell     = 220 * time.Millisecond
	splitterLength    = 28
	splitterThickness = 3
)

type splitterSpec struct {
	preferred func() float32
	shown     func() float32
	min       func() float32
	max       func() float32
	reset     float32
	direction func() float32
	vertical  bool
	onChange  func(float32)
	onCommit  func(float32)
	onCancel  func(float32)
}

type splitPhase uint8

const (
	splitIdle splitPhase = iota
	splitDragging
	splitCommit
	splitCancel
)

func (s *Shell) updateSplit(phase splitPhase) {
	if phase == splitDragging || s.splitter == splitIdle {
		s.splitter = phase
	}
}

type splitterDrag struct {
	start       float32
	shownStart  float32
	downWindow  ui.Point
	lastClickAt time.Time
	active      bool
}

func (s *Shell) bindSplitter(divider, handle ui.Element, spec splitterSpec) {
	c := ui.Current()
	divider.FocusRing(false)

	var state splitterDrag
	heldSig := ui.NewSignal(false)
	focusedSig := ui.NewSignal(false)
	hoverRevealSig := ui.NewSignal(time.Time{})

	ui.OnCleanup(func() {
		if state.active {
			start := state.start
			state.active = false
			s.updateSplit(splitCancel)
			c.Post(func() {
				if spec.onChange != nil {
					spec.onChange(start)
				}
				if spec.onCancel != nil {
					spec.onCancel(start)
				}
			})
		}
	})

	divider.OnFocus(func(in bool) {
		focusedSig.Set(in && divider.FocusVisible())
	})

	handle.OnHover(func(in bool) {
		if !in || !c.Preferences().Hover() {
			hoverRevealSig.Set(time.Time{})
			return
		}
		if hoverRevealSig.Peek().IsZero() {
			hoverRevealSig.Set(c.Now().Add(splitterDwell))
		}
	})

	ui.Effect(func() {
		_ = heldSig.Get()
		_ = focusedSig.Get()
		_ = hoverRevealSig.Get()
		_ = portrait.TokensOf(c)
		handle.Repaint()
	})

	handle.DrawOver(func(p *ui.Painter, r ui.Rect) {
		held := heldSig.Peek()
		focused := divider.FocusVisible()
		revealAt := hoverRevealSig.Peek()
		if !held && !focused && revealAt.IsZero() {
			return
		}
		tok := portrait.TokensIn(p)
		ink := tok.Colors.Ink2.Alpha(0.46)
		if held || focused {
			ink = tok.Colors.Accent
		} else {
			elapsed := p.Now().Sub(revealAt)
			if elapsed < 0 {
				p.RepaintAfter(-elapsed)
				return
			}
			if p.Preferences().HighContrast {
				ink = tok.Colors.Ink
			} else if !p.Preferences().ReduceMotion && elapsed < portrait.Motion.Morph {
				t := float32(elapsed) / float32(portrait.Motion.Morph)
				ink = ink.Alpha(portrait.Motion.EaseOut.Easing()(t))
				p.RepaintNext()
			}
		}
		w, h := float32(splitterThickness), min(float32(splitterLength), r.H)
		if spec.vertical {
			w, h = min(float32(splitterLength), r.W), splitterThickness
		}
		const radius = splitterThickness / 2.0
		grip := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(grip, ink, radius)
		if focused && !held {
			p.FocusRing(grip, radius)
		}
	})

	handle.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			divider.Focus(ui.FocusOptions{PreventScroll: true})
			focusedSig.Set(divider.FocusVisible())
			now := c.Now()
			doubleClick := ev.Clicks >= 2 || (!state.lastClickAt.IsZero() && now.Sub(state.lastClickAt) <= 400*time.Millisecond)
			if doubleClick {
				state.lastClickAt = time.Time{}
				state.active = false
				heldSig.Set(false)
				s.updateSplit(splitCommit)
				if spec.onChange != nil {
					spec.onChange(spec.reset)
				}
				if spec.onCommit != nil {
					spec.onCommit(spec.reset)
				}
				return
			}
			state.lastClickAt = now
			state.active = true
			state.start = spec.preferred()
			state.shownStart = spec.shown()
			state.downWindow = ev.Window
			heldSig.Set(true)
			s.updateSplit(splitDragging)
		case ui.PointerMove:
			if !state.active {
				return
			}
			delta := ev.Window.X - state.downWindow.X
			if spec.vertical {
				delta = ev.Window.Y - state.downWindow.Y
			}
			if delta != 0 {
				state.lastClickAt = time.Time{}
			}
			dir := float32(1)
			if spec.direction != nil {
				dir = spec.direction()
			}
			next := clamp(state.shownStart+dir*delta, spec.min(), spec.max())
			if spec.onChange != nil {
				spec.onChange(next)
			}
		case ui.PointerRelease:
			if !state.active {
				return
			}
			state.active = false
			heldSig.Set(false)
			s.updateSplit(splitCommit)
			if spec.onCommit != nil {
				spec.onCommit(spec.preferred())
			}
		case ui.PointerCancel:
			if !state.active {
				return
			}
			state.active = false
			heldSig.Set(false)
			s.updateSplit(splitCancel)
			if spec.onChange != nil {
				spec.onChange(state.start)
			}
			if spec.onCancel != nil {
				spec.onCancel(state.start)
			}
		}
	})

	back, forth := ui.KeyLeft, ui.KeyRight
	if spec.vertical {
		back, forth = ui.KeyUp, ui.KeyDown
	}
	divider.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		dir := float32(1)
		if spec.direction != nil {
			dir = spec.direction()
		}
		var next float32
		switch ev.Key {
		case back:
			next = clamp(spec.shown()-dir*splitterStep, spec.min(), spec.max())
		case forth:
			next = clamp(spec.shown()+dir*splitterStep, spec.min(), spec.max())
		default:
			return false
		}
		s.updateSplit(splitCommit)
		if spec.onChange != nil {
			spec.onChange(next)
		}
		if spec.onCommit != nil {
			spec.onCommit(next)
		}
		return true
	})
}
