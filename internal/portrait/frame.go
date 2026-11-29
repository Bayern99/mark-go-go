package portrait

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

const FrameInset float32 = 4

var (
	FrameInnerRadius = Radii.M
	FrameOuterRadius = Radii.L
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

func Frame(c *ui.Context, content ...func()) ui.Element {
	frame := RaisedCard(c).Padding(FrameInset)
	if len(content) > 0 {
		frame.Children(content[0])
	}
	return frame
}
