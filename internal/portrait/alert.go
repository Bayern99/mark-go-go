package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type AlertAction struct {
	Label    string
	OnAction func()
}

var (
	alertRootStyle   = s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(Radii.M), s.BorderWidth(0.5), s.Align(s.Start))
	alertIconStyle   = s.Of(s.Margin(1, 0, 0, 0), s.NoShrink(true))
	alertColStyle    = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	alertTitleStyle  = s.Of(Type.UI.Attr(), s.FontWeight(600))
	alertBodyStyle   = Type.UI.Attr()
	alertActionStyle = s.Of(s.Height(Sizes.Regular), s.Padding(0, 8), s.Radius(Radii.M), s.Align(s.Center), s.NoShrink(true))
	alertActionLabel = s.Of(Type.UI.Attr(), s.FontWeight(600), s.MaxLines(1))
)

func Alert(tone Tone, title, body string, actions ...AlertAction) ui.Element {
	label := title
	if label == "" {
		label = body
	}
	e := ui.Row().Style(alertRootStyle, s.BorderColor(tone.Border), s.Background(tone.Wash)).Role(ui.RoleAlert).Label(label)
	e.Children(func() {
		Glyph(toneIcon(tone), IconSizes.M, tone.Ink).Style(alertIconStyle)
		ui.Column().Style(alertColStyle).Children(func() {
			if title != "" {
				ui.Text(title).Style(alertTitleStyle, s.TextColor(tone.Ink))
			}
			if body != "" {
				ui.Text(body).Style(alertBodyStyle, s.TextColor(tone.Ink))
			}
		})
		if len(actions) > 0 && actions[0].Label != "" {
			action := actions[0]
			b := ui.ButtonBase().Key("alert action").Label(action.Label).Style(alertActionStyle)
			ink := Press(b, ActionSecondary)
			b.Children(func() {
				ui.Text(action.Label).Style(alertActionLabel, s.TextColor(ink))
			})
			if action.OnAction != nil {
				b.OnClick(action.OnAction)
			}
		}
	})
	return e
}

func toneIcon(tone Tone) Icon {
	switch tone.kind {
	case toneSuccess:
		return IconCheckCircle
	case toneWarning:
		return IconWarning
	case toneDanger:
		return IconWarningCircle
	default:
		return IconInfo
	}
}
