package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Skeleton Component = "Skeleton"

func init() {
	register(Definition{Name: Skeleton, Role: ui.RoleProgress, Label: "Loading content", LongLabel: "正在加载文档内容", build: skeletonCell})
}

func skeletonCell(cell Cell) ui.Element {
	skeleton := portrait.SkeletonView(labelFor(cell)).Style(s.Width(112))
	if cell.State == FocusVisible {
		skeleton.Focusable()
	}
	return controlState(skeleton, cell)
}
