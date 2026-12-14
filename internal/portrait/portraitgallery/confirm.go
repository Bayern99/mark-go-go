package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Confirm Component = "Confirm"

func init() {
	register(Definition{Name: Confirm, Role: ui.RoleButton, Label: "Delete…", LongLabel: "删除会话并清除全部消息", build: confirmCell})
}

func confirmCell(cell Cell) ui.Element {
	label := labelFor(cell)
	open := ui.NewSignal(false)
	var trigger ui.Element
	button := controlState(portrait.SecondaryButton(label, label).Ref(&trigger).Style(s.MaxWidth(cellWidth-24)), cell)
	button.OnClick(func() { open.Set(true) })
	portrait.Confirm(open, portrait.ConfirmSpec{
		Title:        "Delete this conversation?",
		Body:         "This action cannot be undone.",
		ConfirmLabel: "Delete",
		CancelLabel:  "Cancel",
		Return:       &trigger,
	})
	return button
}
