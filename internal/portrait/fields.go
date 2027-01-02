package portrait

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Field struct {
	frame ui.Element
	input *ui.TextInputElement
}

func (f Field) Frame() ui.Element           { return f.frame }
func (f Field) Input() *ui.TextInputElement { return f.input }

type FieldSpec struct {
	Label, Placeholder string
	Size               float32
	Leading            Icon
	Password           bool
	Invalid, Disabled  bool
	InvalidFunc        func() bool
	Trailing           func()
}

var (
	fieldFrameBase     = s.Of(s.Width(s.Fill), s.MinWidth(80), s.Padding(0, Form.PadX), s.Gap(Form.Gap), s.Radius(Form.Radius), s.Align(s.Center))
	fieldInputStyle    = s.Of(Type.UI.Attr(), s.Grow(1), s.MinWidth(0), s.TextColor(s.Palette.Text))
	areaFrameBase      = s.Of(s.Width(s.Fill), s.Padding(Form.AreaPadY, Form.PadX), s.Radius(Form.Radius), s.Align(s.Start))
	formRowOuter       = s.Of(s.Width(s.Fill), s.Padding(0, 0, Form.Gap, 0))
	formRowInner       = s.Of(s.Width(s.Fill), s.Gap(Form.LabelGap))
	formRowLabelBase   = s.Of(Type.Meta.Attr(), s.FontWeight(500))
	selectTriggerBase  = s.Of(s.Padding(0, Form.PadX), s.Radius(Form.Radius), s.Gap(Form.Gap), s.Align(s.Center))
	selectTitleBase    = s.Of(Type.UI.Attr(), s.Grow(1), s.MaxLines(1), s.Ellipsis("…"))
	stepperGroupBase   = s.Of(s.Height(Form.FieldCompact), s.Align(s.Center), s.NoShrink(true), s.Radius(Radii.M), s.Overflow(s.Clip))
	stepperReadoutBase = s.Of(s.Height(s.Fill), s.MinWidth(54), s.Padding(0, 10), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center))
	stepperReadoutText = s.Of(Type.UI.Attr(), s.TextColor(s.Palette.Text), s.FontWeight(500), s.FontFeatures("tnum"), s.SingleLine(true))
	stepperBtnBase     = s.Of(s.Width(Form.FieldCompact), s.Height(Form.FieldCompact), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
)

func (f ReaderTypography) TextField(value *ui.Signal[string], spec FieldSpec) Field {
	if spec.Size == 0 {
		spec.Size = Form.Field
	}
	spec.Size *= f.Scale
	field := TextField(value, spec)
	field.input.Style(f.Style(Type.UI).Attr())
	return field
}

func TextField(value *ui.Signal[string], spec FieldSpec) Field {
	height := spec.Size
	if height == 0 {
		height = Form.Field
	}
	label := spec.Label
	if label == "" {
		label = spec.Placeholder
	}
	invalidFn := spec.InvalidFunc
	if invalidFn == nil {
		inv := spec.Invalid
		invalidFn = func() bool { return inv }
	}
	frame := ui.Row().Style(fieldFrameBase, s.Height(height))
	if spec.Disabled {
		frame.Style(s.Opacity(0.5))
	}
	var input *ui.TextInputElement
	frame.Children(func() {
		if spec.Leading.Glyph != "" {
			Glyph(spec.Leading, IconSizes.S, s.Palette.TextMuted).Style(s.NoShrink(true))
		}
		input = ui.TextInputBase(value).Placeholder(spec.Placeholder).Password(spec.Password)
		input.Key("input").FocusRing(false).Style(fieldInputStyle).Label(label).Invalid(invalidFn).Disabled(spec.Disabled)
		if spec.Trailing != nil {
			spec.Trailing()
		}
	})
	applyFieldLook(frame, invalidFn)
	return Field{frame: frame, input: input}
}

func applyFieldLook(frame ui.Element, invalid func() bool) {
	c := ui.Current()
	frame.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		if invalid != nil && invalid() {
			return Surface{From: tok.Colors.Paper, To: tok.Colors.Paper, Shadows: tok.Rings.Invalid}.Attr()
		}
		rest := Surface{From: tok.Colors.Paper, To: tok.Colors.Paper, Shadows: Shadows{in(0, 0, 0, 1, tok.Colors.Line)}}.Attr()
		return s.Of(rest, s.FocusWithin(tok.fieldFocusAttr))
	}))
}

type SearchSpec struct {
	Placeholder, Label string
	ClearLabel         string
	Shortcut           []string
	Size               float32
	SingleFocusRing    bool
	OnClear            func()
}

