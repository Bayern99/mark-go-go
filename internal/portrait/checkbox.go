package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	checkboxSize   = 16
	checkboxGap    = 8
	checkboxStroke = 1.5
)

var (
	checkboxControlStyle = s.Of(s.Gap(checkboxGap), s.Align(s.Center))
	checkboxBoxBaseStyle = s.Of(s.Width(checkboxSize), s.Height(checkboxSize), s.Radius(Radii.XS), s.NoShrink(true), s.BorderWidth(1))
	checkboxLabelBase    = s.Of(s.TextColor(s.Palette.Text), s.MinWidth(0), s.Wrap(true))
)

func Checkbox(checked *ui.Signal[bool], label string) ui.Element {
	return checkboxWithLabel(checked, label, Type.Small, 500)
}

func CompactCheckbox(checked *ui.Signal[bool], label string) ui.Element {
	return checkboxWithLabel(checked, label, Type.UI, 400)
}

func checkboxWithLabel(checked *ui.Signal[bool], label string, textStyle TypeStyle, weight int) ui.Element {
	control := ui.CheckboxBase(checked).Style(checkboxControlStyle).FocusRing(false)
	state := func() ui.CheckState {
		if checked.Get() {
			return ui.CheckOn
		}
		return ui.CheckOff
	}
	checkboxFace(control, state, label, textStyle, weight)
	return control
}

func CheckboxState(state *ui.Signal[ui.CheckState], label string) ui.Element {
	control := ui.CheckboxStateBase(state).Style(checkboxControlStyle).FocusRing(false)
	CheckboxFace(control, state.Get, label)
	return control
}

func CheckboxFace(control ui.Element, state func() ui.CheckState, label string) {
	checkboxFace(control, state, label, Type.Small, 500)
}

func checkboxFace(control ui.Element, state func() ui.CheckState, label string, textStyle TypeStyle, weight int) {
	c := ui.Current()
	control.Group()
	control.Children(func() {
		box := ui.Box().Style(checkboxBoxBaseStyle, s.Dynamic(func() s.Attr {
			tok := TokensOf(c)
			st := state()
			if st != ui.CheckOff {
				return s.Of(s.Background(tok.Tones.Accent.Solid), s.BorderColor(tok.Tones.Accent.Solid))
			}
			border := tok.Colors.Ink3
			if c.Preferences().HighContrast {
				border = tok.Colors.Ink2
			}
			return s.Of(
				s.Background(tok.Colors.Paper),
				s.BorderColor(border),
				s.GroupHover(s.Background(tok.Colors.AccentSoft), s.BorderColor(tok.Tones.Accent.Solid)),
			)
		})).AccessHidden(true)
		var curState ui.CheckState
		var focusVisible bool
		ui.Effect(func() {
			curState = state()
			focusVisible = control.FocusVisible()
			box.Repaint()
		})
		box.DrawOver(func(p *ui.Painter, r ui.Rect) {
			tok := TokensIn(p)
			switch curState {
			case ui.CheckOn:
				var mark ui.Path
				mark.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).
					LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).
					LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
				p.StrokePath(&mark, checkboxStroke, tok.Tones.Accent.OnSolid)
			case ui.CheckMixed:
				p.Line(r.X+r.W*0.25, r.Y+r.H*0.5, r.X+r.W*0.75, r.Y+r.H*0.5, checkboxStroke, tok.Tones.Accent.OnSolid)
			}
			if focusVisible {
				p.FocusRing(r, Radii.XS)
			}
		})
		if label != "" {
			ui.Text(label).Style(textStyle.Attr(), s.FontWeight(s.Weight(weight)), checkboxLabelBase).AccessHidden(true)
		}
	})
	if label != "" {
		control.Label(label)
	}
}
