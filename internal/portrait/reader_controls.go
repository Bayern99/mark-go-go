package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	sliderStyle        = s.Of(s.Height(Sizes.Regular), s.Padding(0, 8), s.MinWidth(0))
	radioRowStyle      = s.Of(s.Gap(8), s.MinHeight(Sizes.Compact), s.Align(s.Center))
	radioBoxStyle      = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	radioLabelBase     = s.Of(s.TextColor(s.Palette.Text), s.MinWidth(0), s.Wrap(true))
	dateFieldBase      = s.Of(s.Width(s.Fill), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Height(Form.Field), s.Padding(0, Form.PadX), s.Radius(Form.Radius))
	segmentedTrackBase = s.Of(s.Padding(2), s.Gap(2), s.Radius(Radii.Track), s.Align(s.Center), s.AlignSelf(s.Start), s.NoShrink(true))
	segmentedItemBase  = s.Of(s.Height(Sizes.Regular-4), s.Padding(0, 10), s.Radius(Radii.Segment), s.Align(s.Center), s.Justify(s.Center), s.MinWidth(0))
	segmentedCapBase   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(Radii.Segment))
	segmentedTextBase  = s.Of(Type.UI.Attr(), s.ZIndex(1), s.MaxLines(1), s.Ellipsis("…"))
)

func Slider(value *ui.Signal[float64], lo, hi float64) ui.Element {
	sl := ui.SliderBase(value, lo, hi).Style(sliderStyle)
	var cur float64
	var focusVisible bool
	ui.Effect(func() {
		cur = value.Get()
		focusVisible = sl.FocusVisible()
		sl.Repaint()
	})
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		tok := TokensIn(p)
		inset := float32(8)
		left, right := r.X+inset, r.X+r.W-inset
		y := r.Y + r.H/2
		progress := float32(0)
		if hi > lo {
			progress = float32(min(max((cur-lo)/(hi-lo), 0), 1))
		}
		x := left + (right-left)*progress
		p.Fill(ui.Rect{X: left, Y: y - 2, W: max(0, right-left), H: 4}, tok.Colors.FillStrong, 2)
		p.Fill(ui.Rect{X: left, Y: y - 2, W: max(0, x-left), H: 4}, tok.Colors.Accent, 2)
		thumb := ui.Rect{X: x - 8, Y: y - 8, W: 16, H: 16}
		p.Fill(thumb, tok.Colors.Paper, 8)
		p.Border(thumb, tok.Colors.Accent, 1.5, 8)
		if focusVisible {
			p.FocusRing(thumb, 8)
		}
	})
	return sl
}

func Radio[T comparable](selected *ui.Signal[T], value T, label string) ui.Element {
	return radioWithLabel(selected, value, label, Type.Small, 400)
}

func CompactRadio[T comparable](selected *ui.Signal[T], value T, label string) ui.Element {
	return radioWithLabel(selected, value, label, Type.UI, 400)
}

func radioWithLabel[T comparable](selected *ui.Signal[T], value T, label string, textStyle TypeStyle, weight int) ui.Element {
	r := ui.RadioBase(selected, value).Style(radioRowStyle).FocusRing(false)
	hovered := ui.NewSignal(false)
	r.OnHover(hovered.Set)
	r.Children(func() {
		box := ui.Box().Style(radioBoxStyle).AccessHidden(true)
		var chosen, isHovered, focusVisible bool
		ui.Effect(func() {
			chosen = selected.Get() == value
			isHovered = hovered.Get()
			focusVisible = r.FocusVisible()
			box.Repaint()
		})
		box.Draw(func(p *ui.Painter, bounds ui.Rect) {
			tok := TokensIn(p)
			fill, border := tok.Colors.Paper, tok.Colors.Ink3
			if chosen {
				border = tok.Colors.Accent
			} else if p.Preferences().HighContrast {
				border = tok.Colors.Ink2
			} else if isHovered {
				fill, border = tok.Colors.AccentSoft, tok.Colors.Accent
			}
			p.Fill(bounds, fill, 8)
			p.Border(bounds, border, 1, 8)
			if chosen {
				p.Fill(ui.Rect{X: bounds.X + 5, Y: bounds.Y + 5, W: 6, H: 6}, tok.Colors.Accent, 3)
			}
			if focusVisible {
				p.FocusRing(bounds, 8)
			}
		})
		ui.Text(label).Style(textStyle.Attr(), s.FontWeight(s.Weight(weight)), radioLabelBase).AccessHidden(true)
	})
	return r.Label(label)
}

