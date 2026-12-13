package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Card Component = "Card"

func init() {
	register(Definition{Name: Card, Role: ui.RoleGroup, Label: "Document summary", LongLabel: "文档内容摘要", build: cardCell})
}

func cardCell(cell Cell) ui.Element {
	label := labelFor(cell)
	card := portrait.Card(func() {
		ui.Text(label).Style(portrait.Type.UI.Attr(), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Ellipsis("…"))
	}).Style(s.Width(112), s.Height(48), s.Padding(8)).Role(ui.RoleGroup).Label(label)
	if cell.State == FocusVisible {
		card.Focusable()
	}
	return controlState(card, cell)
}
