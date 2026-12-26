package portraitgallery

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestExternalMaterialRoles(t *testing.T) {
	dark := ui.NewSignal(false)
	space := portrait.Spaces[1]
	app := ui.NewTester(func() {
		c := ui.Current()
		ui.Watch(dark.Get, func(next, _ bool) { c.SetTheme(portrait.ThemePtr(space, next)) })
		MaterialRoles()
	}, 1200, 900)
	defer app.Close()
	app.Frame()
	dark.Set(true)
	app.Frame()
	if !app.HasExactText(space.Label+" · Dark") || !app.HasExactText(space.Element) {
		t.Fatal(app.Texts())
	}
}
