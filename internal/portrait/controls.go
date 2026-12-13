package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Look int

const (
	Raised Look = iota
	Accent
	Quiet
	Danger
	Link
	ActionPrimary
	ActionSecondary
)

type feedback struct {
	rest, hover, press Surface
	ink, hoverInk      s.Color
	sink               float32
}

func controlLooksFor(colors Palette, materials MaterialSet, tones ToneScale, danger [3]Surface, dark bool) ([ActionSecondary + 1]feedback, RingSet) {
	quietPress := flat(black(0.11))
	if dark {
		quietPress = flat(white(0.13))
	}
	l := [ActionSecondary + 1]feedback{
		Raised: {materials.Raised, materials.RaisedHover, materials.RaisedPress, colors.Ink, colors.Ink, 0.975},
		Accent: {materials.AccentRaised, materials.AccentRaisedHover, materials.AccentRaisedPress, colors.OnAccent, colors.OnAccent, 0.975},
		Quiet:  {flat(s.Transparent), materials.Row, quietPress, colors.Ink2, colors.Ink, 0.97},
		Danger: {danger[0], danger[1], danger[2], tones.Danger.OnSolid, tones.Danger.OnSolid, 0.975},
		Link:   {flat(s.Transparent), flat(s.Transparent), flat(colors.AccentSoft), colors.Accent, colors.Accent, 0.975},
	}
	l[ActionPrimary] = actionRelief(l[Accent], true, dark)
	l[ActionSecondary] = actionRelief(l[Raised], false, dark)
	rings := RingSet{
		Field:   Shadows{out(0, 0, 0, 1, colors.Accent), out(0, 0, 0, 3, colors.Focus)},
		Editing: Shadows{out(0, 0, 0, 1, colors.Accent), out(0, 0, 0, 3, colors.Focus)},
		Invalid: Shadows{out(0, 0, 0, 1, colors.Danger), out(0, 0, 0, 3, tones.Danger.Soft)},
	}
	return l, rings
}

func lookInkColor(look Look) s.Color {
	switch look {
	case Accent, ActionPrimary, Danger:
		return s.Palette.AccentText
	case Link:
		return s.Palette.Accent
	case Quiet:
		return s.Color{}
	default:
		return s.Palette.Text
	}
}

func Press(b ui.Element, look Look) s.Color {
	return pressLook(b, look, false, false)
}

func pressLook(b ui.Element, look Look, selected, disabled bool) s.Color {
	c := ui.Current()
	if disabled {
		b.Style(s.Dynamic(func() s.Attr {
			return TokensOf(c).lookDisabledAttrs[look]
		}))
		return s.Color{}
	}
	press := ui.NewAnimated(0, ui.Animation{Duration: Motion.Press, Ease: easePress})
	heldOutside := ui.NewSignal(false)
	var held, over bool
	syncPress := func() {
		heldOutside.Set(held && !over)
		if !held || !over {
			press.Jump(0)
			return
		}
		if Motion.Press == 0 {
			press.Jump(1)
			return
		}
		press.Jump(0.3)
		press.Set(1)
	}
	b.OnPointer(func(ev ui.PointerEvent) {
		if !held || ev.Kind != ui.PointerMove {
			return
		}
		r := b.Bounds()
		in := ev.X >= 0 && ev.Y >= 0 && ev.X <= r.W && ev.Y <= r.H
		if in != over {
			over = in
			syncPress()
		}
	})
	b.OnPress(func(down bool) {
		held = down
		over = down
		syncPress()
	})
	b.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		p := press.Get()
		if heldOutside.Get() {
			if selected {
				return tok.lookSelectedAttrs[look]
			}
			return tok.lookRestAttrs[look]
		}
		if p <= 0 {
			if selected {
				return tok.lookSelectedAttrs[look]
			}
			return tok.lookAttrs[look]
		}
		if p >= 1 {
			return tok.lookPressedAttrs[look]
		}
		f := tok.looks[look]
		base := f.hover
		if selected {
			base = selectedButtonSurfaceFor(look, tok.looks, tok.Materials)
		}
		scale := 1 - (1-f.sink)*p
		return s.Of(
			base.Mix(f.press, p).Attr(),
			s.TextColor(f.hoverInk),
			s.Origin(0.5, 0.5),
			s.Y(0.5*p),
			s.Scale(scale),
		)
	}))
	return lookInkColor(look)
}

