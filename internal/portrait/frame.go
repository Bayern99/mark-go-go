package portrait

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

const FrameInset float32 = 4

var (
	FrameInnerRadius = Radii.M
	FrameOuterRadius = Radii.L
	frameTray        ui.Color
)

// Card presents content on an opaque sheet with a hairline edge. It is safe
// on Paper, Chrome, and Glass surfaces.
func Card(c *ui.Context, content ...func()) ui.Element {
	e := ui.Column(c).Radius(FrameInnerRadius)
	Materials.Sheet.Apply(e)
	if len(content) > 0 {
		e.Children(content[0])
	}
	return e
}

func RaisedCard(c *ui.Context) ui.Element {
	return Materials.Card.Apply(ui.Column(c).Radius(Radii.L))
}

func ClickableCardFeedback(c *ui.Context, card, target ui.Element) {
	animates := Animates(c, c.KeyboardInput())
	hover := ui.Animation{Duration: Motion.Hover, Ease: Motion.EaseOut.Easing()}
	press := ui.Animation{Duration: Motion.Press, Ease: Motion.EaseOut.Easing()}
	if !animates {
		hover.Duration, press.Duration = 0, 0
	}
	h := target.AnimateTo(hoverKey{}, flag(target.Hovered() && !target.Pressed()), hover)
	p := target.AnimateTo(pressKey{}, flag(target.Pressed()), press)
	if h == 0 && p == 0 {
		return
	}
	surface := Materials.Card
	surface.Shadows = slices.Clone(surface.Shadows)
	for i := range surface.Shadows {
		shadow := &surface.Shadows[i]
		if !shadow.Inset {
			shadow.Y += 1.5*h - 2*p
			shadow.Blur += 2*h - 3*p
			shadow.Color = shadow.Color.Alpha(float32(shadow.Color.A)/255 + 0.09*h)
		} else if shadow.Spread > 0 {
			shadow.Color = shadow.Color.Alpha(float32(shadow.Color.A)/255 + 0.12*h)
		}
	}
	surface.Apply(card)
}

// Frame presents a white panel inside a shallow gray tray. Its outer radius
// includes the four-point inset around the inner card. Gallery registrations
// restrict Frame to Paper so the translucent tray has a predictable backdrop.
func Frame(c *ui.Context, content ...func()) ui.Element {
	tray := ui.Column(c).Padding(FrameInset).Radius(FrameOuterRadius).Background(frameTray)
	tray.Children(func() {
		panel := Card(c).FillWidth().Grow(1)
		if len(content) > 0 {
			panel.Children(content[0])
		}
	})
	return tray
}
