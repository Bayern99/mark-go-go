package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

func TestFeynmanPluginListReadsTheDetailAndPanelSnapshot(t *testing.T) {
	fixtures := []struct {
		state readiness.State
		want  string
	}{
		{readiness.NotInstalled, "Not installed"},
		{readiness.Unverified, "Unverified"},
		{readiness.NeedsLogin, "Needs sign-in"},
		{readiness.Ready, "Ready"},
	}
	for _, fixture := range fixtures {
		t.Run(string(fixture.state), func(t *testing.T) {
			var shell nativeui.Shell
			model := sceneModel(true, "preview")
			p := fixtureSettingsPanel()
			p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: fixture.state}
			p.readinessFn = func() readiness.Readiness {
				t.Fatal("reading the Plugins row refreshed readiness")
				return readiness.Readiness{}
			}
			slots := nativeui.Slots{
				Settings:        p.settingsPages(),
				Research:        func(c *ui.Context) { p.setupCard(c, true) },
				PluginReadiness: map[string]func() (readiness.Readiness, bool){"feynman": p.pluginReadiness},
			}
			app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, slots) }, 1280, 820)
			shell.OpenSettings("plugins")
			app.Frame()
			if !app.HasText(fixture.want) {
				t.Fatalf("Plugins list = %v, want %q", app.Texts(), fixture.want)
			}
			surfaces := ui.NewTester(func(c *ui.Context) {
				p.drawSettingsHead(c, nativeui.SettingsQuery{})
				p.setupCard(c, true)
			}, 1000, 900)
			surfaces.Frame()
			setupLabel := ""
			switch fixture.state {
			case readiness.NotInstalled:
				setupLabel = "Feynman CLI setup"
			case readiness.NeedsLogin:
				setupLabel = "Feynman models setup"
			}
			setupCount := 0
			for _, info := range surfaces.AccessAll() {
				if info.Role == ui.RoleGroup && info.Name == setupLabel {
					setupCount++
				}
			}
			if setupLabel != "" && setupCount != 2 {
				t.Fatalf("detail and panel Setup card count = %d, want 2 for %q", setupCount, fixture.want)
			}
			if setupLabel == "" && (surfaces.HasText("Feynman CLI is not installed") || surfaces.HasText("No models available")) {
				t.Fatalf("detail or panel contradicts %q: %v", fixture.want, surfaces.Texts())
			}
		})
	}
}
