package portrait

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func SpaceCard(c *ui.Context, space Space, selected, dark bool) ui.Element {
	return SpaceCardWithPlate(c, space, selected, dark, nil)
}

type spaceCardMeta struct {
	scheme               Scheme
	element, description string
}

func SpaceCardWithPlate(c *ui.Context, space Space, selected, dark bool, plate *ui.Bitmap) ui.Element {
	scheme := space.In(dark)
	card := ui.ButtonBase(c.Key(BoxKey(JoinKey("settings-space-", space.Name))))
	meta := ui.Local(card, "space card", func() spaceCardMeta { return spaceCardMeta{} })
	if meta.scheme != scheme || meta.element != space.Element || meta.description == "" {
		meta.scheme, meta.element = scheme, space.Element
		meta.description = fmt.Sprintf("%s. %s. Mark #%02X%02X%02X. Accent #%02X%02X%02X.", space.Element, scheme.PigmentNames(),
			scheme.Mark.R, scheme.Mark.G, scheme.Mark.B, scheme.Accent.R, scheme.Accent.G, scheme.Accent.B)
	}
	card.Label(JoinKey("Space: ", space.Label)).Description(meta.description).AccessSelected(selected).Grow(1).MinWidth(0).Radius(Radii.M)
	banner := space.Polarity == PolarityHarmony
	hovered, pressed := card.Hovered() && c.Preferences().Hover(), card.Pressed()
	preview := spacePreviewTime(c, card, hovered && !pressed && !selected)
	card.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(Form.HelpGap).Children(func() {
			photo := ui.Box(c).FillWidth().MinWidth(0).Radius(Radii.M).Clip()
			if banner {
				photo.Height(Settings.SpaceBannerWidth / Settings.SpaceAspect)
			} else {
				photo.AspectRatio(Settings.SpaceAspect)
			}
			if plate == nil {
				space.Preview(photo, dark)
			}
			photo.Children(func() {
				if plate != nil {
					focalY := space.FocalY
					if banner {
						focalY = 0.72
					}
					ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, focalY).IgnoreInput(true).AccessHidden(true)
				}
				if banner {
					spaceBanner(c, space, scheme, dark)
				}
				if !preview.IsZero() {
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true).
						Draw(func(p *ui.Painter, r ui.Rect) { paintSpacePreview(p, r, scheme, dark, banner, preview) })
				}
				if selected || hovered || pressed {
					spaceCardRim(c, pressed, selected)
				}
			})
			if !banner {
				ui.Row(c).FillWidth().MinWidth(0).Gap(Form.Gap).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(8, 8).Radius(Radii.Pill).Background(scheme.Accent).Shrink(0).
						InsetShadow(0, 0.75, 0, 0, white(0.25)).InsetShadow(0, 0, 0, 0.5, black(0.13)).AccessHidden(true)
					name := Label(c, space.Label).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
					if selected {
						name.FontWeight(600).TextColor(Colors.Accent)
					}
				})
				Caption(c, space.Element).FillWidth().MaxLines(1).Ellipsis("…")
			}
		})
	})
	return card
}

func spaceBanner(c *ui.Context, space Space, scheme Scheme, dark bool) {
	veil := scheme.From.Mix(scheme.Paper, 0.3)
	ui.Column(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).Justify(ui.Center).AlignItems(ui.Start).
		Padding(0, Settings.RowPadX).Gap(Form.HelpGap).
		LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: veil.Alpha(0.98)}, {Color: veil.Alpha(0.84), At: 0.22}, {Color: veil.Alpha(0), At: 0.72},
		}}).Children(func() {
		Type.H4.Apply(ui.Text(c, space.Label)).FixedLineHeight(Type.UI.Leading + 2).FontWeight(600).TextColor(Colors.Ink).SingleLine()
		Caption(c, space.Element).TextColor(Colors.Ink2).SingleLine()
		ui.Row(c).Gap(3).Padding(Form.HelpGap, 0, 0, 0).AccessHidden(true).Children(func() {
			for _, item := range SpaceGalleryGroups()[1] {
				ui.Box(c).Size(15, 4).Radius(2).Background(item.In(dark).Accent)
			}
		})
	})
}

