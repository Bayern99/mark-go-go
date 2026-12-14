package portrait

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func SpaceCard(space Space, selected, dark bool) ui.Element {
	return SpaceCardWithPlate(space, selected, dark, nil)
}

var (
	spaceCardBase       = s.Of(s.Grow(1), s.MinWidth(0), s.Radius(Radii.M))
	spaceCardColStyle   = s.Of(s.Width(s.Fill), s.MinWidth(0), s.Gap(Form.HelpGap))
	spacePhotoBase      = s.Of(s.Width(s.Fill), s.MinWidth(0), s.Radius(Radii.M), s.Overflow(s.Clip))
	spaceOverlayFill    = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
	spaceDotStyle       = s.Of(s.Width(8), s.Height(8), s.Radius(Radii.Pill), s.NoShrink(true), s.Shadow(s.BoxShadow{Y: 0.75, Color: white(0.25), Inset: true}, s.BoxShadow{Spread: 0.5, Color: black(0.13), Inset: true}))
	spaceBannerColBase  = s.Of(spaceOverlayFill, s.Justify(s.Center), s.Align(s.Start), s.Padding(0, Settings.RowPadX), s.Gap(Form.HelpGap))
	spaceBannerTitle    = s.Of(Type.H4.Attr(), s.FixedLineHeight(Type.UI.Leading+2), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true))
	spaceRimBase        = s.Of(spaceOverlayFill, s.Radius(Radii.M))
	spaceCheckBadgeBase = s.Of(s.Position(s.Absolute), s.Top(Form.Gap), s.Right(Form.Gap), s.Radius(Radii.Pill), s.Width(IconSizes.L), s.Height(IconSizes.L), s.Background(s.Palette.Accent), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: black(0.20)}, s.BoxShadow{Y: 1, Color: white(0.25), Inset: true}), s.Align(s.Center), s.Justify(s.Center))
)

func SpaceCardWithPlate(space Space, selected, dark bool, plate *ui.Bitmap) ui.Element {
	return SpaceCardReactive(space, func() bool { return selected }, dark, plate)
}

func SpaceCardReactive(space Space, selected func() bool, dark bool, plate *ui.Bitmap) ui.Element {
	c := ui.Current()
	scheme := space.In(dark)
	description := fmt.Sprintf("%s. %s. Mark #%02X%02X%02X. Accent #%02X%02X%02X.", space.Element, scheme.PigmentNames(),
		scheme.Mark.R, scheme.Mark.G, scheme.Mark.B, scheme.Accent.R, scheme.Accent.G, scheme.Accent.B)
	card := ui.ButtonBase().Key(BoxKey(JoinKey("settings-space-", space.Name))).
		Label(JoinKey("Space: ", space.Label)).Description(description).AccessSelected(selected).Style(spaceCardBase)
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	card.OnPress(pressed.Set)
	banner := space.Polarity == PolarityHarmony
	isHovered := func() bool { return hovered.Get() && c.Preferences().Hover() }
	previewAt := ui.NewSignal(time.Time{})
	ui.Watch(func() [4]bool {
		return [4]bool{card.FocusVisible(), isHovered(), pressed.Get(), selected()}
	}, func(st, _ [4]bool) {
		focusVis, hov, prs, sel := st[0], st[1], st[2], st[3]
		switch {
		case focusVis && !prs:
			previewAt.Set(c.Now().Add(-Motion.Morph))
		case !hov || prs || sel || c.KeyboardInput():
			previewAt.Set(time.Time{})
		case previewAt.Peek().IsZero():
			previewAt.Set(c.Now().Add(320 * time.Millisecond))
		}
	})
	card.Children(func() {
		ui.Column().Style(spaceCardColStyle).Children(func() {
			photo := ui.Box().Style(spacePhotoBase)
			if banner {
				photo.Style(s.Height(Settings.SpaceBannerWidth / Settings.SpaceAspect))
			} else {
				photo.Style(s.AspectRatio(Settings.SpaceAspect))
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
					ui.Image(plate).Fit(ui.Cover).ObjectPosition(space.FocalX, focalY).Style(s.Width(s.Fill), s.Height(s.Fill)).IgnoreInput(true).AccessHidden(true)
				}
				if banner {
					spaceBanner(space, scheme, dark)
				}
				ui.Show(func() bool { return !previewAt.Get().IsZero() }, func() {
					box := ui.Box().Style(spaceOverlayFill).IgnoreInput(true).AccessHidden(true)
					var showAt time.Time
					ui.Effect(func() {
						showAt = previewAt.Get()
						box.Repaint()
					})
					box.Draw(func(p *ui.Painter, r ui.Rect) {
						if !showAt.IsZero() {
							paintSpacePreview(p, r, scheme, dark, banner, showAt)
						}
					})
				})
				ui.Show(func() bool { return selected() || isHovered() || pressed.Get() }, func() {
					spaceCardRim(pressed.Get, selected)
				})
			})
			if !banner {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(Form.Gap), s.Align(s.Center)).Children(func() {
					ui.Box().Style(spaceDotStyle, s.Background(scheme.Accent)).AccessHidden(true)
					Label(space.Label).Style(
						s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
						s.Dynamic(func() s.Attr {
							if selected() {
								return s.Of(s.FontWeight(600), s.TextColor(s.Palette.Accent))
							}
							return s.Of(s.FontWeight(500), s.TextColor(s.Palette.Text))
						}),
					)
				})
				Caption(space.Element).Style(s.Width(s.Fill), s.MaxLines(1), s.Ellipsis("…"))
			}
		})
	})
	return card
}

