package portrait

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

type Field struct {
	frame func() ui.Element
	input func() ui.Element
}

func (f Field) Frame() ui.Element { return f.frame() }
func (f Field) Input() ui.Element { return f.input() }

type FieldSpec struct {
	Label, Placeholder string
	Size               float32
	Leading            Icon
	Password           bool
	Invalid, Disabled  bool
	Trailing           func()
}

func TextField(c *ui.Context, value *string, spec FieldSpec) Field {
	height := spec.Size
	if height == 0 {
		height = Form.Field
	}
	label := spec.Label
	if label == "" {
		label = spec.Placeholder
	}
	frame := ui.Row(c).Height(height).Padding(0, Form.PadX).Gap(Form.Gap).Radius(Form.Radius).AlignItems(ui.Center)
	if spec.Disabled {
		frame.Opacity(0.5)
	}
	var input ui.Element
	frame.Children(func() {
		if spec.Leading.Glyph != "" {
			Glyph(c, spec.Leading, IconSizes.S, Colors.Ink3).Shrink(0)
		}
		input = Type.UI.Apply(ui.TextInputBase(c.Key("input"), value)).FocusRing(false).Grow(1).MinWidth(0).
			TextColor(Colors.Ink).Label(label).Placeholder(spec.Placeholder).Invalid(spec.Invalid).Disabled(spec.Disabled)
		if spec.Password {
			input.Password()
		}
		if spec.Trailing != nil {
			spec.Trailing()
		}
	})
	applyFieldLook(frame, spec.Invalid)
	return Field{frame: func() ui.Element { return frame }, input: func() ui.Element { return input }}
}

func applyFieldLook(frame ui.Element, invalid bool) {
	if invalid {
		Surface{From: Colors.Paper, To: Colors.Paper, Shadows: Rings.Invalid}.Apply(frame)
	} else if frame.FocusWithin() {
		Surface{From: Colors.Paper, To: Colors.Paper, Shadows: Rings.Field}.Apply(frame)
	} else {
		Surface{From: Colors.Paper, To: Colors.Paper, Shadows: Shadows{in(0, 0, 0, 1, Colors.Line)}}.Apply(frame)
	}
}

type SearchSpec struct {
	Placeholder, Label string
	ClearLabel         string
	Shortcut           []string
	Size               float32
	SingleFocusRing    bool
	OnClear            func()
}

func SearchField(c *ui.Context, value *string, spec SearchSpec) Field {
	if spec.Placeholder == "" {
		spec.Placeholder = "Search"
	}
	label := spec.Label
	if label == "" {
		label = spec.Placeholder
	}
	height := spec.Size
	if height == 0 {
		height = Form.Field
	}
	frame := ui.Row(c).Height(height).Padding(0, Form.PadX).Gap(Form.Gap).Radius(Form.Radius).AlignItems(ui.Center)
	var input ui.Element
	frame.Children(func() {
		Glyph(c, IconMagnifyingGlass, IconSizes.S, Colors.Ink3).Shrink(0)
		input = Type.UI.Apply(ui.TextInputBase(c.Key("input"), value)).FocusRing(false).Grow(1).MinWidth(0).Label(label).Placeholder(spec.Placeholder)
		if *value == "" && len(spec.Shortcut) != 0 {
			Kbd(c, spec.Shortcut...).Shrink(0)
		} else if *value != "" {
			clearLabel := spec.ClearLabel
			if clearLabel == "" {
				clearLabel = "Clear " + label
			}
			clear := ButtonWith(c, "", clearLabel, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconX})
			if clear.Clicked() {
				*value = ""
				if spec.OnClear != nil {
					spec.OnClear()
				}
			}
		}
	})
	if spec.SingleFocusRing && frame.FocusWithin() {
		Surface{From: Colors.Paper, To: Colors.Paper, Shadows: Shadows{out(0, 0, 0, 1, Colors.Accent), out(0, 0, 0, 3, Colors.Focus)}}.Apply(frame)
	} else {
		applyFieldLook(frame, false)
	}
	return Field{frame: func() ui.Element { return frame }, input: func() ui.Element { return input }}
}

type AreaSpec struct {
	Label, Placeholder string
	Rows               int
	MinHeight          float32
	Mono, Invalid      bool
	Disabled           bool
	Bare               bool
}

func TextArea(c *ui.Context, value *string, spec AreaSpec) ui.Element {
	if spec.Rows == 0 {
		spec.Rows = 3
	}
	height := max(Form.AreaMin, float32(spec.Rows)*Type.UI.Leading+2*Form.AreaPadY)
	if spec.MinHeight != 0 {
		height = max(spec.MinHeight, float32(spec.Rows)*Type.UI.Leading+2*Form.AreaPadY)
	}
	frame := ui.Row(c).Height(height).Padding(Form.AreaPadY, Form.PadX).Radius(Form.Radius).AlignItems(ui.Start)
	if spec.Disabled {
		frame.Opacity(0.5)
	}
	var input ui.Element
	frame.Children(func() {
		style := Type.UI
		if spec.Mono {
			style = Type.CodeSmall
		}
		input = style.Apply(ui.TextAreaBase(c.Key("input"), value)).FocusRing(false).Grow(1).MinWidth(0).MinHeight(0).Height(max(0, height-2*Form.AreaPadY)).
			TextColor(Colors.Ink).Label(spec.Label).Placeholder(spec.Placeholder).Invalid(spec.Invalid).Disabled(spec.Disabled)
	})
	if !spec.Bare {
		applyFieldLook(frame, spec.Invalid)
	}
	return input
}