func spaceCardRim(c *ui.Context, pressed, selected bool) {
	rim := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(Radii.M).IgnoreInput(true).AccessHidden(true)
	if selected {
		rim.Border(Settings.SpaceSelectionRing, Colors.Accent).InsetShadow(0, 0, 0, 1, Colors.Paper)
		button := ui.Box(c).Absolute().Top(Form.Gap).Right(Form.Gap).Radius(Radii.Pill).Size(IconSizes.L, IconSizes.L)
		button.Background(Colors.Accent).InsetShadow(0, 1, 0, 0, white(0.25)).Shadow(0, 1, 3, 0, black(0.20)).
			AlignItems(ui.Center).Justify(ui.Center).IgnoreInput(true).AccessHidden(true).
			Children(func() { Glyph(c, IconCheck, IconSizes.XS, Colors.OnAccent) })
	} else {
		rim.Border(1, Colors.Accent.Alpha(0.78))
	}
	if pressed {
		rim.Background(black(0.1))
	}
}

func spacePreviewTime(c *ui.Context, card ui.Element, hover bool) time.Time {
	show := ui.Local(card, "space preview", func() time.Time { return time.Time{} })
	switch {
	case card.FocusVisible() && !card.Pressed():
		*show = c.Now().Add(-Motion.Morph)
	case !hover || c.KeyboardInput():
		*show = time.Time{}
	case show.IsZero():
		*show = c.Now().Add(320 * time.Millisecond)
	}
	return *show
}

func paintSpacePreview(p *ui.Painter, r ui.Rect, scheme Scheme, dark, banner bool, show time.Time) {
	elapsed := p.Now().Sub(show)
	if elapsed < 0 {
		p.After(-elapsed)
		return
	}
	w := min(float32(124), r.W*0.76, r.H*1.4)
	if banner && r.W < 310 {
		return
	}
	x := r.X + (r.W-w)/2
	if banner {
		x = r.X + r.W - w - 36
	}
	h := w * 0.56
	y := r.Y + (r.H-h)/2
	alpha := float32(1)
	if elapsed < Motion.Morph && !p.Preferences().ReduceMotion {
		alpha = Motion.EaseOut.Easing()(float32(elapsed) / float32(Motion.Morph))
		y += 3 * (1 - alpha)
		p.AnimationFrame()
	}
	ink := lightInk[0]
	if dark {
		ink = darkInk[0]
	}
	box := ui.Rect{X: x, Y: y, W: w, H: h}
	p.Shadow(box, 5, 0, 2, 5, 0, black(0.26*alpha))
	p.FillGradient(box, ui.LinearGradient{From: scheme.From.Alpha(alpha), To: scheme.To.Alpha(alpha), Angle: sceneryAngle}, 5)
	p.Stroke(box, ink.Alpha(0.14*alpha), 5, 0.7)
	part := func(left, top, width, height, radius float32, color ui.Color) {
		p.Fill(ui.Rect{X: x + left*w, Y: y + top*h, W: width * w, H: height * h}, color.Alpha(alpha), radius)
	}
	part(.28, .06, .68, .88, 3, scheme.Paper)
	part(.04, .2, .20, .13, 2, scheme.Accent)
	part(.06, .43, .15, .046, 1, ink.Alpha(.52))
	part(.06, .56, .11, .046, 1, ink.Alpha(.52))
	part(.36, .22, .29, .078, 1, ink)
	part(.36, .41, .51, .046, 1, ink.Alpha(.48))
	part(.36, .53, .42, .046, 1, ink.Alpha(.48))
	part(.36, .71, .23, .045, 1, scheme.Accent)
}
