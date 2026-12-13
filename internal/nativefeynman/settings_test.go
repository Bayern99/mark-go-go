package nativefeynman

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func fixtureSettingsPanel() *panel {
	p := fixtureReadyPanel()
	p.readinessFn = func() readiness.Readiness {
		return readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified}
	}
	p.readiness = p.readinessFn()
	s := p.state
	s.selectedTab = "chat"
	s.cliModels = &feynman.CLIModelListResult{Parsed: true, Tier: "priority", Models: []feynman.CLIModelEntry{
		{ID: "claude-sonnet-4-5", Provider: "anthropic", Name: "Claude Sonnet 4.5", Current: true},
		{ID: "claude-opus-4-1", Provider: "anthropic", Name: "Claude Opus 4.1"},
		{ID: "gpt-5.4", Provider: "openai", Name: "GPT-5.4"},
	}}
	s.cliStatus = &feynman.CLIStatusResult{Parsed: true, ServiceTier: "priority", Sections: []feynman.CLISection{{Title: "Runtime", Entries: []feynman.CLIKeyValue{{Key: "Pi runtime", Value: "/opt/pi"}}}}}
	return p
}

func TestMCPServerValidationRequiresURLHostOrStdioCommand(t *testing.T) {
	for _, tc := range []struct {
		name, transport, serverURL, command string
		valid                               bool
	}{
		{name: "empty HTTP URL", transport: "http"},
		{name: "HTTP URL without host", transport: "http", serverURL: "https:///socket"},
		{name: "non-HTTP URL", transport: "http", serverURL: "ftp://example.com/socket"},
		{name: "valid HTTPS URL", transport: "http", serverURL: "https://example.com/socket", valid: true},
		{name: "empty stdio command", transport: "stdio"},
		{name: "valid stdio command", transport: "stdio", command: "feynman-mcp", valid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := mcpTransportValidation(tc.transport, tc.serverURL, tc.command)
			if (err == "") != tc.valid {
				t.Fatalf("validation = %q, valid=%t", err, tc.valid)
			}
		})
	}
}

func TestMCPFormUsesValidatedSegmentedTransportAndCheckbox(t *testing.T) {
	p := fixtureSettingsPanel()
	p.mcpAddOpen = true
	app := ui.NewTester(func() { p.mcpSettings() }, 800, 1000)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleRadioGroup, "MCP transport"); !ok {
		t.Fatal("MCP transport is not an accessible segmented radio group")
	}
	if _, ok := app.AccessByRole(ui.RoleCheckBox, "Project-local configuration"); !ok {
		t.Fatal("Project-local is not a checkbox inside the submit form")
	}
	if add, ok := app.AccessByRole(ui.RoleButton, "Add MCP server to Feynman"); !ok || !add.Disabled {
		t.Fatalf("Add server = %+v, present=%t; want disabled for an empty URL", add, ok)
	}
	if app.HasText("Enter a valid http:// or https:// URL with a host.") {
		t.Fatal("untouched blank MCP URL showed a premature validation message")
	}
	p.serverURLSignal().Set("notaurl")
	app.Frame()
	if !app.HasText("Enter a valid http:// or https:// URL with a host.") {
		t.Fatal("invalid MCP URL has no inline validation message")
	}
}

func TestSettingsLoadingAndProviderControls(t *testing.T) {
	p := fixtureSettingsPanel()
	p.state.cliBusy = true
	p.state.cliModels = nil
	p.state.models = nil
	models := ui.NewTester(func() { p.modelSettings() }, 800, 1000)
	models.Frame()
	loading, ok := models.AccessByRole(ui.RoleGroup, "Loading models…")
	if !ok || !loading.Busy || models.HasText("No models yet") {
		t.Fatalf("loading models state = %+v, present=%t", loading, ok)
	}

	p = fixtureSettingsPanel()
	p.searchProvider = "auto"
	search := ui.NewTester(func() { p.searchSettings() }, 800, 1000)
	search.Frame()
	if _, ok := search.AccessByRole(ui.RoleMenuButton, "Search provider"); !ok {
		t.Fatal("search provider is not an enumerable select")
	}
	if _, ok := search.AccessByRole(ui.RoleTextField, "Search provider"); ok {
		t.Fatal("search provider still accepts free text")
	}
}