func pressLookReactive(b ui.Element, look Look, selected, disabled func() bool) s.Color {
	c := ui.Current()
	press := ui.NewAnimated(0, ui.Animation{Duration: Motion.Press, Ease: easePress})
	heldOutside := ui.NewSignal(false)
	var held, over bool
	syncPress := func() {
		heldOutside.Set(held && !over)
		if !held || !over {
			press.Jump(0)
			return
		}
		if Motion.Press == 0 {
			press.Jump(1)
			return
		}
		press.Jump(0.3)
		press.Set(1)
	}
	b.OnPointer(func(ev ui.PointerEvent) {
		if !held || ev.Kind != ui.PointerMove {
			return
		}
		r := b.Bounds()
		in := ev.X >= 0 && ev.Y >= 0 && ev.X <= r.W && ev.Y <= r.H
		if in != over {
			over = in
			syncPress()
		}
	})
	b.OnPress(func(down bool) {
		held = down
		over = down
		syncPress()
	})
	b.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		if disabled != nil && disabled() {
			eff := look
			switch eff {
			case ActionPrimary, Accent, Danger:
				eff = ActionSecondary
			}
			return tok.lookDisabledAttrs[eff]
		}
		sel := selected != nil && selected()
		p := press.Get()
		if heldOutside.Get() {
			if sel {
				return tok.lookSelectedAttrs[look]
			}
			return tok.lookRestAttrs[look]
		}
		if p <= 0 {
			if sel {
				return tok.lookSelectedAttrs[look]
			}
			return tok.lookAttrs[look]
		}
		if p >= 1 {
			return tok.lookPressedAttrs[look]
		}
		f := tok.looks[look]
		base := f.hover
		if sel {
			base = selectedButtonSurfaceFor(look, tok.looks, tok.Materials)
		}
		scale := 1 - (1-f.sink)*p
		return s.Of(
			base.Mix(f.press, p).Attr(),
			s.TextColor(f.hoverInk),
			s.Origin(0.5, 0.5),
			s.Y(0.5*p),
			s.Scale(scale),
		)
	}))
	return lookInkColor(look)
}

func RowHoverAttr() s.Attr {
	c := ui.Current()
	return s.Dynamic(func() s.Attr {
		return TokensOf(c).rowHoverAttr
	})
}

func RowHover(row ui.Element) ui.Element {
	return row.Style(RowHoverAttr())
}

func RowHoverWhen(row ui.Element, enabled func() bool) ui.Element {
	c := ui.Current()
	return row.Style(s.Dynamic(func() s.Attr {
		if !enabled() {
			return s.Of(ui.GradientFill(nil), s.Background(s.Transparent))
		}
		return TokensOf(c).rowHoverAttr
	}))
}

func RowFeedback(row ui.Element, hovered, pressed func() bool) ui.Element {
	c := ui.Current()
	return row.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		if pressed != nil && pressed() {
			return tok.rowPressAttr
		}
		if hovered != nil && hovered() {
			return tok.Materials.Row.Attr()
		}
		return s.Of(ui.GradientFill(nil), s.Background(s.Transparent))
	}))
}

func Reveal(e ui.Element, on func() bool) ui.Element {
	return e.Style(s.Opacity(func() float32 {
		if on() {
			return 1
		}
		return 0
	}))
}

func RevealFor(e ui.Element, on func() bool) ui.Element {
	c := ui.Current()
	return e.Style(s.Opacity(func() float32 {
		if on() || !c.Preferences().Hover() {
			return 1
		}
		return 0
	}))
}

type Segments struct {
	group string
}

var (
	trackBaseStyle    = s.Of(s.Padding(2), s.Gap(2), s.Radius(Radii.Track), s.Align(s.Center))
	segmentBaseStyle  = s.Of(s.Height(Sizes.Regular-4), s.Padding(0, 10), s.Radius(Radii.Segment), s.Align(s.Center), s.Justify(s.Center), s.MinWidth(0))
	segmentTitleStyle = s.Of(Type.UI.Attr(), s.FontWeight(500), s.ZIndex(1), s.MaxLines(1), s.Ellipsis("…"))
	capsuleBaseStyle  = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
	echoHoverStyle    = s.Of(capsuleBaseStyle, s.Radius(Radii.M))
)

func Track(group string, build func(seg *Segments)) ui.Element {
	t := ui.Row().Key(BoxKey(JoinKey("track:", group))).Role(ui.RoleTabList).FocusGroup(ui.Horizontal).
		Style(trackBaseStyle, DynamicStyle(func(tok *Tokens) s.Attr { return tok.trackAttr }))
	seg := &Segments{group: group}
	t.Children(func() { build(seg) })
	return t
}

func (seg *Segments) Segment(title, label string, selected func() bool) ui.Element {
	return seg.SegmentKey(label, title, label, selected)
}

func (seg *Segments) SegmentKey(key, title, label string, selected func() bool) ui.Element {
	c := ui.Current()
	b := ui.ButtonBase().Key(BoxKey(key)).Label(label).Role(ui.RoleTab).AccessSelected(selected).
		Style(segmentBaseStyle, s.Dynamic(func() s.Attr {
			tok := TokensOf(c)
			if selected() {
				return s.Of(s.TextColor(tok.Colors.Ink), s.ZIndex(0))
			}
			return s.Of(tok.rowHoverAttr, s.TextColor(tok.Colors.Ink2), s.Hover(s.TextColor(tok.Colors.Ink)), s.ZIndex(1))
		}))
	b.Children(func() {
		seg.Capsule(b, selected)
		ui.Text(title).Style(segmentTitleStyle)
	})
	return b
}

