package nativegenui

import (
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestGenUIPluginListReadsTheDetailAndPanelSnapshot(t *testing.T) {
	fixtures := []struct {
		probe genui.ProbeResult
		want  string
	}{
		{genui.ProbeResult{Status: genui.AgentMissing}, "Not installed"},
		{genui.ProbeResult{Status: genui.AgentUnknown}, "Unverified"},
		{genui.ProbeResult{Status: genui.AgentLoginRequired}, "Needs sign-in"},
		{genui.ProbeResult{Status: genui.AgentReady}, "Ready"},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.want, func(t *testing.T) {
			var shell nativeui.Shell
			settings := workspace.DefaultSettings()
			settings.GenUI.Backend = genui.BackendCodex
			p := &panel{settings: settings}
			p.status(genui.BackendCodex).probe = fixture.probe
			p.checkReadiness = func(string) (readiness.Readiness, bool) {
				t.Fatal("reading the Plugins row ran a light check")
				return readiness.Readiness{}, false
			}
			slots := nativeui.Slots{
				Settings:        []nativeui.SettingsPage{p.settingsPage()},
				PluginReadiness: map[string]func() (readiness.Readiness, bool){"genui": p.pluginReadiness},
			}
			model := nativeui.Model{GenUI: true, Preferences: map[string]string{}}
			app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, slots) }, 1280, 820)
			shell.OpenSettings("plugins")
			app.Frame()
			if !app.HasText(fixture.want) {
				t.Fatalf("Plugins list = %v, want %q", app.Texts(), fixture.want)
			}
			shell.OpenSettings("plugins/genui")
			app.Frame()
			if !app.HasText(fixture.want) {
				t.Fatalf("GenUI detail = %v, want the list state %q", app.Texts(), fixture.want)
			}
			view := &documentView{loaded: true}
			panelApp := ui.NewTester(func(c *ui.Context) {
				p.drawReader(c, view, workspace.DocumentInfo{}, "", false)
			}, 800, 600)
			panelApp.Frame()
			for _, text := range panelApp.Texts() {
				if strings.HasPrefix(text, "Step ") {
					t.Fatalf("the document empty state numbers the setup steps: %v", panelApp.Texts())
				}
			}
			switch fixture.probe.Status {
			case genui.AgentMissing, genui.AgentLoginRequired:
				if !panelApp.HasText("No view yet") || !panelApp.HasText("Set up GenUI…") {
					t.Fatalf("panel does not point an unusable backend at setup: %v", panelApp.Texts())
				}
			default:
				if !panelApp.HasText("No view yet") || panelApp.HasText("Set up GenUI…") {
					t.Fatalf("panel contradicts %q: %v", fixture.want, panelApp.Texts())
				}
			}
			got, setUp := p.pluginReadiness()
			want := fixture.probe.Readiness("Codex", nil, time.Time{})
			if !setUp || got.State != want.State {
				t.Fatalf("panel snapshot = %q, detail/list = %q", got.State, want.State)
			}
		})
	}
}

func TestGenUIPluginListReportsNotSetUp(t *testing.T) {
	var shell nativeui.Shell
	p := &panel{settings: workspace.DefaultSettings()}
	_, setUp := p.pluginReadiness()
	if setUp {
		t.Fatal("unset GenUI readiness is configured")
	}
	slots := nativeui.Slots{PluginReadiness: map[string]func() (readiness.Readiness, bool){"genui": p.pluginReadiness}}
	model := nativeui.Model{GenUI: true, Preferences: map[string]string{}}
	app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, slots) }, 1280, 820)
	shell.OpenSettings("plugins")
	app.Frame()
	if !app.HasText("Not set up") {
		t.Fatalf("unset GenUI Plugins row = %v", app.Texts())
	}
}
