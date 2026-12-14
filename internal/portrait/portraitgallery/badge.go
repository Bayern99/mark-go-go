package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const Badge Component = "Badge"

func init() {
	register(Definition{Name: Badge, Role: ui.RoleText, Label: "Ready", LongLabel: "所有文档更改均已同步", build: badgeCell})
}

func badgeCell(cell Cell) ui.Element {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	tones := map[State]portrait.Tone{
		Rest: tok.Tones.Neutral, Hover: tok.Tones.Accent,
		Pressed: tok.Tones.Success, FocusVisible: tok.Tones.Info,
		Disabled: tok.Tones.Warning, Loading: tok.Tones.Danger,
		Selected: tok.Tones.Accent, Invalid: tok.Tones.Danger,
		LongCJK: tok.Tones.Neutral,
	}
	b := portrait.BadgeLeadingIcon(portrait.IconCheckCircle, labelFor(cell), tones[cell.State])
	if cell.State == FocusVisible {
		b.Focusable()
	}
	return controlState(b, cell)
}
