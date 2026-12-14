package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const FrameInset float32 = 4

var FrameInnerRadius = Radii.M

func Card(content ...func()) ui.Element {
	e := ui.Column().Style(s.Radius(FrameInnerRadius), SurfaceStyle(func(t *Tokens) Surface { return t.Materials.Sheet }))
	if len(content) > 0 {
		e.Children(content[0])
	}
	return e
}

func RaisedCard() ui.Element {
	return ui.Column().Style(s.Radius(Radii.L), SurfaceStyle(func(t *Tokens) Surface { return t.Materials.Card }))
}

func clickableCardSurface(base Surface, h, p float32) Surface {
	if h <= 0 && p <= 0 {
		return base
	}
	out := base
	shadows := make(Shadows, len(base.Shadows))
	for i, sh := range base.Shadows {
		if !sh.Inset {
			sh.Y += 1.5*h - 2*p
			sh.Blur += 2*h - 3*p
			sh.Color = sh.Color.Alpha(float32(sh.Color.A)/255 + 0.09*h)
		} else if sh.Spread > 0 {
			sh.Color = sh.Color.Alpha(float32(sh.Color.A)/255 + 0.12*h)
		}
		shadows[i] = sh
	}
	out.Shadows = shadows
	return out
}

func ClickableCardFeedback(card, target ui.Element) {
	c := ui.Current()
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	target.OnHover(hovered.Set)
	target.OnPress(pressed.Set)
	card.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		p := float32(0)
		if pressed.Get() {
			p = 1
		}
		h := float32(0)
		if hovered.Get() && p == 0 {
			h = 1
		}
		if h == 0 && p == 0 {
			return tok.Materials.Card.Attr()
		}
		return clickableCardSurface(tok.Materials.Card, h, p).Attr()
	}))
}

func Frame(content ...func()) ui.Element {
	frame := RaisedCard().Style(s.Padding(FrameInset))
	if len(content) > 0 {
		frame.Children(content[0])
	}
	return frame
}
