package nativegenui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func setupPageTester(p *panel) *ui.Tester {
	page := p.settingsPage()
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Children(func() {
			if page.DrawHead != nil {
				page.DrawHead(c, nativeui.SettingsQuery{})
			}
			page.Draw(c, nativeui.SettingsQuery{})
		})
	}, 900, 1200)
	app.Frame()
	return app
}

func TestGenUICompactSetupReplacesOnlyGenerationAndReopensTheGuide(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p := &panel{settings: settings}
	v := &documentView{loaded: true}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	opened := ""
	p.openSettings = func(id string, _ bool) { opened = id }
	p.startGeneration = func(*documentView, []string) { t.Fatal("compact setup generated a view") }
	app := ui.NewTester(func(c *ui.Context) {
		p.drawReader(c, v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, "# Document", false)
	}, 700, 600)
	app.Frame()
	if !app.HasText("Step 1 · Choose a backend") || app.HasText("No view yet") {
		t.Fatalf("empty view did not use compact setup: %q", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Generation request"); ok {
		t.Fatal("compact setup left the generation composer editable")
	}
	clickButton(t, app, "Set up GenUI…")
	if opened != "genui" {
		t.Fatalf("compact setup opened %q", opened)
	}

	settingsPage := setupPageTester(p)
	clickButton(t, settingsPage, "Dismiss GenUI setup")
	settingsPage.Frame()
	if _, ok := settingsPage.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("dismissed setup guide is still visible")
	}
	if _, ok := settingsPage.AccessByRole(ui.RoleStatus, "Not set up"); !ok {
		t.Fatal("dismissing setup removed the Backend Not set up status")
	}
	app.Frame()
	clickButton(t, app, "Set up GenUI…")
	settingsPage = setupPageTester(p)
	if _, ok := settingsPage.AccessByRole(ui.RoleGroup, "GenUI setup"); !ok {
		t.Fatal("Set up GenUI… did not reopen the dismissed guide")
	}

	view, err := Open(`{"version":3,"language":"openui-lang/1.0","sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":["root = Col([title])","title = Title(\"Existing reading view\", \"md\")"]}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	v.reading.Load(view)
	v.snapshot.Exists = true
	app.Frame()
	if !app.HasText("Existing reading view") {
		t.Fatalf("existing reading view was replaced by setup: %q", app.Texts())
	}
	if !app.HasText("Set up GenUI…") {
		t.Fatalf("generation area did not keep compact setup beside the existing view: %q", app.Texts())
	}
}

func TestGenUISetupGuideOffersPiProviderAndCustomACPLoginGuidance(t *testing.T) {
	t.Run("Pi", func(t *testing.T) {
		settings := workspace.DefaultSettings()
		settings.GenUI.Backend = genui.BackendPi
		p, _ := settingsPanel(t, settings)
		p.status(genui.BackendPi).probe.Status = genui.AgentLoginRequired
		p.status(genui.BackendPi).catalog.Models = []genui.ModelOption{}
		app := setupPageTester(p)
		if !app.HasText("pi auth login <provider>") {
			t.Fatalf("Pi setup has no copyable provider command: %q", app.Texts())
		}
		if _, ok := app.AccessByRole(ui.RoleTextField, "Pi provider"); !ok {
			t.Fatalf("Pi setup has no provider field: %q", app.Texts())
		}
		clickButton(t, app, "Copy Pi sign-in command")
		if got := app.Clipboard(); got != "pi auth login <provider>" {
			t.Fatalf("copied Pi command = %q", got)
		}
		clickField(t, app, "Pi provider")
		app.Type("anthropic")
		app.Frame()
		if !app.HasText("pi auth login anthropic") {
			t.Fatalf("Pi command did not use the entered provider: %q", app.Texts())
		}
		clickButton(t, app, "Open Pi guide")
		if got := app.OpenedURLs(); len(got) == 0 {
			t.Fatal("Pi documentation link did not open")
		}
	})

	t.Run("Custom ACP", func(t *testing.T) {
		settings := workspace.DefaultSettings()
		settings.GenUI.Backend = genui.BackendCustom
		backend := settings.GenUI.For(genui.BackendCustom)
		backend.Command = "agent-acp"
		settings.GenUI.Backends[genui.BackendCustom] = backend
		p, _ := settingsPanel(t, settings)
		p.status(genui.BackendCustom).probe.Status = genui.AgentLoginRequired
		p.status(genui.BackendCustom).catalog.Models = []genui.ModelOption{}
		app := setupPageTester(p)
		if !app.HasText(customLoginNote) {
			t.Fatalf("Custom ACP login guidance is missing: %q", app.Texts())
		}
		if _, ok := app.AccessByRole(ui.RoleButton, "Sign in in Terminal"); ok {
			t.Fatal("Custom ACP offered a Sign in button")
		}
	})
}

func TestGenUISetupActionsAreMutuallyExclusiveAndShowTheirResults(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.now = func() time.Time { return time.Date(2026, time.December, 3, 16, 45, 7, 0, time.UTC) }
	checkStarted, releaseCheck := make(chan struct{}), make(chan struct{})
	checks := 0
	p.checkReadiness = func(string) (readiness.Readiness, bool) {
		checks++
		if checks == 1 {
			close(checkStarted)
			<-releaseCheck
		}
		return readiness.Readiness{State: readiness.Unverified}, true
	}
	work := syncedUI(p)
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}

	p.setupStarted = true
	app := setupPageTester(p)
	clickButton(t, app, "Check again")
	<-checkStarted
	app.Frame()
	if load, _ := app.AccessByRole(ui.RoleButton, "Load models"); !load.Disabled {
		t.Fatal("Load models stayed enabled during Check again")
	}
	if refresh, _ := app.AccessByRole(ui.RoleButton, "Test & Refresh"); !refresh.Disabled {
		t.Fatal("Test & Refresh stayed enabled during Check again")
	}
	close(releaseCheck)
	runUI(t, work)
	app.Frame()
	if !app.HasText("Installation found") || app.HasText("Installation found · 16:45:07") {
		t.Fatalf("a new Check again result = %q, want it without a time", app.Texts())
	}

	probeStarted, releaseProbe := make(chan struct{}), make(chan struct{})
	p.probe = func(string) (genui.ProbeResult, error) {
		close(probeStarted)
		<-releaseProbe
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "model"}}}, nil
	}
	clickButton(t, app, "Load models")
	<-probeStarted
	app.Frame()
	if check, _ := app.AccessByRole(ui.RoleButton, "Check again"); !check.Disabled {
		t.Fatal("Check again stayed enabled during Load models")
	}
	close(releaseProbe)
	runUI(t, work)
	app.Frame()
	if !app.HasText("Models loaded") || app.HasText("Models loaded · 16:45:07") {
		t.Fatalf("a new Load models result = %q, want it without a time", app.Texts())
	}
}

func TestGenUISetupCheckResultLeavesWithItsBackend(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.now = func() time.Time { return time.Date(2026, time.December, 3, 16, 45, 7, 0, time.UTC) }
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		if id == genui.BackendCodex {
			return readiness.Readiness{State: readiness.Unverified}, true
		}
		return readiness.Readiness{State: readiness.NotInstalled}, true
	}
	work := syncedUI(p)
	p.setupStarted = true
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	app := setupPageTester(p)
	clickButton(t, app, "Check again")
	runUI(t, work)
	app.Frame()
	if !app.HasText("Installation found") {
		t.Fatalf("Check again has no result: %q", app.Texts())
	}

	clickButton(t, app, "Choose Pi backend")
	app.Frame()
	if app.HasText("Installation found") {
		t.Fatalf("the Codex check result stayed on the Pi card: %q", app.Texts())
	}
	if !app.HasText("Install Pi") {
		t.Fatalf("the switch did not show the Pi card: %q", app.Texts())
	}

	clickButton(t, app, "Choose Codex backend")
	app.Frame()
	if app.HasText("Installation found") {
		t.Fatalf("the check result from the previous visit came back with Codex: %q", app.Texts())
	}
}

func TestGenUISetupLoadResultLeavesWithItsBackend(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.now = func() time.Time { return time.Date(2026, time.December, 3, 16, 45, 7, 0, time.UTC) }
	p.checkReadiness = func(string) (readiness.Readiness, bool) {
		return readiness.Readiness{State: readiness.Unverified}, true
	}
	p.probe = func(string) (genui.ProbeResult, error) {
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}}, nil
	}
	work := syncedUI(p)
	p.setupStarted = true
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	app := setupPageTester(p)
	clickButton(t, app, "Load models")
	runUI(t, work)
	app.Frame()
	if !app.HasText("Models loaded") {
		t.Fatalf("Load models has no result: %q", app.Texts())
	}

	clickButton(t, app, "Choose Pi backend")
	app.Frame()
	if app.HasText("Models loaded") {
		t.Fatalf("the Codex model list result stayed on the Pi card: %q", app.Texts())
	}

	clickButton(t, app, "Choose Codex backend")
	app.Frame()
	if app.HasText("Models loaded") {
		t.Fatalf("the model list result from the previous visit came back with Codex: %q", app.Texts())
	}
}

func TestGenUISetupCheckThatFinishesAfterASwitchStaysOffTheNewBackend(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.now = func() time.Time { return time.Date(2026, time.December, 3, 16, 45, 7, 0, time.UTC) }
	started, release := make(chan struct{}), make(chan struct{})
	var blocks atomic.Int32
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		if id == genui.BackendCodex && blocks.Add(1) == 1 {
			close(started)
			<-release
		}
		return readiness.Readiness{State: readiness.Unverified}, true
	}
	work := syncedUI(p)
	p.setupStarted = true
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	app := setupPageTester(p)
	clickButton(t, app, "Check again")
	<-started

	p.selectBackend(genui.BackendPi)
	app.Frame()
	close(release)
	runUI(t, work)
	app.Frame()
	if app.HasText("Installation found") {
		t.Fatalf("a check that finished after the switch wrote onto the Pi card: %q", app.Texts())
	}
}

func TestGenUISetupSelfCheckCoversBothCodexCommands(t *testing.T) {
	t.Setenv("CODEX_PATH", "/opt/agents/bin/codex")
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.setupStarted = true
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	app := setupPageTester(p)
	if !app.HasText("codex-acp --version && /opt/agents/bin/codex --version") {
		t.Fatalf("Codex self-check = %q", app.Texts())
	}
}

func TestGenUISetupCheckThatCannotStartReportsWhy(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.now = func() time.Time { return time.Date(2026, time.December, 3, 16, 45, 7, 0, time.UTC) }
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := setupPageTester(p)
	clickButton(t, app, "Check again")
	app.Frame()
	if !app.HasText("Readiness checks are unavailable.") || app.HasText("Readiness checks are unavailable. · 16:45:07") {
		t.Fatalf("a new unavailable check = %q, want its result without a time", app.Texts())
	}
}

func TestGenUISetupGuideWalksReadinessWithoutImplicitProcesses(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p, saved := settingsPanel(t, settings)
	p.settings.GenUI.Backend = ""
	phase := "missing"
	checks := 0
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		checks++
		state := readiness.NotInstalled
		if id == genui.BackendCodex && phase != "missing" {
			state = readiness.Unverified
		}
		return readiness.Readiness{State: state, Detail: "Codex installation check"}, true
	}
	probes, refreshes, generations := 0, 0, 0
	work := syncedUI(p)
	p.probe = func(string) (genui.ProbeResult, error) {
		probes++
		if phase == "login" {
			return genui.ProbeResult{Status: genui.AgentLoginRequired, Detail: "Sign in to Codex"}, nil
		}
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		refreshes++
		if phase == "login" {
			return genui.ModelCatalog{Models: []genui.ModelOption{}}, nil
		}
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}, CurrentModel: "gpt-6-sol"}, nil
	}
	p.startGeneration = func(*documentView, []string) { generations++ }
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	p.refreshLightReadiness()
	app := setupPageTester(p)

	if !app.HasText("Set up GenUI") || !app.HasText("Choose a backend") {
		t.Fatalf("settings page has no setup guide: %q", app.Texts())
	}
	if probes != 0 || refreshes != 0 || generations != 0 {
		t.Fatalf("drawing setup started work: probes=%d refreshes=%d generations=%d", probes, refreshes, generations)
	}
	if checks != 4 {
		t.Fatalf("drawing setup amplified readiness checks to %d, want the initial 4", checks)
	}

	phase = "installed"
	clickButton(t, app, "Check again")
	runUI(t, work)
	app.Frame()
	if probes != 0 || refreshes != 0 || generations != 0 {
		t.Fatalf("Check again started a process or generation: probes=%d refreshes=%d generations=%d", probes, refreshes, generations)
	}
	if id, _ := p.settings.GenUI.Active(); id != genui.BackendCodex {
		t.Fatalf("preselected backend = %q, want Codex", id)
	}
	if len(*saved) != 0 {
		t.Fatalf("automatic preselection was saved as an explicit choice: %+v", *saved)
	}
	if !app.HasText("✓ Choose a backend") || !app.HasText("✓ Install Codex") {
		t.Fatalf("completed install steps are not checked: %q", app.Texts())
	}

	phase = "login"
	clickButton(t, app, "Load models")
	runUI(t, work)
	app.Frame()
	if probes != 1 || refreshes != 1 || generations != 0 {
		t.Fatalf("first Load models calls = probes %d, refreshes %d, generations %d", probes, refreshes, generations)
	}
	if !app.HasText("Sign in in Terminal") || generations != 0 {
		t.Fatalf("login step is missing or generated early: %q", app.Texts())
	}

	phase = "models"
	clickButton(t, app, "Load models")
	runUI(t, work)
	app.Frame()
	if probes != 2 || refreshes != 2 || generations != 0 {
		t.Fatalf("second Load models calls = probes %d, refreshes %d, generations %d", probes, refreshes, generations)
	}
	if !app.HasText("✓ Load models") || !app.HasText("Generate reading view") {
		t.Fatalf("model and generation steps did not advance: %q", app.Texts())
	}
	clickButton(t, app, "Generate reading view")
	if generations != 1 {
		t.Fatalf("Generate reading view started %d generations, want 1", generations)
	}
	if checks < 4 {
		t.Fatalf("light readiness checked only %d backends", checks)
	}
}

func TestReadyBackendKeepsGenerationForADocumentWithoutAView(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p := &panel{settings: settings}
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	v := &documentView{}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	p.startGeneration = func(*documentView, []string) {}
	app := ui.NewTester(func(c *ui.Context) {
		p.drawCommandDock(c, v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, false)
	}, 520, 160)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Set up GenUI…"); ok {
		t.Fatal("a backend that is not known to fail was replaced by the setup card")
	}
	if _, ok := app.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("a backend that is not known to fail showed the compact setup card")
	}
}

func TestLoadModelsStepIsNotDoneWithAnEmptyModelList(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendPi
	p, _ := settingsPanel(t, settings)
	state := p.status(genui.BackendPi)
	state.probe.Status = genui.AgentLoginRequired
	state.catalog.Models = []genui.ModelOption{}
	if got := p.setupProgress(); got != "Step 4 · Sign in to Pi" {
		t.Fatalf("progress with an empty Pi model list = %q, want the sign-in step", got)
	}
	state.probe.Status = genui.AgentUnknown
	if got := p.setupProgress(); got != "Step 3 · Load models" {
		t.Fatalf("progress with an empty model list = %q, want the Load models step", got)
	}
}
