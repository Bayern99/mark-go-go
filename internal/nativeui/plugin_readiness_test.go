package nativeui_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestPluginsReadinessIsVisibleWithinTwoClicks(t *testing.T) {
	shell := nativeui.NewShell()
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
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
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
	uitest.AssertReactiveClean(t, app)
}

func TestPluginsReadinessStateLabels(t *testing.T) {
	states := []struct {
		state readiness.State
		setUp bool
		want  string
	}{
		{readiness.NotInstalled, true, "Not installed"},
		{readiness.Unverified, true, "Unverified"},
		{readiness.NeedsLogin, true, "Needs sign-in"},
		{readiness.Ready, true, "Ready"},
		{readiness.Ready, false, "Not set up"},
	}
	plugins := []struct {
		id, title, description string
	}{
		{"feynman", "Feynman Research", "Side-by-side AI research assistant, models, and MCP tools."},
		{"genui", "GenUI", "Read-only reading views derived from the Markdown."},
	}
	for _, plugin := range plugins {
		for _, fixture := range states {
			t.Run(plugin.id+"/"+fixture.want, func(t *testing.T) {
				shell := nativeui.NewShell()
				model := libraryModel()
				model.Preferences = map[string]string{}
				model.Feynman, model.GenUI = true, true
				current := readiness.Readiness{State: fixture.state}
				slots := genuiSlots()
				slots.Settings = append(slots.Settings, nativeui.SettingsPage{
					ID: "general", Plugin: "feynman", Label: "General",
					Draw: func(nativeui.SettingsQuery) {},
				})
				slots.PluginReadiness = map[string]func() (readiness.Readiness, bool){
					plugin.id: func() (readiness.Readiness, bool) { return current, fixture.setUp },
				}
				app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
				shell.OpenSettings("plugins")
				app.Frame()
				if !app.HasText(fixture.want) {
					t.Fatalf("list does not show %q: %v", fixture.want, app.Texts())
				}
				button := mustAccess(t, app, ui.RoleButton, "Configure "+plugin.title)
				want := plugin.description + " · " + fixture.want
				if button.Description != want {
					t.Errorf("the configure button describes %q, want %q", button.Description, want)
				}
				uitest.AssertReactiveClean(t, app)
			})
		}
	}
}

func TestPluginWithoutReadinessDescribesOnlyItsDescription(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.Git = true
	slots := genuiSlots()
	slots.Settings = append(slots.Settings, nativeui.SettingsPage{
		ID: "general", Plugin: "git", Label: "General",
		Draw: func(nativeui.SettingsQuery) {},
	})
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	shell.OpenSettings("plugins")
	app.Frame()
	button := mustAccess(t, app, ui.RoleButton, "Configure Git Checkpoints")
	if want := "Save, diff, and restore local document snapshots."; button.Description != want {
		t.Errorf("the Git Checkpoints button describes %q, want %q", button.Description, want)
	}
	uitest.AssertReactiveClean(t, app)
}