func SearchField(value *ui.Signal[string], spec SearchSpec) Field {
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
	frame := ui.Row().Style(fieldFrameBase, s.Height(height))
	var input *ui.TextInputElement
	frame.Children(func() {
		Glyph(IconMagnifyingGlass, IconSizes.S, s.Palette.TextMuted).Style(s.NoShrink(true))
		input = ui.TextInputBase(value).Placeholder(spec.Placeholder)
		input.Key("input").FocusRing(false).Style(fieldInputStyle).Label(label)
		if len(spec.Shortcut) != 0 {
			ui.Show(func() bool { return value.Get() == "" }, func() {
				Kbd(spec.Shortcut...).Style(s.NoShrink(true))
			})
		}
		ui.Show(func() bool { return value.Get() != "" }, func() {
			clearLabel := spec.ClearLabel
			if clearLabel == "" {
				clearLabel = "Clear " + label
			}
			clear := ButtonWith("", clearLabel, ButtonSpec{Look: Quiet, Size: Sizes.Compact, Leading: IconX})
			clear.OnClick(func() {
				value.Set("")
				if spec.OnClear != nil {
					spec.OnClear()
				}
			})
		})
	})
	applyFieldLook(frame, nil)
	return Field{frame: frame, input: input}
}

type AreaSpec struct {
	Label, Placeholder string
	Rows               int
	RowsFunc           func() int
	MinHeight          float32
	Mono, Invalid      bool
	InvalidFunc        func() bool
	Disabled           bool
	Bare               bool
}

func TextArea(value *ui.Signal[string], spec AreaSpec) *ui.TextAreaElement {
	return ReaderTypography{Scale: 1}.TextArea(value, spec)
}

func areaHeight(scale, minHeight, padY float32, rows int) float32 {
	if rows <= 0 {
		rows = 3
	}
	base := Form.AreaMin * scale
	if minHeight != 0 {
		base = minHeight * scale
	}
	return max(base, float32(rows)*Type.UI.Leading*scale+2*padY)
}

func (f ReaderTypography) TextArea(value *ui.Signal[string], spec AreaSpec) *ui.TextAreaElement {
	padY := Form.AreaPadY * f.Scale
	var height float32
	if spec.RowsFunc == nil {
		height = areaHeight(f.Scale, spec.MinHeight, padY, spec.Rows)
	}
	invalidFn := spec.InvalidFunc
	if invalidFn == nil {
		inv := spec.Invalid
		invalidFn = func() bool { return inv }
	}
	frame := ui.Row().Style(areaFrameBase, s.Padding(padY, Form.PadX))
	if spec.RowsFunc != nil {
		frame.Style(s.Height(func() float32 { return areaHeight(f.Scale, spec.MinHeight, padY, spec.RowsFunc()) }))
	} else {
		frame.Style(s.Height(height))
	}
	if spec.Disabled {
		frame.Style(s.Opacity(0.5))
	}
	var input *ui.TextAreaElement
	frame.Children(func() {
		textStyle := Type.UI
		if spec.Mono {
			textStyle = Type.CodeSmall
		}
		input = ui.TextAreaBase(value).Placeholder(spec.Placeholder)
		input.Key("input").FocusRing(false).
			Style(f.Style(textStyle).Attr(), s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.TextColor(s.Palette.Text)).
			Label(spec.Label).Invalid(invalidFn).Disabled(spec.Disabled)
		if spec.RowsFunc != nil {
			input.Style(s.Height(func() float32 { return max(0, areaHeight(f.Scale, spec.MinHeight, padY, spec.RowsFunc())-2*padY) }))
		} else {
			input.Style(s.Height(max(0, height-2*padY)))
		}
	})
	if !spec.Bare {
		applyFieldLook(frame, invalidFn)
	}
	return input
}

