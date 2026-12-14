package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const SpinPeriod = 900 * time.Millisecond

var spinnerBoxStyle = s.Of(s.Width(IconSizes.M), s.Height(IconSizes.M), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))

func Spinner(label string) ui.Element {
	c := ui.Current()
	box := ui.Box().Key("spinner:" + label).Style(spinnerBoxStyle).Role(ui.RoleProgress).Label(label)
	loop := ui.Loop(SpinPeriod, ui.Linear)
	box.Children(func() {
		Glyph(IconSpinnerGap, IconSizes.M, s.Palette.TextMuted).Style(s.Origin(0.5, 0.5), s.Rotate(func() float32 {
			if !loopsFor(c) {
				return 0
			}
			return 360 * loop.Get()
		}))
	})
	return box
}
