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
	preferred, shown, min, max, reset float32
	direction                         float32
	vertical                          bool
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
	overshoot, start float32
	active           bool
	revealAt         time.Time
}

func (d *splitterDrag) feedback(c *ui.Context, divider, handle ui.Element, held, vertical bool) {
	divider.FocusRing(false)
	focused := divider.FocusVisible()
	hover := handle.Hovered() && c.Preferences().Hover()
	switch {
	case held:
		d.revealAt = c.Now().Add(-portrait.Motion.Morph)
	case !hover:
		d.revealAt = time.Time{}
		if !focused {
			return
		}
	case d.revealAt.IsZero():
		d.revealAt = c.Now().Add(splitterDwell)
	}
	color := portrait.Colors.Ink2.Alpha(0.46)
	if held || focused {
		color = portrait.Colors.Accent
	} else if c.Preferences().HighContrast {
		color = portrait.Colors.Ink
	}
	revealAt := d.revealAt
	handle.DrawOver(func(p *ui.Painter, r ui.Rect) {
		ink := color
		if !held && !focused {
			elapsed := p.Now().Sub(revealAt)
			if elapsed < 0 {
				p.After(-elapsed)
				return
			}
			if elapsed < portrait.Motion.Morph && !p.Preferences().ReduceMotion {
				ink = color.Alpha(portrait.Motion.EaseOut.Easing()(float32(elapsed) / float32(portrait.Motion.Morph)))
				p.AnimationFrame()
			}
		}
		w, h := float32(splitterThickness), min(float32(splitterLength), r.H)
		if vertical {
			w, h = min(float32(splitterLength), r.W), splitterThickness
		}
		const radius = splitterThickness / 2.0
		grip := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(grip, ink, radius)
		if focused && !held {
			p.FocusRing(grip, [4]float32{radius, radius, radius, radius})
		}
	})
}

func (s *Shell) splitterValue(c *ui.Context, divider, handle ui.Element, spec splitterSpec) float32 {
	state := ui.Local(handle, "splitter drag", func() splitterDrag { return splitterDrag{} })
	dx, dy, held := handle.Dragged()
	canceled := handle.PressCanceled()
	state.feedback(c, divider, handle, held, spec.vertical)
	if held && !state.active || handle.Clicked() {
		divider.Focus(ui.FocusOptions{PreventScroll: true})
	}
	if held {
		s.updateSplit(splitDragging)
		if !state.active {
			state.active, state.start = true, spec.preferred
		}
	} else {
		wasActive := state.active
		state.active, state.overshoot = false, 0
		if wasActive {
			if canceled {
				s.updateSplit(splitCancel)
				return state.start
			}
			s.updateSplit(splitCommit)
		}
	}
	move, back, forth := dx, ui.KeyLeft, ui.KeyRight
	if spec.vertical {
		move, back, forth = dy, ui.KeyUp, ui.KeyDown
	}
	switch {
	case handle.DoubleClicked():
		s.updateSplit(splitCommit)
		state.overshoot = 0
		return spec.reset
	case held && move != 0:
		want := spec.shown + spec.direction*move + state.overshoot
		next := clamp(want, spec.min, spec.max)
		state.overshoot = want - next
		return next
	case divider.Shortcut(0, back):
		s.updateSplit(splitCommit)
		return clamp(spec.shown-spec.direction*splitterStep, spec.min, spec.max)
	case divider.Shortcut(0, forth):
		s.updateSplit(splitCommit)
		return clamp(spec.shown+spec.direction*splitterStep, spec.min, spec.max)
	}
	return spec.preferred
}
