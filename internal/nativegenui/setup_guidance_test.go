package nativegenui

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func setupPageTester(p *panel) *ui.Tester {
	page := p.settingsPage()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			if page.DrawHead != nil {
				page.DrawHead(nativeui.SettingsQuery{})
			}
			page.Draw(nativeui.SettingsQuery{})
		})
	}, 900, 1200)
	app.Frame()
	return app
}

func TestAnEmptyGenUIDocumentKeepsTheSourceAndOneSetupLink(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p := &panel{settings: settings}
	v := &documentView{loaded: true}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	opened := ""
	p.openSettings = func(id string, _ bool) { opened = id }
	p.startGeneration = func(*documentView, []string) { t.Fatal("setup generated a view") }
	app := ui.NewTester(func() {
		p.drawReader(v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, "# Document", false)
	}, 700, 600)
	app.Frame()
	if !app.HasText("No view yet") {
		t.Fatalf("empty view does not say the Markdown is still the source: %q", app.Texts())
	}
	for _, text := range app.Texts() {
		if strings.HasPrefix(text, "Step ") {
			t.Fatalf("the document empty state numbers the setup steps: %q", app.Texts())
		}
	}
	if _, ok := app.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("the document still carries the setup guide")
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Generation request"); !ok {
		t.Fatal("the generation composer is missing")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Generate"); ok {
		t.Fatal("an unset backend still offers Generate")
	}
	clickButton(t, app, "Set up GenUI…")
	if opened != "genui" {
		t.Fatalf("the setup link opened %q", opened)
	}

	settingsPage := setupPageTester(p)
	clickButton(t, settingsPage, "Dismiss GenUI setup")
	settingsPage.Frame()
	if _, ok := settingsPage.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("dismissed setup guide is still visible")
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
		t.Fatalf("existing reading view was replaced: %q", app.Texts())
	}
	if !app.HasText("Set up GenUI…") {
		t.Fatalf("the generation area lost its setup action beside the existing view: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
	uitest.AssertReactiveClean(t, settingsPage)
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

	chooseBackend(t, app, "Pi")
	app.Frame()
	if app.HasText("Installation found") {
		t.Fatalf("the Codex check result stayed on the Pi card: %q", app.Texts())
	}
	if !app.HasText("Install Pi") {
		t.Fatalf("the switch did not show the Pi card: %q", app.Texts())
	}

	chooseBackend(t, app, "Codex")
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

	chooseBackend(t, app, "Pi")
	app.Frame()
	if app.HasText("Models loaded") {
		t.Fatalf("the Codex model list result stayed on the Pi card: %q", app.Texts())
	}

	chooseBackend(t, app, "Codex")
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
	if app.HasText("codex-acp --version && /opt/agents/bin/codex --version") {
		t.Fatalf("the self-check fills the card instead of its diagnosis: %q", app.Texts())
	}
	if err := app.Click("Searched folders and the self-check"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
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
	p.setupStarted = true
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
	if !app.HasText("Install Codex") || !app.HasText("Open Codex guide") {
		t.Fatalf("the guide did not reach the install step: %q", app.Texts())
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
	if !app.HasText("Load models") || !app.HasText("Generate reading view") || !app.HasText("Models loaded") {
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
	app := ui.NewTester(func() {
		p.drawCommandDock(v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, false)
	}, 520, 160)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Set up GenUI…"); ok {
		t.Fatal("a backend that is not known to fail was replaced by the setup card")
	}
	if _, ok := app.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("a backend that is not known to fail showed the compact setup card")
	}
}

func TestAnEmptyModelListLeavesTheLoadStepOpen(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendPi
	p, _ := settingsPanel(t, settings)
	p.status(genui.BackendPi).probe.Status = genui.AgentUnknown
	p.status(genui.BackendPi).catalog.Models = []genui.ModelOption{}
	p.setupStarted = true
	app := setupPageTester(p)
	step, ok := app.AccessByRole(ui.RoleGroup, "Load models")
	if !ok {
		t.Fatalf("the guide has no Load models step: %q", app.Texts())
	}
	pending := false
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleStatus && info.Name == "Next" && uitest.Inside(info.Bounds, step.Bounds) {
			pending = true
		}
	}
	if !pending {
		t.Fatalf("an empty model list marked Load models done: %q", app.Texts())
	}
}

func TestGenUISetupMarksOnlyTheCurrentStepAsNext(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.checkReadiness = func(string) (readiness.Readiness, bool) {
		return readiness.Readiness{State: readiness.NotInstalled, Detail: "codex-acp was not found."}, true
	}
	p.refreshLightReadiness()
	app := setupPageTester(p)
	marks := map[string]int{}
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleStatus && (info.Name == "Next" || info.Name == "Done") {
			marks[info.Name]++
		}
	}
	if marks["Next"] != 1 {
		t.Fatalf("steps marked Next = %d, want only the install step: %q", marks["Next"], app.Texts())
	}
	if marks["Done"] != 1 {
		t.Fatalf("steps marked Done = %d, want only Choose a backend before Codex is installed: %q", marks["Done"], app.Texts())
	}
	if !app.HasText("Load models reads only the model list; it does not send your document.") {
		t.Fatalf("the untitled load step lost its explanation: %q", app.Texts())
	}
}

