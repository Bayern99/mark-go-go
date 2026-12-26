package portrait

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func dangerSurfacesFor(colors Palette, tones ToneScale) [3]Surface {
	rest := Surface{From: tones.Danger.Solid, To: tones.Danger.Solid, Shadows: Shadows{
		in(0, 1, 0, 0, white(0.16)),
		in(0, -1, 0, 0, black(0.12)),
		out(0, 1, 2, 0, colorWithAlpha(tones.Danger.Solid, 0.24)),
	}}
	hover := Surface{From: tones.Danger.Solid.Mix(colors.OnAccent, 0.08), To: tones.Danger.Solid.Mix(colors.OnAccent, 0.08), Shadows: Shadows{
		in(0, 1, 0, 0, white(0.2)),
		in(0, -1, 0, 0, black(0.14)),
		out(0, 2, 4, 0, colorWithAlpha(tones.Danger.Solid, 0.3)),
	}}
	press := Surface{From: tones.Danger.Solid.Mix(black(1), 0.08), To: tones.Danger.Solid.Mix(black(1), 0.08), Shadows: Shadows{
		in(0, 1, 2, 0, black(0.2)),
		out(0, 0.5, 1, 0, colorWithAlpha(tones.Danger.Solid, 0.2)),
	}}
	return [3]Surface{rest, hover, press}
}

type ButtonSpec struct {
	Look              Look
	Size              float32
	Leading, Trailing Icon
	Ink               s.Color
	DangerText        bool
	Loading, Selected bool
	SelectedFunc      func() bool
	Disabled          bool
	DisabledFunc      func() bool
	Hint              string
	NoTooltip         bool
}

var (
	buttonBaseStyle        = s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))
	buttonCompactStyle     = s.Of(buttonBaseStyle, s.Height(Sizes.Compact), s.Radius(Radii.S))
	buttonRegularStyle     = s.Of(buttonBaseStyle, s.Height(Sizes.Regular), s.Radius(Radii.M))
	buttonLargeStyle       = s.Of(buttonBaseStyle, s.Height(Sizes.Large), s.Radius(Radii.M))
	buttonCompactIconStyle = s.Of(buttonCompactStyle, s.Width(Sizes.Compact))
	buttonRegularIconStyle = s.Of(buttonRegularStyle, s.Width(Sizes.Regular))
	buttonLargeIconStyle   = s.Of(buttonLargeStyle, s.Width(Sizes.Large))
	buttonCompactTextPad   = s.Of(buttonCompactStyle, s.Padding(0, 8))
	buttonRegularTextPad   = s.Of(buttonRegularStyle, s.Padding(0, 11))
	buttonLargeTextPad     = s.Of(buttonLargeStyle, s.Padding(0, 12))
	buttonTitleUIStyle     = s.Of(Type.UI.Attr(), s.FontWeight(500), s.MaxLines(1), s.Ellipsis("…"))
	buttonTitleMetaStyle   = s.Of(Type.Meta.Attr(), s.FontWeight(500), s.MaxLines(1), s.Ellipsis("…"))
	linkUnderlineStyle     = s.Of(s.Underline(true), s.UnderlineOffset(2))
	linkHoverUnderline     = s.Of(s.GroupHover(linkUnderlineStyle), s.GroupPressed(linkUnderlineStyle))
)

func ButtonWith(title, label string, spec ButtonSpec) ui.Element {
	return ReaderTypography{Scale: 1}.ButtonWith(title, label, spec)
}

