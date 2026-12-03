package nativeui_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

func TestPluginsReadinessIsVisibleWithinTwoClicks(t *testing.T) {
	var shell nativeui.Shell
	model := libraryModel()
	model.Preferences = map[string]string{}
	checks := map[string]int{}
	slots := genuiSlots()
	slots.PluginReadiness = map[string]func() (readiness.Readiness, bool){
		"feynman": func() (readiness.Readiness, bool) {
			checks["feynman"]++
			return readiness.Readiness{State: readiness.NotInstalled}, true
		},
		"genui": func() (readiness.Readiness, bool) {
			checks["genui"]++
			return readiness.Readiness{State: readiness.NeedsLogin}, true
		},
	}
	app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()

	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	if err := app.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Frame()

	for _, want := range []string{"Not installed", "Needs sign-in"} {
		if _, ok := app.AccessByRole(ui.RoleStatus, want); !ok {
			t.Errorf("disabled and enabled plugin rows do not show %q: %v", want, app.Texts())
		}
	}
	if checks["feynman"] == 0 || checks["genui"] == 0 {
		t.Fatalf("plugin readiness was not read: %v", checks)
	}
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleStatus && info.Name != "Not installed" && info.Name != "Needs sign-in" {
			t.Errorf("Git Checkpoints or another row has an unexpected readiness status %q", info.Name)
		}
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Configure GenUI"); ok {
		t.Fatal("a disabled plugin with readiness still opens its detail page")
	}
}

func TestPluginsReadinessStateLabels(t *testing.T) {
	states := []struct {
		state readiness.State
		want  string
	}{
		{readiness.NotInstalled, "Not installed"},
		{readiness.Unverified, "Unverified"},
		{readiness.NeedsLogin, "Needs sign-in"},
		{readiness.Ready, "Ready"},
	}
	for _, plugin := range []string{"feynman", "genui"} {
		for _, fixture := range states {
			t.Run(plugin+"/"+string(fixture.state), func(t *testing.T) {
				var shell nativeui.Shell
				model := libraryModel()
				model.Preferences = map[string]string{}
				model.Feynman, model.GenUI = true, true
				current := readiness.Readiness{State: fixture.state}
				slots := genuiSlots()
				slots.PluginReadiness = map[string]func() (readiness.Readiness, bool){
					plugin: func() (readiness.Readiness, bool) { return current, true },
				}
				app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, slots) }, 1280, 820)
				shell.OpenSettings("plugins")
				app.Frame()
				if !app.HasText(fixture.want) {
					t.Fatalf("list does not show %q: %v", fixture.want, app.Texts())
				}
			})
		}
	}
}
