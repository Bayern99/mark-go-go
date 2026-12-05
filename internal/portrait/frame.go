package portrait

import "github.com/egoist/mygo/ui"

const FrameInset float32 = 4

var (
	FrameInnerRadius = Radii.M
)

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
	hovered, pressed := target.Hovered(), target.Pressed()
	var h, p float32
	if !animates {
		h = target.Jump(hoverAnimKey, flag(hovered && !pressed))
		p = target.Jump(pressAnimKey, flag(pressed))
	} else {
		h = hoverProgress(target, hovered && !pressed)
		p = pressProgress(target, pressed)
	}
	if h <= 0 && p <= 0 {
		Materials.Card.Apply(card)
		return
	}
	h = max(0, min(h, 1))
	p = max(0, min(p, 1))
	surface := Materials.Card
	if surface.material != nil {
		card.Material(surface.material)
	} else if surface.From == surface.To {
		card.Background(surface.From)
	} else {
		card.Gradient(surface.From, surface.To, 180)
	}
	card.NoShadow()
	for i := len(surface.Shadows) - 1; i >= 0; i-- {
		shadow := surface.Shadows[i]
		if !shadow.Inset {
			shadow.Y += 1.5*h - 2*p
			shadow.Blur += 2*h - 3*p
			shadow.Color = shadow.Color.Alpha(float32(shadow.Color.A)/255 + 0.09*h)
		} else if shadow.Spread > 0 {
			shadow.Color = shadow.Color.Alpha(float32(shadow.Color.A)/255 + 0.12*h)
		}
		if shadow.Inset {
			card.InsetShadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
		} else {
			card.Shadow(shadow.X, shadow.Y, shadow.Blur, shadow.Spread, shadow.Color)
		}
	}
}

func Frame(c *ui.Context, content ...func()) ui.Element {
	frame := RaisedCard(c).Padding(FrameInset)
	if len(content) > 0 {
		frame.Children(content[0])
	}
	return frame
}