func FormRow(c *ui.Context, label, help string, control func()) ui.Element {
	return ui.Column(c).FillWidth().Padding(0, 0, Form.Gap, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(Form.LabelGap).Children(func() {
			if label != "" {
				Type.Meta.Apply(ui.Text(c, label)).FontWeight(500).TextColor(Colors.Ink2)
			}
			if control != nil {
				control()
			}
		})
		if help != "" {
			Caption(c, help).Padding(Form.HelpGap, 0, 0, 0).Wrap()
		}
	})
}

type Option struct{ Value, Label string }

type SelectSpec struct {
	Label       string
	Placeholder string
	Size        float32
	Width       float32
}

func Select(c *ui.Context, selected *string, options []Option, spec SelectSpec) ui.Element {
	root := ui.Row(c).AlignItems(ui.Center)
	open := ui.Local(root, "select open", func() bool { return false })
	var trigger ui.Element
	root.Children(func() {
		title, chosen := *selected, false
		for _, option := range options {
			if option.Value == *selected {
				title, chosen = option.Label, true
			}
		}
		if !chosen && spec.Placeholder != "" {
			title = spec.Placeholder
		}
		trigger = Menu(c.Key("menu"), open, func(menu *MenuBuilder) {
			for _, option := range options {
				option := option
				item := menu.Radio(MenuItemSpec{Label: option.Label}, option.Value == *selected)
				if item.Clicked() {
					*selected = option.Value
				}
			}
		})
		trigger.Label(spec.Label).Height(spec.Size).Padding(0, Form.PadX).Radius(Form.Radius).Gap(Form.Gap).AlignItems(ui.Center)
		if spec.Size == 0 {
			trigger.Height(Form.FieldCompact)
		}
		if spec.Width != 0 {
			trigger.Width(spec.Width)
		} else {
			trigger.MinWidth(Form.SelectMin).MaxWidth(Form.SelectMax)
		}
		Press(trigger, ActionSecondary)
		trigger.Children(func() {
			ink := Colors.Ink
			if !chosen {
				ink = Colors.Ink3
			}
			Type.UI.Apply(ui.Text(c, title)).TextColor(ink).Grow(1).MaxLines(1).Ellipsis("…")
			Glyph(c, IconCaretDown, IconSizes.XS, Colors.Ink3).Shrink(0)
		})
	})
	return trigger
}

func Stepper(c *ui.Context, value *float32, lo, hi, step float32, format func(float32) string) ui.Element {
	if format == nil {
		format = func(v float32) string { return fmt.Sprintf("%g", v) }
	}
	group := ui.Row(c).Role(ui.RoleGroup).Label("Value").Height(Form.FieldCompact).
		AlignItems(ui.Center).Shrink(0).Radius(Radii.M).Clip()
	Materials.Raised.Apply(group)
	line := Colors.LineStrong
	if c.Preferences().HighContrast {
		line = Colors.Ink2
		group.InsetShadow(0, 0, 0, 1, line)
	}
	divider := func() {
		ui.Box(c).Size(1, Form.FieldCompact-10).Background(line).Shrink(0).IgnoreInput(true).AccessHidden(true)
	}
	group.Children(func() {
		minus := stepperButton(c, "Decrease value", IconMinus, *value <= lo)
		divider()
		readout := ui.Row(c).FillHeight().MinWidth(54).Padding(0, 10).Shrink(0).Justify(ui.Center).AlignItems(ui.Center)
		Materials.Sunken.Apply(readout)
		readout.Children(func() {
			Type.UI.Apply(ui.Text(c, format(*value))).TextColor(Colors.Ink).FontWeight(500).FontFeatures("tnum").SingleLine()
		})
		divider()
		plus := stepperButton(c, "Increase value", IconPlus, *value >= hi)
		if minus.Clicked() {
			*value = max(lo, *value-step)
		}
		if plus.Clicked() {
			*value = min(hi, *value+step)
		}
	})
	return group
}

func stepperButton(c *ui.Context, label string, icon Icon, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).Size(Form.FieldCompact, Form.FieldCompact).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Disabled(disabled).DimDisabled(false).FocusRingOffset(-3)
	ink := Colors.Ink2
	var depth float32
	if b.IsDisabled() {
		ink = Colors.Ink4
		if c.Preferences().HighContrast {
			ink = Colors.Ink3
		}
	} else {
		hover, pressed := b.Hovered(), b.Pressed()
		h := hoverProgress(b, hover)
		depth = pressProgress(b, pressed)
		press := looks[Quiet].press
		press.Shadows = Materials.Sunken.Shadows
		flat(ui.Transparent).Mix(Materials.Row, h).Mix(press, depth).Apply(b)
		if hover || pressed || c.Preferences().HighContrast {
			ink = Colors.Ink
		}
	}
	b.Children(func() {
		Glyph(c, icon, IconSizes.S, ink).Translate(0, 0.5*depth)
	})
	return b
}