func (seg *Segments) Capsule(owner ui.Element, selected func() bool) {
	capsule(owner, selected, seg.group, Radii.Segment, func(tok *Tokens) s.Attr { return tok.paperCapsuleAttr })
}

func RowCapsule(owner ui.Element, selected func() bool, group string) {
	capsule(owner, selected, group, Radii.M, func(tok *Tokens) s.Attr { return tok.paperCapsuleAttr })
}

func RowWash(owner ui.Element, selected func() bool, group string) {
	owner.Group()
	capsule(owner, selected, group, Radii.M, func(tok *Tokens) s.Attr { return tok.echoAttr })
	ui.Show(selected, func() {
		ui.Row().Key("echo-hover").Style(echoHoverStyle, DynamicStyle(func(tok *Tokens) s.Attr {
			return s.Of(
				s.GroupHover(tok.Materials.Row.Attr()),
				s.GroupPressed(tok.rowPressAttr),
			)
		})).AccessHidden(true).IgnoreInput(true)
	})
}

func capsule(_ ui.Element, selected func() bool, group string, radius float32, surface func(*Tokens) s.Attr) {
	var trans s.Attr
	if group != "" {
		trans = CapsuleTransition(JoinKey("capsule:", group))
	}
	ui.Show(selected, func() {
		cap := ui.Row().Key("capsule").Style(capsuleBaseStyle, s.Radius(radius), DynamicStyle(surface)).
			AccessHidden(true).IgnoreInput(true)
		if group != "" {
			cap.Style(trans)
		}
	})
}

var inputFrameBaseStyle = s.Of(s.Height(Form.Field), s.Padding(0, Form.PopoverPad, 0, Form.PadX), s.Gap(Form.Gap), s.Radius(Radii.M), s.Align(s.Center))

func InputFrame() ui.Element {
	return ui.Row().Style(inputFrameBaseStyle, DynamicStyle(func(tok *Tokens) s.Attr {
		return s.Of(tok.sunkenAttr, s.FocusWithin(tok.fieldFocusAttr))
	}))
}

type PopoverSpec struct {
	Width, MaxHeight float32
	Title            string
	Placement        ui.Placement
	Opaque           bool
	Keyboard         bool
	OnPanel          func(ui.Element)
}

var (
	popoverPanelBaseStyle  = s.Of(s.Padding(Form.PopoverPad), s.Radius(Radii.L), s.Gap(Form.PopoverGap))
	popoverHeaderBaseStyle = s.Of(s.Width(s.Fill), s.Height(Form.PopoverHeader), s.Padding(0, Form.PadX), s.Align(s.Center))
)

func popoverPopAttr() s.Attr {
	c := ui.Current()
	return s.Dynamic(func() s.Attr { return TokensOf(c).popAttr })
}

func PopoverWithSpec(anchor ui.Element, open *ui.Signal[bool], spec PopoverSpec, build func()) {
	popover(anchor, open, spec, func() {
		body := func() {
			if spec.Title != "" {
				ui.Row().Style(popoverHeaderBaseStyle).Children(func() {
					PanelTitle(spec.Title)
				})
			}
			build()
		}
		if spec.MaxHeight > 0 {
			ui.ScrollView().Style(s.MaxHeight(spec.MaxHeight)).Children(body)
		} else {
			body()
		}
	})
}

func Popover(anchor ui.Element, open *ui.Signal[bool], build func()) {
	popover(anchor, open, PopoverSpec{}, build)
}

func popover(anchor ui.Element, open *ui.Signal[bool], spec PopoverSpec, build func()) {
	place := spec.Placement
	if place.Offset == 0 {
		place.Offset = Form.PopoverPad
	}
	widthStyle := s.Attr{}
	if spec.Width > 0 {
		widthStyle = s.Width(spec.Width)
	}
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		c := ui.Current()
		motion := Overlays.Popup.AttrFunc(func() bool {
			return spec.Keyboard || c.KeyboardInput() || anchor.FocusVisible()
		})
		popStyle := popoverPopAttr()
		if spec.Width > 0 {
			panel.Style(popoverPanelBaseStyle, widthStyle, popStyle, motion)
		} else if !place.MatchWidth {
			if w := anchor.Bounds().W; w > 0 {
				panel.Style(popoverPanelBaseStyle, s.MinWidth(w), popStyle, motion)
			} else {
				panel.Style(popoverPanelBaseStyle, popStyle, motion)
			}
		} else {
			panel.Style(popoverPanelBaseStyle, popStyle, motion)
		}
		if spec.OnPanel != nil {
			spec.OnPanel(panel)
		}
		build()
	}, place)
}