func TestSettingsGroupModelsByProviderWithOneSignOut(t *testing.T) {
	p := fixtureSettingsPanel()
	app := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12)).Children(func() { p.modelSettings() })
	}, 1280, 1600)
	app.Frame()
	for _, group := range []string{"Anthropic models", "OpenAI models", "Local models"} {
		if _, ok := app.AccessByRole(ui.RoleGroup, group); !ok {
			t.Errorf("missing provider group %q", group)
		}
	}
	logouts := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleButton && strings.HasPrefix(info.Name, "Log out of ") {
			logouts++
		}
	}
	if logouts != 2 {
		t.Errorf("%d Log out buttons, want one per signed-in provider (2)", logouts)
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Sign in to Local in Terminal"); !ok {
		t.Error("a provider without sign-in offers no Sign in in Terminal")
	}
	if !app.HasText("Default") {
		t.Error("the default model is not labelled Default")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Set Claude Opus 4.1 as the default model"); !ok {
		t.Error("other models offer no Set default")
	}
	for _, name := range []string{"Pin Claude Opus 4.1", "Show GPT-5.4 in Picker"} {
		if _, ok := app.AccessNamed(name); !ok {
			t.Errorf("missing %q", name)
		}
	}
	for _, text := range app.Texts() {
		for _, noise := range []string{"◇", "◉", "$"} {
			if strings.Contains(text, noise) {
				t.Errorf("settings show %q in %q", noise, text)
			}
		}
	}
	if err := app.Click("Pin Claude Opus 4.1"); err != nil {
		t.Fatal(err)
	}
	if !p.modelPinned("anthropic/claude-opus-4-1") {
		t.Error("the star did not pin the model")
	}
}

func TestSettingsPrefillServiceTierAndCollapseStatusSections(t *testing.T) {
	p := fixtureSettingsPanel()
	models := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12)).Children(func() { p.modelSettings() })
	}, 1280, 1600)
	models.Frame()
	if tier, ok := models.AccessByRole(ui.RoleMenuButton, "Service tier"); !ok || !models.HasText("Priority") {
		t.Fatalf("service tier control = %+v, want the CLI's priority", tier)
	}
	p = fixtureSettingsPanel()
	app := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12)).Children(func() { p.statusSettings() })
	}, 1280, 1600)
	app.Frame()
	if app.HasText("Pi runtime") {
		t.Fatal("status section is expanded by default")
	}
	if !app.HasText("Run Doctor") {
		t.Fatal("diagnostics actions are missing")
	}
	if err := app.Click("Runtime"); err != nil {
		t.Fatal(err)
	}
	app.Advance(1e9)
	app.Frame()
	if !app.HasText("Pi runtime") {
		t.Fatal("opening Runtime did not reveal its status entries")
	}
}

func TestMCPFormCancelHasARaisedFace(t *testing.T) {
	p := fixtureSettingsPanel()
	p.mcpAddOpen = true
	app := ui.NewTester(func() { p.mcpSettings() }, 800, 1000)
	app.Frame()
	cancel, ok := app.AccessByRole(ui.RoleButton, "Cancel adding MCP server")
	if !ok {
		t.Fatal("missing Cancel button")
	}
	x, y := int(cancel.Bounds.X), int(cancel.Bounds.Y+cancel.Bounds.H/2)
	img := app.Image()
	if face, behind := img.RGBAAt(x+5, y), img.RGBAAt(x-6, y); face == behind {
		t.Errorf("Cancel has no face of its own: button and card are both %v", face)
	}
}