func (f ReaderTypography) Radio(selected *ui.Signal[string], value, label string) ui.Element {
	return radioWithLabel(selected, value, label, f.Style(Type.Small), 400).Style(s.MinHeight(Sizes.Compact * f.Scale))
}

func (f ReaderTypography) DateField(date *ui.Signal[time.Time], label string) ui.Element {
	return DateField(date, label).Style(s.Height(Form.Field*f.Scale), f.Style(Type.UI).Attr())
}

func DateField(date *ui.Signal[time.Time], label string) ui.Element {
	d := ui.DateInput(date).Label(label).FocusRing(false).Style(dateFieldBase)
	applyFieldLook(d, nil)
	return d
}

type SegmentedSpec struct {
	Track, Capsule func(*Tokens) Surface
	Group          string
	Wrap           func() bool
}

func Segmented(selected *ui.Signal[int], options []string, label string) ui.Element {
	return ReaderTypography{Scale: 1}.Segmented(selected, options, label)
}

func (f ReaderTypography) Segmented(selected *ui.Signal[int], options []string, label string) ui.Element {
	return f.segmentedWith(selected, options, label,
		DynamicStyle(func(t *Tokens) s.Attr { return t.trackAttr }),
		DynamicStyle(func(t *Tokens) s.Attr { return t.Materials.Raised.Attr() }),
		"",
		func() bool { return false },
	)
}

func SegmentedWithSpec(selected *ui.Signal[int], options []string, label string, spec SegmentedSpec) ui.Element {
	return ReaderTypography{Scale: 1}.SegmentedWithSpec(selected, options, label, spec)
}

func (f ReaderTypography) SegmentedWithSpec(selected *ui.Signal[int], options []string, label string, spec SegmentedSpec) ui.Element {
	wrap := spec.Wrap
	if wrap == nil {
		wrap = func() bool { return false }
	}
	return f.segmentedWith(selected, options, label, SurfaceStyle(spec.Track), SurfaceStyle(spec.Capsule), spec.Group, wrap)
}

func (f ReaderTypography) segmentedWith(selected *ui.Signal[int], options []string, label string, trackAttr, capsuleAttr s.Attr, group string, wrap func() bool) ui.Element {
	c := ui.Current()
	parts := ui.SegmentedBase(selected)
	track := parts.Group.Label(label).Style(segmentedTrackBase, trackAttr)
	var capTrans s.Attr
	if group != "" {
		capTrans = CapsuleTransition("capsule:" + group)
	}
	track.Children(func() {
		for i, option := range options {
			idx := i
			isSelected := func() bool { return selected.Get() == idx }
			segment := parts.Segment().Style(segmentedItemBase, s.Height((Sizes.Regular-4)*f.Scale), s.Dynamic(func() s.Attr {
				tok := TokensOf(c)
				if isSelected() {
					return s.Of(s.TextColor(tok.Colors.Ink), s.ZIndex(0))
				}
				return s.Of(tok.rowHoverAttr, s.TextColor(tok.Colors.Ink2), s.Hover(s.TextColor(tok.Colors.Ink)), s.ZIndex(1))
			}), s.Dynamic(func() s.Attr {
				if wrap() {
					return s.Of(s.Height(s.Auto), s.MinHeight((Sizes.Regular-4)*f.Scale), s.Padding(3, 10))
				}
				return s.Of(s.Height((Sizes.Regular - 4) * f.Scale))
			})).FocusRing(true)
			segment.Children(func() {
				ui.Show(isSelected, func() {
					cap := ui.Box().Key("selected").Style(segmentedCapBase, capsuleAttr).AccessHidden(true).IgnoreInput(true)
					if group != "" {
						cap.Style(capTrans)
					}
				})
				ui.Text(option).Style(segmentedTextBase, f.Style(Type.UI).Attr(), s.FontWeight(func() s.Weight {
					if isSelected() {
						return s.Medium
					}
					return s.Regular
				}), s.Dynamic(func() s.Attr {
					if wrap() {
						return s.Of(s.MinWidth(0), s.MaxLines(0), s.Wrap(true), s.TextAlign(s.Center))
					}
					return s.Of(s.MaxLines(1))
				}))
			})
		}
	})
	return track
}
