package portrait

import (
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
	ink, hoverInk      ui.Color
	sink               float32
}

var (
	looks [ActionSecondary + 1]feedback
	Rings struct{ Field, Editing, Invalid Shadows }
)

func controlLooks(dark bool) {
	quietPress := flat(black(0.11))
	if dark {
		quietPress = flat(white(0.13))
	}
	looks = [ActionSecondary + 1]feedback{
		Raised: {Materials.Raised, Materials.RaisedHover, Materials.RaisedPress, Colors.Ink, Colors.Ink, 0.975},
		Accent: {Materials.AccentRaised, Materials.AccentRaisedHover, Materials.AccentRaisedPress, Colors.OnAccent, Colors.OnAccent, 0.975},
		Quiet:  {flat(ui.Transparent), Materials.Row, quietPress, Colors.Ink2, Colors.Ink, 0.97},
		Danger: {dangerRest, dangerHover, dangerPress, Tones.Danger.OnSolid, Tones.Danger.OnSolid, 0.975},
		Link:   {flat(ui.Transparent), flat(ui.Transparent), flat(Colors.AccentSoft), Colors.Accent, Colors.Accent, 0.975},
	}
	looks[ActionPrimary] = actionRelief(looks[Accent], true, dark)
	looks[ActionSecondary] = actionRelief(looks[Raised], false, dark)
	Rings = struct{ Field, Editing, Invalid Shadows }{
		Field:   Shadows{out(0, 0, 0, 1, Colors.Accent), out(0, 0, 0, 3, Colors.Focus)},
		Editing: Shadows{out(0, 0, 0, 1, Colors.Accent), out(0, 0, 0, 3, Colors.Focus)},
		Invalid: Shadows{out(0, 0, 0, 1, Colors.Danger), out(0, 0, 0, 3, Tones.Danger.Soft)},
	}
}

type hoverKey struct{}
type pressKey struct{}

var (
	hoverAnimKey  any = hoverKey{}
	pressAnimKey  any = pressKey{}
	revealAnimKey any = revealKey{}
)

func hoverProgress(e ui.Element, on bool) float32 {
	if on || Motion.Hover == 0 {
		return e.Jump(hoverAnimKey, flag(on))
	}
	return e.AnimateTo(hoverAnimKey, 0, ui.Animation{Duration: Motion.Hover, Ease: Motion.EaseOut.Easing()})
}

func pressProgress(e ui.Element, pressed bool) float32 {
	if pressed {
		if Motion.Press == 0 {
			return e.Jump(pressAnimKey, 1)
		}
		return e.AnimateTo(pressAnimKey, 1, ui.Animation{Duration: Motion.Press, Ease: Motion.EaseOut.Easing()})
	}
	return e.Jump(pressAnimKey, 0)
}

func Press(b ui.Element, look Look) ui.Color {
	f := looks[look]
	if b.IsDisabled() {
		f.rest.Apply(b)
		b.TransformOrigin(0.5, 0.5).Translate(0, 0).Scale(1, 1)
		return f.ink
	}
	hovered, pressed := b.Hovered(), b.Pressed()
	h := hoverProgress(b, hovered && !pressed)
	p := pressProgress(b, pressed)
	if p <= 0 {
		switch {
		case h <= 0:
			f.rest.Apply(b)
		case h >= 1:
			f.hover.Apply(b)
		default:
			f.rest.Mix(f.hover, h).Apply(b)
		}
		if p == 0 {
			b.TransformOrigin(0.5, 0.5).Translate(0, 0).Scale(1, 1)
		} else {
			scale := 1 - (1-f.sink)*p
			b.TransformOrigin(0.5, 0.5).Translate(0, 0.5*p).Scale(scale, scale)
		}
	} else {
		if p >= 1 {
			f.press.Apply(b)
		} else {
			base := f.rest
			if h >= 1 {
				base = f.hover
			} else if h > 0 {
				base = f.rest.Mix(f.hover, h)
			}
			base.Mix(f.press, p).Apply(b)
		}
		scale := 1 - (1-f.sink)*p
		b.TransformOrigin(0.5, 0.5).Translate(0, 0.5*p).Scale(scale, scale)
	}
	if hovered || pressed {
		return f.hoverInk
	}
	return f.ink
}

