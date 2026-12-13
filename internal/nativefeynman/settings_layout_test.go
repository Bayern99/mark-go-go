package nativefeynman

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func settingsSurface(t *testing.T, p *panel, width int) *ui.Tester {
	t.Helper()
	state := p.readiness
	p.readinessFn = func() readiness.Readiness { return state }
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.drawSettingsHead(nativeui.SettingsQuery{})
			p.drawSettingsPage("models", nativeui.SettingsQuery{})
		})
	}, float32(width), 900)
	app.Frame()
	return app
}

func missingReadiness() readiness.Readiness {
	return readiness.Readiness{
		Dependency:   "Feynman CLI",
		State:        readiness.NotInstalled,
		Detail:       "The Feynman CLI executable feynman was not found.",
		SearchedDirs: []string{"/opt/homebrew/bin", "/usr/local/bin"},
		CheckedAt:    time.Now(),
		Action:       &readiness.Action{Label: "Install Feynman CLI using the installation guide.", URL: "https://feynman.is/docs/getting-started/setup"},
	}
}

func TestTheFeynmanSetupStepKeepsItsStatusTitleAndActionsOnOneRow(t *testing.T) {
	for _, width := range []int{1280, 720} {
		p := fixtureSettingsPanel()
		p.readiness = missingReadiness()
		app := settingsSurface(t, p, width)
		step := uitest.Access(t, app, ui.RoleGroup, "Feynman CLI setup")
		uitest.SameRow(t,
			insideAccess(t, app, step.Bounds, ui.RoleStatus, "Not installed"),
			uitest.Text(t, app, "Install the Feynman CLI"),
			uitest.Access(t, app, ui.RoleButton, "Check Feynman CLI again"),
			uitest.Access(t, app, ui.RoleButton, "Open the Feynman installation guide"),
		)
		uitest.UniqueActions(t, app, step.Bounds)
	}
}

func TestTheFeynmanSetupCardOnlyShowsSearchedFoldersWhenMissing(t *testing.T) {
	p := fixtureSettingsPanel()
	p.readiness = missingReadiness()
	app := settingsSurface(t, p, 1280)
	if app.HasText("/opt/homebrew/bin") {
		t.Fatalf("the searched folders fill the card instead of its disclosure: %v", app.Texts())
	}
	trigger := uitest.Access(t, app, ui.RoleDisclosure, "Searched folders")
	if trigger.Expanded {
		t.Fatal("the searched folders start expanded")
	}

	for _, state := range []readiness.State{readiness.NeedsLogin, readiness.Outdated, readiness.Broken} {
		p := fixtureSettingsPanel()
		p.readiness = readiness.Readiness{
			Dependency:   "Feynman CLI",
			State:        state,
			Detail:       "Feynman reports a problem.",
			SearchedDirs: []string{"/opt/homebrew/bin"},
			CheckedAt:    time.Now(),
			Action:       &readiness.Action{Label: "Run Setup in Terminal"},
		}
		app := settingsSurface(t, p, 1280)
		if _, ok := app.AccessByRole(ui.RoleDisclosure, "Searched folders"); ok {
			t.Fatalf("%s offers the searched folders: %v", state, app.Texts())
		}
	}
}

func TestTheFeynmanModelsEmptyStateSitsOnTheGroupEdge(t *testing.T) {
	p := fixtureSettingsPanel()
	p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Ready, CheckedAt: time.Now()}
	p.state.cliModels = &feynman.CLIModelListResult{Parsed: true}
	p.state.models = nil
	app := settingsSurface(t, p, 1280)
	uitest.LeftAligns(t,
		uitest.Text(t, app, "No models yet"),
		uitest.Text(t, app, "Service tier"),
	)
}

func TestTheFeynmanModelsOfferAddingAProviderOnlyWithTheCLI(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state readiness.State
		want  bool
	}{
		{name: "missing CLI", state: readiness.NotInstalled},
		{name: "CLI present", state: readiness.Ready, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fixtureSettingsPanel()
			p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: tc.state, CheckedAt: time.Now()}
			if !tc.want {
				p.state.cliModels = nil
				p.state.models = nil
			}
			app := settingsSurface(t, p, 1280)
			if got := app.HasText("Add provider"); got != tc.want {
				t.Fatalf("Add provider shown = %t, want %t: %v", got, tc.want, app.Texts())
			}
			_, ok := app.AccessByRole(ui.RoleButton, "Sign in to another model provider in Terminal")
			if ok != tc.want {
				t.Fatalf("another-provider sign-in present = %t, want %t: %v", ok, tc.want, app.Texts())
			}
			if tc.want {
				return
			}
			if _, ok := app.AccessByRole(ui.RoleGroup, "Feynman CLI setup"); !ok {
				t.Fatalf("the setup card is missing: %v", uitest.Names(app))
			}
		})
	}
}

func TestTheFeynmanModelsKeepOneMissingReason(t *testing.T) {
	p := fixtureSettingsPanel()
	p.readiness = needsLoginReadiness()
	p.state.cliModels = &feynman.CLIModelListResult{Parsed: true}
	p.state.models = nil
	app := settingsSurface(t, p, 1280)
	if !app.HasText("No models available") {
		t.Fatalf("the Setup card no longer says what is missing: %v", app.Texts())
	}
	if app.HasText("No models yet") {
		t.Fatalf("the empty state repeats the Setup card: %v", app.Texts())
	}
}

func insideAccess(t *testing.T, app *ui.Tester, within ui.Rect, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	for _, info := range app.AccessAll() {
		if info.Role == role && info.Name == name && uitest.Inside(info.Bounds, within) {
			return info
		}
	}
	t.Fatalf("no %q inside %+v; the tree names %v", name, within, uitest.Names(app))
	return ui.AccessInfo{}
}
