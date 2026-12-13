package nativegenui

import (
	"errors"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func onNextDraw(p *panel) <-chan struct{} {
	queued := make(chan struct{}, 1)
	p.runOnUI = func(fn func()) {
		p.pending.add(fn)
		queued <- struct{}{}
	}
	return queued
}

func waitForQueuedDraw(t *testing.T, queued <-chan struct{}) {
	t.Helper()
	select {
	case <-queued:
	case <-time.After(5 * time.Second):
		t.Fatal("the background work never queued itself for the next draw")
	}
}

func chooseModel(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Model")
	if !ok {
		t.Fatalf("the model row has no menu: %q", app.Texts())
	}
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	app.Frame()
	if err := app.Click(name); err != nil {
		t.Fatalf("choosing %q: %v", name, err)
	}
}

func modelChoicePanel(t *testing.T) *panel {
	t.Helper()
	settings := workspace.DefaultSettings()
	backend := settings.GenUI.For(genui.BackendAntigravity)
	backend.Model = "model-a"
	backend.Models = []string{"model-a", "model-b"}
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	p, _ := settingsPanel(t, settings)
	return p
}

func confirmedModelSettings() workspace.Settings {
	settings := workspace.DefaultSettings()
	backend := settings.GenUI.For(genui.BackendAntigravity)
	backend.Model = "model-b"
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	return settings
}

func TestAWindowlessRefreshAppliesOnTheNextDraw(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	queued := onNextDraw(p)
	started, release := make(chan struct{}), make(chan struct{})
	p.probe = func(string) (genui.ProbeResult, error) {
		close(started)
		<-release
		return genui.ProbeResult{Status: genui.AgentReady, Version: "agy 2.1"}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{
			Models:        []genui.ModelOption{{ID: "model-a", Name: "Model A"}},
			CurrentModel:  "model-a",
			ThoughtLevels: []genui.Choice{{Value: "low"}, {Value: "high"}},
		}, nil
	}
	app := pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	<-started
	close(release)
	waitForQueuedDraw(t, queued)

	state := p.status(genui.BackendAntigravity)
	if !state.busy || state.tested || state.catalog.Models != nil {
		t.Fatalf("the finished refresh reached the drawn state before a draw: %+v", state)
	}
	if !app.HasText("Testing…") {
		t.Fatalf("the page stopped reporting the running refresh: %q", app.Texts())
	}

	app.Frame()
	state = p.status(genui.BackendAntigravity)
	if state.busy || !state.tested || state.probe.Status != genui.AgentReady {
		t.Fatalf("the next draw did not apply the finished refresh: %+v", state)
	}
	if len(state.catalog.Models) != 1 || state.catalog.Models[0].ID != "model-a" {
		t.Fatalf("refreshed models = %+v, want the one the agent declared", state.catalog.Models)
	}
	if !app.HasText("Ready") {
		t.Fatalf("the card does not show the applied probe result: %q", app.Texts())
	}
	chooseModel(t, app, "Model A")
	if !app.HasText("Model A") {
		t.Fatalf("the drawn model row ignores the applied catalog: %q", app.Texts())
	}
}

func TestAWindowlessModelConfirmationAppliesOnTheNextDraw(t *testing.T) {
	p := modelChoicePanel(t)
	queued := onNextDraw(p)
	started, release := make(chan struct{}), make(chan struct{})
	confirmed := confirmedModelSettings()
	p.confirmSelection = func(string, workspace.GenUIBackendPatch) (genui.ModelCatalog, workspace.Settings, error) {
		close(started)
		<-release
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "model-a"}, {ID: "model-b"}}}, confirmed, nil
	}
	app := pageTester(p, "")
	chooseModel(t, app, "model-b")
	<-started
	close(release)
	waitForQueuedDraw(t, queued)

	if !p.status(genui.BackendAntigravity).busy {
		t.Fatalf("the confirmed model reached the drawn state before a draw: %+v", p.status(genui.BackendAntigravity))
	}
	if model := p.settings.GenUI.For(genui.BackendAntigravity).Model; model != "model-a" {
		t.Fatalf("the saved model is %q before a draw, want the previous one", model)
	}
	if p.settingsMessage != "" {
		t.Fatalf("the confirmation reported %q before a draw", p.settingsMessage)
	}

	app.Frame()
	state := p.status(genui.BackendAntigravity)
	if state.busy {
		t.Fatal("the next draw left the confirmation running")
	}
	if model := p.settings.GenUI.For(genui.BackendAntigravity).Model; model != "model-b" {
		t.Fatalf("the saved model is %q after the draw, want the confirmed one", model)
	}
	if len(state.catalog.Models) != 2 {
		t.Fatalf("the applied catalog = %+v, want the two the agent confirmed", state.catalog.Models)
	}
}