func RowHover(row ui.Element, on bool) {
	h := hoverProgress(row, on)
	p := pressProgress(row, row.Pressed())
	if p <= 0 {
		if h <= 0 {
			return
		}
		if h >= 1 {
			Materials.Row.Apply(row)
			return
		}
		flat(ui.Transparent).Mix(Materials.Row, h).Apply(row)
		return
	}
	press := looks[Quiet].press
	if p >= 1 {
		press.Apply(row)
		return
	}
	base := flat(ui.Transparent)
	if h >= 1 {
		base = Materials.Row
	} else if h > 0 {
		base = base.Mix(Materials.Row, h)
	}
	base.Mix(press, p).Apply(row)
}

func ClearHover(e ui.Element) {
	e.Jump(hoverAnimKey, 0)
	e.Jump(pressAnimKey, 0)
}

func Reveal(e ui.Element, on bool) ui.Element {
	if on || Motion.Hover == 0 {
		return e.Opacity(e.Jump(revealAnimKey, flag(on)))
	}
	return e.Opacity(e.AnimateTo(revealAnimKey, 0, ui.Animation{Duration: Motion.Hover, Ease: Motion.EaseOut.Easing()}))
}

func RevealFor(c *ui.Context, e ui.Element, on bool) ui.Element {
	visible := on || !c.Preferences().Hover()
	if visible || c.Preferences().ReduceMotion || Motion.Hover == 0 {
		return e.Opacity(e.Jump(revealAnimKey, flag(visible)))
	}
	return e.Opacity(e.AnimateTo(revealAnimKey, 0, ui.Animation{Duration: Motion.Hover, Ease: Motion.EaseOut.Easing()}))
}

type revealKey struct{}

