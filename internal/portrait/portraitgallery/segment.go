package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const Track Component = "Track"

func init() {
	register(Definition{Name: Track, Role: ui.RoleTab, Label: "Preview", LongLabel: "文档预览与源码编辑", build: trackCell})
}

func trackCell(cell Cell) ui.Element {
	first := labelFor(cell)
	second := "Markdown"
	if cell.State == LongCJK {
		second = "原始标记文本"
	}
	firstSel := cell.State != Selected
	secondSel := cell.State == Selected
	track := portrait.Track("gallery", func(seg *portrait.Segments) {
		controlState(seg.Segment(first, first, func() bool { return firstSel }).Style(s.Width(48)), cell)
		controlState(seg.Segment(second, second, func() bool { return secondSel }).Style(s.Width(48)), Cell{})
	}).Label("Document views")
	if cell.State == Disabled {
		track.Disabled(true)
	}
	return track
}