func TestAWindowlessRejectedModelReportsOnTheNextDraw(t *testing.T) {
	const rejection = "The agent rejected the model."
	p := modelChoicePanel(t)
	queued := onNextDraw(p)
	started, release := make(chan struct{}), make(chan struct{})
	p.confirmSelection = func(string, workspace.GenUIBackendPatch) (genui.ModelCatalog, workspace.Settings, error) {
		close(started)
		<-release
		return genui.ModelCatalog{}, workspace.Settings{}, errors.New(rejection)
	}
	app := pageTester(p, "")
	chooseModel(t, app, "model-b")
	<-started
	close(release)
	waitForQueuedDraw(t, queued)

	if p.settingsMessage != "" || !p.status(genui.BackendAntigravity).busy {
		t.Fatalf("the rejection reached the drawn state before a draw: %q", p.settingsMessage)
	}
	if app.HasText(rejection) {
		t.Fatalf("the page reported the rejection before a draw: %q", app.Texts())
	}

	app.Frame()
	if p.settingsDetail != rejection {
		t.Fatalf("the detail is %q after the draw, want the rejection", p.settingsDetail)
	}
	if p.status(genui.BackendAntigravity).busy {
		t.Fatal("the next draw left the rejected confirmation running")
	}
	if model := p.settings.GenUI.For(genui.BackendAntigravity).Model; model != "model-a" {
		t.Fatalf("the rejected choice saved %q, want the previous model", model)
	}
	if !app.HasText(p.settingsMessage) {
		t.Fatalf("the page hides the applied rejection: %q", app.Texts())
	}
}

func TestAWindowlessSignInFailureReportsOnTheNextDraw(t *testing.T) {
	const failure = "The agent's sign-in command is not available."
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.status(genui.BackendAntigravity).probe.Status = genui.AgentLoginRequired
	queued := onNextDraw(p)
	started, release := make(chan struct{}), make(chan struct{})
	signedIn := make(chan string, 1)
	p.signIn = func(id string) error {
		signedIn <- id
		close(started)
		<-release
		return errors.New(failure)
	}
	app := setupPageTester(p)
	clickButton(t, app, "Sign in in Terminal")
	<-started
	if id := <-signedIn; id != genui.BackendAntigravity {
		t.Fatalf("signed in %q, want the active backend", id)
	}
	close(release)
	waitForQueuedDraw(t, queued)

	if p.settingsMessage != "" {
		t.Fatalf("the sign-in failure reached the drawn state before a draw: %q", p.settingsMessage)
	}
	if app.HasText(failure) {
		t.Fatalf("the page reported the sign-in failure before a draw: %q", app.Texts())
	}

	app.Frame()
	if p.settingsDetail != failure {
		t.Fatalf("the detail is %q after the draw, want the sign-in failure", p.settingsDetail)
	}
	if !app.HasText(p.settingsMessage) {
		t.Fatalf("the page hides the applied sign-in failure: %q", app.Texts())
	}
}
