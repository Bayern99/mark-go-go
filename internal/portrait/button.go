package portrait

import (
	"math"

	"github.com/egoist/mygo/ui"
)

var dangerRest, dangerHover, dangerPress Surface

func dangerSurfaces() {
	dangerRest = Surface{From: Tones.Danger.Solid, To: Tones.Danger.Solid, Shadows: Shadows{
		in(0, 1, 0, 0, white(0.16)),
		in(0, -1, 0, 0, black(0.12)),
		out(0, 1, 2, 0, colorWithAlpha(Tones.Danger.Solid, 0.24)),
	}}
	dangerHover = Surface{From: Tones.Danger.Solid.Mix(Colors.OnAccent, 0.08), To: Tones.Danger.Solid.Mix(Colors.OnAccent, 0.08), Shadows: Shadows{
		in(0, 1, 0, 0, white(0.2)),
		in(0, -1, 0, 0, black(0.14)),
		out(0, 2, 4, 0, colorWithAlpha(Tones.Danger.Solid, 0.3)),
	}}
	dangerPress = Surface{From: Tones.Danger.Solid.Mix(black(1), 0.08), To: Tones.Danger.Solid.Mix(black(1), 0.08), Shadows: Shadows{
		in(0, 1, 2, 0, black(0.2)),
		out(0, 0.5, 1, 0, colorWithAlpha(Tones.Danger.Solid, 0.2)),
	}}
}

type ButtonSpec struct {
	Look              Look
	Size              float32
	Leading, Trailing Icon
	Ink               ui.Color
	DangerText        bool
	Loading, Selected bool
	Disabled          bool
	Hint              string
	NoTooltip         bool
}

func ButtonWith(c *ui.Context, title, label string, spec ButtonSpec) ui.Element {
	if !spec.Disabled && (spec.Look == Danger || spec.DangerText) && spec.Leading == IconNone && colorHueDistance(Colors.Accent, Colors.Danger) <= 35 {
		spec.Leading = IconWarning
	}
	size, radius, padding, textStyle := buttonSize(spec.Size)
	b := ui.ButtonBase(c.Key(BoxKey(label))).Label(label).Height(size).Radius(radius).Gap(6).AlignItems(ui.Center).Justify(ui.Center)
	if title == "" {
		b.Size(size, size)
	} else {
		b.Padding(0, padding)
	}
	hint := spec.Hint
	if hint == "" {
		hint = label
	}
	if hint != title {
		if spec.NoTooltip {
			b.Description(hint)
		} else {
			Tooltip(c, b, hint)
		}
	}
	b.Selected(spec.Selected).Disabled(spec.Disabled || spec.Loading).Busy(spec.Loading)
	look := spec.Look
	if spec.Disabled {
		b.DimDisabled(false)
		switch look {
		case ActionPrimary, Accent, Danger:
			look = ActionSecondary
		}
	}
	feedback := looks[look]
	if spec.Selected && !spec.Disabled {
		feedback.rest = selectedButtonSurface(look)
		feedback.hover = feedback.rest
	}
	ink, hovered, pressed := pressLook(b, feedback)
	if spec.Disabled {
		ink = Colors.Ink2
	} else {
		if spec.Ink.A > 0 && !hovered && !pressed && !b.FocusVisible() {
			ink = spec.Ink
		}
		if spec.DangerText {
			ink = Tones.Danger.Ink
		}
	}
	b.Children(func() {
		if spec.Loading {
			Spinner(c, "Loading "+label)
		} else if spec.Leading.Glyph != "" {
			GlyphWith(c, spec.Leading, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Disabled || spec.Loading}).Shrink(0)
		}
		if title != "" {
			text := textStyle.Apply(ui.Text(c, title)).FontWeight(500).TextColor(ink).MaxLines(1).Ellipsis("…")
			if !spec.Disabled && look == Link && (hovered || pressed || spec.Selected) {
				text.Underline().UnderlineOffset(2)
			}
		}
		if spec.Trailing.Glyph != "" {
			GlyphWith(c, spec.Trailing, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Disabled || spec.Loading}).Shrink(0)
		}
	})
	return b
}

func buttonSize(size float32) (height, radius, padding float32, text TypeStyle) {
	switch size {
	case Sizes.Compact:
		return size, Radii.S, 8, Type.Meta
	case Sizes.Large:
		return size, Radii.M, 12, Type.UI
	default:
		return Sizes.Regular, Radii.M, 11, Type.UI
	}
}

func colorHueDistance(a, b ui.Color) float64 {
	difference := math.Abs(colorHue(a) - colorHue(b))
	return math.Min(difference, 360-difference)
}

func colorHue(c ui.Color) float64 {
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

func selectedButtonSurface(look Look) Surface {
	switch look {
	case ActionPrimary, ActionSecondary, Accent, Danger:
		return looks[look].press
	default:
		return Materials.Row
	}
}

func PrimaryButton(c *ui.Context, title, label string) ui.Element {
	return ButtonWith(c, title, label, ButtonSpec{Look: ActionPrimary})
}

func SecondaryButton(c *ui.Context, title, label string) ui.Element {
	return ButtonWith(c, title, label, ButtonSpec{Look: ActionSecondary})
}

func QuietIconButton(c *ui.Context, icon Icon, label string) ui.Element {
	return ButtonWith(c, "", label, ButtonSpec{Look: Quiet, Leading: icon})
}
