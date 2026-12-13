package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const Switch Component = "Switch"

func init() {
	register(Definition{Name: Switch, Role: ui.RoleSwitch, Label: "Live sync", LongLabel: "实时同步文档更改", build: switchCell})
}

func switchCell(cell Cell) ui.Element {
	control := portrait.Switch(ui.NewSignal(cell.State == Selected)).Label(labelFor(cell)).Invalid(cell.State == Invalid)
	return controlState(control, cell)
}