func FormRow(label, help string, control func()) ui.Element {
	return ui.Column().Style(formRowOuter).Children(func() {
		ui.Column().Style(formRowInner).Children(func() {
			if label != "" {
				ui.Text(label).Style(formRowLabelBase, ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }))
			}
			if control != nil {
				control()
			}
		})
		if help != "" {
			Caption(help).Style(s.Padding(Form.HelpGap, 0, 0, 0), s.Wrap(true))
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

func Select(selected *ui.Signal[string], options []Option, spec SelectSpec) ui.Element {
	return ReaderTypography{Scale: 1}.Select(selected, options, spec)
}

func (f ReaderTypography) Select(selected *ui.Signal[string], options []Option, spec SelectSpec) ui.Element {
	root := ui.Row().Style(s.Align(s.Center))
	open := ui.NewSignal(false)
	var trigger ui.Element
	root.Children(func() {
		trigger = Menu(open, func(menu *MenuBuilder) {
			cur := selected.Peek()
			for _, option := range options {
				option := option
				item := menu.Radio(MenuItemSpec{Label: option.Label}, option.Value == cur)
				item.OnClick(func() {
					selected.Set(option.Value)
				})
			}
		})
		h := spec.Size
		if h == 0 {
			h = Form.FieldCompact
		}
		trigger.Label(spec.Label).Style(selectTriggerBase, s.Height(h*f.Scale))
		if spec.Width != 0 {
			trigger.Style(s.Width(spec.Width))
		} else {
			trigger.Style(s.MinWidth(Form.SelectMin), s.MaxWidth(Form.SelectMax))
		}
		Press(trigger, ActionSecondary)
		resolveTitle := func() (string, bool) {
			cur := selected.Get()
			for _, option := range options {
				if option.Value == cur {
					return option.Label, true
				}
			}
			if spec.Placeholder != "" {
				return spec.Placeholder, false
			}
			return cur, false
		}
		trigger.Children(func() {
			ui.Text(func() string {
				title, _ := resolveTitle()
				return title
			}).Style(selectTitleBase, f.Style(Type.UI).Attr(), s.TextColor(func() s.Color {
				_, chosen := resolveTitle()
				if !chosen {
					return s.Palette.TextMuted
				}
				return s.Palette.Text
			}))
			Glyph(IconCaretDown, IconSizes.XS, s.Palette.TextMuted).Style(s.NoShrink(true))
		})
	})
	return trigger
}

func Stepper(value *ui.Signal[float32], lo, hi, step float32, format func(float32) string) ui.Element {
	c := ui.Current()
	if format == nil {
		format = func(v float32) string { return fmt.Sprintf("%g", v) }
	}
	group := ui.Row().Role(ui.RoleGroup).Label("Value").Style(stepperGroupBase, s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		if c.Preferences().HighContrast {
			sf := tok.Materials.Raised
			sh := append(Shadows{in(0, 0, 0, 1, tok.Colors.Ink2)}, sf.Shadows...)
			sf.Shadows = sh
			return sf.Attr()
		}
		return tok.Materials.Raised.Attr()
	}))
	divider := func() {
		ui.Box().Style(s.Width(1), s.Height(Form.FieldCompact-10), s.NoShrink(true), s.Background(func() s.Color {
			tok := TokensOf(c)
			if c.Preferences().HighContrast {
				return tok.Colors.Ink2
			}
			return tok.Colors.LineStrong
		})).IgnoreInput(true).AccessHidden(true)
	}
	group.Children(func() {
		minus := stepperButton("Decrease value", IconMinus, func() bool { return value.Get() <= lo })
		divider()
		readout := ui.Row().Style(stepperReadoutBase, DynamicStyle(func(t *Tokens) s.Attr { return t.sunkenAttr }))
		readout.Children(func() {
			ui.Text(func() string { return format(value.Get()) }).Style(stepperReadoutText)
		})
		divider()
		plus := stepperButton("Increase value", IconPlus, func() bool { return value.Get() >= hi })
		minus.OnClick(func() {
			value.Set(max(lo, value.Peek()-step))
		})
		plus.OnClick(func() {
			value.Set(min(hi, value.Peek()+step))
		})
	})
	return group
}

func stepperButton(label string, icon Icon, disabled func() bool) ui.Element {
	c := ui.Current()
	b := ui.ButtonBase().Key(label).Label(label).Style(stepperBtnBase).Disabled(disabled).DimDisabled(false).FocusRingOffset(-3)
	b.Group()
	b.Style(s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		hc := c.Preferences().HighContrast
		if disabled() {
			ink := tok.Colors.Ink4
			if hc {
				ink = tok.Colors.Ink3
			}
			return s.Of(s.TextColor(ink), s.Background(s.Transparent))
		}
		restInk := tok.Colors.Ink2
		if hc {
			restInk = tok.Colors.Ink
		}
		press := tok.looks[Quiet].press
		press.Shadows = tok.Materials.Sunken.Shadows
		return s.Of(
			flat(s.Transparent).Attr(),
			s.TextColor(restInk),
			s.Hover(tok.Materials.Row.Attr(), s.TextColor(tok.Colors.Ink)),
			s.Pressed(press.Attr(), s.TextColor(tok.Colors.Ink)),
		)
	}))
	b.Children(func() {
		Glyph(icon, IconSizes.S, s.Color{}).Style(s.GroupPressed(s.Y(0.5)))
	})
	return b
}
