package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const InputFrame Component = "InputFrame"

func init() {
	register(Definition{Name: InputFrame, Role: ui.RoleTextField, Label: "Search documents", LongLabel: "搜索文档标题与全部正文内容", build: inputCell})
}

func inputCell(cell Cell) ui.Element {
	label := labelFor(cell)
	value := ui.NewSignal("")
	frame := portrait.InputFrame().Style(s.Width(cellWidth - 24))
	frame.Children(func() {
		portrait.Glyph(portrait.IconMagnifyingGlass, portrait.Type.UI.Size, s.Palette.TextMuted)
		input := ui.TextInputBase(value).Placeholder(label)
		input.FocusRing(false).Style(portrait.Type.UI.Attr(), s.Grow(1), s.MinWidth(0)).
			Label(label).Invalid(cell.State == Invalid)
		controlState(input.Element, cell)
	})
	return frame
}