func TestLoadSettingsRunsConcurrentlyAndPreservesErrorPriority(t *testing.T) {
	const root = "/workspace/concurrent"
	host := &mockSettingsHost{delay: 25 * time.Millisecond}
	p := benchSettingsPanel(root, host)
	start := time.Now()
	var gotErr error
	p.loadSettings(root, func(err error) { gotErr = err })
	p.applyPending()
	elapsed := time.Since(start)
	if gotErr != nil {
		t.Fatalf("loadSettings failed: %v", gotErr)
	}
	if calls := host.calls.Load(); calls != 7 {
		t.Fatalf("CLI call count = %d, want 7", calls)
	}
	if elapsed >= 120*time.Millisecond {
		t.Fatalf("loadSettings took %v, want concurrent execution well under 7x25ms", elapsed)
	}
	if p.state.cliStatus == nil || p.state.doctorResult == nil || p.state.cliModels == nil ||
		p.state.alphaStatus == nil || p.state.searchStatus == nil || p.state.mcpServers == nil || p.state.packages == nil {
		t.Fatal("concurrent loadSettings did not populate all 7 CLI results")
	}

	errDoctor := errors.New("doctor failed")
	errPackages := errors.New("packages failed")
	errHost := &mockSettingsHost{errs: [7]error{nil, errDoctor, nil, nil, nil, nil, errPackages}}
	pErr := benchSettingsPanel(root, errHost)
	var priorityErr error
	pErr.loadSettings(root, func(err error) { priorityErr = err })
	pErr.applyPending()
	if !errors.Is(priorityErr, errDoctor) || pErr.state.cliError != errDoctor.Error() {
		t.Fatalf("error priority = (%v, %q), want %q", priorityErr, pErr.state.cliError, errDoctor.Error())
	}
	if pErr.settingsFresh(root) {
		t.Fatal("failed settings load was unexpectedly cached as fresh")
	}
}

func TestLoadSettingsCacheHitsAndInvalidation(t *testing.T) {
	const root = "/workspace/cached"
	now := time.Date(2026, time.May, 1, 10, 0, 0, 0, time.UTC)
	host := &mockSettingsHost{}
	p := benchSettingsPanel(root, host)
	p.now = func() time.Time { return now }

	p.loadSettings(root, func(err error) {
		if err != nil {
			t.Fatalf("initial load failed: %v", err)
		}
	})
	p.applyPending()
	if got := host.calls.Load(); got != 7 {
		t.Fatalf("initial load calls = %d, want 7", got)
	}

	now = now.Add(5 * time.Second)
	warmCalled := false
	p.loadSettings(root, func(err error) {
		warmCalled = true
		if err != nil {
			t.Fatalf("warm load failed: %v", err)
		}
	})
	if !warmCalled {
		t.Fatal("warm cache hit did not invoke done callback")
	}
	if got := host.calls.Load(); got != 7 {
		t.Fatalf("warm repeat calls = %d, want 7 (cache hit)", got)
	}

	p.runSettingsUpdate(func() (func(), error) { return nil, nil })
	p.applyPending()
	if p.settingsFresh(root) {
		t.Fatal("runSettingsUpdate did not invalidate settings cache")
	}
	p.loadSettings(root, func(error) {})
	p.applyPending()
	if got := host.calls.Load(); got != 14 {
		t.Fatalf("post-mutation calls = %d, want 14", got)
	}

	p.refreshDiagnostics()
	p.applyPending()
	if got := host.calls.Load(); got != 21 {
		t.Fatalf("post-refresh calls = %d, want 21", got)
	}

	now = now.Add(settingsCacheTTL + time.Second)
	p.loadSettings(root, func(error) {})
	p.applyPending()
	if got := host.calls.Load(); got != 28 {
		t.Fatalf("post-TTL calls = %d, want 28", got)
	}

	p.switchRoot("/workspace/other")
	p.loadSettings("/workspace/other", func(error) {})
	p.applyPending()
	if got := host.calls.Load(); got != 35 {
		t.Fatalf("post-switchRoot calls = %d, want 35", got)
	}
}
