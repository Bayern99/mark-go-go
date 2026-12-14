package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Group Component = "Group"

func init() {
	register(Definition{Name: Group, Role: ui.RoleButton, Label: "Accept", LongLabel: "接受此段全部更改", build: groupCell})
}

func groupCell(cell Cell) ui.Element {
	first := labelFor(cell)
	second := "Reject"
	if cell.State == LongCJK {
		second = "拒绝"
	}
	group := portrait.Group("Hunk actions", func(g *portrait.GroupBuilder) {
		spec := portrait.ButtonSpec{Look: portrait.ActionSecondary, Loading: cell.State == Loading, Selected: cell.State == Selected}
		accept := portrait.ButtonWith(first, first, spec)
		controlState(accept, cell).Style(s.MaxWidth(72), s.Shrink(1), s.MinWidth(0))
		g.Add(accept)
		g.Add(portrait.SecondaryButton(second, second)).Style(s.MaxWidth(48), s.Shrink(1), s.MinWidth(0))
	})
	if cell.State == Disabled {
		group.Disabled(true)
	}
	return group
}