func TestGenUISetupCheckThatPreselectsABackendKeepsItsResult(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p, _ := settingsPanel(t, settings)
	p.settings.GenUI.Backend = ""
	installed := false
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		if id == genui.BackendCodex && installed {
			return readiness.Readiness{State: readiness.Unverified}, true
		}
		return readiness.Readiness{State: readiness.NotInstalled}, true
	}
	work := syncedUI(p)
	p.refreshLightReadiness()
	app := setupPageTester(p)
	installed = true
	clickButton(t, app, "Check again")
	runUI(t, work)
	app.Frame()
	if id, _ := p.settings.GenUI.Active(); id != genui.BackendCodex {
		t.Fatalf("the check did not preselect Codex: %q", id)
	}
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); !ok {
		t.Fatalf("the check that preselected Codex left no result: %q", app.Texts())
	}
}

func TestGenUISetupGenerateFollowsAwaitingCommit(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p, _ := settingsPanel(t, settings)
	p.settings.GenUI.Backend = ""
	installed := false
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		state := readiness.NotInstalled
		if id == genui.BackendCodex && installed {
			state = readiness.Unverified
		}
		return readiness.Readiness{State: state, Detail: "Codex installation check"}, true
	}
	work := syncedUI(p)
	p.probe = func(string) (genui.ProbeResult, error) { return genui.ProbeResult{Status: genui.AgentUnknown}, nil }
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}, CurrentModel: "gpt-6-sol"}, nil
	}
	generations := 0
	p.startGeneration = func(*documentView, []string) { generations++ }
	v := &documentView{}
	doc := workspace.DocumentInfo{ID: "doc", Path: "doc.md"}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) { return v, doc, true }
	p.refreshLightReadiness()
	app := setupPageTester(p)
	installed = true
	clickButton(t, app, "Check again")
	runUI(t, work)
	app.Frame()
	clickButton(t, app, "Load models")
	runUI(t, work)
	app.Frame()
	if generate, ok := app.AccessByRole(ui.RoleButton, "Generate reading view"); !ok || generate.Disabled {
		t.Fatalf("Generate reading view unavailable before awaitingCommit: ok=%v texts=%q", ok, app.Texts())
	}

	before := len(app.Remakes())
	v.bump()
	v.bump()
	app.Frame()
	for _, r := range app.Remakes()[before:] {
		if r.Remade() && strings.Contains(r.At, "/internal/nativegenui/setup_guidance.go:") {
			t.Fatalf("a document revision that left it idle remade the setup card at %s", r.At)
		}
	}

	v.awaitingCommit = true
	v.bump()
	app.Frame()
	if generate, ok := app.AccessByRole(ui.RoleButton, "Generate reading view"); !ok || !generate.Disabled {
		t.Fatalf("Generate reading view stayed enabled while awaiting the view file: ok=%v", ok)
	}

	v.awaitingCommit = false
	v.bump()
	app.Frame()
	if generate, ok := app.AccessByRole(ui.RoleButton, "Generate reading view"); !ok || generate.Disabled {
		t.Fatalf("Generate reading view stayed disabled after the view file arrived: ok=%v", ok)
	}
	clickButton(t, app, "Generate reading view")
	if generations != 1 {
		t.Fatalf("Generate reading view started %d generations, want 1", generations)
	}
}
