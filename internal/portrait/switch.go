package portrait

import "github.com/egoist/mygo/ui"

const (
	switchWidth  = 36
	switchHeight = 20
	switchInset  = 2
)

type switchThumbKey struct{}

func Switch(c *ui.Context, on *bool) ui.Element {
	control := ui.SwitchBase(c, on).Size(switchWidth, switchHeight).Radius(Radii.Pill).
		FocusRing(false).Cursor(ui.CursorPointer)
	var position float32
	if c.KeyboardInput() || c.Preferences().ReduceMotion {
		position = control.Jump(switchThumbKey{}, flag(*on))
	} else {
		position = control.AnimateTo(switchThumbKey{}, flag(*on), switchSpring)
	}
	off := Colors.Ink3
	if c.Preferences().HighContrast {
		off = Colors.Ink2
	}
	control.Background(off.Mix(Tones.Accent.Solid, max(0, min(position, 1))))
	contrast := c.Preferences().HighContrast
	stretch := float32(0)
	if !contrast {
		control.InsetShadow(0, 1, 1.5, 0, black(0.22)).InsetShadow(0, -0.5, 0, 0, white(0.18))
	}
	if Animates(c, c.KeyboardInput()) {
		stretch = 2.5 * pressProgress(control, control.Pressed())
	}
	at := position
	if c.Direction() == ui.RightToLeft {
		at = 1 - at
	}
	focusVisible := control.FocusVisible()
	thumbInk := Colors.Paper
	thumbTop, thumbBase := thumbInk, thumbInk.Mix(black(1), 0.055)
	if IsDark() {
		thumbTop, thumbBase = thumbInk.Mix(white(1), 0.17), thumbInk
	}
	control.DrawOver(func(p *ui.Painter, r ui.Rect) {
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
			p.Stroke(thumb, white(0.34), diameter/2, 0.5)
		}
		if focusVisible {
			p.FocusRing(r, [4]float32{Radii.Pill, Radii.Pill, Radii.Pill, Radii.Pill})
		}
	})
	return control
}