func flag(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

type Segments struct {
	group string
}

var segmentTracks = map[string]*Segments{}

func segmentsFor(group string) *Segments {
	if s := segmentTracks[group]; s != nil {
		return s
	}
	if len(segmentTracks) >= 256 {
		clear(segmentTracks)
	}
	s := &Segments{group: group}
	segmentTracks[group] = s
	return s
}

func Track(c *ui.Context, group string, build func(s *Segments)) ui.Element {
	t := ui.Row(c.Key(BoxKey(JoinKey("track:", group)))).Role(ui.RoleTabList).FocusGroup(ui.Horizontal).Padding(2).Gap(2).Radius(Radii.Track).AlignItems(ui.Center)
	Materials.Track.Apply(t)
	s := segmentsFor(group)
	t.Children(func() { build(s) })
	return t
}

func (s *Segments) Segment(c *ui.Context, title, label string, selected bool) ui.Element {
	return s.SegmentKey(c, label, title, label, selected)
}

func (s *Segments) SegmentKey(c *ui.Context, key, title, label string, selected bool) ui.Element {
	b := ui.ButtonBase(c.Key(BoxKey(key))).Label(label).Role(ui.RoleTab).AccessSelected(selected).Height(Sizes.Regular-4).Padding(0, 10).Radius(Radii.Segment).AlignItems(ui.Center).Justify(ui.Center).MinWidth(0)
	if selected {
		ClearHover(b)
	} else {
		RowHover(b, b.Hovered())
		b.ZIndex(1)
	}
	ink := Colors.Ink2
	if selected || b.Hovered() {
		ink = Colors.Ink
	}
	b.Children(func() {
		s.Capsule(c, b, selected)
		text := Type.UI.Apply(ui.Text(c, title)).TextColor(ink).ZIndex(1).MaxLines(1).Ellipsis("…")
		if selected {
			text.FontWeight(500)
		}
	})
	return b
}

func (s *Segments) Capsule(c *ui.Context, owner ui.Element, selected bool) {
	capsule(c, owner, selected, s.group, Radii.Segment, Materials.PaperCapsule)
}

func RowCapsule(c *ui.Context, owner ui.Element, selected bool, group string) {
	capsule(c, owner, selected, group, Radii.M, Materials.PaperCapsule)
}

func RowWash(c *ui.Context, owner ui.Element, selected bool, group string) {
	capsule(c, owner, selected, group, Radii.M, flat(Materials.Echo))
	if !selected {
		return
	}
	hover := ui.Row(c.Key("echo-hover")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(Radii.M).AccessHidden(true).IgnoreInput(true)
	RowHover(hover, owner.Hovered())
}

func capsule(c *ui.Context, _ ui.Element, selected bool, group string, radius float32, surface Surface) {
	if !selected {
		return
	}
	capsule := ui.Row(c.Key("capsule")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).AccessHidden(true).IgnoreInput(true)
	surface.Apply(capsule)
	if group != "" {
		capsule.Transition(CapsuleTransition(c, JoinKey("capsule:", group)))
	}
}

func InputFrame(c *ui.Context) ui.Element {
	f := ui.Row(c).Height(Form.Field).Padding(0, Form.PopoverPad, 0, Form.PadX).Gap(Form.Gap).Radius(Radii.M).AlignItems(ui.Center)
	if f.FocusWithin() {
		Surface{From: Colors.Paper, To: Colors.Paper, Shadows: Rings.Field}.Apply(f)
	} else {
		Materials.Sunken.Apply(f)
	}
	return f
}

type PopoverSpec struct {
	Width, MaxHeight float32
	Title            string
	Placement        ui.Anchor
	Opaque           bool
	Keyboard         bool
}

func PopoverWithSpec(c *ui.Context, anchor ui.Element, open *bool, spec PopoverSpec, build func()) ui.Element {
	return popover(c, anchor, open, spec, func() {
		body := func() {
			if spec.Title != "" {
				ui.Row(c).FillWidth().Height(Form.PopoverHeader).Padding(0, Form.PadX).AlignItems(ui.Center).Children(func() {
					PanelTitle(c, spec.Title)
				})
			}
			build()
		}
		if spec.MaxHeight > 0 {
			ui.Scroll(c).MaxHeight(spec.MaxHeight).Children(body)
		} else {
			body()
		}
	})
}

func Popover(c *ui.Context, anchor ui.Element, open *bool, build func()) ui.Element {
	return popover(c, anchor, open, PopoverSpec{}, build)
}

func popover(c *ui.Context, anchor ui.Element, open *bool, spec PopoverSpec, build func()) ui.Element {
	keys := ui.Local(anchor, "popover keys", func() KeyTrigger { return KeyTrigger{} })
	keyboard := spec.Keyboard || keys != nil && keys.Live(c) || anchor.FocusVisible()
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.ObserveInput(func(ev ui.InputEvent) {
			if keys != nil {
				keys.Observe(ev)
			}
		})
		anchor.ObserveInput(func(ev ui.InputEvent) {
			if keys != nil && ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
				keys.dismiss = true
			}
		})
		panel.MinWidth(anchor.Bounds().W).Padding(Form.PopoverPad).Radius(Radii.L).Gap(Form.PopoverGap)
		if spec.Placement == ui.AnchorTopStart {
			panel.Margin(0, 0, Form.PopoverPad, 0).AttachTo(anchor, ui.AnchorTopStart, ui.AnchorBottomStart)
		} else {
			panel.Margin(Form.PopoverPad, 0, 0, 0)
		}
		if spec.Width > 0 {
			panel.Width(spec.Width)
		}
		Materials.Pop.Apply(panel)
		panel.AttachedOrigin().Transition(Overlays.Popup.Transition(c, keyboard))
		build()
	})
}