func (f ReaderTypography) ButtonWith(title, label string, spec ButtonSpec) ui.Element {
	sizeAttr, textAttr := buttonLayoutAttrs(spec.Size, title == "")
	b := ui.ButtonBase().Key(BoxKey(label)).Label(label).Style(sizeAttr)
	if f.Scale != 1 {
		height, face := Sizes.Regular, Type.UI
		switch spec.Size {
		case Sizes.Compact:
			height, face = Sizes.Compact, Type.Meta
		case Sizes.Large:
			height = Sizes.Large
		}
		b.Style(s.Height(height * f.Scale))
		if title == "" {
			b.Style(s.Width(height * f.Scale))
		}
		textAttr = s.Of(textAttr, f.Style(face).Attr())
	}
	hint := spec.Hint
	if hint == "" {
		hint = label
	}
	if hint != title {
		if spec.NoTooltip {
			b.Description(hint)
		} else {
			Tooltip(b, hint)
		}
	}
	var ink s.Color
	look := spec.Look
	if spec.SelectedFunc != nil || spec.DisabledFunc != nil {
		selectedFn := spec.SelectedFunc
		if selectedFn == nil {
			sel := spec.Selected
			selectedFn = func() bool { return sel }
		}
		disabledFn := spec.DisabledFunc
		if disabledFn == nil {
			dis := spec.Disabled
			disabledFn = func() bool { return dis }
		}
		b.Checked(selectedFn).Disabled(func() bool { return disabledFn() || spec.Loading }).Busy(spec.Loading)
		if spec.DisabledFunc != nil || spec.Disabled {
			b.DimDisabled(false)
		}
		if look == Link && !spec.Disabled {
			b.Group()
		}
		ink = pressLookReactive(b, look, selectedFn, disabledFn)
	} else {
		b.Checked(spec.Selected).Disabled(spec.Disabled || spec.Loading).Busy(spec.Loading)
		if spec.Disabled {
			b.DimDisabled(false)
			switch look {
			case ActionPrimary, Accent, Danger:
				look = ActionSecondary
			}
		}
		if look == Link && !spec.Disabled {
			b.Group()
		}
		ink = pressLook(b, look, spec.Selected, spec.Disabled)
	}
	if !spec.Disabled {
		if spec.DangerText {
			c := ui.Current()
			b.Style(s.Dynamic(func() s.Attr {
				danger := TokensOf(c).Tones.Danger.Ink
				return s.Of(s.TextColor(danger), s.Hover(s.TextColor(danger)), s.Pressed(s.TextColor(danger)))
			}))
			ink = s.Palette.Danger
		} else if spec.Ink.IsSet() {
			c := ui.Current()
			customInk := spec.Ink
			b.Style(s.Dynamic(func() s.Attr {
				hi := TokensOf(c).looks[look].hoverInk
				return s.Of(s.TextColor(customInk), s.Hover(s.TextColor(hi)), s.Pressed(s.TextColor(hi)), s.FocusVisible(s.TextColor(hi)))
			}))
			ink = customInk
		}
	}
	autoWarn := !spec.Disabled && (spec.Look == Danger || spec.DangerText) && spec.Leading == IconNone
	b.Children(func() {
		if spec.Loading {
			Spinner("Loading " + label)
		} else if spec.Leading.Glyph != "" {
			GlyphWith(spec.Leading, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Disabled || spec.Loading}).Style(s.NoShrink(true))
		} else if autoWarn {
			c := ui.Current()
			ui.Show(func() bool {
				tok := TokensOf(c)
				return colorHueDistance(tok.Colors.Accent, tok.Colors.Danger) <= 35
			}, func() {
				GlyphWith(IconWarning, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Disabled || spec.Loading}).Style(s.NoShrink(true))
			})
		}
		if title != "" {
			text := ui.Text(title).Style(textAttr)
			if !spec.Disabled && look == Link {
				if spec.Selected {
					text.Style(linkUnderlineStyle)
				} else {
					text.Style(linkHoverUnderline)
				}
			}
		}
		if spec.Trailing.Glyph != "" {
			GlyphWith(spec.Trailing, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Disabled || spec.Loading}).Style(s.NoShrink(true))
		}
	})
	return b
}

func buttonLayoutAttrs(size float32, iconOnly bool) (s.Attr, s.Attr) {
	switch size {
	case Sizes.Compact:
		if iconOnly {
			return buttonCompactIconStyle, buttonTitleMetaStyle
		}
		return buttonCompactTextPad, buttonTitleMetaStyle
	case Sizes.Large:
		if iconOnly {
			return buttonLargeIconStyle, buttonTitleUIStyle
		}
		return buttonLargeTextPad, buttonTitleUIStyle
	default:
		if iconOnly {
			return buttonRegularIconStyle, buttonTitleUIStyle
		}
		return buttonRegularTextPad, buttonTitleUIStyle
	}
}

func colorHueDistance(a, b s.Color) float64 {
	difference := math.Abs(colorHue(a) - colorHue(b))
	return math.Min(difference, 360-difference)
}

func colorHue(c s.Color) float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	maximum := math.Max(r, math.Max(g, b))
	minimum := math.Min(r, math.Min(g, b))
	delta := maximum - minimum
	if delta == 0 {
		return 0
	}
	var hue float64
	switch maximum {
	case r:
		hue = math.Mod((g-b)/delta, 6)
	case g:
		hue = (b-r)/delta + 2
	default:
		hue = (r-g)/delta + 4
	}
	if hue < 0 {
		hue += 6
	}
	return hue * 60
}

func selectedButtonSurfaceFor(look Look, looks [ActionSecondary + 1]feedback, materials MaterialSet) Surface {
	switch look {
	case ActionPrimary, ActionSecondary, Accent, Danger:
		return looks[look].press
	default:
		return materials.Row
	}
}

func PrimaryButton(title, label string) ui.Element {
	return ButtonWith(title, label, ButtonSpec{Look: ActionPrimary})
}

func SecondaryButton(title, label string) ui.Element {
	return ButtonWith(title, label, ButtonSpec{Look: ActionSecondary})
}

func QuietIconButton(icon Icon, label string) ui.Element {
	return ButtonWith("", label, ButtonSpec{Look: Quiet, Leading: icon})
}
