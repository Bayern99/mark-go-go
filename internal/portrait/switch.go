package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	switchWidth  = 36
	switchHeight = 20
	switchInset  = 2
)

var (
	switchBaseStyle   = s.Of(s.Width(switchWidth), s.Height(switchHeight), s.Radius(Radii.Pill), s.Cursor(s.CursorPointer))
	switchTrackShadow = Shadows{in(0, 1, 1.5, 0, black(0.22)), in(0, -0.5, 0, 0, white(0.18))}.Attr()
	switchNoShadow    = s.Shadow(s.BoxShadow{})
)

func flag(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func Switch(on *ui.Signal[bool]) ui.Element {
	c := ui.Current()
	control := ui.SwitchBase(on).Style(switchBaseStyle).FocusRing(false)
	pos := ui.NewAnimated(flag(on.Peek()), switchSpring)
	ui.Watch(on.Get, func(v, _ bool) {
		target := flag(v)
		if c.KeyboardInput() || c.Preferences().ReduceMotion {
			pos.Jump(target)
		} else {
			pos.Set(target)
		}
	})
	press := ui.NewAnimated(0, ui.Animation{Duration: Motion.Press, Ease: easePress})
	control.OnPress(func(down bool) {
		if !down || !animatesFor(c, c.KeyboardInput()) {
			press.Jump(0)
			return
		}
		if Motion.Press == 0 {
			press.Jump(1)
			return
		}
		press.Jump(0.3)
		press.Set(1)
	})
	control.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		p := max(0, min(pos.Get(), 1))
		off := tok.Colors.Ink3
		hc := c.Preferences().HighContrast
		if hc {
			off = tok.Colors.Ink2
		}
		bg := s.Background(off.Mix(tok.Tones.Accent.Solid, p))
		if hc {
			return s.Of(bg, switchNoShadow)
		}
		return s.Of(bg, switchTrackShadow)
	}))
	var at, stretch float32
	var focusVisible bool
	ui.Effect(func() {
		v := pos.Get()
		if c.Direction() == ui.RightToLeft {
			v = 1 - v
		}
		at = v
		if animatesFor(c, c.KeyboardInput()) {
			stretch = 2.5 * press.Get()
		} else {
			stretch = 0
		}
		focusVisible = control.FocusVisible()
		control.Repaint()
	})
	control.DrawOver(func(p *ui.Painter, r ui.Rect) {
		tok := TokensIn(p)
		contrast := p.Preferences().HighContrast
		thumbInk := tok.Colors.Paper
		thumbTop, thumbBase := thumbInk, thumbInk.Mix(black(1), 0.055)
		if tok.Dark {
			thumbTop, thumbBase = thumbInk.Mix(white(1), 0.17), thumbInk
		}
		diameter := r.H - 2*switchInset
		thumb := ui.Rect{
			X: r.X + switchInset + at*(r.W-r.H-stretch),
			Y: r.Y + switchInset,
			W: diameter + stretch,
			H: diameter,
		}
		if contrast {
			p.Fill(thumb, thumbInk, diameter/2)
		} else {
			p.Shadow(thumb, diameter/2, 0, 1, 2, 0, black(0.33))
			p.FillGradient(thumb, ui.LinearGradient{From: thumbTop, To: thumbBase, Angle: 180}, diameter/2)
			p.Border(thumb, white(0.34), 0.5, diameter/2)
		}
		if focusVisible {
			p.FocusRing(r, Radii.Pill)
		}
	})
	return control
}
