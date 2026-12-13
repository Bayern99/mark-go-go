package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Frame Component = "Frame"

func init() {
	register(Definition{Name: Frame, Role: ui.RoleGroup, Label: "Preview frame", LongLabel: "文档预览框架", AllowedSurfaces: []Surface{Paper}, build: frameCell})
}

func frameCell(cell Cell) ui.Element {
	label := labelFor(cell)
	frame := portrait.Frame(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8)).Children(func() {
			ui.Text(label).Style(portrait.Type.UI.Attr(), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Ellipsis("…"))
		})
	}).Style(s.Width(112), s.Height(56)).Role(ui.RoleGroup).Label(label)
	if cell.State == FocusVisible {
		frame.Focusable()
	}
	return controlState(frame, cell)
}
