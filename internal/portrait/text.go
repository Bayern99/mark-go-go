package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	labelTextStyle        = s.Of(Type.UI.Attr(), s.FontWeight(500), s.TextColor(s.Palette.Text))
	captionTextStyle      = s.Of(Type.Meta.Attr(), s.TextColor(s.Palette.TextMuted))
	sectionLabelTextStyle = s.Of(Shell.Section.Attr(), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
	groupHeadingTextStyle = s.Of(Type.Small.Attr(), s.FontWeight(600), s.TextColor(s.Palette.Text))
	panelTitleTextStyle   = s.Of(Type.UI.Attr(), s.FontWeight(600), s.TextColor(s.Palette.Text))
)

func Label(value string) ui.Element {
	return ui.Text(value).Style(labelTextStyle)
}

func Caption(value string) ui.Element {
	return ui.Text(value).Style(captionTextStyle)
}

func SectionLabel(value string) ui.Element {
	return ui.Text(value).Style(sectionLabelTextStyle)
}

func GroupHeading(value string) ui.Element {
	return ui.Text(value).Style(groupHeadingTextStyle).Role(ui.RoleHeading)
}

func PanelTitle(value string) ui.Element {
	return ui.Text(value).Style(panelTitleTextStyle).Role(ui.RoleHeading)
}