func spaceBanner(space Space, scheme Scheme, dark bool) {
	veil := scheme.From.Mix(scheme.Paper, 0.3)
	ui.Column().Style(spaceBannerColBase, ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: veil.Alpha(0.98)}, {Color: veil.Alpha(0.84), At: 0.22}, {Color: veil.Alpha(0), At: 0.72},
	}})).Children(func() {
		ui.Text(space.Label).Style(spaceBannerTitle)
		Caption(space.Element).Style(ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }), s.SingleLine(true))
		ui.Row().Style(s.Gap(3), s.Padding(Form.HelpGap, 0, 0, 0)).AccessHidden(true).Children(func() {
			for _, item := range SpaceGalleryGroups()[1] {
				ui.Box().Style(s.Width(15), s.Height(4), s.Radius(2), s.Background(item.In(dark).Accent))
			}
		})
	})
}

func spaceCardRim(pressed, selected func() bool) {
	c := ui.Current()
	ui.Box().Style(spaceRimBase, s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		var base s.Attr
		if selected() {
			base = s.Of(s.BorderWidth(Settings.SpaceSelectionRing), s.BorderColor(tok.Colors.Accent), s.Shadow(s.BoxShadow{Spread: 1, Color: tok.Colors.Paper, Inset: true}))
		} else {
			base = s.Of(s.BorderWidth(1), s.BorderColor(tok.Colors.Accent.Alpha(0.78)))
		}
		if pressed() {
			return s.Of(base, s.Background(black(0.1)))
		}
		return base
	})).IgnoreInput(true).AccessHidden(true)
	ui.Show(selected, func() {
		ui.Box().Style(spaceCheckBadgeBase).IgnoreInput(true).AccessHidden(true).
			Children(func() { Glyph(IconCheck, IconSizes.XS, s.Palette.AccentText) })
	})
}

func paintSpacePreview(p *ui.Painter, r ui.Rect, scheme Scheme, dark, banner bool, show time.Time) {
	elapsed := p.Now().Sub(show)
	if elapsed < 0 {
		p.RepaintAfter(-elapsed)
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
		p.RepaintNext()
	}
	ink := lightInk[0]
	if dark {
		ink = darkInk[0]
	}
	box := ui.Rect{X: x, Y: y, W: w, H: h}
	p.Shadow(box, 5, 0, 2, 5, 0, black(0.26*alpha))
	p.FillGradient(box, ui.LinearGradient{From: scheme.From.Alpha(alpha), To: scheme.To.Alpha(alpha), Angle: sceneryAngle}, 5)
	p.Border(box, ink.Alpha(0.14*alpha), 0.7, 5)
	part := func(left, top, width, height, radius float32, color s.Color) {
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
